package management

import (
	"context"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/jsonutils"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

const (
	LoadBalancers      = "v1/load-balancers"
	LoadBalancerPorts  = "v1/load-balancers/listeners"
	LoadBalancerGroups = "v1/load-balancers/servergroups"
)

type LoadBalancerCreate struct {
	LoadBalancer param.CreateLoadBalancerParam
	Listener     param.CreateLoadBalancerListenerParam
	Group        param.CreateLoadBalancerServerGroupParam
}

type loadBalancerSubmitter interface {
	SubmitCreateLoadBalancer(context.Context, param.CreateLoadBalancerParam) (string, jsonutils.JSONObject, error)
	SubmitCreateLoadBalancerListener(context.Context, string, param.CreateLoadBalancerListenerParam) (string, jsonutils.JSONObject, error)
	SubmitCreateLoadBalancerServerGroup(context.Context, string, param.CreateLoadBalancerServerGroupParam) (string, jsonutils.JSONObject, error)
	SubmitDeleteLoadBalancer(context.Context, string) (string, jsonutils.JSONObject, error)
	SubmitDeleteLoadBalancerListener(context.Context, string) (string, jsonutils.JSONObject, error)
	SubmitDeleteLoadBalancerServerGroup(context.Context, string) (string, jsonutils.JSONObject, error)
	SubmitAddVmNicToLoadBalancer(context.Context, string, string) (string, jsonutils.JSONObject, error)
	SubmitRemoveVmNicFromLoadBalancer(context.Context, string, string) (string, jsonutils.JSONObject, error)
}

func (c *InventoryClient) ChangeLoadBalancer(ctx context.Context, action, resource, id, parent, nic string, create LoadBalancerCreate) (MutationOutcome, error) {
	if !IsUUID(id) || resource != LoadBalancers && !IsUUID(parent) ||
		(action == "add-nic" || action == "remove-nic") && !IsUUID(nic) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected exact load balancer and relationship identities.")
	}
	sdk, ok := any(c.sdk).(loadBalancerSubmitter)
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK load balancer receipts.")
	}
	var location string
	var raw jsonutils.JSONObject
	var err error
	want := id
	allowEmpty := false
	switch action + "/" + resource {
	case "create/" + LoadBalancers:
		location, raw, err = sdk.SubmitCreateLoadBalancer(ctx, create.LoadBalancer)
	case "create/" + LoadBalancerPorts:
		location, raw, err = sdk.SubmitCreateLoadBalancerListener(ctx, parent, create.Listener)
	case "create/" + LoadBalancerGroups:
		location, raw, err = sdk.SubmitCreateLoadBalancerServerGroup(ctx, parent, create.Group)
	case "delete/" + LoadBalancers:
		allowEmpty = true
		location, raw, err = sdk.SubmitDeleteLoadBalancer(ctx, id)
	case "delete/" + LoadBalancerPorts:
		want = parent
		location, raw, err = sdk.SubmitDeleteLoadBalancerListener(ctx, id)
	case "delete/" + LoadBalancerGroups:
		allowEmpty = true
		location, raw, err = sdk.SubmitDeleteLoadBalancerServerGroup(ctx, id)
	case "add-nic/" + LoadBalancerPorts:
		location, raw, err = sdk.SubmitAddVmNicToLoadBalancer(ctx, id, nic)
	case "remove-nic/" + LoadBalancerPorts:
		want = parent
		location, raw, err = sdk.SubmitRemoveVmNicFromLoadBalancer(ctx, id, nic)
	default:
		return MutationOutcome{}, output.Failure(output.Usage, "Unsupported load balancer action.")
	}
	return c.completeMutation(ctx, want, "Load balancer "+action, allowEmpty, location, raw, err)
}

func (c *InventoryClient) CheckLoadBalancerCandidate(ctx context.Context, listener, nic string) error {
	if !IsUUID(listener) || !IsUUID(nic) {
		return output.Failure(output.Usage, "Expected exact listener and NIC UUIDs.")
	}
	params := param.NewQueryParam()
	return c.requireInventoryCandidate(ctx, LoadBalancerPorts+"/"+listener+"/vm-instances/candidate-nics", nic, &params)
}
