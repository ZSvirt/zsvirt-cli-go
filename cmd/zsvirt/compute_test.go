package main

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	firstVM  = "10000000000000000000000000000001"
	secondVM = "10000000000000000000000000000002"
	thirdVM  = "10000000000000000000000000000003"
	hostID   = "20000000000000000000000000000001"
	zoneID   = "30000000000000000000000000000001"
)

type computeFixture struct {
	mu           sync.Mutex
	state, mode  string
	name         string
	queries      []string
	writes, jobs int
}

func TestVMUpdateProperties(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const vmPath = "/zstack/v1/vm-instances/" + firstVM
	const jobPath = "/zstack/v1/api-jobs/synthetic-resize"
	const (
		switchID    = "40000000000000000000000000000001"
		wrongSwitch = "40000000000000000000000000000002"
		groupID     = "50000000000000000000000000000001"
		l2ID        = "60000000000000000000000000000001"
		nicID       = "70000000000000000000000000000001"
	)
	type fields = map[string]any
	var mu sync.Mutex
	var row, requested fields
	var writes, jobs int
	var mismatch bool
	var networkMode string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET " + vmPath:
			_ = json.NewEncoder(w).Encode(fields{"inventory": row})
		case "GET /zstack/v1/l2-networks/virtual-switch/" + switchID, "GET /zstack/v1/l2-networks/virtual-switch/" + wrongSwitch:
			_ = json.NewEncoder(w).Encode(fields{"inventory": fields{"uuid": filepath.Base(r.URL.Path)}})
		case "GET /zstack/v1/l3-networks/port-group", "GET /zstack/v1/l3-networks/port-group/" + groupID,
			"GET /zstack/v1/l3-networks", "GET /zstack/v1/l3-networks/" + groupID:
			group := fields{"uuid": groupID, "name": "example-port-group", "type": "portGroup", "vSwitchUuid": switchID,
				"l2NetworkUuid": l2ID, "vlanId": 0, "vlanMode": "access"}
			if r.URL.Path == "/zstack/v1/l3-networks/port-group" || r.URL.Path == "/zstack/v1/l3-networks" {
				if r.URL.Query().Get("q") != "name=example-port-group" {
					t.Error("default port group was not selected by its exact name")
				}
				_ = json.NewEncoder(w).Encode(fields{"inventories": []fields{group}, "total": 1})
			} else {
				_ = json.NewEncoder(w).Encode(fields{"inventory": group})
			}
		case "GET /zstack/v1/l2-networks/port-group/" + l2ID:
			_ = json.NewEncoder(w).Encode(fields{"inventory": fields{"uuid": l2ID, "type": "portGroup", "vSwitchUuid": switchID,
				"vlanId": 0, "vlanMode": "access"}})
		case "GET /zstack/v1/vm-instances/nics":
			if q := r.URL.Query()["q"]; !slices.Contains(q, "vmInstanceUuid="+firstVM) || !slices.Contains(q, "l3NetworkUuid="+groupID) {
				t.Errorf("default port group NIC query used the wrong scope: %v", q)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if networkMode == "restricted" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			nics := []fields{}
			if networkMode != "detached" && !(networkMode == "detach-after-job" && jobs > 0) {
				nics = append(nics, fields{"uuid": nicID, "vmInstanceUuid": firstVM, "l3NetworkUuid": groupID})
			}
			_ = json.NewEncoder(w).Encode(fields{"inventories": nics, "total": len(nics)})
		case "PUT " + vmPath + "/actions":
			writes++
			var body map[string]fields
			decoder := json.NewDecoder(r.Body)
			decoder.UseNumber()
			if err := decoder.Decode(&body); err != nil || len(body) != 1 || !maps.Equal(body["updateVmInstance"], requested) {
				t.Errorf("update body = %v, want %v: %v", body, requested, err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.Header().Set("Location", jobPath)
			w.WriteHeader(http.StatusAccepted)
		case "GET " + jobPath:
			jobs++
			taskRow := maps.Clone(row)
			maps.Copy(taskRow, requested)
			if !mismatch {
				row = taskRow
			}
			_ = json.NewEncoder(w).Encode(fields{"inventory": taskRow})
		default:
			t.Errorf("unexpected update request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-key", "login", server.URL, "--context-name", "resize", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(group, action string, args ...string) result {
		return binary("", append([]string{"-o", "json", "--error-format", "json", group, action, firstVM, "--uuid-only"}, args...)...)
	}
	reset := func(state string, expected fields, wrongReadback bool) {
		mu.Lock()
		defer mu.Unlock()
		row = fields{"uuid": firstVM, "state": state, "cpuNum": 2, "memorySize": 1 << 30, "reservedMemorySize": 256 << 20}
		requested, mismatch = expected, wrongReadback
		writes, jobs = 0, 0
		networkMode = ""
	}
	checkCounts := func(want int) {
		t.Helper()
		mu.Lock()
		defer mu.Unlock()
		if writes != want || jobs != want {
			t.Fatalf("writes=%d jobs=%d, want %d of each", writes, jobs, want)
		}
	}
	reset("Stopped", fields{"cpuNum": json.Number("4"), "memorySize": json.Number("9007199254740993"), "reservedMemorySize": json.Number("0")}, false)
	spec := []string{"--cpu", "4", "--memory", "9007199254740993", "--reserved-memory", "0MiB"}
	run("update", "instance", spec...).diagnostic(t, 2, "invalid_arguments")
	preview := run("update", "instance", append(spec, "--dry-run")...)
	preview.check(t, 0)
	if !strings.Contains(preview.out, `"requested"`) || !strings.Contains(preview.out, `"memorySize": 9007199254740993`) {
		t.Fatalf("preview omitted the requested capacity: %s", preview.out)
	}
	checkCounts(0)
	applied := run("instance", "update", append(spec, "--yes")...)
	applied.check(t, 0)
	if !strings.Contains(applied.out, `"status": "succeeded"`) || !strings.Contains(applied.out, `"reservedMemorySize": 0`) {
		t.Fatalf("capacity was not read back: %s", applied.out)
	}
	checkCounts(1)

	reset("Stopped", fields{"platform": "Other", "guestOsType": ""}, false)
	metadata := []string{"--platform", "Other", "--guest-os-type="}
	run("update", "instance", "--platform", "unsupported", "--yes").diagnostic(t, 2, "invalid_arguments")
	run("update", "instance", "--guest-os-type", strings.Repeat("a", 256), "--dry-run").diagnostic(t, 2, "invalid_arguments")
	preview = run("update", "instance", append(metadata, "--dry-run")...)
	preview.check(t, 0)
	if !strings.Contains(preview.out, `"platform": "Other"`) || !strings.Contains(preview.out, `"guestOsType": ""`) {
		t.Fatalf("preview omitted the platform or explicit empty guest type: %s", preview.out)
	}
	checkCounts(0)
	applied = run("instance", "update", append(metadata, "--yes")...)
	applied.check(t, 0)
	if !strings.Contains(applied.out, `"status": "succeeded"`) || !strings.Contains(applied.out, `"guestOsType": ""`) {
		t.Fatalf("the guest OS update was not read back: %s", applied.out)
	}
	checkCounts(1)

	reset("Stopped", fields{"defaultL3NetworkUuid": groupID}, false)
	groupFlags := []string{"--default-port-group", groupID, "--vswitch", switchID}
	run("update", "instance", "--default-port-group", groupID, "--dry-run").diagnostic(t, 2, "invalid_arguments")
	run("update", "instance", "--default-port-group", groupID, "--vswitch", wrongSwitch, "--yes").diagnostic(t, 5, "conflict")
	setNetworkMode := func(mode string) {
		mu.Lock()
		defer mu.Unlock()
		networkMode = mode
	}
	setNetworkMode("detached")
	run("instance", "update", append(groupFlags, "--yes")...).diagnostic(t, 5, "conflict")
	setNetworkMode("restricted")
	run("instance", "update", append(groupFlags, "--dry-run")...).diagnostic(t, 3, "authentication_failed")
	setNetworkMode("")
	preview = run("update", "instance", append(groupFlags, "--dry-run")...)
	preview.check(t, 0)
	if !strings.Contains(preview.out, `"defaultL3NetworkUuid": "`+groupID+`"`) {
		t.Fatalf("preview omitted the default port group: %s", preview.out)
	}
	checkCounts(0)
	applied = run("instance", "update", append(groupFlags, "--yes")...)
	applied.check(t, 0)
	if !strings.Contains(applied.out, `"status": "succeeded"`) || !strings.Contains(applied.out, `"defaultL3NetworkUuid": "`+groupID+`"`) {
		t.Fatalf("the default port group was not verified: %s", applied.out)
	}
	checkCounts(1)

	reset("Stopped", fields{"defaultL3NetworkUuid": groupID}, false)
	run("update", "instance", "--default-l3-network", "example-port-group", "--dry-run").diagnostic(t, 2, "invalid_arguments")
	run("update", "instance", "--default-l3-network", groupID, "--default-port-group", groupID, "--dry-run").diagnostic(t, 2, "invalid_arguments")
	run("update", "instance", "--default-l3-network", groupID, "--vswitch", wrongSwitch, "--yes").diagnostic(t, 5, "conflict")
	setNetworkMode("detached")
	run("instance", "update", "--default-l3-network", groupID, "--yes").diagnostic(t, 5, "conflict")
	setNetworkMode("")
	legacyPreview := binary("", "-o", "json", "update", "instance", firstVM, "--default-l3-network", "example-port-group", "--dry-run")
	legacyPreview.check(t, 0)
	if !strings.Contains(legacyPreview.out, `"defaultL3NetworkUuid": "`+groupID+`"`) {
		t.Fatalf("L3 compatibility preview omitted the resolved group: %s", legacyPreview.out)
	}
	checkCounts(0)
	applied = run("instance", "update", "--default-l3-network", groupID, "--yes")
	applied.check(t, 0)
	if !strings.Contains(applied.out, `"status": "succeeded"`) || !strings.Contains(applied.out, `"defaultL3NetworkUuid": "`+groupID+`"`) {
		t.Fatalf("L3 compatibility update did not verify the default port group: %s", applied.out)
	}
	checkCounts(1)

	reset("Stopped", fields{"defaultL3NetworkUuid": groupID}, false)
	setNetworkMode("detach-after-job")
	unbound := run("update", "instance", append(groupFlags, "--yes")...)
	unbound.check(t, 5)
	if !strings.Contains(unbound.out, `"outcome": "unknown"`) || !strings.Contains(unbound.err, `"phase":"resource"`) {
		t.Fatalf("the update succeeded without its NIC binding: %+v", unbound)
	}
	checkCounts(1)

	reset("Running", nil, false)
	run("update", "instance", "--cpu", "1", "--yes").diagnostic(t, 5, "conflict")
	run("update", "instance", "--memory", "512MiB", "--dry-run").diagnostic(t, 5, "conflict")
	run("update", "instance", "--reserved-memory", "2GiB", "--yes").diagnostic(t, 2, "invalid_arguments")
	run("update", "instance", "--cpu", "1025", "--yes").diagnostic(t, 2, "invalid_arguments")
	checkCounts(0)

	reset("Paused", fields{"reservedMemorySize": json.Number("0")}, false)
	run("update", "instance", "--cpu", "4", "--dry-run").diagnostic(t, 5, "conflict")
	checkCounts(0)
	run("update", "instance", "--reserved-memory", "0", "--yes").check(t, 0)
	checkCounts(1)

	reset("Running", fields{"cpuNum": json.Number("4")}, true)
	unverified := run("update", "instance", "--cpu", "4", "--yes")
	unverified.check(t, 5)
	if !strings.Contains(unverified.out, `"outcome": "unknown"`) || !strings.Contains(unverified.err, `"code":"conflict"`) ||
		!strings.Contains(unverified.err, `"phase":"resource"`) {
		t.Fatalf("job reply overrode the conflicting capacity readback: %+v", unverified)
	}
	checkCounts(1)
}

func (f *computeFixture) reset(state, mode string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state, f.mode = state, mode
	f.name = "vm-one"
	f.queries = nil
	f.writes, f.jobs = 0, 0
}

func (f *computeFixture) snapshot() ([]string, int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.queries), f.writes, f.jobs
}

func (f *computeFixture) serve(t *testing.T, w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	f.mu.Lock()
	mode, state, name := f.mode, f.state, f.name
	f.mu.Unlock()
	vmPath := "/zstack/v1/vm-instances"
	switch {
	case r.URL.Path == vmPath && r.Method == http.MethodGet:
		q := r.URL.Query()
		f.mu.Lock()
		f.queries = append(f.queries, q.Encode())
		f.mu.Unlock()
		if q.Get("count") == "true" {
			fmt.Fprint(w, `{"total":"3"}`)
			return
		}
		if slices.Contains(q["q"], "name=empty") {
			fmt.Fprint(w, `{"inventories":[],"total":0}`)
			return
		}
		if slices.Contains(q["q"], "name=repeated") {
			fmt.Fprintf(w, `{"total":2,"inventories":[{"uuid":%q,"name":"repeated","state":"Stopped"},{"uuid":%q,"name":"repeated","state":"Stopped"}]}`, firstVM, secondVM)
			return
		}
		rows := []string{
			fmt.Sprintf(`{"uuid":%q,"name":"vm-one","state":"Stopped","hostUuid":%q}`, firstVM, hostID),
			fmt.Sprintf(`{"uuid":%q,"name":"vm-two","state":"Stopped","memorySize":0}`, secondVM),
			fmt.Sprintf(`{"uuid":%q,"name":"vm-three","state":"Stopped","memorySize":9007199254740993}`, thirdVM),
		}
		start, _ := strconv.Atoi(q.Get("start"))
		if start == 1 {
			switch mode {
			case "page_permission":
				http.Error(w, `{"error":{"details":"synthetic rejected response"}}`, http.StatusForbidden)
				return
			case "page_empty":
				fmt.Fprint(w, `{"inventories":[],"total":3}`)
				return
			case "page_duplicate":
				rows[1] = rows[0]
			case "page_changed_total":
				fmt.Fprint(w, `{"inventories":[],"total":0}`)
				return
			}
		}
		limit, _ := strconv.Atoi(q.Get("limit"))
		if limit == 0 {
			limit = len(rows)
		}
		if start > len(rows) {
			start = len(rows)
		}
		end := min(len(rows), start+limit)
		fmt.Fprintf(w, `{"inventories":[%s],"total":3}`, strings.Join(rows[start:end], ","))
	case r.URL.Path == "/zstack/v1/hosts" && r.Method == http.MethodGet:
		fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"name":"host-one","totalMemoryCapacity":0,"cpuNum":24}]}`, hostID)
	case r.URL.Path == "/zstack/v1/zones" && r.Method == http.MethodGet:
		fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"name":"zone-one"}],"total":1}`, zoneID)
	case strings.HasPrefix(r.URL.Path, vmPath+"/") && r.Method == http.MethodGet:
		id := strings.TrimPrefix(r.URL.Path, vmPath+"/")
		switch id {
		case firstVM:
			if mode == "shared_deadline" {
				select {
				case <-r.Context().Done():
					return
				case <-time.After(120 * time.Millisecond):
				}
			}
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"name":%q,"state":%q,"hostUuid":%q}]}`, id, name, state, hostID)
		case secondVM:
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"name":"vm-two","state":"Stopped","memorySize":0}]}`, id)
		case thirdVM:
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"name":"vm-three","state":"Stopped","memorySize":9007199254740993}]}`, id)
		default:
			fmt.Fprint(w, `{"inventories":[]}`)
		}
	case r.URL.Path == "/zstack/v1/hosts/"+hostID && r.Method == http.MethodGet:
		w.WriteHeader(http.StatusForbidden)
	case r.URL.Path == vmPath+"/"+firstVM+"/actions" && r.Method == http.MethodPut:
		f.mu.Lock()
		f.writes++
		f.mu.Unlock()
		body, err := io.ReadAll(r.Body)
		var incoming map[string]any
		expectedAction := "startVmInstance"
		if strings.HasPrefix(mode, "lifecycle:") {
			expectedAction = strings.TrimPrefix(mode, "lifecycle:")
		}
		if mode == "update_readback_mismatch" {
			expectedAction = "updateVmInstance"
		}
		if err != nil || json.Unmarshal(body, &incoming) != nil || len(incoming) != 1 || incoming[expectedAction] == nil {
			t.Errorf("unexpected %s action: %s", expectedAction, body)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if expectedAction == "stopVmInstance" {
			params, ok := incoming[expectedAction].(map[string]any)
			if !ok || params["type"] != "grace" || params["stopHA"] != "false" {
				t.Errorf("unexpected stop parameters: %s", body)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
		}
		if expectedAction == "updateVmInstance" {
			params, ok := incoming[expectedAction].(map[string]any)
			if !ok || params["name"] != "synthetic-renamed" || params["description"] != "" {
				t.Errorf("unexpected update parameters: %s", body)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
		}
		switch mode {
		case "submit_disconnect":
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Errorf("close synthetic write response: %v", err)
				return
			}
			_ = conn.Close()
		case "submit_timeout":
			f.mu.Lock()
			f.state = "Running"
			f.mu.Unlock()
			waitForCancel(r)
		case "permission":
			http.Error(w, `{"error":{"details":"synthetic secret echo"}}`, http.StatusForbidden)
		case "inline":
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"state":"Starting"}}`, firstVM)
		case "bad_location":
			w.WriteHeader(http.StatusAccepted)
			fmt.Fprint(w, `{"location":"/zstack/v1/hosts"}`)
		default:
			w.Header().Set("Location", "/zstack/v1/api-jobs/synthetic-start")
			w.WriteHeader(http.StatusAccepted)
		}
	case r.URL.Path == "/zstack/v1/api-jobs/synthetic-start" && r.Method == http.MethodGet:
		f.mu.Lock()
		f.jobs++
		f.mu.Unlock()
		switch mode {
		case "task_pending":
			w.WriteHeader(http.StatusAccepted)
		case "task_response_timeout":
			waitForCancel(r)
		case "shared_deadline":
			select {
			case <-r.Context().Done():
			case <-time.After(120 * time.Millisecond):
				fmt.Fprintf(w, `{"inventory":{"uuid":%q,"state":"Starting"}}`, firstVM)
			}
		case "task_failed":
			fmt.Fprint(w, `{"success":"false","error":{"code":"OPERATION.1000"}}`)
		case "lifecycle:stopVmInstance", "lifecycle:rebootVmInstance", "lifecycle:pauseVmInstance", "lifecycle:resumeVmInstance", "lifecycle:recoverVmInstance":
			next := "Running"
			switch mode {
			case "lifecycle:stopVmInstance", "lifecycle:recoverVmInstance":
				next = "Stopped"
			case "lifecycle:pauseVmInstance":
				next = "Paused"
			}
			f.mu.Lock()
			f.state = next
			f.mu.Unlock()
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"state":%q}}`, firstVM, next)
		case "lifecycle:updateVmInstance", "update_readback_mismatch":
			if mode == "lifecycle:updateVmInstance" {
				f.mu.Lock()
				f.name = "synthetic-renamed"
				f.mu.Unlock()
			}
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"name":"synthetic-renamed","state":%q}}`, firstVM, state)
		default:
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"state":"Starting"}}`, firstVM)
		}
	default:
		t.Errorf("unexpected synthetic API request %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}
}

func waitForCancel(r *http.Request) {
	select {
	case <-r.Context().Done():
	case <-time.After(3 * time.Second):
	}
}

func TestEpicTwoCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	run := func(args ...string) result {
		return binary("", append([]string{"-o", "json", "--error-format", "json"}, args...)...)
	}
	fixture := &computeFixture{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fixture.serve(t, w, r) }))
	defer server.Close()
	binary("synthetic-key", "login", server.URL, "--context-name", "lab", "--ak", "synthetic-access-key", "--access-key-secret-stdin").check(t, 0)

	t.Run("inventory and pagination", func(t *testing.T) {
		fixture.reset("Stopped", "")
		r := run("get", "instances", "--all-pages", "--limit", "1", "--reply-with-count", "--fields", "uuid,memorySizeBytes", "-q", "state=Stopped")
		r.check(t, 0)
		var value struct {
			Items []struct {
				UUID            string
				MemorySizeBytes *int64
			}
			Total int
		}
		if err := json.Unmarshal([]byte(r.out), &value); err != nil || value.Total != 3 || len(value.Items) != 3 {
			t.Fatalf("unexpected page envelope: %+v", r)
		}
		if value.Items[0].UUID != firstVM || value.Items[0].MemorySizeBytes != nil || value.Items[1].MemorySizeBytes == nil || *value.Items[1].MemorySizeBytes != 0 || value.Items[2].MemorySizeBytes == nil || *value.Items[2].MemorySizeBytes != 9007199254740993 {
			t.Fatalf("incorrect identity or capacity projection: %s", r.out)
		}
		queries, _, _ := fixture.snapshot()
		if len(queries) != 3 {
			t.Fatalf("expected 3 pages, got %v", queries)
		}
		for i, q := range queries {
			if !strings.Contains(q, "start="+strconv.Itoa(i)) || !strings.Contains(q, "sort=%2Buuid") || !strings.Contains(q, "q=state%3DStopped") || strings.Contains(q, "fields=") {
				t.Errorf("incorrect page request %q", q)
			}
		}
		fixture.reset("Stopped", "")
		r = run("get", "instances", "--limit", "1", "--start", "1", "--sort", "-name", "--zone", "zone-one", "--fields", "uuid")
		r.check(t, 0)
		queries, _, _ = fixture.snapshot()
		if len(queries) != 1 || !strings.Contains(queries[0], "q=zoneUuid%3D"+zoneID) || !strings.Contains(queries[0], "sort=-name") {
			t.Fatalf("unexpected one-page request %v", queries)
		}
		r = run("get", "instances", "--count", "--all-pages")
		r.check(t, 0)
		if strings.TrimSpace(r.out) != "3" {
			t.Fatalf("unexpected count: %s", r.out)
		}
		r = run("get", "instances", "empty")
		r.check(t, 0)
		if strings.TrimSpace(r.out) != "[]" {
			t.Fatalf("unexpected empty list: %s", r.out)
		}
		r = run("get", "hosts", "--fields", "uuid,totalMemoryBytes,availableMemoryBytes,cpuCount")
		r.check(t, 0)
		for _, field := range []string{`"totalMemoryBytes": 0`, `"availableMemoryBytes": null`, `"cpuCount": 24`} {
			if !strings.Contains(r.out, field) {
				t.Errorf("missing host field %s: %s", field, r.out)
			}
		}
		for mode, code := range map[string]int{"page_permission": 3, "page_empty": 8, "page_duplicate": 8, "page_changed_total": 8} {
			fixture.reset("Stopped", mode)
			r = run("get", "instances", "--all-pages", "--limit", "1")
			name := "api_failed"
			if code == 3 {
				name = "authentication_failed"
			}
			r.diagnostic(t, code, name)
		}
	})
	t.Run("description preserves inaccessible links and exact bytes", func(t *testing.T) {
		fixture.reset("Stopped", "")
		for id, capacity := range map[string]string{firstVM: "null", secondVM: "0", thirdVM: "9007199254740993"} {
			r := run("describe", "instance", id, "--uuid-only")
			r.check(t, 0)
			if !strings.Contains(r.out, `"memorySizeBytes": `+capacity) || r.err != "" {
				t.Fatalf("unexpected detail: %+v", r)
			}
			if id == firstVM && (!strings.Contains(r.out, hostID) || !strings.Contains(r.out, `"host": null`) || !strings.Contains(r.out, "authentication_failed")) {
				t.Fatalf("detail lost host identity and denial: %s", r.out)
			}
		}
	})
	t.Run("single target writes and recovery", func(t *testing.T) {
		fixture.reset("Stopped", "")
		run("instance", "start", firstVM).diagnostic(t, 2, "invalid_arguments")
		run("instance", "start", "repeated", "--yes").diagnostic(t, 5, "conflict")
		run("--context", "missing", "instance", "start", firstVM, "--yes").diagnostic(t, 4, "not_found")
		run("instance", "start", firstVM, "--dry-run", "--uuid-only").check(t, 0)
		run("instance", "--dry-run", "--yes", "start", firstVM, "--uuid-only").check(t, 0)
		_, writes, jobs := fixture.snapshot()
		if writes != 0 || jobs != 0 {
			t.Fatal("an unconfirmed or unresolved start wrote to the API")
		}
		for _, mode := range []string{"inline", "async"} {
			fixture.reset("Stopped", mode)
			r := run("instance", "--yes", "start", firstVM, "--uuid-only")
			r.check(t, 0)
			if !strings.Contains(r.out, `"status": "succeeded"`) || strings.Contains(r.out, `"state": "Running"`) {
				t.Fatalf("invalid acceptance result: %s", r.out)
			}
			_, writes, jobs = fixture.snapshot()
			if writes != 1 || (mode == "async" && jobs != 1) || (mode == "inline" && jobs != 0) {
				t.Fatalf("wrong request counts for %s: writes=%d jobs=%d", mode, writes, jobs)
			}
		}
		for _, test := range []struct {
			mode, phase, code string
			exit              int
			unknown           bool
		}{
			{"permission", "submit", "authentication_failed", 3, false},
			{"task_failed", "task", "api_failed", 8, false},
			{"bad_location", "task", "api_failed", 8, true},
			{"task_pending", "task", "timeout", 6, true},
			{"task_response_timeout", "task", "timeout", 6, true},
			{"shared_deadline", "task", "timeout", 6, true},
			{"submit_disconnect", "submit", "connection_failed", 7, true},
			{"submit_timeout", "submit", "timeout", 6, true},
		} {
			fixture.reset("Stopped", test.mode)
			r := run("instance", "start", firstVM, "--yes", "--request-timeout", "180ms")
			r.check(t, test.exit)
			if !json.Valid([]byte(r.err)) || !strings.Contains(r.err, `"phase":"`+test.phase+`"`) || !strings.Contains(r.err, `"code":"`+test.code+`"`) ||
				strings.Contains(r.err, "synthetic secret") || strings.Contains(r.out, `"outcome": "unknown"`) != test.unknown {
				t.Fatalf("%s: unexpected start result: %+v", test.mode, r)
			}
			_, writes, _ = fixture.snapshot()
			if writes != 1 {
				t.Fatalf("%s: submitted %d writes", test.mode, writes)
			}
		}
		r := run("wait", "instance", firstVM, "--uuid-only", "--for", "Running")
		r.check(t, 0)
		if !strings.Contains(r.out, `"state": "Running"`) {
			t.Fatalf("recovery could not read Running: %s", r.out)
		}
		_, writes, _ = fixture.snapshot()
		if writes != 1 {
			t.Fatal("readback resubmitted a start")
		}
		fixture.reset("Starting", "")
		r = run("wait", "instance", firstVM, "--for", "Running", "--timeout", "160ms", "--interval", "2s")
		r.diagnostic(t, 6, "timeout")
		if !strings.Contains(r.err, `"phase":"resource"`) {
			t.Fatalf("wait did not label resource phase: %s", r.err)
		}
	})
	t.Run("VM lifecycle receipt and readback", func(t *testing.T) {
		for _, action := range []struct {
			command, apiAction, initialState, finalState string
			flags                                        []string
		}{
			{"stop", "stopVmInstance", "Running", "Stopped", []string{"--stop-ha=false"}},
			{"restart", "rebootVmInstance", "Running", "Running", nil},
			{"pause", "pauseVmInstance", "Running", "Paused", nil},
			{"resume", "resumeVmInstance", "Paused", "Running", nil},
			{"recover", "recoverVmInstance", "Destroyed", "Stopped", nil},
		} {
			t.Run(action.command, func(t *testing.T) {
				fixture.reset("Starting", "lifecycle:"+action.apiAction)
				run("instance", action.command, firstVM, "--yes").diagnostic(t, 5, "conflict")
				fixture.reset(action.initialState, "lifecycle:"+action.apiAction)
				run("instance", action.command, firstVM).diagnostic(t, 2, "invalid_arguments")
				r := run("instance", action.command, firstVM, "--dry-run", "--uuid-only")
				r.check(t, 0)
				if _, writes, jobs := fixture.snapshot(); writes != 0 || jobs != 0 {
					t.Fatalf("before confirmation: writes=%d jobs=%d", writes, jobs)
				}
				r = run(append([]string{"instance", action.command, firstVM, "--yes", "--uuid-only"}, action.flags...)...)
				r.check(t, 0)
				if !strings.Contains(r.out, `"status": "succeeded"`) || !strings.Contains(r.out, `"operation": "`+action.command+`"`) {
					t.Fatalf("unexpected operation result: %s", r.out)
				}
				r = run("wait", "instance", firstVM, "--uuid-only", "--for", action.finalState)
				r.check(t, 0)
				if !strings.Contains(r.out, `"state": "`+action.finalState+`"`) {
					t.Fatalf("unexpected readback: %s", r.out)
				}
				if _, writes, jobs := fixture.snapshot(); writes != 1 || jobs != 1 {
					t.Fatalf("expected one submission and one job read: writes=%d jobs=%d", writes, jobs)
				}
			})
		}
	})
	t.Run("VM metadata update verifies resource readback", func(t *testing.T) {
		const mode = "lifecycle:updateVmInstance"
		fixture.reset("Stopped", mode)
		run("update", "instance", firstVM, "--yes").diagnostic(t, 2, "invalid_arguments")
		run("instance", "update", firstVM, "--name", "", "--yes").diagnostic(t, 2, "invalid_arguments")
		run("update", "instance", firstVM, "--name", "synthetic-renamed", "--description=", "--dry-run").check(t, 0)
		if _, writes, _ := fixture.snapshot(); writes != 0 {
			t.Fatal("preview or invalid metadata request sent a write")
		}
		r := run("update", "instance", firstVM, "--name", "synthetic-renamed", "--description=", "--yes")
		r.check(t, 0)
		if !strings.Contains(r.out, `"name": "synthetic-renamed"`) {
			t.Fatalf("metadata was not read back: %s", r.out)
		}
		fixture.reset("Stopped", "update_readback_mismatch")
		r = run("instance", "update", firstVM, "--name", "synthetic-renamed", "--description=", "--yes")
		r.check(t, 5)
		if !strings.Contains(r.out, `"outcome": "unknown"`) || !strings.Contains(r.err, `"phase":"resource"`) {
			t.Fatalf("readback disagreement was reported as confirmed: %+v", r)
		}
		if _, writes, jobs := fixture.snapshot(); writes != 1 || jobs != 1 {
			t.Fatalf("metadata update resubmitted or skipped the job: writes=%d jobs=%d", writes, jobs)
		}
	})
}
