package management

import (
	"context"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/jsonutils"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type ImageChange struct {
	Create  param.AddImageParam
	Update  param.UpdateImageParamDetail
	Storage []string
}

type imageSubmitter interface {
	SubmitAddImage(context.Context, param.AddImageParam) (string, jsonutils.JSONObject, error)
	SubmitUpdateImage(context.Context, string, param.UpdateImageParam) (string, jsonutils.JSONObject, error)
	SubmitDeleteImage(context.Context, string, []string) (string, jsonutils.JSONObject, error)
	SubmitRecoverImage(context.Context, string, param.RecoverImageParam) (string, jsonutils.JSONObject, error)
	SubmitExpungeImage(context.Context, string, param.ExpungeImageParam) (string, jsonutils.JSONObject, error)
}

func (c *InventoryClient) ChangeImage(ctx context.Context, action, id string, change ImageChange) (MutationOutcome, error) {
	if !IsUUID(id) || action != "create" && action != "update" && len(change.Storage) == 0 {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected an exact image UUID and any required backup storage UUIDs.")
	}
	for _, storage := range change.Storage {
		if !IsUUID(storage) {
			return MutationOutcome{}, output.Failure(output.Usage, "Expected exact backup storage UUIDs.")
		}
	}
	sdk, ok := any(c.sdk).(imageSubmitter)
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK image receipts.")
	}
	var location string
	var reply jsonutils.JSONObject
	var err error
	switch action {
	case "create":
		location, reply, err = sdk.SubmitAddImage(ctx, change.Create)
	case "update":
		location, reply, err = sdk.SubmitUpdateImage(ctx, id, param.UpdateImageParam{Params: change.Update})
	case "delete":
		location, reply, err = sdk.SubmitDeleteImage(ctx, id, change.Storage)
	case "recover":
		location, reply, err = sdk.SubmitRecoverImage(ctx, id, param.RecoverImageParam{Params: param.RecoverImageParamDetail{BackupStorageUuids: change.Storage}})
	case "expunge":
		location, reply, err = sdk.SubmitExpungeImage(ctx, id, param.ExpungeImageParam{Params: param.ExpungeImageParamDetail{BackupStorageUuids: change.Storage}})
	default:
		return MutationOutcome{}, output.Failure(output.Usage, "Unsupported image operation.")
	}
	return c.completeMutation(ctx, id, "Image "+action, action == "delete" || action == "expunge", location, reply, err)
}

func (c *InventoryClient) SyncImageStore(ctx context.Context, storage string) (MutationOutcome, error) {
	if !IsUUID(storage) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected an exact ImageStore UUID.")
	}
	sdk, ok := any(c.sdk).(interface {
		SubmitSyncImage(context.Context, string) (string, jsonutils.JSONObject, error)
	})
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK ImageStore synchronization receipts.")
	}
	location, reply, err := sdk.SubmitSyncImage(ctx, storage)
	return c.completeMutation(ctx, storage, "ImageStore metadata sync", true, location, reply, err)
}

func (c *InventoryClient) CreateDataVolumeTemplate(ctx context.Context, source string, snapshot bool, request param.CreateDataVolumeTemplateFromVolumeParam) (MutationOutcome, error) {
	p := request.Params
	if !IsUUID(source) || p.ResourceUuid == nil || !IsUUID(*p.ResourceUuid) || snapshot && len(p.BackupStorageUuids) == 0 {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected exact source and image UUIDs and any required backup storage.")
	}
	for _, storage := range p.BackupStorageUuids {
		if !IsUUID(storage) {
			return MutationOutcome{}, output.Failure(output.Usage, "Expected exact backup storage UUIDs.")
		}
	}
	sdk, ok := any(c.sdk).(interface {
		SubmitCreateDataVolumeTemplateFromVolume(context.Context, string, param.CreateDataVolumeTemplateFromVolumeParam) (string, jsonutils.JSONObject, error)
		SubmitCreateDataVolumeTemplateFromVolumeSnapshot(context.Context, string, param.CreateDataVolumeTemplateFromVolumeSnapshotParam) (string, jsonutils.JSONObject, error)
	})
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK data volume template receipts.")
	}
	var location string
	var reply jsonutils.JSONObject
	var err error
	if snapshot {
		location, reply, err = sdk.SubmitCreateDataVolumeTemplateFromVolumeSnapshot(ctx, source, param.CreateDataVolumeTemplateFromVolumeSnapshotParam{
			BaseParam: request.BaseParam,
			Params:    param.CreateDataVolumeTemplateFromVolumeSnapshotParamDetail(p),
		})
	} else {
		location, reply, err = sdk.SubmitCreateDataVolumeTemplateFromVolume(ctx, source, request)
	}
	return c.completeMutation(ctx, *p.ResourceUuid, "Create data volume template", false, location, reply, err)
}
