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
	var actions, logouts, detailedVMReads, detailNetworkReads atomic.Int32
	var stopCalls, lateRestartReads atomic.Int32
	var restartReadbackPending atomic.Bool
	var currentState atomic.Value
	currentState.Store("Stopped")
	diskID := "90000000000000000000000000000001"
	clusterID := "90000000000000000000000000000002"
	imageID := "90000000000000000000000000000003"
	offeringID := "90000000000000000000000000000004"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		conditions := r.URL.Query()["q"]
		vm := map[string]any{"uuid": firstVM, "name": "integration-vm", "memorySize": int64(2147483648), "cpuNum": 2, "state": currentState.Load()}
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
			var body map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body) != 1 {
				t.Error("invalid synthetic VM action body")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			actions.Add(1)
			var nextState string
			for action := range body {
				switch action {
				case "startVmInstance", "resumeVmInstance", "rebootVmInstance":
					nextState = "Running"
					if action == "rebootVmInstance" {
						restartReadbackPending.Store(true)
					}
				case "pauseVmInstance":
					nextState = "Paused"
				case "stopVmInstance":
					var stop struct {
						StopHA string `json:"stopHA"`
					}
					want := "false"
					if stopCalls.Add(1) == 2 {
						want = "true"
					}
					if err := json.Unmarshal(body[action], &stop); err != nil || stop.StopHA != want {
						t.Errorf("stop request did not preserve the explicit stopHA=%s", want)
					}
					nextState = "Stopped"
				default:
					t.Errorf("unexpected synthetic VM action %s", action)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
			}
			currentState.Store(nextState)
			vm["state"] = nextState
			_ = json.NewEncoder(w).Encode(map[string]any{"inventory": vm})
		case r.Method != http.MethodGet:
			t.Errorf("unexpected synthetic write %s %s", r.Method, path)
			w.WriteHeader(http.StatusBadRequest)
		case path == "/zstack/v1/vm-instances/"+firstVM:
			detailedVMReads.Add(1)
			if restartReadbackPending.Swap(false) {
				lateRestartReads.Add(1)
				vm["state"] = "Starting"
			}
			vm["description"] = "integration fixture"
			vm["hostUuid"], vm["imageUuid"], vm["instanceOfferingUuid"] = hostID, imageID, offeringID
			vm["vmNics"] = []map[string]any{{"l3NetworkUuid": groupB}, {"l3NetworkUuid": groupA}, {"l3NetworkUuid": groupB}}
			list(vm)
		case path == "/zstack/v1/vm-instances/"+secondVM:
			list(vm)
		case path == "/zstack/v1/vm-instances/"+thirdVM:
			fmt.Fprint(w, `{"inventories":[]}`)
		case path == "/zstack/v1/vm-instances":
			list(vm)
		case path == "/zstack/v1/hosts/"+hostID:
			list(map[string]any{"uuid": hostID, "name": "integration-host"})
		case path == "/zstack/v1/images/"+imageID:
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"error":{"details":"synthetic hidden response"}}`)
		case path == "/zstack/v1/instance-offerings/"+offeringID:
			list(map[string]any{"uuid": offeringID, "name": "integration-offering"})
		case path == "/zstack/v1/l3-networks/"+groupA || path == "/zstack/v1/l3-networks/"+groupB:
			detailNetworkReads.Add(1)
			list(map[string]any{"uuid": strings.TrimPrefix(path, "/zstack/v1/l3-networks/"), "name": "integration-network"})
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
		runPowerShellIntegration(t, dir, "RealCli.ps1", "-Endpoint", server.URL, "-LifecycleOptions")
		if actions.Load() != 7 || stopCalls.Load() != 2 || lateRestartReads.Load() != 1 || logouts.Load() != 1 || currentState.Load() != "Stopped" {
			t.Fatalf("unexpected VM lifecycle or session cleanup: writes=%d logouts=%d state=%v", actions.Load(), logouts.Load(), currentState.Load())
		}
		if detailedVMReads.Load() == 0 || detailNetworkReads.Load() != 2 {
			t.Fatalf("VM details did not reuse one read per distinct network: VM reads=%d network reads=%d", detailedVMReads.Load(), detailNetworkReads.Load())
		}
	})
}

func runPowerShellIntegration(t *testing.T, buildDir, script string, args ...string) {
	t.Helper()
	if data := runPowerShellScript(t, buildDir, script, args...); !bytes.Contains(data, []byte("What if:")) {
		t.Fatalf("PowerShell integration did not report a preview: %s", data)
	}
}

func runPowerShellScript(t *testing.T, buildDir, script string, args ...string) []byte {
	t.Helper()
	pwsh := os.Getenv("ZSVIRT_TEST_PWSH")
	if pwsh == "" {
		if runtime.GOOS == "windows" && os.Getenv("ZSVIRT_REQUIRE_MANAGEMENT_CONTRACTS") == "1" {
			t.Fatal("Windows release verification requires ZSVIRT_TEST_PWSH")
		}
		t.Skip("set ZSVIRT_TEST_PWSH to the PowerShell executable for source integration")
	}
	binary := filepath.Join(buildDir, "zsvirt")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	params := append([]string{"-NoLogo", "-NoProfile", "-File", filepath.Join("../../powershell/tests", script)}, args...)
	cmd := exec.CommandContext(ctx, pwsh, params...)
	cmd.Env = append(os.Environ(), "ZSVIRT_CLI_PATH="+binary)
	data, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("PowerShell integration failed: %v %s", err, data)
	}
	return data
}
