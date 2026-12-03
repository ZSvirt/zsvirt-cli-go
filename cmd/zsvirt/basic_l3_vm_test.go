package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestBasicL3VMCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		api     = "/zstack/v1/"
		vm      = "84000000000000000000000000000001"
		otherVM = "84000000000000000000000000000002"
		l3      = "84000000000000000000000000000003"
		l2      = "84000000000000000000000000000004"
		zone    = "84000000000000000000000000000005"
		cluster = "84000000000000000000000000000006"
		nic     = "84000000000000000000000000000007"
		imageID = "84000000000000000000000000000008"
		newVM   = "84000000000000000000000000000009"
		root    = "8400000000000000000000000000000a"
		psVM    = "8400000000000000000000000000000b"
		otherL3 = "8400000000000000000000000000000c"
	)
	type row = map[string]any
	var mu sync.Mutex
	var writes int
	var attached, unattachedL2 bool
	created := make(map[string]string)
	defaultL3 := otherL3
	instance := func(id string) row {
		network := defaultL3
		if value, ok := created[id]; ok {
			network = value
		}
		return row{"uuid": id, "name": "example-vm", "state": "Stopped", "zoneUuid": zone, "clusterUuid": cluster,
			"defaultL3NetworkUuid": network, "imageUuid": imageID, "rootVolumeUuid": root, "cpuNum": 2, "memorySize": int64(1 << 30)}
	}
	nicInventory := func(owner string) row {
		return row{"uuid": nic, "vmInstanceUuid": owner, "l3NetworkUuid": l3, "ip": "192.0.2.42"}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		send := func(v row) { _ = json.NewEncoder(w).Encode(v) }
		detail := func(v row) { send(row{"inventory": v}) }
		list := func(items []row) { send(row{"inventories": items, "total": len(items)}) }
		id := filepath.Base(r.URL.Path)
		switch r.Method + " " + r.URL.Path {
		case "GET " + api + "l3-networks", "GET " + api + "l3-networks/" + l3:
			record := row{"uuid": l3, "type": "L3BasicNetwork", "name": "example-basic", "l2NetworkUuid": l2, "zoneUuid": zone, "state": "Enabled"}
			if id == l3 {
				detail(record)
			} else if q := r.URL.Query().Get("q"); q == "name=example-basic" || q == "uuid="+l3 {
				list([]row{record})
			} else {
				t.Error("the L3 collection lookup did not specify the exact identity")
				list([]row{})
			}
		case "GET " + api + "l3-networks/port-group", "GET " + api + "l3-networks/port-group/" + l3:
			list([]row{})
		case "GET " + api + "l2-networks/" + l2:
			clusters := []string{}
			if !unattachedL2 {
				clusters = append(clusters, cluster)
			}
			detail(row{"uuid": l2, "type": "L2VlanNetwork", "zoneUuid": zone, "attachedClusterUuids": clusters})
		case "GET " + api + "vm-instances/" + vm, "GET " + api + "vm-instances/" + otherVM,
			"GET " + api + "vm-instances/" + newVM, "GET " + api + "vm-instances/" + psVM:
			if _, ok := created[id]; ok || id == vm || id == otherVM {
				detail(instance(id))
			} else {
				list([]row{})
			}
		case "GET " + api + "vm-instances":
			id := strings.TrimPrefix(r.URL.Query().Get("q"), "uuid=")
			if _, ok := created[id]; ok || id == vm {
				list([]row{instance(id)})
			} else {
				list([]row{})
			}
		case "GET " + api + "vm-instances/nics":
			q := r.URL.Query()["q"]
			items := []row{}
			for _, owner := range []string{vm, newVM, psVM} {
				_, isCreated := created[owner]
				if (isCreated || owner == vm && attached) && slices.Contains(q, "vmInstanceUuid="+owner) &&
					(slices.Contains(q, "l3NetworkUuid="+l3) || slices.Contains(q, "uuid="+nic)) {
					items = append(items, nicInventory(owner))
				}
			}
			list(items)
		case "GET " + api + "vm-instances/nics/" + nic:
			if attached {
				detail(nicInventory(vm))
			} else {
				list([]row{})
			}
		case "GET " + api + "images/" + imageID:
			detail(row{"uuid": imageID})
		case "GET " + api + "volumes/" + root:
			owner := newVM
			if _, ok := created[psVM]; ok {
				owner = psVM
			}
			detail(row{"uuid": root, "type": "Root", "vmInstanceUuid": owner})
		case "POST " + api + "vm-instances/" + vm + "/l3-networks/" + l3:
			writes++
			var req struct{ Params row }
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || attached {
				t.Errorf("unexpected attach parameters or repeated submit: %+v (%v)", req, err)
			}
			if value := req.Params["staticIp"]; value != nil && value != "192.0.2.42" {
				t.Error("static IP was not preserved")
			}
			attached = true
			detail(instance(vm))
		case "DELETE " + api + "vm-instances/nics/" + nic:
			writes++
			if !attached || r.URL.Query().Get("deleteMode") != "Permissive" {
				t.Error("unexpected NIC detach")
			}
			attached = false
			send(row{})
		case "PUT " + api + "vm-instances/" + vm + "/actions":
			writes++
			var req map[string]row
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req["updateVmInstance"]["defaultL3NetworkUuid"] != l3 || !attached {
				t.Errorf("unexpected default network update: %+v (%v)", req, err)
			}
			defaultL3 = l3
			detail(instance(vm))
		case "POST " + api + "vm-instances":
			writes++
			var req struct{ Params row }
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Params["zoneUuid"] != zone || req.Params["imageUuid"] != imageID {
				t.Errorf("VM creation omitted the verified network zone: %+v (%v)", req, err)
			}
			networks, _ := req.Params["l3NetworkUuids"].([]any)
			if !slices.Equal(networks, []any{l3}) || req.Params["defaultL3NetworkUuid"] != nil && req.Params["defaultL3NetworkUuid"] != l3 {
				t.Errorf("unexpected requested L3 list or default: %+v", req)
			}
			target, _ := req.Params["resourceUuid"].(string)
			if target != newVM && target != psVM {
				t.Error("unexpected creation identity")
			}
			created[target] = l3
			detail(instance(target))
		default:
			t.Errorf("unexpected basic L3 VM request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "basic-vm", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "basic-vm", "-o", "json", "--error-format", "json"}, args...)...)
	}
	attach := []string{"instance", "attach-l3", vm, "--l3-network", "example-basic", "--static-ip", "192.0.2.42"}
	run(append(attach, "--vswitch", zone, "--yes")...).diagnostic(t, 2, "invalid_arguments")
	mu.Lock()
	unattachedL2 = true
	mu.Unlock()
	run(append(attach, "--dry-run")...).diagnostic(t, 5, "conflict")
	mu.Lock()
	unattachedL2 = false
	mu.Unlock()
	plan := run(append(attach, "--dry-run")...)
	plan.check(t, 0)
	if !strings.Contains(plan.out, l3) || !strings.Contains(plan.out, l2) {
		t.Fatalf("the VM attachment preview missed its L3 or L2 identity: %s", plan.out)
	}
	run("update", "instance", vm, "--default-l3-network", l3, "--yes").diagnostic(t, 5, "conflict")
	run(append(attach, "--yes")...).check(t, 0)
	run(append(attach, "--yes")...).diagnostic(t, 5, "conflict")
	run("update", "instance", vm, "--default-l3-network", "example-basic", "--yes").check(t, 0)
	run("instance", "detach-l3", otherVM, "--nic", nic, "--uuid-only", "--yes").diagnostic(t, 5, "conflict")
	run("instance", "detach-l3", vm, "--nic", nic, "--uuid-only", "--yes").check(t, 0)
	create := []string{"create", "instance", "example-vm", "--resource-uuid", newVM, "--image", imageID,
		"--cpu", "2", "--memory", "1GiB", "--l3-network", "example-basic", "--strategy", "CreateStopped"}
	run(append(create, "--default-port-group", l3, "--yes")...).diagnostic(t, 2, "invalid_arguments")
	run(append(create, "--default-l3-network", "example-basic", "--dry-run")...).check(t, 0)
	run(append(create, "--default-l3-network", "example-basic", "--yes")...).check(t, 0)
	mu.Lock()
	if writes != 4 || attached || defaultL3 != l3 || created[newVM] != l3 {
		t.Errorf("unexpected CLI outcomes: writes=%d attached=%t", writes, attached)
	}
	mu.Unlock()
	t.Run("PowerShell_basic_L3_objects", func(t *testing.T) {
		runPowerShellIntegration(t, dir, "RealBasicL3.ps1", "-Endpoint", server.URL, "-VM", vm,
			"-L3", l3, "-L2", l2, "-Image", imageID, "-NewVM", psVM, "-NIC", nic)
		mu.Lock()
		defer mu.Unlock()
		if writes != 7 || attached || created[psVM] != l3 {
			t.Errorf("unexpected PowerShell outcomes: writes=%d attached=%t", writes, attached)
		}
	})
}
