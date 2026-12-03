package management

import (
	"context"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/jsonutils"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

func (c *InventoryClient) ChangeL3NetworkSetting(ctx context.Context, id, operation, value, nextHop string) (MutationOutcome, error) {
	if !IsUUID(id) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected an exact L3 network UUID.")
	}
	submitter, ok := any(c.sdk).(interface {
		SubmitAddDnsToL3Network(context.Context, string, param.AddDnsToL3NetworkParam) (string, jsonutils.JSONObject, error)
		SubmitRemoveDnsFromL3Network(context.Context, string, string) (string, jsonutils.JSONObject, error)
		SubmitAddHostRouteToL3Network(context.Context, string, param.AddHostRouteToL3NetworkParam) (string, jsonutils.JSONObject, error)
		SubmitRemoveHostRouteFromL3Network(context.Context, string, string) (string, jsonutils.JSONObject, error)
	})
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK L3 network setting receipts.")
	}
	var location string
	var raw jsonutils.JSONObject
	var err error
	switch operation {
	case "add-dns":
		params := param.AddDnsToL3NetworkParam{Params: param.AddDnsToL3NetworkParamDetail{Dns: value}}
		location, raw, err = submitter.SubmitAddDnsToL3Network(ctx, id, params)
	case "remove-dns":
		location, raw, err = submitter.SubmitRemoveDnsFromL3Network(ctx, id, value)
	case "add-host-route":
		params := param.AddHostRouteToL3NetworkParam{Params: param.AddHostRouteToL3NetworkParamDetail{Prefix: value, Nexthop: nextHop}}
		location, raw, err = submitter.SubmitAddHostRouteToL3Network(ctx, id, params)
	case "remove-host-route":
		location, raw, err = submitter.SubmitRemoveHostRouteFromL3Network(ctx, id, value)
	default:
		return MutationOutcome{}, output.Failure(output.Usage, "Unsupported L3 network setting.")
	}
	return c.completeMutation(ctx, id, "L3 network "+operation, false, location, raw, err)
}
