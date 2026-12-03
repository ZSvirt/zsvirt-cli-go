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

func TestTopologyCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		api     = "/zstack/v1/"
		zone    = "91000000000000000000000000000001"
		cluster = "91000000000000000000000000000002"
		prior   = "91000000000000000000000000000003"
		tag     = "91000000000000000000000000000004"
		other   = "91000000000000000000000000000005"
	)
	type row map[string]any
	var mu sync.Mutex
	var zoneView, clusterView row
	var oldDefault = true
	var preserveOldDefault, hasHost, hasBackup bool
	var shiftDefaultAfterRead, otherDefault, hostArrivesAfterRead, clusterMovesAfterRead bool
	var writes, jobs int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		send := func(value row) { _ = json.NewEncoder(w).Encode(value) }
		detail := func(value row) {
			if value == nil {
				send(row{"inventories": []row{}})
			} else {
				send(row{"inventory": value})
			}
		}
		request := func(field string) row {
			var fields map[string]row
			if err := json.NewDecoder(r.Body).Decode(&fields); err != nil || fields[field] == nil {
				t.Errorf("wrong topology mutation envelope %s: %v", field, err)
			}
			return fields[field]
		}
		pushDefault := func(value bool) {
			zoneView["isDefault"] = value
			if value && !preserveOldDefault {
				oldDefault = false
			}
		}
		if r.Method != http.MethodGet {
			writes++
		}
		switch r.Method + " " + r.URL.Path {
		case "GET " + api + "zones/" + zone:
			detail(zoneView)
		case "GET " + api + "zones/" + prior:
			detail(row{"uuid": prior, "name": "prior-zone", "isDefault": oldDefault})
		case "GET " + api + "zones":
			if r.URL.Query().Get("q") != "isDefault=true" {
				t.Error("default zone was read without an exact filter")
			}
			defaults := []row{}
			if oldDefault {
				defaults = append(defaults, row{"uuid": prior, "isDefault": true})
			}
			if otherDefault {
				defaults = append(defaults, row{"uuid": other, "isDefault": true})
			}
			if zoneView != nil && zoneView["isDefault"] == true {
				defaults = append(defaults, zoneView)
			}
			send(row{"inventories": defaults, "total": len(defaults)})
			if shiftDefaultAfterRead {
				oldDefault, otherDefault, shiftDefaultAfterRead = false, true, false
			}
		case "POST " + api + "zones":
			p := request("params")
			tags, _ := p["tagUuids"].([]any)
			if p["resourceUuid"] != zone || p["name"] != "example-zone" || p["isDefault"] != false ||
				len(tags) != 1 || tags[0] != tag {
				t.Error("create zone lost its identity, default value or tags")
			}
			zoneView = row{"uuid": zone, "name": p["name"], "type": "zstack"}
			pushDefault(false)
			detail(zoneView)
		case "PUT " + api + "zones/" + zone + "/actions":
			p := request("updateZone")
			if p["isDefault"] != true {
				t.Error("zone update did not specify the selected default")
			}
			w.Header().Set("Location", api+"api-jobs/example-zone")
			w.WriteHeader(http.StatusAccepted)
		case "GET " + api + "api-jobs/example-zone":
			jobs++
			pushDefault(true)
			detail(zoneView)
		case "DELETE " + api + "zones/" + zone:
			if r.URL.Query().Get("deleteMode") != "Permissive" || clusterView != nil || hasBackup {
				t.Error("zone delete used an unexpected mode or had dependencies")
			}
			zoneView = nil
			w.WriteHeader(http.StatusNoContent)
		case "GET " + api + "clusters/" + cluster:
			detail(clusterView)
			if clusterMovesAfterRead {
				clusterView["zoneUuid"], clusterMovesAfterRead = prior, false
			}
		case "GET " + api + "clusters":
			if r.URL.Query().Get("q") != "zoneUuid="+zone || r.URL.Query().Get("count") != "true" {
				t.Error("cluster dependency query did not identify its zone")
			}
			total := 0
			if clusterView != nil {
				total = 1
			}
			send(row{"total": total})
		case "POST " + api + "clusters":
			p := request("params")
			if p["resourceUuid"] != cluster || p["zoneUuid"] != zone || p["hypervisorType"] != "KVM" ||
				p["architecture"] != "aarch64" || p["type"] != "zstack" {
				t.Error("create cluster lost the exact parent or cluster settings")
			}
			clusterView = row{"uuid": cluster, "zoneUuid": zone, "hypervisorType": p["hypervisorType"],
				"architecture": p["architecture"], "type": p["type"], "name": p["name"]}
			detail(clusterView)
		case "PUT " + api + "clusters/" + cluster + "/actions":
			p := request("updateCluster")
			if p["name"] != "renamed-cluster" || p["description"] != "" {
				t.Error("update cluster lost name or explicit empty description")
			}
			clusterView["name"], clusterView["description"] = p["name"], p["description"]
			detail(clusterView)
		case "DELETE " + api + "clusters/" + cluster:
			if r.URL.Query().Get("deleteMode") != "Permissive" || hasHost {
				t.Error("cluster delete used an unexpected mode or had a host")
			}
			clusterView = nil
			w.WriteHeader(http.StatusNoContent)
		case "GET " + api + "hosts":
			filter := r.URL.Query().Get("q")
			total := 0
			if hasHost && filter == "clusterUuid="+cluster {
				total = 1
			}
			if filter != "clusterUuid="+cluster && filter != "zoneUuid="+zone {
				t.Error("host dependency query omitted its exact parent")
			}
			send(row{"total": total})
		case "GET " + api + "backup-storage":
			if r.URL.Query().Get("q") != "attachedZoneUuids="+zone {
				t.Error("backup storage dependency query omitted its zone")
			}
			total := 0
			if hasBackup {
				total = 1
			}
			send(row{"total": total})
		case "GET " + api + "vm-instances", "GET " + api + "primary-storage", "GET " + api + "l2-networks":
			if r.URL.Query().Get("count") != "true" {
				t.Error("topology dependency query omitted count mode")
			}
			filter := r.URL.Query().Get("q")
			switch filter {
			case "zoneUuid=" + zone, "clusterUuid=" + cluster, "attachedClusterUuids=" + cluster:
				send(row{"total": 0})
				if hostArrivesAfterRead && strings.HasSuffix(r.URL.Path, "/l2-networks") && filter == "attachedClusterUuids="+cluster {
					hasHost, hostArrivesAfterRead = true, false
				}
			default:
				t.Error("topology dependency query omitted its exact zone or cluster")
			}
		default:
			t.Errorf("unexpected topology request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "topology", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "topology", "-o", "json", "--error-format", "json"}, args...)...)
	}
	run("create", "zone", "example-zone", "--resource-uuid", zone, "--tag", tag).diagnostic(t, 2, "invalid_arguments")
	run("create", "zone", "example-zone", "--resource-uuid", zone, "--tag", tag, "--yes").check(t, 0)
	preview := run("update", "zone", zone, "--default", "--dry-run")
	checkServiceTable(t, run("update", "zone", zone, "--default", "--dry-run", "-o", "table", "--fields", "uuid,isDefault,operationStatus"),
		"UUID IS DEFAULT OPERATION STATUS", zone+" true skipped")
	preview.check(t, 0)
	if !strings.Contains(preview.out, prior) {
		t.Fatal("default zone preview did not identify the prior default")
	}
	mu.Lock()
	shiftDefaultAfterRead = true
	mu.Unlock()
	run("update", "zone", zone, "--default", "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	if writes != 1 || jobs != 0 || !otherDefault {
		t.Error("default zone update submitted after the previous default changed")
	}
	oldDefault, otherDefault = true, false
	preserveOldDefault = true
	mu.Unlock()
	unknown := run("update", "zone", zone, "--default", "--yes")
	unknown.check(t, 5)
	if !strings.Contains(unknown.out, `"outcome": "unknown"`) {
		t.Fatal("duplicate defaults were reported as successful")
	}
	mu.Lock()
	preserveOldDefault = false
	zoneView["isDefault"] = false
	mu.Unlock()
	run("update", "zone", zone, "--default", "--yes").check(t, 0)
	run("update", "zone", zone, "--default", "--yes").check(t, 0)
	run("create", "cluster", "example-cluster", "--zone", zone, "--resource-uuid", cluster, "--architecture", "invalid",
		"--yes").diagnostic(t, 2, "invalid_arguments")
	run("create", "cluster", "example-cluster", "--zone", zone, "--resource-uuid", cluster, "--architecture", "aarch64",
		"--hypervisor", "KVM", "--type", "zstack", "--yes").check(t, 0)
	run("delete", "zone", zone, "--yes").diagnostic(t, 5, "conflict")
	run("update", "cluster", cluster, "--zone", prior, "--name", "renamed-cluster", "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	clusterMovesAfterRead = true
	beforeUpdate := writes
	mu.Unlock()
	run("update", "cluster", cluster, "--zone", zone, "--name", "renamed-cluster", "--description", "", "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	if writes != beforeUpdate || clusterView["zoneUuid"] != prior {
		t.Error("cluster metadata update submitted after its zone changed")
	}
	clusterView["zoneUuid"] = zone
	mu.Unlock()
	checkServiceTable(t, run("update", "cluster", cluster, "--zone", zone, "--name", "renamed-cluster", "--description", "", "--yes", "-o", "table", "--fields", "name,zoneUuid,operationStatus"),
		"NAME ZONE UUID OPERATION STATUS", "renamed-cluster "+zone+" succeeded")
	mu.Lock()
	hasHost = true
	mu.Unlock()
	run("delete", "cluster", cluster, "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	hasHost, hostArrivesAfterRead = false, true
	before := writes
	mu.Unlock()
	run("delete", "cluster", cluster, "--zone", zone, "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	if writes != before || !hasHost || clusterView == nil {
		t.Error("cluster deletion submitted after a host became attached")
	}
	hasHost, hasBackup = false, true
	mu.Unlock()
	run("delete", "cluster", cluster, "--zone", zone, "--yes").check(t, 0)
	run("delete", "zone", zone, "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	hasBackup = false
	mu.Unlock()
	run("delete", "zone", zone, "--yes").check(t, 0)
	mu.Lock()
	defer mu.Unlock()
	if zoneView != nil || clusterView != nil || oldDefault || writes != 7 || jobs != 2 {
		t.Fatalf("topology cleanup did not reach its expected state: %d writes and %d polls", writes, jobs)
	}
}
