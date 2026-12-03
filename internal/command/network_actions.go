package command

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/network"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/query"
)

type portGroupChange struct {
	Operation     string                 `json:"operation" yaml:"operation"`
	VMUUID        string                 `json:"vmUuid" yaml:"vmUuid"`
	PortGroupUUID string                 `json:"portGroupUuid,omitempty" yaml:"portGroupUuid,omitempty"`
	VSwitchUUID   string                 `json:"vSwitchUuid,omitempty" yaml:"vSwitchUuid,omitempty"`
	L3NetworkUUID string                 `json:"l3NetworkUuid,omitempty" yaml:"l3NetworkUuid,omitempty"`
	BasicL2UUID   string                 `json:"l2NetworkUuid,omitempty" yaml:"l2NetworkUuid,omitempty"`
	NICUUID       string                 `json:"nicUuid,omitempty" yaml:"nicUuid,omitempty"`
	Status        string                 `json:"status" yaml:"status"`
	Outcome       string                 `json:"outcome,omitempty" yaml:"outcome,omitempty"`
	Binding       *network.Binding       `json:"binding,omitempty" yaml:"binding,omitempty"`
	Requested     *networkAdapterOptions `json:"requested,omitempty" yaml:"requested,omitempty"`
	l2NetworkUUID string
	basic         *l3SettingTarget
}

func (change portGroupChange) networkID() string {
	if change.basic != nil {
		return change.L3NetworkUUID
	}
	return change.PortGroupUUID
}

func (change portGroupChange) networkDescription() string {
	if change.basic != nil {
		return change.basic.description()
	}
	return fmt.Sprintf("port group %s on vSwitch %s", change.PortGroupUUID, change.VSwitchUUID)
}

type networkAdapterOptions struct {
	StaticIP   string `json:"staticIp,omitempty" yaml:"staticIp,omitempty"`
	DriverType string `json:"driverType,omitempty" yaml:"driverType,omitempty"`
	MAC        string `json:"mac,omitempty" yaml:"mac,omitempty"`
}

func (o *options) portGroupAction(operation string, attach bool) *cobra.Command {
	label := "Detach a VM network adapter from a native port group"
	alias := "detach-l3"
	if attach {
		label = "Attach a VM to a native port group"
		alias = "attach-l3"
	}
	cmd := &cobra.Command{Use: operation + " <vm-uuid>", Short: label, Args: cobra.ExactArgs(1), Aliases: []string{alias}}
	flags := cmd.Flags()
	groupID := flags.String("port-group", "", "Exact parent port group UUID")
	l3Network := flags.String("l3-network", "", "Basic L3 or native port group name or UUID for compatibility")
	switchID := flags.String("vswitch", "", "Exact parent vSwitch UUID")
	var nicID string
	var adapter networkAdapterOptions
	if attach {
		flags.StringVar(&adapter.StaticIP, "static-ip", "", "Request a static IPv4 or IPv6 address")
		flags.StringVar(&adapter.DriverType, "driver-type", "", "Request a NIC driver supported by the platform")
		flags.StringVar(&adapter.MAC, "mac", "", "Request a custom unicast MAC address")
	} else {
		flags.StringVar(&nicID, "nic", "", "Exact NIC UUID to detach")
	}
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for lookups, submission and readback")
	yes := flags.BoolP("yes", "y", false, "Confirm the network binding change")
	dryRun := flags.Bool("dry-run", false, "Verify targets without writing")
	exact := flags.Bool("uuid-only", false, "Return the exact device operation result in JSON")
	flags.StringSlice("fields", nil, "Select NIC binding or operation columns in table output")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		schema := []string{"vmUuid", "nicUuid", "portGroupUuid", "vSwitchUuid", "l3NetworkUuid", "l2NetworkUuid", "bindingStatus"}
		if attach {
			schema = append(schema, "requestedStaticIp", "requestedDriverType", "requestedMac")
		}
		columns, err := o.actionColumns(cmd, schema)
		if err != nil {
			return err
		}
		legacy := cmd.CalledAs() == alias || flags.Changed("l3-network")
		selector := *groupID
		if flags.Changed("l3-network") {
			if flags.Changed("port-group") || strings.TrimSpace(*l3Network) == "" {
				return output.Failure(output.Usage, "Specify a nonempty --l3-network or --port-group once.")
			}
			selector = *l3Network
		}
		if *timeout <= 0 {
			return output.Failure(output.Usage, "Request timeout must be positive.")
		}
		if legacy {
			if strings.TrimSpace(args[0]) == "" || selector == "" && (attach || nicID == "") {
				return output.Failure(output.Usage, "Provide a VM and L3 network selector, or an exact NIC for detach.")
			}
			if flags.Changed("port-group") && !management.IsUUID(*groupID) ||
				flags.Changed("vswitch") && !management.IsUUID(*switchID) || flags.Changed("nic") && !management.IsUUID(nicID) {
				return output.Failure(output.Usage, "Use exact UUIDs for --port-group, --vswitch and --nic when supplied.")
			}
			if *exact && (!management.IsUUID(args[0]) || selector != "" && !management.IsUUID(selector) || !attach && nicID == "") {
				return output.Failure(output.Usage, "Exact mode requires resource UUIDs and a NIC UUID for detach.")
			}
		} else if !management.IsUUID(args[0]) || !management.IsUUID(*groupID) || !management.IsUUID(*switchID) || !attach && !management.IsUUID(nicID) {
			return output.Failure(output.Usage, "Expected exact UUIDs for all resource identifiers.")
		}
		if *exact && (o.format != "json" || !*yes && !*dryRun) {
			return output.Failure(output.Usage, "Exact UUID mode requires -o json and --yes or --dry-run.")
		}
		requested := adapter
		if err := requested.validate(cmd); err != nil {
			return err
		}
		if err := o.requireConfirmation(cmd, "VM "+operation, *dryRun, *yes); err != nil {
			return err
		}
		contextName, entry, err := o.selected()
		if err != nil {
			return err
		}
		client, err := management.NewInventoryClient(entry, *dryRun)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), *timeout)
		defer cancel()
		vm, err := client.Resolve(ctx, management.Instances, args[0], *exact || !legacy)
		if err != nil {
			return err
		}
		if state := vm.Text("state"); !strings.EqualFold(state, "Running") && !strings.EqualFold(state, "Stopped") {
			return output.Failure(output.Conflict, "Changing a VM network binding requires Running or Stopped state.")
		}
		vmID := args[0]
		if legacy {
			vmID = vm.Text("uuid")
		}
		change := portGroupChange{
			Operation: operation, VMUUID: vmID, PortGroupUUID: *groupID, VSwitchUUID: *switchID, NICUUID: nicID, Status: "skipped",
		}
		if requested != (networkAdapterOptions{}) {
			change.Requested = &requested
		}
		if legacy {
			err = prepareCompatibleVMNetworkAction(ctx, client, &change, vm, selector, attach, flags.Changed("port-group"))
		} else {
			err = checkPortGroupAction(ctx, client, &change, attach)
		}
		if err != nil {
			return err
		}
		if *dryRun {
			return o.printPortGroupChange(cmd, change, *exact, columns)
		}
		if !*yes {
			question := "Attach " + change.networkDescription()
			for _, option := range []struct{ name, value string }{
				{"static IP", requested.StaticIP}, {"driver", requested.DriverType}, {"MAC", requested.MAC},
			} {
				if option.value != "" {
					question += fmt.Sprintf(" with %s %q", option.name, option.value)
				}
			}
			question += " to"
			if !attach {
				question = fmt.Sprintf("Detach NIC %s from %s for", change.NICUUID, change.networkDescription())
			}
			confirmed, err := confirmVMAction(ctx, cmd, question, contextName, vmID)
			if err != nil {
				return err
			}
			if !confirmed {
				return o.printPortGroupChange(cmd, change, false, columns)
			}
			if legacy {
				if err := recheckCompatibleVMNetwork(ctx, client, &change, vm, attach); err != nil {
					return err
				}
			}
		}
		if err := contextFailure(ctx); err != nil {
			return err
		}
		var outcome management.MutationOutcome
		if attach {
			params, prepareErr := requested.attachParams(change.networkID())
			if prepareErr != nil {
				return prepareErr
			}
			outcome, err = client.AttachVMNetwork(ctx, vmID, change.networkID(), params)
		} else {
			outcome, err = client.DetachPortGroup(ctx, change.NICUUID)
		}
		if err == nil {
			previousL2 := change.l2NetworkUUID
			err = verifyPortGroupAction(ctx, client, &change, attach)
			if err == nil && legacy && attach && !strings.EqualFold(previousL2, change.l2NetworkUUID) {
				err = &output.Error{Code: output.Conflict, Phase: "resource",
					Message: "The NIC attached to a different underlying L2 network. Read back the VM and NIC in this context before retrying."}
			}
			outcome.Unknown = err != nil
		}
		if err != nil {
			change.Status = "failed"
			if outcome.Unknown {
				change.Outcome = "unknown"
			}
			if o.format == "json" || o.format == "yaml" {
				if printErr := o.printPortGroupChange(cmd, change, false, nil); printErr != nil {
					return printErr
				}
			}
			return err
		}
		change.Status = "succeeded"
		return o.printPortGroupChange(cmd, change, *exact, columns)
	}
	return cmd
}

func prepareCompatibleVMNetworkAction(ctx context.Context, client *management.InventoryClient, change *portGroupChange, vm management.Inventory, selector string, attach, nativeOnly bool) error {
	if selector == "" {
		row, err := client.Get(ctx, management.NICs, change.NICUUID)
		if err != nil {
			return err
		}
		selector = row.Text("l3NetworkUuid")
		if !strings.EqualFold(row.Text("vmInstanceUuid"), change.VMUUID) || !management.IsUUID(selector) {
			return output.Failure(output.Conflict, "The NIC does not identify the selected VM and an exact L3 network.")
		}
	}
	target, err := resolveL3SettingTarget(ctx, client, selector, change.VSwitchUUID, true)
	if err != nil {
		return err
	}
	change.l2NetworkUUID = target.row.Text("l2NetworkUuid")
	if target.backingType != "" {
		if nativeOnly {
			return output.Failure(output.Usage, "--port-group requires a native port group.")
		}
		change.basic = &target
		change.L3NetworkUUID = target.row.Text("uuid")
		change.BasicL2UUID = change.l2NetworkUUID
	} else {
		change.PortGroupUUID, change.VSwitchUUID = target.row.Text("uuid"), target.row.Text("vSwitchUuid")
	}
	return checkCompatibleVMNetwork(ctx, client, change, vm, attach)
}

func checkCompatibleVMNetwork(ctx context.Context, client *management.InventoryClient, change *portGroupChange, vm management.Inventory, attach bool) error {
	if change.basic != nil {
		if !strings.EqualFold(vm.Text("zoneUuid"), change.basic.row.Text("zoneUuid")) {
			return output.Failure(output.Conflict, "The VM and basic L3 network must share a verified Zone.")
		}
		if attach {
			cluster := vm.Text("clusterUuid")
			if !management.IsUUID(cluster) {
				return output.Failure(output.Conflict, "The VM has no verified cluster for attaching a basic L3.")
			}
			placement := vmCreationPlacement{zone: vm.Text("zoneUuid"), cluster: cluster}
			if err := placement.verifyBasicNetwork(ctx, client, change.basic.row); err != nil {
				return err
			}
		}
	}
	if attach {
		return requireNoVMPortGroupNIC(ctx, client, change)
	}
	if change.NICUUID == "" {
		rows, err := portGroupNICs(ctx, client, change.VMUUID, change.networkID())
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return output.Failure(output.NotFound, "The VM has no NIC on the selected L3 network.")
		}
		if len(rows) != 1 {
			return output.Failure(output.Conflict, "Multiple VM NICs are attached to that L3 network. Supply --nic with an exact UUID.")
		}
		change.NICUUID = rows[0].Text("uuid")
	}
	l2 := change.l2NetworkUUID
	if err := readExactNICBinding(ctx, client, change); err != nil {
		return err
	}
	if !strings.EqualFold(l2, change.l2NetworkUUID) {
		return output.Failure(output.Conflict, "The NIC and selected L3 report different underlying L2 networks.")
	}
	return nil
}

func recheckCompatibleVMNetwork(ctx context.Context, client *management.InventoryClient, change *portGroupChange, vm management.Inventory, attach bool) error {
	if change.basic != nil {
		currentVM, err := client.Get(ctx, management.Instances, change.VMUUID)
		if err != nil {
			return err
		}
		if state := currentVM.Text("state"); !strings.EqualFold(state, "Running") && !strings.EqualFold(state, "Stopped") {
			return output.Failure(output.Conflict, "The VM state changed during confirmation.")
		}
		row, err := change.basic.readback(ctx, client)
		if err != nil {
			return err
		}
		change.basic.row = row
		return checkCompatibleVMNetwork(ctx, client, change, currentVM, attach)
	}
	l2 := change.l2NetworkUUID
	if err := prepareCompatibleVMNetworkAction(ctx, client, change, vm, change.PortGroupUUID, attach, true); err != nil {
		return err
	}
	if !strings.EqualFold(l2, change.l2NetworkUUID) {
		return output.Failure(output.Conflict, "The port group's L2 binding changed during confirmation.")
	}
	return nil
}

func (options *networkAdapterOptions) validate(cmd *cobra.Command) error {
	if cmd.Flags().Changed("static-ip") {
		ip, err := netip.ParseAddr(options.StaticIP)
		if err != nil || ip.Zone() != "" || ip.Is4In6() || ip.IsUnspecified() || ip.IsMulticast() {
			return output.Failure(output.Usage, "Expected an IPv4 or IPv6 unicast address for --static-ip.")
		}
		options.StaticIP = ip.String()
	}
	if cmd.Flags().Changed("driver-type") && (options.DriverType == "" || strings.ContainsAny(options.DriverType, " \t\r\n")) {
		return output.Failure(output.Usage, "Expected a driver name for --driver-type.")
	}
	if cmd.Flags().Changed("mac") {
		mac, err := net.ParseMAC(options.MAC)
		if err != nil || len(mac) != 6 || mac[0]&1 != 0 || mac.String() == "00:00:00:00:00:00" {
			return output.Failure(output.Usage, "Expected a six-byte unicast address for --mac.")
		}
		options.MAC = mac.String()
	}
	return nil
}

func (options networkAdapterOptions) attachParams(portGroupID string) (param.AttachL3NetworkToVmParamDetail, error) {
	params := param.AttachL3NetworkToVmParamDetail{
		StaticIp: pointerIfSet(options.StaticIP), DriverType: pointerIfSet(options.DriverType),
	}
	if options.MAC != "" {
		// ZSVirt validates and allocates the address from VmNicParam.mac during attach.
		spec, err := json.Marshal(map[string]string{"l3NetworkUuid": portGroupID, "mac": options.MAC})
		if err != nil {
			return params, output.Failure(output.General, "Unable to encode the requested NIC settings.")
		}
		params.VmNicParams = pointerIfSet(string(spec))
	}
	return params, nil
}

func checkPortGroupAction(ctx context.Context, client *management.InventoryClient, change *portGroupChange, attach bool) error {
	if !attach {
		return readExactNICBinding(ctx, client, change)
	}
	group, err := client.Get(ctx, management.PortGroups, change.PortGroupUUID)
	if err != nil {
		return err
	}
	if !strings.EqualFold(group.Text("vSwitchUuid"), change.VSwitchUUID) || !management.IsUUID(group.Text("l2NetworkUuid")) {
		return output.Failure(output.Conflict, "The port group does not identify the selected vSwitch and a valid underlying L2 network.")
	}
	change.l2NetworkUUID = group.Text("l2NetworkUuid")
	if _, err := client.Get(ctx, management.VSwitches, change.VSwitchUUID); err != nil {
		return err
	}
	return requireNoVMPortGroupNIC(ctx, client, change)
}

func requireNoVMPortGroupNIC(ctx context.Context, client *management.InventoryClient, change *portGroupChange) error {
	rows, err := portGroupNICs(ctx, client, change.VMUUID, change.networkID())
	if err != nil {
		return err
	}
	if len(rows) != 0 {
		return output.Failure(output.Conflict, "The VM already has a NIC on the selected L3 network. Read its binding before retrying.")
	}
	return nil
}

func portGroupNICs(ctx context.Context, client *management.InventoryClient, vmID, portGroupID string) ([]management.Inventory, error) {
	params := param.NewQueryParam()
	params.AddQ("vmInstanceUuid=" + vmID).AddQ("l3NetworkUuid=" + portGroupID)
	page, err := query.Run(ctx, client, management.NICs, &params, true, 0, 0)
	if err != nil {
		return nil, err
	}
	for _, row := range page.Items {
		if !strings.EqualFold(row.Text("vmInstanceUuid"), vmID) || !strings.EqualFold(row.Text("l3NetworkUuid"), portGroupID) {
			return nil, output.Failure(output.API, "A NIC query returned a different VM or port group identity.")
		}
	}
	return page.Items, nil
}

func readExactNICBinding(ctx context.Context, client *management.InventoryClient, change *portGroupChange) error {
	if change.basic != nil {
		row, err := client.Get(ctx, management.NICs, change.NICUUID)
		if err != nil {
			return err
		}
		if !strings.EqualFold(row.Text("vmInstanceUuid"), change.VMUUID) ||
			!strings.EqualFold(row.Text("l3NetworkUuid"), change.L3NetworkUUID) {
			return output.Failure(output.Conflict, "The NIC does not identify the selected VM and basic L3 network.")
		}
		if _, err := change.basic.readback(ctx, client); err != nil {
			return err
		}
		if change.Requested != nil && !change.Requested.matches(row, change.L3NetworkUUID) {
			return output.Failure(output.Conflict, "The NIC inventory does not confirm the requested adapter settings.")
		}
		change.Binding = &network.Binding{Status: "resolved", L3NetworkUUID: change.L3NetworkUUID, L2NetworkUUID: change.l2NetworkUUID}
		return nil
	}
	detail, err := network.DescribeNIC(ctx, client, change.NICUUID)
	if err != nil {
		return err
	}
	if detail.Binding.Status == "restricted" {
		return output.Failure(output.Auth, "Reading the selected NIC relationship requires additional permissions.")
	}
	if detail.Binding.Status != "resolved" || !strings.EqualFold(detail.Resource.Text("vmInstanceUuid"), change.VMUUID) ||
		change.PortGroupUUID != "" && !strings.EqualFold(detail.Binding.PortGroupUUID, change.PortGroupUUID) ||
		change.VSwitchUUID != "" && !strings.EqualFold(detail.Binding.VSwitchUUID, change.VSwitchUUID) {
		return output.Failure(output.Conflict, "The NIC does not identify the selected VM, port group and vSwitch.")
	}
	if change.PortGroupUUID == "" {
		change.PortGroupUUID = detail.Binding.PortGroupUUID
	}
	if change.VSwitchUUID == "" {
		change.VSwitchUUID = detail.Binding.VSwitchUUID
	}
	change.Binding = &detail.Binding
	change.l2NetworkUUID = detail.Binding.L2NetworkUUID
	if change.Requested != nil && !change.Requested.matches(detail.Resource, change.PortGroupUUID) {
		return output.Failure(output.Conflict, "The NIC inventory does not confirm the requested adapter settings.")
	}
	return nil
}

func (options networkAdapterOptions) matches(row management.Inventory, portGroupID string) bool {
	if options.MAC != "" && !strings.EqualFold(row.Text("mac"), options.MAC) {
		return false
	}
	if options.DriverType != "" && row.Text("driverType") != options.DriverType {
		return false
	}
	if options.StaticIP == "" {
		return true
	}
	expected := netip.MustParseAddr(options.StaticIP) // Parsed before submission.
	if actual, err := netip.ParseAddr(row.Text("ip")); err == nil && actual == expected {
		return true
	}
	usedIPs, _ := row["usedIps"].([]any)
	for _, item := range usedIPs {
		values, _ := item.(map[string]any)
		address := management.Inventory(values)
		if !strings.EqualFold(address.Text("l3NetworkUuid"), portGroupID) ||
			!strings.EqualFold(address.Text("vmNicUuid"), row.Text("uuid")) {
			continue
		}
		if actual, err := netip.ParseAddr(address.Text("ip")); err == nil && actual == expected {
			return true
		}
	}
	return false
}

func verifyPortGroupAction(ctx context.Context, client *management.InventoryClient, change *portGroupChange, attach bool) error {
	var err error
	if attach {
		var rows []management.Inventory
		rows, err = portGroupNICs(ctx, client, change.VMUUID, change.networkID())
		if err == nil && len(rows) == 1 {
			change.NICUUID = rows[0].Text("uuid")
			err = readExactNICBinding(ctx, client, change)
			if err == nil {
				return nil
			}
		}
	} else {
		_, err = client.Get(ctx, management.NICs, change.NICUUID)
		if output.Describe(err).Code == output.NotFound {
			err = nil
			if change.basic != nil {
				_, err = change.basic.readback(ctx, client)
			}
			if err == nil {
				change.Binding = nil
				return nil
			}
		}
	}
	code := output.Conflict
	if err != nil {
		code = output.Describe(err).Code
	}
	message := "NIC binding change is unconfirmed."
	if change.Requested != nil {
		message = "NIC binding or adapter settings are unconfirmed."
	}
	return &output.Error{Code: code, Phase: "resource", Message: message + " Read back the listed VM and NIC in this context before retrying."}
}

func (o *options) printPortGroupChange(cmd *cobra.Command, change portGroupChange, exact bool, columns []string) error {
	if exact {
		result := struct {
			Operation string `json:"operation"`
			Target    string `json:"targetUuid"`
			UUID      string `json:"uuid,omitempty"`
			Status    string `json:"status"`
		}{Operation: "attach-nic", Target: change.VMUUID, Status: change.Status}
		if change.Operation == "detach-port-group" {
			result.Operation = "detach-nic"
			result.Target = change.NICUUID
		}
		if change.Status == "succeeded" {
			result.UUID = change.NICUUID
		}
		return o.print(cmd, result, nil)
	}
	if columns != nil {
		return o.print(cmd, change, func(w io.Writer) error {
			row := management.Inventory{
				"vmUuid": change.VMUUID, "nicUuid": change.NICUUID, "portGroupUuid": change.PortGroupUUID,
				"vSwitchUuid": change.VSwitchUUID, "l3NetworkUuid": change.networkID(), "l2NetworkUuid": change.l2NetworkUUID,
				"operation": change.Operation, "operationStatus": change.Status, "outcome": change.Outcome,
			}
			if change.Binding != nil {
				row["bindingStatus"] = change.Binding.Status
			}
			if change.Requested != nil {
				row["requestedStaticIp"] = change.Requested.StaticIP
				row["requestedDriverType"] = change.Requested.DriverType
				row["requestedMac"] = change.Requested.MAC
			}
			return printRows(w, columns, []management.Inventory{row})
		})
	}
	return o.print(cmd, change, func(w io.Writer) error { return output.YAML(w, change) })
}
