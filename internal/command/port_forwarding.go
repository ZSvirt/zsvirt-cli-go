package command

import (
	"context"
	"net/netip"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type forwardingCreateOptions struct {
	protocol, cidr                         string
	vipStart, vipEnd, guestStart, guestEnd int
}

func preparePortForwardingCreate(ctx context.Context, cli *management.InventoryClient, vip, nic, vm string, exact bool, opts forwardingCreateOptions, change *management.NetworkServiceChange, result *serviceActionResult) error {
	if opts.protocol != "TCP" && opts.protocol != "UDP" {
		return output.Failure(output.Usage, "Choose TCP or UDP for the forwarding rule.")
	}
	if opts.vipEnd == 0 {
		opts.vipEnd = opts.vipStart
	}
	switch {
	case opts.guestStart == 0 && opts.guestEnd == 0:
		opts.guestStart, opts.guestEnd = opts.vipStart, opts.vipEnd
	case opts.guestStart == 0:
		opts.guestStart = opts.guestEnd
	case opts.guestEnd == 0:
		opts.guestEnd = opts.guestStart
	}
	vipStart, vipEnd := min(opts.vipStart, opts.vipEnd), max(opts.vipStart, opts.vipEnd)
	guestStart, guestEnd := min(opts.guestStart, opts.guestEnd), max(opts.guestStart, opts.guestEnd)
	if vipStart < 1 || vipEnd > 65535 || guestStart < 1 || guestEnd > 65535 || vipEnd-vipStart != guestEnd-guestStart {
		return output.Failure(output.Usage, "Choose equal-length public and guest port intervals between 1 and 65535.")
	}
	var cidr string
	if opts.cidr != "" {
		prefix, err := netip.ParsePrefix(opts.cidr)
		if err != nil || !prefix.Addr().Is4() {
			return output.Failure(output.Usage, "Port forwarding source filtering requires an IPv4 CIDR.")
		}
		cidr = prefix.Masked().String()
	}
	if vip == "" || nic == "" && vm != "" {
		return output.Failure(output.Usage, "Specify a VIP and provide a NIC when selecting a VM.")
	}
	address, err := cli.Resolve(ctx, management.VIPs, vip, exact)
	if err != nil {
		return err
	}
	ip, err := netip.ParseAddr(address.Text("ip"))
	if err != nil || !ip.Is4() || address["system"] == true || address.Text("state") != "Enabled" {
		return output.Failure(output.Conflict, "Port forwarding requires an Enabled non-system IPv4 VIP.")
	}
	change.VIPID, change.NICID = address.Text("uuid"), nic
	change.Forwarding = param.CreatePortForwardingRuleParamDetail{
		VipUuid: change.VIPID, VmNicUuid: pointerIfSet(nic), ProtocolType: opts.protocol,
		VipPortStart: vipStart, VipPortEnd: &vipEnd, PrivatePortStart: &guestStart, PrivatePortEnd: &guestEnd,
		AllowedCidr: pointerIfSet(cidr),
	}
	result.Target["vipUuid"], result.Target["protocolType"], result.Target["allowedCidr"] = change.VIPID, opts.protocol, cidr
	result.Target["vipPortStart"], result.Target["vipPortEnd"] = int64(vipStart), int64(vipEnd)
	result.Target["privatePortStart"], result.Target["privatePortEnd"] = int64(guestStart), int64(guestEnd)
	if nic != "" {
		return recordServiceGuest(ctx, cli, address, nic, vm, "", result.Target)
	}
	return nil
}

func forwardingMappingMatches(before, after management.Inventory) bool {
	for _, field := range []string{"vipPortStart", "vipPortEnd", "privatePortStart", "privatePortEnd"} {
		a, okA := before[field].(int64)
		b, okB := after[field].(int64)
		if !okA || !okB || a != b {
			return false
		}
	}
	return before.Text("protocolType") == after.Text("protocolType") && before.Text("allowedCidr") == after.Text("allowedCidr")
}
