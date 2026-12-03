package management

import (
	"context"

	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type Capacity struct {
	Metric    string   `json:"metric" yaml:"metric"`
	Unit      string   `json:"unit" yaml:"unit"`
	Total     int64    `json:"total" yaml:"total"`
	Available int64    `json:"available" yaml:"available"`
	Used      int64    `json:"used" yaml:"used"`
	Percent   *float64 `json:"percent" yaml:"percent"`
}

func (c *InventoryClient) Capacity(ctx context.Context) ([]Capacity, error) {
	all := struct {
		All bool `json:"all"`
	}{true}
	var compute struct {
		TotalCpu, AvailableCpu, TotalMemory, AvailableMemory *int64
	}
	var storage struct {
		TotalCapacity, AvailableCapacity, TotalPhysicalCapacity, AvailablePhysicalCapacity *int64
	}
	if err := c.sdk.GetWithRespKey(ctx, "v1/hosts/capacities/cpu-memory", "", "", &all, &compute); err != nil {
		return nil, apiError(ctx, err)
	}
	if err := c.sdk.GetWithRespKey(ctx, "v1/primary-storage/capacities", "", "", &all, &storage); err != nil {
		return nil, apiError(ctx, err)
	}
	rows := make([]Capacity, 0, 4)
	for _, counters := range []struct {
		metric, unit     string
		total, available *int64
	}{
		{"cpu", "vCPU", compute.TotalCpu, compute.AvailableCpu},
		{"memory", "bytes", compute.TotalMemory, compute.AvailableMemory},
		{"primaryStorageLogical", "bytes", storage.TotalCapacity, storage.AvailableCapacity},
		{"primaryStoragePhysical", "bytes", storage.TotalPhysicalCapacity, storage.AvailablePhysicalCapacity},
	} {
		if counters.total == nil || counters.available == nil || *counters.available < 0 || *counters.available > *counters.total {
			return nil, output.Failure(output.API, "Invalid allocation capacity counters for "+counters.metric+".")
		}
		row := Capacity{Metric: counters.metric, Unit: counters.unit, Total: *counters.total, Available: *counters.available}
		row.Used = row.Total - row.Available
		if row.Total > 0 {
			percent := 100 * float64(row.Used) / float64(row.Total)
			row.Percent = &percent
		}
		rows = append(rows, row)
	}
	return rows, nil
}

type HostMetricPoint struct {
	Time   int64    `json:"time"`
	Value  *float64 `json:"value"`
	Labels struct {
		HostID string `json:"HostUuid"`
	} `json:"labels"`
}

func (c *InventoryClient) HostMetric(ctx context.Context, metric string) ([]HostMetricPoint, error) {
	filter := struct {
		Namespace                string `json:"namespace"`
		Metric                   string `json:"metricName"`
		OffsetAheadOfCurrentTime int    `json:"offsetAheadOfCurrentTime"`
		Period                   int    `json:"period"`
	}{"ZStack/Host", metric, 15 * 60, 60}
	var response struct {
		// The SDK leaves a slice nil for an empty array. The pointer preserves field presence.
		Data *[]HostMetricPoint `json:"data"`
	}
	if err := c.sdk.GetWithRespKey(ctx, "v1/zwatch/metrics", "", "", &filter, &response); err != nil {
		return nil, apiError(ctx, err)
	}
	if response.Data == nil {
		return nil, output.Failure(output.API, "The host metric response omitted its data array.")
	}
	return *response.Data, nil
}
