package command

import (
	"context"
	"fmt"
	"io"
	"maps"
	"net/netip"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type serviceActionResult struct {
	Operation string               `json:"operation" yaml:"operation"`
	Kind      string               `json:"kind" yaml:"kind"`
	UUID      string               `json:"uuid" yaml:"uuid"`
	Status    string               `json:"status" yaml:"status"`
	Outcome   string               `json:"outcome,omitempty" yaml:"outcome,omitempty"`
	Target    management.Inventory `json:"target,omitempty" yaml:"target,omitempty"`
	Resource  management.Inventory `json:"resource,omitempty" yaml:"resource,omitempty"`
}

func (o *options) addNetworkServiceResources(root *cobra.Command, operation string) {
	root.AddCommand(
		o.networkServiceResource(operation, "security-group", management.SecurityGroups),
		o.networkServiceResource(operation, "vip", management.VIPs),
		o.networkServiceResource(operation, "eip", management.EIPs),
	)
	if operation != "update" {
		root.AddCommand(o.networkServiceResource(operation, "port-forwarding", management.PortForwardingRules))
	}
}

func (o *options) networkServiceResource(operation, kind, resource string) *cobra.Command {
	cmd := &cobra.Command{Use: kind + " <name-or-uuid>", Short: operation + " a " + kind + " and verify its inventory", Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	var id, name, description, port, parent, vip, nic, vm, usedIP, requiredIP, ipRange, allocator string
	var tagIDs, systemTags, userTags []string
	var forwarding forwardingCreateOptions
	var family int
	if operation == "create" {
		cmd.Use = kind + " <name>"
		flags.StringVar(&id, "resource-uuid", "", "New resource UUID (generated when omitted)")
		flags.StringSliceVar(&tagIDs, "tag", nil, "Existing tag UUIDs")
		flags.StringSliceVar(&systemTags, "system-tag", nil, "System tags to pass to the server")
		flags.StringSliceVar(&userTags, "user-tag", nil, "User tags to pass to the server")
		switch resource {
		case management.VIPs:
			flags.StringVar(&port, "port-group", "", "Native port group name or UUID")
			flags.StringVar(&port, "l3-network", "", "Basic L3 network or native port group name or UUID")
			flags.StringVar(&parent, "vswitch", "", "Optional exact parent vSwitch UUID")
			flags.StringVar(&ipRange, "ip-range", "", "Exact IP range UUID")
			flags.StringVar(&requiredIP, "required-ip", "", "Allocate a specific IP address")
			flags.StringVar(&allocator, "allocator-strategy", "", "Server IP allocator strategy")
			flags.IntVar(&family, "ip-version", 0, "IP family (4 or 6)")
		case management.EIPs:
			flags.StringVar(&vip, "vip", "", "VIP name or UUID")
			flags.StringVar(&nic, "nic", "", "Optional exact guest NIC UUID")
			flags.StringVar(&vm, "vm", "", "Optional exact owner VM UUID when selecting a NIC")
			flags.StringVar(&usedIP, "used-ip", "", "Exact allocated address UUID on the NIC")
		case management.PortForwardingRules:
			flags.StringVar(&vip, "vip", "", "IPv4 VIP name or UUID")
			flags.StringVar(&nic, "nic", "", "Optional exact guest NIC UUID")
			flags.StringVar(&vm, "vm", "", "Optional exact owner VM UUID when selecting a NIC")
			flags.StringVar(&forwarding.protocol, "protocol", "", "Forwarding protocol (TCP or UDP)")
			flags.IntVar(&forwarding.vipStart, "vip-port", 0, "First public port (inclusive)")
			flags.IntVar(&forwarding.vipEnd, "vip-port-end", 0, "Last public port (inclusive)")
			flags.IntVar(&forwarding.guestStart, "private-port", 0, "First guest port (inclusive)")
			flags.IntVar(&forwarding.guestEnd, "private-port-end", 0, "Last guest port (inclusive)")
			flags.StringVar(&forwarding.cidr, "allowed-cidr", "", "Allowed IPv4 CIDR")
		case management.SecurityGroups:
			flags.IntVar(&family, "ip-version", 0, "IP family (4 or 6)")
		}
	}
	if operation == "update" {
		flags.StringVar(&name, "name", "", "New resource name")
		flags.StringSlice("fields", nil, "Select service or operation columns in table output")
	}
	if operation != "delete" {
		flags.StringVarP(&description, "description", "d", "", "Resource description")
	}
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for lookup, job and readback")
	exact := flags.Bool("uuid-only", false, "Require UUIDs for resource selectors")
	yes := flags.BoolP("yes", "y", false, "Confirm the service operation")
	dryRun := flags.Bool("dry-run", false, "Verify scope without writing")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		fields := networkServiceFields(resource)
		columns, err := o.actionColumns(cmd, fields)
		if err != nil {
			return err
		}
		if *timeout <= 0 || strings.TrimSpace(args[0]) == "" ||
			flags.Changed("ip-version") && family != 4 && family != 6 ||
			flags.Changed("name") && strings.TrimSpace(name) == "" ||
			flags.Changed("port-group") && flags.Changed("l3-network") {
			return output.Failure(output.Usage, "Specify a resource selector, valid IP family where applicable and a positive timeout.")
		}
		for _, tag := range tagIDs {
			if !management.IsUUID(tag) {
				return output.Failure(output.Usage, "Expected exact UUIDs for existing tags.")
			}
		}
		change := management.NetworkServiceChange{Operation: operation, Resource: resource, Name: name,
			TagIDs: tagIDs, Tags: param.BaseParam{SystemTags: systemTags, UserTags: userTags}}
		if flags.Changed("description") {
			change.Description = &description
		}
		if flags.Changed("ip-version") {
			change.IPVersion = &family
		}
		if operation == "create" {
			if !flags.Changed("resource-uuid") {
				var err error
				id, err = newResourceUUID()
				if err != nil {
					return err
				}
			}
			if !management.IsUUID(id) {
				return output.Failure(output.Usage, "Expected an exact new resource UUID.")
			}
			change.ID, change.Name = id, args[0]
		}
		if operation == "update" && change.Name == "" && change.Description == nil {
			return output.Failure(output.Usage, "Specify --name or --description.")
		}
		if err := o.requireConfirmation(cmd, operation+" "+kind, *dryRun, *yes); err != nil {
			return err
		}
		contextName, entry, err := o.selected()
		if err != nil {
			return err
		}
		cli, err := management.NewInventoryClient(entry, *dryRun)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), *timeout)
		defer cancel()
		result := serviceActionResult{Operation: operation, Kind: kind, Status: "skipped", Target: management.Inventory{}}
		var current management.Inventory
		var vipNetwork l3SettingTarget
		if operation == "create" {
			if err := requireUnusedResource(ctx, cli, resource, id); err != nil {
				return err
			}
			switch resource {
			case management.VIPs:
				vipNetwork, err = resolveServiceL3Target(ctx, cli, port, parent, *exact, flags.Changed("l3-network"))
				if err == nil {
					err = prepareVIPCreate(ctx, cli, vipNetwork, ipRange, requiredIP, allocator, &change, &result)
				}
			case management.EIPs:
				err = prepareEIPCreate(ctx, cli, vip, nic, vm, usedIP, *exact, &change, &result)
			case management.PortForwardingRules:
				err = preparePortForwardingCreate(ctx, cli, vip, nic, vm, *exact, forwarding, &change, &result)
			}
		} else {
			current, err = cli.Resolve(ctx, resource, args[0], *exact)
			if err == nil {
				change.ID = current.Text("uuid")
				if operation == "delete" {
					err = checkNetworkServiceDeletion(ctx, cli, resource, current)
				}
			}
		}
		if err != nil {
			return err
		}
		result.UUID = change.ID
		if change.Name != "" {
			result.Target["name"] = change.Name
		}
		if change.Description != nil {
			result.Target["description"] = *change.Description
		}
		if len(tagIDs)+len(systemTags)+len(userTags) > 0 {
			result.Target["tagCount"] = len(tagIDs) + len(systemTags) + len(userTags)
		}
		if columns != nil {
			result.Resource = projectMetadataPreview(resource, current, result.Target, fields)
		}
		if *dryRun || operation == "update" && serviceMetadataMatches(current, change) {
			return o.printServiceActionColumns(cmd, result, columns)
		}
		scope := kind + " " + change.ID
		if change.NetworkID != "" {
			scope += " on " + vipNetwork.description()
		}
		if change.VIPID != "" {
			scope += " for VIP " + change.VIPID
		}
		if change.NICID != "" {
			scope += " and NIC " + change.NICID
		}
		confirmed, err := confirmServiceAction(ctx, cmd, operation, contextName, scope, *yes)
		if err != nil {
			return err
		}
		if !confirmed {
			return o.printServiceActionColumns(cmd, result, columns)
		}
		if vipNetwork.row != nil && !*yes {
			if _, err := vipNetwork.readback(ctx, cli); err != nil {
				return err
			}
		}
		if operation == "delete" && !*yes {
			fresh, err := cli.Get(ctx, resource, change.ID)
			if err != nil {
				return err
			}
			if !serviceIdentityMatches(resource, current, fresh) {
				return output.Failure(output.Conflict, "The network service association changed during confirmation.")
			}
			if err := checkNetworkServiceDeletion(ctx, cli, resource, fresh); err != nil {
				return err
			}
		}
		outcome, err := cli.ChangeNetworkServiceResource(ctx, change)
		if err != nil {
			return o.reportServiceFailure(cmd, result, err, outcome.Unknown)
		}
		observed, err := cli.Get(ctx, resource, change.ID)
		if operation == "delete" && output.Describe(err).Code == output.NotFound {
			if resource == management.EIPs || resource == management.PortForwardingRules {
				if _, err := cli.Get(ctx, management.VIPs, current.Text("vipUuid")); err != nil {
					return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
				}
			}
			result.Status = "succeeded"
			return o.printServiceAction(cmd, result)
		}
		if err == nil {
			if operation == "delete" || !serviceMetadataMatches(observed, change) {
				err = output.Failure(output.Conflict, "The service inventory differs from the requested state.")
			} else if operation == "create" {
				err = verifyNetworkServiceCreate(ctx, cli, change, result, observed, vipNetwork)
			} else if !serviceIdentityMatches(resource, current, observed) {
				err = output.Failure(output.Conflict, "The network service association changed during the update.")
			}
		}
		if err != nil {
			return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
		}
		result.Status, result.Resource = "succeeded", projectNetworkService(resource, observed)
		return o.printServiceActionColumns(cmd, result, columns)
	}
	return cmd
}

func serviceIdentityMatches(kind string, before, after management.Inventory) bool {
	var fields []string
	switch kind {
	case management.VIPs:
		fields = []string{"l3NetworkUuid", "ipRangeUuid", "ip"}
	case management.EIPs, management.PortForwardingRules:
		fields = []string{"vipUuid", "vmNicUuid"}
		if kind == management.PortForwardingRules && !forwardingMappingMatches(before, after) {
			return false
		}
	}
	for _, field := range fields {
		if before.Text(field) != after.Text(field) {
			return false
		}
	}
	return true
}

func serviceMetadataMatches(row management.Inventory, change management.NetworkServiceChange) bool {
	return (change.Name == "" || row.Text("name") == change.Name) &&
		(change.Description == nil || row.Text("description") == *change.Description)
}

func verifyNetworkServiceCreate(ctx context.Context, cli *management.InventoryClient, change management.NetworkServiceChange, result serviceActionResult, observed management.Inventory, vipNetwork l3SettingTarget) error {
	switch change.Resource {
	case management.SecurityGroups:
		// ZSVirt marks the group-level IP family deprecated. Rules carry their own family.
		if observed.Text("state") == "" {
			return output.Failure(output.API, "The new security group omitted its state.")
		}
	case management.VIPs:
		ip, err := netip.ParseAddr(observed.Text("ip"))
		if err != nil || !strings.EqualFold(observed.Text("l3NetworkUuid"), change.NetworkID) ||
			change.RangeID != nil && !strings.EqualFold(observed.Text("ipRangeUuid"), *change.RangeID) ||
			change.RequiredIP != nil && ip.String() != *change.RequiredIP ||
			change.IPVersion != nil && (ip.Is4() != (*change.IPVersion == 4)) {
			return output.Failure(output.Conflict, "The VIP readback differs from its requested network or address.")
		}
		_, err = vipNetwork.readback(ctx, cli)
		return err
	case management.EIPs:
		return verifyServiceBinding(ctx, cli, change.Resource, observed, change.VIPID, change.NICID, result.Target.Text("guestIp"))
	case management.PortForwardingRules:
		if !forwardingMappingMatches(result.Target, observed) {
			return output.Failure(output.Conflict, "The forwarding rule readback differs from the requested mapping.")
		}
		return verifyServiceBinding(ctx, cli, change.Resource, observed, change.VIPID, change.NICID, result.Target.Text("guestIp"))
	}
	return nil
}

func checkNetworkServiceDeletion(ctx context.Context, cli *management.InventoryClient, resource string, row management.Inventory) error {
	id := row.Text("uuid")
	switch resource {
	case management.VIPs:
		if row["system"] == true || row.Text("useFor") != "" {
			return output.Failure(output.Conflict, "The selected VIP is reserved or still in use.")
		}
		if refs := row["servicesRefs"]; refs != nil {
			list, valid := refs.([]any)
			if !valid || len(list) != 0 {
				return output.Failure(output.Conflict, "The VIP reports network service associations.")
			}
		}
		if err := requireNoServiceReferences(ctx, cli, management.EIPs, "vipUuid="+id); err != nil {
			return err
		}
		return requireNoServiceReferences(ctx, cli, management.PortForwardingRules, "vipUuid="+id)
	case management.EIPs, management.PortForwardingRules:
		if row.Text("vmNicUuid") != "" {
			return output.Failure(output.Conflict, "Detach the network service from its NIC before deletion.")
		}
		_, err := cli.Get(ctx, management.VIPs, row.Text("vipUuid"))
		return err
	case management.SecurityGroups:
		networks, err := networkUUIDList(row["attachedL3NetworkUuids"])
		if err != nil {
			return err
		}
		if len(networks) != 0 {
			return output.Failure(output.Conflict, "Detach L3 networks before deleting the security group.")
		}
		if err := requireNoServiceReferences(ctx, cli, management.SecurityGroupNICs, "securityGroupUuid="+id); err != nil {
			return err
		}
		return requireNoServiceReferences(ctx, cli, management.SecurityGroupRules, "remoteSecurityGroupUuid="+id, "securityGroupUuid!="+id)
	}
	return nil
}

func requireNoServiceReferences(ctx context.Context, cli *management.InventoryClient, resource string, filter ...string) error {
	params := param.NewQueryParam()
	for _, condition := range filter {
		params.AddQ(condition)
	}
	params.Count(true)
	page, err := cli.Page(ctx, resource, &params)
	if err != nil {
		return err
	}
	if *page.Total != 0 || len(page.Items) != 0 {
		return output.Failure(output.Conflict, "The resource still has references in "+strings.TrimPrefix(resource, "v1/")+".")
	}
	return nil
}

func confirmServiceAction(ctx context.Context, cmd *cobra.Command, operation, contextName, scope string, yes bool) (bool, error) {
	if !yes {
		confirmed, err := confirmResourceAction(ctx, cmd, operation, contextName, scope)
		if err != nil || !confirmed {
			return confirmed, err
		}
	}
	return true, contextFailure(ctx)
}

func projectNetworkService(resource string, row management.Inventory) management.Inventory {
	return simpleListRow(row, resource, networkServiceFields(resource))
}

func networkServiceFields(resource string) []string {
	fields := "uuid name description state"
	switch resource {
	case management.VIPs:
		fields += " l3NetworkUuid ipRangeUuid ip system useFor"
	case management.EIPs:
		fields += " vipUuid vmNicUuid vipIp guestIp"
	case management.PortForwardingRules:
		fields += " vipUuid vmNicUuid vipIp guestIp protocolType vipPortStart vipPortEnd privatePortStart privatePortEnd allowedCidr"
	case management.SecurityGroups:
		fields += " attachedL3NetworkUuids"
	}
	return strings.Fields(fields)
}

func serviceReadbackError(err error) error {
	return &output.Error{Code: output.Describe(err).Code, Phase: "resource",
		Message: "The service action outcome is unknown. Query the same resource and its associations before retrying."}
}

func (o *options) reportServiceFailure(cmd *cobra.Command, result serviceActionResult, err error, unknown bool) error {
	result.Status = "failed"
	if unknown {
		result.Outcome = "unknown"
	}
	if o.format == "json" || o.format == "yaml" {
		if printErr := o.printServiceAction(cmd, result); printErr != nil {
			return printErr
		}
	}
	return err
}

func (o *options) printServiceAction(cmd *cobra.Command, result serviceActionResult) error {
	return o.print(cmd, result, func(w io.Writer) error { return output.YAML(w, result) })
}

func (o *options) printServiceActionColumns(cmd *cobra.Command, result serviceActionResult, columns []string) error {
	if columns == nil {
		return o.printServiceAction(cmd, result)
	}
	return o.print(cmd, result, func(w io.Writer) error {
		action := management.Inventory{"uuid": result.UUID, "operation": result.Operation,
			"operationStatus": result.Status, "outcome": result.Outcome}
		maps.Copy(action, result.Target)
		return printActionTable(w, columns, result.Resource, action)
	})
}

func projectMetadataPreview(resource string, current, target management.Inventory, fields []string) management.Inventory {
	row := simpleListRow(current, resource, fields)
	for field := range row {
		if value, supplied := target[field]; supplied {
			row[field] = value
		}
	}
	return row
}

func serviceActionScope(result serviceActionResult, kind, target string) string {
	return fmt.Sprintf("%s %s and %s %s", result.Kind, result.UUID, kind, target)
}
