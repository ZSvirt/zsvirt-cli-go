package management

import (
	"context"
	"strings"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/jsonutils"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

const HostKernelInterfaces = "v1/l3-networks/kernel-interfaces"
const L2PortGroups = "v1/l2-networks/port-group"

type PortGroupChange struct {
	Create param.CreatePortGroupParamDetail
	Update param.UpdatePortGroupParamDetail
	Tags   param.BaseParam
}

func (c *InventoryClient) ChangePortGroup(ctx context.Context, operation, id, parent, oldL2 string, change PortGroupChange) (MutationOutcome, error) {
	if !IsUUID(id) || !IsUUID(parent) || operation != "create" && !IsUUID(oldL2) ||
		operation == "create" && (change.Create.ResourceUuid == nil || change.Create.VlanMode == nil || !strings.EqualFold(*change.Create.ResourceUuid, id) ||
			!strings.EqualFold(change.Create.VSwitchUuid, parent) || change.Create.L2NetworkUuid != nil &&
			(!IsUUID(oldL2) || !strings.EqualFold(*change.Create.L2NetworkUuid, oldL2))) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected exact port group and network UUIDs.")
	}
	submitter, ok := any(c.sdk).(interface {
		SubmitCreatePortGroup(context.Context, param.CreatePortGroupParam) (string, jsonutils.JSONObject, error)
		SubmitUpdatePortGroup(context.Context, string, param.UpdatePortGroupParam) (string, jsonutils.JSONObject, error)
		SubmitDeletePortGroup(context.Context, string) (string, jsonutils.JSONObject, error)
	})
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK port group receipts.")
	}
	var location string
	var raw jsonutils.JSONObject
	var err error
	switch operation {
	case "create":
		location, raw, err = submitter.SubmitCreatePortGroup(ctx, param.CreatePortGroupParam{BaseParam: change.Tags, Params: change.Create})
	case "update":
		location, raw, err = submitter.SubmitUpdatePortGroup(ctx, id, param.UpdatePortGroupParam{Params: change.Update})
	case "delete":
		location, raw, err = submitter.SubmitDeletePortGroup(ctx, id)
	default:
		return MutationOutcome{}, output.Failure(output.Usage, "Unsupported port group operation.")
	}
	action := "Port group " + operation
	if outcome, err := c.completeMutation(ctx, id, action, operation == "delete", location, raw, err); err != nil {
		return outcome, err
	}
	row, err := c.Get(ctx, PortGroups, id)
	if operation == "delete" && output.Describe(err).Code == output.NotFound {
		if _, err := c.Get(ctx, VSwitches, parent); err != nil {
			return unknownMutation(output.Describe(err).Code, action, "resource")
		}
		return MutationOutcome{}, nil
	}
	if err != nil {
		return unknownMutation(output.Describe(err).Code, action, "resource")
	}
	if operation == "delete" || oldL2 != "" && !strings.EqualFold(row.Text("l2NetworkUuid"), oldL2) {
		return unknownMutation(output.Conflict, action, "resource")
	}
	if err := c.CheckPortGroupParent(ctx, row, parent); err != nil {
		return unknownMutation(output.Describe(err).Code, action, "resource")
	}
	metadata := change.Update
	if operation == "create" {
		metadata = param.UpdatePortGroupParamDetail{
			Name: change.Create.Name, Description: change.Create.Description, DnsDomain: change.Create.DnsDomain, Category: change.Create.Category,
		}
		if change.Create.Category != nil {
			metadata.System = &change.Create.System
		}
		vlan, valid := row["vlanId"].(int64)
		if !valid || vlan != int64(change.Create.Vlan) || row.Text("vlanMode") != *change.Create.VlanMode {
			return unknownMutation(output.Conflict, action, "resource")
		}
		if change.Create.VlanRanges != nil && row.Text("vlanRanges") != *change.Create.VlanRanges ||
			change.Create.L2NetworkUuid != nil && change.Create.VlanRanges == nil && row.Text("vlanRanges") != "" ||
			change.Create.IpVersion != nil && row["ipVersion"] != int64(*change.Create.IpVersion) ||
			change.Create.EnableIPAM != nil && row["enableIPAM"] != *change.Create.EnableIPAM {
			return unknownMutation(output.Conflict, action, "resource")
		}
	}
	if !PortGroupMetadataMatches(row, metadata) {
		return unknownMutation(output.Conflict, action, "resource")
	}
	return MutationOutcome{Inventory: row}, nil
}

func (c *InventoryClient) CheckPortGroupParent(ctx context.Context, group Inventory, parent string) error {
	id, l2ID := group.Text("uuid"), group.Text("l2NetworkUuid")
	if group.Text("type") != "portGroup" || !strings.EqualFold(group.Text("vSwitchUuid"), parent) ||
		!IsUUID(l2ID) || strings.EqualFold(l2ID, id) || strings.EqualFold(l2ID, parent) {
		return output.Failure(output.Conflict, "The native port group does not identify the selected vSwitch and its distinct L2 network.")
	}
	l2, err := c.Get(ctx, L2PortGroups, l2ID)
	if err != nil {
		return err
	}
	vlan, valid := l2["vlanId"].(int64)
	if !valid || !strings.EqualFold(l2.Text("vSwitchUuid"), parent) || l2.Text("type") != "portGroup" ||
		vlan != group["vlanId"] || l2.Text("vlanMode") != group.Text("vlanMode") ||
		l2.Text("vlanRanges") != group.Text("vlanRanges") {
		return output.Failure(output.Conflict, "The port group and its L2 network report different vSwitch or VLAN settings.")
	}
	return nil
}

func PortGroupMetadataMatches(row Inventory, change param.UpdatePortGroupParamDetail) bool {
	return (change.Name == "" || row.Text("name") == change.Name) &&
		(change.Description == nil || row.Text("description") == *change.Description) &&
		(change.DnsDomain == nil || row.Text("dnsDomain") == *change.DnsDomain) &&
		(change.Category == nil || row.Text("category") == *change.Category) &&
		(change.System == nil || row["system"] == *change.System)
}
