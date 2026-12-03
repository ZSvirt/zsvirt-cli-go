package management

import (
	"context"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/jsonutils"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type TopologyChange struct {
	CreateZone    param.CreateZoneParam
	UpdateZone    param.UpdateZoneParam
	CreateCluster param.CreateClusterParam
	UpdateCluster param.UpdateClusterParam
}

type topologySubmitter interface {
	SubmitCreateZone(context.Context, param.CreateZoneParam) (string, jsonutils.JSONObject, error)
	SubmitUpdateZone(context.Context, string, param.UpdateZoneParam) (string, jsonutils.JSONObject, error)
	SubmitDeleteZone(context.Context, string) (string, jsonutils.JSONObject, error)
	SubmitCreateCluster(context.Context, param.CreateClusterParam) (string, jsonutils.JSONObject, error)
	SubmitUpdateCluster(context.Context, string, param.UpdateClusterParam) (string, jsonutils.JSONObject, error)
	SubmitDeleteCluster(context.Context, string) (string, jsonutils.JSONObject, error)
}

func (c *InventoryClient) ChangeTopology(ctx context.Context, action, resource, id string, change TopologyChange) (MutationOutcome, error) {
	if !IsUUID(id) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected an exact zone or cluster UUID.")
	}
	sdk, ok := any(c.sdk).(topologySubmitter)
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK zone and cluster receipts.")
	}
	var location string
	var raw jsonutils.JSONObject
	var err error
	switch resource + "/" + action {
	case Zones + "/create":
		location, raw, err = sdk.SubmitCreateZone(ctx, change.CreateZone)
	case Zones + "/update":
		location, raw, err = sdk.SubmitUpdateZone(ctx, id, change.UpdateZone)
	case Zones + "/delete":
		location, raw, err = sdk.SubmitDeleteZone(ctx, id)
	case Clusters + "/create":
		location, raw, err = sdk.SubmitCreateCluster(ctx, change.CreateCluster)
	case Clusters + "/update":
		location, raw, err = sdk.SubmitUpdateCluster(ctx, id, change.UpdateCluster)
	case Clusters + "/delete":
		location, raw, err = sdk.SubmitDeleteCluster(ctx, id)
	default:
		return MutationOutcome{}, output.Failure(output.Usage, "Unsupported zone or cluster operation.")
	}
	return c.completeMutation(ctx, id, "Topology "+action, action == "delete", location, raw, err)
}
