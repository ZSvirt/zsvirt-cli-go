package management

import (
	"context"
	"slices"
	"strings"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/jsonutils"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

const (
	L2Networks = "v1/l2-networks"
	L2VLANs    = "v1/l2-networks/vlan"
	SystemTags = "v1/system-tags"
)

type L2NetworkChange struct {
	Create  param.CreateL2VirtualSwitchParam
	VLAN    *param.CreateL2VlanNetworkParam
	Update  param.UpdateL2NetworkParamDetail
	Cluster string
	Attach  param.AttachL2NetworkToClusterParamDetail
}

func (c *InventoryClient) RequireL2NetworkType(ctx context.Context, kind string) error {
	reply, err := c.sdk.GetL2NetworkTypes(ctx)
	if err != nil {
		return apiError(ctx, err)
	}
	if reply == nil || len(reply.Types) == 0 {
		return output.Failure(output.API, "The service omitted its L2 network types.")
	}
	if !slices.Contains(reply.Types, kind) {
		return output.Failure(output.Conflict, "The service does not advertise the requested L2 network type.")
	}
	return nil
}

type vSwitchSubmitter interface {
	SubmitCreateL2VirtualSwitch(context.Context, param.CreateL2VirtualSwitchParam) (string, jsonutils.JSONObject, error)
	SubmitUpdateL2Network(context.Context, string, param.UpdateL2NetworkParam) (string, jsonutils.JSONObject, error)
	SubmitDeleteL2Network(context.Context, string) (string, jsonutils.JSONObject, error)
	SubmitAttachL2NetworkToCluster(context.Context, string, string, param.AttachL2NetworkToClusterParam) (string, jsonutils.JSONObject, error)
	SubmitDetachL2NetworkFromCluster(context.Context, string, string) (string, jsonutils.JSONObject, error)
}

func (c *InventoryClient) ChangeL2Network(ctx context.Context, operation, kind, id string, change L2NetworkChange) (MutationOutcome, error) {
	createID := change.Create.Params.ResourceUuid
	if change.VLAN != nil {
		createID = change.VLAN.Params.ResourceUuid
	}
	if !IsUUID(id) || operation == "create" && (createID == nil || !strings.EqualFold(*createID, id)) ||
		(operation == "attach-cluster" || operation == "detach-cluster") && !IsUUID(change.Cluster) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected exact L2 network or cluster UUIDs.")
	}
	sdk, ok := any(c.sdk).(vSwitchSubmitter)
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK vSwitch receipts.")
	}
	var location string
	var raw jsonutils.JSONObject
	var err error
	switch operation {
	case "create":
		if change.VLAN == nil {
			location, raw, err = sdk.SubmitCreateL2VirtualSwitch(ctx, change.Create)
			break
		}
		submitter, ok := any(c.sdk).(interface {
			SubmitCreateL2VlanNetwork(context.Context, param.CreateL2VlanNetworkParam) (string, jsonutils.JSONObject, error)
		})
		if !ok {
			return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK VLAN network creation receipts.")
		}
		location, raw, err = submitter.SubmitCreateL2VlanNetwork(ctx, *change.VLAN)
	case "update":
		location, raw, err = sdk.SubmitUpdateL2Network(ctx, id, param.UpdateL2NetworkParam{Params: change.Update})
	case "delete":
		location, raw, err = sdk.SubmitDeleteL2Network(ctx, id)
	case "attach-cluster":
		location, raw, err = sdk.SubmitAttachL2NetworkToCluster(ctx, id, change.Cluster, param.AttachL2NetworkToClusterParam{Params: change.Attach})
	case "detach-cluster":
		location, raw, err = sdk.SubmitDetachL2NetworkFromCluster(ctx, id, change.Cluster)
	default:
		return MutationOutcome{}, output.Failure(output.Usage, "Unsupported native vSwitch action.")
	}
	return c.completeMutation(ctx, id, kind+" "+operation, operation == "delete", location, raw, err)
}
