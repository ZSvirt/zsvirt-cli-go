package management

import (
	"context"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/jsonutils"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type storageSubmitter interface {
	SubmitAddLocalPrimaryStorage(context.Context, param.AddLocalPrimaryStorageParam) (string, jsonutils.JSONObject, error)
	SubmitAddNfsPrimaryStorage(context.Context, param.AddNfsPrimaryStorageParam) (string, jsonutils.JSONObject, error)
	SubmitAddImageStoreBackupStorage(context.Context, param.AddImageStoreBackupStorageParam) (string, jsonutils.JSONObject, error)
	SubmitUpdatePrimaryStorage(context.Context, string, param.UpdatePrimaryStorageParam) (string, jsonutils.JSONObject, error)
	SubmitUpdateBackupStorage(context.Context, string, param.UpdateBackupStorageParam) (string, jsonutils.JSONObject, error)
	SubmitDeletePrimaryStorage(context.Context, string) (string, jsonutils.JSONObject, error)
	SubmitDeleteBackupStorage(context.Context, string) (string, jsonutils.JSONObject, error)
	SubmitPrimaryStorageCluster(context.Context, string, string, bool) (string, jsonutils.JSONObject, error)
	SubmitBackupStorageZone(context.Context, string, string, bool) (string, jsonutils.JSONObject, error)
}

type StorageAdd struct {
	LocalPrimary param.AddLocalPrimaryStorageParam
	NFS          param.AddNfsPrimaryStorageParam
	Image        param.AddImageStoreBackupStorageParam
}

func (c *InventoryClient) AddStorage(ctx context.Context, kind, id string, change StorageAdd) (MutationOutcome, error) {
	if !IsUUID(id) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected the exact new storage UUID.")
	}
	sdk, ok := any(c.sdk).(storageSubmitter)
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK storage action receipts.")
	}
	var location string
	var raw jsonutils.JSONObject
	var err error
	switch kind {
	case "LocalStorage":
		location, raw, err = sdk.SubmitAddLocalPrimaryStorage(ctx, change.LocalPrimary)
	case "NFS":
		location, raw, err = sdk.SubmitAddNfsPrimaryStorage(ctx, change.NFS)
	case "ImageStoreBackupStorage":
		location, raw, err = sdk.SubmitAddImageStoreBackupStorage(ctx, change.Image)
	default:
		return MutationOutcome{}, output.Failure(output.Usage, "Unsupported storage type.")
	}
	return c.completeMutation(ctx, id, "Add storage", false, location, raw, err)
}

func (c *InventoryClient) ChangeStorage(ctx context.Context, resource, action, id, related string, update param.UpdatePrimaryStorageParamDetail) (MutationOutcome, error) {
	if !IsUUID(id) || (action == "attach" || action == "detach") && !IsUUID(related) ||
		resource != PrimaryStorages && resource != BackupStorages {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected the exact storage and relationship UUIDs.")
	}
	sdk, ok := any(c.sdk).(storageSubmitter)
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK storage action receipts.")
	}
	primary := resource == PrimaryStorages
	var location string
	var raw jsonutils.JSONObject
	var err error
	switch action {
	case "update":
		if primary {
			location, raw, err = sdk.SubmitUpdatePrimaryStorage(ctx, id, param.UpdatePrimaryStorageParam{Params: update})
		} else {
			request := param.UpdateBackupStorageParam{Params: param.UpdateBackupStorageParamDetail{Name: update.Name, Description: update.Description}}
			location, raw, err = sdk.SubmitUpdateBackupStorage(ctx, id, request)
		}
	case "delete":
		if primary {
			location, raw, err = sdk.SubmitDeletePrimaryStorage(ctx, id)
		} else {
			location, raw, err = sdk.SubmitDeleteBackupStorage(ctx, id)
		}
	case "attach", "detach":
		if primary {
			location, raw, err = sdk.SubmitPrimaryStorageCluster(ctx, id, related, action == "attach")
		} else {
			location, raw, err = sdk.SubmitBackupStorageZone(ctx, id, related, action == "attach")
		}
	default:
		return MutationOutcome{}, output.Failure(output.Usage, "Unsupported storage action.")
	}
	return c.completeMutation(ctx, id, action+" storage", action == "delete" || action == "detach", location, raw, err)
}
