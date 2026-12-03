package management

import (
	"context"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/jsonutils"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

const (
	Alarms    = "v1/zwatch/alarms"
	SNSTopics = "v1/sns/topics"
)

type hostSubmitter interface {
	SubmitAddKVMHost(context.Context, param.AddKVMHostParam) (string, jsonutils.JSONObject, error)
	SubmitUpdateHost(context.Context, string, param.UpdateHostParam) (string, jsonutils.JSONObject, error)
	SubmitDeleteHost(context.Context, string) (string, jsonutils.JSONObject, error)
}

func (c *InventoryClient) AddKVMHost(ctx context.Context, id string, request param.AddKVMHostParam) (MutationOutcome, error) {
	if !IsUUID(id) || !IsUUID(request.Params.ClusterUuid) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected the exact host and cluster UUIDs.")
	}
	sdk, ok := any(c.sdk).(hostSubmitter)
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK host action receipts.")
	}
	location, raw, err := sdk.SubmitAddKVMHost(ctx, request)
	return c.completeMutation(ctx, id, "Add KVM host", false, location, raw, err)
}

func (c *InventoryClient) ChangeHost(ctx context.Context, id string, update *param.UpdateHostParamDetail) (MutationOutcome, error) {
	if !IsUUID(id) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected the exact host UUID.")
	}
	sdk, ok := any(c.sdk).(hostSubmitter)
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK host action receipts.")
	}
	if update == nil {
		location, raw, err := sdk.SubmitDeleteHost(ctx, id)
		return c.completeMutation(ctx, id, "Delete host", true, location, raw, err)
	}
	location, raw, err := sdk.SubmitUpdateHost(ctx, id, param.UpdateHostParam{Params: *update})
	return c.completeMutation(ctx, id, "Update host", false, location, raw, err)
}

func (c *InventoryClient) ChangeAlarm(ctx context.Context, id string, create *param.CreateAlarmParam) (MutationOutcome, error) {
	if !IsUUID(id) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected the exact alarm UUID.")
	}
	sdk, ok := any(c.sdk).(interface {
		SubmitCreateAlarm(context.Context, param.CreateAlarmParam) (string, jsonutils.JSONObject, error)
		SubmitDeleteAlarm(context.Context, string) (string, jsonutils.JSONObject, error)
	})
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK alarm action receipts.")
	}
	if create == nil {
		location, raw, err := sdk.SubmitDeleteAlarm(ctx, id)
		return c.completeMutation(ctx, id, "Delete alarm", true, location, raw, err)
	}
	location, raw, err := sdk.SubmitCreateAlarm(ctx, *create)
	return c.completeMutation(ctx, id, "Create alarm", false, location, raw, err)
}
