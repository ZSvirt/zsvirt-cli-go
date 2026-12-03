package management

import (
	"context"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/jsonutils"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

func (c *InventoryClient) AttachVMNetwork(ctx context.Context, vmID, l3ID string, params param.AttachL3NetworkToVmParamDetail) (MutationOutcome, error) {
	if !IsUUID(vmID) || !IsUUID(l3ID) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected VM and L3 network UUIDs.")
	}
	submitter, ok := any(c.sdk).(interface {
		SubmitAttachL3NetworkToVm(context.Context, string, string, param.AttachL3NetworkToVmParam) (string, jsonutils.JSONObject, error)
	})
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK network attachment receipt support.")
	}
	location, raw, err := submitter.SubmitAttachL3NetworkToVm(ctx, vmID, l3ID, param.AttachL3NetworkToVmParam{Params: params})
	return c.completeVMAction(ctx, vmID, "attach-port-group", location, raw, err)
}

func (c *InventoryClient) DetachPortGroup(ctx context.Context, nicID string) (MutationOutcome, error) {
	if !IsUUID(nicID) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected a NIC UUID.")
	}
	submitter, ok := any(c.sdk).(interface {
		SubmitDetachL3NetworkFromVm(context.Context, string, param.DeleteMode) (string, jsonutils.JSONObject, error)
	})
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK network detachment receipt support.")
	}
	location, raw, err := submitter.SubmitDetachL3NetworkFromVm(ctx, nicID, param.DeleteModePermissive)
	return c.completeVMAction(ctx, nicID, "detach-port-group", location, raw, err)
}
