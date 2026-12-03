package command

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"
	"unicode"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/query"
)

func (o *options) getCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "get", Short: "List resources"}
	cmd.AddCommand(
		o.listCommand("hosts", "List physical hosts", management.Hosts, hostColumns),
		o.listCommand("instances", "List VM instances", management.Instances, vmColumns),
		o.listCommand("vswitches", "List virtual switches", management.VSwitches, vSwitchColumns),
		o.listCommand("port-groups", "List port groups", management.PortGroups, portGroupColumns),
		o.listCommand("nics", "List VM network interfaces", management.NICs, nicColumns),
		o.listCommand("clusters", "List compute clusters", management.Clusters, clusterColumns),
		o.listCommand("disks", "List disk volumes", management.Volumes, diskColumns),
	)
	o.addCatalogCommands(cmd)
	return cmd
}

func queryScopedRows(ctx context.Context, client *management.InventoryClient, resource, condition string) ([]management.Inventory, error) {
	params := param.NewQueryParam()
	params.AddQ(condition)
	page, err := query.Run(ctx, client, resource, &params, true, 0, 0)
	return page.Items, err
}

func resolveInventoryParent(ctx context.Context, client *management.InventoryClient, collection, selector string) (string, error) {
	if selector == "" || management.IsUUID(selector) {
		return selector, nil
	}
	row, err := client.Resolve(ctx, collection, selector, false)
	if err != nil {
		return "", err
	}
	return row.Text("uuid"), nil
}

func (o *options) listCommand(name, short, resource string, schema []string) *cobra.Command {
	cmd := &cobra.Command{Use: name + " [name]", Short: short, Args: cobra.MaximumNArgs(1)}
	flags := cmd.Flags()
	var limit, start int
	var conditions, fields []string
	var all, count, replyWithCount, pagination bool
	var sort, group, zone, cluster, host, parentSwitch, vm, category string
	var parentSelector, parentFlag, parentCollection, parentField string
	nameField := "name"
	flags.StringArrayVarP(&conditions, "q", "q", nil, "Query condition (repeatable)")
	flags.IntVarP(&limit, "limit", "l", 0, "Maximum rows to return, or page size with --all-pages")
	flags.IntVarP(&start, "start", "s", 0, "Starting output offset")
	flags.BoolVar(&all, "all-pages", false, "Fetch all pages; --limit is the page size")
	flags.BoolVar(&count, "count", false, "Return only the number of matching records")
	flags.BoolVar(&replyWithCount, "reply-with-count", false, "Include the total number of matching records")
	flags.StringVar(&sort, "sort", "", "Sort results by field, for example +uuid")
	flags.StringVar(&group, "group-by", "", "Keep the first resource per distinct output field value")
	flags.StringSliceVar(&fields, "fields", nil, "Select comma-separated output fields")
	timeout := flags.Duration("request-timeout", authTimeout, "Deadline for all queries and pages")
	switch resource {
	case management.Instances, management.NICs, management.Volumes, management.CDROMs,
		management.LongJobs, management.Snapshots, management.SnapshotGroups, management.VolumeBackups,
		management.VRouterRouteTables, management.VRouterRouteEntries:
		flags.BoolVar(&pagination, "pagination", false, "Include pagination metadata")
	}
	switch resource {
	case management.Instances:
		flags.StringVarP(&zone, "zone", "z", "", "Filter by zone name or UUID")
		flags.StringVarP(&cluster, "cluster", "c", "", "Filter by cluster name or UUID")
		flags.StringVarP(&host, "host", "H", "", "Filter by host name or UUID")
	case management.PortGroups:
		flags.StringVar(&parentSwitch, "vswitch", "", "Filter by the exact parent vSwitch UUID")
	case management.NICs:
		cmd.Use = name
		cmd.Aliases = []string{"nic", "vm-nics"}
		cmd.Args = cobra.NoArgs
		flags.StringVar(&vm, "vm", "", "Filter by VM name or UUID")
	case management.Volumes:
		cmd.Aliases = []string{"volumes"}
		flags.StringVar(&vm, "vm", "", "Filter by VM name or UUID")
	case management.CDROMs:
		flags.StringVar(&vm, "vm", "", "Filter by VM name or UUID")
	case management.LoadBalancerPorts, management.LoadBalancerGroups:
		parentFlag, parentCollection, parentField = "load-balancer", management.LoadBalancers, "loadBalancerUuid"
	case management.SecurityGroupRules:
		parentFlag, parentCollection, parentField = "security-group", management.SecurityGroups, "securityGroupUuid"
	case management.VRouterRouteEntries:
		cmd.Use = name
		cmd.Args = cobra.NoArgs
		parentFlag, parentCollection, parentField = "route-table", management.VRouterRouteTables, "routeTableUuid"
	case management.Audits:
		cmd.Use = name + " [api-name]"
		nameField = "apiName"
	case management.Events:
		cmd.Use = name + " [namespace]"
		nameField = "namespace"
	case management.UserTags:
		cmd.Use = name + " [tag]"
		nameField = "tag"
		parentFlag, parentField = "resource", "resourceUuid"
	case management.GlobalConfigs:
		flags.StringVar(&category, "category", "", "Filter by configuration category")
	}
	if parentFlag != "" && parentCollection == "" {
		flags.StringVar(&parentSelector, parentFlag, "", "Filter by an exact resource UUID")
	} else if parentFlag != "" {
		flags.StringVar(&parentSelector, parentFlag, "", "Filter by "+strings.ReplaceAll(parentFlag, "-", " ")+" name or UUID")
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if limit < 0 || start < 0 || *timeout <= 0 {
			return output.Failure(output.Usage, "Limit and start must be nonnegative, and request timeout must be positive.")
		}
		if cmd.Flags().Changed("vswitch") && !management.IsUUID(parentSwitch) {
			return output.Failure(output.Usage, "Expected a parent vSwitch UUID.")
		}
		if cmd.Flags().Changed("vm") && strings.TrimSpace(vm) == "" {
			return output.Failure(output.Usage, "Expected a VM name or UUID.")
		}
		if parentFlag != "" && flags.Changed(parentFlag) {
			if parentCollection == "" && !management.IsUUID(parentSelector) {
				return output.Failure(output.Usage, "Expected an exact UUID for --"+parentFlag+".")
			}
			if strings.TrimSpace(parentSelector) == "" {
				return output.Failure(output.Usage, "Expected a parent resource name or UUID.")
			}
		}
		columns, err := selectColumns(fields, schema)
		if err != nil {
			return err
		}
		var groupColumn string
		if group != "" {
			groupColumns, err := selectColumns([]string{group}, schema)
			if err != nil {
				return err
			}
			groupColumn = groupColumns[0]
		}
		if resource == management.L2Networks && len(fields) == 0 {
			columns = slices.DeleteFunc(columns, func(column string) bool { return column == "virtualNetworkId" })
		}
		params := param.NewQueryParam()
		if len(args) == 1 {
			params.AddQ(nameField + "=" + args[0])
		}
		if category != "" {
			params.AddQ("category=" + category)
		}
		for _, condition := range conditions {
			if strings.TrimSpace(condition) == "" {
				return output.Failure(output.Usage, "Query conditions cannot be empty.")
			}
			params.AddQ(condition)
		}
		if limit > 0 {
			params.Limit(limit)
		}
		if start > 0 {
			params.Start(start)
		}
		if count && groupColumn == "" {
			params.Count(true)
		} else if projection := metadataQueryFields(resource, columns, groupColumn); len(projection) > 0 {
			params.Fields(projection)
		}
		withTotal := replyWithCount || pagination
		if withTotal {
			params.ReplyWithCount(true)
		}
		if sort != "" {
			params.Sort(sort)
		}
		if parentSwitch != "" {
			params.AddQ("vSwitchUuid=" + parentSwitch)
		}

		_, entry, err := o.selected()
		if err != nil {
			return err
		}
		client, err := management.NewInventoryClient(entry, true)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), *timeout)
		defer cancel()
		for _, scope := range []struct{ value, collection, field string }{
			{zone, management.Zones, "zoneUuid"},
			{cluster, management.Clusters, "clusterUuid"},
			{host, management.Hosts, "hostUuid"},
		} {
			if scope.value == "" {
				continue
			}
			resolved, err := client.Resolve(ctx, scope.collection, scope.value, false)
			if err != nil {
				return err
			}
			params.AddQ(scope.field + "=" + resolved.Text("uuid"))
		}
		vmID, err := resolveInventoryParent(ctx, client, management.Instances, vm)
		if err != nil {
			return err
		}
		if vmID != "" {
			params.AddQ("vmInstanceUuid=" + vmID)
		}
		parentID, err := resolveInventoryParent(ctx, client, parentCollection, parentSelector)
		if err != nil {
			return err
		}
		if parentID != "" {
			params.AddQ(parentField + "=" + parentID)
		}
		fetchAll, fetchStart, fetchLimit := all, start, limit
		if groupColumn != "" {
			// Group the entire matching inventory before applying the output window.
			fetchAll, fetchStart = true, 0
			if !all {
				fetchLimit = 0
			}
		}
		page, err := query.Run(ctx, client, resource, &params, fetchAll, fetchStart, fetchLimit)
		if err != nil {
			return err
		}
		if !count || groupColumn != "" {
			if err := projectInventoryRows(page.Items, resource, schema, parentSwitch, vmID, parentID, parentField); err != nil {
				return err
			}
		}
		if groupColumn != "" {
			page, err = groupInventoryPage(page, groupColumn, start, limit, all)
			if err != nil {
				return err
			}
		}
		if count {
			return o.print(cmd, *page.Total, func(w io.Writer) error {
				_, err := fmt.Fprintln(w, *page.Total)
				return err
			})
		}
		if len(fields) > 0 {
			for index, row := range page.Items {
				filtered := make(management.Inventory, len(columns))
				for _, column := range columns {
					filtered[column] = row[column]
				}
				page.Items[index] = filtered
			}
		}
		var data any = page.Items
		if withTotal {
			data = page
		}
		return o.print(cmd, data, func(w io.Writer) error {
			if withTotal {
				if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "Total: %d\n", *page.Total); err != nil {
					return err
				}
			}
			if o.format == "text" {
				return output.YAML(w, page.Items)
			}
			return printRows(w, columns, page.Items)
		})
	}
	return cmd
}

func projectInventoryRows(items []management.Inventory, resource string, schema []string, parentSwitch, vmID, parentID, parentField string) error {
	for index, row := range items {
		if parentSwitch != "" && !strings.EqualFold(parentSwitch, row.Text("vSwitchUuid")) {
			return output.Failure(output.API, "The port group response does not identify the selected parent vSwitch.")
		}
		if vmID != "" && !strings.EqualFold(vmID, row.Text("vmInstanceUuid")) {
			return output.Failure(output.API, "The inventory response does not identify the selected VM.")
		}
		if parentID != "" && !strings.EqualFold(parentID, row.Text(parentField)) {
			return output.Failure(output.API, "The inventory response does not identify the selected parent resource.")
		}
		var projected management.Inventory
		var err error
		switch resource {
		case management.Hosts, management.Instances:
			projected, err = listRow(row, resource)
		case management.Volumes:
			projected, err = diskListRow(row)
		case management.L2Networks, management.L3Networks:
			projected, err = networkCatalogRow(row, resource, schema)
		case management.Images:
			projected = simpleListRow(row, resource, schema)
			if row["backupStorageRefs"] != nil {
				projected["backupStorageStates"], err = readImageReplicaStates(row)
			}
		default:
			projected = simpleListRow(row, resource, schema)
			if metadataOnlyResource(resource) {
				for _, value := range projected {
					switch value.(type) {
					case nil, string, bool, int64, float64:
					default:
						return output.Failure(output.API, "The inventory response contains non-scalar metadata.")
					}
				}
			}
		}
		if err != nil {
			return err
		}
		items[index] = projected
	}
	return nil
}

func metadataOnlyResource(resource string) bool {
	return resource == management.Audits || resource == management.Events || resource == management.GlobalConfigs
}

func metadataQueryFields(resource string, columns []string, group string) []string {
	if !metadataOnlyResource(resource) {
		return nil
	}
	projection := slices.Clone(columns)
	for _, field := range []string{management.IdentityField(resource), group} {
		if field != "" && !slices.Contains(projection, field) {
			projection = append(projection, field)
		}
	}
	// Some ZSVirt audit inventories return these properties only on full reads.
	if resource == management.Audits && (slices.Contains(projection, "operatorAccountUuid") ||
		slices.Contains(projection, "resourceName")) {
		return nil
	}
	return projection
}

func groupInventoryPage(page management.Page, column string, start, limit int, all bool) (management.Page, error) {
	seen := make(map[string]bool)
	groups := page.Items[:0]
	for _, row := range page.Items {
		key, err := json.Marshal(row[column])
		if err != nil {
			return management.Page{}, output.Failure(output.API, "The inventory group field contains an invalid value.")
		}
		if !seen[string(key)] {
			seen[string(key)] = true
			groups = append(groups, row)
		}
	}
	total := len(groups)
	groups = groups[min(start, total):]
	if !all && limit > 0 && limit < len(groups) {
		groups = groups[:limit]
	}
	return management.Page{Items: groups, Total: &total}, nil
}

var hostColumns = strings.Fields("name uuid managementIp hypervisorType state status clusterUuid zoneUuid totalCpu availableCpu totalMemory availableMemory cpuSockets cpuNum architecture description totalCpuHz availableCpuHz totalMemoryBytes availableMemoryBytes cpuSocketCount cpuCount")
var vmColumns = strings.Fields("name uuid description zoneUuid clusterUuid imageUuid hostUuid lastHostUuid instanceOfferingUuid rootVolumeUuid platform architecture guestOsType defaultL3NetworkUuid type hypervisorType memorySize cpuNum cpuSpeed allocatorStrategy state ips volumes memorySizeBytes reservedMemorySize")

func selectColumns(fields, schema []string) ([]string, error) {
	if len(fields) == 0 {
		visible := make([]string, 0, len(schema))
		for _, field := range schema {
			switch field {
			case "memorySizeBytes", "reservedMemorySize", "sizeBytes", "actualSizeBytes", "totalCpuHz", "availableCpuHz", "totalMemoryBytes", "availableMemoryBytes", "cpuSocketCount", "cpuCount", "policies", "backupStorageStates":
			default:
				visible = append(visible, field)
			}
		}
		return visible, nil
	}
	result := make([]string, 0, len(fields))
	for _, requested := range fields {
		matched := ""
		for _, valid := range schema {
			if strings.EqualFold(strings.TrimSpace(requested), valid) {
				matched = valid
				break
			}
		}
		if matched == "" {
			return nil, output.Failure(output.Usage, "An output field is unknown for this resource. See the query output schema.")
		}
		result = append(result, matched)
	}
	return result, nil
}

func (o *options) actionColumns(cmd *cobra.Command, schema []string, identity ...string) ([]string, error) {
	if !cmd.Flags().Changed("fields") {
		return nil, nil
	}
	fields, err := cmd.Flags().GetStringSlice("fields")
	if err != nil || len(fields) == 0 || o.format != "table" {
		return nil, output.Failure(output.Usage, "Select one or more --fields with table output.")
	}
	available := slices.Concat(schema, identity, []string{"operation", "operationStatus", "outcome"})
	return selectColumns(fields, available)
}

func printActionTable(w io.Writer, columns []string, inventory, action management.Inventory) error {
	return printActionRows(w, columns, []management.Inventory{inventory}, action)
}

func printActionRows(w io.Writer, columns []string, inventories []management.Inventory, action management.Inventory) error {
	rows := make([]management.Inventory, 0, len(inventories))
	for _, inventory := range inventories {
		row := make(management.Inventory, len(columns))
		for _, column := range columns {
			if value, present := inventory[column]; present {
				row[column] = value
			} else {
				row[column] = action[column]
			}
		}
		rows = append(rows, row)
	}
	return printRows(w, columns, rows)
}

func listRow(row management.Inventory, resource string) (management.Inventory, error) {
	fields := vmColumns
	if resource == management.Hosts {
		fields = hostColumns
	}
	result := make(management.Inventory, len(fields))
	for _, key := range fields {
		result[key] = row.Text(key)
	}
	missing := output.Failure(output.API, "The inventory response contains an invalid capacity or CPU field.")
	if resource == management.Hosts {
		metrics := []struct{ source, display, exact string }{
			{"totalCpuCapacity", "totalCpu", "totalCpuHz"},
			{"availableCpuCapacity", "availableCpu", "availableCpuHz"},
			{"totalMemoryCapacity", "totalMemory", "totalMemoryBytes"},
			{"availableMemoryCapacity", "availableMemory", "availableMemoryBytes"},
			{"cpuSockets", "cpuSockets", "cpuSocketCount"},
			{"cpuNum", "cpuNum", "cpuCount"},
		}
		for _, metric := range metrics {
			number, known := row[metric.source].(int64)
			if row[metric.source] != nil && (!known || number < 0) {
				return nil, missing
			}
			result[metric.exact] = row[metric.source]
			switch metric.display {
			case "totalCpu", "availableCpu":
				result[metric.display] = fmt.Sprintf("%.2f GHz", float64(number)/1e9)
			case "totalMemory", "availableMemory":
				result[metric.display] = formatBytes(number)
			default:
				result[metric.display] = number
			}
		}
		return result, nil
	}
	for _, key := range []string{"memorySize", "reservedMemorySize", "cpuNum", "cpuSpeed"} {
		if number, known := row[key].(int64); row[key] != nil && (!known || number < 0) {
			return nil, missing
		}
	}
	memory, _ := row["memorySize"].(int64)
	speed, _ := row["cpuSpeed"].(int64)
	result["memorySize"], result["memorySizeBytes"] = formatBytes(memory), row["memorySize"]
	result["reservedMemorySize"] = row["reservedMemorySize"]
	result["cpuNum"], result["cpuSpeed"] = row["cpuNum"], speed
	result["ips"], result["volumes"] = joinedField(row["vmNics"], "ip"), joinedField(row["allVolumes"], "name")
	return result, nil
}

func joinedField(raw any, key string) string {
	var values []string
	entries, _ := raw.([]any)
	for _, entry := range entries {
		object, _ := entry.(map[string]any)
		if text, _ := object[key].(string); text != "" {
			values = append(values, text)
		}
	}
	return strings.Join(values, ", ")
}

func formatBytes(value int64) string {
	fraction := float64(value)
	for _, unit := range []string{"KB", "MB", "GB", "TB"} {
		if fraction < 1024 {
			break
		}
		fraction /= 1024
		if fraction < 1024 || unit == "TB" {
			return fmt.Sprintf("%.2f %s", fraction, unit)
		}
	}
	return fmt.Sprintf("%d B", value)
}

func printRows(w io.Writer, columns []string, rows []management.Inventory) error {
	table := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	headers := make([]string, len(columns))
	for i, col := range columns {
		var header strings.Builder
		for index, r := range col {
			if index > 0 && unicode.IsUpper(r) {
				header.WriteByte(' ')
			}
			header.WriteRune(unicode.ToUpper(r))
		}
		headers[i] = header.String()
	}
	if _, err := fmt.Fprintln(table, strings.Join(headers, "\t")); err != nil {
		return err
	}
	for _, row := range rows {
		cells := make([]string, len(columns))
		for i, col := range columns {
			if value := row[col]; value != nil {
				cells[i] = strings.Map(func(r rune) rune {
					if unicode.IsControl(r) {
						return ' '
					}
					return r
				}, fmt.Sprint(value))
			}
		}
		if _, err := fmt.Fprintln(table, strings.Join(cells, "\t")); err != nil {
			return err
		}
	}
	return table.Flush()
}
