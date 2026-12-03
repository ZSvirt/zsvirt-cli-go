package command

import (
	"context"
	"maps"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

func (o *options) securityGroupCommand() *cobra.Command {
	root := &cobra.Command{Use: "security-group", Aliases: []string{"sg"}, Short: "Manage security group relationships and rules"}
	addActionPreviewFlags(root)
	root.AddCommand(o.securityGroupBinding("attach-port-group", "attach-l3", true, true),
		o.securityGroupBinding("detach-port-group", "detach-l3", true, false),
		o.securityGroupBinding("add-nic", "", false, true), o.securityGroupBinding("remove-nic", "", false, false),
		o.securityGroupRule(true), o.securityGroupRule(false))
	return root
}

func (o *options) securityGroupBinding(operation, alias string, portGroup, add bool) *cobra.Command {
	cmd := &cobra.Command{Use: operation + " <name-or-uuid>", Short: "Change a security group association and verify it", Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	var target, owner string
	if portGroup {
		cmd.Aliases = []string{alias}
		flags.StringVar(&target, "port-group", "", "Native port group name or UUID")
		flags.StringVar(&target, "l3-network", "", "Basic L3 network or native port group name or UUID")
		flags.StringVar(&owner, "vswitch", "", "Optional exact parent vSwitch UUID")
	} else {
		flags.StringVar(&target, "nic", "", "Exact VM NIC UUID")
		flags.StringVar(&owner, "vm", "", "Optional exact owner VM UUID")
	}
	exact := flags.Bool("uuid-only", false, "Require exact UUIDs for resource selectors")
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for lookup, job and readback")
	yes := flags.BoolP("yes", "y", false, "Confirm the security group association")
	preview := flags.Bool("dry-run", false, "Verify scope without writing")
	flags.StringSlice("fields", nil, "Select group, association or operation columns in table output")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		identity := []string{"portGroupUuid", "l3NetworkUuid", "vSwitchUuid", "l2NetworkUuid", "zoneUuid", "member"}
		if !portGroup {
			identity = append(identity, "nicUuid", "vmUuid")
		}
		columns, err := o.actionColumns(cmd, networkServiceFields(management.SecurityGroups), identity...)
		if err != nil {
			return err
		}
		if *timeout <= 0 || flags.Changed("port-group") && flags.Changed("l3-network") ||
			owner != "" && !management.IsUUID(owner) || !portGroup && !management.IsUUID(target) {
			return output.Failure(output.Usage, "Specify a valid relationship target, optional exact owner UUID and a positive timeout.")
		}
		if err := o.requireConfirmation(cmd, operation, *preview, *yes); err != nil {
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
		group, err := cli.Resolve(ctx, management.SecurityGroups, args[0], *exact)
		if err != nil {
			return err
		}
		id := group.Text("uuid")
		result := serviceActionResult{Operation: operation, Kind: "security-group", UUID: id, Status: "skipped", Target: management.Inventory{}}
		var present bool
		var network l3SettingTarget
		var vmID string
		resourceID := target
		if portGroup {
			legacy := !flags.Changed("port-group") && (flags.Changed("l3-network") || cmd.CalledAs() == alias)
			selected, resolveErr := resolveServiceL3Target(ctx, cli, target, owner, *exact, legacy)
			if resolveErr != nil {
				return resolveErr
			}
			network, resourceID = selected, selected.row.Text("uuid")
			present, err = checkSecurityGroupL3(ctx, cli, group, network.row, add)
		} else {
			nic, readErr := cli.Get(ctx, management.NICs, resourceID)
			if readErr != nil {
				return readErr
			}
			vmID = nic.Text("vmInstanceUuid")
			l3 := nic.Text("l3NetworkUuid")
			if !management.IsUUID(vmID) || owner != "" && !strings.EqualFold(vmID, owner) || !management.IsUUID(l3) {
				return output.Failure(output.Conflict, "The exact NIC does not identify the selected owner VM and its network.")
			}
			vm, err := cli.Get(ctx, management.Instances, vmID)
			if err != nil {
				return err
			}
			network, err = resolveServiceL3Target(ctx, cli, l3, "", true, true)
			if err != nil {
				return err
			}
			if network.backingType != "" && !strings.EqualFold(vm.Text("zoneUuid"), network.row.Text("zoneUuid")) {
				return output.Failure(output.Conflict, "The NIC's VM and basic L3 must share the same Zone.")
			}
			result.Target["nicUuid"], result.Target["vmUuid"] = resourceID, vmID
			present, err = checkSecurityGroupNIC(ctx, cli, group, network.row, resourceID, vmID, add)
			if err != nil {
				return err
			}
		}
		if err != nil {
			return err
		}
		if portGroup || network.backingType != "" {
			setServiceL3Scope(result.Target, network)
		} else {
			result.Target["portGroupUuid"] = network.row.Text("uuid")
		}
		if columns != nil {
			result.Resource = projectNetworkService(management.SecurityGroups, group)
			result.Target["member"] = present
		}
		if *preview || present == add {
			return o.printServiceActionColumns(cmd, result, columns)
		}
		scope := serviceActionScope(result, "NIC", resourceID) + " on " + network.description()
		if portGroup {
			scope = "security group " + id + " and " + network.description()
		}
		confirmed, err := confirmServiceAction(ctx, cmd, operation, contextName, scope, *yes)
		if err != nil {
			return err
		}
		if !confirmed {
			return o.printServiceActionColumns(cmd, result, columns)
		}
		if !*yes {
			fresh, err := cli.Get(ctx, management.SecurityGroups, id)
			if err != nil {
				return err
			}
			l3, err := network.readback(ctx, cli)
			if err != nil {
				return err
			}
			if portGroup {
				present, err = checkSecurityGroupL3(ctx, cli, fresh, l3, add)
			} else {
				if err = verifySecurityGroupNICScope(ctx, cli, resourceID, vmID, l3.Text("uuid")); err == nil {
					present, err = checkSecurityGroupNIC(ctx, cli, fresh, l3, resourceID, vmID, add)
				}
			}
			if err != nil {
				return err
			}
			if present == add {
				return output.Failure(output.Conflict, "The security group association changed during confirmation.")
			}
		}
		outcome, err := cli.ChangeSecurityGroup(ctx, operation, id, resourceID, param.AddSecurityGroupRuleParamDetail{})
		if err != nil {
			return o.reportServiceFailure(cmd, result, err, outcome.Unknown)
		}
		observed, err := cli.Get(ctx, management.SecurityGroups, id)
		if err != nil {
			return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
		}
		if portGroup {
			present, err = groupHasL3(observed, resourceID)
		} else {
			present, err = hasServiceNIC(ctx, cli, id, resourceID, vmID)
			if err == nil {
				err = verifySecurityGroupNICScope(ctx, cli, resourceID, vmID, network.row.Text("uuid"))
			}
		}
		if err == nil {
			_, err = network.readback(ctx, cli)
		}
		if err == nil && present != add {
			err = output.Failure(output.Conflict, "The security group association differs from the requested state.")
		}
		if err != nil {
			return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
		}
		result.Status, result.Resource = "succeeded", projectNetworkService(management.SecurityGroups, observed)
		if columns != nil {
			result.Target["member"] = present
		}
		return o.printServiceActionColumns(cmd, result, columns)
	}
	return cmd
}

func groupHasL3(group management.Inventory, l3 string) (bool, error) {
	attached, err := networkUUIDList(group["attachedL3NetworkUuids"])
	return slices.Contains(attached, strings.ToLower(l3)), err
}

func checkSecurityGroupL3(ctx context.Context, cli *management.InventoryClient, group, l3 management.Inventory, add bool) (bool, error) {
	id := l3.Text("uuid")
	present, err := groupHasL3(group, id)
	if err != nil || present == add {
		return present, err
	}
	if !add {
		return present, requireNoServiceReferences(ctx, cli, management.SecurityGroupNICs,
			"securityGroupUuid="+group.Text("uuid"), "vmNic.l3NetworkUuid="+id)
	}
	if !providesSecurityGroup(l3) {
		return false, output.Failure(output.Conflict, "The selected L3 network does not report the SecurityGroup network service.")
	}
	return present, nil
}

func checkSecurityGroupNIC(ctx context.Context, cli *management.InventoryClient, group, l3 management.Inventory, nicID, vmID string, add bool) (bool, error) {
	present, err := hasServiceNIC(ctx, cli, group.Text("uuid"), nicID, vmID)
	if err != nil || present || !add {
		return present, err
	}
	attached, err := groupHasL3(group, l3.Text("uuid"))
	if err != nil {
		return false, err
	}
	if !attached || !providesSecurityGroup(l3) {
		return false, output.Failure(output.Conflict, "The NIC requires a security group attached to its L3 network with SecurityGroup enabled.")
	}
	return false, nil
}

func verifySecurityGroupNICScope(ctx context.Context, cli *management.InventoryClient, nicID, vmID, l3 string) error {
	nic, err := cli.Get(ctx, management.NICs, nicID)
	if err != nil {
		return err
	}
	if !strings.EqualFold(nic.Text("vmInstanceUuid"), vmID) || !strings.EqualFold(nic.Text("l3NetworkUuid"), l3) {
		return output.Failure(output.Conflict, "The NIC owner or L3 network changed.")
	}
	return nil
}

func providesSecurityGroup(l3 management.Inventory) bool {
	services, _ := l3["networkServices"].([]any)
	for _, service := range services {
		if item, ok := service.(map[string]any); ok && item["networkServiceType"] == "SecurityGroup" {
			return true
		}
	}
	return false
}

func (o *options) securityGroupRule(add bool) *cobra.Command {
	operation, selector := "delete-rule", "<rule-uuid>"
	if add {
		operation, selector = "add-rule", "<name-or-uuid>"
	}
	cmd := &cobra.Command{Use: operation + " " + selector, Short: "Change one security group rule and independently read it back", Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	var direction, protocol, action, state, cidr, remote, description, groupSelector string
	var start, end, family, priority int
	if add {
		flags.StringVar(&direction, "type", "", "Traffic direction (Ingress or Egress)")
		flags.StringVar(&protocol, "protocol", "", "Protocol (TCP, UDP, ICMP or ALL)")
		flags.StringVar(&action, "action", "ACCEPT", "Rule action (ACCEPT or DROP)")
		flags.StringVar(&state, "state", "Enabled", "Rule state (Enabled or Disabled)")
		flags.StringVar(&cidr, "cidr", "", "Match a CIDR prefix")
		flags.StringVar(&remote, "remote-security-group", "", "Remote security group name or UUID")
		flags.StringVarP(&description, "description", "d", "", "Rule description")
		flags.IntVar(&start, "start-port", 0, "First TCP or UDP port (inclusive)")
		flags.IntVar(&end, "end-port", 0, "Last TCP or UDP port (inclusive)")
		flags.IntVar(&family, "ip-version", 4, "IP family (4 or 6)")
		flags.IntVar(&priority, "priority", -1, "Insert at a positive priority or append (-1)")
	} else {
		flags.StringVar(&groupSelector, "security-group", "", "Optional expected exact owner security group UUID")
	}
	exact := flags.Bool("uuid-only", false, "Require exact UUIDs for resource selectors")
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for lookup, job and readback")
	yes := flags.BoolP("yes", "y", false, "Confirm the security group rule change")
	preview := flags.Bool("dry-run", false, "Verify scope without writing")
	flags.StringSlice("fields", nil, "Select rule, security group or operation columns in table output")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		columns, err := o.actionColumns(cmd, securityGroupRuleFields, "ruleUuid")
		if err != nil {
			return err
		}
		if *timeout <= 0 || !add && (!management.IsUUID(args[0]) ||
			groupSelector != "" && !management.IsUUID(groupSelector)) {
			return output.Failure(output.Usage, "Specify an exact rule UUID for deletion, an optional exact owner UUID and a positive timeout.")
		}
		if err := o.requireConfirmation(cmd, operation, *preview, *yes); err != nil {
			return err
		}
		var request param.AddSecurityGroupRuleParamDetail
		var target management.Inventory
		if add {
			ports := flags.Changed("start-port") && flags.Changed("end-port")
			if flags.Changed("start-port") != flags.Changed("end-port") {
				return output.Failure(output.Usage, "Supply both ends of the destination port interval.")
			}
			rule, expected, err := buildSecurityRule(direction, protocol, action, state, cidr, remote, description, family, priority, start, end, ports)
			if err != nil {
				return err
			}
			request, target = param.AddSecurityGroupRuleParamDetail{Rules: []param.AddSecurityGroupRule_SecurityGroupRuleAOParam{rule}, Priority: &priority}, expected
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
		var group, priorRule management.Inventory
		var prior map[string]management.Inventory
		if add {
			group, err = cli.Resolve(ctx, management.SecurityGroups, args[0], *exact)
			if err == nil && remote != "" {
				var remoteGroup management.Inventory
				remoteGroup, err = cli.Resolve(ctx, management.SecurityGroups, remote, *exact)
				if err == nil {
					remoteID := remoteGroup.Text("uuid")
					request.Rules[0].RemoteSecurityGroupUuid = &remoteID
					target["remoteSecurityGroupUuid"] = remoteID
				}
			}
			if err == nil {
				prior, err = readGroupRules(ctx, cli, group.Text("uuid"))
			}
		} else {
			priorRule, err = cli.Get(ctx, management.SecurityGroupRules, args[0])
			if err == nil {
				id := priorRule.Text("securityGroupUuid")
				position, valid := priorRule["priority"].(int64)
				if !valid || position <= 0 || groupSelector != "" && !strings.EqualFold(id, groupSelector) {
					return output.Failure(output.Conflict, "The rule is a default rule, omits its priority, or belongs to a different group.")
				}
				group, err = cli.Get(ctx, management.SecurityGroups, id)
				target = management.Inventory{"ruleUuid": args[0]}
			}
		}
		if err != nil {
			return err
		}
		id := group.Text("uuid")
		result := serviceActionResult{Operation: operation, Kind: "security-group", UUID: id, Target: target, Status: "skipped"}
		if *preview {
			return o.printSecurityGroupRule(cmd, result, priorRule, columns)
		}
		scope := "security-group " + id
		if !add {
			scope = serviceActionScope(result, "rule", args[0])
		}
		confirmed, err := confirmServiceAction(ctx, cmd, operation, contextName, scope, *yes)
		if err != nil {
			return err
		}
		if !confirmed {
			return o.printSecurityGroupRule(cmd, result, priorRule, columns)
		}
		outcome, err := cli.ChangeSecurityGroup(ctx, operation, id, args[0], request)
		if err != nil {
			return o.reportServiceFailure(cmd, result, err, outcome.Unknown)
		}
		if add {
			result.Resource, err = readCreatedGroupRule(ctx, cli, id, outcome.Inventory, prior, target)
			if err == nil {
				result.Target["ruleUuid"] = result.Resource.Text("uuid")
			}
		} else {
			_, err = cli.Get(ctx, management.SecurityGroupRules, args[0])
			if output.Describe(err).Code == output.NotFound {
				_, err = cli.Get(ctx, management.SecurityGroups, id)
			} else if err == nil {
				err = output.Failure(output.Conflict, "The exact security group rule remains visible.")
			}
		}
		if err != nil {
			return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
		}
		result.Status = "succeeded"
		return o.printSecurityGroupRule(cmd, result, priorRule, columns)
	}
	return cmd
}

var securityGroupRuleFields = strings.Fields("uuid securityGroupUuid type protocol action state description ipVersion priority srcIpRange dstIpRange dstPortRange remoteSecurityGroupUuid")

func (o *options) printSecurityGroupRule(cmd *cobra.Command, result serviceActionResult, priorRule management.Inventory, columns []string) error {
	if columns != nil {
		result.Target = maps.Clone(result.Target)
		result.Target["securityGroupUuid"] = result.UUID
		result.Target["uuid"] = result.Target["ruleUuid"]
		if priorRule != nil {
			result.Resource = simpleListRow(priorRule, management.SecurityGroupRules, securityGroupRuleFields)
		}
	}
	return o.printServiceActionColumns(cmd, result, columns)
}

func buildSecurityRule(direction, protocol, action, state, cidr, remote, description string, family, priority, start, end int, ports bool) (param.AddSecurityGroupRule_SecurityGroupRuleAOParam, management.Inventory, error) {
	rule := param.AddSecurityGroupRule_SecurityGroupRuleAOParam{}
	if direction != "Ingress" && direction != "Egress" || state != "Enabled" && state != "Disabled" ||
		action != "ACCEPT" && action != "DROP" || family != 4 && family != 6 || priority == 0 || priority < -1 {
		return rule, nil, output.Failure(output.Usage, "Use a valid direction, state, action, IP family and priority.")
	}
	if protocol != "TCP" && protocol != "UDP" && protocol != "ICMP" && protocol != "ALL" ||
		ports != (protocol == "TCP" || protocol == "UDP") || ports && (start < 0 || start > end || end > 65535) {
		return rule, nil, output.Failure(output.Usage, "TCP and UDP require an ordered destination port interval. ICMP and ALL have no port interval.")
	}
	rule = param.AddSecurityGroupRule_SecurityGroupRuleAOParam{Type: direction, State: &state, Action: &action,
		Protocol: &protocol, IpVersion: &family, Description: pointerIfSet(description)}
	expected := management.Inventory{"type": direction, "state": state, "action": action,
		"protocol": protocol, "ipVersion": int64(family), "description": description,
		"srcIpRange": "", "dstIpRange": "", "dstPortRange": "", "remoteSecurityGroupUuid": ""}
	if priority > 0 {
		expected["priority"] = int64(priority)
	}
	if cidr != "" {
		prefix, err := netip.ParsePrefix(cidr)
		if err != nil || prefix.Addr().Is4() != (family == 4) || remote != "" {
			return rule, nil, output.Failure(output.Usage, "The CIDR must match the rule IP family and cannot be used with a remote security group.")
		}
		canonical := prefix.Masked().String()
		if direction == "Ingress" {
			rule.SrcIpRange, expected["srcIpRange"] = &canonical, canonical
		} else {
			rule.DstIpRange, expected["dstIpRange"] = &canonical, canonical
		}
	}
	if ports {
		rangeText := strconv.Itoa(start)
		if start != end {
			rangeText += "-" + strconv.Itoa(end)
		}
		rule.DstPortRange, expected["dstPortRange"] = &rangeText, rangeText
	}
	return rule, expected, nil
}

func readGroupRules(ctx context.Context, cli *management.InventoryClient, group string) (map[string]management.Inventory, error) {
	rows, err := queryScopedRows(ctx, cli, management.SecurityGroupRules, "securityGroupUuid="+group)
	if err != nil {
		return nil, err
	}
	rules := make(map[string]management.Inventory, len(rows))
	for _, row := range rows {
		if !strings.EqualFold(row.Text("securityGroupUuid"), group) {
			return nil, output.Failure(output.Conflict, "A rule belongs to a different security group.")
		}
		rules[strings.ToLower(row.Text("uuid"))] = row
	}
	return rules, nil
}

func readCreatedGroupRule(ctx context.Context, cli *management.InventoryClient, group string, receipt management.Inventory,
	prior map[string]management.Inventory, expected management.Inventory) (management.Inventory, error) {
	rules, ok := receipt["rules"].([]any)
	if !ok {
		return nil, output.Failure(output.API, "The security group receipt omitted its rule inventory.")
	}
	var created management.Inventory
	for _, item := range rules {
		fields, _ := item.(map[string]any)
		row := management.Inventory(fields)
		id := strings.ToLower(row.Text("uuid"))
		if !management.IsUUID(id) || !strings.EqualFold(row.Text("securityGroupUuid"), group) {
			return nil, output.Failure(output.API, "The receipt contains a rule with an invalid identity or owner.")
		}
		if prior[id] != nil {
			continue
		}
		if created != nil {
			return nil, output.Failure(output.Conflict, "The receipt does not identify a single new rule.")
		}
		created = row
	}
	if created == nil || !securityRuleMatches(created, expected) {
		return nil, output.Failure(output.Conflict, "The receipt did not identify the requested rule.")
	}
	row, err := cli.Get(ctx, management.SecurityGroupRules, created.Text("uuid"))
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(row.Text("securityGroupUuid"), group) || !securityRuleMatches(row, expected) {
		return nil, output.Failure(output.Conflict, "The new rule readback disagrees with its receipt.")
	}
	return simpleListRow(row, management.SecurityGroupRules, securityGroupRuleFields), nil
}

func securityRuleMatches(row, expected management.Inventory) bool {
	for field, value := range expected {
		if text, ok := value.(string); ok {
			if row.Text(field) != text {
				return false
			}
		} else if row[field] != value {
			return false
		}
	}
	return true
}
