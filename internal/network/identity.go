// Package network resolves native ZSVirt network identities through read-only inventory.
package network

import (
	"context"
	"strings"

	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type Binding struct {
	Status        string `json:"status" yaml:"status"`
	L3NetworkUUID string `json:"l3NetworkUuid,omitempty" yaml:"l3NetworkUuid,omitempty"`
	PortGroupUUID string `json:"portGroupUuid,omitempty" yaml:"portGroupUuid,omitempty"`
	L2NetworkUUID string `json:"l2NetworkUuid,omitempty" yaml:"l2NetworkUuid,omitempty"`
	VSwitchUUID   string `json:"vSwitchUuid,omitempty" yaml:"vSwitchUuid,omitempty"`
	Issue         *Issue `json:"issue,omitempty" yaml:"issue,omitempty"`
}

type Issue struct {
	Resource string      `json:"resource" yaml:"resource"`
	Code     output.Code `json:"code" yaml:"code"`
}

type NICDetail struct {
	Kind     string               `json:"kind" yaml:"kind"`
	Resource management.Inventory `json:"resource" yaml:"resource"`
	Binding  Binding              `json:"binding" yaml:"binding"`
	Related  struct {
		L3Network *management.Inventory `json:"l3Network,omitempty" yaml:"l3Network,omitempty"`
		PortGroup *management.Inventory `json:"portGroup" yaml:"portGroup"`
		VSwitch   *management.Inventory `json:"vswitch" yaml:"vswitch"`
	} `json:"related" yaml:"related"`
}

func DescribeNIC(ctx context.Context, client *management.InventoryClient, id string) (NICDetail, error) {
	nic, err := client.Get(ctx, management.NICs, id)
	if err != nil {
		return NICDetail{}, err
	}
	detail := NICDetail{Kind: "nic", Resource: nic, Binding: Binding{Status: "unbound"}}
	binding := &detail.Binding
	if nic["l3NetworkUuid"] == nil || nic["l3NetworkUuid"] == "" {
		return detail, nil
	}
	binding.L3NetworkUUID = nic.Text("l3NetworkUuid")
	if !management.IsUUID(binding.L3NetworkUUID) {
		binding.incomplete("nic")
		return detail, nil
	}

	// PortGroupVO extends L3NetworkVO. The NIC's foreign key identifies that
	// L3 object directly. The port group's L2 and switch refs are separate.
	group, err := client.Get(ctx, management.PortGroups, binding.L3NetworkUUID)
	if err != nil {
		if output.Describe(err).Code != output.NotFound {
			err = binding.unavailable("port-group", err)
			return detail, err
		}
		l3, readErr := client.Get(ctx, management.L3Networks, binding.L3NetworkUUID)
		if readErr != nil {
			readErr = binding.unavailable("l3-network", readErr)
			return detail, readErr
		}
		if kind := l3.Text("type"); kind != "" && !strings.EqualFold(kind, "portGroup") {
			detail.Related.L3Network = &l3
			binding.Status = "not_port_group"
			binding.L2NetworkUUID = l3.Text("l2NetworkUuid")
			return detail, nil
		}
		if l3.Text("type") == "" {
			binding.incomplete("l3-network")
			return detail, nil
		}
		err = binding.unavailable("port-group", err)
		return detail, err
	}
	detail.Related.PortGroup = &group
	binding.PortGroupUUID = group.Text("uuid")
	binding.L2NetworkUUID = group.Text("l2NetworkUuid")
	binding.VSwitchUUID = group.Text("vSwitchUuid")
	if !management.IsUUID(binding.VSwitchUUID) {
		binding.incomplete("port-group")
		return detail, nil
	}
	switchRow, err := client.Get(ctx, management.VSwitches, binding.VSwitchUUID)
	if err != nil {
		err = binding.unavailable("vswitch", err)
		return detail, err
	}
	detail.Related.VSwitch = &switchRow
	if !management.IsUUID(binding.L2NetworkUUID) {
		binding.incomplete("port-group")
		return detail, nil
	}
	binding.Status = "resolved"
	return detail, nil
}

func (b *Binding) incomplete(resource string) {
	b.Status = "incomplete"
	b.Issue = &Issue{Resource: resource, Code: output.API}
}

func (b *Binding) unavailable(resource string, err error) error {
	code := output.Describe(err).Code
	switch code {
	case output.Auth:
		b.Status = "restricted"
	case output.NotFound:
		b.Status = "not_found"
	case output.API:
		b.Status = "incomplete"
	default:
		return err
	}
	b.Issue = &Issue{Resource: resource, Code: code}
	return nil
}
