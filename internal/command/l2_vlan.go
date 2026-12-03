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

const vlanNetworkType = "L2VlanNetwork"

var vlanNetworkFields = strings.Fields("uuid name description type zoneUuid vlan physicalInterface vSwitchType attachedClusterUuids virtualNetworkId")

func (o *options) createVLANNetworkCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "l2-network <name>", Short: "Create a standalone L2 VLAN network", Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	zone := flags.String("zone", "", "Zone name or UUID")
	id := flags.String("resource-uuid", "", "New L2 network UUID (generated when omitted)")
	vlan := flags.Int("vlan", 0, "VLAN from 1 through 4094")
	iface := flags.String("physical-interface", "", "Physical interface for the standalone VLAN")
	backend := flags.String("vswitch-type", "LinuxBridge", "Switch backend (LinuxBridge, OvsDpdk or MacVlan)")
	kind := flags.String("type", vlanNetworkType, "Network type (L2VlanNetwork)")
	description := flags.StringP("description", "d", "", "Network description")
	tagIDs := flags.StringSlice("tag", nil, "Existing tag pattern UUIDs")
	var tags param.BaseParam
	flags.StringSliceVar(&tags.UserTags, "user-tag", nil, "User tags")
	flags.StringSliceVar(&tags.SystemTags, "system-tag", nil, "System tags")
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for lookup, submission and readback")
	preview := flags.Bool("dry-run", false, "Verify the proposed VLAN without writing")
	yes := flags.BoolP("yes", "y", false, "Confirm VLAN creation")

	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if strings.TrimSpace(args[0]) == "" || strings.TrimSpace(*zone) == "" || strings.TrimSpace(*iface) == "" ||
			*vlan < 1 || *vlan > 4094 || *kind != vlanNetworkType || *timeout <= 0 {
			return output.Failure(output.Usage, "Specify a name, zone, physical interface, VLAN from 1 through 4094, L2VlanNetwork type and positive timeout.")
		}
		if !slices.Contains([]string{"LinuxBridge", "OvsDpdk", "MacVlan"}, *backend) {
			return output.Failure(output.Usage, "Specify LinuxBridge, OvsDpdk or MacVlan for --vswitch-type.")
		}
		if err := validateTagInputs(*tagIDs, tags); err != nil {
			return err
		}
		resourceID := *id
		if !flags.Changed("resource-uuid") {
			var err error
			resourceID, err = newResourceUUID()
			if err != nil {
				return err
			}
		}
		if !management.IsUUID(resourceID) {
			return output.Failure(output.Usage, "Expected an exact new L2 network UUID.")
		}
		if err := o.requireConfirmation(cmd, "L2 VLAN creation", *preview, *yes); err != nil {
			return err
		}
		contextName, entry, err := o.selected()
		if err != nil {
			return err
		}
		client, err := management.NewInventoryClient(entry, *preview)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), *timeout)
		defer cancel()
		if err := client.RequireL2NetworkType(ctx, vlanNetworkType); err != nil {
			return err
		}
		selectedZone, err := client.Resolve(ctx, management.Zones, *zone, false)
		if err != nil {
			return err
		}
		zoneID := selectedZone.Text("uuid")
		if err := requireUnusedResource(ctx, client, management.L2Networks, resourceID); err != nil {
			return err
		}
		input := param.CreateL2VlanNetworkParam{BaseParam: tags, Params: param.CreateL2VlanNetworkParamDetail{
			Name: args[0], Description: pointerIfSet(*description), ZoneUuid: zoneID, ResourceUuid: &resourceID,
			Vlan: *vlan, PhysicalInterface: *iface, VSwitchType: backend, TagUuids: *tagIDs,
		}}
		tagCount := len(*tagIDs) + len(tags.UserTags) + len(tags.SystemTags)
		result := serviceActionResult{Operation: "create", Kind: "l2-network", UUID: resourceID, Status: "skipped",
			Target: management.Inventory{"name": args[0], "zoneUuid": zoneID, "type": vlanNetworkType,
				"vlan": *vlan, "physicalInterface": *iface, "vSwitchType": *backend, "tagCount": tagCount}}
		if *preview {
			return o.printServiceAction(cmd, result)
		}
		scope := fmt.Sprintf("L2 VLAN network %s in zone %s (VLAN %d on %s)", resourceID, zoneID, *vlan, *iface)
		confirmed, err := confirmServiceAction(ctx, cmd, "create", contextName, scope, *yes)
		if err != nil {
			return err
		}
		if !confirmed {
			return o.printServiceAction(cmd, result)
		}
		if !*yes {
			if _, err := client.Get(ctx, management.Zones, zoneID); err != nil {
				return err
			}
			if err := requireUnusedResource(ctx, client, management.L2Networks, resourceID); err != nil {
				return err
			}
		}
		outcome, err := client.ChangeL2Network(ctx, "create", "L2 VLAN", resourceID, management.L2NetworkChange{VLAN: &input})
		if err != nil {
			if tagCount != 0 && !outcome.Unknown {
				if readErr := requireUnusedResource(ctx, client, management.L2Networks, resourceID); readErr != nil {
					return o.reportServiceFailure(cmd, result, serviceReadbackError(readErr), true)
				}
			}
			return o.reportServiceFailure(cmd, result, err, outcome.Unknown)
		}
		row, err := readVLANNetwork(ctx, client, resourceID)
		if err != nil {
			return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
		}
		if row["vlan"] != int64(*vlan) || row.Text("physicalInterface") != *iface || row.Text("vSwitchType") != *backend ||
			!strings.EqualFold(row.Text("zoneUuid"), zoneID) || row.Text("name") != args[0] ||
			input.Params.Description != nil && row.Text("description") != *description {
			err := output.Failure(output.Conflict, "The new VLAN network does not match its requested identity and configuration.")
			return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
		}
		if len(*tagIDs)+len(tags.UserTags) > 0 {
			if err := verifyResourceTagBindings(ctx, client, resourceID, []string{"L2NetworkVO", "L2VlanNetworkVO"}, *tagIDs, tags.UserTags); err != nil {
				return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
			}
		}
		result.Status, result.Resource = "succeeded", simpleListRow(row, management.L2VLANs, vlanNetworkFields)
		return o.printServiceAction(cmd, result)
	}
	return cmd
}

func (o *options) changeVLANNetwork(ctx context.Context, cmd *cobra.Command, client *management.InventoryClient, operation, contextName, id string, change management.L2NetworkChange, target management.Inventory, columns []string, preview, yes bool) error {
	if provider := change.Attach.L2ProviderType; provider != nil && *provider != "LinuxBridge" {
		return output.Failure(output.Usage, "The standalone VLAN API accepts LinuxBridge as an explicit L2 provider.")
	}
	current, err := readVLANNetwork(ctx, client, id)
	if err != nil {
		return err
	}
	zone := current.Text("zoneUuid")
	before, err := switchClusters(current)
	if err != nil {
		return err
	}
	already := operation == "update" && switchMetadataMatches(current, change.Update)
	scope := "L2 VLAN network " + id + " in zone " + zone
	if change.Cluster != "" {
		if err := verifyVLANClusterZone(ctx, client, change.Cluster, zone); err != nil {
			return err
		}
		target["clusterUuid"] = change.Cluster
		if provider := change.Attach.L2ProviderType; provider != nil {
			target["l2ProviderType"] = *provider
		}
		already = slices.Contains(before, change.Cluster) == (operation == "attach-cluster")
		scope += " and cluster " + change.Cluster
	}
	target["zoneUuid"], target["vlan"], target["type"] = zone, current["vlan"], vlanNetworkType
	result := serviceActionResult{Operation: operation, Kind: "l2-network", UUID: id, Status: "skipped", Target: target}
	if columns != nil {
		result.Resource = projectMetadataPreview(management.L2VLANs, current, target, vlanNetworkFields)
	}
	if already {
		return o.printServiceActionColumns(cmd, result, columns)
	}
	if err := checkVLANMutationDependencies(ctx, client, operation, change.Cluster, current); err != nil {
		return err
	}
	if preview {
		return o.printServiceActionColumns(cmd, result, columns)
	}
	confirmed, err := confirmServiceAction(ctx, cmd, operation, contextName, scope, yes)
	if err != nil {
		return err
	}
	if !confirmed {
		return o.printServiceActionColumns(cmd, result, columns)
	}
	if !yes {
		observed, err := readVLANNetwork(ctx, client, id)
		if err != nil {
			return err
		}
		clusters, err := switchClusters(observed)
		if err != nil {
			return err
		}
		if !sameVLANScope(current, observed) || !slices.Equal(before, clusters) {
			return output.Failure(output.Conflict, "The selected VLAN network changed during confirmation.")
		}
		if change.Cluster != "" {
			if err := verifyVLANClusterZone(ctx, client, change.Cluster, zone); err != nil {
				return err
			}
		}
		if err := checkVLANMutationDependencies(ctx, client, operation, change.Cluster, observed); err != nil {
			return err
		}
	}
	outcome, err := client.ChangeL2Network(ctx, operation, "L2 VLAN", id, change)
	if err != nil {
		return o.reportServiceFailure(cmd, result, err, outcome.Unknown)
	}
	row, err := verifyVLANChange(ctx, client, operation, id, current, before, change)
	if err != nil {
		return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
	}
	result.Status = "succeeded"
	if row != nil {
		result.Resource = simpleListRow(row, management.L2VLANs, vlanNetworkFields)
	}
	return o.printServiceActionColumns(cmd, result, columns)
}

func verifyVLANClusterZone(ctx context.Context, client *management.InventoryClient, cluster, zone string) error {
	selected, err := client.Get(ctx, management.Clusters, cluster)
	if err != nil {
		return err
	}
	if !strings.EqualFold(selected.Text("zoneUuid"), zone) {
		return output.Failure(output.Conflict, "The cluster and VLAN network belong to different zones.")
	}
	return nil
}

func checkVLANMutationDependencies(ctx context.Context, client *management.InventoryClient, operation, cluster string, row management.Inventory) error {
	switch operation {
	case "delete":
		return checkVLANDeletion(ctx, client, row)
	case "detach-cluster":
		id := row.Text("uuid")
		networks, err := queryScopedRows(ctx, client, management.L3Networks, "l2NetworkUuid="+id)
		if err != nil {
			return err
		}
		for _, network := range networks {
			if !strings.EqualFold(network.Text("l2NetworkUuid"), id) {
				return output.Failure(output.Conflict, "An L3 network reports a different backing L2 network.")
			}
			if err := requireNoServiceReferences(ctx, client, management.NICs,
				"l3NetworkUuid="+network.Text("uuid"), "vmInstance.clusterUuid="+cluster); err != nil {
				return err
			}
		}
		return requireNoClusterKernelInterfaces(ctx, client, id, cluster)
	default:
		return nil
	}
}

func readVLANNetwork(ctx context.Context, client *management.InventoryClient, id string) (management.Inventory, error) {
	base, err := client.Get(ctx, management.L2Networks, id)
	if err != nil {
		return nil, err
	}
	if base.Text("type") != vlanNetworkType || !management.IsUUID(base.Text("zoneUuid")) {
		return nil, output.Failure(output.Conflict, "The L2 network is not a standalone VLAN in an identified zone.")
	}
	row, err := client.Get(ctx, management.L2VLANs, id)
	if err != nil {
		return nil, err
	}
	vlan, hasVLAN := row["vlan"].(int64)
	clusters, err := switchClusters(row)
	if err != nil {
		return nil, err
	}
	baseClusters, err := switchClusters(base)
	if err != nil {
		return nil, err
	}
	if row.Text("type") != vlanNetworkType || !strings.EqualFold(row.Text("zoneUuid"), base.Text("zoneUuid")) ||
		row.Text("physicalInterface") == "" || row.Text("physicalInterface") != base.Text("physicalInterface") ||
		row.Text("vSwitchType") == "" || row.Text("vSwitchType") != base.Text("vSwitchType") ||
		!hasVLAN || vlan < 1 || vlan > 4094 || !slices.Equal(clusters, baseClusters) {
		return nil, output.Failure(output.Conflict, "The L2 and VLAN inventories disagree on type, zone, backing interface or cluster membership.")
	}
	return row, nil
}

func sameVLANScope(prior, current management.Inventory) bool {
	return strings.EqualFold(prior.Text("zoneUuid"), current.Text("zoneUuid")) &&
		prior["vlan"] == current["vlan"] && prior.Text("physicalInterface") == current.Text("physicalInterface") &&
		prior.Text("vSwitchType") == current.Text("vSwitchType")
}

func checkVLANDeletion(ctx context.Context, client *management.InventoryClient, row management.Inventory) error {
	clusters, err := switchClusters(row)
	if err != nil {
		return err
	}
	hosts, _ := row["attachedHostRefs"].([]any)
	if len(clusters) > 0 || len(hosts) > 0 {
		return output.Failure(output.Conflict, "Detach the VLAN network from its clusters and hosts before deleting it.")
	}
	if row["attachedHostRefs"] != nil && hosts == nil {
		return output.Failure(output.API, "The VLAN host references have an invalid shape.")
	}
	for _, resource := range []string{management.L3Networks, management.HostKernelInterfaces} {
		if err := requireNoServiceReferences(ctx, client, resource, "l2NetworkUuid="+row.Text("uuid")); err != nil {
			return err
		}
	}
	return nil
}

func verifyVLANChange(ctx context.Context, client *management.InventoryClient, operation, id string, prior management.Inventory, before []string, change management.L2NetworkChange) (management.Inventory, error) {
	if operation == "delete" {
		for _, resource := range []string{management.L2Networks, management.L2VLANs} {
			if err := requireUnusedResource(ctx, client, resource, id); err != nil {
				return nil, err
			}
		}
		_, err := client.Get(ctx, management.Zones, prior.Text("zoneUuid"))
		return nil, err
	}
	row, err := readVLANNetwork(ctx, client, id)
	if err != nil {
		return nil, err
	}
	after, err := switchClusters(row)
	if err != nil {
		return nil, err
	}
	if !sameVLANScope(prior, row) || !switchMetadataMatches(row, change.Update) {
		return nil, output.Failure(output.Conflict, "The VLAN network readback differs from the expected scope or metadata.")
	}
	if !switchClusterMatch(before, after, change.Cluster, operation == "attach-cluster") {
		return nil, output.Failure(output.Conflict, "The VLAN cluster relationships differ from the requested state.")
	}
	if change.Cluster != "" {
		if err := verifyVLANClusterZone(ctx, client, change.Cluster, prior.Text("zoneUuid")); err != nil {
			return nil, err
		}
	}
	return row, nil
}
