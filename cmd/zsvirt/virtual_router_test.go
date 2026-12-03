package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

func TestVirtualRouterRoutingCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		router      = "83000000000000000000000000000001"
		table       = "83000000000000000000000000000002"
		secondTable = "83000000000000000000000000000003"
		entry       = "83000000000000000000000000000004"
		routing     = "/zstack/v1/vrouter-route-tables"
		routers     = "/zstack/v1/vm-instances/appliances/virtual-routers"
	)
	const (
		normal = iota
		emptyRefs
		restrictedRefs
		foreignRef
		repeatedRef
		foreignEntry
	)
	var mode atomic.Int32
	var tableReads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet {
			t.Errorf("virtual routing queries must not write: %s", r.Method)
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		q := r.URL.Query()
		switch r.URL.Path {
		case routers + "/" + router:
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"name":"router-one","state":"Running","description":"synthetic router","extra":"synthetic-private"}]}`, router)
		case routing + "/virtual-router-refs":
			if q.Get("q") != "virtualRouterVmUuid="+router || q.Get("sort") != "+routeTableUuid" || q.Get("replyWithCount") != "true" {
				t.Errorf("unexpected lookup for scoped router refs: %v", q)
			}
			switch mode.Load() {
			case emptyRefs:
				fmt.Fprint(w, `{"inventories":[],"total":0}`)
				return
			case restrictedRefs:
				w.WriteHeader(http.StatusForbidden)
				return
			case foreignRef:
				fmt.Fprintf(w, `{"inventories":[{"virtualRouterVmUuid":%q,"routeTableUuid":%q}],"total":1}`, firstVM, table)
				return
			}
			selected := table
			if q.Get("start") == "1" && mode.Load() != repeatedRef {
				selected = secondTable
			}
			fmt.Fprintf(w, `{"inventories":[{"virtualRouterVmUuid":%q,"routeTableUuid":%q}],"total":2}`, router, selected)
		case routing + "/" + table, routing + "/" + secondTable:
			tableReads.Add(1)
			id := strings.TrimPrefix(r.URL.Path, routing+"/")
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"name":"shared-route-table","type":"User","description":"synthetic table"}}`, id)
		case routing:
			name := "route-table-one"
			if q.Get("q") == "name="+name {
				fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"name":%q,"type":"User"}],"total":1}`, table, name)
			} else {
				t.Errorf("unexpected route table selector: %v", q)
				w.WriteHeader(http.StatusBadRequest)
			}
		case routing + "/route-entries":
			if !slices.Contains(q["q"], "routeTableUuid="+table) || q.Get("replyWithCount") != "true" {
				t.Errorf("unexpected route entry scope: %v", q)
			}
			parent := table
			if mode.Load() == foreignEntry {
				parent = secondTable
			}
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"routeTableUuid":%q,"destination":"198.51.100.0/24","target":"192.0.2.1","distance":0,"type":"Static"}],"total":1}`, entry, parent)
		default:
			t.Errorf("unexpected route: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "routing", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "routing", "-o", "json", "--error-format", "json"}, args...)...)
	}
	run("describe", "virtual-router", "router-one").diagnostic(t, 2, "invalid_arguments")
	detail := run("describe", "virtual-router", router)
	detail.check(t, 0)
	var got struct {
		Kind     string
		Resource map[string]any
		Related  struct {
			RouteTables []struct{ UUID string }
		}
	}
	if err := json.Unmarshal([]byte(detail.out), &got); err != nil || got.Kind != "virtual-router" || got.Resource["uuid"] != router ||
		len(got.Related.RouteTables) != 2 || got.Related.RouteTables[0].UUID != table ||
		got.Related.RouteTables[1].UUID != secondTable || tableReads.Load() != 2 || strings.Contains(detail.out, "synthetic-private") {
		t.Fatalf("unexpected router or attached route tables: %+v", detail)
	}
	for _, failure := range []struct {
		mode int32
		exit int
		code string
	}{
		{restrictedRefs, 3, "authentication_failed"}, {foreignRef, 8, "api_failed"}, {repeatedRef, 8, "api_failed"},
	} {
		mode.Store(failure.mode)
		run("describe", "virtual-router", router).diagnostic(t, failure.exit, failure.code)
	}
	mode.Store(emptyRefs)
	noTables := run("describe", "virtual-router", router)
	noTables.check(t, 0)
	if !strings.Contains(noTables.out, `"routeTables": []`) || tableReads.Load() != 2 {
		t.Fatalf("empty or invalid relationships should not resolve tables: %+v", noTables)
	}
	mode.Store(normal)
	listed := run("get", "vrouter-route-entries", "--route-table", "route-table-one", "--pagination", "--all-pages", "--fields", "uuid,routeTableUuid,distance")
	listed.check(t, 0)
	if !strings.Contains(listed.out, `"distance": 0`) || !strings.Contains(listed.out, `"total": 1`) ||
		!strings.Contains(listed.out, table) || strings.Contains(listed.out, "192.0.2.1") {
		t.Fatalf("route entry zero, scope or field projection was lost: %+v", listed)
	}
	mode.Store(foreignEntry)
	run("get", "vrouter-route-entries", "--route-table", table, "--all-pages").diagnostic(t, 8, "api_failed")
}
