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

func TestLegacyVLANNetworkCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		api     = "/zstack/v1/"
		id      = "81000000000000000000000000000001"
		zone    = "81000000000000000000000000000002"
		job     = "81000000000000000000000000000003"
		tagID   = "81000000000000000000000000000004"
		cluster = "81000000000000000000000000000005"
		foreign = "81000000000000000000000000000006"
		l3      = "81000000000000000000000000000007"
		kernel  = "81000000000000000000000000000008"
		host    = "81000000000000000000000000000009"
		other   = "81000000000000000000000000000010"
	)
	type row = map[string]any
	var mu sync.Mutex
	var stored row
	var noType, inUse, loseUpdate bool
	var occupiedNIC, occupiedKernel, denyKernel, loseAttach bool
	var writes, polls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		send := func(v row) { _ = json.NewEncoder(w).Encode(v) }
		detail := func() {
			if stored == nil {
				send(row{"inventories": []row{}})
			} else {
				send(row{"inventory": stored})
			}
		}
		switch r.Method + " " + r.URL.Path {
		case "GET " + api + "l2-networks/types":
			types := []string{"virtualSwitch", "portGroup"}
			if !noType {
				types = append(types, "L2VlanNetwork")
			}
			send(row{"types": types})
		case "GET " + api + "zones":
			if r.URL.Query().Get("q") != "name=example-zone" {
				t.Error("VLAN zone lookup used the wrong name")
			}
			send(row{"inventories": []row{{"uuid": zone, "name": "example-zone"}}, "total": 1})
		case "GET " + api + "zones/" + zone:
			send(row{"inventory": row{"uuid": zone}})
		case "GET " + api + "clusters":
			if r.URL.Query().Get("q") != "name=example-cluster" {
				t.Error("VLAN cluster lookup used the wrong name")
			}
			send(row{"inventories": []row{{"uuid": cluster, "name": "example-cluster", "zoneUuid": zone}}, "total": 1})
		case "GET " + api + "clusters/" + cluster:
			send(row{"inventory": row{"uuid": cluster, "zoneUuid": zone}})
		case "GET " + api + "clusters/" + foreign:
			send(row{"inventory": row{"uuid": foreign, "zoneUuid": other}})
		case "GET " + api + "l2-networks/" + id, "GET " + api + "l2-networks/vlan/" + id:
			detail()
		case "GET " + api + "l2-networks":
			if stored == nil || r.URL.Query().Get("q") != "name="+stored["name"].(string) {
				t.Error("VLAN lookup did not use the current exact name")
				send(row{"inventories": []row{}, "total": 0})
				break
			}
			send(row{"inventories": []row{{"uuid": id, "name": stored["name"], "type": stored["type"]}}, "total": 1})
		case "POST " + api + "l2-networks/vlan":
			writes++
			var req struct {
				Params   row      `json:"params"`
				UserTags []string `json:"userTags"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Params["zoneUuid"] != zone ||
				req.Params["resourceUuid"] != id || req.Params["name"] != "example-vlan" ||
				req.Params["vlan"] != float64(120) || req.Params["physicalInterface"] != "example-uplink" ||
				req.Params["vSwitchType"] != "LinuxBridge" || len(req.UserTags) != 1 || req.UserTags[0] != "example-tag" {
				t.Errorf("unexpected VLAN creation request: %+v, %v", req, err)
			}
			stored = row{"uuid": id, "name": req.Params["name"], "type": "L2VlanNetwork", "zoneUuid": zone, "vlan": 120,
				"physicalInterface": "example-uplink", "vSwitchType": "LinuxBridge", "attachedClusterUuids": []string{}}
			w.Header().Set("Location", api+"api-jobs/"+job)
			w.WriteHeader(http.StatusAccepted)
			send(row{})
		case "GET " + api + "api-jobs/" + job:
			polls++
			detail()
		case "GET " + api + "user-tags":
			if stored == nil || r.URL.Query().Get("q") != "resourceUuid="+id {
				t.Error("VLAN tag readback used the wrong identity")
			}
			send(row{"inventories": []row{{"uuid": tagID, "resourceUuid": id, "resourceType": "L2NetworkVO", "tag": "example-tag"}}, "total": 1})
		case "PUT " + api + "l2-networks/" + id + "/actions":
			writes++
			var req map[string]row
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req["updateL2Network"]["name"] != "renamed-vlan" ||
				req["updateL2Network"]["description"] != "" {
				t.Errorf("unexpected VLAN update request: %+v, %v", req, err)
			}
			if !loseUpdate {
				stored["name"], stored["description"] = "renamed-vlan", ""
			}
			detail()
		case "GET " + api + "l3-networks", "GET " + api + "l3-networks/kernel-interfaces":
			if r.URL.Query().Get("q") != "l2NetworkUuid="+id {
				t.Error("VLAN mutation did not scope dependency lookup")
			}
			if r.URL.Query().Get("count") != "true" {
				items := []row{}
				if r.URL.Path == api+"l3-networks" {
					items = append(items, row{"uuid": l3, "l2NetworkUuid": id})
				} else if denyKernel {
					w.WriteHeader(http.StatusForbidden)
					break
				} else if occupiedKernel {
					items = append(items, row{"uuid": kernel, "l2NetworkUuid": id, "hostUuid": host})
				}
				send(row{"inventories": items, "total": len(items)})
				break
			}
			total := 0
			if inUse && r.URL.Path == api+"l3-networks" {
				total = 1
			}
			send(row{"total": total})
		case "GET " + api + "vm-instances/nics":
			q := r.URL.Query()["q"]
			if len(q) != 2 || q[0] != "l3NetworkUuid="+l3 || q[1] != "vmInstance.clusterUuid="+cluster || r.URL.Query().Get("count") != "true" {
				t.Error("VLAN detach did not scope NICs to the exact L3 and cluster")
			}
			total := 0
			if occupiedNIC {
				total = 1
			}
			send(row{"total": total})
		case "GET " + api + "hosts/" + host:
			send(row{"inventory": row{"uuid": host, "clusterUuid": cluster}})
		case "POST " + api + "l2-networks/" + id + "/clusters/" + cluster:
			writes++
			var request map[string]row
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request["null"]["l2ProviderType"] != "LinuxBridge" {
				t.Errorf("unexpected VLAN attach request: %+v, %v", request, err)
			}
			if !loseAttach {
				stored["attachedClusterUuids"] = []string{cluster, other}
			}
			detail()
		case "DELETE " + api + "l2-networks/" + id + "/clusters/" + cluster:
			writes++
			stored["attachedClusterUuids"] = []string{other}
			detail()
		case "DELETE " + api + "l2-networks/" + id:
			writes++
			if r.URL.Query().Get("deleteMode") != "Permissive" {
				t.Error("VLAN deletion used an unsafe mode")
			}
			stored = nil
			send(row{})
		default:
			t.Errorf("unexpected VLAN request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "vlan", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "vlan", "-o", "json", "--error-format", "json"}, args...)...)
	}
	create := []string{"create", "l2-network", "example-vlan", "--zone", "example-zone", "--vlan", "120",
		"--physical-interface", "example-uplink", "--resource-uuid", id, "--user-tag", "example-tag"}
	run(append(create, "--type=portGroup", "--yes")...).diagnostic(t, 2, "invalid_arguments")
	run(append(create, "--vlan=0", "--dry-run")...).diagnostic(t, 2, "invalid_arguments")
	run(append(create, "--pvlan=120:121", "--dry-run")...).diagnostic(t, 2, "invalid_arguments")
	mu.Lock()
	noType = true
	mu.Unlock()
	run(append(create, "--yes")...).diagnostic(t, 5, "conflict")
	mu.Lock()
	noType = false
	mu.Unlock()
	preview := run(append(create, "--dry-run")...)
	preview.check(t, 0)
	if !strings.Contains(preview.out, zone) || !strings.Contains(preview.out, id) || strings.Contains(preview.out, "example-tag") {
		t.Fatalf("VLAN preview did not preserve scoped identity and tag privacy: %s", preview.out)
	}
	mu.Lock()
	if writes != 0 || stored != nil {
		t.Error("VLAN previews or invalid requests changed state")
	}
	mu.Unlock()
	run(append(create, "--yes")...).check(t, 0)
	run(append(create, "--yes")...).diagnostic(t, 5, "conflict")

	mu.Lock()
	loseUpdate = true
	mu.Unlock()
	update := run("update", "l2-network", id, "--uuid-only", "--name", "renamed-vlan", "--description=", "--yes")
	update.check(t, 5)
	if !strings.Contains(update.out, `"outcome": "unknown"`) || !strings.Contains(update.out, id) {
		t.Fatalf("VLAN metadata readback mismatch lost the exact identity: %+v", update)
	}
	mu.Lock()
	loseUpdate = false
	mu.Unlock()
	checkServiceTable(t, run("update", "l2-network", "example-vlan", "--name", "renamed-vlan", "--description=", "--yes",
		"-o", "table", "--fields", "name,vlan,operationStatus"), "NAME VLAN OPERATION STATUS", "renamed-vlan 120 succeeded")

	t.Run("cluster membership preserves other associations", func(t *testing.T) {
		mu.Lock()
		stored["attachedClusterUuids"] = []string{other}
		mu.Unlock()
		attach := []string{"l2-network", "attach-cluster", "renamed-vlan", "--cluster", "example-cluster", "--l2-provider-type", "LinuxBridge"}
		bindPreview := run(append(attach, "--dry-run")...)
		bindPreview.check(t, 0)
		if !strings.Contains(bindPreview.out, `"status": "skipped"`) || !strings.Contains(bindPreview.out, cluster) {
			t.Fatalf("VLAN attach preview did not show the exact cluster: %s", bindPreview.out)
		}
		run("l2-network", "attach-cluster", id, "--cluster", foreign, "--yes").diagnostic(t, 5, "conflict")
		run("l2-network", "attach-cluster", id, "--cluster", "example-cluster", "--uuid-only", "--dry-run").diagnostic(t, 2, "invalid_arguments")
		run("l2-network", "attach-cluster", id, "--cluster", cluster, "--l2-provider-type", "unsupported", "--yes").diagnostic(t, 2, "invalid_arguments")
		mu.Lock()
		loseAttach = true
		mu.Unlock()
		failure := run(append(attach, "--yes")...)
		failure.check(t, 5)
		if !strings.Contains(failure.out, `"outcome": "unknown"`) || !strings.Contains(failure.out, cluster) {
			t.Fatalf("VLAN attach readback mismatch lost the exact cluster: %+v", failure)
		}
		mu.Lock()
		loseAttach = false
		mu.Unlock()
		checkServiceTable(t, run(append(attach, "--yes", "-o", "table", "--fields", "vlan,clusterUuid,attachedClusterUuids,operationStatus")...),
			"VLAN CLUSTER UUID ATTACHED CLUSTER UUIDS OPERATION STATUS", "120 "+cluster+" ["+cluster+" "+other+"] succeeded")
		repeat := run(append(attach, "--yes")...)
		repeat.check(t, 0)
		if !strings.Contains(repeat.out, `"status": "skipped"`) {
			t.Fatalf("already attached VLAN was submitted again: %s", repeat.out)
		}

		detach := []string{"l2-network", "detach-cluster", id, "--cluster", cluster, "--uuid-only"}
		mu.Lock()
		occupiedNIC = true
		mu.Unlock()
		run(append(detach, "--yes")...).diagnostic(t, 5, "conflict")
		mu.Lock()
		occupiedNIC, occupiedKernel = false, true
		mu.Unlock()
		run(append(detach, "--dry-run")...).diagnostic(t, 5, "conflict")
		mu.Lock()
		occupiedKernel, denyKernel = false, true
		mu.Unlock()
		run(append(detach, "--yes")...).diagnostic(t, 3, "authentication_failed")
		mu.Lock()
		denyKernel = false
		mu.Unlock()
		run(append(detach, "--dry-run")...).check(t, 0)
		checkServiceTable(t, run(append(detach, "--yes", "-o", "table", "--fields", "clusterUuid,attachedClusterUuids,operationStatus")...),
			"CLUSTER UUID ATTACHED CLUSTER UUIDS OPERATION STATUS", cluster+" ["+other+"] succeeded")
		run(append(detach, "--yes")...).check(t, 0)
		mu.Lock()
		if writes != 6 {
			t.Error("VLAN cluster checks did not submit each intended action once")
		}
		stored["attachedClusterUuids"] = []string{}
		mu.Unlock()
	})
	mu.Lock()
	inUse = true
	mu.Unlock()
	run("delete", "l2-network", "renamed-vlan", "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	inUse = false
	mu.Unlock()
	run("delete", "l2-network", "renamed-vlan", "--dry-run").check(t, 0)
	run("delete", "l2-network", "renamed-vlan", "--yes").check(t, 0)
	mu.Lock()
	defer mu.Unlock()
	if stored != nil || writes != 7 || polls != 1 {
		t.Fatalf("unexpected VLAN test result: writes=%d poll=%d present=%t", writes, polls, stored != nil)
	}
}
