package command

import (
	"context"
	"strings"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

var basicL3Fields = strings.Fields("uuid name type l2NetworkUuid zoneUuid state description dnsDomain system category ipVersion enableIPAM")

func basicL3Backing(row management.Inventory) bool {
	return row.Text("type") == vlanNetworkType || row.Text("type") == "L2NoVlanNetwork"
}

func (o *options) changeBasicL3Network(ctx context.Context, cmd *cobra.Command, cli *management.InventoryClient, contextName string, request portGroupResult, params management.PortGroupChange, backing, current management.Inventory, columns []string, preview, yes bool) error {
	operation, id := request.Operation, request.UUID
	create := operation == "create"
	if create {
		if err := cli.RequireBasicL3NetworkType(ctx); err != nil {
			return err
		}
	} else {
		var err error
		backing, err = readBasicL3Backing(ctx, cli, current)
		if err != nil {
			return err
		}
	}
	l2, zone := backing.Text("uuid"), backing.Text("zoneUuid")
	if !basicL3Backing(backing) || !management.IsUUID(l2) || !management.IsUUID(zone) || strings.EqualFold(l2, id) {
		return output.Failure(output.Conflict, "A basic L3 requires a distinct standalone L2 network with an exact zone.")
	}
	if err := checkBasicL3Mutation(ctx, cli, operation, id, l2, zone, current, params.Update); err != nil {
		return err
	}
	change := management.BasicL3Change{Update: param.UpdateL3NetworkParamDetail(params.Update)}
	metadata := params.Update
	if create {
		input := params.Create
		kind := management.BasicL3NetworkType
		change.Create = param.CreateL3NetworkParam{BaseParam: params.Tags, Params: param.CreateL3NetworkParamDetail{
			Name: input.Name, Description: input.Description, Type: &kind, L2NetworkUuid: l2,
			Category: input.Category, IpVersion: input.IpVersion, System: input.System, DnsDomain: input.DnsDomain,
			EnableIPAM: input.EnableIPAM, ResourceUuid: input.ResourceUuid, TagUuids: input.TagUuids,
		}}
		metadata = param.UpdatePortGroupParamDetail{
			Name: input.Name, Description: input.Description, DnsDomain: input.DnsDomain, Category: input.Category, System: &input.System,
		}
		delete(request.Changes, "vlan")
		delete(request.Changes, "vlanMode")
	}
	request.Changes["type"], request.Changes["zoneUuid"], request.Changes["l2NetworkUuid"] = management.BasicL3NetworkType, zone, l2
	result := serviceActionResult{Operation: operation, Kind: "l3-network", UUID: id, Status: "skipped", Target: request.Changes}
	if columns != nil {
		result.Resource = projectMetadataPreview(management.L3Networks, current, result.Target, basicL3Fields)
	}
	if preview || operation == "update" && management.PortGroupMetadataMatches(current, params.Update) {
		return o.printServiceActionColumns(cmd, result, columns)
	}
	confirmed, err := confirmServiceAction(ctx, cmd, operation, contextName, "basic L3 network "+id+" on L2 "+l2+" in zone "+zone, yes)
	if err != nil {
		return err
	}
	if !confirmed {
		return o.printServiceActionColumns(cmd, result, columns)
	}
	if !yes {
		if err := verifyBasicL3Backing(ctx, cli, l2, zone, backing.Text("type")); err != nil {
			return err
		}
		observed := current
		if !create {
			observed, err = cli.Get(ctx, management.L3Networks, id)
			if err != nil {
				return err
			}
		}
		if err := checkBasicL3Mutation(ctx, cli, operation, id, l2, zone, observed, params.Update); err != nil {
			return err
		}
	}
	outcome, err := cli.ChangeBasicL3Network(ctx, operation, id, change)
	if err != nil {
		if create && !outcome.Unknown {
			if readErr := requireUnusedResource(ctx, cli, management.L3Networks, id); readErr != nil {
				return o.reportServiceFailure(cmd, result, serviceReadbackError(readErr), true)
			}
		}
		return o.reportServiceFailure(cmd, result, err, outcome.Unknown)
	}
	if err := verifyBasicL3Backing(ctx, cli, l2, zone, backing.Text("type")); err != nil {
		return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
	}
	if operation == "delete" {
		if err := requireUnusedResource(ctx, cli, management.L3Networks, id); err != nil {
			return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
		}
	} else {
		row, err := cli.Get(ctx, management.L3Networks, id)
		if err != nil {
			return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
		}
		if !basicL3Scope(row, l2, zone) || !management.PortGroupMetadataMatches(row, metadata) ||
			params.Create.IpVersion != nil && row["ipVersion"] != int64(*params.Create.IpVersion) ||
			params.Create.EnableIPAM != nil && row["enableIPAM"] != *params.Create.EnableIPAM {
			err := output.Failure(output.Conflict, "The L3 network readback differs from the requested scope or properties.")
			return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
		}
		if len(params.Create.TagUuids)+len(params.Tags.UserTags) > 0 {
			if err := verifyResourceTagBindings(ctx, cli, id, []string{"L3NetworkVO"}, params.Create.TagUuids, params.Tags.UserTags); err != nil {
				return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
			}
		}
		result.Resource = simpleListRow(row, management.L3Networks, basicL3Fields)
	}
	result.Status = "succeeded"
	return o.printServiceActionColumns(cmd, result, columns)
}

func checkBasicL3Mutation(ctx context.Context, cli *management.InventoryClient, operation, id, l2, zone string, row management.Inventory, update param.UpdatePortGroupParamDetail) error {
	if operation == "create" {
		return requireUnusedResource(ctx, cli, management.L3Networks, id)
	}
	if !basicL3Scope(row, l2, zone) {
		return output.Failure(output.Conflict, "The basic L3 network and its backing L2 disagree on identity or zone.")
	}
	if operation == "update" {
		return checkL3SystemUpdate(row, update)
	}
	system, known := row["system"].(bool)
	if !known {
		return output.Failure(output.API, "The L3 resource omitted its system classification.")
	}
	if system || row.Text("category") == "System" {
		return output.Failure(output.Conflict, "The selected basic L3 is a system network.")
	}
	for _, resource := range []string{management.NICs, management.HostKernelInterfaces, management.VIPs} {
		if err := requireNoServiceReferences(ctx, cli, resource, "l3NetworkUuid="+id); err != nil {
			return err
		}
	}
	return nil
}

func basicL3Scope(row management.Inventory, l2, zone string) bool {
	return row.Text("type") == management.BasicL3NetworkType && strings.EqualFold(row.Text("l2NetworkUuid"), l2) &&
		strings.EqualFold(row.Text("zoneUuid"), zone)
}

func readBasicL3Backing(ctx context.Context, cli *management.InventoryClient, row management.Inventory) (management.Inventory, error) {
	l2, zone := row.Text("l2NetworkUuid"), row.Text("zoneUuid")
	if !management.IsUUID(l2) || !management.IsUUID(zone) || strings.EqualFold(l2, row.Text("uuid")) {
		return nil, output.Failure(output.Conflict, "The basic L3 network has no distinct backing L2 and zone.")
	}
	backing, err := cli.Get(ctx, management.L2Networks, l2)
	if err != nil {
		return nil, err
	}
	if !basicL3Backing(backing) || !strings.EqualFold(backing.Text("zoneUuid"), zone) {
		return nil, output.Failure(output.Conflict, "The basic L3 network and its backing L2 disagree on type or zone.")
	}
	return backing, nil
}

func verifyBasicL3Backing(ctx context.Context, cli *management.InventoryClient, l2, zone, kind string) error {
	backing, err := cli.Get(ctx, management.L2Networks, l2)
	if err != nil {
		return err
	}
	if backing.Text("type") != kind || !strings.EqualFold(backing.Text("zoneUuid"), zone) {
		return output.Failure(output.Conflict, "The backing L2 type or zone changed.")
	}
	return nil
}
