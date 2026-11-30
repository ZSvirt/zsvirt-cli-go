package main

import (
	"encoding/json"
	"fmt"
	"io"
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
	queries      []string
	writes, jobs int
}

func (f *computeFixture) reset(state, mode string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state, f.mode = state, mode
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
	mode, state := f.mode, f.state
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
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"name":"vm-one","state":%q,"hostUuid":%q}]}`, id, state, hostID)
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
		if err != nil || json.Unmarshal(body, &incoming) != nil || incoming["startVmInstance"] == nil {
			t.Errorf("unexpected start action: %s", body)
			w.WriteHeader(http.StatusBadRequest)
			return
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
		_, writes, jobs := fixture.snapshot()
		if writes != 0 || jobs != 0 {
			t.Fatal("an unconfirmed or unresolved start wrote to the API")
		}
		for _, mode := range []string{"inline", "async"} {
			fixture.reset("Stopped", mode)
			r := run("instance", "start", firstVM, "--yes", "--uuid-only")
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
}
