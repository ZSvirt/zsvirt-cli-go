package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestMonitorUsageCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const secondHost = "20000000000000000000000000000002"
	const (
		_ = iota
		emptyMetrics
		missingMetrics
	)
	var hosts, metrics, capacity atomic.Int32
	var metricResponse atomic.Int32
	var empty, invalid atomic.Bool
	serverNow := time.Now().UTC().Add(-8 * time.Hour).Truncate(time.Second)
	sampleTime := serverNow.Add(-30 * time.Second)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		q := r.URL.Query()
		if r.Method != http.MethodGet {
			t.Errorf("unexpected monitor request method: %s", r.Method)
		}
		switch r.URL.Path {
		case "/zstack/v1/hosts/capacities/cpu-memory":
			capacity.Add(1)
			if q.Get("all") != "true" {
				t.Error("compute capacity was not scoped to all authorized resources")
			}
			if invalid.Load() {
				fmt.Fprint(w, `{"totalCpu":64,"availableCpu":65,"totalMemory":0,"availableMemory":0}`)
				return
			}
			fmt.Fprint(w, `{"totalCpu":64,"availableCpu":16,"totalMemory":9007199254740993,"availableMemory":0}`)
		case "/zstack/v1/primary-storage/capacities":
			capacity.Add(1)
			if q.Get("all") != "true" {
				t.Error("storage capacity was not scoped to all authorized resources")
			}
			fmt.Fprint(w, `{"totalCapacity":0,"availableCapacity":0,"totalPhysicalCapacity":1024,"availablePhysicalCapacity":512}`)
		case "/zstack/v1/hosts":
			hosts.Add(1)
			if q.Get("q") != "status=Connected" {
				t.Error("load did not scope to connected hosts")
			}
			if empty.Load() {
				fmt.Fprint(w, `{"total":0,"inventories":[]}`)
				return
			}
			fmt.Fprintf(w, `{"total":2,"inventories":[{"uuid":%q,"status":"Connected"},{"uuid":%q,"status":"Connected"}]}`, hostID, secondHost)
		case "/zstack/v1/zwatch/metrics":
			metrics.Add(1)
			if q.Get("namespace") != "ZStack/Host" || q.Get("period") != "60" ||
				q.Get("offsetAheadOfCurrentTime") != "900" || q.Has("startTime") || q.Has("endTime") {
				t.Errorf("unexpected metric sampling parameters: %v", q)
			}
			switch metricResponse.Load() {
			case emptyMetrics:
				fmt.Fprint(w, `{"data":[]}`)
				return
			case missingMetrics:
				fmt.Fprint(w, `{}`)
				return
			}
			switch q.Get("metricName") {
			case "CPUAverageUsedUtilization":
				fmt.Fprintf(w, `{"data":[{"time":%d,"value":20,"labels":{"HostUuid":%q}},{"time":%d,"value":30,"labels":{"HostUuid":%q}},{"time":%d,"value":50,"labels":{"HostUuid":%q}}]}`,
					sampleTime.Unix()+1, hostID, sampleTime.Unix(), hostID, sampleTime.Unix(), secondHost)
			case "MemoryUsedInPercent":
				fmt.Fprintf(w, `{"data":[{"time":%d,"value":60,"labels":{"HostUuid":%q}},{"time":%d,"value":80,"labels":{"HostUuid":%q}}]}`,
					sampleTime.Unix(), hostID, sampleTime.Unix(), secondHost)
			default:
				t.Error("unexpected host metric")
				w.WriteHeader(http.StatusBadRequest)
			}
		default:
			t.Errorf("unexpected monitor path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "monitor", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "monitor", "-o", "json", "--error-format", "json", "monitor", "usage"}, args...)...)
	}
	run("--section", "unrecognized").diagnostic(t, 2, "invalid_arguments")
	loadOnly := run("--section", "load")
	loadOnly.check(t, 0)
	type loadReport struct {
		Load struct {
			ConnectedHosts, SampledHosts int
			CPUPercent, MemoryPercent    *float64
			SampleTime                   *time.Time
		}
	}
	var loadValue loadReport
	if err := json.Unmarshal([]byte(loadOnly.out), &loadValue); err != nil || capacity.Load() != 0 ||
		loadValue.Load.ConnectedHosts != 2 || loadValue.Load.SampledHosts != 2 ||
		loadValue.Load.SampleTime == nil || !loadValue.Load.SampleTime.Equal(sampleTime) || loadValue.Load.CPUPercent == nil ||
		loadValue.Load.MemoryPercent == nil || *loadValue.Load.CPUPercent != 40 || *loadValue.Load.MemoryPercent != 70 {
		t.Fatalf("load did not pair the newest common sample: %+v", loadOnly)
	}
	empty.Store(true)
	run("--section", "load").check(t, 0)
	if hosts.Load() != 2 || metrics.Load() != 2 {
		t.Fatal("an empty connected inventory should make no metric requests")
	}
	capacityOnly := run("--section", "capacity")
	capacityOnly.check(t, 0)
	var report struct {
		Capacity []struct {
			Total   int64
			Percent *float64
		}
	}
	if err := json.Unmarshal([]byte(capacityOnly.out), &report); err != nil || len(report.Capacity) != 4 ||
		report.Capacity[1].Total != 9007199254740993 || report.Capacity[2].Percent != nil || hosts.Load() != 2 {
		t.Fatalf("capacity lost units, null or integer precision: %+v", capacityOnly)
	}
	invalid.Store(true)
	run("--section", "capacity").diagnostic(t, 8, "api_failed")

	empty.Store(false)
	metricResponse.Store(emptyMetrics)
	noSamples := run("--section", "load")
	noSamples.check(t, 0)
	var emptyLoad loadReport
	if err := json.Unmarshal([]byte(noSamples.out), &emptyLoad); err != nil ||
		emptyLoad.Load.ConnectedHosts != 2 || emptyLoad.Load.SampledHosts != 0 ||
		emptyLoad.Load.SampleTime != nil || emptyLoad.Load.CPUPercent != nil || emptyLoad.Load.MemoryPercent != nil {
		t.Fatalf("empty metric arrays did not report zero samples: %+v", noSamples)
	}
	metricResponse.Store(missingMetrics)
	run("--section", "load").diagnostic(t, 8, "api_failed")
}
