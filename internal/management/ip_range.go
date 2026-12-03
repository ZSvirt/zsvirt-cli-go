package management

import (
	"context"
	"strings"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/jsonutils"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

const IPRanges = "v1/l3-networks/ip-ranges"
const UsedIPAddresses = "v1/l3-networks/ip-address"

type IPRangeChange struct {
	Interval  param.AddIpRangeParamDetail
	Tags      param.BaseParam
	CIDR      string
	IPv6Mode  string
	PrefixLen int
}

type ipRangeSubmitter interface {
	SubmitAddIpRange(context.Context, string, param.AddIpRangeParam) (string, jsonutils.JSONObject, error)
	SubmitAddIpRangeByNetworkCidr(context.Context, string, param.AddIpRangeByNetworkCidrParam) (string, jsonutils.JSONObject, error)
	SubmitDeleteIpRange(context.Context, string) (string, jsonutils.JSONObject, error)
}

type ipv6RangeSubmitter interface {
	SubmitAddIpv6Range(context.Context, string, param.AddIpv6RangeParam) (string, jsonutils.JSONObject, error)
	SubmitAddIpv6RangeByNetworkCidr(context.Context, string, param.AddIpv6RangeByNetworkCidrParam) (string, jsonutils.JSONObject, error)
}

func (c *InventoryClient) CreateIPRange(ctx context.Context, parent string, change IPRangeChange) ([]Inventory, MutationOutcome, error) {
	if !IsUUID(parent) {
		return nil, MutationOutcome{}, output.Failure(output.Usage, "Expected an exact L3 network UUID.")
	}
	submitter, ok := any(c.sdk).(ipRangeSubmitter)
	if !ok {
		return nil, MutationOutcome{}, output.Failure(output.General, "This build lacks SDK IP range receipts.")
	}
	var location string
	var raw jsonutils.JSONObject
	var err error
	params := change.Interval
	if change.IPv6Mode != "" {
		ipv6, ok := any(c.sdk).(ipv6RangeSubmitter)
		if !ok {
			return nil, MutationOutcome{}, output.Failure(output.General, "This build lacks SDK IPv6 range receipts.")
		}
		if change.CIDR == "" && params.Gateway == nil {
			return nil, MutationOutcome{}, output.Failure(output.Usage, "Specify a gateway for the IPv6 interval.")
		}
		location, raw, err = submitIPv6Range(ctx, ipv6, parent, change)
	} else if change.CIDR == "" {
		location, raw, err = submitter.SubmitAddIpRange(ctx, parent, param.AddIpRangeParam{BaseParam: change.Tags, Params: params})
	} else {
		cidr := param.AddIpRangeByNetworkCidrParamDetail{
			Name: params.Name, Description: params.Description, NetworkCidr: change.CIDR, Gateway: params.Gateway,
			IpRangeType: params.IpRangeType, ResourceUuid: params.ResourceUuid, TagUuids: params.TagUuids,
		}
		location, raw, err = submitter.SubmitAddIpRangeByNetworkCidr(ctx, parent, param.AddIpRangeByNetworkCidrParam{BaseParam: change.Tags, Params: cidr})
	}
	data, outcome, err := c.awaitMutation(ctx, "IP range creation", location, raw, err)
	if err != nil {
		return nil, outcome, err
	}
	rows := data.Inventories
	if len(rows) == 0 && data.Inventory != nil {
		rows = []Inventory{data.Inventory}
	}
	seen := make(map[string]bool, len(rows))
	for _, row := range rows {
		id := strings.ToLower(row.Text("uuid"))
		if !IsUUID(id) || seen[id] || !strings.EqualFold(row.Text("l3NetworkUuid"), parent) {
			outcome, failure := unknownMutation(output.API, "IP range creation", data.Phase)
			return nil, outcome, failure
		}
		seen[id] = true
	}
	if len(rows) == 0 || data.Inventory != nil && !seen[strings.ToLower(data.Inventory.Text("uuid"))] {
		outcome, failure := unknownMutation(output.API, "IP range creation", data.Phase)
		return nil, outcome, failure
	}
	return rows, MutationOutcome{}, nil
}

func submitIPv6Range(ctx context.Context, submitter ipv6RangeSubmitter, parent string, change IPRangeChange) (string, jsonutils.JSONObject, error) {
	params := change.Interval
	if change.CIDR != "" {
		detail := param.AddIpv6RangeByNetworkCidrParamDetail{
			Name: params.Name, Description: params.Description, NetworkCidr: change.CIDR, AddressMode: change.IPv6Mode,
			IpRangeType: params.IpRangeType, ResourceUuid: params.ResourceUuid, TagUuids: params.TagUuids,
		}
		return submitter.SubmitAddIpv6RangeByNetworkCidr(ctx, parent, param.AddIpv6RangeByNetworkCidrParam{BaseParam: change.Tags, Params: detail})
	}
	detail := param.AddIpv6RangeParamDetail{
		Name: params.Name, Description: params.Description, StartIp: params.StartIp, EndIp: params.EndIp,
		Gateway: *params.Gateway, PrefixLen: change.PrefixLen, AddressMode: change.IPv6Mode,
		IpRangeType: params.IpRangeType, ResourceUuid: params.ResourceUuid, TagUuids: params.TagUuids,
	}
	return submitter.SubmitAddIpv6Range(ctx, parent, param.AddIpv6RangeParam{BaseParam: change.Tags, Params: detail})
}

func (c *InventoryClient) DeleteIPRange(ctx context.Context, id string) (MutationOutcome, error) {
	if !IsUUID(id) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected an exact IP range UUID.")
	}
	submitter, ok := any(c.sdk).(ipRangeSubmitter)
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK IP range receipts.")
	}
	location, raw, err := submitter.SubmitDeleteIpRange(ctx, id)
	return c.completeMutation(ctx, id, "IP range deletion", true, location, raw, err)
}
