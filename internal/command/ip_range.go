package command

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

const ipRangeFields = "name uuid l3NetworkUuid ipVersion addressMode ipRangeType startIp endIp networkCidr gateway netmask prefixLen description"

type ipRangePlan struct {
	change    management.IPRangeChange
	expected  []ipInterval
	network   string
	netmask   string
	rangeType string
	gateway   string
}

type ipInterval struct {
	start, end string
}

func (o *options) ipRangeCommand(remove, legacy bool) *cobra.Command {
	operation := "add-ip-range"
	cmd := &cobra.Command{Use: "add-ip-range <port-group-uuid>", Short: "Add an IPv4 or IPv6 interval or CIDR on a verified port group", Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	parent := flags.String("vswitch", "", "Exact parent vSwitch UUID")
	var group, l3Network, id, name, start, end, mask, cidr, gateway, kind, description string
	var mode string
	var prefixLen int
	var tagIDs []string
	var tags param.BaseParam
	if remove {
		operation = "delete-ip-range"
		cmd.Use, cmd.Short = "ip-range <name-or-uuid>", "Delete an unused IP range from its verified L3 network"
		cmd.Aliases = []string{"ip-ranges"}
		flags.StringVar(&group, "port-group", "", "Exact owning port group UUID (pair with --vswitch)")
		flags.StringVar(&l3Network, "l3-network", "", "Owning L3 UUID or unique name (inferred when omitted)")
	} else {
		if legacy {
			cmd.Use = "add-ip-range <name-or-uuid>"
			cmd.Short = "Add an IPv4 or IPv6 interval or CIDR on a verified L3 network"
		}
		flags.StringVar(&name, "name", "", "Required IP range name")
		flags.StringVar(&id, "resource-uuid", "", "New UUID for a single range (generated when omitted)")
		flags.StringVar(&start, "start-ip", "", "First address in an explicit interval")
		flags.StringVar(&end, "end-ip", "", "Last address in an explicit interval")
		flags.StringVar(&mask, "netmask", "", "IPv4 subnet mask")
		flags.IntVar(&prefixLen, "prefix-len", 0, "Prefix length for an explicit IPv6 interval")
		flags.StringVar(&cidr, "cidr", "", "Canonical IPv4 or IPv6 network CIDR")
		flags.StringVar(&gateway, "gateway", "", "Gateway for explicit intervals or an IPv4 CIDR")
		flags.StringVar(&mode, "address-mode", "", "IPv6 mode (Stateful-DHCP, Stateless-DHCP or SLAAC)")
		flags.StringVar(&kind, "type", "Normal", "IP range type (Normal or AddressPool)")
		flags.StringVarP(&description, "description", "d", "", "IP range description")
		flags.StringSliceVar(&tagIDs, "tag", nil, "Existing tag pattern UUIDs to attach to the L3 network")
		flags.StringSliceVar(&tags.UserTags, "user-tag", nil, "User tags to add to the L3 network")
		flags.StringSliceVar(&tags.SystemTags, "system-tag", nil, "System tags for the L3 network")
		if !legacy {
			flags.StringSlice("fields", nil, "Select IP range or operation columns in table output")
		}
	}
	if remove || legacy {
		flags.Lookup("vswitch").Usage = "Exact parent vSwitch UUID for a native port group"
	}
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for lookup, submission and readback")
	yes := flags.BoolP("yes", "y", false, "Confirm the IP range change")
	if !legacy {
		flags.Bool("dry-run", false, "Verify the selected scope without writing")
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		preview, _ := cmd.Flags().GetBool("dry-run")
		columns, err := o.actionColumns(cmd, strings.Fields(ipRangeFields), "portGroupUuid", "vSwitchUuid", "l2NetworkUuid",
			"rangeCount", "tagTargetUuid", "tagCount")
		if err != nil {
			return err
		}
		if remove {
			id = args[0]
		} else {
			group = args[0]
		}
		inferRangeParent := remove && !flags.Changed("port-group")
		if *timeout <= 0 || flags.Changed("resource-uuid") && !management.IsUUID(id) {
			return output.Failure(output.Usage, "Use a positive timeout and an exact new range UUID when supplied.")
		}
		if inferRangeParent {
			if strings.TrimSpace(id) == "" || *parent != "" && !management.IsUUID(*parent) ||
				flags.Changed("l3-network") && strings.TrimSpace(l3Network) == "" {
				return output.Failure(output.Usage, "Specify a range name or UUID and a valid L3 or vSwitch selector when supplied.")
			}
		} else if !validPortGroupSettingScope(group, *parent, legacy) ||
			remove && (!management.IsUUID(id) || flags.Changed("l3-network")) {
			return output.Failure(output.Usage, "Specify the L3 target as required by --help. For --port-group deletion, provide exact range, port group and vSwitch UUIDs.")
		}
		var plan ipRangePlan
		tagCount := len(tagIDs) + len(tags.UserTags) + len(tags.SystemTags)
		result := portGroupResult{Operation: operation, UUID: group, VSwitch: *parent, Status: "skipped"}
		if !remove {
			if strings.TrimSpace(name) == "" {
				return output.Failure(output.Usage, "Specify --name for the new IP range.")
			}
			if err := validateTagInputs(tagIDs, tags); err != nil {
				return err
			}
			detail := param.AddIpRangeParamDetail{Name: name, StartIp: start, EndIp: end, Netmask: mask,
				Gateway: pointerIfSet(gateway), IpRangeType: &kind, TagUuids: tagIDs}
			if flags.Changed("description") {
				detail.Description = &description
			}
			var err error
			if flags.Changed("address-mode") || flags.Changed("prefix-len") || strings.Contains(cidr+start+end+gateway, ":") {
				if cidr != "" && flags.Changed("prefix-len") {
					return output.Failure(output.Usage, "An IPv6 CIDR supplies its own prefix length.")
				}
				plan, err = planIPv6Range(detail, cidr, mode, prefixLen)
			} else {
				plan, err = planIPRange(detail, cidr)
			}
			if err != nil {
				return err
			}
			plan.change.Tags = tags
			if len(plan.expected) == 1 {
				if id == "" {
					id, err = newResourceUUID()
					if err != nil {
						return err
					}
				}
				plan.change.Interval.ResourceUuid = &id
			} else if id != "" {
				return output.Failure(output.Usage, "A CIDR split by its gateway creates two ranges and cannot use a single requested UUID.")
			}
			result.Changes = management.Inventory{"name": name, "networkCidr": plan.network, "rangeCount": len(plan.expected),
				"gateway": plan.gateway, "type": plan.rangeType}
			if plan.change.IPv6Mode != "" {
				result.Changes["addressMode"] = plan.change.IPv6Mode
				result.Changes["prefixLen"] = plan.change.PrefixLen
			}
			if id != "" {
				result.Changes["resourceUuid"] = id
			}
		} else {
			result.Changes = management.Inventory{"ipRangeUuid": id}
		}
		if err := o.requireConfirmation(cmd, "IP range "+operation, preview, *yes); err != nil {
			return err
		}
		contextName, entry, err := o.selected()
		if err != nil {
			return err
		}
		cli, err := management.NewInventoryClient(entry, preview)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), *timeout)
		defer cancel()
		var network l3SettingTarget
		if inferRangeParent {
			network, id, err = resolveIPRangeDeletionTarget(ctx, cli, id, l3Network, *parent)
		} else {
			network, err = resolveL3SettingTarget(ctx, cli, group, *parent, legacy)
		}
		if err != nil {
			return err
		}
		if legacy || inferRangeParent {
			group = network.row.Text("uuid")
			result.UUID, result.VSwitch = group, network.row.Text("vSwitchUuid")
		}
		network.setResultScope(&result)
		if tagCount != 0 {
			result.Changes["tagTargetUuid"], result.Changes["tagCount"] = group, tagCount
		}
		if remove {
			result.Changes["ipRangeUuid"] = id
			err = checkIPRangeDeletion(ctx, cli, group, id)
		} else {
			err = checkIPRangeAddition(ctx, cli, network.row, group, id, name, plan.change.IPv6Mode != "")
		}
		if err != nil {
			return err
		}
		if preview {
			return o.printPortGroupAction(cmd, result, columns)
		}
		if !*yes {
			target := "range " + id
			if !remove {
				target = fmt.Sprintf("%d range(s) named %q in %s", len(plan.expected), name, plan.network)
			}
			target += " on " + network.description()
			if tagCount != 0 {
				target += fmt.Sprintf(" and apply %d tags to that L3 network", tagCount)
			}
			confirmed, err := confirmResourceAction(ctx, cmd, operation, contextName, target)
			if err != nil {
				return err
			}
			if !confirmed {
				return o.printPortGroupAction(cmd, result, columns)
			}
			if legacy || inferRangeParent {
				current, err := network.readback(ctx, cli)
				if err != nil {
					return err
				}
				if remove {
					err = checkIPRangeDeletion(ctx, cli, group, id)
				} else {
					err = checkIPRangeAddition(ctx, cli, current, group, id, name, plan.change.IPv6Mode != "")
				}
				if err != nil {
					return err
				}
			}
		}
		if err := contextFailure(ctx); err != nil {
			return err
		}
		var outcome management.MutationOutcome
		var confirmed []management.Inventory
		if remove {
			outcome, err = cli.DeleteIPRange(ctx, id)
		} else {
			confirmed, outcome, err = cli.CreateIPRange(ctx, group, plan.change)
		}
		if err != nil {
			if tagCount != 0 && !outcome.Unknown {
				if readErr := checkIPRangeCreation(ctx, cli, group, id, name); readErr != nil {
					failure := &output.Error{Code: output.Describe(readErr).Code, Phase: "resource",
						Message: "Tagged range creation may have changed the L3 network. Read back both the ranges and tags before retrying."}
					return o.reportPortGroupResourceFailure(cmd, result, failure, true)
				}
			}
			return o.reportPortGroupResourceFailure(cmd, result, err, outcome.Unknown)
		}
		err = verifyIPRangeChange(ctx, cli, network, &result, id, plan, confirmed, remove)
		if err != nil {
			failure := &output.Error{Code: output.Describe(err).Code, Phase: "resource",
				Message: "The IP range outcome is unknown. Query the range identities on the same L3 network before retrying."}
			return o.reportPortGroupResourceFailure(cmd, result, failure, true)
		}
		if len(tagIDs)+len(tags.UserTags) > 0 {
			resourceTypes := portGroupTagResourceTypes
			if network.backingType != "" {
				resourceTypes = []string{"L3NetworkVO"}
			}
			if err := verifyResourceTagBindings(ctx, cli, group, resourceTypes, tagIDs, tags.UserTags); err != nil {
				failure := &output.Error{Code: output.Describe(err).Code, Phase: "resource",
					Message: "The IP range was submitted, but its L3 network tags could not be confirmed. Read back the ranges and tags before retrying."}
				return o.reportPortGroupResourceFailure(cmd, result, failure, true)
			}
		}
		result.Status = "succeeded"
		return o.printPortGroupAction(cmd, result, columns)
	}
	return cmd
}

func resolveIPRangeDeletionTarget(ctx context.Context, cli *management.InventoryClient, selector, l3Network, parent string) (l3SettingTarget, string, error) {
	if l3Network == "" {
		rangeRow, err := cli.Resolve(ctx, management.IPRanges, selector, false)
		if err != nil {
			return l3SettingTarget{}, "", err
		}
		l3, id := rangeRow.Text("l3NetworkUuid"), rangeRow.Text("uuid")
		if !management.IsUUID(l3) {
			return l3SettingTarget{}, "", output.Failure(output.API, "The IP range omitted its exact owning L3 UUID.")
		}
		network, err := resolveL3SettingTarget(ctx, cli, l3, parent, true)
		return network, id, err
	}
	network, err := resolveL3SettingTarget(ctx, cli, l3Network, parent, true)
	if err != nil || management.IsUUID(selector) {
		return network, selector, err
	}
	group := network.row.Text("uuid")
	params := param.NewQueryParam()
	params.AddQ("l3NetworkUuid=" + group).AddQ("name=" + selector).Limit(2).ReplyWithCount(true)
	page, err := cli.Page(ctx, management.IPRanges, &params)
	if err != nil {
		return l3SettingTarget{}, "", err
	}
	switch {
	case *page.Total > 1 || len(page.Items) > 1:
		return l3SettingTarget{}, "", output.Failure(output.Conflict, "Multiple IP ranges in the L3 have that name. Use the exact range UUID.")
	case *page.Total == 0 && len(page.Items) == 0:
		return l3SettingTarget{}, "", output.Failure(output.NotFound, "The IP range was not found in the selected L3.")
	case *page.Total != 1 || len(page.Items) != 1 || page.Items[0].Text("name") != selector ||
		!strings.EqualFold(page.Items[0].Text("l3NetworkUuid"), group):
		return l3SettingTarget{}, "", output.Failure(output.API, "The IP range query did not confirm the selected name and L3.")
	default:
		return network, page.Items[0].Text("uuid"), nil
	}
}

func checkIPRangeAddition(ctx context.Context, cli *management.InventoryClient, port management.Inventory, group, id, name string, ipv6 bool) error {
	if port["enableIPAM"] == false {
		return output.Failure(output.Conflict, "The selected L3 network has IP management disabled.")
	}
	if ipv6 && strings.EqualFold(port.Text("category"), "System") {
		return output.Failure(output.Conflict, "System networks do not support IPv6 ranges.")
	}
	return checkIPRangeCreation(ctx, cli, group, id, name)
}

func planIPRange(params param.AddIpRangeParamDetail, cidr string) (ipRangePlan, error) {
	plan := ipRangePlan{change: management.IPRangeChange{Interval: params, CIDR: cidr}, rangeType: *params.IpRangeType}
	if plan.rangeType != "Normal" && plan.rangeType != "AddressPool" ||
		plan.rangeType == "AddressPool" && params.Gateway != nil {
		return plan, output.Failure(output.Usage, "Choose Normal or AddressPool. AddressPool does not take a gateway.")
	}
	if cidr != "" {
		prefix, err := netip.ParsePrefix(cidr)
		if err != nil || !prefix.Addr().Is4() || prefix != prefix.Masked() || prefix.Bits() > 30 ||
			params.StartIp != "" || params.EndIp != "" || params.Netmask != "" {
			return plan, output.Failure(output.Usage, "Specify a canonical IPv4 CIDR with usable host addresses, or an explicit interval.")
		}
		address := prefix.Addr().As4()
		last := binary.BigEndian.Uint32(address[:]) | (uint32(1)<<(32-prefix.Bits()) - 1)
		binary.BigEndian.PutUint32(address[:], last)
		low, high := prefix.Addr().Next(), netip.AddrFrom4(address).Prev()
		gateway := low
		if params.Gateway != nil {
			gateway, err = netip.ParseAddr(*params.Gateway)
			if err != nil || !gateway.Is4() || gateway.Less(low) || high.Less(gateway) {
				return plan, output.Failure(output.Usage, "The gateway must be a usable IPv4 address in the CIDR.")
			}
		}
		plan.network, plan.netmask = cidr, net.IP(net.CIDRMask(prefix.Bits(), 32)).String()
		plan.gateway = gateway.String()
		if plan.rangeType == "AddressPool" {
			plan.expected = []ipInterval{{low.String(), high.String()}}
		} else {
			if low.Less(gateway) {
				plan.expected = append(plan.expected, ipInterval{low.String(), gateway.Prev().String()})
			}
			if gateway.Less(high) {
				plan.expected = append(plan.expected, ipInterval{gateway.Next().String(), high.String()})
			}
		}
		return plan, nil
	}
	start, startErr := netip.ParseAddr(params.StartIp)
	end, endErr := netip.ParseAddr(params.EndIp)
	mask := net.ParseIP(params.Netmask).To4()
	bits, width := net.IPMask(mask).Size()
	if startErr != nil || endErr != nil || !start.Is4() || !end.Is4() || end.Less(start) || width != 32 {
		return plan, output.Failure(output.Usage, "Specify ordered IPv4 start and end addresses and a contiguous IPv4 netmask.")
	}
	prefix := netip.PrefixFrom(start, bits).Masked()
	if !prefix.Contains(end) {
		return plan, output.Failure(output.Usage, "The start and end addresses must be in the same IPv4 subnet.")
	}
	plan.network, plan.netmask = prefix.String(), params.Netmask
	plan.gateway = params.StartIp
	if plan.rangeType == "Normal" {
		if params.Gateway == nil {
			return plan, output.Failure(output.Usage, "Specify --gateway for an explicit normal range.")
		}
		gateway, err := netip.ParseAddr(*params.Gateway)
		if err != nil || !gateway.Is4() || !prefix.Contains(gateway) || !gateway.Less(start) && !end.Less(gateway) {
			return plan, output.Failure(output.Usage, "A normal range requires a gateway in its subnet outside the allocation interval.")
		}
		plan.gateway = gateway.String()
	}
	plan.expected = []ipInterval{{start.String(), end.String()}}
	return plan, nil
}

func planIPv6Range(params param.AddIpRangeParamDetail, cidr, mode string, bits int) (ipRangePlan, error) {
	plan := ipRangePlan{rangeType: *params.IpRangeType}
	if mode != "Stateful-DHCP" && mode != "Stateless-DHCP" && mode != "SLAAC" {
		return plan, output.Failure(output.Usage, "Specify --address-mode Stateful-DHCP, Stateless-DHCP, or SLAAC for IPv6.")
	}
	if params.Netmask != "" || plan.rangeType != "Normal" && (plan.rangeType != "AddressPool" || cidr == "") {
		return plan, output.Failure(output.Usage, "Use a prefix length for IPv6. An explicit IPv6 interval must be Normal.")
	}
	var prefix netip.Prefix
	var start, end, gateway netip.Addr
	if cidr != "" {
		parsed, err := netip.ParsePrefix(cidr)
		if err != nil || parsed != parsed.Masked() || !isIPv6RangeAddress(parsed.Addr()) ||
			params.StartIp != "" || params.EndIp != "" || params.Gateway != nil {
			return plan, output.Failure(output.Usage, "Specify an IPv6 network CIDR without interval or gateway flags.")
		}
		prefix, bits = parsed, parsed.Bits()
	}
	if bits < 8 || bits > 126 || mode != "Stateful-DHCP" && bits != 64 {
		return plan, output.Failure(output.Usage, "Use an IPv6 prefix length from 8 to 126 for Stateful-DHCP, or 64 for Stateless-DHCP and SLAAC.")
	}
	mask := net.CIDRMask(bits, 128)
	if cidr != "" {
		gateway = prefix.Addr().Next()
		start = gateway.Next()
		last := prefix.Addr().As16()
		for i, octet := range mask {
			last[i] |= ^octet
		}
		end = netip.AddrFrom16(last)
		cidr = prefix.String()
	} else {
		start, _ = netip.ParseAddr(params.StartIp)
		end, _ = netip.ParseAddr(params.EndIp)
		if params.Gateway != nil {
			gateway, _ = netip.ParseAddr(*params.Gateway)
		}
		prefix = netip.PrefixFrom(start, bits).Masked()
		if !isIPv6RangeAddress(start) || !isIPv6RangeAddress(end) || !isIPv6RangeAddress(gateway) ||
			end.Less(start) || start == prefix.Addr() || !prefix.Contains(end) || !prefix.Contains(gateway) ||
			!gateway.Less(start) && !end.Less(gateway) {
			return plan, output.Failure(output.Usage, "Specify an ordered IPv6 interval and an in-subnet gateway outside the allocation interval.")
		}
		params.StartIp, params.EndIp, params.Gateway = start.String(), end.String(), pointerIfSet(gateway.String())
	}
	plan.change = management.IPRangeChange{Interval: params, CIDR: cidr, IPv6Mode: mode, PrefixLen: bits}
	plan.network, plan.netmask, plan.gateway = prefix.String(), net.IP(mask).String(), gateway.String()
	if plan.rangeType == "AddressPool" {
		// The AddressPool inventory omits its internal gateway value.
		plan.gateway = ""
	}
	plan.expected = []ipInterval{{start.String(), end.String()}}
	return plan, nil
}

var ipv6SiteLocal = netip.PrefixFrom(netip.AddrFrom16([16]byte{0xfe, 0xc0}), 10)

func isIPv6RangeAddress(address netip.Addr) bool {
	return address.Is6() && !address.Is4In6() && address.Zone() == "" && address.IsGlobalUnicast() && !ipv6SiteLocal.Contains(address)
}

func checkIPRangeCreation(ctx context.Context, cli *management.InventoryClient, group, id, name string) error {
	if id != "" {
		if err := requireUnusedResource(ctx, cli, management.IPRanges, id); err != nil {
			return err
		}
	}
	params := param.NewQueryParam()
	params.AddQ("l3NetworkUuid=" + group).AddQ("name=" + name).Limit(1).ReplyWithCount(true)
	page, err := cli.Page(ctx, management.IPRanges, &params)
	if err != nil {
		return err
	}
	if *page.Total != 0 || len(page.Items) != 0 {
		return output.Failure(output.Conflict, "The L3 network already contains that range name. Query it before retrying.")
	}
	return nil
}

func checkIPRangeDeletion(ctx context.Context, cli *management.InventoryClient, group, id string) error {
	row, err := cli.Get(ctx, management.IPRanges, id)
	if err != nil {
		return err
	}
	if !strings.EqualFold(row.Text("l3NetworkUuid"), group) {
		return output.Failure(output.Conflict, "The IP range belongs to a different L3 network.")
	}
	params := param.NewQueryParam()
	params.AddQ("ipRangeUuid=" + id).Count(true)
	page, err := cli.Page(ctx, management.UsedIPAddresses, &params)
	if err != nil {
		return err
	}
	if *page.Total != 0 || len(page.Items) != 0 {
		return output.Failure(output.Conflict, "The IP range still has allocated addresses.")
	}
	return nil
}

func verifyIPRangeChange(ctx context.Context, cli *management.InventoryClient, network l3SettingTarget, result *portGroupResult, id string, plan ipRangePlan, confirmed []management.Inventory, remove bool) error {
	for _, row := range confirmed {
		result.IPRanges = append(result.IPRanges, management.Inventory{"uuid": row.Text("uuid")})
	}
	if _, err := network.readback(ctx, cli); err != nil {
		return err
	}
	if remove {
		_, err := cli.Get(ctx, management.IPRanges, id)
		if err != nil && output.Describe(err).Code == output.NotFound {
			return nil
		}
		if err != nil {
			return err
		}
		return output.Failure(output.Conflict, "The deleted IP range remains visible.")
	}
	if len(confirmed) != len(plan.expected) {
		return output.Failure(output.Conflict, "The service returned a different number of IP ranges than expected.")
	}
	pending := make(map[ipInterval]bool, len(plan.expected))
	for _, interval := range plan.expected {
		pending[interval] = true
	}
	for i, receipt := range confirmed {
		uuid := receipt.Text("uuid")
		if id != "" && !strings.EqualFold(id, uuid) {
			return output.Failure(output.Conflict, "The IP range receipt does not identify the requested UUID.")
		}
		row, err := cli.Get(ctx, management.IPRanges, uuid)
		if err != nil {
			return err
		}
		interval := ipInterval{row.Text("startIp"), row.Text("endIp")}
		subnet, gateway, netmask := row.Text("networkCidr"), row.Text("gateway"), row.Text("netmask")
		rangeType := row.Text("ipRangeType")
		// Older inventories omit the type for IPv4 ranges with a gateway.
		if plan.change.IPv6Mode == "" && plan.rangeType == "Normal" && row["ipRangeType"] == nil && gateway != "" {
			rangeType = "Normal"
		}
		if plan.change.IPv6Mode != "" {
			start, _ := netip.ParseAddr(interval.start)
			end, _ := netip.ParseAddr(interval.end)
			prefix, _ := netip.ParsePrefix(subnet)
			gatewayAddr, _ := netip.ParseAddr(gateway)
			maskAddr, _ := netip.ParseAddr(netmask)
			interval = ipInterval{start.String(), end.String()}
			subnet, gateway, netmask = prefix.String(), gatewayAddr.String(), maskAddr.String()
			if plan.rangeType == "AddressPool" {
				gateway = ""
			}
			if row["ipVersion"] != int64(6) || row["prefixLen"] != int64(plan.change.PrefixLen) || row.Text("addressMode") != plan.change.IPv6Mode {
				return output.Failure(output.Conflict, "The IPv6 range did not read back with the expected version, prefix length and address mode.")
			}
		}
		if !pending[interval] || !strings.EqualFold(row.Text("l3NetworkUuid"), result.UUID) ||
			row.Text("name") != plan.change.Interval.Name || subnet != plan.network ||
			gateway != plan.gateway || netmask != plan.netmask || rangeType != plan.rangeType {
			return output.Failure(output.Conflict, "An IP range did not read back with the expected subnet, interval and ownership.")
		}
		delete(pending, interval)
		result.IPRanges[i] = simpleListRow(row, management.IPRanges, strings.Fields(ipRangeFields))
	}
	return nil
}
