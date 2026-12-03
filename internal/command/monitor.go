package command

import (
	"context"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/query"
)

type usageReport struct {
	Capacity []management.Capacity `json:"capacity,omitempty" yaml:"capacity,omitempty"`
	Load     *hostLoad             `json:"load,omitempty" yaml:"load,omitempty"`
}

type hostLoad struct {
	SampleTime     *time.Time `json:"sampleTime" yaml:"sampleTime"`
	ConnectedHosts int        `json:"connectedHosts" yaml:"connectedHosts"`
	SampledHosts   int        `json:"sampledHosts" yaml:"sampledHosts"`
	CPU            *float64   `json:"cpuPercent" yaml:"cpuPercent"`
	Memory         *float64   `json:"memoryPercent" yaml:"memoryPercent"`
}

func (o *options) monitorCommand() *cobra.Command {
	root := &cobra.Command{Use: "monitor", Short: "Read cloud capacity and host load"}
	cmd := &cobra.Command{Use: "usage", Short: "Show allocation capacity and sampled host load", Args: cobra.NoArgs}
	section := cmd.Flags().String("section", "all", "Report section (all, capacity or load)")
	timeout := cmd.Flags().Duration("request-timeout", authTimeout, "Deadline for all reads")
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		if (*section != "all" && *section != "capacity" && *section != "load") || *timeout <= 0 {
			return output.Failure(output.Usage, "Expected --section all, capacity or load and a positive request timeout.")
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
		var report usageReport
		if *section != "load" {
			report.Capacity, err = client.Capacity(ctx)
			if err != nil {
				return err
			}
		}
		if *section != "capacity" {
			report.Load, err = readHostLoad(ctx, client)
			if err != nil {
				return err
			}
		}
		return o.print(cmd, report, func(w io.Writer) error { return printUsageReport(w, report) })
	}
	root.AddCommand(cmd)
	return root
}

func readHostLoad(ctx context.Context, client *management.InventoryClient) (*hostLoad, error) {
	params := param.NewQueryParam()
	params.AddQ("status=Connected")
	page, err := query.Run(ctx, client, management.Hosts, &params, true, 0, 0)
	if err != nil {
		return nil, err
	}
	hosts := make(map[string]bool, len(page.Items))
	for _, host := range page.Items {
		if !strings.EqualFold(host.Text("status"), "Connected") {
			return nil, output.Failure(output.API, "The host query returned a record outside the requested connected status.")
		}
		hosts[strings.ToLower(host.Text("uuid"))] = true
	}
	load := &hostLoad{ConnectedHosts: len(hosts)}
	if len(hosts) == 0 {
		return load, nil
	}
	type sampleKey struct {
		host string
		time int64
	}
	samples := make([]map[sampleKey]float64, 2)
	for i, metric := range []string{"CPUAverageUsedUtilization", "MemoryUsedInPercent"} {
		points, err := client.HostMetric(ctx, metric)
		if err != nil {
			return nil, err
		}
		samples[i] = make(map[sampleKey]float64)
		for _, point := range points {
			id := strings.ToLower(point.Labels.HostID)
			if hosts[id] && point.Time > 0 && point.Value != nil && *point.Value >= 0 && *point.Value <= 100 {
				samples[i][sampleKey{id, point.Time}] = *point.Value
			}
		}
	}
	var newest int64
	for key := range samples[0] {
		if _, ok := samples[1][key]; ok && newest < key.time {
			newest = key.time
		}
	}
	if newest == 0 {
		return load, nil
	}
	var cpu, memory float64
	for _, host := range page.Items {
		key := sampleKey{strings.ToLower(host.Text("uuid")), newest}
		value, hasCPU := samples[0][key]
		metric, hasMemory := samples[1][key]
		if hasCPU && hasMemory {
			load.SampledHosts++
			cpu += value
			memory += metric
		}
	}
	cpu /= float64(load.SampledHosts)
	memory /= float64(load.SampledHosts)
	stamp := time.Unix(newest, 0).UTC()
	load.CPU, load.Memory, load.SampleTime = &cpu, &memory, &stamp
	return load, nil
}

func printUsageReport(w io.Writer, report usageReport) error {
	table := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	percent := func(value *float64) string {
		if value == nil {
			return "N/A"
		}
		return fmt.Sprintf("%.2f%%", *value)
	}
	if len(report.Capacity) > 0 {
		fmt.Fprintln(table, "CAPACITY\tUSED\tTOTAL\tAVAILABLE\tUSED %")
		for _, entry := range report.Capacity {
			format := func(value int64) string {
				if entry.Unit == "bytes" {
					return formatBytes(value)
				}
				return fmt.Sprintf("%d %s", value, entry.Unit)
			}
			fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\n", entry.Metric, format(entry.Used), format(entry.Total), format(entry.Available), percent(entry.Percent))
		}
	}
	if load := report.Load; load != nil {
		stamp := "N/A"
		if load.SampleTime != nil {
			stamp = load.SampleTime.Format(time.RFC3339)
		}
		fmt.Fprintln(table, "HOST LOAD\tCPU\tMEMORY\tSAMPLED/CONNECTED\tSAMPLE TIME")
		fmt.Fprintf(table, "Mean\t%s\t%s\t%d/%d\t%s\n", percent(load.CPU), percent(load.Memory), load.SampledHosts, load.ConnectedHosts, stamp)
	}
	return table.Flush()
}
