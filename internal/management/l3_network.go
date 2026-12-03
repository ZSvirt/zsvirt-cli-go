package management

import (
	"context"
	"slices"
	"strings"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/jsonutils"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

const BasicL3NetworkType = "L3BasicNetwork"

type BasicL3Change struct {
	Create param.CreateL3NetworkParam
	Update param.UpdateL3NetworkParamDetail
}

func (c *InventoryClient) RequireBasicL3NetworkType(ctx context.Context) error {
	reply, err := c.sdk.GetL3NetworkTypes(ctx)
	if err != nil {
		return apiError(ctx, err)
	}
	if reply == nil || len(reply.Types) == 0 {
		return output.Failure(output.API, "The service omitted its L3 network types.")
	}
	if !slices.Contains(reply.Types, BasicL3NetworkType) {
		return output.Failure(output.Conflict, "The service does not advertise the basic L3 network type.")
	}
	return nil
}

func (c *InventoryClient) ChangeBasicL3Network(ctx context.Context, operation, id string, change BasicL3Change) (MutationOutcome, error) {
	if !IsUUID(id) || operation == "create" && (change.Create.Params.ResourceUuid == nil ||
		!strings.EqualFold(*change.Create.Params.ResourceUuid, id) || !IsUUID(change.Create.Params.L2NetworkUuid)) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected exact L3 and backing L2 UUIDs.")
	}
	submitter, ok := any(c.sdk).(interface {
		SubmitCreateL3Network(context.Context, param.CreateL3NetworkParam) (string, jsonutils.JSONObject, error)
		SubmitUpdateL3Network(context.Context, string, param.UpdateL3NetworkParam) (string, jsonutils.JSONObject, error)
		SubmitDeleteL3Network(context.Context, string) (string, jsonutils.JSONObject, error)
	})
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK basic L3 network receipts.")
	}
	var location string
	var raw jsonutils.JSONObject
	var err error
	switch operation {
	case "create":
		location, raw, err = submitter.SubmitCreateL3Network(ctx, change.Create)
	case "update":
		location, raw, err = submitter.SubmitUpdateL3Network(ctx, id, param.UpdateL3NetworkParam{Params: change.Update})
	case "delete":
		location, raw, err = submitter.SubmitDeleteL3Network(ctx, id)
	default:
		return MutationOutcome{}, output.Failure(output.Usage, "Unsupported basic L3 network operation.")
	}
	return c.completeMutation(ctx, id, "Basic L3 network "+operation, operation == "delete", location, raw, err)
}
