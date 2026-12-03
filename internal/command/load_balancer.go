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

func (o *options) addLoadBalancerResources(root *cobra.Command, operation string) {
	root.AddCommand(o.loadBalancerResource(operation, "load-balancer", management.LoadBalancers),
		o.loadBalancerResource(operation, "load-balancer-listener", management.LoadBalancerPorts),
		o.loadBalancerResource(operation, "load-balancer-server-group", management.LoadBalancerGroups))
}

func (o *options) loadBalancerResource(operation, kind, resource string) *cobra.Command {
	create := operation == "create"
	selector := "<name-or-uuid>"
	if create {
		selector = "<name>"
	}
	cmd := &cobra.Command{Use: kind + " " + selector, Short: operation + " a " + kind + " and verify its inventory", Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	var parent, vip, description, id string
	var tagIDs []string
	var tags param.BaseParam
	if create {
		flags.StringVar(&id, "resource-uuid", "", "New exact UUID (generated when omitted)")
		flags.StringVarP(&description, "description", "d", "", "Resource description")
		flags.StringSliceVar(&tagIDs, "tag", nil, "Existing tag UUIDs")
		flags.StringSliceVar(&tags.SystemTags, "system-tag", nil, "System tags to pass to the server")
		flags.StringSliceVar(&tags.UserTags, "user-tag", nil, "User tags to pass to the server")
	}
	if resource != management.LoadBalancers {
		flags.StringVar(&parent, "load-balancer", "", "Parent load balancer name or UUID")
	}
	var listener listenerCreateOptions
	var lbType string
	if create && resource == management.LoadBalancers {
		flags.StringVar(&vip, "vip", "", "VIP name or UUID")
		flags.StringVar(&lbType, "type", "Shared", "Load balancer type (Shared or SLB)")
	}
	if create && resource == management.LoadBalancerPorts {
		listener.register(cmd)
	}
	exact := flags.Bool("uuid-only", false, "Require UUIDs for resource selectors")
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for lookups, job and readback")
	preview := flags.Bool("dry-run", false, "Verify scope without writing")
	yes := flags.BoolP("yes", "y", false, "Confirm the operation")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if *timeout <= 0 || strings.TrimSpace(args[0]) == "" {
			return output.Failure(output.Usage, "Specify a resource selector and positive timeout.")
		}
		if err := o.requireConfirmation(cmd, operation+" "+kind, *preview, *yes); err != nil {
			return err
		}
		for _, tag := range tagIDs {
			if !management.IsUUID(tag) {
				return output.Failure(output.Usage, "Expected exact UUIDs for existing tags.")
			}
		}
		var err error
		if create && id == "" && !flags.Changed("resource-uuid") {
			id, err = newResourceUUID()
			if err != nil {
				return err
			}
		}
		if create && !management.IsUUID(id) {
			return output.Failure(output.Usage, "Expected an exact new resource UUID.")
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
		result := serviceActionResult{Operation: operation, Kind: kind, UUID: id, Status: "skipped", Target: management.Inventory{}}
		var request management.LoadBalancerCreate
		var parentID string
		var current management.Inventory
		if create {
			if err := requireUnusedResource(ctx, cli, resource, id); err != nil {
				return err
			}
			base := param.CreateLoadBalancerParamDetail{Name: args[0], Description: pointerIfSet(description), ResourceUuid: &id, TagUuids: tagIDs}
			result.Target["name"] = base.Name
			if base.Description != nil {
				result.Target["description"] = *base.Description
			}
			if resource == management.LoadBalancers {
				if vip == "" || lbType != "Shared" && lbType != "SLB" {
					return output.Failure(output.Usage, "Select a VIP and a supported load balancer type.")
				}
				address, err := cli.Resolve(ctx, management.VIPs, vip, *exact)
				if err != nil {
					return err
				}
				if _, err := netip.ParseAddr(address.Text("ip")); err != nil || address["system"] == true || address.Text("state") != "Enabled" {
					return output.Failure(output.Conflict, "Load balancer creation requires an Enabled non-system VIP with a valid address.")
				}
				base.VipUuid, base.Type = address.Text("uuid"), &lbType
				request.LoadBalancer = param.CreateLoadBalancerParam{BaseParam: tags, Params: base}
				result.Target["vipUuid"], result.Target["type"] = base.VipUuid, lbType
			} else {
				if parent == "" {
					return output.Failure(output.Usage, "Specify the parent --load-balancer.")
				}
				loadBalancer, err := cli.Resolve(ctx, management.LoadBalancers, parent, *exact)
				if err != nil {
					return err
				}
				parentID = loadBalancer.Text("uuid")
				result.Target["loadBalancerUuid"] = parentID
				if resource == management.LoadBalancerPorts {
					rule, err := listener.prepare(ctx, cli, base)
					if err != nil {
						return err
					}
					request.Listener = param.CreateLoadBalancerListenerParam{BaseParam: tags, Params: rule}
					result.Target["protocol"], result.Target["loadBalancerPort"], result.Target["instancePort"] =
						*rule.Protocol, int64(rule.LoadBalancerPort), int64(*rule.InstancePort)
				} else {
					request.Group = param.CreateLoadBalancerServerGroupParam{BaseParam: tags, Params: param.CreateLoadBalancerServerGroupParamDetail{
						Name: base.Name, Description: base.Description, ResourceUuid: base.ResourceUuid, TagUuids: base.TagUuids,
					}}
				}
			}
		} else {
			current, err = cli.Resolve(ctx, resource, args[0], *exact)
			if err != nil {
				return err
			}
			id, result.UUID = current.Text("uuid"), current.Text("uuid")
			parentID, err = scopeLoadBalancerDeletion(ctx, cli, resource, current, parent, *exact, result.Target)
			if err != nil {
				return err
			}
		}
		if *preview {
			return o.printServiceAction(cmd, result)
		}
		scope := kind + " " + id
		if parentID != "" {
			scope += " in load balancer " + parentID
		} else if vipID := result.Target.Text("vipUuid"); vipID != "" {
			scope += " using VIP " + vipID
		}
		confirmed, err := confirmServiceAction(ctx, cmd, operation, contextName, scope, *yes)
		if err != nil {
			return err
		}
		if !confirmed {
			return o.printServiceAction(cmd, result)
		}
		if !create && !*yes {
			fresh, err := cli.Get(ctx, resource, id)
			if err != nil {
				return err
			}
			if fresh.Text("loadBalancerUuid") != current.Text("loadBalancerUuid") ||
				fresh.Text("serverGroupUuid") != current.Text("serverGroupUuid") || fresh.Text("vipUuid") != current.Text("vipUuid") {
				return output.Failure(output.Conflict, "The resource relationships changed during confirmation.")
			}
			if _, err := scopeLoadBalancerDeletion(ctx, cli, resource, fresh, parent, *exact, result.Target); err != nil {
				return err
			}
		}
		outcome, err := cli.ChangeLoadBalancer(ctx, operation, resource, id, parentID, "", request)
		if err != nil {
			return o.reportServiceFailure(cmd, result, err, outcome.Unknown)
		}
		observed, err := cli.Get(ctx, resource, id)
		if create && err == nil {
			err = verifyLoadBalancerCreate(ctx, cli, resource, observed, result.Target)
			result.Resource = projectLoadBalancer(resource, observed)
		} else if !create && output.Describe(err).Code == output.NotFound {
			err = verifyLoadBalancerDeletion(ctx, cli, resource, parentID, result.Target)
		} else if !create && err == nil {
			err = output.Failure(output.Conflict, "The deleted load balancer resource remains visible.")
		}
		if err != nil {
			return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
		}
		result.Status = "succeeded"
		return o.printServiceAction(cmd, result)
	}
	return cmd
}

type listenerCreateOptions struct {
	protocol, certificate, healthProtocol, method, uri, code string
	aclStatus, aclType, policy                               string
	acls                                                     []string
	port, guestPort                                          int
}

func (o *listenerCreateOptions) register(cmd *cobra.Command) {
	flags := cmd.Flags()
	flags.StringVar(&o.protocol, "protocol", "tcp", "Listener protocol (TCP, UDP, HTTP or HTTPS)")
	flags.IntVar(&o.port, "port", 0, "Public listener port")
	flags.IntVar(&o.guestPort, "instance-port", 0, "Backend port (defaults to listener port)")
	flags.StringVar(&o.certificate, "certificate", "", "Exact certificate UUID")
	flags.StringVar(&o.healthProtocol, "health-check-protocol", "", "Health check protocol (TCP, UDP or HTTP)")
	flags.StringVar(&o.method, "health-check-method", "", "HTTP health check verb (GET or HEAD)")
	flags.StringVar(&o.uri, "health-check-uri", "", "HTTP health check URI")
	flags.StringVar(&o.code, "health-check-http-code", "", "Expected HTTP health check code")
	flags.StringVar(&o.aclStatus, "acl-status", "", "ACL status (enable or disable)")
	flags.StringSliceVar(&o.acls, "acl", nil, "Exact ACL UUIDs")
	flags.StringVar(&o.aclType, "acl-type", "", "ACL type (white or black)")
	flags.StringVar(&o.policy, "security-policy-type", "", "TLS security policy supported by the server")
}

func (o listenerCreateOptions) prepare(ctx context.Context, cli *management.InventoryClient, base param.CreateLoadBalancerParamDetail) (param.CreateLoadBalancerListenerParamDetail, error) {
	request := param.CreateLoadBalancerListenerParamDetail{
		Name: base.Name, Description: base.Description, ResourceUuid: base.ResourceUuid, TagUuids: base.TagUuids,
	}
	protocol := strings.ToLower(o.protocol)
	health := strings.ToLower(o.healthProtocol)
	if o.guestPort == 0 {
		o.guestPort = o.port
	}
	if o.port < 1 || o.port > 65535 || o.guestPort < 1 || o.guestPort > 65535 ||
		protocol != "tcp" && protocol != "udp" && protocol != "http" && protocol != "https" {
		return request, output.Failure(output.Usage, "Specify supported listener protocol and ports between 1 and 65535.")
	}
	if (protocol == "https") != (o.certificate != "") || o.policy != "" && protocol != "https" {
		return request, output.Failure(output.Usage, "HTTPS requires an exact certificate UUID. TLS options are available for HTTPS.")
	}
	if health != "" && (health != "tcp" && health != "udp" && health != "http" || (protocol == "udp") != (health == "udp")) ||
		health == "http" && o.uri == "" || health != "http" && (o.uri != "" || o.method != "" || o.code != "") ||
		o.method != "" && o.method != "GET" && o.method != "HEAD" {
		return request, output.Failure(output.Usage, "Choose a compatible health check and supply its HTTP URI when applicable.")
	}
	if o.aclStatus != "" && o.aclStatus != "enable" && o.aclStatus != "disable" || o.aclType != "" && o.aclType != "white" && o.aclType != "black" {
		return request, output.Failure(output.Usage, "Specify a supported ACL status and type.")
	}
	if o.certificate != "" {
		if _, err := cli.Get(ctx, "v1/certificates", o.certificate); err != nil {
			return request, err
		}
	}
	for _, acl := range o.acls {
		if _, err := cli.Get(ctx, "v1/access-control-lists", acl); err != nil {
			return request, err
		}
	}
	request.Protocol, request.LoadBalancerPort, request.InstancePort = &protocol, o.port, &o.guestPort
	request.CertificateUuid, request.SecurityPolicyType = pointerIfSet(o.certificate), pointerIfSet(o.policy)
	request.HealthCheckProtocol, request.HealthCheckMethod = pointerIfSet(health), pointerIfSet(o.method)
	request.HealthCheckURI, request.HealthCheckHttpCode = pointerIfSet(o.uri), pointerIfSet(o.code)
	request.AclUuids, request.AclStatus, request.AclType = o.acls, pointerIfSet(o.aclStatus), pointerIfSet(o.aclType)
	return request, nil
}

func verifyLoadBalancerCreate(ctx context.Context, cli *management.InventoryClient, resource string, observed, target management.Inventory) error {
	if observed.Text("name") != target.Text("name") ||
		target["description"] != nil && observed.Text("description") != target.Text("description") {
		return output.Failure(output.Conflict, "The resource metadata differs from the requested state.")
	}
	if resource == management.LoadBalancers {
		if !strings.EqualFold(observed.Text("vipUuid"), target.Text("vipUuid")) || observed.Text("type") != target.Text("type") {
			return output.Failure(output.Conflict, "The load balancer reports a different VIP or type.")
		}
		_, err := readLoadBalancerGroup(ctx, cli, observed.Text("serverGroupUuid"), observed.Text("uuid"))
		return err
	}
	if !strings.EqualFold(observed.Text("loadBalancerUuid"), target.Text("loadBalancerUuid")) {
		return output.Failure(output.Conflict, "The resource reports a different parent load balancer.")
	}
	if resource == management.LoadBalancerPorts && (observed["loadBalancerPort"] != target["loadBalancerPort"] ||
		observed["instancePort"] != target["instancePort"] || observed.Text("protocol") != target.Text("protocol")) {
		return output.Failure(output.Conflict, "The listener reported a different protocol or port mapping.")
	}
	_, err := cli.Get(ctx, management.LoadBalancers, target.Text("loadBalancerUuid"))
	return err
}

func scopeLoadBalancerDeletion(ctx context.Context, cli *management.InventoryClient, resource string, row management.Inventory, parent string, exact bool, target management.Inventory) (string, error) {
	id := row.Text("uuid")
	if resource == management.LoadBalancers {
		if err := requireNoServiceReferences(ctx, cli, management.LoadBalancerPorts, "loadBalancerUuid="+id); err != nil {
			return "", err
		}
		defaultGroup, vip := row.Text("serverGroupUuid"), row.Text("vipUuid")
		groups, err := queryScopedRows(ctx, cli, management.LoadBalancerGroups, "loadBalancerUuid="+id)
		if err != nil {
			return "", err
		}
		if len(groups) != 1 || !strings.EqualFold(groups[0].Text("uuid"), defaultGroup) ||
			!strings.EqualFold(groups[0].Text("loadBalancerUuid"), id) {
			return "", output.Failure(output.Conflict, "Load balancer deletion requires only its own default server group.")
		}
		if err := requireEmptyLBCollections(groups[0], "vmNicRefs", "serverIps", "listenerServerGroupRefs"); err != nil {
			return "", err
		}
		if _, err := cli.Get(ctx, management.VIPs, vip); err != nil {
			return "", err
		}
		target["vipUuid"], target["removedServerGroupUuid"] = vip, defaultGroup
		return "", nil
	}

	parentID := row.Text("loadBalancerUuid")
	lb, err := cli.Get(ctx, management.LoadBalancers, parentID)
	if err != nil {
		return "", err
	}
	if parent != "" {
		selected, err := cli.Resolve(ctx, management.LoadBalancers, parent, exact)
		if err != nil {
			return "", err
		}
		if !strings.EqualFold(selected.Text("uuid"), parentID) {
			return "", output.Failure(output.Conflict, "The selected resource belongs to a different load balancer.")
		}
	}
	target["loadBalancerUuid"] = parentID
	if resource == management.LoadBalancerGroups {
		if strings.EqualFold(lb.Text("serverGroupUuid"), id) {
			return "", output.Failure(output.Conflict, "The load balancer owns this default server group.")
		}
		return parentID, requireEmptyLBCollections(row, "vmNicRefs", "serverIps", "listenerServerGroupRefs")
	}
	if err := requireEmptyLBCollections(row, "vmNicRefs"); err != nil {
		return "", err
	}
	groupID := row.Text("serverGroupUuid")
	if groupID == "" {
		return parentID, requireEmptyLBCollections(row, "serverGroupRefs")
	}
	if strings.EqualFold(groupID, lb.Text("serverGroupUuid")) {
		return "", output.Failure(output.Conflict, "The listener uses the load balancer's default server group.")
	}
	if err := requireLBRefOwner(row, "serverGroupRefs", "serverGroupUuid", groupID); err != nil {
		return "", err
	}
	group, err := readLoadBalancerGroup(ctx, cli, groupID, parentID)
	if err != nil {
		return "", err
	}
	if err := requireLBRefOwner(group, "listenerServerGroupRefs", "listenerUuid", id); err != nil {
		return "", err
	}
	target["removedServerGroupUuid"] = groupID
	return parentID, requireEmptyLBCollections(group, "vmNicRefs", "serverIps")
}

func verifyLoadBalancerDeletion(ctx context.Context, cli *management.InventoryClient, resource, parent string, target management.Inventory) error {
	if id := target.Text("removedServerGroupUuid"); id != "" {
		_, err := cli.Get(ctx, management.LoadBalancerGroups, id)
		if err == nil {
			return output.Failure(output.Conflict, "The removed default server group remains visible.")
		}
		if output.Describe(err).Code != output.NotFound {
			return err
		}
	}
	if resource == management.LoadBalancers {
		_, err := cli.Get(ctx, management.VIPs, target.Text("vipUuid"))
		return err
	}
	_, err := cli.Get(ctx, management.LoadBalancers, parent)
	return err
}

func readLoadBalancerGroup(ctx context.Context, cli *management.InventoryClient, id, parent string) (management.Inventory, error) {
	group, err := cli.Get(ctx, management.LoadBalancerGroups, id)
	if err == nil && !strings.EqualFold(group.Text("loadBalancerUuid"), parent) {
		err = output.Failure(output.Conflict, "The server group belongs to a different load balancer.")
	}
	return group, err
}

func requireEmptyLBCollections(row management.Inventory, fields ...string) error {
	for _, field := range fields {
		switch list := row[field].(type) {
		case nil:
		case []any:
			if len(list) == 0 {
				continue
			}
			return output.Failure(output.Conflict, "Remove the resource's existing "+field+" relationships before deletion.")
		default:
			return output.Failure(output.API, "Invalid load balancer inventory field "+field+".")
		}
	}
	return nil
}

func requireLBRefOwner(row management.Inventory, field, key, owner string) error {
	if row[field] == nil {
		return nil
	}
	refs, ok := row[field].([]any)
	if !ok {
		return output.Failure(output.API, "Invalid load balancer relationship inventory.")
	}
	for _, item := range refs {
		ref, _ := item.(map[string]any)
		if !strings.EqualFold(management.Inventory(ref).Text(key), owner) {
			return output.Failure(output.Conflict, "The load balancer relationship includes another resource.")
		}
	}
	return nil
}

func projectLoadBalancer(resource string, row management.Inventory) management.Inventory {
	return simpleListRow(row, resource, loadBalancerFields(resource))
}

func loadBalancerFields(resource string) []string {
	fields := "uuid name description"
	switch resource {
	case management.LoadBalancers:
		fields += " state type vipUuid serverGroupUuid"
	case management.LoadBalancerPorts:
		fields += " loadBalancerUuid protocol instancePort loadBalancerPort serverGroupUuid"
	case management.LoadBalancerGroups:
		fields += " loadBalancerUuid"
	}
	return strings.Fields(fields)
}

func (o *options) loadBalancerCommand() *cobra.Command {
	root := &cobra.Command{Use: "load-balancer", Aliases: []string{"lb"}, Short: "Manage listener backend NICs"}
	addActionPreviewFlags(root)
	root.AddCommand(o.loadBalancerNIC(true), o.loadBalancerNIC(false))
	return root
}

func (o *options) loadBalancerNIC(add bool) *cobra.Command {
	action := "remove-nic"
	if add {
		action = "add-nic"
	}
	cmd := &cobra.Command{Use: action + " <listener>", Short: "Change one listener backend NIC and read back membership", Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	nic := flags.String("nic", "", "Exact backend NIC UUID")
	vm := flags.String("vm", "", "Optional exact owner VM UUID")
	expectedParent := flags.String("load-balancer", "", "Optional exact parent load balancer UUID")
	exact := flags.Bool("uuid-only", false, "Require an exact listener UUID")
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for lookups, job and readback")
	preview := flags.Bool("dry-run", false, "Verify scope without writing")
	yes := flags.BoolP("yes", "y", false, "Confirm the backend NIC change")
	flags.StringSlice("fields", nil, "Select listener, backend NIC or operation columns in table output")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		columns, err := o.actionColumns(cmd, loadBalancerFields(management.LoadBalancerPorts), "listenerUuid", "nicUuid", "vmUuid", "member")
		if err != nil {
			return err
		}
		if *timeout <= 0 || !management.IsUUID(*nic) ||
			*vm != "" && !management.IsUUID(*vm) || *expectedParent != "" && !management.IsUUID(*expectedParent) {
			return output.Failure(output.Usage, "Specify an exact NIC UUID, optional exact owners and a positive timeout.")
		}
		if err := o.requireConfirmation(cmd, action, *preview, *yes); err != nil {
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
		listener, err := cli.Resolve(ctx, management.LoadBalancerPorts, args[0], *exact)
		if err != nil {
			return err
		}
		id, parent := listener.Text("uuid"), listener.Text("loadBalancerUuid")
		if *expectedParent != "" && !strings.EqualFold(parent, *expectedParent) {
			return output.Failure(output.Conflict, "The listener belongs to a different load balancer.")
		}
		lb, err := cli.Get(ctx, management.LoadBalancers, parent)
		if err != nil {
			return err
		}
		card, err := cli.Get(ctx, management.NICs, *nic)
		if err != nil {
			return err
		}
		vmID := card.Text("vmInstanceUuid")
		if !management.IsUUID(vmID) || *vm != "" && !strings.EqualFold(vmID, *vm) {
			return output.Failure(output.Conflict, "The backend NIC belongs to a different VM or has no owner.")
		}
		if _, err := cli.Get(ctx, management.Instances, vmID); err != nil {
			return err
		}
		present, err := readLoadBalancerMembership(ctx, cli, listener, lb.Text("serverGroupUuid"), *nic)
		if err != nil {
			return err
		}
		result := serviceActionResult{Operation: action, Kind: "load-balancer-listener", UUID: id, Status: "skipped",
			Target: management.Inventory{"loadBalancerUuid": parent, "nicUuid": *nic, "vmUuid": vmID}}
		if columns != nil {
			result.Resource = projectLoadBalancer(management.LoadBalancerPorts, listener)
			result.Target["listenerUuid"], result.Target["member"] = id, present
		}
		if add && !present {
			if err := cli.CheckLoadBalancerCandidate(ctx, id, *nic); err != nil {
				return err
			}
		}
		if *preview || present == add {
			return o.printServiceActionColumns(cmd, result, columns)
		}
		confirmed, err := confirmServiceAction(ctx, cmd, action, contextName, serviceActionScope(result, "NIC", *nic), *yes)
		if err != nil {
			return err
		}
		if !confirmed {
			return o.printServiceActionColumns(cmd, result, columns)
		}
		fresh, err := cli.Get(ctx, management.LoadBalancerPorts, id)
		if err != nil {
			return err
		}
		if !strings.EqualFold(fresh.Text("loadBalancerUuid"), parent) ||
			!strings.EqualFold(fresh.Text("serverGroupUuid"), listener.Text("serverGroupUuid")) {
			return output.Failure(output.Conflict, "The listener relationships changed during confirmation.")
		}
		current, err := readLoadBalancerMembership(ctx, cli, fresh, lb.Text("serverGroupUuid"), *nic)
		if err != nil {
			return err
		}
		if current != present {
			return output.Failure(output.Conflict, "The listener membership changed during confirmation.")
		}
		outcome, err := cli.ChangeLoadBalancer(ctx, action, management.LoadBalancerPorts, id, parent, *nic, management.LoadBalancerCreate{})
		if err != nil {
			return o.reportServiceFailure(cmd, result, err, outcome.Unknown)
		}
		observed, err := cli.Get(ctx, management.LoadBalancerPorts, id)
		if err == nil && (!strings.EqualFold(observed.Text("loadBalancerUuid"), parent) ||
			listener.Text("serverGroupUuid") != "" && !strings.EqualFold(observed.Text("serverGroupUuid"), listener.Text("serverGroupUuid"))) {
			err = output.Failure(output.Conflict, "The listener parent or backend group changed.")
		}
		if err == nil {
			present, err = readLoadBalancerMembership(ctx, cli, observed, lb.Text("serverGroupUuid"), *nic)
			if err == nil && present != add {
				err = output.Failure(output.Conflict, "The backend membership differs from the requested state.")
			}
		}
		if err == nil {
			observedNIC, readErr := cli.Get(ctx, management.NICs, *nic)
			err = readErr
			if err == nil && !strings.EqualFold(observedNIC.Text("vmInstanceUuid"), vmID) {
				err = output.Failure(output.Conflict, "The backend NIC owner changed.")
			}
		}
		if err != nil {
			return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
		}
		result.Status, result.Resource = "succeeded", projectLoadBalancer(management.LoadBalancerPorts, observed)
		if columns != nil {
			result.Target["member"] = present
		}
		return o.printServiceActionColumns(cmd, result, columns)
	}
	return cmd
}

func readLoadBalancerMembership(ctx context.Context, cli *management.InventoryClient, listener management.Inventory, parentDefault, nic string) (bool, error) {
	id, groupID := listener.Text("uuid"), listener.Text("serverGroupUuid")
	member, err := findLBMember(listener, "listenerUuid", id, nic)
	if err != nil {
		return false, err
	}
	if groupID == "" {
		return false, requireEmptyLBCollections(listener, "vmNicRefs")
	}
	if strings.EqualFold(groupID, parentDefault) {
		return false, output.Failure(output.Conflict, "The listener uses a shared default server group.")
	}
	group, err := readLoadBalancerGroup(ctx, cli, groupID, listener.Text("loadBalancerUuid"))
	if err != nil {
		return false, err
	}
	if err := requireLBRefOwner(group, "listenerServerGroupRefs", "listenerUuid", id); err != nil {
		return false, err
	}
	groupMember, err := findLBMember(group, "serverGroupUuid", groupID, nic)
	if err == nil && member != groupMember {
		err = output.Failure(output.Conflict, "The listener and server group disagree about the NIC membership.")
	}
	return member, err
}

func findLBMember(row management.Inventory, ownerField, owner, nic string) (bool, error) {
	if row["vmNicRefs"] == nil {
		return false, nil
	}
	refs, ok := row["vmNicRefs"].([]any)
	if !ok {
		return false, output.Failure(output.API, "Invalid load balancer NIC relationship inventory.")
	}
	var found bool
	for _, item := range refs {
		ref, _ := item.(map[string]any)
		relationship := management.Inventory(ref)
		id := relationship.Text("vmNicUuid")
		if !management.IsUUID(id) || !strings.EqualFold(relationship.Text(ownerField), owner) {
			return false, output.Failure(output.API, "A load balancer NIC relationship omitted its precise identities.")
		}
		if strings.EqualFold(id, nic) {
			if found {
				return false, output.Failure(output.Conflict, "The load balancer contains duplicate NIC relationships.")
			}
			found = true
		}
	}
	return found, nil
}
