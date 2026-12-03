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

func TestBasicL3NetworkCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		api  = "/zstack/v1/"
		id   = "82000000000000000000000000000001"
		l2   = "82000000000000000000000000000002"
		zone = "82000000000000000000000000000003"
		job  = "82000000000000000000000000000004"
		tag  = "82000000000000000000000000000005"
		kind = "L3BasicNetwork"
	)
	type row = map[string]any
	var mu sync.Mutex
	var stored row
	var occupied, missingType, loseUpdate, denyKernel bool
	var writes, polls int
	backing := row{"uuid": l2, "type": "L2VlanNetwork", "name": "example-vlan", "zoneUuid": zone}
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
		case "GET " + api + "l2-networks/" + l2:
			send(row{"inventory": backing})
		case "GET " + api + "l2-networks":
			if r.URL.Query().Get("q") != "name=example-vlan" {
				t.Error("basic L3 lookup did not use the exact backing name")
			}
			send(row{"inventories": []row{backing}, "total": 1})
		case "GET " + api + "l3-networks":
			items := []row{}
			if stored != nil && r.URL.Query().Get("q") == "name="+stored["name"].(string) {
				items = append(items, stored)
			}
			send(row{"inventories": items, "total": len(items)})
		case "GET " + api + "l3-networks/types":
			types := []string{"portGroup"}
			if !missingType {
				types = append(types, kind)
			}
			send(row{"types": types})
		case "GET " + api + "l3-networks/" + id:
			detail()
		case "POST " + api + "l3-networks":
			writes++
			var req struct {
				Params row      `json:"params"`
				Tags   []string `json:"userTags"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil ||
				req.Params["type"] != kind || req.Params["l2NetworkUuid"] != l2 || req.Params["resourceUuid"] != id ||
				req.Params["ipVersion"] != float64(6) || req.Params["enableIPAM"] != false ||
				req.Params["vSwitchUuid"] != nil || req.Params["vlan"] != nil ||
				len(req.Tags) != 1 || req.Tags[0] != "example-tag" {
				t.Errorf("unexpected basic L3 creation: %+v, %v", req, err)
			}
			stored = row{"uuid": id, "l2NetworkUuid": l2, "zoneUuid": zone, "type": kind, "name": req.Params["name"],
				"description": req.Params["description"], "system": false, "category": "Private", "ipVersion": 6, "enableIPAM": false}
			w.Header().Set("Location", api+"api-jobs/"+job)
			w.WriteHeader(http.StatusAccepted)
			send(row{})
		case "GET " + api + "api-jobs/" + job:
			polls++
			detail()
		case "GET " + api + "user-tags":
			if r.URL.Query().Get("q") != "resourceUuid="+id || stored == nil {
				t.Error("tag readback was not scoped to the created L3")
			}
			send(row{"inventories": []row{{"uuid": tag, "resourceUuid": id, "resourceType": "L3NetworkVO", "tag": "example-tag"}}, "total": 1})
		case "PUT " + api + "l3-networks/" + id + "/actions":
			writes++
			var req map[string]row
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil ||
				req["updateL3Network"]["name"] != "renamed-l3" || req["updateL3Network"]["description"] != "" {
				t.Errorf("unexpected basic L3 update: %+v, %v", req, err)
			}
			if !loseUpdate {
				stored["name"], stored["description"] = "renamed-l3", ""
			}
			detail()
		case "GET " + api + "vm-instances/nics", "GET " + api + "l3-networks/kernel-interfaces", "GET " + api + "vips":
			if r.URL.Query().Get("q") != "l3NetworkUuid="+id || r.URL.Query().Get("count") != "true" {
				t.Error("basic L3 deletion did not scope dependency count")
			}
			if denyKernel && r.URL.Path == api+"l3-networks/kernel-interfaces" {
				w.WriteHeader(http.StatusForbidden)
				break
			}
			total := 0
			if occupied && r.URL.Path == api+"vips" {
				total = 1
			}
			send(row{"total": total})
		case "DELETE " + api + "l3-networks/" + id:
			writes++
			if r.URL.Query().Get("deleteMode") != "Permissive" {
				t.Error("basic L3 did not use permissive deletion")
			}
			stored = nil
			send(row{})
		default:
			t.Errorf("unexpected basic L3 request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "basic", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "basic", "-o", "json", "--error-format", "json"}, args...)...)
	}
	create := []string{"create", "l3-network", "example-basic", "--l2-network", "example-vlan",
		"--resource-uuid", id, "--description=initial", "--ip-version=6", "--enable-ipam=false", "--user-tag", "example-tag"}
	run(append(create, "--type=portGroup", "--dry-run")...).diagnostic(t, 5, "conflict")
	run(append(create, "--type=L3VpcNetwork", "--yes")...).diagnostic(t, 2, "invalid_arguments")
	run(append(create, "--vswitch="+zone, "--yes")...).diagnostic(t, 2, "invalid_arguments")
	mu.Lock()
	missingType = true
	mu.Unlock()
	run(append(create, "--dry-run")...).diagnostic(t, 5, "conflict")
	mu.Lock()
	missingType = false
	mu.Unlock()
	preview := run(append(create, "--type="+kind, "--dry-run")...)
	preview.check(t, 0)
	if !strings.Contains(preview.out, zone) || !strings.Contains(preview.out, l2) || !strings.Contains(preview.out, kind) ||
		strings.Contains(preview.out, "example-tag") || strings.Contains(preview.out, "vlanMode") {
		t.Fatalf("basic L3 preview lost scope or disclosed tag values: %s", preview.out)
	}
	mu.Lock()
	if writes != 0 || stored != nil {
		t.Error("preview or rejected command changed the basic L3")
	}
	mu.Unlock()
	run(append(create, "--yes")...).check(t, 0)
	run(append(create, "--yes")...).diagnostic(t, 5, "conflict")
	mu.Lock()
	loseUpdate = true
	mu.Unlock()
	failed := run("update", "l3-network", id, "--name=renamed-l3", "--description=", "--yes")
	failed.check(t, 5)
	if !strings.Contains(failed.out, `"outcome": "unknown"`) || !strings.Contains(failed.out, id) {
		t.Fatalf("basic L3 mismatch lost the exact identity: %+v", failed)
	}
	mu.Lock()
	loseUpdate, occupied = false, true
	mu.Unlock()
	checkServiceTable(t, run("update", "l3-network", "example-basic", "--name=renamed-l3", "--description=", "--yes",
		"-o", "table", "--fields", "name,l2NetworkUuid,operationStatus"), "NAME L2 NETWORK UUID OPERATION STATUS", "renamed-l3 "+l2+" succeeded")
	run("delete", "l3-network", id, "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	occupied, denyKernel = false, true
	mu.Unlock()
	run("delete", "l3-network", id, "--dry-run").diagnostic(t, 3, "authentication_failed")
	mu.Lock()
	denyKernel = false
	mu.Unlock()
	run("delete", "l3-network", "renamed-l3", "--dry-run").check(t, 0)
	run("delete", "l3-network", "renamed-l3", "--yes").check(t, 0)
	mu.Lock()
	defer mu.Unlock()
	if stored != nil || writes != 4 || polls != 1 {
		t.Fatalf("basic L3 cleanup or submit counts differed: present=%t writes=%d polls=%d", stored != nil, writes, polls)
	}
}
