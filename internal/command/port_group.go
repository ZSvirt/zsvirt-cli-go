package command

import (
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type portGroupResult struct {
	Operation string                 `json:"operation" yaml:"operation"`
	UUID      string                 `json:"uuid" yaml:"uuid"`
	VSwitch   string                 `json:"vSwitchUuid,omitempty" yaml:"vSwitchUuid,omitempty"`
	L2        string                 `json:"l2NetworkUuid,omitempty" yaml:"l2NetworkUuid,omitempty"`
	Zone      string                 `json:"zoneUuid,omitempty" yaml:"zoneUuid,omitempty"`
	BasicL3   management.Inventory   `json:"l3Network,omitempty" yaml:"l3Network,omitempty"`
	Status    string                 `json:"status" yaml:"status"`
	Outcome   string                 `json:"outcome,omitempty" yaml:"outcome,omitempty"`
	Changes   management.Inventory   `json:"changes,omitempty" yaml:"changes,omitempty"`
	PortGroup management.Inventory   `json:"portGroup,omitempty" yaml:"portGroup,omitempty"`
	IPRanges  []management.Inventory `json:"ipRanges,omitempty" yaml:"ipRanges,omitempty"`
}

func (o *options) portGroupResourceCommand(operation string, legacy bool) *cobra.Command {
	cmd := &cobra.Command{Use: "port-group <uuid>", Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	parent := flags.String("vswitch", "", "Exact parent vSwitch UUID")
	var id, name, description, dnsDomain, category, mode, ranges, backing string
	var networkType string
	var vlan, ipVersion int
	var ipam, system bool
	var tagIDs []string
	var tags param.BaseParam
	switch operation {
	case "create":
		cmd.Use, cmd.Short = "port-group <name>", "Create a native port group on an exact vSwitch"
		flags.StringVar(&id, "resource-uuid", "", "New port group UUID (generated when omitted)")
		flags.IntVar(&vlan, "vlan", 0, "VLAN (0 through 4094, required unless reusing an L2 network)")
		flags.StringVar(&mode, "vlan-mode", "ACCESS", "VLAN mode (ACCESS or TRUNK)")
		flags.StringVar(&ranges, "vlan-ranges", "", "Trunk VLANs and ranges, comma-separated")
		flags.StringVar(&backing, "l2-network", "", "Exact name or UUID of a backing L2 port group to reuse")
		flags.IntVar(&ipVersion, "ip-version", 0, "IP version (4 or 6)")
		flags.BoolVar(&ipam, "enable-ipam", true, "Enable IP management")
		flags.StringSliceVar(&tagIDs, "tag", nil, "Existing tag pattern UUIDs to attach to the new port group")
		flags.StringSliceVar(&tags.UserTags, "user-tag", nil, "User tags for the new port group")
		flags.StringSliceVar(&tags.SystemTags, "system-tag", nil, "System tags for the new port group")
	case "update":
		cmd.Short = "Update port group metadata on its verified vSwitch"
		flags.StringVar(&name, "name", "", "New port group name")
		flags.StringSlice("fields", nil, "Select port group or operation columns in table output")
	case "delete":
		cmd.Short = "Delete an unoccupied port group on its verified vSwitch"
	}
	if legacy {
		cmd.Use = "l3-network <name-or-uuid>"
		cmd.Short = operation + " a basic L3 network or native port group"
		flags.Lookup("vswitch").Usage = "Exact parent vSwitch UUID for a native port group (inferred when omitted)"
		if operation == "create" {
			cmd.Use = "l3-network <name>"
			flags.Lookup("l2-network").Usage = "Exact name or UUID of the backing L2 network"
			flags.StringVar(&networkType, "type", "", "L3BasicNetwork or portGroup (inferred from the backing L2 type)")
		}
	}
	if operation != "delete" {
		flags.StringVarP(&description, "description", "d", "", "Port group description")
		flags.StringVar(&dnsDomain, "dns-domain", "", "Port group DNS domain")
		flags.StringVar(&category, "category", "", "Network category (Private, Public or System)")
		flags.BoolVar(&system, "system", false, "Set system network classification")
	}
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for lookup, submission and readback")
	yes := flags.BoolP("yes", "y", false, "Confirm the port group operation")
	dryRun := flags.Bool("dry-run", false, "Verify the selected scope without writing")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		schema := slices.Concat(portGroupColumns, []string{"dnsDomain", "category", "system"})
		if legacy {
			schema = append(schema, "ipVersion", "enableIPAM")
		}
		columns, err := o.actionColumns(cmd, schema)
		if err != nil {
			return err
		}
		if *timeout <= 0 {
			return output.Failure(output.Usage, "Expected a positive request timeout.")
		}
		if legacy {
			if strings.TrimSpace(args[0]) == "" || flags.Changed("vswitch") && !management.IsUUID(*parent) {
				return output.Failure(output.Usage, "Specify a name or UUID and, when supplied, an exact vSwitch UUID.")
			}
			if operation == "create" && flags.Changed("type") && networkType != "portGroup" && networkType != management.BasicL3NetworkType {
				return output.Failure(output.Usage, "Choose --type=portGroup or --type=L3BasicNetwork.")
			}
		} else if !management.IsUUID(*parent) ||
			operation != "create" && !management.IsUUID(args[0]) {
			return output.Failure(output.Usage, "Expected exact port group and vSwitch UUIDs and a positive request timeout.")
		}
		change := management.PortGroupChange{}
		tagCount := len(tagIDs) + len(tags.UserTags) + len(tags.SystemTags)
		result := portGroupResult{Operation: operation, VSwitch: *parent, Status: "skipped", Changes: management.Inventory{}}
		metadata := param.UpdatePortGroupParamDetail{}
		if flags.Changed("description") {
			metadata.Description, result.Changes["description"] = &description, description
		}
		if flags.Changed("dns-domain") {
			metadata.DnsDomain, result.Changes["dnsDomain"] = &dnsDomain, dnsDomain
		}
		selectedCategory := category
		if flags.Changed("system") {
			metadata.System, result.Changes["system"] = &system, system
			if !flags.Changed("category") {
				switch {
				case system:
					selectedCategory = "System"
				case operation == "create":
					selectedCategory = "Private"
				}
			}
		}
		if flags.Changed("category") || selectedCategory != "" {
			if selectedCategory != "Private" && selectedCategory != "Public" && selectedCategory != "System" {
				return output.Failure(output.Usage, "Expected category Private, Public or System.")
			}
			if (selectedCategory == "System") != (metadata.System != nil && system) {
				return output.Failure(output.Usage, "System category requires --system=true. Private and Public require a non-system network.")
			}
			metadata.Category, result.Changes["category"] = &selectedCategory, selectedCategory
		}
		switch operation {
		case "create":
			if strings.TrimSpace(args[0]) == "" || backing == "" && !flags.Changed("vlan") || vlan < 0 || vlan > 4094 ||
				mode != "ACCESS" && mode != "TRUNK" || flags.Changed("ip-version") && ipVersion != 4 && ipVersion != 6 {
				return output.Failure(output.Usage, "Specify a name and either a VLAN from 0 through 4094 or a backing L2 network. Use ACCESS or TRUNK and IP version 4 or 6 when specified.")
			}
			if (legacy || flags.Changed("l2-network")) && strings.TrimSpace(backing) == "" {
				return output.Failure(output.Usage, "Specify a backing L2 port group name or UUID.")
			}
			if system && backing == "" {
				return output.Failure(output.Usage, "Creating a system port group requires --l2-network for the host management-service synchronization.")
			}
			if flags.Changed("vlan-ranges") && ((backing == "" || flags.Changed("vlan-mode")) && mode != "TRUNK" || !validTrunkRanges(ranges)) {
				return output.Failure(output.Usage, "Specify up to ten valid comma-separated VLANs or ranges in TRUNK mode.")
			}
			if !flags.Changed("resource-uuid") {
				var err error
				id, err = newResourceUUID()
				if err != nil {
					return err
				}
			}
			if !management.IsUUID(id) {
				return output.Failure(output.Usage, "Expected an exact new port group UUID.")
			}
			if backing != "" && (strings.EqualFold(backing, id) || strings.EqualFold(backing, *parent) || strings.EqualFold(id, *parent)) {
				return output.Failure(output.Usage, "The port group, backing L2 and vSwitch must have distinct UUIDs.")
			}
			if err := validateTagInputs(tagIDs, tags); err != nil {
				return err
			}
			change.Create = param.CreatePortGroupParamDetail{
				VSwitchUuid: *parent, VlanMode: &mode, Vlan: vlan, VlanRanges: pointerIfSet(ranges), Name: args[0],
				Description: metadata.Description, DnsDomain: metadata.DnsDomain, Category: metadata.Category, System: system,
				ResourceUuid: &id, TagUuids: tagIDs,
			}
			change.Tags = tags
			result.Changes["name"], result.Changes["vlan"], result.Changes["vlanMode"] = args[0], vlan, mode
			if tagCount != 0 {
				result.Changes["tagTargetUuid"], result.Changes["tagCount"] = id, tagCount
			}
			if ranges != "" {
				result.Changes["vlanRanges"] = ranges
			}
			if flags.Changed("ip-version") {
				change.Create.IpVersion, result.Changes["ipVersion"] = &ipVersion, ipVersion
			}
			if flags.Changed("enable-ipam") {
				change.Create.EnableIPAM, result.Changes["enableIPAM"] = &ipam, ipam
			}
			result.UUID = id
		case "update":
			if flags.Changed("name") {
				if strings.TrimSpace(name) == "" {
					return output.Failure(output.Usage, "The port group name cannot be blank.")
				}
				metadata.Name, result.Changes["name"] = name, name
			}
			if len(result.Changes) == 0 {
				return output.Failure(output.Usage, "Specify at least one port group metadata change.")
			}
			change.Update, result.UUID = metadata, args[0]
		case "delete":
			result.UUID = args[0]
		}
		if err := o.requireConfirmation(cmd, "port group "+operation, *dryRun, *yes); err != nil {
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
		if legacy {
			if operation == "create" {
				row, err := cli.Resolve(ctx, management.L2Networks, backing, false)
				if err != nil {
					return err
				}
				if basicL3Backing(row) && networkType != "portGroup" {
					for _, flag := range []string{"vswitch", "vlan", "vlan-mode", "vlan-ranges"} {
						if flags.Changed(flag) {
							return output.Failure(output.Usage, "vSwitch and VLAN flags require a native port group.")
						}
					}
					return o.changeBasicL3Network(ctx, cmd, cli, contextName, result, change, row, nil, columns, *dryRun, *yes)
				}
				if row.Text("type") != "portGroup" {
					return output.Failure(output.Conflict, "The backing L2 is not compatible with the selected L3 type.")
				}
				if networkType == management.BasicL3NetworkType {
					return output.Failure(output.Usage, "A backing L2 port group requires type portGroup.")
				}
				if err := preparePortGroupBacking(ctx, cli, cmd, row.Text("uuid"), &change.Create, &result, true); err != nil {
					return err
				}
			} else {
				row, err := cli.Resolve(ctx, management.L3Networks, args[0], false)
				if err != nil {
					return err
				}
				switch row.Text("type") {
				case management.BasicL3NetworkType:
					if *parent != "" {
						return output.Failure(output.Usage, "--vswitch requires a native port group.")
					}
					result.UUID = row.Text("uuid")
					return o.changeBasicL3Network(ctx, cmd, cli, contextName, result, change, nil, row, columns, *dryRun, *yes)
				case "portGroup":
					result.UUID = row.Text("uuid")
				default:
					return output.Failure(output.Conflict, "The L3 type is unsupported for this action.")
				}
			}
		}
		current, err := checkPortGroupMutation(ctx, cli, &result, change, legacy)
		if err != nil {
			return err
		}
		if !legacy && backing != "" {
			if err := preparePortGroupBacking(ctx, cli, cmd, backing, &change.Create, &result, false); err != nil {
				return err
			}
		}
		if columns != nil {
			result.PortGroup = simpleListRow(current, management.PortGroups, schema)
			maps.Copy(result.PortGroup, result.Changes)
		}
		if *dryRun || operation == "update" && management.PortGroupMetadataMatches(current, change.Update) {
			return o.printPortGroupAction(cmd, result, columns)
		}
		if !*yes {
			target := fmt.Sprintf("port group %s on vSwitch %s", result.UUID, result.VSwitch)
			if backing != "" {
				target += " reusing L2 " + result.L2
			}
			if tagCount != 0 {
				target += fmt.Sprintf(" with %d tags", tagCount)
			}
			if metadata.System != nil {
				target += fmt.Sprintf(" with system=%t", *metadata.System)
				if metadata.Category != nil {
					target += " and category " + *metadata.Category
				}
			}
			confirmed, err := confirmResourceAction(ctx, cmd, operation, contextName, target)
			if err != nil {
				return err
			}
			if !confirmed {
				return o.printPortGroupAction(cmd, result, columns)
			}
			if legacy {
				if err := recheckLegacyPortGroupMutation(ctx, cli, cmd, result, change); err != nil {
					return err
				}
			}
		}
		if err := contextFailure(ctx); err != nil {
			return err
		}
		outcome, err := cli.ChangePortGroup(ctx, operation, result.UUID, result.VSwitch, result.L2, change)
		if err != nil {
			if (tagCount != 0 || backing != "") && !outcome.Unknown {
				if readErr := requireUnusedResource(ctx, cli, management.PortGroups, result.UUID); readErr != nil {
					failure := &output.Error{Code: output.Describe(readErr).Code, Phase: "resource",
						Message: "Port group creation is unconfirmed. Query the same UUID and its binding or tags before retrying."}
					return o.reportPortGroupResourceFailure(cmd, result, failure, true)
				}
			}
			return o.reportPortGroupResourceFailure(cmd, result, err, outcome.Unknown)
		}
		if outcome.Inventory != nil {
			result.L2 = outcome.Inventory.Text("l2NetworkUuid")
			projection := portGroupColumns
			if columns != nil {
				projection = schema
			} else if metadata.System != nil {
				projection = slices.Concat(projection, []string{"category", "system"})
			}
			result.PortGroup = simpleListRow(outcome.Inventory, management.PortGroups, projection)
		}
		if len(tagIDs)+len(tags.UserTags) > 0 {
			if err := verifyResourceTagBindings(ctx, cli, result.UUID, portGroupTagResourceTypes, tagIDs, tags.UserTags); err != nil {
				failure := &output.Error{Code: output.Describe(err).Code, Phase: "resource",
					Message: "The port group was created, but its tags could not be confirmed. Query the same UUID and its tags before retrying."}
				return o.reportPortGroupResourceFailure(cmd, result, failure, true)
			}
		}
		result.Status = "succeeded"
		return o.printPortGroupAction(cmd, result, columns)
	}
	return cmd
}

func preparePortGroupBacking(ctx context.Context, cli *management.InventoryClient, cmd *cobra.Command, backing string, create *param.CreatePortGroupParamDetail, result *portGroupResult, legacy bool) error {
	row, err := cli.Resolve(ctx, management.L2PortGroups, backing, false)
	if err != nil {
		return err
	}
	parent := row.Text("vSwitchUuid")
	if legacy && result.VSwitch == "" && management.IsUUID(parent) {
		result.VSwitch = parent
	}
	if row.Text("type") != "portGroup" || !management.IsUUID(parent) || !strings.EqualFold(parent, result.VSwitch) {
		return output.Failure(output.Conflict, "The selected backing L2 port group does not belong to the vSwitch.")
	}
	id := row.Text("uuid")
	if strings.EqualFold(id, result.UUID) || strings.EqualFold(id, result.VSwitch) {
		return output.Failure(output.Usage, "The port group, backing L2 and vSwitch must have distinct UUIDs.")
	}
	vlan, valid := row["vlanId"].(int64)
	mode, ranges := row.Text("vlanMode"), row.Text("vlanRanges")
	if !valid || vlan < 0 || vlan > 4094 || mode != "ACCESS" && mode != "TRUNK" ||
		row["vlanRanges"] != nil && row["vlanRanges"] != ranges || ranges != "" && mode != "TRUNK" {
		return output.Failure(output.API, "The backing L2 port group returned invalid VLAN settings.")
	}
	flags := cmd.Flags()
	if flags.Changed("vlan") && int64(create.Vlan) != vlan || flags.Changed("vlan-mode") && *create.VlanMode != mode ||
		flags.Changed("vlan-ranges") && (create.VlanRanges == nil || *create.VlanRanges != ranges) {
		return output.Failure(output.Conflict, "The requested VLAN settings differ from the selected backing L2 port group.")
	}
	create.VSwitchUuid, create.L2NetworkUuid = result.VSwitch, &id
	create.Vlan, create.VlanMode, create.VlanRanges = int(vlan), &mode, pointerIfSet(ranges)
	result.L2 = id
	result.Changes["vlan"], result.Changes["vlanMode"] = vlan, mode
	if ranges != "" {
		result.Changes["vlanRanges"] = ranges
	}
	return nil
}

func recheckLegacyPortGroupMutation(ctx context.Context, cli *management.InventoryClient, cmd *cobra.Command, confirmed portGroupResult, change management.PortGroupChange) error {
	observed := confirmed
	if confirmed.Operation == "create" {
		observed.Changes = management.Inventory{}
		if err := preparePortGroupBacking(ctx, cli, cmd, confirmed.L2, &change.Create, &observed, false); err != nil {
			return err
		}
		if observed.Changes["vlan"] != confirmed.Changes["vlan"] ||
			observed.Changes["vlanMode"] != confirmed.Changes["vlanMode"] ||
			observed.Changes["vlanRanges"] != confirmed.Changes["vlanRanges"] {
			return output.Failure(output.Conflict, "The backing L2 network VLAN settings changed during confirmation.")
		}
	}
	if _, err := checkPortGroupMutation(ctx, cli, &observed, change, false); err != nil {
		return err
	}
	if !strings.EqualFold(observed.L2, confirmed.L2) {
		return output.Failure(output.Conflict, "The underlying L2 network changed during confirmation.")
	}
	return nil
}

func checkPortGroupMutation(ctx context.Context, cli *management.InventoryClient, result *portGroupResult, change management.PortGroupChange, legacy bool) (management.Inventory, error) {
	if result.Operation == "create" {
		if _, err := cli.Get(ctx, management.VSwitches, result.VSwitch); err != nil {
			return nil, err
		}
		if err := requireUnusedResource(ctx, cli, management.PortGroups, result.UUID); err != nil {
			return nil, err
		}
		return nil, checkPortGroupName(ctx, cli, result.VSwitch, result.UUID, change.Create.Name)
	}
	var row management.Inventory
	var err error
	if legacy {
		row, err = resolveServicePortGroup(ctx, cli, result.UUID, result.VSwitch, true)
	} else {
		row, err = readVerifiedPortGroup(ctx, cli, result.UUID, result.VSwitch)
	}
	if err != nil {
		return nil, err
	}
	if legacy {
		result.UUID, result.VSwitch = row.Text("uuid"), row.Text("vSwitchUuid")
	}
	result.L2 = row.Text("l2NetworkUuid")
	if err := checkL3SystemUpdate(row, change.Update); err != nil {
		return nil, err
	}
	if result.Operation == "delete" {
		if row["system"] == true || row.Text("category") == "System" {
			return nil, output.Failure(output.Conflict, "The selected port group is a system network.")
		}
		for _, resource := range []string{management.NICs, management.HostKernelInterfaces, "v1/vips"} {
			params := param.NewQueryParam()
			params.AddQ("l3NetworkUuid=" + result.UUID).Count(true)
			page, err := cli.Page(ctx, resource, &params)
			if err != nil {
				return nil, err
			}
			if *page.Total > 0 || len(page.Items) != 0 {
				return nil, output.Failure(output.Conflict, "The port group still has a NIC, kernel interface or VIP.")
			}
		}
	}
	if name := change.Update.Name; name != "" && name != row.Text("name") {
		if err := checkPortGroupName(ctx, cli, result.VSwitch, result.UUID, name); err != nil {
			return nil, err
		}
	}
	return row, nil
}

func checkL3SystemUpdate(row management.Inventory, update param.UpdatePortGroupParamDetail) error {
	if update.System == nil && update.Category == nil {
		return nil
	}
	current, known := row["system"].(bool)
	if !known {
		return output.Failure(output.API, "The L3 resource omitted its system classification.")
	}
	if current && update.System == nil {
		return output.Failure(output.Usage, "Changing a system network to Private or Public requires --system=false.")
	}
	if current && !*update.System && update.Category == nil {
		return output.Failure(output.Usage, "Specify category Private or Public when clearing the system classification.")
	}
	return nil
}

func checkPortGroupName(ctx context.Context, cli *management.InventoryClient, parent, id, name string) error {
	params := param.NewQueryParam()
	params.AddQ("vSwitchUuid=" + parent).AddQ("name=" + name).Limit(2).ReplyWithCount(true)
	page, err := cli.Page(ctx, management.PortGroups, &params)
	if err != nil {
		return err
	}
	if *page.Total > 1 || *page.Total != len(page.Items) ||
		len(page.Items) == 1 && !strings.EqualFold(page.Items[0].Text("uuid"), id) {
		return output.Failure(output.Conflict, "A different port group uses that name on the selected vSwitch.")
	}
	return nil
}

func validTrunkRanges(value string) bool {
	ranges := strings.Split(value, ",")
	if len(ranges) > 10 {
		return false
	}
	for _, entry := range ranges {
		start, end, hasEnd := strings.Cut(entry, "-")
		first, err := strconv.Atoi(start)
		if err != nil || first < 0 || first > 4094 || strconv.Itoa(first) != start {
			return false
		}
		if hasEnd {
			last, err := strconv.Atoi(end)
			if err != nil || last < first || last > 4094 || strconv.Itoa(last) != end {
				return false
			}
		}
	}
	return true
}

func (o *options) printPortGroupResource(cmd *cobra.Command, value portGroupResult) error {
	return o.print(cmd, value, func(w io.Writer) error { return output.YAML(w, value) })
}

func (o *options) printPortGroupAction(cmd *cobra.Command, result portGroupResult, columns []string) error {
	if columns == nil {
		return o.printPortGroupResource(cmd, result)
	}
	return o.print(cmd, result, func(w io.Writer) error {
		action := management.Inventory{"uuid": result.UUID, "portGroupUuid": result.UUID, "vSwitchUuid": result.VSwitch,
			"l2NetworkUuid": result.L2, "operation": result.Operation, "operationStatus": result.Status, "outcome": result.Outcome}
		maps.Copy(action, result.Changes)
		rows := []management.Inventory{result.PortGroup}
		if result.Zone != "" {
			delete(action, "portGroupUuid")
			action["zoneUuid"], action["l3NetworkUuid"] = result.Zone, result.UUID
			rows = []management.Inventory{result.BasicL3}
		}
		if result.Operation == "add-ip-range" {
			action["uuid"], action["l3NetworkUuid"], action["ipRangeType"] = action["resourceUuid"], result.UUID, action["type"]
			if len(result.IPRanges) != 0 {
				rows = result.IPRanges
			}
		}
		return printActionRows(w, columns, rows, action)
	})
}

func (o *options) reportPortGroupResourceFailure(cmd *cobra.Command, result portGroupResult, failure error, unknown bool) error {
	result.Status = "failed"
	if unknown {
		result.Outcome = "unknown"
	}
	if o.format == "json" || o.format == "yaml" {
		if err := o.printPortGroupResource(cmd, result); err != nil {
			return err
		}
	}
	return failure
}
