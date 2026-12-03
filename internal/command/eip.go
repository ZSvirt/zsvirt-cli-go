package command

import (
	"context"
	"net/netip"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

func resolveServicePortGroup(ctx context.Context, cli *management.InventoryClient, port, parent string, exact bool) (management.Inventory, error) {
	if strings.TrimSpace(port) == "" || parent != "" && !management.IsUUID(parent) {
		return nil, output.Failure(output.Usage, "Specify the native port group and, when supplied, an exact vSwitch UUID.")
	}
	group, err := cli.Resolve(ctx, management.PortGroups, port, exact)
	if err != nil {
		return nil, err
	}
	if parent == "" {
		parent = group.Text("vSwitchUuid")
		if !management.IsUUID(parent) {
			return nil, output.Failure(output.API, "The port group omitted its native vSwitch.")
		}
	}
	return readVerifiedPortGroup(ctx, cli, group.Text("uuid"), parent)
}

func resolveServiceL3Target(ctx context.Context, cli *management.InventoryClient, selector, parent string, exact, legacy bool) (l3SettingTarget, error) {
	if !legacy {
		row, err := resolveServicePortGroup(ctx, cli, selector, parent, exact)
		return l3SettingTarget{row: row}, err
	}
	if strings.TrimSpace(selector) == "" || exact && !management.IsUUID(selector) || parent != "" && !management.IsUUID(parent) {
		return l3SettingTarget{}, output.Failure(output.Usage, "Specify a valid L3 selector and an exact vSwitch UUID when supplied.")
	}
	return resolveL3SettingTarget(ctx, cli, selector, parent, true)
}

func setServiceL3Scope(scope management.Inventory, network l3SettingTarget) {
	row := network.row
	scope["l2NetworkUuid"] = row.Text("l2NetworkUuid")
	if network.backingType != "" {
		scope["l3NetworkUuid"], scope["zoneUuid"] = row.Text("uuid"), row.Text("zoneUuid")
	} else {
		scope["portGroupUuid"], scope["vSwitchUuid"] = row.Text("uuid"), row.Text("vSwitchUuid")
	}
}

func prepareVIPCreate(ctx context.Context, cli *management.InventoryClient, network l3SettingTarget, ipRange, requiredIP, allocator string, change *management.NetworkServiceChange, result *serviceActionResult) error {
	change.NetworkID = network.row.Text("uuid")
	setServiceL3Scope(result.Target, network)
	var addr netip.Addr
	if requiredIP != "" {
		var err error
		addr, err = netip.ParseAddr(requiredIP)
		if err != nil || addr.Zone() != "" ||
			change.IPVersion != nil && (addr.Is4() != (*change.IPVersion == 4)) {
			return output.Failure(output.Usage, "The required address must match the selected IP family and have no zone.")
		}
		canonical := addr.String()
		change.RequiredIP, result.Target["requiredIp"] = &canonical, canonical
	}
	if ipRange != "" {
		rng, err := cli.Get(ctx, management.IPRanges, ipRange)
		if err != nil {
			return err
		}
		if !strings.EqualFold(rng.Text("l3NetworkUuid"), change.NetworkID) {
			return output.Failure(output.Conflict, "The selected IP range belongs to a different L3 network.")
		}
		if change.IPVersion != nil && rng["ipVersion"] != int64(*change.IPVersion) {
			return output.Failure(output.Conflict, "The selected range reports a different IP family.")
		}
		if addr.IsValid() {
			start, firstErr := netip.ParseAddr(rng.Text("startIp"))
			end, lastErr := netip.ParseAddr(rng.Text("endIp"))
			if firstErr != nil || lastErr != nil || addr.BitLen() != start.BitLen() || addr.BitLen() != end.BitLen() ||
				addr.Less(start) || end.Less(addr) {
				return output.Failure(output.Conflict, "The required address is outside the selected allocation interval.")
			}
		}
		change.RangeID, result.Target["ipRangeUuid"] = &ipRange, ipRange
	}
	change.Allocator = pointerIfSet(allocator)
	if change.IPVersion != nil {
		result.Target["ipVersion"] = *change.IPVersion
	}
	return nil
}

func prepareEIPCreate(ctx context.Context, cli *management.InventoryClient, vip, nic, vm, usedIP string, exact bool, change *management.NetworkServiceChange, result *serviceActionResult) error {
	if strings.TrimSpace(vip) == "" || nic == "" && (usedIP != "" || vm != "") {
		return output.Failure(output.Usage, "Specify --vip and provide a NIC when selecting a VM or allocated guest address.")
	}
	address, err := cli.Resolve(ctx, management.VIPs, vip, exact)
	if err != nil {
		return err
	}
	if address["system"] == true || address.Text("state") != "Enabled" {
		return output.Failure(output.Conflict, "EIP creation requires an Enabled non-system VIP.")
	}
	change.VIPID, change.NICID, change.UsedIP = address.Text("uuid"), nic, pointerIfSet(usedIP)
	result.Target["vipUuid"] = change.VIPID
	if nic != "" {
		return recordServiceGuest(ctx, cli, address, nic, vm, usedIP, result.Target)
	}
	return nil
}

func recordServiceGuest(ctx context.Context, cli *management.InventoryClient, vip management.Inventory, nicID, vmID, usedIP string, target management.Inventory) error {
	if !management.IsUUID(nicID) || vmID != "" && !management.IsUUID(vmID) ||
		usedIP != "" && !management.IsUUID(usedIP) {
		return output.Failure(output.Usage, "Expected exact NIC, VM and allocated address UUIDs.")
	}
	nic, err := cli.Get(ctx, management.NICs, nicID)
	if err != nil {
		return err
	}
	owner, subnet := nic.Text("vmInstanceUuid"), nic.Text("l3NetworkUuid")
	if !management.IsUUID(owner) || vmID != "" && !strings.EqualFold(owner, vmID) {
		return output.Failure(output.Conflict, "The NIC does not identify the selected owner VM.")
	}
	if _, err := cli.Get(ctx, management.Instances, owner); err != nil {
		return err
	}
	guestIP := nic.Text("ip")
	if usedIP != "" {
		record, err := cli.Get(ctx, management.UsedIPAddresses, usedIP)
		if err != nil {
			return err
		}
		if !strings.EqualFold(record.Text("vmNicUuid"), nicID) {
			return output.Failure(output.Conflict, "The allocated IP does not belong to the exact NIC.")
		}
		guestIP, subnet = record.Text("ip"), record.Text("l3NetworkUuid")
		target["usedIpUuid"] = usedIP
	}
	if !management.IsUUID(subnet) || strings.EqualFold(subnet, vip.Text("l3NetworkUuid")) {
		return output.Failure(output.Conflict, "The guest address must identify a network separate from the VIP.")
	}
	guest, guestErr := netip.ParseAddr(guestIP)
	public, vipErr := netip.ParseAddr(vip.Text("ip"))
	if guestErr != nil || vipErr != nil || guest.BitLen() != public.BitLen() {
		return output.Failure(output.Conflict, "The guest and VIP address families must match.")
	}
	target["nicUuid"], target["vmUuid"], target["guestNetworkUuid"], target["guestIp"] = nicID, owner, subnet, guest.String()
	return nil
}

func verifyServiceBinding(ctx context.Context, cli *management.InventoryClient, resource string, row management.Inventory, vip, nic, guest string) error {
	bound, err := serviceNICUUID(row)
	if err != nil {
		return err
	}
	if !strings.EqualFold(row.Text("vipUuid"), vip) || !strings.EqualFold(bound, nic) {
		return output.Failure(output.Conflict, "The service readback reports a different VIP or NIC.")
	}
	if guest != "" {
		observed, err := netip.ParseAddr(row.Text("guestIp"))
		if err != nil || observed.String() != guest {
			return output.Failure(output.Conflict, "The service did not retain the selected guest address.")
		}
	}
	vipRow, err := cli.Get(ctx, management.VIPs, vip)
	if err != nil {
		return err
	}
	allocated, vipErr := netip.ParseAddr(vipRow.Text("ip"))
	reported, eipErr := netip.ParseAddr(row.Text("vipIp"))
	if vipErr != nil || eipErr != nil || allocated != reported ||
		resource == management.PortForwardingRules && !allocated.Is4() {
		return output.Failure(output.Conflict, "The reported address differs from the referenced VIP or required IP family.")
	}
	return nil
}

func serviceNICUUID(row management.Inventory) (string, error) {
	value := row["vmNicUuid"]
	if value == nil {
		return "", nil
	}
	id, ok := value.(string)
	if !ok || id != "" && !management.IsUUID(id) {
		return "", output.Failure(output.API, "The service did not report a valid bound NIC UUID.")
	}
	return id, nil
}

func (o *options) serviceBindingCommand(kind, resource, alias string) *cobra.Command {
	root := &cobra.Command{Use: kind, Aliases: []string{alias}, Short: "Manage " + kind + " NIC bindings"}
	addActionPreviewFlags(root)
	root.AddCommand(o.serviceNICBinding(kind, resource, true), o.serviceNICBinding(kind, resource, false))
	return root
}

func (o *options) serviceNICBinding(kind, resource string, attach bool) *cobra.Command {
	action := "detach"
	if attach {
		action = "attach"
	}
	cmd := &cobra.Command{Use: action + " <name-or-uuid>", Short: action + " a " + kind + " NIC and read back its binding", Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	nic := flags.String("nic", "", "Exact NIC UUID for the binding")
	if !attach {
		flags.Lookup("nic").Usage = "Expected exact NIC UUID (defaults to the current binding)"
	}
	vm := flags.String("vm", "", "Optional exact owner VM UUID")
	var usedIP string
	if attach && resource == management.EIPs {
		flags.StringVar(&usedIP, "used-ip", "", "Exact IP allocation UUID on the guest NIC")
	}
	exact := flags.Bool("uuid-only", false, "Require an exact resource UUID")
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for lookup, job and readback")
	yes := flags.BoolP("yes", "y", false, "Confirm the binding change")
	preview := flags.Bool("dry-run", false, "Verify scope without writing")
	flags.StringSlice("fields", nil, "Select service, NIC or operation columns in table output")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		identity := []string{"nicUuid", "vmUuid"}
		if attach {
			identity = append(identity, "requestedGuestIp")
			if resource == management.EIPs {
				identity = append(identity, "usedIpUuid")
			}
		}
		columns, err := o.actionColumns(cmd, networkServiceFields(resource), identity...)
		if err != nil {
			return err
		}
		if *timeout <= 0 || (attach || flags.Changed("nic")) && !management.IsUUID(*nic) || *vm != "" && !management.IsUUID(*vm) {
			return output.Failure(output.Usage, "Attach requires an exact NIC UUID. Any supplied NIC and owner selectors must be UUIDs, and the timeout must be positive.")
		}
		if err := o.requireConfirmation(cmd, kind+" "+action, *preview, *yes); err != nil {
			return err
		}
		contextName, entry, err := o.selected()
		if err != nil {
			return err
		}
		cli, err := management.NewInventoryClient(entry, *preview)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), *timeout)
		defer cancel()
		row, err := cli.Resolve(ctx, resource, args[0], *exact)
		if err != nil {
			return err
		}
		bound, err := serviceNICUUID(row)
		if err != nil {
			return err
		}
		id, vipID := row.Text("uuid"), row.Text("vipUuid")
		nicID := *nic
		if !attach && nicID == "" {
			nicID = bound
		}
		if bound != "" && !strings.EqualFold(bound, nicID) {
			return output.Failure(output.Conflict, "The resource is bound to a different NIC.")
		}
		result := serviceActionResult{Operation: action, Kind: kind, UUID: id, Status: "skipped",
			Target: management.Inventory{"vipUuid": vipID, "nicUuid": nicID}}
		address, err := cli.Get(ctx, management.VIPs, vipID)
		if err != nil {
			return err
		}
		desired := ""
		var detachedNIC management.Inventory
		if attach {
			desired = nicID
			if resource == management.PortForwardingRules {
				ip, err := netip.ParseAddr(address.Text("ip"))
				if err != nil || !ip.Is4() {
					return output.Failure(output.Conflict, "Port forwarding requires an IPv4 VIP.")
				}
			}
			if bound == "" && row.Text("state") != "Enabled" {
				return output.Failure(output.Conflict, "The network service must be Enabled before binding.")
			}
			if err := recordServiceGuest(ctx, cli, address, nicID, *vm, usedIP, result.Target); err != nil {
				return err
			}
			if columns != nil {
				result.Target["requestedGuestIp"] = result.Target["guestIp"]
			}
			if bound == "" {
				if resource == management.EIPs {
					err = cli.CheckEIPCandidate(ctx, id, nicID, result.Target.Text("vmUuid"))
				} else {
					err = cli.CheckPortForwardingCandidate(ctx, id, nicID)
				}
				if err != nil {
					return err
				}
			} else if err := verifyServiceBinding(ctx, cli, resource, row, vipID, nicID, result.Target.Text("guestIp")); err != nil {
				return err
			}
		} else if bound != "" {
			detachedNIC, err = cli.Get(ctx, management.NICs, nicID)
			if err != nil {
				return err
			}
			owner := detachedNIC.Text("vmInstanceUuid")
			if !management.IsUUID(owner) {
				return output.Failure(output.API, "The bound NIC did not report its exact owner VM.")
			}
			if *vm != "" && !strings.EqualFold(owner, *vm) {
				return output.Failure(output.Conflict, "The NIC belongs to a different VM.")
			}
			if columns != nil || *nic == "" {
				result.Target["vmUuid"] = owner
			}
		}
		if columns != nil {
			result.Resource = projectNetworkService(resource, row)
		}
		if *preview || strings.EqualFold(bound, desired) {
			return o.printServiceActionColumns(cmd, result, columns)
		}
		scope := serviceActionScope(result, "NIC", nicID)
		if detachedNIC != nil {
			scope += " on VM " + detachedNIC.Text("vmInstanceUuid")
		}
		confirmed, err := confirmServiceAction(ctx, cmd, action, contextName, scope, *yes)
		if err != nil {
			return err
		}
		if !confirmed {
			return o.printServiceActionColumns(cmd, result, columns)
		}
		if detachedNIC != nil {
			currentNIC, err := cli.Get(ctx, management.NICs, nicID)
			if err != nil {
				return err
			}
			if !strings.EqualFold(currentNIC.Text("vmInstanceUuid"), detachedNIC.Text("vmInstanceUuid")) ||
				!strings.EqualFold(currentNIC.Text("l3NetworkUuid"), detachedNIC.Text("l3NetworkUuid")) {
				return output.Failure(output.Conflict, "The NIC owner or network changed. Query the binding again before continuing.")
			}
		}
		fresh, err := cli.Get(ctx, resource, id)
		if err != nil {
			return err
		}
		if _, err := serviceNICUUID(fresh); err != nil {
			return err
		}
		if !serviceIdentityMatches(resource, row, fresh) {
			return output.Failure(output.Conflict, "The binding changed during confirmation. Query it again before continuing.")
		}
		var outcome management.MutationOutcome
		if resource == management.EIPs {
			outcome, err = cli.ChangeEIPBinding(ctx, id, nicID, pointerIfSet(usedIP), attach)
		} else {
			outcome, err = cli.ChangePortForwardingBinding(ctx, id, nicID, attach)
		}
		if err != nil {
			return o.reportServiceFailure(cmd, result, err, outcome.Unknown)
		}
		observed, err := cli.Get(ctx, resource, id)
		if err == nil {
			err = verifyServiceBinding(ctx, cli, resource, observed, vipID, desired, result.Target.Text("guestIp"))
		}
		if err == nil && resource == management.PortForwardingRules && !forwardingMappingMatches(row, observed) {
			err = output.Failure(output.Conflict, "The forwarding port mapping changed during the binding.")
		}
		if err != nil {
			return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
		}
		result.Status, result.Resource = "succeeded", projectNetworkService(resource, observed)
		return o.printServiceActionColumns(cmd, result, columns)
	}
	return cmd
}

func networkUUIDList(value any) ([]string, error) {
	if value == nil {
		return nil, nil
	}
	list, ok := value.([]any)
	if !ok {
		return nil, output.Failure(output.API, "The network service association is not an array.")
	}
	ids := make([]string, 0, len(list))
	for _, item := range list {
		id, _ := item.(string)
		if !management.IsUUID(id) {
			return nil, output.Failure(output.API, "A network service association omitted its exact UUID.")
		}
		ids = append(ids, strings.ToLower(id))
	}
	return ids, nil
}

func hasServiceNIC(ctx context.Context, cli *management.InventoryClient, group, nic, vm string) (bool, error) {
	params := param.NewQueryParam()
	params.AddQ("securityGroupUuid=" + group).AddQ("vmNicUuid=" + nic).Limit(2).ReplyWithCount(true)
	page, err := cli.Page(ctx, management.SecurityGroupNICs, &params)
	if err != nil {
		return false, err
	}
	if len(page.Items) != *page.Total || len(page.Items) > 1 {
		return false, output.Failure(output.API, "The security group NIC relationship is ambiguous.")
	}
	if len(page.Items) == 0 {
		return false, nil
	}
	row := page.Items[0]
	if !strings.EqualFold(row.Text("securityGroupUuid"), group) || !strings.EqualFold(row.Text("vmNicUuid"), nic) ||
		!strings.EqualFold(row.Text("vmInstanceUuid"), vm) {
		return false, output.Failure(output.Conflict, "The NIC relationship differs from the exact target group, NIC and VM.")
	}
	return true, nil
}
