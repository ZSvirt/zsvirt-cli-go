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

func TestLoadBalancerCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		api           = "/zstack/v1/"
		lbID          = "8c000000000000000000000000000001"
		listenerID    = "8c000000000000000000000000000002"
		defaultGroup  = "8c000000000000000000000000000003"
		listenerGroup = "8c000000000000000000000000000004"
		customGroup   = "8c000000000000000000000000000005"
		vip           = "8c000000000000000000000000000006"
		nic           = "8c000000000000000000000000000007"
		vm            = "8c000000000000000000000000000008"
		another       = "8c000000000000000000000000000009"
	)
	type row map[string]any
	var lock sync.Mutex
	var lb, listener row
	groups := map[string]row{}
	var shared, retainMember bool
	var writes, polls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lock.Lock()
		defer lock.Unlock()
		w.Header().Set("Content-Type", "application/json")
		send := func(value row) { _ = json.NewEncoder(w).Encode(value) }
		detail := func(value row) {
			if value == nil {
				send(row{"inventories": []row{}})
			} else {
				send(row{"inventory": value})
			}
		}
		request := func(id string) row {
			var req struct{ Params row }
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Params["resourceUuid"] != id {
				t.Errorf("wrong load balancer create identity on %s: %v", r.URL.Path, err)
			}
			value := req.Params
			value["uuid"] = id
			return value
		}
		if r.Method != http.MethodGet {
			writes++
		}
		switch r.Method + " " + r.URL.Path {
		case "GET " + api + "vips/" + vip:
			detail(row{"uuid": vip, "ip": "198.51.100.7", "state": "Enabled"})
		case "GET " + api + "vm-instances/" + vm:
			detail(row{"uuid": vm})
		case "GET " + api + "vm-instances/nics/" + nic:
			detail(row{"uuid": nic, "vmInstanceUuid": vm})
		case "GET " + api + "load-balancers/" + lbID:
			detail(lb)
		case "POST " + api + "load-balancers":
			lb = request(lbID)
			if lb["vipUuid"] != vip || lb["type"] != "Shared" {
				t.Error("invalid VIP or balancer type")
			}
			lb["serverGroupUuid"], lb["state"] = defaultGroup, "Enabled"
			groups[defaultGroup] = row{"uuid": defaultGroup, "loadBalancerUuid": lbID}
			detail(lb)
		case "DELETE " + api + "load-balancers/" + lbID:
			lb = nil
			delete(groups, defaultGroup)
			w.WriteHeader(http.StatusNoContent)
		case "GET " + api + "load-balancers/listeners":
			total := 0
			if listener != nil {
				total = 1
			}
			if r.URL.Query().Get("q") != "loadBalancerUuid="+lbID {
				t.Error("listener lookup omitted parent identity")
			}
			send(row{"total": total})
		case "GET " + api + "load-balancers/listeners/" + listenerID:
			detail(listener)
		case "POST " + api + "load-balancers/" + lbID + "/listeners":
			listener = request(listenerID)
			if listener["protocol"] != "http" || listener["loadBalancerPort"] != float64(8080) ||
				listener["instancePort"] != float64(80) || listener["healthCheckProtocol"] != "http" || listener["healthCheckURI"] != "/health" {
				t.Errorf("unexpected listener configuration: %+v", listener)
			}
			listener["loadBalancerUuid"] = lbID
			detail(listener)
		case "DELETE " + api + "load-balancers/listeners/" + listenerID:
			listener = nil
			delete(groups, listenerGroup)
			detail(lb)
		case "GET " + api + "load-balancers/servergroups":
			var items []row
			for _, group := range groups {
				items = append(items, group)
			}
			if r.URL.Query().Get("q") != "loadBalancerUuid="+lbID {
				t.Error("server group lookup omitted parent identity")
			}
			send(row{"inventories": items, "total": len(items)})
		case "GET " + api + "load-balancers/servergroups/" + defaultGroup:
			detail(groups[defaultGroup])
		case "GET " + api + "load-balancers/servergroups/" + listenerGroup:
			group := groups[listenerGroup]
			if group != nil {
				refs := []row{{"listenerUuid": listenerID}}
				if shared {
					refs = append(refs, row{"listenerUuid": another})
				}
				group["listenerServerGroupRefs"] = refs
			}
			detail(group)
		case "GET " + api + "load-balancers/servergroups/" + customGroup:
			detail(groups[customGroup])
		case "POST " + api + "load-balancers/" + lbID + "/servergroups":
			groups[customGroup] = request(customGroup)
			groups[customGroup]["loadBalancerUuid"] = lbID
			detail(groups[customGroup])
		case "DELETE " + api + "load-balancers/servergroups/" + customGroup:
			delete(groups, customGroup)
			w.WriteHeader(http.StatusNoContent)
		case "GET " + api + "load-balancers/listeners/" + listenerID + "/vm-instances/candidate-nics":
			send(row{"inventories": []row{{"uuid": nic, "vmInstanceUuid": vm}}})
		case "POST " + api + "load-balancers/listeners/" + listenerID + "/vm-instances/nics":
			var req struct{ Params struct{ VmNicUuids []string } }
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil ||
				len(req.Params.VmNicUuids) != 1 || req.Params.VmNicUuids[0] != nic {
				t.Error("load balancer attachment omitted the exact NIC")
			}
			w.Header().Set("Location", api+"api-jobs/example-balancer-nic")
			w.WriteHeader(http.StatusAccepted)
		case "GET " + api + "api-jobs/example-balancer-nic":
			polls++
			listener["serverGroupUuid"] = listenerGroup
			listener["serverGroupRefs"] = []row{{"serverGroupUuid": listenerGroup}}
			listener["vmNicRefs"] = []row{{"listenerUuid": listenerID, "vmNicUuid": nic}}
			groups[listenerGroup] = row{"uuid": listenerGroup, "loadBalancerUuid": lbID,
				"vmNicRefs": []row{{"serverGroupUuid": listenerGroup, "vmNicUuid": nic}}}
			detail(listener)
		case "DELETE " + api + "load-balancers/listeners/" + listenerID + "/vm-instances/nics":
			if r.URL.Query().Get("vmNicUuids") != nic {
				t.Error("load balancer removal omitted the exact NIC")
			}
			if !retainMember {
				delete(listener, "vmNicRefs")
				delete(groups[listenerGroup], "vmNicRefs")
			}
			detail(lb)
		default:
			t.Errorf("unexpected load balancer route: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "load-balancer", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "load-balancer", "-o", "json", "--error-format", "json"}, args...)...)
	}
	run("create", "load-balancer", "example", "--resource-uuid", lbID, "--vip", vip, "--dry-run").check(t, 0)
	run("create", "load-balancer", "example", "--resource-uuid", lbID, "--vip", vip, "--yes").check(t, 0)
	run("delete", "load-balancer-server-group", defaultGroup, "--yes").diagnostic(t, 5, "conflict")
	run("create", "load-balancer-server-group", "example-group", "--load-balancer", lbID, "--resource-uuid", customGroup, "--yes").check(t, 0)
	run("delete", "load-balancer", lbID, "--yes").diagnostic(t, 5, "conflict")
	run("create", "load-balancer-listener", "example-listener", "--load-balancer", lbID, "--resource-uuid", listenerID,
		"--port", "8080", "--protocol", "HTTPS", "--yes").diagnostic(t, 2, "invalid_arguments")
	run("create", "load-balancer-listener", "example-listener", "--load-balancer", lbID, "--resource-uuid", listenerID,
		"--port", "8080", "--instance-port", "80", "--protocol", "HTTP", "--health-check-protocol", "HTTP", "--health-check-uri", "/health", "--yes").check(t, 0)
	run("load-balancer", "add-nic", listenerID, "--nic", nic, "--vm", another, "--yes").diagnostic(t, 5, "conflict")
	checkServiceTable(t, run("lb", "--dry-run", "--fields", "loadBalancerUuid,listenerUuid,nicUuid,member,operationStatus", "add-nic", listenerID, "--nic", nic, "--vm", vm, "-o", "table"),
		"LOAD BALANCER UUID LISTENER UUID NIC UUID MEMBER OPERATION STATUS", lbID+" "+listenerID+" "+nic+" false skipped")
	checkServiceTable(t, run("load-balancer", "add-nic", listenerID, "--nic", nic, "--vm", vm, "--yes", "-o", "table", "--fields", "uuid,nicUuid,member,operationStatus"),
		"UUID NIC UUID MEMBER OPERATION STATUS", listenerID+" "+nic+" true succeeded")
	run("load-balancer", "add-nic", listenerID, "--nic", nic, "--yes").check(t, 0)
	run("delete", "load-balancer-listener", listenerID, "--yes").diagnostic(t, 5, "conflict")
	lock.Lock()
	shared = true
	lock.Unlock()
	run("load-balancer", "remove-nic", listenerID, "--nic", nic, "--yes").diagnostic(t, 5, "conflict")
	lock.Lock()
	shared, retainMember = false, true
	lock.Unlock()
	unobserved := run("load-balancer", "remove-nic", listenerID, "--nic", nic, "--yes")
	unobserved.check(t, 5)
	if !strings.Contains(unobserved.out, `"outcome": "unknown"`) {
		t.Fatalf("missing unknown outcome after stale readback: %s", unobserved.out)
	}
	lock.Lock()
	retainMember = false
	lock.Unlock()
	checkServiceTable(t, run("load-balancer", "remove-nic", listenerID, "--nic", nic, "--load-balancer", lbID, "--yes", "-o", "table", "--fields", "uuid,nicUuid,member,operationStatus"),
		"UUID NIC UUID MEMBER OPERATION STATUS", listenerID+" "+nic+" false succeeded")
	run("delete", "load-balancer-listener", listenerID, "--load-balancer", lbID, "--yes").check(t, 0)
	run("delete", "load-balancer-server-group", customGroup, "--load-balancer", lbID, "--yes").check(t, 0)
	run("delete", "load-balancer", lbID, "--yes").check(t, 0)
	lock.Lock()
	defer lock.Unlock()
	if writes != 9 || polls != 1 || lb != nil || listener != nil || len(groups) != 0 {
		t.Fatalf("load balancer cleanup: writes=%d polls=%d groups=%d", writes, polls, len(groups))
	}
}
