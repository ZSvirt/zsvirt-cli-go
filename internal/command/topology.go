package command

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

func (o *options) addTopologyResources(root *cobra.Command, action string) {
	root.AddCommand(o.topologyAction(action, "zone", management.Zones),
		o.topologyAction(action, "cluster", management.Clusters))
}

func (o *options) topologyAction(action, kind, resource string) *cobra.Command {
	create := action == "create"
	zoneResource := resource == management.Zones
	selector := "<name-or-uuid>"
	if create {
		selector = "<name>"
	}
	cmd := &cobra.Command{Use: kind + " " + selector, Short: action + " a " + kind + " and verify its scope", Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	var id, zone, name, description, hypervisor, clusterType, architecture string
	var tagIDs []string
	var tags param.BaseParam
	isDefault := false
	if create {
		flags.StringVar(&id, "resource-uuid", "", "New UUID (generated when omitted)")
		flags.StringSliceVar(&tagIDs, "tag", nil, "Existing tag UUIDs")
		flags.StringSliceVar(&tags.SystemTags, "system-tag", nil, "System tags to pass to the server")
		flags.StringSliceVar(&tags.UserTags, "user-tag", nil, "User tags to pass to the server")
		if !zoneResource {
			flags.StringVar(&hypervisor, "hypervisor", "KVM", "Hypervisor (KVM, Simulator, baremetal, baremetal2 or xdragon)")
			flags.StringVar(&clusterType, "type", "", "Cluster type (zstack, baremetal or baremetal2)")
			flags.StringVar(&architecture, "architecture", "", "CPU architecture (x86_64, aarch64, mips64el or loongarch64)")
		}
	}
	if !zoneResource {
		flags.StringVar(&zone, "zone", "", "Parent zone name or UUID (required for creation)")
	}
	if create || action == "update" {
		flags.StringVarP(&description, "description", "d", "", "Resource description")
		if zoneResource {
			flags.BoolVar(&isDefault, "default", false, "Set the default zone flag")
		}
	}
	if action == "update" {
		flags.StringVar(&name, "name", "", "New resource name")
		flags.StringSlice("fields", nil, "Select resource or operation columns in table output")
	}
	var deleteMode string
	if action == "delete" {
		flags.StringVar(&deleteMode, "delete-mode", "Permissive", "Server deletion mode (Permissive)")
	}
	exact := flags.Bool("uuid-only", false, "Require UUIDs for existing resource selectors")
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for lookup, task and readback")
	preview := flags.Bool("dry-run", false, "Verify the requested scope without writing")
	yes := flags.BoolP("yes", "y", false, "Confirm the topology change")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		fields := strings.Fields("uuid name description type state isDefault zoneUuid hypervisorType architecture")
		columns, err := o.actionColumns(cmd, fields)
		if err != nil {
			return err
		}
		if strings.TrimSpace(args[0]) == "" || *timeout <= 0 || create && !zoneResource && strings.TrimSpace(zone) == "" ||
			flags.Changed("name") && strings.TrimSpace(name) == "" || action == "delete" && deleteMode != "Permissive" {
			return output.Failure(output.Usage, "Specify a resource, valid metadata or deletion mode, and a positive timeout.")
		}
		if err := o.requireConfirmation(cmd, action+" "+kind, *preview, *yes); err != nil {
			return err
		}
		change := management.TopologyChange{}
		target := management.Inventory{}
		var note *string
		if flags.Changed("description") {
			note, target["description"] = &description, description
		}
		if flags.Changed("name") {
			target["name"] = name
		}
		var defaultArg *bool
		if zoneResource && (create || flags.Changed("default")) {
			defaultArg, target["isDefault"] = &isDefault, isDefault
		}
		if action == "update" && len(target) == 0 {
			return output.Failure(output.Usage, "Specify at least one topology property to update.")
		}

		contextName, entry, err := o.selected()
		if err != nil {
			return err
		}
		cli, err := management.NewInventoryClient(entry, *preview)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), *timeout)
		defer cancel()

		var current management.Inventory
		if create {
			if !flags.Changed("resource-uuid") {
				id, err = newResourceUUID()
				if err != nil {
					return err
				}
			}
			if !management.IsUUID(id) {
				return output.Failure(output.Usage, "Expected an exact new zone or cluster UUID.")
			}
			for _, tag := range tagIDs {
				if !management.IsUUID(tag) {
					return output.Failure(output.Usage, "Expected exact UUIDs for existing tags.")
				}
			}
			if err := requireUnusedResource(ctx, cli, resource, id); err != nil {
				return err
			}
			target["name"] = args[0]
			if zoneResource {
				change.CreateZone = param.CreateZoneParam{BaseParam: tags, Params: param.CreateZoneParamDetail{
					Name: args[0], Description: note, ResourceUuid: &id, IsDefault: defaultArg, TagUuids: tagIDs,
				}}
			} else {
				parent, err := cli.Resolve(ctx, management.Zones, zone, *exact)
				if err != nil {
					return err
				}
				options := clusterCreateOptions{hypervisor, clusterType, architecture}
				params, err := options.params(args[0], id, parent.Text("uuid"), note, tagIDs, target)
				if err != nil {
					return err
				}
				change.CreateCluster = param.CreateClusterParam{BaseParam: tags, Params: params}
			}
		} else {
			current, err = cli.Resolve(ctx, resource, args[0], *exact)
			if err != nil {
				return err
			}
			id = current.Text("uuid")
			if !management.IsUUID(args[0]) {
				current, err = cli.Get(ctx, resource, id)
				if err != nil {
					return err
				}
			}
			if !zoneResource {
				parent, err := topologyParent(ctx, cli, current, zone, *exact)
				if err != nil {
					return err
				}
				target["zoneUuid"] = parent
			}
			if action == "update" {
				if zoneResource {
					change.UpdateZone.Params = param.UpdateZoneParamDetail{Name: name, Description: note, IsDefault: defaultArg}
				} else {
					change.UpdateCluster.Params = param.UpdateClusterParamDetail{Name: name, Description: note}
				}
			} else if err := checkTopologyDeletion(ctx, cli, resource, id); err != nil {
				return err
			}
		}

		switchDefault := defaultArg != nil && *defaultArg
		previousDefault := ""
		if switchDefault {
			previousDefault, err = soleDefaultZone(ctx, cli)
			if err != nil {
				return err
			}
			if previousDefault != "" && previousDefault != strings.ToLower(id) {
				target["previousDefaultUuid"] = previousDefault
			}
		}
		result := serviceActionResult{Operation: action, Kind: kind, UUID: id, Status: "skipped", Target: target}
		if columns != nil {
			result.Resource = projectMetadataPreview(resource, current, target, fields)
		}
		if *preview || action == "update" && topologyMatches(current, target) && (!switchDefault || previousDefault == strings.ToLower(id)) {
			return o.printServiceActionColumns(cmd, result, columns)
		}
		scope := kind + " " + id
		if parent := target.Text("zoneUuid"); parent != "" {
			scope += " in zone " + parent
		}
		if prior := target.Text("previousDefaultUuid"); prior != "" {
			scope += " and replace default zone " + prior
		}
		confirmed, err := confirmServiceAction(ctx, cmd, action, contextName, scope, *yes)
		if err != nil {
			return err
		}
		if !confirmed {
			return o.printServiceActionColumns(cmd, result, columns)
		}
		if !create && !zoneResource {
			fresh, err := cli.Get(ctx, resource, id)
			if err != nil {
				return err
			}
			if _, err := topologyParent(ctx, cli, fresh, target.Text("zoneUuid"), true); err != nil {
				return err
			}
		}
		if action == "delete" {
			if err := checkTopologyDeletion(ctx, cli, resource, id); err != nil {
				return err
			}
		}
		if switchDefault {
			fresh, err := soleDefaultZone(ctx, cli)
			if err != nil {
				return err
			}
			if fresh != previousDefault {
				return output.Failure(output.Conflict, "The default zone changed before submission.")
			}
		}
		outcome, err := cli.ChangeTopology(ctx, action, resource, id, change)
		if err != nil {
			return o.reportServiceFailure(cmd, result, err, outcome.Unknown)
		}
		observed, err := verifyTopology(ctx, cli, action, resource, id, target, switchDefault)
		if err != nil {
			return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
		}
		result.Status = "succeeded"
		if observed != nil {
			result.Resource = simpleListRow(observed, resource, fields)
		}
		return o.printServiceActionColumns(cmd, result, columns)
	}
	return cmd
}

type clusterCreateOptions struct {
	hypervisor, kind, architecture string
}

func (o clusterCreateOptions) params(name, id, zone string, description *string, tagIDs []string, target management.Inventory) (param.CreateClusterParamDetail, error) {
	if !slices.Contains([]string{"KVM", "Simulator", "baremetal", "baremetal2", "xdragon"}, o.hypervisor) ||
		!slices.Contains([]string{"", "zstack", "baremetal", "baremetal2"}, o.kind) ||
		!slices.Contains([]string{"", "x86_64", "aarch64", "mips64el", "loongarch64"}, o.architecture) {
		return param.CreateClusterParamDetail{}, output.Failure(output.Usage, "Specify a supported cluster hypervisor, type and architecture.")
	}
	target["zoneUuid"], target["hypervisorType"] = zone, o.hypervisor
	if o.kind != "" {
		target["type"] = o.kind
	}
	if o.architecture != "" {
		target["architecture"] = o.architecture
	}
	return param.CreateClusterParamDetail{Name: name, ZoneUuid: zone, Description: description, ResourceUuid: &id,
		HypervisorType: o.hypervisor, Type: pointerIfSet(o.kind), Architecture: pointerIfSet(o.architecture), TagUuids: tagIDs}, nil
}

func topologyParent(ctx context.Context, cli *management.InventoryClient, row management.Inventory, selector string, exact bool) (string, error) {
	id := row.Text("zoneUuid")
	if !management.IsUUID(id) {
		return "", output.Failure(output.API, "The cluster inventory omits its zone UUID.")
	}
	if selector == "" {
		_, err := cli.Get(ctx, management.Zones, id)
		return id, err
	}
	zone, err := cli.Resolve(ctx, management.Zones, selector, exact)
	if err != nil {
		return "", err
	}
	if !strings.EqualFold(id, zone.Text("uuid")) {
		return "", output.Failure(output.Conflict, "The cluster belongs to a different zone.")
	}
	return id, nil
}

func checkTopologyDeletion(ctx context.Context, cli *management.InventoryClient, resource, id string) error {
	checks := []struct{ collection, field string }{
		{management.Hosts, "clusterUuid"}, {management.Instances, "clusterUuid"},
		{management.PrimaryStorages, "attachedClusterUuids"}, {management.L2Networks, "attachedClusterUuids"},
	}
	if resource == management.Zones {
		checks = []struct{ collection, field string }{
			{management.Clusters, "zoneUuid"}, {management.Hosts, "zoneUuid"}, {management.Instances, "zoneUuid"},
			{management.PrimaryStorages, "zoneUuid"}, {management.L2Networks, "zoneUuid"},
			{management.BackupStorages, "attachedZoneUuids"},
		}
	}
	for _, check := range checks {
		if err := requireNoServiceReferences(ctx, cli, check.collection, check.field+"="+id); err != nil {
			return err
		}
	}
	return nil
}

func soleDefaultZone(ctx context.Context, cli *management.InventoryClient) (string, error) {
	params := param.NewQueryParam()
	params.AddQ("isDefault=true").Limit(2).ReplyWithCount(true)
	page, err := cli.Page(ctx, management.Zones, &params)
	if err != nil {
		return "", err
	}
	if len(page.Items) != *page.Total || *page.Total > 1 {
		return "", output.Failure(output.Conflict, "The default zone is ambiguous.")
	}
	if len(page.Items) == 0 {
		return "", nil
	}
	row := page.Items[0]
	if row["isDefault"] != true {
		return "", output.Failure(output.API, "The default-zone query returned a different scope.")
	}
	return strings.ToLower(row.Text("uuid")), nil
}

func topologyMatches(row, target management.Inventory) bool {
	for _, field := range []string{"name", "description", "isDefault", "type", "hypervisorType", "architecture"} {
		if value, exists := target[field]; exists {
			if text, ok := value.(string); ok && field == "description" {
				if row.Text(field) != text {
					return false
				}
			} else if row[field] != value {
				return false
			}
		}
	}
	return target.Text("zoneUuid") == "" || strings.EqualFold(row.Text("zoneUuid"), target.Text("zoneUuid"))
}

func verifyTopology(ctx context.Context, cli *management.InventoryClient, action, resource, id string, target management.Inventory, requireDefault bool) (management.Inventory, error) {
	row, err := cli.Get(ctx, resource, id)
	if action == "delete" {
		if output.Describe(err).Code == output.NotFound {
			if parent := target.Text("zoneUuid"); parent != "" {
				_, err := cli.Get(ctx, management.Zones, parent)
				return nil, err
			}
			return nil, nil
		}
		if err == nil {
			err = output.Failure(output.Conflict, "The topology resource remains visible.")
		}
		return nil, err
	}
	if err != nil {
		return nil, err
	}
	if !topologyMatches(row, target) {
		return nil, output.Failure(output.Conflict, "The topology resource differs from the requested settings or zone.")
	}
	if parent := target.Text("zoneUuid"); parent != "" {
		if _, err := cli.Get(ctx, management.Zones, parent); err != nil {
			return nil, err
		}
	}
	if requireDefault {
		current, err := soleDefaultZone(ctx, cli)
		if err != nil {
			return nil, err
		}
		if !strings.EqualFold(current, id) {
			return nil, output.Failure(output.Conflict, "The selected zone is not the sole default.")
		}
	}
	return row, nil
}
