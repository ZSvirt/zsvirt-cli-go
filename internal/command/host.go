package command

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

const hostActionFields = "uuid name description clusterUuid zoneUuid hypervisorType state status architecture"

// This accepts the same hostname form as the ZSVirt host interceptor.
var hostAddress = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?)*$`)

func (o *options) hostCommand() *cobra.Command {
	root := &cobra.Command{Use: "host", Short: "Manage hosts"}
	addActionPreviewFlags(root)
	cmd := &cobra.Command{Use: "add-kvm <name>", Short: "Add a KVM host to a cluster", Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	cluster := flags.String("cluster", "", "KVM cluster name or UUID")
	address := flags.String("management-ip", "", "Management IPv4 address or hostname")
	user := flags.String("username", "root", "SSH username")
	port := flags.Int("ssh-port", 22, "SSH port")
	file := flags.String("password-file", "", "Read the SSH password from a local file")
	stdin := flags.Bool("password-stdin", false, "Read the SSH password from standard input")
	description := flags.StringP("description", "d", "", "Host description")
	idFlag := flags.String("resource-uuid", "", "New host UUID (generated when omitted)")
	tags := flags.StringSlice("tag", nil, "Existing tag UUIDs")
	systemTags := flags.StringSlice("system-tag", nil, "System tags")
	userTags := flags.StringSlice("user-tag", nil, "User tags")
	exact := flags.Bool("uuid-only", false, "Require an exact cluster UUID")
	preview := flags.Bool("dry-run", false, "Verify the host and cluster scope without writing")
	yes := flags.BoolP("yes", "y", false, "Confirm adding the host")
	timeout := flags.Duration("request-timeout", 30*time.Minute, "Deadline for lookup, task and readback")
	flags.StringSlice("fields", nil, "Select safe host or operation columns in table output")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		columns, err := o.actionColumns(cmd, strings.Fields(hostActionFields))
		if err != nil {
			return err
		}
		if *timeout <= 0 || strings.TrimSpace(args[0]) == "" || strings.TrimSpace(*cluster) == "" ||
			!hostAddress.MatchString(*address) || strings.TrimSpace(*user) == "" || *port < 1 || *port > 65535 {
			return output.Failure(output.Usage, "Specify a host name, cluster, management address, SSH user, valid port and positive timeout.")
		}
		if *file == "" && !*stdin || *file != "" && *stdin || *stdin && !*preview && !*yes {
			return output.Failure(output.Usage, "Specify one SSH password source. A write with --password-stdin requires --yes.")
		}
		for _, tag := range *tags {
			if !management.IsUUID(tag) {
				return output.Failure(output.Usage, "Expected exact UUIDs for --tag.")
			}
		}
		if err := o.requireConfirmation(cmd, "add KVM host", *preview, *yes); err != nil {
			return err
		}
		id := strings.ToLower(*idFlag)
		if flags.Changed("resource-uuid") && !management.IsUUID(id) {
			return output.Failure(output.Usage, "Specify a valid --resource-uuid.")
		}
		if id == "" {
			var err error
			id, err = newResourceUUID()
			if err != nil {
				return err
			}
		}
		name, entry, err := o.selected()
		if err != nil {
			return err
		}
		cli, err := management.NewInventoryClient(entry, *preview)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), *timeout)
		defer cancel()
		parent, err := cli.Resolve(ctx, management.Clusters, *cluster, *exact)
		if err != nil {
			return err
		}
		clusterID, zoneID := parent.Text("uuid"), parent.Text("zoneUuid")
		if parent.Text("hypervisorType") != "KVM" || !management.IsUUID(zoneID) {
			return output.Failure(output.Conflict, "The selected cluster must use KVM and have a valid Zone.")
		}
		if err := requireUnusedResource(ctx, cli, management.Hosts, id); err != nil {
			return err
		}
		scope := management.Inventory{"name": args[0], "clusterUuid": clusterID, "zoneUuid": zoneID, "hypervisorType": "KVM"}
		if columns != nil && flags.Changed("description") {
			scope["description"] = *description
		}
		result := serviceActionResult{Operation: "add-kvm", Kind: "host", UUID: id, Status: "skipped", Target: scope}
		if *preview {
			return o.printServiceActionColumns(cmd, result, columns)
		}
		confirmed, err := confirmServiceAction(ctx, cmd, "Add", name, serviceActionScope(result, "cluster", clusterID), *yes)
		if err != nil {
			return err
		}
		if !confirmed {
			return o.printServiceActionColumns(cmd, result, columns)
		}
		secret, err := readSSHPassword(cmd, *file, *stdin)
		if err != nil {
			return err
		}
		request := param.AddKVMHostParam{
			BaseParam: param.BaseParam{SystemTags: *systemTags, UserTags: *userTags},
			Params: param.AddKVMHostParamDetail{Name: args[0], ResourceUuid: &id, ClusterUuid: clusterID, ManagementIp: *address,
				Username: *user, Password: *secret, SshPort: port, TagUuids: *tags},
		}
		expected := management.Inventory{
			"clusterUuid": clusterID, "zoneUuid": zoneID, "name": args[0], "managementIp": *address, "hypervisorType": "KVM",
		}
		if flags.Changed("description") {
			request.Params.Description, expected["description"] = description, *description
		}
		outcome, err := cli.AddKVMHost(ctx, id, request)
		if err != nil {
			return o.reportServiceFailure(cmd, result, err, outcome.Unknown)
		}
		return o.finishHostAction(ctx, cmd, cli, result, clusterID, zoneID, expected, columns)
	}
	root.AddCommand(cmd)
	return root
}

func (o *options) changeHostCommand(action string) *cobra.Command {
	cmd := &cobra.Command{Use: "host <name-or-uuid>", Short: action + " a host and verify its inventory", Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	var name, description, address string
	if action == "update" {
		flags.StringVar(&name, "name", "", "New host name")
		flags.StringVarP(&description, "description", "d", "", "New host description")
		flags.StringVar(&address, "management-ip", "", "New management IPv4 address or hostname")
		flags.StringSlice("fields", nil, "Select safe host or operation columns in table output")
	}
	cluster := flags.String("cluster", "", "Expected cluster name or UUID")
	exact := flags.Bool("uuid-only", false, "Require exact UUIDs")
	preview := flags.Bool("dry-run", false, "Verify the host and cluster scope without writing")
	yes := flags.BoolP("yes", "y", false, "Confirm the host operation")
	timeout := flags.Duration("request-timeout", 15*time.Minute, "Deadline for lookup, task and readback")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		fields := strings.Fields(hostActionFields)
		columns, err := o.actionColumns(cmd, fields, "updateManagementIp")
		if err != nil {
			return err
		}
		if *timeout <= 0 || flags.Changed("cluster") && strings.TrimSpace(*cluster) == "" ||
			flags.Changed("name") && strings.TrimSpace(name) == "" ||
			flags.Changed("management-ip") && !hostAddress.MatchString(address) {
			return output.Failure(output.Usage, "Specify valid host properties and a positive timeout.")
		}
		if action == "update" && !flags.Changed("name") && !flags.Changed("description") && !flags.Changed("management-ip") {
			return output.Failure(output.Usage, "Specify at least one host property to update.")
		}
		if err := o.requireConfirmation(cmd, action+" host", *preview, *yes); err != nil {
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
		host, err := cli.Resolve(ctx, management.Hosts, args[0], *exact)
		if err != nil {
			return err
		}
		id := host.Text("uuid")
		if !management.IsUUID(args[0]) {
			host, err = cli.Get(ctx, management.Hosts, id)
			if err != nil {
				return err
			}
		}
		clusterID, zoneID := host.Text("clusterUuid"), host.Text("zoneUuid")
		if !management.IsUUID(clusterID) || !management.IsUUID(zoneID) {
			return output.Failure(output.API, "The host inventory omitted its cluster or Zone.")
		}
		selector := *cluster
		if selector == "" {
			selector = clusterID
		}
		parent, err := cli.Resolve(ctx, management.Clusters, selector, *exact)
		if err != nil {
			return err
		}
		if !strings.EqualFold(parent.Text("uuid"), clusterID) || !strings.EqualFold(parent.Text("zoneUuid"), zoneID) ||
			host.Text("hypervisorType") == "" || parent.Text("hypervisorType") != host.Text("hypervisorType") {
			return output.Failure(output.Conflict, "The selected host and cluster disagree on placement.")
		}
		scope := management.Inventory{"clusterUuid": clusterID, "zoneUuid": zoneID}
		result := serviceActionResult{Operation: action, Kind: "host", UUID: id, Status: "skipped", Target: scope}
		expected := management.Inventory{"clusterUuid": clusterID, "zoneUuid": zoneID, "hypervisorType": host.Text("hypervisorType"),
			"name": host.Text("name"), "description": host.Text("description"), "managementIp": host.Text("managementIp")}
		var update *param.UpdateHostParamDetail
		if action == "delete" {
			if err := checkHostDeletion(ctx, cli, id); err != nil {
				return err
			}
		} else {
			update = &param.UpdateHostParamDetail{}
			if flags.Changed("name") {
				update.Name, scope["name"], expected["name"] = name, name, name
			}
			if flags.Changed("description") {
				update.Description, scope["description"], expected["description"] = &description, description, description
			}
			if flags.Changed("management-ip") && address != host.Text("managementIp") {
				update.ManagementIp, scope["updateManagementIp"], expected["managementIp"] = &address, true, address
			}
			if offeringMatches(host, expected) {
				result.Resource = simpleListRow(host, management.Hosts, fields)
				return o.printServiceActionColumns(cmd, result, columns)
			}
		}
		if columns != nil {
			result.Resource = projectMetadataPreview(management.Hosts, host, scope, fields)
		}
		if *preview {
			return o.printServiceActionColumns(cmd, result, columns)
		}
		confirmed, err := confirmServiceAction(ctx, cmd, action, contextName, serviceActionScope(result, "cluster", clusterID), *yes)
		if err != nil {
			return err
		}
		if !confirmed {
			return o.printServiceActionColumns(cmd, result, columns)
		}
		if action == "delete" {
			if err := recheckHostDeletion(ctx, cli, host); err != nil {
				return err
			}
		}
		outcome, err := cli.ChangeHost(ctx, id, update)
		if err != nil {
			return o.reportServiceFailure(cmd, result, err, outcome.Unknown)
		}
		return o.finishHostAction(ctx, cmd, cli, result, clusterID, zoneID, expected, columns)
	}
	return cmd
}

func checkHostDeletion(ctx context.Context, cli *management.InventoryClient, id string) error {
	for _, resource := range []string{management.Instances, management.LocalStorageRefs} {
		if err := requireNoServiceReferences(ctx, cli, resource, "hostUuid="+id); err != nil {
			return err
		}
	}
	return nil
}

func recheckHostDeletion(ctx context.Context, cli *management.InventoryClient, previous management.Inventory) error {
	id, clusterID, zoneID := previous.Text("uuid"), previous.Text("clusterUuid"), previous.Text("zoneUuid")
	host, err := cli.Get(ctx, management.Hosts, id)
	if err != nil {
		return err
	}
	if !strings.EqualFold(host.Text("clusterUuid"), clusterID) || !strings.EqualFold(host.Text("zoneUuid"), zoneID) ||
		host.Text("hypervisorType") != previous.Text("hypervisorType") {
		return output.Failure(output.Conflict, "The host placement changed before deletion.")
	}
	cluster, err := cli.Get(ctx, management.Clusters, clusterID)
	if err != nil {
		return err
	}
	if !strings.EqualFold(cluster.Text("zoneUuid"), zoneID) || cluster.Text("hypervisorType") != host.Text("hypervisorType") {
		return output.Failure(output.Conflict, "The cluster placement changed before host deletion.")
	}
	return checkHostDeletion(ctx, cli, id)
}

func (o *options) finishHostAction(ctx context.Context, cmd *cobra.Command, cli *management.InventoryClient, result serviceActionResult, clusterID, zoneID string, expected management.Inventory, columns []string) error {
	host, err := cli.Get(ctx, management.Hosts, result.UUID)
	if result.Operation == "delete" {
		if err == nil {
			err = output.Failure(output.Conflict, "The host remains visible after deletion.")
		} else if output.Describe(err).Code == output.NotFound {
			err = nil
		}
	} else if err == nil {
		if !offeringMatches(host, expected) {
			err = output.Failure(output.Conflict, "The host properties or placement did not match the requested state.")
		} else {
			result.Resource = simpleListRow(host, management.Hosts, strings.Fields(hostActionFields))
		}
	}
	if err == nil {
		var cluster management.Inventory
		cluster, err = cli.Get(ctx, management.Clusters, clusterID)
		if err == nil && cluster.Text("zoneUuid") != zoneID {
			err = output.Failure(output.Conflict, "The cluster Zone changed during the host operation.")
		}
	}
	if err != nil {
		return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
	}
	result.Status = "succeeded"
	return o.printServiceActionColumns(cmd, result, columns)
}
