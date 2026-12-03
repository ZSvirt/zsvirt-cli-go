package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestNativePortGroupActionsCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		instances = "/zstack/v1/vm-instances/"
		groups    = "/zstack/v1/l3-networks/port-group/"
		switches  = "/zstack/v1/l2-networks/virtual-switch/"
		nics      = "/zstack/v1/vm-instances/nics"
		job       = "/zstack/v1/api-jobs/synthetic-attach"
		staticIP  = "2001:db8::11"
		driver    = "virtio"
		mac       = "02:00:00:00:00:0a"
		zone      = "42000000000000000000000000000001"
	)
	var attached, denySwitch, expectOptions, duplicateNIC atomic.Bool
	var requests, writes, jobs atomic.Int32
	var readbackFault atomic.Int32
	adapter := func(id string) string {
		ipParent, reportedDriver, reportedMAC := groupA, driver, strings.ToUpper(mac)
		switch readbackFault.Load() {
		case 1:
			ipParent = groupB
		case 2:
			reportedDriver = "e1000"
		case 3:
			reportedMAC = "02:00:00:00:00:0b"
		}
		return fmt.Sprintf(`{"uuid":%q,"vmInstanceUuid":%q,"l3NetworkUuid":%q,"ip":"192.0.2.11","mac":%q,"driverType":%q,"usedIps":[{"ip":"2001:DB8:0:0::11","l3NetworkUuid":%q,"vmNicUuid":%q}]}`,
			id, firstVM, groupA, reportedMAC, reportedDriver, ipParent, id)
	}
	group := fmt.Sprintf(`{"uuid":%q,"name":"example-port-group","type":"portGroup","zoneUuid":%q,"vSwitchUuid":%q,"l2NetworkUuid":%q,"vlanId":0}`, groupA, zone, switchA, l2A)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == strings.TrimSuffix(instances, "/"):
			id := firstVM
			if r.URL.Query().Get("q") == "uuid="+secondVM {
				id = secondVM
			}
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"name":"example-vm","state":"Stopped"}],"total":1}`, id)
		case r.Method == http.MethodGet && (r.URL.Path == instances+firstVM || r.URL.Path == instances+secondVM):
			id := strings.TrimPrefix(r.URL.Path, instances)
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"state":"Stopped"}]}`, id)
		case r.Method == http.MethodGet && (r.URL.Path == groups+groupA || r.URL.Path == "/zstack/v1/l3-networks/"+groupA):
			fmt.Fprintf(w, `{"inventories":[%s]}`, group)
		case r.Method == http.MethodGet && (r.URL.Path == strings.TrimSuffix(groups, "/") || r.URL.Path == "/zstack/v1/l3-networks"):
			switch r.URL.Query().Get("q") {
			case "uuid=" + groupA, "name=example-port-group":
				fmt.Fprintf(w, `{"inventories":[%s],"total":1}`, group)
			case "name=shared":
				fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"name":"shared"},{"uuid":%q,"name":"shared"}],"total":2}`, groupA, groupB)
			case "name=ordinary-l3":
				fmt.Fprint(w, `{"inventories":[],"total":0}`)
			default:
				t.Error("expected an exact port group search")
				w.WriteHeader(http.StatusBadRequest)
			}
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/l2-networks/port-group/"+l2A:
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"type":"portGroup","vSwitchUuid":%q,"vlanId":0}]}`, l2A, switchA)
		case r.Method == http.MethodGet && (r.URL.Path == switches+switchA || r.URL.Path == switches+switchB):
			if denySwitch.Load() {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q}]}`, strings.TrimPrefix(r.URL.Path, switches))
		case r.Method == http.MethodGet && r.URL.Path == nics:
			q := r.URL.Query()["q"]
			if slices.Contains(q, "vmInstanceUuid="+secondVM) && slices.Contains(q, "uuid="+nicA) {
				fmt.Fprint(w, `{"inventories":[],"total":0}`)
				return
			}
			if !slices.Contains(q, "vmInstanceUuid="+firstVM) ||
				!slices.Contains(q, "l3NetworkUuid="+groupA) && !slices.Contains(q, "uuid="+nicA) {
				t.Errorf("NIC readback did not select both identities: %v", q)
			}
			if attached.Load() && duplicateNIC.Load() {
				fmt.Fprintf(w, `{"inventories":[%s,%s],"total":2}`, adapter(nicA), adapter(nicUnbound))
			} else if attached.Load() {
				fmt.Fprintf(w, `{"inventories":[%s],"total":1}`, adapter(nicA))
			} else {
				fmt.Fprint(w, `{"inventories":[],"total":0}`)
			}
		case r.Method == http.MethodGet && r.URL.Path == nics+"/"+nicA:
			if attached.Load() {
				fmt.Fprintf(w, `{"inventories":[%s]}`, adapter(nicA))
			} else {
				fmt.Fprint(w, `{"inventories":[]}`)
			}
		case r.Method == http.MethodPost && r.URL.Path == instances+firstVM+"/l3-networks/"+groupA:
			writes.Add(1)
			var request struct {
				Params map[string]string `json:"params"`
			}
			err := json.NewDecoder(r.Body).Decode(&request)
			if err != nil {
				t.Errorf("invalid SDK attachment request: %v", err)
			} else if expectOptions.Load() {
				var spec map[string]string
				if err := json.Unmarshal([]byte(request.Params["vmNicParams"]), &spec); err != nil ||
					len(request.Params) != 3 || len(spec) != 2 || spec["l3NetworkUuid"] != groupA || spec["mac"] != mac ||
					request.Params["staticIp"] != staticIP || request.Params["driverType"] != driver {
					t.Errorf("attachment did not send the expected settings: %+v", request.Params)
				}
			} else if len(request.Params) != 0 {
				t.Errorf("attachment without options populated params: %+v", request.Params)
			}
			w.Header().Set("Location", job)
			w.WriteHeader(http.StatusAccepted)
		case r.Method == http.MethodGet && r.URL.Path == job:
			jobs.Add(1)
			attached.Store(true)
			fmt.Fprintf(w, `{"inventory":{"uuid":%q}}`, firstVM)
		case r.Method == http.MethodDelete && r.URL.Path == nics+"/"+nicA:
			if !attached.Load() || r.URL.Query().Get("deleteMode") != "Permissive" {
				t.Error("detach did not use the expected NIC and policy")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			writes.Add(1)
			attached.Store(false)
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-key", "login", server.URL, "--context-name", "network", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)

	run := func(action, vm, parent string, args ...string) result {
		return binary("", append([]string{"--context", "network", "-o", "json", "--error-format", "json",
			"instance", action, vm, "--port-group", groupA, "--vswitch", parent}, args...)...)
	}
	before := requests.Load()
	run("attach-port-group", firstVM, switchA, "--dry-run", "--fields", "vmUuid").diagnostic(t, 2, "invalid_arguments")
	run("detach-port-group", firstVM, switchA, "--nic", nicA, "--yes", "-o", "table", "--fields", "unknown").diagnostic(t, 2, "invalid_arguments")
	if requests.Load() != before {
		t.Fatal("invalid table selection reached the management API")
	}
	checkTable := func(got result, header, values string) {
		t.Helper()
		got.check(t, 0)
		lines := strings.Split(strings.TrimSpace(got.out), "\n")
		if len(lines) != 2 || strings.Join(strings.Fields(lines[0]), " ") != header || strings.Join(strings.Fields(lines[1]), " ") != values {
			t.Fatalf("unexpected NIC selection: %q", got.out)
		}
	}
	run("attach-port-group", firstVM, switchA).diagnostic(t, 2, "invalid_arguments")
	run("attach-port-group", firstVM, switchA, "--uuid-only").diagnostic(t, 2, "invalid_arguments")
	run("attach-port-group", firstVM, switchA, "--uuid-only", "--dry-run", "-o", "yaml").diagnostic(t, 2, "invalid_arguments")
	run("attach-port-group", "vm-name", switchA, "--uuid-only", "--yes").diagnostic(t, 2, "invalid_arguments")
	run("attach-port-group", firstVM, switchB, "--yes").diagnostic(t, 5, "conflict")
	denySwitch.Store(true)
	run("attach-port-group", firstVM, switchA, "--yes").diagnostic(t, 3, "authentication_failed")
	denySwitch.Store(false)
	run("attach-port-group", firstVM, switchA, "--dry-run").check(t, 0)
	for _, option := range [][2]string{
		{"--static-ip", "192.0.2.11/24"}, {"--static-ip", "2001:db8::11%eth0"},
		{"--driver-type", ""}, {"--mac", "03:00:00:00:00:0a"},
	} {
		run("attach-port-group", firstVM, switchA, "--yes", option[0], option[1]).diagnostic(t, 2, "invalid_arguments")
	}
	adapterOptions := []string{"--static-ip", "2001:0DB8::11", "--driver-type", driver, "--mac", "02-00-00-00-00-0A"}
	checkTable(run("attach-port-group", firstVM, switchA, append(slices.Clone(adapterOptions), "--dry-run", "-o", "table", "--fields", "requestedStaticIp,l2NetworkUuid,vmUuid,operationStatus")...),
		"REQUESTED STATIC IP L2 NETWORK UUID VM UUID OPERATION STATUS", staticIP+" "+l2A+" "+firstVM+" skipped")
	preview := run("attach-port-group", firstVM, switchA, append(slices.Clone(adapterOptions), "--dry-run")...)
	preview.check(t, 0)
	for _, field := range []string{`"requested"`, `"status": "skipped"`, staticIP, mac, driver} {
		if !strings.Contains(preview.out, field) {
			t.Fatalf("preview omitted %s: %s", field, preview.out)
		}
	}
	if writes.Load() != 0 || jobs.Load() != 0 {
		t.Fatal("preview or invalid target caused a write")
	}
	checkExact := func(got result, operation, target, uuid, status string) {
		t.Helper()
		got.check(t, 0)
		want := map[string]string{"operation": operation, "targetUuid": target, "status": status}
		if uuid != "" {
			want["uuid"] = uuid
		}
		var actual map[string]string
		if err := json.Unmarshal([]byte(got.out), &actual); err != nil || !maps.Equal(actual, want) {
			t.Fatalf("exact device result = %s, want %v (%v)", got.out, want, err)
		}
	}
	checkExact(run("attach-port-group", firstVM, switchA, "--uuid-only", "--dry-run"),
		"attach-nic", firstVM, "", "skipped")
	if writes.Load() != 0 || jobs.Load() != 0 {
		t.Fatal("exact attach preview caused a write")
	}
	checkExact(run("attach-port-group", firstVM, switchA, "--uuid-only", "--yes"),
		"attach-nic", firstVM, nicA, "succeeded")
	run("detach-port-group", secondVM, switchA, "--nic", nicA, "--uuid-only", "--yes").diagnostic(t, 5, "conflict")
	checkExact(run("detach-port-group", firstVM, switchA, "--nic", nicA, "--uuid-only", "--dry-run"),
		"detach-nic", nicA, "", "skipped")
	if writes.Load() != 1 || jobs.Load() != 1 || !attached.Load() {
		t.Fatal("exact detach preview or foreign VM altered the new binding")
	}
	checkExact(run("detach-port-group", firstVM, switchA, "--nic", nicA, "--uuid-only", "--yes"),
		"detach-nic", nicA, nicA, "succeeded")
	if writes.Load() != 2 || jobs.Load() != 1 || attached.Load() {
		t.Fatal("exact attach and detach did not each submit once and verify the binding")
	}
	connected := run("attach-port-group", firstVM, switchA, "--yes")
	connected.check(t, 0)
	for _, value := range []string{nicA, switchA, groupA, l2A, `"status": "resolved"`, `"status": "succeeded"`} {
		if !strings.Contains(connected.out, value) {
			t.Fatalf("attachment omitted %s: %s", value, connected.out)
		}
	}
	run("attach-port-group", firstVM, switchA, "--yes").diagnostic(t, 5, "conflict")
	run("detach-port-group", secondVM, switchA, "--nic", nicA, "--yes").diagnostic(t, 5, "conflict")
	run("detach-port-group", firstVM, switchB, "--nic", nicA, "--yes").diagnostic(t, 5, "conflict")
	checkTable(run("detach-port-group", firstVM, switchA, "--nic", nicA, "--dry-run", "-o", "table", "--fields", "bindingStatus,nicUuid,operationStatus"),
		"BINDING STATUS NIC UUID OPERATION STATUS", "resolved "+nicA+" skipped")
	checkTable(run("detach-port-group", firstVM, switchA, "--nic", nicA, "--yes", "-o", "table", "--fields", "nicUuid,l2NetworkUuid,operationStatus"),
		"NIC UUID L2 NETWORK UUID OPERATION STATUS", nicA+" "+l2A+" succeeded")
	run("detach-port-group", firstVM, switchA, "--nic", nicA, "--yes").diagnostic(t, 4, "not_found")
	if writes.Load() != 4 || jobs.Load() != 2 || attached.Load() {
		t.Fatalf("unexpected attach/detach result: writes=%d jobs=%d attached=%t", writes.Load(), jobs.Load(), attached.Load())
	}
	t.Run("L3 compatibility selectors and exact receipts", func(t *testing.T) {
		legacy := func(action, vm string, args ...string) result {
			return binary("", append([]string{"--context", "network", "-o", "json", "--error-format", "json", "instance", action, vm}, args...)...)
		}
		before, beforeJobs := writes.Load(), jobs.Load()
		legacy("attach-l3", "example-vm", "--l3-network", "shared", "--yes").diagnostic(t, 5, "conflict")
		legacy("attach-l3", "example-vm", "--l3-network", "ordinary-l3", "--yes").diagnostic(t, 4, "not_found")
		legacy("attach-l3", "example-vm", "--l3-network", "example-port-group", "--vswitch", switchB, "--yes").diagnostic(t, 5, "conflict")
		legacy("attach-l3", firstVM, "--l3-network", groupA, "--port-group", groupA, "--yes").diagnostic(t, 2, "invalid_arguments")
		legacy("attach-l3", "example-vm", "--l3-network", groupA, "--uuid-only", "--yes").diagnostic(t, 2, "invalid_arguments")
		legacy("detach-l3", firstVM, "--l3-network", groupA, "--uuid-only", "--yes").diagnostic(t, 2, "invalid_arguments")
		checkExact(legacy("attach-l3", firstVM, "--l3-network", groupA, "--uuid-only", "--dry-run"), "attach-nic", firstVM, "", "skipped")
		if writes.Load() != before || jobs.Load() != beforeJobs {
			t.Fatal("L3 preview or rejected selector sent a mutation")
		}
		applied := legacy("attach-l3", "example-vm", "--l3-network", "example-port-group", "--yes")
		applied.check(t, 0)
		if !strings.Contains(applied.out, nicA) || !strings.Contains(applied.out, l2A) || !strings.Contains(applied.out, `"status": "succeeded"`) {
			t.Fatalf("attachment didn't read back the verified binding: %s", applied.out)
		}
		duplicateNIC.Store(true)
		legacy("detach-l3", "example-vm", "--l3-network", "example-port-group", "--yes").diagnostic(t, 5, "conflict")
		duplicateNIC.Store(false)
		legacy("detach-l3", secondVM, "--nic", nicA, "--uuid-only", "--yes").diagnostic(t, 5, "conflict")
		checkExact(legacy("detach-l3", firstVM, "--nic", nicA, "--uuid-only", "--dry-run"), "detach-nic", nicA, "", "skipped")
		checked := legacy("detach-l3", "example-vm", "--l3-network", "example-port-group", "--yes")
		checked.check(t, 0)
		if !strings.Contains(checked.out, nicA) || !strings.Contains(checked.out, `"status": "succeeded"`) ||
			writes.Load() != before+2 || jobs.Load() != beforeJobs+1 || attached.Load() {
			t.Fatalf("L3 attachment or detachment did not verify: %s", checked.out)
		}
	})
	expectOptions.Store(true)
	for i, field := range []string{"static IP on another port group", "driver", "MAC"} {
		t.Run("unconfirmed "+field, func(t *testing.T) {
			readbackFault.Store(int32(i + 1))
			before, beforeJobs := writes.Load(), jobs.Load()
			changed := run("attach-port-group", firstVM, switchA, append(slices.Clone(adapterOptions), "--yes", "--uuid-only")...)
			changed.check(t, 5)
			var diagnostic struct {
				Error struct{ Code, Phase string }
			}
			if err := json.Unmarshal([]byte(changed.err), &diagnostic); err != nil ||
				diagnostic.Error.Code != "conflict" || diagnostic.Error.Phase != "resource" ||
				!strings.Contains(changed.out, `"outcome": "unknown"`) ||
				!strings.Contains(changed.out, nicA) || writes.Load() != before+1 || jobs.Load() != beforeJobs+1 {
				t.Fatalf("expected one submission and its unconfirmed NIC identity: %+v", changed)
			}
			run("detach-port-group", firstVM, switchA, "--nic", nicA, "--yes").check(t, 0)
		})
	}
	readbackFault.Store(0)
	t.Run("PowerShell NIC pipeline with the CLI and SDK", func(t *testing.T) {
		before, beforeJobs := writes.Load(), jobs.Load()
		runPowerShellIntegration(t, dir, "RealNetwork.ps1", "-Endpoint", server.URL,
			"-VmId", firstVM, "-NicId", nicA, "-PortGroupId", groupA, "-VSwitchId", switchA, "-OtherVmId", secondVM)
		if writes.Load() != before+2 || jobs.Load() != beforeJobs+1 || attached.Load() {
			t.Fatalf("unexpected PowerShell attach/detach result: writes=%d jobs=%d attached=%t", writes.Load(), jobs.Load(), attached.Load())
		}
	})
}

const (
	switchA    = "40000000000000000000000000000001"
	switchB    = "40000000000000000000000000000002"
	groupA     = "50000000000000000000000000000001"
	groupB     = "50000000000000000000000000000002"
	l2A        = "60000000000000000000000000000001"
	l2B        = "60000000000000000000000000000002"
	nicA       = "70000000000000000000000000000001"
	nicUnbound = "70000000000000000000000000000002"
	nicLegacy  = "70000000000000000000000000000003"
	legacyL3   = "80000000000000000000000000000001"
)

func TestNetworkIdentityCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	run := func(args ...string) result {
		return binary("", append([]string{"-o", "json", "--error-format", "json"}, args...)...)
	}
	var mu sync.Mutex
	mode := ""
	var paths []string
	reset := func(value string) {
		mu.Lock()
		defer mu.Unlock()
		mode, paths = value, nil
	}
	routeSnapshot := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(paths)
	}

	const (
		sw   = "/zstack/v1/l2-networks/virtual-switch"
		pg   = "/zstack/v1/l3-networks/port-group"
		nics = "/zstack/v1/vm-instances/nics"
		l3   = "/zstack/v1/l3-networks"
	)
	a := fmt.Sprintf(`{"uuid":%q,"name":"shared","type":"portGroup","vSwitchUuid":%q,"l2NetworkUuid":%q,"vlanId":0}`, groupA, switchA, l2A)
	b := fmt.Sprintf(`{"uuid":%q,"name":"shared","type":"portGroup","vSwitchUuid":%q,"l2NetworkUuid":%q,"vlanId":7}`, groupB, switchB, l2B)
	adapter := fmt.Sprintf(`{"uuid":%q,"vmInstanceUuid":%q,"l3NetworkUuid":%q,"deviceId":0,"usedIps":[{"ip":"192.0.2.11"},{"ip":"2001:db8::11"}]}`, nicA, firstVM, groupB)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		chosen := mode
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		if r.Method != http.MethodGet {
			t.Errorf("read-only command sent %s to %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case sw:
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"name":"switch-a"},{"uuid":%q,"name":"switch-b"}]}`, switchA, switchB)
		case pg:
			var rows []string
			query := r.URL.Query()["q"]
			switch {
			case chosen == "wrong_parent":
				rows = []string{b}
			case slices.Contains(query, "vSwitchUuid="+switchA):
				rows = []string{a}
			case slices.Contains(query, "vSwitchUuid="+switchB):
				rows = []string{b}
			default:
				rows = []string{a, b}
			}
			fmt.Fprintf(w, `{"inventories":[%s],"total":%d}`, strings.Join(rows, ","), len(rows))
		case nics:
			if !slices.Contains(r.URL.Query()["q"], "vmInstanceUuid="+firstVM) {
				t.Errorf("NIC query missing VM UUID filter")
			}
			fmt.Fprintf(w, `{"inventories":[%s],"total":1}`, adapter)
		case nics + "/" + nicA:
			fmt.Fprintf(w, `{"inventories":[%s]}`, adapter)
		case nics + "/" + nicUnbound:
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"vmInstanceUuid":%q}]}`, nicUnbound, firstVM)
		case nics + "/" + nicLegacy:
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"vmInstanceUuid":%q,"l3NetworkUuid":%q}]}`, nicLegacy, firstVM, legacyL3)
		case pg + "/" + legacyL3:
			fmt.Fprint(w, `{"inventories":[]}`)
		case l3 + "/" + legacyL3:
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"type":"L3BasicNetwork","l2NetworkUuid":%q}]}`, legacyL3, l2A)
		case pg + "/" + groupB:
			switch chosen {
			case "denied_group":
				w.WriteHeader(http.StatusForbidden)
			case "missing_group":
				fmt.Fprint(w, `{"inventories":[]}`)
			case "missing_parent":
				fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"l2NetworkUuid":%q}]}`, groupB, l2B)
			case "mismatched_group":
				fmt.Fprintf(w, `{"inventories":[%s]}`, a)
			default:
				fmt.Fprintf(w, `{"inventories":[%s]}`, b)
			}
		case l3 + "/" + groupB:
			w.WriteHeader(http.StatusNotFound)
		case sw + "/" + switchB:
			if chosen == "denied_switch" {
				w.WriteHeader(http.StatusForbidden)
			} else if chosen == "timeout" {
				select {
				case <-r.Context().Done():
				case <-time.After(3 * time.Second):
				}
			} else {
				fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"name":"switch-b"}]}`, switchB)
			}
		default:
			t.Errorf("unexpected network path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-key", "login", server.URL, "--context-name", "net", "--ak", "synthetic-access-key", "--access-key-secret-stdin").check(t, 0)

	t.Run("listed identities and exact parent filter", func(t *testing.T) {
		reset("")
		r := run("get", "vswitches", "--fields", "uuid,name")
		r.check(t, 0)
		if !strings.Contains(r.out, switchA) || !strings.Contains(r.out, switchB) {
			t.Fatal(r.out)
		}
		r = run("get", "port-groups", "shared")
		r.check(t, 0)
		if strings.Count(r.out, `"name": "shared"`) != 2 || !strings.Contains(r.out, groupA) || !strings.Contains(r.out, groupB) {
			t.Fatal(r.out)
		}
		r = run("get", "port-groups", "shared", "--vswitch", switchB, "--reply-with-count", "--fields", "uuid,vSwitchUuid,l2NetworkUuid")
		r.check(t, 0)
		if !strings.Contains(r.out, groupB) || !strings.Contains(r.out, switchB) || !strings.Contains(r.out, l2B) || strings.Contains(r.out, groupA) || !strings.Contains(r.out, `"total": 1`) {
			t.Fatal(r.out)
		}
		r = run("get", "nic", "--vm", firstVM, "--pagination")
		r.check(t, 0)
		if !strings.Contains(r.out, nicA) || !strings.Contains(r.out, `"ip": "192.0.2.11, 2001:db8::11"`) {
			t.Fatal(r.out)
		}
		reset("")
		run("get", "port-groups", "--vswitch", "switch-a").diagnostic(t, 2, "invalid_arguments")
		if len(routeSnapshot()) != 0 {
			t.Fatal("invalid parent selector reached API")
		}
		reset("wrong_parent")
		run("get", "port-groups", "--vswitch", switchA).diagnostic(t, 8, "api_failed")
	})
	t.Run("exact NIC relationship traversal", func(t *testing.T) {
		reset("")
		r := run("describe", "nic", nicA)
		r.check(t, 0)
		var detail struct {
			Binding struct {
				Status, L3NetworkUUID, PortGroupUUID, L2NetworkUUID, VSwitchUUID string
			}
		}
		if err := json.Unmarshal([]byte(r.out), &detail); err != nil {
			t.Fatal(err)
		}
		got := detail.Binding
		if got.Status != "resolved" || got.L3NetworkUUID != groupB || got.PortGroupUUID != groupB || got.L2NetworkUUID != l2B || got.VSwitchUUID != switchB {
			t.Fatal(r.out)
		}
		want := []string{nics + "/" + nicA, pg + "/" + groupB, sw + "/" + switchB}
		if !slices.Equal(routeSnapshot(), want) {
			t.Fatalf("unexpected identity traversal %v", routeSnapshot())
		}
	})
	t.Run("partial and non-port-group relationships", func(t *testing.T) {
		for _, c := range []struct {
			mode, id, status, known, code string
			requests                      int
		}{
			{"", nicUnbound, "unbound", nicUnbound, "", 1},
			{"", nicLegacy, "not_port_group", l2A, "", 3},
			{"denied_group", nicA, "restricted", groupB, "authentication_failed", 2},
			{"denied_switch", nicA, "restricted", switchB, "authentication_failed", 3},
			{"missing_group", nicA, "not_found", groupB, "not_found", 3},
			{"missing_parent", nicA, "incomplete", l2B, "api_failed", 2},
			{"mismatched_group", nicA, "incomplete", groupB, "api_failed", 2},
		} {
			reset(c.mode)
			r := run("describe", "nic", c.id)
			r.check(t, 0)
			if r.err != "" || !strings.Contains(r.out, `"status": "`+c.status+`"`) || !strings.Contains(r.out, c.known) || !strings.Contains(r.out, c.code) || len(routeSnapshot()) != c.requests {
				t.Fatalf("unhandled relation %s/%s: %+v, requests %v", c.mode, c.id, r, routeSnapshot())
			}
		}
		reset("timeout")
		run("describe", "nic", nicA, "--request-timeout", "180ms").diagnostic(t, 6, "timeout")
	})
}
