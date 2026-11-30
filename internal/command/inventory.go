package command

import (
	"context"
	"fmt"
	"io"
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
	return cmd
}

func (o *options) listCommand(name, short, resource string, schema []string) *cobra.Command {
	cmd := &cobra.Command{Use: name + " [name]", Short: short, Args: cobra.MaximumNArgs(1)}
	flags := cmd.Flags()
	var limit, start int
	var conditions, fields []string
	var all, count, replyWithCount, pagination bool
	var sort, group, zone, cluster, host, parentSwitch, vm string
	flags.StringArrayVarP(&conditions, "q", "q", nil, "Query condition (repeatable)")
	flags.IntVarP(&limit, "limit", "l", 0, "Maximum records per request")
	flags.IntVarP(&start, "start", "s", 0, "Starting offset")
	flags.BoolVar(&all, "all-pages", false, "Fetch all pages; --limit is the page size")
	flags.BoolVar(&count, "count", false, "Return only the number of matching records")
	flags.BoolVar(&replyWithCount, "reply-with-count", false, "Include the total number of matching records")
	flags.StringVar(&sort, "sort", "", "Sort results by field, for example +uuid")
	flags.StringVar(&group, "group-by", "", "Group results by field")
	flags.StringSliceVar(&fields, "fields", nil, "Select comma-separated output fields")
	timeout := flags.Duration("request-timeout", authTimeout, "Deadline for all queries and pages")
	switch resource {
	case management.Instances:
		flags.BoolVar(&pagination, "pagination", false, "Include pagination metadata")
		flags.StringVarP(&zone, "zone", "z", "", "Filter by zone name or UUID")
		flags.StringVarP(&cluster, "cluster", "c", "", "Filter by cluster name or UUID")
		flags.StringVarP(&host, "host", "H", "", "Filter by host name or UUID")
	case management.PortGroups:
		flags.StringVar(&parentSwitch, "vswitch", "", "Filter by the exact parent vSwitch UUID")
	case management.NICs:
		cmd.Use = name
		cmd.Aliases = []string{"nic", "vm-nics"}
		cmd.Args = cobra.NoArgs
		flags.BoolVar(&pagination, "pagination", false, "Include pagination metadata")
		flags.StringVar(&vm, "vm", "", "Filter by VM name or UUID")
	case management.Volumes:
		cmd.Aliases = []string{"volumes"}
		flags.BoolVar(&pagination, "pagination", false, "Include pagination metadata")
		flags.StringVar(&vm, "vm", "", "Filter by VM name or UUID")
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
		columns, err := selectColumns(fields, schema)
		if err != nil {
			return err
		}
		params := param.NewQueryParam()
		if len(args) == 1 {
			params.AddQ("name=" + args[0])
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
		if count {
			params.Count(true)
		}
		withTotal := replyWithCount || pagination
		if withTotal {
			params.ReplyWithCount(true)
		}
		if sort != "" {
			params.Sort(sort)
		}
		if group != "" {
			params.GroupBy(group)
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
		if vm != "" {
			if !management.IsUUID(vm) {
				resolved, err := client.Resolve(ctx, management.Instances, vm, false)
				if err != nil {
					return err
				}
				vm = resolved.Text("uuid")
			}
			params.AddQ("vmInstanceUuid=" + vm)
		}
		page, err := query.Run(ctx, client, resource, &params, all, start, limit)
		if err != nil {
			return err
		}
		if count {
			return o.print(cmd, *page.Total, func(w io.Writer) error {
				_, err := fmt.Fprintln(w, *page.Total)
				return err
			})
		}
		for index, row := range page.Items {
			if parentSwitch != "" && !strings.EqualFold(parentSwitch, row.Text("vSwitchUuid")) {
				return output.Failure(output.API, "The port group response does not identify the selected parent vSwitch.")
			}
			if vm != "" && !strings.EqualFold(vm, row.Text("vmInstanceUuid")) {
				return output.Failure(output.API, "The inventory response does not identify the selected VM.")
			}
			var projected management.Inventory
			switch resource {
			case management.Hosts, management.Instances:
				projected, err = listRow(row, resource)
			case management.Volumes:
				projected, err = diskListRow(row)
			default:
				projected = simpleListRow(row, resource, schema)
			}
			if err != nil {
				return err
			}
			if len(fields) > 0 {
				filtered := make(management.Inventory, len(columns))
				for _, column := range columns {
					filtered[column] = projected[column]
				}
				projected = filtered
			}
			page.Items[index] = projected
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

var hostColumns = strings.Fields("name uuid managementIp hypervisorType state status clusterUuid zoneUuid totalCpu availableCpu totalMemory availableMemory cpuSockets cpuNum architecture description totalCpuHz availableCpuHz totalMemoryBytes availableMemoryBytes cpuSocketCount cpuCount")
var vmColumns = strings.Fields("name uuid description zoneUuid clusterUuid imageUuid hostUuid lastHostUuid instanceOfferingUuid rootVolumeUuid platform architecture guestOsType defaultL3NetworkUuid type hypervisorType memorySize cpuNum cpuSpeed allocatorStrategy state ips volumes memorySizeBytes")

func selectColumns(fields, schema []string) ([]string, error) {
	if len(fields) == 0 {
		visible := make([]string, 0, len(schema))
		for _, field := range schema {
			switch field {
			case "memorySizeBytes", "sizeBytes", "actualSizeBytes", "totalCpuHz", "availableCpuHz", "totalMemoryBytes", "availableMemoryBytes", "cpuSocketCount", "cpuCount":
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
	for _, key := range []string{"memorySize", "cpuNum", "cpuSpeed"} {
		if number, known := row[key].(int64); row[key] != nil && (!known || number < 0) {
			return nil, missing
		}
	}
	memory, _ := row["memorySize"].(int64)
	speed, _ := row["cpuSpeed"].(int64)
	result["memorySize"], result["memorySizeBytes"] = formatBytes(memory), row["memorySize"]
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
