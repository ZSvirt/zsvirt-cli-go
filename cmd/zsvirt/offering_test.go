package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestOfferingAndVolumeMetadataCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		api      = "/zstack/v1/"
		disk     = "92000000000000000000000000000001"
		compute  = "92000000000000000000000000000002"
		tag      = "92000000000000000000000000000003"
		volume   = "92000000000000000000000000000004"
		storage  = "92000000000000000000000000000005"
		vm       = "92000000000000000000000000000006"
		strategy = "LeastVmPreferredHostAllocatorStrategy"
	)
	type row map[string]any
	var mu sync.Mutex
	var diskRow, computeRow row
	volumeRow := row{"uuid": volume, "name": "before", "size": int64(6 << 30), "type": "Data",
		"primaryStorageUuid": storage, "vmInstanceUuid": vm}
	var relationshipChange string
	var writes, polls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		detail := func(value row) {
			if value == nil {
				_ = json.NewEncoder(w).Encode(row{"inventories": []row{}})
			} else {
				_ = json.NewEncoder(w).Encode(row{"inventory": value})
			}
		}
		params := func(key string) row {
			var body map[string]row
			decoder := json.NewDecoder(r.Body)
			decoder.UseNumber()
			if err := decoder.Decode(&body); err != nil || body[key] == nil {
				t.Errorf("invalid offering request envelope %s: %v", key, err)
			}
			return body[key]
		}
		if r.Method != http.MethodGet {
			writes++
		}
		switch r.Method + " " + r.URL.Path {
		case "GET " + api + "disk-offerings/" + disk:
			detail(diskRow)
		case "POST " + api + "disk-offerings":
			p := params("params")
			tags, _ := p["tagUuids"].([]any)
			if p["resourceUuid"] != disk || p["diskSize"] != json.Number("21474836480") || p["sortKey"] != json.Number("17") ||
				p["allocationStrategy"] != "DefaultPrimaryStorageAllocationStrategy" || p["name"] != "custom-disk" ||
				len(tags) != 1 || tags[0] != tag {
				t.Error("disk offering did not retain the YAML, exact size, tags and overrides")
			}
			diskRow = row{"uuid": disk, "name": p["name"], "diskSize": p["diskSize"], "allocatorStrategy": p["allocationStrategy"],
				"sortKey": p["sortKey"], "type": "zstack", "description": p["description"]}
			detail(diskRow)
		case "PUT " + api + "disk-offerings/" + disk + "/actions":
			p := params("updateDiskOffering")
			if p["description"] != "" {
				t.Error("disk offering update lost an explicit empty description")
			}
			diskRow["description"] = p["description"]
			detail(diskRow)
		case "GET " + api + "instance-offerings/" + compute:
			detail(computeRow)
		case "POST " + api + "instance-offerings":
			p := params("params")
			if p["resourceUuid"] != compute || p["cpuNum"] != json.Number("4") ||
				p["memorySize"] != json.Number("9007199254740993") || p["reservedMemorySize"] != json.Number("0") {
				t.Error("compute offering did not preserve exact size, zero and CPU")
			}
			computeRow = row{"uuid": compute, "name": p["name"], "cpuNum": p["cpuNum"], "memorySize": p["memorySize"],
				"reservedMemorySize": p["reservedMemorySize"], "type": "UserVm", "allocatorStrategy": "DefaultHostAllocatorStrategy"}
			w.Header().Set("Location", api+"api-jobs/example-offering")
			w.WriteHeader(http.StatusAccepted)
		case "GET " + api + "api-jobs/example-offering":
			polls++
			detail(computeRow)
		case "PUT " + api + "instance-offerings/" + compute + "/actions":
			p := params("updateInstanceOffering")
			if p["allocatorStrategy"] != strategy {
				t.Error("compute offering update lost its allocator")
			}
			computeRow["allocatorStrategy"] = p["allocatorStrategy"]
			detail(computeRow)
		case "GET " + api + "volumes/" + volume:
			detail(volumeRow)
		case "PUT " + api + "volumes/" + volume + "/actions":
			p := params("updateVolume")
			for _, field := range []string{"name", "description"} {
				if value, set := p[field]; set {
					volumeRow[field] = value
				}
			}
			switch relationshipChange {
			case "detach":
				delete(volumeRow, "vmInstanceUuid")
			case "attach":
				volumeRow["vmInstanceUuid"] = vm
			}
			detail(volumeRow)
		default:
			t.Errorf("unexpected offering request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "offerings", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "offerings", "-o", "json", "--error-format", "json"}, args...)...)
	}
	write := func(name, content string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	yaml := write("disk.yaml", fmt.Sprintf("kind: DiskOffering\napiVersion: v1\nmetadata:\n  name: initial-disk\n  uuid: %s\n  tags: [%s]\nspec:\n  diskSize: 20G\n  description: initial note\n  allocatorStrategy: DefaultPrimaryStorageAllocationStrategy\n  sortKey: 13\n", disk, tag))
	jsonFile := write("compute.json", fmt.Sprintf(`{"name":"exact-compute","resourceUuid":%q,"cpuNum":2,"memorySize":9007199254740993,"reservedMemorySize":"0"}`, compute))
	bad := write("multiple.yaml", "name: one\ndiskSize: 1G\n---\nname: two\n")
	run("create", "disk-offering", "--file", bad, "--yes").diagnostic(t, 2, "invalid_arguments")
	run("create", "instance-offering", "example", "--cpu", "1", "--memory", "1G", "--sort-key", "3", "--yes").diagnostic(t, 2, "invalid_arguments")
	run("create", "instance-offering", "example", "--cpu", "1", "--memory", "1G", "--reserved-memory", "2G", "--yes").diagnostic(t, 2, "invalid_arguments")
	run("create", "disk-offering", "example", "--size", "20G").diagnostic(t, 2, "invalid_arguments")
	run("create", "disk-offering", "custom-disk", "-f", yaml, "--sort-key", "17", "--dry-run").check(t, 0)
	run("create", "disk-offering", "custom-disk", "-f", yaml, "--sort-key", "17", "--yes").check(t, 0)
	run("create", "disk-offering", "custom-disk", "-f", yaml, "--sort-key", "17", "--yes").diagnostic(t, 5, "conflict")
	run("create", "instance-offering", "-f", jsonFile, "--cpu", "4", "--yes").check(t, 0)
	checkServiceTable(t, run("update", "instance-offering", compute, "--allocator-strategy", strategy, "--yes", "-o", "table", "--fields", "allocatorStrategy,memorySize,operationStatus"),
		"ALLOCATOR STRATEGY MEMORY SIZE OPERATION STATUS", strategy+" 9007199254740993 succeeded")
	run("update", "instance-offering", compute, "--allocator-strategy", strategy, "--yes").check(t, 0)
	checkServiceTable(t, run("update", "disk-offering", disk, "--description", "", "--yes", "-o", "table", "--fields", "description,diskSize,operationStatus"),
		"DESCRIPTION DISK SIZE OPERATION STATUS", "21474836480 succeeded")
	checkServiceTable(t, run("update", "volume", volume, "--name", "renamed", "--dry-run", "-o", "table", "--fields", "name,vmInstanceUuid,primaryStorageUuid,operationStatus"),
		"NAME VM INSTANCE UUID PRIMARY STORAGE UUID OPERATION STATUS", "renamed "+vm+" "+storage+" skipped")
	changed := run("update", "volume", volume, "--name", "renamed", "--yes")
	changed.check(t, 0)
	if !strings.Contains(changed.out, vm) || !strings.Contains(changed.out, storage) {
		t.Fatal("successful volume update omitted its placement readback")
	}
	mu.Lock()
	relationshipChange = "detach"
	mu.Unlock()
	unknown := run("update", "volume", volume, "--name", "changed-but-detached", "--yes")
	unknown.check(t, 5)
	if !strings.Contains(unknown.out, `"outcome": "unknown"`) {
		t.Fatal("a concurrent detach was not surfaced")
	}
	mu.Lock()
	relationshipChange = "attach"
	mu.Unlock()
	unknown = run("update", "volume", volume, "--description", "changed-but-attached", "--yes")
	unknown.check(t, 5)
	if !strings.Contains(unknown.out, `"outcome": "unknown"`) || !strings.Contains(unknown.err, `"phase":"resource"`) {
		t.Fatal("a concurrent attach from an initially detached volume was not surfaced")
	}
	mu.Lock()
	defer mu.Unlock()
	if volumeRow["name"] != "changed-but-detached" {
		t.Fatal("a description-only update overwrote the volume name")
	}
	if writes != 7 || polls != 1 {
		t.Fatalf("unexpected writes or polls: %d, %d", writes, polls)
	}
}
