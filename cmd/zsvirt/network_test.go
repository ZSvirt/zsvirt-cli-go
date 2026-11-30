package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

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
