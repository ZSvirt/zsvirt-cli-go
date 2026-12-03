package command

import (
	"context"
	"fmt"
	"io"
	"net/netip"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

func (o *options) portGroupCommand(name string) *cobra.Command {
	root := &cobra.Command{Use: name, Short: "Manage settings of native port groups"}
	legacy := name == "l3-network"
	if legacy {
		root.Short = "Manage basic L3 networks and native port groups"
		addNetworkPreviewFlags(root)
	}
	root.AddCommand(o.portGroupSettingCommand("add-dns", "Add a DNS server", "dns", legacy),
		o.portGroupSettingCommand("remove-dns", "Remove a DNS server", "dns", legacy),
		o.portGroupSettingCommand("add-host-route", "Add an IPv4 host route", "prefix", legacy),
		o.portGroupSettingCommand("remove-host-route", "Remove an IPv4 host route", "prefix", legacy), o.ipRangeCommand(false, legacy))
	return root
}

func addNetworkPreviewFlags(root *cobra.Command) {
	root.PersistentFlags().Bool("dry-run", false, "Verify the selected scope without writing")
	root.PersistentFlags().StringSlice("fields", nil, "Select columns in table output")
}

func (o *options) portGroupSettingCommand(operation, short, field string, legacy bool) *cobra.Command {
	cmd := &cobra.Command{Use: operation + " <port-group-uuid>", Short: short, Args: cobra.ExactArgs(1)}
	if legacy {
		cmd.Use = operation + " <name-or-uuid>"
	}
	flags := cmd.Flags()
	parent := flags.String("vswitch", "", "Exact parent vSwitch UUID")
	if legacy {
		flags.Lookup("vswitch").Usage = "Exact parent vSwitch UUID for a native port group"
	}
	target := flags.String(field, "", "DNS address or IPv4 route prefix, according to the action")
	var nextHop string
	if operation == "add-host-route" {
		flags.StringVar(&nextHop, "nexthop", "", "Required IPv4 next-hop address")
	}
	if !legacy {
		flags.StringSlice("fields", nil, "Select port group or operation columns in table output")
		flags.Bool("dry-run", false, "Verify the selected scope without writing")
	}
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for lookup, submission and readback")
	yes := flags.BoolP("yes", "y", false, "Confirm the L3 network setting change")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		preview, _ := cmd.Flags().GetBool("dry-run")
		settings := []string{field}
		if field == "prefix" {
			settings = append(settings, "nexthop")
		}
		if legacy {
			settings = append(settings, "l3NetworkUuid")
		}
		columns, err := o.actionColumns(cmd, portGroupColumns, settings...)
		if err != nil {
			return err
		}
		if !validPortGroupSettingScope(args[0], *parent, legacy) || *timeout <= 0 {
			return output.Failure(output.Usage, "Specify a valid L3 target, its vSwitch as required by --help, and a positive request timeout.")
		}
		wanted, err := parseNetworkSetting(field, *target, nextHop, operation == "add-host-route")
		if err != nil {
			return err
		}
		if err := o.requireConfirmation(cmd, "L3 network "+operation, preview, *yes); err != nil {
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
		network, err := resolveL3SettingTarget(ctx, cli, args[0], *parent, legacy)
		if err != nil {
			return err
		}
		found, err := lookupL3Setting(network.row, field, wanted.key)
		if err != nil {
			return err
		}
		add := strings.HasPrefix(operation, "add-")
		if add && found.value != "" && field == "prefix" && found.nextHop != wanted.nextHop {
			return output.Failure(output.Conflict, "A route with that prefix already points to a different next hop.")
		}
		if !add && found.value != "" {
			// Deletion uses the spelling stored by the service, including expanded IPv6.
			wanted.value, wanted.nextHop = found.value, found.nextHop
		}
		result := portGroupResult{Operation: operation, UUID: args[0], VSwitch: *parent,
			Status: "skipped", Changes: management.Inventory{field: wanted.value}}
		network.setResultScope(&result)
		if legacy {
			result.UUID, result.VSwitch = network.row.Text("uuid"), network.row.Text("vSwitchUuid")
		}
		if wanted.nextHop != "" {
			result.Changes["nexthop"] = wanted.nextHop
		}
		if columns != nil {
			network.projectResult(&result, network.row)
		}
		if preview || add == (found.value != "") {
			return o.printPortGroupAction(cmd, result, columns)
		}
		if !*yes {
			target := fmt.Sprintf("%s on %s", wanted.value, network.description())
			confirmed, err := confirmResourceAction(ctx, cmd, operation, contextName, target)
			if err != nil {
				return err
			}
			if !confirmed {
				return o.printPortGroupAction(cmd, result, columns)
			}
			if legacy {
				current, err := network.readback(ctx, cli)
				if err != nil {
					return err
				}
				observed, err := lookupL3Setting(current, field, wanted.key)
				if err != nil {
					return err
				}
				if observed != found {
					return output.Failure(output.Conflict, "The selected setting changed during confirmation.")
				}
			}
		}
		if err := contextFailure(ctx); err != nil {
			return err
		}
		outcome, err := cli.ChangeL3NetworkSetting(ctx, result.UUID, operation, wanted.value, wanted.nextHop)
		if err != nil {
			return o.reportPortGroupResourceFailure(cmd, result, err, outcome.Unknown)
		}
		updated, err := network.readback(ctx, cli)
		if err == nil {
			var observed networkSetting
			observed, err = lookupL3Setting(updated, field, wanted.key)
			if err == nil && (add != (observed.value != "") || add && observed.nextHop != wanted.nextHop) {
				err = output.Failure(output.Conflict, "The network setting did not read back as requested.")
			}
		}
		if err != nil {
			failure := &output.Error{Code: output.Describe(err).Code, Phase: "resource",
				Message: "The network setting outcome is unknown. Query the same L3 network before retrying."}
			return o.reportPortGroupResourceFailure(cmd, result, failure, true)
		}
		result.Status = "succeeded"
		if columns != nil {
			network.projectResult(&result, updated)
		}
		return o.printPortGroupAction(cmd, result, columns)
	}
	return cmd
}

type networkSetting struct {
	key, value, nextHop string
}

func parseNetworkSetting(field, value, nextHop string, requireNextHop bool) (networkSetting, error) {
	if field == "dns" {
		addr, err := netip.ParseAddr(value)
		if err != nil || addr.Zone() != "" {
			return networkSetting{}, output.Failure(output.Usage, "Expected a DNS IPv4 or IPv6 address without a zone.")
		}
		return networkSetting{key: addr.String(), value: addr.String()}, nil
	}
	prefix, err := netip.ParsePrefix(value)
	if err != nil || !prefix.Addr().Is4() || prefix != prefix.Masked() {
		return networkSetting{}, output.Failure(output.Usage, "Expected a canonical IPv4 network prefix.")
	}
	if requireNextHop {
		addr, err := netip.ParseAddr(nextHop)
		if err != nil || !addr.Is4() {
			return networkSetting{}, output.Failure(output.Usage, "Expected an IPv4 next-hop address.")
		}
		nextHop = addr.String()
	}
	return networkSetting{key: prefix.String(), value: prefix.String(), nextHop: nextHop}, nil
}

func lookupL3Setting(row management.Inventory, field, key string) (networkSetting, error) {
	value := row["dns"]
	if field == "prefix" {
		value = row["hostRoute"]
	}
	if value == nil {
		return networkSetting{}, nil
	}
	entries, ok := value.([]any)
	if !ok {
		return networkSetting{}, output.Failure(output.API, "The L3 network contains an invalid setting array.")
	}
	var found networkSetting
	for _, entry := range entries {
		var old networkSetting
		switch field {
		case "dns":
			old.value, _ = entry.(string)
			addr, err := netip.ParseAddr(old.value)
			if err != nil || addr.Zone() != "" {
				return networkSetting{}, output.Failure(output.API, "The L3 network contains an invalid DNS entry.")
			}
			old.key = addr.String()
		case "prefix":
			route, _ := entry.(map[string]any)
			if !strings.EqualFold(management.Inventory(route).Text("l3NetworkUuid"), row.Text("uuid")) {
				return networkSetting{}, output.Failure(output.API, "A route belongs to a different L3 network.")
			}
			old.value = management.Inventory(route).Text("prefix")
			prefix, err := netip.ParsePrefix(old.value)
			addr, addrErr := netip.ParseAddr(management.Inventory(route).Text("nexthop"))
			if err != nil || addrErr != nil || !prefix.Addr().Is4() || !addr.Is4() {
				return networkSetting{}, output.Failure(output.API, "The L3 network contains an invalid route.")
			}
			old.key, old.nextHop = prefix.Masked().String(), addr.String()
		}
		if old.key == key {
			if found.value != "" {
				return networkSetting{}, output.Failure(output.Conflict, "Multiple settings match the same address or prefix.")
			}
			found = old
		}
	}
	return found, nil
}

func validPortGroupSettingScope(selector, parent string, legacy bool) bool {
	return (management.IsUUID(selector) || legacy && strings.TrimSpace(selector) != "") &&
		(management.IsUUID(parent) || legacy && parent == "")
}

type l3SettingTarget struct {
	row         management.Inventory
	backingType string
}

func resolveL3SettingTarget(ctx context.Context, cli *management.InventoryClient, selector, parent string, legacy bool) (l3SettingTarget, error) {
	if !legacy {
		row, err := readVerifiedPortGroup(ctx, cli, selector, parent)
		return l3SettingTarget{row: row}, err
	}
	row, err := cli.Resolve(ctx, management.L3Networks, selector, false)
	if err != nil {
		return l3SettingTarget{}, err
	}
	switch row.Text("type") {
	case "portGroup":
		port, err := resolveServicePortGroup(ctx, cli, row.Text("uuid"), parent, true)
		return l3SettingTarget{row: port}, err
	case management.BasicL3NetworkType:
		if parent != "" {
			return l3SettingTarget{}, output.Failure(output.Usage, "--vswitch requires a native port group.")
		}
		backing, err := readBasicL3Backing(ctx, cli, row)
		return l3SettingTarget{row: row, backingType: backing.Text("type")}, err
	default:
		return l3SettingTarget{}, output.Failure(output.Conflict, "The L3 network type is unsupported for this action.")
	}
}

func (target l3SettingTarget) readback(ctx context.Context, cli *management.InventoryClient) (management.Inventory, error) {
	id, l2 := target.row.Text("uuid"), target.row.Text("l2NetworkUuid")
	if target.backingType != "" {
		zone := target.row.Text("zoneUuid")
		current, err := cli.Get(ctx, management.L3Networks, id)
		if err != nil {
			return nil, err
		}
		if !basicL3Scope(current, l2, zone) {
			return nil, output.Failure(output.Conflict, "The basic L3 network or its backing L2 scope changed.")
		}
		return current, verifyBasicL3Backing(ctx, cli, l2, zone, target.backingType)
	}
	current, err := readVerifiedPortGroup(ctx, cli, id, target.row.Text("vSwitchUuid"))
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(current.Text("l2NetworkUuid"), l2) {
		return nil, output.Failure(output.Conflict, "The port group's underlying L2 network changed.")
	}
	return current, nil
}

func (target l3SettingTarget) setResultScope(result *portGroupResult) {
	result.L2 = target.row.Text("l2NetworkUuid")
	if target.backingType != "" {
		result.Zone = target.row.Text("zoneUuid")
	} else if result.VSwitch == "" {
		result.VSwitch = target.row.Text("vSwitchUuid")
	}
}

func (target l3SettingTarget) projectResult(result *portGroupResult, row management.Inventory) {
	if target.backingType != "" {
		result.BasicL3 = simpleListRow(row, management.L3Networks, basicL3Fields)
	} else {
		result.PortGroup = simpleListRow(row, management.PortGroups, portGroupColumns)
	}
}

func (target l3SettingTarget) description() string {
	if target.backingType != "" {
		return fmt.Sprintf("L3 network %s on L2 %s in zone %s", target.row.Text("uuid"), target.row.Text("l2NetworkUuid"), target.row.Text("zoneUuid"))
	}
	return fmt.Sprintf("port group %s of vSwitch %s", target.row.Text("uuid"), target.row.Text("vSwitchUuid"))
}

func readVerifiedPortGroup(ctx context.Context, cli *management.InventoryClient, id, parent string) (management.Inventory, error) {
	if _, err := cli.Get(ctx, management.VSwitches, parent); err != nil {
		return nil, err
	}
	row, err := cli.Get(ctx, management.PortGroups, id)
	if err != nil {
		return nil, err
	}
	if err := cli.CheckPortGroupParent(ctx, row, parent); err != nil {
		return nil, err
	}
	return row, nil
}

func (o *options) describePortGroupCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "port-group <uuid>", Short: "Describe port group relationships, DNS and host routes", Args: cobra.ExactArgs(1)}
	parent := cmd.Flags().String("vswitch", "", "Exact parent vSwitch UUID")
	timeout := cmd.Flags().Duration("request-timeout", authTimeout, "Deadline for port group detail and relationship lookups")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if !management.IsUUID(args[0]) || !management.IsUUID(*parent) || *timeout <= 0 {
			return output.Failure(output.Usage, "Expected exact port group and vSwitch UUIDs and a positive request timeout.")
		}
		_, entry, err := o.selected()
		if err != nil {
			return err
		}
		cli, err := management.NewInventoryClient(entry, true)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), *timeout)
		defer cancel()
		row, err := readVerifiedPortGroup(ctx, cli, args[0], *parent)
		if err != nil {
			return err
		}
		projected := simpleListRow(row, management.PortGroups, portGroupColumns)
		projected["dns"], projected["hostRoute"] = row["dns"], row["hostRoute"]
		projected["category"], projected["system"] = row["category"], row["system"]
		return o.print(cmd, projected, func(w io.Writer) error { return output.YAML(w, projected) })
	}
	return cmd
}
