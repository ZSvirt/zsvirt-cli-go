package management

import (
	"context"
	"strings"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/jsonutils"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

const (
	SecurityGroups      = "v1/security-groups"
	SecurityGroupRules  = "v1/security-groups/rules"
	SecurityGroupNICs   = "v1/security-groups/vm-instances/nics"
	VIPs                = "v1/vips"
	EIPs                = "v1/eips"
	PortForwardingRules = "v1/port-forwarding"
)

type NetworkServiceChange struct {
	Resource    string
	Operation   string
	ID          string
	Name        string
	Description *string
	TagIDs      []string
	Tags        param.BaseParam
	NetworkID   string
	IPVersion   *int
	RangeID     *string
	RequiredIP  *string
	Allocator   *string
	VIPID       string
	NICID       string
	UsedIP      *string
	Forwarding  param.CreatePortForwardingRuleParamDetail
}

type serviceResourceSubmitter interface {
	SubmitCreateSecurityGroup(context.Context, param.CreateSecurityGroupParam) (string, jsonutils.JSONObject, error)
	SubmitUpdateSecurityGroup(context.Context, string, param.UpdateSecurityGroupParam) (string, jsonutils.JSONObject, error)
	SubmitDeleteSecurityGroup(context.Context, string) (string, jsonutils.JSONObject, error)
	SubmitCreateVip(context.Context, param.CreateVipParam, *int) (string, jsonutils.JSONObject, error)
	SubmitUpdateVip(context.Context, string, param.UpdateVipParam) (string, jsonutils.JSONObject, error)
	SubmitDeleteVip(context.Context, string) (string, jsonutils.JSONObject, error)
	SubmitCreateEip(context.Context, param.CreateEipParam) (string, jsonutils.JSONObject, error)
	SubmitUpdateEip(context.Context, string, param.UpdateEipParam) (string, jsonutils.JSONObject, error)
	SubmitDeleteEip(context.Context, string) (string, jsonutils.JSONObject, error)
	SubmitCreatePortForwardingRule(context.Context, param.CreatePortForwardingRuleParam) (string, jsonutils.JSONObject, error)
	SubmitDeletePortForwardingRule(context.Context, string) (string, jsonutils.JSONObject, error)
}

func (c *InventoryClient) ChangeNetworkServiceResource(ctx context.Context, change NetworkServiceChange) (MutationOutcome, error) {
	if !IsUUID(change.ID) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected an exact network service resource UUID.")
	}
	sdk, ok := any(c.sdk).(serviceResourceSubmitter)
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK network service receipts.")
	}
	location, reply, err := submitServiceResource(ctx, sdk, change)
	return c.completeMutation(ctx, change.ID, "Network service "+change.Operation, change.Operation == "delete", location, reply, err)
}

func submitServiceResource(ctx context.Context, sdk serviceResourceSubmitter, c NetworkServiceChange) (string, jsonutils.JSONObject, error) {
	switch c.Resource + "/" + c.Operation {
	case SecurityGroups + "/create":
		return sdk.SubmitCreateSecurityGroup(ctx, param.CreateSecurityGroupParam{BaseParam: c.Tags, Params: param.CreateSecurityGroupParamDetail{
			Name: c.Name, Description: c.Description, IpVersion: c.IPVersion, ResourceUuid: &c.ID, TagUuids: c.TagIDs,
		}})
	case SecurityGroups + "/update":
		return sdk.SubmitUpdateSecurityGroup(ctx, c.ID, param.UpdateSecurityGroupParam{Params: param.UpdateSecurityGroupParamDetail{Name: c.Name, Description: c.Description}})
	case SecurityGroups + "/delete":
		return sdk.SubmitDeleteSecurityGroup(ctx, c.ID)
	case VIPs + "/create":
		return sdk.SubmitCreateVip(ctx, param.CreateVipParam{BaseParam: c.Tags, Params: param.CreateVipParamDetail{
			Name: c.Name, Description: c.Description, L3NetworkUuid: c.NetworkID, RequiredIp: c.RequiredIP,
			IpRangeUuid: c.RangeID, AllocatorStrategy: c.Allocator, ResourceUuid: &c.ID, TagUuids: c.TagIDs,
		}}, c.IPVersion)
	case VIPs + "/update":
		return sdk.SubmitUpdateVip(ctx, c.ID, param.UpdateVipParam{Params: param.UpdateVipParamDetail{Name: c.Name, Description: c.Description}})
	case VIPs + "/delete":
		return sdk.SubmitDeleteVip(ctx, c.ID)
	case EIPs + "/create":
		request := param.CreateEipParamDetail{Name: c.Name, Description: c.Description, VipUuid: c.VIPID,
			UsedIpUuid: c.UsedIP, ResourceUuid: &c.ID, TagUuids: c.TagIDs}
		if c.NICID != "" {
			request.VmNicUuid = &c.NICID
		}
		return sdk.SubmitCreateEip(ctx, param.CreateEipParam{BaseParam: c.Tags, Params: request})
	case EIPs + "/update":
		return sdk.SubmitUpdateEip(ctx, c.ID, param.UpdateEipParam{Params: param.UpdateEipParamDetail{Name: c.Name, Description: c.Description}})
	case EIPs + "/delete":
		return sdk.SubmitDeleteEip(ctx, c.ID)
	case PortForwardingRules + "/create":
		request := c.Forwarding
		request.Name, request.Description, request.ResourceUuid, request.TagUuids = c.Name, c.Description, &c.ID, c.TagIDs
		return sdk.SubmitCreatePortForwardingRule(ctx, param.CreatePortForwardingRuleParam{BaseParam: c.Tags, Params: request})
	case PortForwardingRules + "/delete":
		return sdk.SubmitDeletePortForwardingRule(ctx, c.ID)
	default:
		return "", nil, output.Failure(output.Usage, "Unsupported network service action.")
	}
}

func (c *InventoryClient) ChangePortForwardingBinding(ctx context.Context, id, nic string, attach bool) (MutationOutcome, error) {
	if !IsUUID(id) || !IsUUID(nic) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected exact forwarding rule and NIC UUIDs.")
	}
	sdk, ok := any(c.sdk).(interface {
		SubmitAttachPortForwardingRule(context.Context, string, string, param.AttachPortForwardingRuleParam) (string, jsonutils.JSONObject, error)
		SubmitDetachPortForwardingRule(context.Context, string) (string, jsonutils.JSONObject, error)
	})
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK port forwarding receipts.")
	}
	if attach {
		location, raw, err := sdk.SubmitAttachPortForwardingRule(ctx, id, nic, param.AttachPortForwardingRuleParam{})
		return c.completeMutation(ctx, id, "Port forwarding attach", false, location, raw, err)
	}
	location, raw, err := sdk.SubmitDetachPortForwardingRule(ctx, id)
	return c.completeMutation(ctx, id, "Port forwarding detach", false, location, raw, err)
}

func (c *InventoryClient) CheckPortForwardingCandidate(ctx context.Context, rule, nic string) error {
	if !IsUUID(rule) || !IsUUID(nic) {
		return output.Failure(output.Usage, "Expected exact forwarding rule and NIC UUIDs.")
	}
	params := param.NewQueryParam()
	return c.requireInventoryCandidate(ctx, PortForwardingRules+"/"+rule+"/vm-instances/candidate-nics", nic, &params)
}

func (c *InventoryClient) ChangeEIPBinding(ctx context.Context, id, nic string, usedIP *string, attach bool) (MutationOutcome, error) {
	if !IsUUID(id) || !IsUUID(nic) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected exact EIP and NIC UUIDs.")
	}
	sdk, ok := any(c.sdk).(interface {
		SubmitAttachEip(context.Context, string, string, param.AttachEipParam) (string, jsonutils.JSONObject, error)
		SubmitDetachEip(context.Context, string) (string, jsonutils.JSONObject, error)
	})
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK EIP binding receipts.")
	}
	if attach {
		location, raw, err := sdk.SubmitAttachEip(ctx, id, nic, param.AttachEipParam{Params: param.AttachEipParamDetail{UsedIpUuid: usedIP}})
		return c.completeMutation(ctx, id, "EIP attach", false, location, raw, err)
	}
	location, raw, err := sdk.SubmitDetachEip(ctx, id)
	return c.completeMutation(ctx, id, "EIP detach", false, location, raw, err)
}

func (c *InventoryClient) CheckEIPCandidate(ctx context.Context, eip, nic, vm string) error {
	if !IsUUID(eip) || !IsUUID(nic) || !IsUUID(vm) {
		return output.Failure(output.Usage, "Expected exact EIP, NIC and VM UUIDs.")
	}
	params := param.NewQueryParam()
	params.Set("vmUuid", vm)
	params.Limit(100)
	path := EIPs + "/" + eip + "/vm-instances/candidate-nics"
	for start := 0; ; {
		params.Start(start)
		var document *jsonutils.JSONDict
		if err := c.sdk.ListWithRespKey(ctx, path, "", &params, &document); err != nil {
			return apiError(ctx, err)
		}
		if _, _, err := parseMutationResponse(document, "EIP candidate query"); err != nil {
			return err
		}
		var page struct {
			Inventories []Inventory `json:"inventories"`
			Start       int         `json:"start"`
			More        bool        `json:"more"`
		}
		if err := decodeDocument(document, &page); err != nil || page.Inventories == nil {
			return output.Failure(output.API, "The EIP candidate query omitted valid inventories.")
		}
		var found bool
		for _, row := range page.Inventories {
			id := row.Text("uuid")
			if !IsUUID(id) {
				return output.Failure(output.API, "An EIP candidate omitted its NIC UUID.")
			}
			if strings.EqualFold(id, nic) {
				if !strings.EqualFold(row.Text("vmInstanceUuid"), vm) {
					return output.Failure(output.Conflict, "The candidate NIC reports a different owner VM.")
				}
				found = true
			}
		}
		if found {
			return nil
		}
		if !page.More {
			return output.Failure(output.Conflict, "The selected NIC is absent from the EIP candidates.")
		}
		if page.Start <= start {
			return output.Failure(output.API, "The EIP candidate cursor did not advance.")
		}
		start = page.Start
	}
}

type securityGroupSubmitter interface {
	SubmitAttachSecurityGroupToL3Network(context.Context, string, string) (string, jsonutils.JSONObject, error)
	SubmitDetachSecurityGroupFromL3Network(context.Context, string, string) (string, jsonutils.JSONObject, error)
	SubmitAddVmNicToSecurityGroup(context.Context, string, string) (string, jsonutils.JSONObject, error)
	SubmitRemoveVmNicFromSecurityGroup(context.Context, string, string) (string, jsonutils.JSONObject, error)
	SubmitAddSecurityGroupRule(context.Context, string, param.AddSecurityGroupRuleParam) (string, jsonutils.JSONObject, error)
	SubmitDeleteSecurityGroupRule(context.Context, string) (string, jsonutils.JSONObject, error)
}

func (c *InventoryClient) ChangeSecurityGroup(ctx context.Context, operation, group, target string, rule param.AddSecurityGroupRuleParamDetail) (MutationOutcome, error) {
	if !IsUUID(group) || operation != "add-rule" && !IsUUID(target) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected an exact security group and relationship target.")
	}
	sdk, ok := any(c.sdk).(securityGroupSubmitter)
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK security group receipts.")
	}
	var location string
	var raw jsonutils.JSONObject
	var err error
	var allowEmpty bool
	switch operation {
	case "attach-port-group":
		location, raw, err = sdk.SubmitAttachSecurityGroupToL3Network(ctx, group, target)
	case "detach-port-group":
		location, raw, err = sdk.SubmitDetachSecurityGroupFromL3Network(ctx, group, target)
	case "add-nic":
		allowEmpty = true
		location, raw, err = sdk.SubmitAddVmNicToSecurityGroup(ctx, group, target)
	case "remove-nic":
		allowEmpty = true
		location, raw, err = sdk.SubmitRemoveVmNicFromSecurityGroup(ctx, group, target)
	case "add-rule":
		location, raw, err = sdk.SubmitAddSecurityGroupRule(ctx, group, param.AddSecurityGroupRuleParam{Params: rule})
	case "delete-rule":
		allowEmpty = true
		location, raw, err = sdk.SubmitDeleteSecurityGroupRule(ctx, target)
	default:
		return MutationOutcome{}, output.Failure(output.Usage, "Unsupported security group action.")
	}
	return c.completeMutation(ctx, group, "Security group "+operation, allowEmpty, location, raw, err)
}
