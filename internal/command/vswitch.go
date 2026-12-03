package command

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

func (o *options) vSwitchCommand(name string) *cobra.Command {
	root := &cobra.Command{Use: name, Short: "Change native vSwitch cluster membership"}
	legacy := name == "l2-network"
	if legacy {
		root.Short = "Change cluster membership for a vSwitch or standalone L2 VLAN"
		addNetworkPreviewFlags(root)
	}
	root.AddCommand(o.vSwitchAction("attach-cluster", legacy), o.vSwitchAction("detach-cluster", legacy))
	return root
}

func (o *options) vSwitchAction(operation string, legacyGroup bool) *cobra.Command {
	create := operation == "create"
	binding := operation == "attach-cluster" || operation == "detach-cluster"
	selector := "vswitch <name-or-uuid>"
	if binding {
		selector = operation + " <name-or-uuid>"
	} else if create {
		selector = "vswitch <name>"
	}
	cmd := &cobra.Command{Use: selector, Short: operation + " a native vSwitch and read it back", Args: cobra.ExactArgs(1)}
	if legacyGroup {
		cmd.Short = operation + " for a vSwitch or standalone L2 VLAN and read it back"
	}
	if operation == "update" || operation == "delete" {
		cmd.Aliases = []string{"l2-network"}
		if operation == "delete" {
			cmd.Aliases = append(cmd.Aliases, "l2-networks")
		}
	}
	flags := cmd.Flags()
	var id, zone, name, description, backend, networkType, iface, cluster, provider string
	var tags param.BaseParam
	var tagIDs []string
	if create {
		flags.StringVar(&id, "resource-uuid", "", "New vSwitch UUID (generated when omitted)")
		flags.StringVar(&zone, "zone", "", "Zone name or UUID")
		flags.StringVar(&networkType, "type", "virtualSwitch", "Native network type")
		flags.StringVar(&backend, "vswitch-type", "LinuxBridge", "Switch backend (LinuxBridge, OvsDpdk or MacVlan)")
		flags.StringVar(&iface, "physical-interface", "", "Uplink bonding name")
		flags.StringSliceVar(&tags.SystemTags, "system-tag", nil, "Uplink bonding system tag for the physical interface")
		flags.StringSliceVar(&tags.UserTags, "user-tag", nil, "User tags to bind to the new vSwitch")
		flags.StringSliceVar(&tagIDs, "tag", nil, "Existing tag pattern UUIDs to attach to the new vSwitch")
	}
	distributed := true
	if create {
		flags.BoolVar(&distributed, "distributed", true, "Create a distributed vSwitch")
	}
	if operation == "update" {
		flags.StringVar(&name, "name", "", "New vSwitch name")
		flags.StringSlice("fields", nil, "Select vSwitch or operation columns in table output")
	}
	if create || operation == "update" {
		flags.StringVarP(&description, "description", "d", "", "vSwitch description")
	}
	if binding {
		flags.StringVar(&cluster, "cluster", "", "Cluster name or UUID")
		if !legacyGroup {
			flags.StringSlice("fields", nil, "Select vSwitch, cluster or operation columns in table output")
		}
		if operation == "attach-cluster" {
			flags.StringVar(&provider, "l2-provider-type", "", "L2 provider type (defaults to the server choice)")
		}
	}
	exact := flags.Bool("uuid-only", false, "Require UUIDs for resource selectors")
	if !legacyGroup {
		flags.Bool("dry-run", false, "Verify scope without writing")
	}
	yes := flags.BoolP("yes", "y", false, "Confirm the vSwitch operation")
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for queries, task and readback")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		preview, _ := cmd.Flags().GetBool("dry-run")
		legacy := legacyGroup || cmd.HasAlias(cmd.CalledAs())
		fields := append(slices.Clone(vSwitchColumns), "attachedClusterUuids")
		if legacy {
			fields = append(fields, "vlan")
		}
		columns, err := o.actionColumns(cmd, fields, "clusterUuid", "l2ProviderType")
		if err != nil {
			return err
		}
		if strings.TrimSpace(args[0]) == "" || *timeout <= 0 ||
			binding && strings.TrimSpace(cluster) == "" || create && strings.TrimSpace(zone) == "" {
			return output.Failure(output.Usage, "Specify the resource, required zone or cluster, and a positive timeout.")
		}
		var bondingMode, hashPolicy string
		if create {
			if err := validateTagInputs(tagIDs, tags); err != nil {
				return err
			}
			bondingMode, hashPolicy, err = vSwitchBonding(iface, tags.SystemTags)
			if err != nil {
				return err
			}
		}
		if err := o.requireConfirmation(cmd, operation+" vSwitch", preview, *yes); err != nil {
			return err
		}
		target := management.Inventory{}
		change := management.L2NetworkChange{}
		if flags.Changed("description") {
			change.Update.Description, target["description"] = &description, description
		}
		if operation == "update" {
			if flags.Changed("name") && strings.TrimSpace(name) == "" || !flags.Changed("name") && change.Update.Description == nil {
				return output.Failure(output.Usage, "Specify a nonblank name or a description to update.")
			}
			if flags.Changed("name") {
				change.Update.Name, target["name"] = name, name
			}
		}
		contextName, entry, err := o.selected()
		if err != nil {
			return err
		}
		client, err := management.NewInventoryClient(entry, preview)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), *timeout)
		defer cancel()

		var current management.Inventory
		var before []string
		var groups map[string][]string
		tagCount := len(tagIDs) + len(tags.UserTags) + len(tags.SystemTags)
		if create {
			if !flags.Changed("resource-uuid") {
				id, err = newResourceUUID()
				if err != nil {
					return err
				}
			}
			if !management.IsUUID(id) || networkType != "virtualSwitch" ||
				backend != "LinuxBridge" && backend != "OvsDpdk" && backend != "MacVlan" {
				return output.Failure(output.Usage, "Specify a valid new UUID, native vSwitch type and supported backend.")
			}
			if err := requireUnusedResource(ctx, client, management.L2Networks, id); err != nil {
				return err
			}
			z, err := client.Resolve(ctx, management.Zones, zone, *exact)
			if err != nil {
				return err
			}
			change.Create = param.CreateL2VirtualSwitchParam{BaseParam: tags, Params: param.CreateL2VirtualSwitchParamDetail{
				Name: args[0], Description: change.Update.Description, ZoneUuid: z.Text("uuid"), ResourceUuid: &id,
				IsDistributed: &distributed, VSwitchType: &backend, PhysicalInterface: pointerIfSet(iface), TagUuids: tagIDs,
			}}
			target["name"], target["zoneUuid"], target["vSwitchType"], target["isDistributed"] = args[0], z.Text("uuid"), backend, distributed
			if tagCount > 0 {
				target["tagCount"] = tagCount
			}
			if iface != "" {
				target["physicalInterface"] = iface
				target["bondingMode"], target["bondingHashPolicy"] = bondingMode, hashPolicy
				change.Create.SystemTags = []string{"uplink::bonding::" + bondingMode + "::" + hashPolicy}
			}
		} else {
			selector := args[0]
			if legacy {
				match, err := client.Resolve(ctx, management.L2Networks, selector, *exact)
				if err != nil {
					return err
				}
				if match.Text("type") == vlanNetworkType {
					if binding {
						if *exact && !management.IsUUID(cluster) {
							return output.Failure(output.Usage, "Expected an exact cluster UUID.")
						}
						change.Cluster, err = resolveInventoryParent(ctx, client, management.Clusters, cluster)
						if err != nil {
							return err
						}
						change.Cluster = strings.ToLower(change.Cluster)
						change.Attach.L2ProviderType = pointerIfSet(provider)
					}
					return o.changeVLANNetwork(ctx, cmd, client, operation, contextName, match.Text("uuid"), change, target, columns, preview, *yes)
				}
				if match.Text("type") != "virtualSwitch" {
					return output.Failure(output.Conflict, "The selected L2 network type is unsupported for this action.")
				}
				selector = match.Text("uuid")
			}
			current, err = resolveNativeSwitch(ctx, client, selector, *exact)
			if err != nil {
				return err
			}
			id = current.Text("uuid")
			target["zoneUuid"] = current.Text("zoneUuid")
			before, err = switchClusters(current)
			if err != nil {
				return err
			}
			if operation == "delete" {
				if err := checkSwitchDeletion(ctx, client, current, before); err != nil {
					return err
				}
			} else if binding {
				selected, err := client.Resolve(ctx, management.Clusters, cluster, *exact)
				if err != nil {
					return err
				}
				if !strings.EqualFold(selected.Text("zoneUuid"), current.Text("zoneUuid")) {
					return output.Failure(output.Conflict, "The cluster and vSwitch belong to different zones.")
				}
				change.Cluster = strings.ToLower(selected.Text("uuid"))
				change.Attach.L2ProviderType = pointerIfSet(provider)
				target["clusterUuid"] = change.Cluster
				if provider != "" {
					target["l2ProviderType"] = provider
				}
				groups, err = readSwitchBacking(ctx, client, current)
				if err != nil {
					return err
				}
			}
		}
		result := serviceActionResult{Operation: operation, Kind: "vswitch", UUID: id, Status: "skipped", Target: target}
		if columns != nil {
			result.Resource = projectMetadataPreview(management.VSwitches, current, target, fields)
		}
		already := binding && slices.Contains(before, change.Cluster) == (operation == "attach-cluster")
		if binding && already {
			if !switchGroupsMatch(groups, groups, change.Cluster, operation == "attach-cluster") {
				return output.Failure(output.Conflict, "The vSwitch and backing port groups disagree. Read both before retrying.")
			}
			return o.printServiceActionColumns(cmd, result, columns)
		}
		if binding {
			if err := requireNoServiceReferences(ctx, client, management.SystemTags, "resourceUuid="+id, "tag=virtualSwitch::default"); err != nil {
				return err
			}
			if operation == "detach-cluster" {
				if err := checkSwitchDetach(ctx, client, current, change.Cluster, groups); err != nil {
					return err
				}
			}
		}
		if preview || operation == "update" && switchMetadataMatches(current, change.Update) {
			return o.printServiceActionColumns(cmd, result, columns)
		}
		scope := "vSwitch " + id + " in zone " + target.Text("zoneUuid")
		if binding {
			scope += " and cluster " + change.Cluster
		}
		if create && tagCount > 0 {
			scope += fmt.Sprintf(" with %d tags", tagCount)
			if bondingMode != "" {
				scope += fmt.Sprintf(" and %s bonding on %s", bondingMode, iface)
			}
		}
		confirmed, err := confirmServiceAction(ctx, cmd, operation, contextName, scope, *yes)
		if err != nil {
			return err
		}
		if !confirmed {
			return o.printServiceActionColumns(cmd, result, columns)
		}
		// An interactive confirmation can outlive the topology checked before it.
		if !*yes && (binding || operation == "delete") {
			if err := recheckVSwitchMutation(ctx, client, operation, current, before, groups, change.Cluster); err != nil {
				return err
			}
		}
		outcome, err := client.ChangeL2Network(ctx, operation, "vSwitch", id, change)
		if err != nil {
			if create && tagCount > 0 && !outcome.Unknown {
				if readErr := requireUnusedResource(ctx, client, management.L2Networks, id); readErr != nil {
					return o.reportServiceFailure(cmd, result, vSwitchTagReadbackError(readErr), true)
				}
			}
			return o.reportServiceFailure(cmd, result, err, outcome.Unknown)
		}
		row, err := verifySwitchChange(ctx, client, operation, id, change, current, before, groups)
		if err != nil {
			return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
		}
		if create && tagCount > 0 {
			if err := verifyVSwitchTags(ctx, client, id, change.Create); err != nil {
				return o.reportServiceFailure(cmd, result, vSwitchTagReadbackError(err), true)
			}
		}
		result.Status = "succeeded"
		if row != nil {
			result.Resource = simpleListRow(row, management.VSwitches, fields)
		}
		return o.printServiceActionColumns(cmd, result, columns)
	}
	return cmd
}

func vSwitchBonding(iface string, tags []string) (mode, policy string, err error) {
	if iface == "" && len(tags) == 0 {
		return "", "", nil
	}
	if strings.TrimSpace(iface) == "" || len(tags) != 1 {
		return "", "", output.Failure(output.Usage, "A physical interface and one uplink bonding system tag must be supplied together.")
	}
	parts := strings.Split(tags[0], "::")
	if len(parts) != 4 || parts[0] != "uplink" || parts[1] != "bonding" || strings.TrimSpace(parts[3]) == "" {
		return "", "", output.Failure(output.Usage, "Expected uplink::bonding::<mode>::<hash-policy>.")
	}
	switch parts[2] {
	case "active-backup":
		return parts[2], "null", nil
	case "802.3ad":
		if parts[3] == "layer2" || parts[3] == "layer2+3" || parts[3] == "layer3+4" {
			return parts[2], parts[3], nil
		}
	}
	return "", "", output.Failure(output.Usage, "Use active-backup or 802.3ad with an allowed LACP hash policy.")
}

func verifyVSwitchTags(ctx context.Context, client *management.InventoryClient, id string, created param.CreateL2VirtualSwitchParam) error {
	if len(created.SystemTags) > 0 {
		tag := created.SystemTags[0]
		params := param.NewQueryParam()
		params.AddQ("resourceUuid=" + id).AddQ("resourceType=L2NetworkVO").AddQ("tag=" + tag).Limit(2).ReplyWithCount(true)
		page, err := client.Page(ctx, management.SystemTags, &params)
		if err != nil {
			return err
		}
		if *page.Total != 1 || len(page.Items) != 1 || !strings.EqualFold(page.Items[0].Text("resourceUuid"), id) ||
			page.Items[0].Text("resourceType") != "L2NetworkVO" || page.Items[0].Text("tag") != tag {
			return output.Failure(output.Conflict, "The vSwitch does not have the expected uplink bonding system tag.")
		}
	}
	if len(created.Params.TagUuids)+len(created.UserTags) == 0 {
		return nil
	}
	return verifyResourceTagBindings(ctx, client, id, []string{"L2NetworkVO", "L2VirtualSwitchNetworkVO"}, created.Params.TagUuids, created.UserTags)
}

func vSwitchTagReadbackError(err error) error {
	return &output.Error{Code: output.Describe(err).Code, Phase: "resource",
		Message: "The vSwitch creation is unconfirmed. Query the same vSwitch and its tags before retrying."}
}

func resolveNativeSwitch(ctx context.Context, cli *management.InventoryClient, selector string, exact bool) (management.Inventory, error) {
	row, err := cli.Resolve(ctx, management.VSwitches, selector, exact)
	if err != nil {
		return nil, err
	}
	if !management.IsUUID(selector) && !exact {
		row, err = cli.Get(ctx, management.VSwitches, row.Text("uuid"))
		if err != nil {
			return nil, err
		}
	}
	base, err := cli.Get(ctx, management.L2Networks, row.Text("uuid"))
	if err != nil {
		return nil, err
	}
	_, validMode := row["isDistributed"].(bool)
	if row.Text("type") != "virtualSwitch" || base.Text("type") != "virtualSwitch" || !validMode ||
		!management.IsUUID(row.Text("zoneUuid")) || !strings.EqualFold(base.Text("zoneUuid"), row.Text("zoneUuid")) {
		return nil, output.Failure(output.Conflict, "The native vSwitch and L2 record disagree on identity, type or zone.")
	}
	native, err := switchClusters(row)
	if err != nil {
		return nil, err
	}
	l2, err := switchClusters(base)
	if err != nil {
		return nil, err
	}
	if !slices.Equal(native, l2) {
		return nil, output.Failure(output.Conflict, "The vSwitch and L2 record report different clusters.")
	}
	return row, nil
}

func switchClusters(row management.Inventory) ([]string, error) {
	clusters, err := networkUUIDList(row["attachedClusterUuids"])
	if err != nil {
		return nil, err
	}
	slices.Sort(clusters)
	if len(slices.Compact(slices.Clone(clusters))) != len(clusters) {
		return nil, output.Failure(output.API, "The switch cluster list contains duplicate UUIDs.")
	}
	return clusters, nil
}

func switchMetadataMatches(row management.Inventory, update param.UpdateL2NetworkParamDetail) bool {
	return (update.Name == "" || row.Text("name") == update.Name) &&
		(update.Description == nil || row.Text("description") == *update.Description)
}

func checkSwitchDeletion(ctx context.Context, cli *management.InventoryClient, row management.Inventory, clusters []string) error {
	if len(clusters) != 0 {
		return output.Failure(output.Conflict, "Detach the vSwitch from its clusters before deleting it.")
	}
	switch list := row["attachedHostRefs"].(type) {
	case nil:
	case []any:
		if len(list) != 0 {
			return output.Failure(output.Conflict, "Detach the vSwitch from its hosts before deleting it.")
		}
	default:
		return output.Failure(output.API, "The vSwitch host references have an invalid shape.")
	}
	for _, resource := range []string{management.PortGroups, management.L2PortGroups} {
		if err := requireNoServiceReferences(ctx, cli, resource, "vSwitchUuid="+row.Text("uuid")); err != nil {
			return err
		}
	}
	return nil
}

func readSwitchBacking(ctx context.Context, cli *management.InventoryClient, row management.Inventory) (map[string][]string, error) {
	id, zone := row.Text("uuid"), row.Text("zoneUuid")
	children, err := queryScopedRows(ctx, cli, management.L2PortGroups, "vSwitchUuid="+id)
	if err != nil {
		return nil, err
	}
	groups := make(map[string][]string, len(children))
	for _, child := range children {
		if child.Text("type") != "portGroup" || !strings.EqualFold(child.Text("vSwitchUuid"), id) ||
			!strings.EqualFold(child.Text("zoneUuid"), zone) || strings.EqualFold(child.Text("uuid"), id) {
			return nil, output.Failure(output.Conflict, "An L2 port group has a different parent, type or zone.")
		}
		clusters, err := switchClusters(child)
		if err != nil {
			return nil, err
		}
		groups[strings.ToLower(child.Text("uuid"))] = clusters
	}
	return groups, nil
}

func checkSwitchDetach(ctx context.Context, cli *management.InventoryClient, row management.Inventory, cluster string, backing map[string][]string) error {
	id := row.Text("uuid")
	groups, err := queryScopedRows(ctx, cli, management.PortGroups, "vSwitchUuid="+id)
	if err != nil {
		return err
	}
	for _, group := range groups {
		l2 := strings.ToLower(group.Text("l2NetworkUuid"))
		if _, ok := backing[l2]; !ok || !strings.EqualFold(group.Text("vSwitchUuid"), id) || group.Text("type") != "portGroup" {
			return output.Failure(output.Conflict, "A native port group has a different parent or unknown backing L2 network.")
		}
		if err := requireNoServiceReferences(ctx, cli, management.NICs, "l3NetworkUuid="+group.Text("uuid"), "vmInstance.clusterUuid="+cluster); err != nil {
			return err
		}
	}
	for l2 := range backing {
		if err := requireNoClusterKernelInterfaces(ctx, cli, l2, cluster); err != nil {
			return err
		}
	}
	return nil
}

func requireNoClusterKernelInterfaces(ctx context.Context, cli *management.InventoryClient, l2, cluster string) error {
	interfaces, err := queryScopedRows(ctx, cli, management.HostKernelInterfaces, "l2NetworkUuid="+l2)
	if err != nil {
		return err
	}
	for _, iface := range interfaces {
		if !strings.EqualFold(iface.Text("l2NetworkUuid"), l2) {
			return output.Failure(output.Conflict, "A kernel interface reports a different L2 network.")
		}
		host, err := cli.Get(ctx, management.Hosts, iface.Text("hostUuid"))
		if err != nil {
			return err
		}
		if !management.IsUUID(host.Text("clusterUuid")) || strings.EqualFold(host.Text("clusterUuid"), cluster) {
			return output.Failure(output.Conflict, "A host kernel interface still uses the L2 network in the cluster.")
		}
	}
	return nil
}

func switchClusterMatch(before, after []string, cluster string, attach bool) bool {
	unchanged := slices.DeleteFunc(slices.Clone(before), func(id string) bool { return id == cluster })
	if attach {
		unchanged = append(unchanged, cluster)
		slices.Sort(unchanged)
	}
	return slices.Equal(unchanged, after)
}

func switchGroupsMatch(before, after map[string][]string, cluster string, attach bool) bool {
	if len(before) != len(after) {
		return false
	}
	for id, prior := range before {
		observed, ok := after[id]
		if !ok || !switchClusterMatch(prior, observed, cluster, attach) {
			return false
		}
	}
	return true
}

func recheckVSwitchMutation(ctx context.Context, cli *management.InventoryClient, operation string, previous management.Inventory, before []string, groups map[string][]string, cluster string) error {
	current, err := resolveNativeSwitch(ctx, cli, previous.Text("uuid"), true)
	if err != nil {
		return err
	}
	clusters, err := switchClusters(current)
	if err != nil {
		return err
	}
	if !strings.EqualFold(current.Text("zoneUuid"), previous.Text("zoneUuid")) || !slices.Equal(before, clusters) {
		return output.Failure(output.Conflict, "The vSwitch zone or cluster relationships changed during confirmation.")
	}
	if operation == "delete" {
		return checkSwitchDeletion(ctx, cli, current, clusters)
	}
	observed, err := readSwitchBacking(ctx, cli, current)
	if err != nil {
		return err
	}
	if !switchGroupsMatch(groups, observed, "", false) {
		return output.Failure(output.Conflict, "The vSwitch port group relationships changed during confirmation.")
	}
	if operation == "detach-cluster" {
		return checkSwitchDetach(ctx, cli, current, cluster, observed)
	}
	return nil
}

func verifySwitchChange(ctx context.Context, cli *management.InventoryClient, operation, id string, change management.L2NetworkChange, prior management.Inventory, before []string, groups map[string][]string) (management.Inventory, error) {
	if operation == "delete" {
		for _, resource := range []string{management.VSwitches, management.L2Networks} {
			_, err := cli.Get(ctx, resource, id)
			if err == nil {
				return nil, output.Failure(output.Conflict, "The deleted vSwitch remains visible.")
			}
			if output.Describe(err).Code != output.NotFound {
				return nil, err
			}
		}
		_, err := cli.Get(ctx, management.Zones, prior.Text("zoneUuid"))
		return nil, err
	}
	row, err := resolveNativeSwitch(ctx, cli, id, true)
	if err != nil {
		return nil, err
	}
	after, err := switchClusters(row)
	if err != nil {
		return nil, err
	}
	zone := prior.Text("zoneUuid")
	metadata := change.Update
	if operation == "create" {
		created := change.Create.Params
		zone, metadata.Name = created.ZoneUuid, created.Name
		if row.Text("vSwitchType") != *created.VSwitchType || row["isDistributed"] != *created.IsDistributed ||
			created.PhysicalInterface != nil && row.Text("physicalInterface") != *created.PhysicalInterface {
			return nil, output.Failure(output.Conflict, "The vSwitch did not retain the requested backend, mode or uplink.")
		}
	} else if row.Text("vSwitchType") != prior.Text("vSwitchType") || row["isDistributed"] != prior["isDistributed"] ||
		row.Text("physicalInterface") != prior.Text("physicalInterface") {
		return nil, output.Failure(output.Conflict, "The vSwitch backend, mode or uplink changed outside the requested action.")
	}
	if !strings.EqualFold(row.Text("zoneUuid"), zone) || !switchMetadataMatches(row, metadata) {
		return nil, output.Failure(output.Conflict, "The vSwitch zone or metadata differs from the requested state.")
	}
	if change.Cluster == "" {
		if !slices.Equal(before, after) {
			return nil, output.Failure(output.Conflict, "The vSwitch cluster list changed outside the requested action.")
		}
		return row, nil
	}
	childClusters, err := readSwitchBacking(ctx, cli, row)
	if err != nil {
		return nil, err
	}
	attach := operation == "attach-cluster"
	if !switchClusterMatch(before, after, change.Cluster, attach) || !switchGroupsMatch(groups, childClusters, change.Cluster, attach) {
		return nil, output.Failure(output.Conflict, "The cluster binding is incomplete on the vSwitch or a backing port group.")
	}
	cluster, err := cli.Get(ctx, management.Clusters, change.Cluster)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(cluster.Text("zoneUuid"), zone) {
		return nil, output.Failure(output.Conflict, "The cluster reports a different parent zone.")
	}
	return row, nil
}
