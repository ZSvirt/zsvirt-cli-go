package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPowerShellInventoryCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	run := testCLI(t, dir)
	var starts, logouts atomic.Int32
	diskID := "90000000000000000000000000000001"
	clusterID := "90000000000000000000000000000002"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		conditions := r.URL.Query()["q"]
		vm := map[string]any{"uuid": firstVM, "name": "integration-vm", "memorySize": int64(2147483648), "cpuNum": 2, "state": "Stopped"}
		if starts.Load() > 0 {
			vm["state"] = "Running"
		}
		list := func(row map[string]any) {
			_ = json.NewEncoder(w).Encode(map[string]any{"inventories": []map[string]any{row}, "total": 1})
		}
		path := r.URL.Path
		switch {
		case r.Method == http.MethodPut && path == "/zstack/v1/accounts/login":
			fmt.Fprint(w, `{"inventory":{"uuid":"synthetic-session"}}`)
		case r.Method == http.MethodDelete && path == "/zstack/v1/accounts/sessions/synthetic-session":
			logouts.Add(1)
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPut && path == "/zstack/v1/vm-instances/"+firstVM+"/actions":
			starts.Add(1)
			vm["state"] = "Running"
			_ = json.NewEncoder(w).Encode(map[string]any{"inventory": vm})
		case r.Method != http.MethodGet:
			t.Errorf("unexpected synthetic write %s %s", r.Method, path)
			w.WriteHeader(http.StatusBadRequest)
		case path == "/zstack/v1/vm-instances" || path == "/zstack/v1/vm-instances/"+firstVM:
			list(vm)
		case path == "/zstack/v1/volumes":
			if !slices.Contains(conditions, "vmInstanceUuid="+firstVM) {
				t.Error("disk inventory did not scope to the requested VM")
			}
			vmID := firstVM
			if slices.Contains(conditions, "uuid="+thirdVM) {
				vmID = secondVM
			}
			list(map[string]any{"uuid": diskID, "vmInstanceUuid": vmID, "name": "root", "size": int64(8589934592), "actualSize": 0})
		case path == "/zstack/v1/clusters":
			list(map[string]any{"uuid": clusterID, "name": "cluster", "state": "Enabled"})
		case path == "/zstack/v1/hosts":
			if !slices.Contains(conditions, "clusterUuid="+clusterID) {
				t.Error("host inventory did not scope to the cluster")
			}
			list(map[string]any{"uuid": hostID, "clusterUuid": clusterID, "name": "host", "status": "Connected"})
		case path == "/zstack/v1/vm-instances/nics" || path == "/zstack/v1/vm-instances/nics/"+nicA:
			if path == "/zstack/v1/vm-instances/nics" && !slices.Contains(conditions, "vmInstanceUuid="+firstVM) {
				t.Error("NIC inventory did not scope to the VM")
			}
			list(map[string]any{"uuid": nicA, "vmInstanceUuid": firstVM, "l3NetworkUuid": groupB})
		case path == "/zstack/v1/l3-networks/port-group/"+groupB:
			list(map[string]any{"uuid": groupB, "name": "integration-network", "l2NetworkUuid": l2B, "vSwitchUuid": switchB})
		case path == "/zstack/v1/l2-networks/virtual-switch/"+switchB:
			list(map[string]any{"uuid": switchB, "name": "integration-switch"})
		default:
			t.Errorf("unexpected synthetic path %s", path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	t.Run("cluster and disk query prerequisites", func(t *testing.T) {
		run("synthetic-key", "login", server.URL, "--ak", "synthetic-access-key", "--access-key-secret-stdin").check(t, 0)
		clusters := run("", "-o", "json", "get", "clusters", "--all-pages")
		clusters.check(t, 0)
		if !strings.Contains(clusters.out, clusterID) {
			t.Fatalf("cluster was not projected: %s", clusters.out)
		}
		volumes := run("", "-o", "json", "get", "volumes", "--vm", firstVM, "--fields", "uuid,sizeBytes,actualSizeBytes")
		volumes.check(t, 0)
		if !strings.Contains(volumes.out, `"sizeBytes": 8589934592`) || !strings.Contains(volumes.out, `"actualSizeBytes": 0`) {
			t.Fatalf("disk capacity was not preserved: %s", volumes.out)
		}
		run("", "-o", "json", "--error-format", "json", "get", "disks", "--vm", firstVM, "-q", "uuid="+thirdVM).diagnostic(t, 8, "api_failed")
	})
	t.Run("PowerShell through the real CLI and SDK", func(t *testing.T) {
		pwsh := os.Getenv("ZSVIRT_TEST_PWSH")
		if pwsh == "" {
			if runtime.GOOS == "windows" && os.Getenv("ZSVIRT_REQUIRE_MANAGEMENT_CONTRACTS") == "1" {
				t.Fatal("Windows release verification requires ZSVIRT_TEST_PWSH")
			}
			t.Skip("set ZSVIRT_TEST_PWSH to the PowerShell executable for source integration")
		}
		binary := filepath.Join(dir, "zsvirt")
		if runtime.GOOS == "windows" {
			binary += ".exe"
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, pwsh, "-NoLogo", "-NoProfile", "-File", "../../powershell/tests/RealCli.ps1", "-Endpoint", server.URL)
		cmd.Env = append(os.Environ(), "ZSVIRT_CLI_PATH="+binary)
		data, err := cmd.CombinedOutput()
		if err != nil || !bytes.Contains(data, []byte("What if:")) {
			t.Fatalf("PowerShell integration failed: %v %s", err, data)
		}
		if starts.Load() != 1 || logouts.Load() != 1 {
			t.Fatalf("expected one VM start and one session revocation, got %d and %d", starts.Load(), logouts.Load())
		}
	})
}
