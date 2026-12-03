package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestPortGroupSettingsCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		api         = "/zstack/v1/"
		port        = "89000000000000000000000000000001"
		parent      = "89000000000000000000000000000002"
		l2          = "89000000000000000000000000000003"
		other       = "89000000000000000000000000000004"
		prefix      = "192.0.2.0/24"
		hop         = "198.51.100.10"
		dns         = "2001:db8::10"
		expandedDNS = "2001:0db8:0:0:0:0:0:10"
	)
	type row map[string]any
	var lock sync.Mutex
	var hasDNS, hasRoute, retainOnRemoval bool
	var writes, requests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lock.Lock()
		defer lock.Unlock()
		requests++
		w.Header().Set("Content-Type", "application/json")
		send := func(value row) { _ = json.NewEncoder(w).Encode(row{"inventory": value}) }
		portConfig := func() row {
			dnsServers := []string{"203.0.113.2"}
			if hasDNS {
				dnsServers = append(dnsServers, expandedDNS)
			}
			routes := []row{{"l3NetworkUuid": port, "prefix": "203.0.113.0/24", "nexthop": hop}}
			if hasRoute {
				routes = append(routes, row{"l3NetworkUuid": port, "prefix": prefix, "nexthop": hop})
			}
			return row{"uuid": port, "name": "example-port-group", "vSwitchUuid": parent, "l2NetworkUuid": l2, "type": "portGroup", "vlanId": 100,
				"vlanMode": "ACCESS", "dns": dnsServers, "hostRoute": routes}
		}
		switch r.Method + " " + r.URL.Path {
		case "GET " + api + "l2-networks/virtual-switch/" + parent:
			send(row{"uuid": parent})
		case "GET " + api + "l2-networks/virtual-switch/" + other:
			send(row{"uuid": other})
		case "GET " + api + "l2-networks/port-group/" + l2:
			send(row{"uuid": l2, "vSwitchUuid": parent, "type": "portGroup", "vlanId": 100, "vlanMode": "ACCESS"})
		case "GET " + api + "l3-networks":
			q := r.URL.Query()
			if q.Get("limit") != "2" || q.Get("replyWithCount") != "true" {
				t.Error("legacy L3 selector did not request a bounded exact match")
			}
			var items []row
			switch q.Get("q") {
			case "name=example-port-group":
				items = []row{portConfig()}
			case "name=ordinary-network":
				items = []row{{"uuid": other, "name": "ordinary-network", "type": "L3BasicNetwork"}}
			case "name=ambiguous":
				items = []row{{"uuid": port, "name": "ambiguous", "type": "portGroup"},
					{"uuid": other, "name": "ambiguous", "type": "L3BasicNetwork"}}
			default:
				t.Error("legacy L3 selector queried an unexpected name")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(row{"inventories": items, "total": len(items)})
		case "GET " + api + "l3-networks/port-group/" + port, "GET " + api + "l3-networks/" + port:
			send(portConfig())
		case "POST " + api + "l3-networks/" + port + "/dns", "POST " + api + "l3-networks/" + port + "/hostroute":
			writes++
			var req struct{ Params map[string]string }
			if json.NewDecoder(r.Body).Decode(&req) != nil {
				t.Error("expected typed network setting parameters")
			}
			if strings.HasSuffix(r.URL.Path, "/dns") {
				if hasDNS || req.Params["dns"] != dns {
					t.Error("invalid DNS addition")
				}
				hasDNS = true
			} else {
				if hasRoute || req.Params["prefix"] != prefix || req.Params["nexthop"] != hop {
					t.Error("invalid route addition")
				}
				hasRoute = true
			}
			send(row{"uuid": port})
		case "DELETE " + api + "l3-networks/" + port + "/dns/" + expandedDNS:
			writes++
			if !hasDNS {
				t.Error("DNS removed twice")
			}
			hasDNS = false
			send(row{"uuid": port})
		case "DELETE " + api + "l3-networks/" + port + "/hostroute":
			writes++
			if !hasRoute || r.URL.Query().Get("prefix") != prefix {
				t.Error("route removal was not scoped to the existing prefix")
			}
			if !retainOnRemoval {
				hasRoute = false
			}
			send(row{"uuid": port})
		default:
			t.Errorf("unexpected route %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "net-settings", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(operation string, args ...string) result {
		return binary("", append([]string{"--context", "net-settings", "-o", "json", "--error-format", "json",
			"port-group", operation, port, "--vswitch", parent}, args...)...)
	}
	checkTable := func(got result, header, expected string) {
		t.Helper()
		got.check(t, 0)
		lines := strings.Split(strings.TrimSpace(got.out), "\n")
		if len(lines) != 2 || strings.Join(strings.Fields(lines[0]), " ") != header || strings.Join(strings.Fields(lines[1]), " ") != expected {
			t.Fatalf("unexpected port group action table: %s", got.out)
		}
	}
	run("add-dns", "--dns", dns).diagnostic(t, 2, "invalid_arguments")
	lock.Lock()
	before := requests
	lock.Unlock()
	run("add-dns", "--dns", dns, "--fields", "uuid", "--yes").diagnostic(t, 2, "invalid_arguments")
	run("add-dns", "--dns", dns, "-o", "table", "--fields", "unknown", "--yes").diagnostic(t, 2, "invalid_arguments")
	lock.Lock()
	if requests != before {
		t.Error("invalid field selection queried a resource")
	}
	lock.Unlock()
	checkTable(run("add-dns", "--dns", dns, "--dry-run", "-o", "table", "--fields", "dns,uuid,operationStatus"),
		"DNS UUID OPERATION STATUS", dns+" "+port+" skipped")
	checkTable(run("add-dns", "--dns", dns, "--yes", "-o", "table", "--fields", "dns,l2NetworkUuid,operationStatus"),
		"DNS L2 NETWORK UUID OPERATION STATUS", dns+" "+l2+" succeeded")
	run("add-dns", "--dns", expandedDNS, "--yes").check(t, 0)
	checkTable(run("remove-dns", "--dns", dns, "--yes", "-o", "table", "--fields", "dns,operation,operationStatus"),
		"DNS OPERATION OPERATION STATUS", expandedDNS+" remove-dns succeeded")
	run("remove-dns", "--dns", dns, "--yes").check(t, 0)
	run("add-host-route", "--prefix", "2001:db8::/32", "--nexthop", hop, "--yes").diagnostic(t, 2, "invalid_arguments")
	checkTable(run("add-host-route", "--prefix", prefix, "--nexthop", hop, "--yes", "-o", "table", "--fields", "prefix,nexthop,operationStatus"),
		"PREFIX NEXTHOP OPERATION STATUS", prefix+" "+hop+" succeeded")
	run("add-host-route", "--prefix", prefix, "--nexthop", "198.51.100.11", "--yes").diagnostic(t, 5, "conflict")
	lock.Lock()
	retainOnRemoval = true
	lock.Unlock()
	unknown := run("remove-host-route", "--prefix", prefix, "--yes")
	unknown.check(t, 5)
	if !strings.Contains(unknown.out, `"outcome": "unknown"`) || !strings.Contains(unknown.err, `"phase":"resource"`) {
		t.Fatalf("missing route readback safeguard: %+v", unknown)
	}
	lock.Lock()
	retainOnRemoval = false
	lock.Unlock()
	checkTable(run("remove-host-route", "--prefix", prefix, "--yes", "-o", "table", "--fields", "nexthop,prefix,operationStatus"),
		"NEXTHOP PREFIX OPERATION STATUS", hop+" "+prefix+" succeeded")
	readback := binary("", "--context", "net-settings", "-o", "json", "describe", "port-group", port, "--vswitch", parent)
	readback.check(t, 0)
	if strings.Contains(readback.out, prefix) || strings.Contains(readback.out, expandedDNS) ||
		!strings.Contains(readback.out, "203.0.113.2") || !strings.Contains(readback.out, "203.0.113.0/24") {
		t.Fatalf("unrelated DNS or routes changed: %s", readback.out)
	}
	lock.Lock()
	if writes != 5 || hasRoute || hasDNS {
		t.Errorf("unexpected state after settings round trip: writes %d, route=%t, dns=%t", writes, hasRoute, hasDNS)
	}
	lock.Unlock()
	t.Run("L3 settings by name or UUID", func(t *testing.T) {
		legacy := func(operation, selector string, args ...string) result {
			return binary("", append([]string{"--context", "net-settings", "-o", "json", "--error-format", "json",
				"l3-network", operation, selector}, args...)...)
		}
		legacy("add-dns", "ambiguous", "--dns", dns, "--yes").diagnostic(t, 5, "conflict")
		legacy("add-dns", "ordinary-network", "--dns", dns, "--yes").diagnostic(t, 5, "conflict")
		legacy("add-dns", "example-port-group", "--vswitch", other, "--dns", dns, "--yes").diagnostic(t, 5, "conflict")
		legacy("add-dns", port, "--vswitch", "example-switch", "--dns", dns, "--yes").diagnostic(t, 2, "invalid_arguments")
		checkTable(binary("", "--context", "net-settings", "-o", "table", "l3-network", "--dry-run",
			"--fields", "uuid,vSwitchUuid,l2NetworkUuid,operationStatus", "add-dns", "example-port-group", "--dns", dns),
			"UUID V SWITCH UUID L2 NETWORK UUID OPERATION STATUS", port+" "+parent+" "+l2+" skipped")
		lock.Lock()
		if writes != 5 {
			t.Error("a legacy preview or refused scope triggered a write")
		}
		lock.Unlock()
		legacy("add-dns", "example-port-group", "--dns", dns, "--yes").check(t, 0)
		legacy("remove-dns", port, "--dns", dns, "--yes").check(t, 0)
		legacy("add-host-route", port, "--prefix", prefix, "--nexthop", hop, "--yes").check(t, 0)
		legacy("remove-host-route", "example-port-group", "--prefix", prefix, "--yes").check(t, 0)
		lock.Lock()
		defer lock.Unlock()
		if writes != 9 || hasRoute || hasDNS {
			t.Fatalf("legacy settings did not submit and restore exactly once: writes=%d route=%t dns=%t", writes, hasRoute, hasDNS)
		}
	})
}
