package management

import (
	"context"
	"strings"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/jsonutils"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type dataVolumeSubmitter interface {
	SubmitCreateDataVolume(context.Context, param.CreateDataVolumeParam) (string, jsonutils.JSONObject, error)
	SubmitResizeDataVolume(context.Context, string, param.ResizeDataVolumeParam) (string, jsonutils.JSONObject, error)
	SubmitAttachDataVolumeToVm(context.Context, string, string, param.AttachDataVolumeToVmParam) (string, jsonutils.JSONObject, error)
	SubmitDetachDataVolumeFromVm(context.Context, string, string) (string, jsonutils.JSONObject, error)
	SubmitDeleteDataVolume(context.Context, string) (string, jsonutils.JSONObject, error)
	SubmitRecoverDataVolume(context.Context, string) (string, jsonutils.JSONObject, error)
	SubmitExpungeDataVolume(context.Context, string) (string, jsonutils.JSONObject, error)
}

type VolumeChange struct {
	Create      param.CreateDataVolumeParam
	VMID        string
	HostID      string
	Bytes       int64
	ExactCreate bool
	RootResize  bool
}

func (c *InventoryClient) ChangeVolume(ctx context.Context, operation, id string, change VolumeChange) (MutationOutcome, error) {
	if !IsUUID(id) || (operation == "attach" || operation == "detach") && !IsUUID(change.VMID) ||
		operation == "create" && (change.Create.Params.ResourceUuid == nil || !strings.EqualFold(*change.Create.Params.ResourceUuid, id)) ||
		change.HostID != "" && (operation != "create" || !IsUUID(change.HostID) || change.Create.Params.PrimaryStorageUuid == nil) ||
		change.RootResize && (operation != "resize" || !IsUUID(change.VMID) || change.Bytes <= 0) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected exact volume and related resource UUIDs.")
	}
	submitter, ok := any(c.sdk).(dataVolumeSubmitter)
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK data volume receipt support.")
	}
	var location string
	var raw jsonutils.JSONObject
	var err error
	volumeType := "Data"
	switch operation {
	case "create":
		if change.HostID != "" {
			tags := append([]string(nil), change.Create.SystemTags...)
			change.Create.SystemTags = append(tags, "localStorage::hostUuid::"+strings.ToLower(change.HostID))
		}
		location, raw, err = submitter.SubmitCreateDataVolume(ctx, change.Create)
	case "attach":
		location, raw, err = submitter.SubmitAttachDataVolumeToVm(ctx, id, change.VMID, param.AttachDataVolumeToVmParam{})
	case "detach":
		location, raw, err = submitter.SubmitDetachDataVolumeFromVm(ctx, id, change.VMID)
	case "resize":
		if change.RootResize {
			rootSubmitter, ok := any(c.sdk).(interface {
				SubmitResizeRootVolume(context.Context, string, param.ResizeRootVolumeParam) (string, jsonutils.JSONObject, error)
			})
			if !ok {
				return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK root volume resize receipt support.")
			}
			volumeType = "Root"
			detail := param.ResizeRootVolumeParamDetail{VmInstanceUuid: &change.VMID, Size: change.Bytes}
			location, raw, err = rootSubmitter.SubmitResizeRootVolume(ctx, id, param.ResizeRootVolumeParam{Params: detail})
		} else {
			params := param.ResizeDataVolumeParam{Params: param.ResizeDataVolumeParamDetail{Size: change.Bytes}}
			location, raw, err = submitter.SubmitResizeDataVolume(ctx, id, params)
		}
	case "delete":
		location, raw, err = submitter.SubmitDeleteDataVolume(ctx, id)
	case "recover":
		location, raw, err = submitter.SubmitRecoverDataVolume(ctx, id)
	case "expunge":
		location, raw, err = submitter.SubmitExpungeDataVolume(ctx, id)
	default:
		return MutationOutcome{}, output.Failure(output.Usage, "Unsupported data volume operation.")
	}
	action := volumeType + " volume " + operation
	removal := operation == "delete" || operation == "expunge"
	if outcome, err := c.completeMutation(ctx, id, action, removal || operation == "detach", location, raw, err); err != nil {
		return outcome, err
	}
	row, err := c.Get(ctx, Volumes, id)
	if err != nil {
		code := output.Describe(err).Code
		if removal && code == output.NotFound {
			return MutationOutcome{}, nil
		}
		return unknownMutation(code, action, "resource")
	}
	size, _ := row["size"].(int64)
	status := row.Text("status")
	if !strings.EqualFold(row.Text("type"), volumeType) ||
		operation == "attach" && !strings.EqualFold(row.Text("vmInstanceUuid"), change.VMID) ||
		operation == "detach" && row.Text("vmInstanceUuid") != "" ||
		change.Bytes > 0 && size < change.Bytes ||
		operation == "delete" && !strings.EqualFold(status, "Deleted") ||
		operation == "expunge" ||
		operation == "recover" && (!usableDataVolumeStatus(status) || row.Text("vmInstanceUuid") != "") {
		return unknownMutation(output.Conflict, action, "resource")
	}
	if change.RootResize {
		if size != change.Bytes || !strings.EqualFold(row.Text("vmInstanceUuid"), change.VMID) || !strings.EqualFold(status, "Ready") {
			return unknownMutation(output.Conflict, action, "resource")
		}
		vm, err := c.Get(ctx, Instances, change.VMID)
		if err != nil {
			return unknownMutation(output.Describe(err).Code, action, "resource")
		}
		if !strings.EqualFold(vm.Text("rootVolumeUuid"), id) {
			return unknownMutation(output.Conflict, action, "resource")
		}
	}
	created := change.Create.Params
	if operation == "create" && (row.Text("name") != created.Name ||
		created.DiskOfferingUuid != nil && !strings.EqualFold(row.Text("diskOfferingUuid"), *created.DiskOfferingUuid) ||
		created.PrimaryStorageUuid != nil && !strings.EqualFold(row.Text("primaryStorageUuid"), *created.PrimaryStorageUuid)) {
		return unknownMutation(output.Conflict, action, "resource")
	}
	if change.ExactCreate && (size != change.Bytes || !usableDataVolumeStatus(status) ||
		row.Text("vmInstanceUuid") != "" || created.Description != nil && row.Text("description") != *created.Description) {
		return unknownMutation(output.Conflict, action, "resource")
	}
	if change.HostID != "" {
		if err := c.VerifyLocalVolumeHost(ctx, id, *created.PrimaryStorageUuid, change.HostID); err != nil {
			return unknownMutation(output.Describe(err).Code, action, "resource")
		}
	}
	return MutationOutcome{Inventory: row}, nil
}

func (c *InventoryClient) VerifyLocalVolumeHost(ctx context.Context, volume, storage, host string) error {
	params := param.NewQueryParam()
	params.AddQ("resourceUuid=" + volume).Limit(2).ReplyWithCount(true)
	page, err := c.Page(ctx, LocalStorageRefs, &params)
	if err != nil {
		return err
	}
	if *page.Total != 1 || len(page.Items) != 1 ||
		!strings.EqualFold(page.Items[0].Text("resourceUuid"), volume) ||
		!strings.EqualFold(page.Items[0].Text("primaryStorageUuid"), storage) ||
		!strings.EqualFold(page.Items[0].Text("hostUuid"), host) {
		return output.Failure(output.Conflict, "The local volume did not read back on the expected storage and host.")
	}
	return nil
}

func usableDataVolumeStatus(status string) bool {
	return strings.EqualFold(status, "Ready") || strings.EqualFold(status, "NotInstantiated")
}
