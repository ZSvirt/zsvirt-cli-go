package management

import (
	"context"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/jsonutils"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type OfferingCreate struct {
	Disk     param.CreateDiskOfferingParam
	Instance param.CreateInstanceOfferingParam
}

type InventoryMetadata struct {
	Name        string
	Description *string
	Allocator   *string
}

func (c *InventoryClient) CreateOffering(ctx context.Context, collection, id string, change OfferingCreate) (MutationOutcome, error) {
	if !IsUUID(id) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected an exact offering UUID.")
	}
	sdk, ok := any(c.sdk).(interface {
		SubmitCreateDiskOffering(context.Context, param.CreateDiskOfferingParam) (string, jsonutils.JSONObject, error)
		SubmitCreateInstanceOffering(context.Context, param.CreateInstanceOfferingParam) (string, jsonutils.JSONObject, error)
	})
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK offering creation receipts.")
	}
	var location string
	var reply jsonutils.JSONObject
	var err error
	switch collection {
	case DiskOfferings:
		location, reply, err = sdk.SubmitCreateDiskOffering(ctx, change.Disk)
	case InstanceOfferings:
		location, reply, err = sdk.SubmitCreateInstanceOffering(ctx, change.Instance)
	default:
		return MutationOutcome{}, output.Failure(output.Usage, "Unsupported offering type.")
	}
	return c.completeMutation(ctx, id, "Offering creation", false, location, reply, err)
}

func (c *InventoryClient) UpdateStorageMetadata(ctx context.Context, collection, id string, change InventoryMetadata) (MutationOutcome, error) {
	if !IsUUID(id) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected an exact offering or volume UUID.")
	}
	sdk, ok := any(c.sdk).(interface {
		SubmitUpdateDiskOffering(context.Context, string, param.UpdateDiskOfferingParam) (string, jsonutils.JSONObject, error)
		SubmitUpdateInstanceOffering(context.Context, string, param.UpdateInstanceOfferingParam) (string, jsonutils.JSONObject, error)
		SubmitUpdateVolume(context.Context, string, param.UpdateVolumeParam) (string, jsonutils.JSONObject, error)
	})
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK offering and volume update receipts.")
	}
	var location string
	var reply jsonutils.JSONObject
	var err error
	switch collection {
	case DiskOfferings:
		location, reply, err = sdk.SubmitUpdateDiskOffering(ctx, id, param.UpdateDiskOfferingParam{Params: param.UpdateDiskOfferingParamDetail{
			Name: change.Name, Description: change.Description,
		}})
	case InstanceOfferings:
		location, reply, err = sdk.SubmitUpdateInstanceOffering(ctx, id, param.UpdateInstanceOfferingParam{Params: param.UpdateInstanceOfferingParamDetail{
			Name: change.Name, Description: change.Description, AllocatorStrategy: change.Allocator,
		}})
	case Volumes:
		location, reply, err = sdk.SubmitUpdateVolume(ctx, id, param.UpdateVolumeParam{Params: param.UpdateVolumeParamDetail{
			Name: change.Name, Description: change.Description,
		}})
	default:
		return MutationOutcome{}, output.Failure(output.Usage, "Unsupported offering or volume.")
	}
	return c.completeMutation(ctx, id, "Metadata update", false, location, reply, err)
}
