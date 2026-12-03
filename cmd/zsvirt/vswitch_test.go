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

func TestVSwitchCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		api            = "/zstack/v1/"
		id             = "8d000000000000000000000000000001"
		zone           = "8d000000000000000000000000000002"
		foreignZone    = "8d000000000000000000000000000003"
		cluster        = "8d000000000000000000000000000004"
		otherCluster   = "8d000000000000000000000000000005"
		foreign        = "8d000000000000000000000000000006"
		l2             = "8d000000000000000000000000000007"
		port           = "8d000000000000000000000000000008"
		host           = "8d000000000000000000000000000009"
		kernel         = "8d000000000000000000000000000010"
		dup            = "8d000000000000000000000000000011"
		pattern        = "8d000000000000000000000000000012"
		userBinding    = "8d000000000000000000000000000013"
		patternBinding = "8d000000000000000000000000000014"
		bondBinding    = "8d000000000000000000000000000015"
		bondingTag     = "uplink::bonding::active-backup::null"
		userTag        = "synthetic-switch-owner"
	)
	type row map[string]any
	var mu sync.Mutex
	var stored row
	var attached, otherAttached, childAttached bool
	var hasPort, hasNIC, hasKernel, isDefault, staleDetach, wrongL2, denyTagRead bool
	var omitBond, omitUserTag, rejectAfterCreate bool
	var requests, writes, jobs, bondReads, userReads int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		requests++
		w.Header().Set("Content-Type", "application/json")
		send := func(value row) { _ = json.NewEncoder(w).Encode(value) }
		detail := func(value row) {
			if value == nil {
				send(row{"inventories": []row{}})
			} else {
				send(row{"inventory": value})
			}
		}
		current := func(child, generic bool) row {
			if stored == nil {
				return nil
			}
			clusters := []string{}
			if attached && !child || childAttached && child {
				clusters = append(clusters, cluster)
			}
			if otherAttached {
				clusters = append(clusters, otherCluster)
			}
			if child {
				return row{"uuid": l2, "type": "portGroup", "vSwitchUuid": id, "zoneUuid": zone, "attachedClusterUuids": clusters}
			}
			result := row{}
			for key, value := range stored {
				result[key] = value
			}
			result["attachedClusterUuids"] = clusters
			if generic && wrongL2 {
				result["type"] = "portGroup"
			}
			return result
		}
		listGroups := func(resource string, group row) {
			if r.URL.Query().Get("q") != "vSwitchUuid="+id {
				t.Errorf("wrong child scope for %s", resource)
			}
			rows := []row{}
			if hasPort {
				rows = append(rows, group)
			}
			send(row{"inventories": rows, "total": len(rows)})
		}
		if r.Method != http.MethodGet {
			writes++
		}
		switch r.Method + " " + r.URL.Path {
		case "GET " + api + "zones/" + zone:
			detail(row{"uuid": zone})
		case "GET " + api + "clusters/" + cluster:
			detail(row{"uuid": cluster, "zoneUuid": zone})
		case "GET " + api + "clusters/" + foreign:
			detail(row{"uuid": foreign, "zoneUuid": foreignZone})
		case "GET " + api + "l2-networks/virtual-switch":
			send(row{"inventories": []row{{"uuid": id, "name": "example-switch"}, {"uuid": dup, "name": "example-switch"}}, "total": 2})
		case "GET " + api + "l2-networks":
			q := r.URL.Query()
			if q.Get("limit") != "2" || q.Get("replyWithCount") != "true" {
				t.Error("L2 compatibility lookup did not bound the name query")
			}
			switch q.Get("q") {
			case "name=example-switch", "name=renamed-switch":
				send(row{"inventories": []row{current(false, true)}, "total": 1})
			case "name=ordinary-l2":
				send(row{"inventories": []row{{"uuid": dup, "name": "ordinary-l2", "type": "L2NoVlanNetwork"}}, "total": 1})
			case "name=shared":
				send(row{"inventories": []row{{"uuid": id, "name": "shared", "type": "virtualSwitch"},
					{"uuid": dup, "name": "shared", "type": "L2VlanNetwork"}}, "total": 2})
			default:
				t.Error("L2 compatibility lookup used an unexpected name query")
				w.WriteHeader(http.StatusBadRequest)
			}
		case "GET " + api + "l2-networks/virtual-switch/" + id:
			detail(current(false, false))
		case "GET " + api + "l2-networks/virtual-switch/" + l2, "GET " + api + "l2-networks/" + l2:
			detail(nil)
		case "GET " + api + "l2-networks/" + id:
			detail(current(false, true))
		case "GET " + api + "l2-networks/port-group":
			listGroups("L2", current(true, false))
		case "GET " + api + "l3-networks/port-group":
			listGroups("L3", row{"uuid": port, "type": "portGroup", "vSwitchUuid": id, "l2NetworkUuid": l2})
		case "GET " + api + "hosts/" + host:
			detail(row{"uuid": host, "clusterUuid": cluster})
		case "GET " + api + "l3-networks/kernel-interfaces":
			if r.URL.Query().Get("q") != "l2NetworkUuid="+l2 {
				t.Error("unscoped kernel interface query")
			}
			rows := []row{}
			if hasKernel {
				rows = append(rows, row{"uuid": kernel, "l2NetworkUuid": l2, "hostUuid": host})
			}
			send(row{"inventories": rows, "total": len(rows)})
		case "GET " + api + "system-tags":
			if slices.Contains(r.URL.Query()["q"], "tag="+bondingTag) {
				bondReads++
				if r.URL.Query().Get("limit") != "2" || r.URL.Query().Get("replyWithCount") != "true" ||
					!slices.Equal(r.URL.Query()["q"], []string{"resourceUuid=" + id, "resourceType=L2NetworkVO", "tag=" + bondingTag}) || stored == nil {
					t.Error("did not pin the uplink tag readback to the created vSwitch")
				}
				rows := []row{}
				if !omitBond {
					rows = append(rows, row{"uuid": bondBinding, "tag": bondingTag, "resourceUuid": id, "resourceType": "L2NetworkVO"})
				}
				send(row{"inventories": rows, "total": len(rows)})
				return
			}
			if !slices.Equal(r.URL.Query()["q"], []string{"resourceUuid=" + id, "tag=virtualSwitch::default"}) {
				t.Error("did not scope default system tag to the vSwitch")
			}
			if denyTagRead {
				w.WriteHeader(http.StatusForbidden)
				send(row{"error": row{"description": "example permission denied"}})
				return
			}
			total := 0
			if isDefault {
				total = 1
			}
			send(row{"total": total})
		case "GET " + api + "user-tags":
			userReads++
			if r.URL.Query().Get("q") != "resourceUuid="+id || stored == nil {
				t.Error("did not scope user tags to the new vSwitch")
			}
			rows := []row{}
			if !omitUserTag {
				rows = append(rows, row{"uuid": userBinding, "resourceUuid": id, "resourceType": "L2NetworkVO", "tag": userTag})
			}
			if userReads > 1 {
				rows = append(rows, row{"uuid": patternBinding, "resourceUuid": id, "resourceType": "L2VirtualSwitchNetworkVO", "tagPatternUuid": pattern})
			}
			send(row{"inventories": rows, "total": len(rows)})
		case "GET " + api + "vm-instances/nics":
			if !slices.Equal(r.URL.Query()["q"], []string{"l3NetworkUuid=" + port, "vmInstance.clusterUuid=" + cluster}) {
				t.Error("did not scope use by VLAN and target cluster")
			}
			total := 0
			if hasNIC {
				total = 1
			}
			send(row{"total": total})
		case "POST " + api + "l2-networks/virtual-switch":
			var req struct {
				SystemTags []string
				UserTags   []string
				Params     row
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Params["zoneUuid"] != zone ||
				req.Params["resourceUuid"] != id || req.Params["name"] != "example-switch" ||
				req.Params["physicalInterface"] != "example-bond" || req.Params["vSwitchType"] != "OvsDpdk" ||
				req.Params["isDistributed"] != false || !slices.Equal(req.SystemTags, []string{bondingTag}) ||
				!slices.Equal(req.UserTags, []string{userTag}) {
				t.Errorf("native create did not honor the requested parameters: %v", err)
			}
			patterns, _ := req.Params["tagUuids"].([]any)
			if !slices.Equal(patterns, []any{pattern}) {
				t.Error("native create omitted the existing tag pattern")
			}
			stored = req.Params
			stored["uuid"], stored["type"] = id, "virtualSwitch"
			if rejectAfterCreate {
				w.WriteHeader(http.StatusBadRequest)
				send(row{"error": row{"description": "synthetic post-persistence tag rejection"}})
				return
			}
			detail(current(false, false))
		case "PUT " + api + "l2-networks/" + id + "/actions":
			var req struct{ UpdateL2Network row }
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil ||
				req.UpdateL2Network["name"] != "renamed-switch" || req.UpdateL2Network["description"] != "" {
				t.Errorf("update lost an explicit name or empty description: %v", err)
			}
			stored["name"], stored["description"] = req.UpdateL2Network["name"], req.UpdateL2Network["description"]
			detail(current(false, true))
		case "POST " + api + "l2-networks/" + id + "/clusters/" + cluster:
			var req struct {
				Params row `json:"null"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Params["l2ProviderType"] != "LinuxBridge" {
				t.Errorf("attach did not preserve its native REST parameters: %v", err)
			}
			w.Header().Set("Location", api+"api-jobs/example-switch")
			w.WriteHeader(http.StatusAccepted)
		case "GET " + api + "api-jobs/example-switch":
			jobs++
			attached, childAttached = true, true
			detail(current(false, true))
		case "DELETE " + api + "l2-networks/" + id + "/clusters/" + cluster:
			attached = false
			if !staleDetach {
				childAttached = false
			}
			detail(current(false, true))
		case "DELETE " + api + "l2-networks/" + id:
			if r.URL.Query().Get("deleteMode") != "Permissive" {
				t.Error("vSwitch delete omitted the permissive mode")
			}
			stored = nil
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected native vSwitch request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "vswitch", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "vswitch", "-o", "json", "--error-format", "json"}, args...)...)
	}
	mu.Lock()
	before := requests
	mu.Unlock()
	run("vswitch", "attach-cluster", id, "--cluster", cluster, "--dry-run", "--fields", "uuid").diagnostic(t, 2, "invalid_arguments")
	run("vswitch", "detach-cluster", id, "--cluster", cluster, "--yes", "-o", "table", "--fields", "unknown").diagnostic(t, 2, "invalid_arguments")
	mu.Lock()
	after := requests
	mu.Unlock()
	if after != before {
		t.Fatal("invalid table selection reached the management API")
	}
	checkTable := func(got result, values string) {
		t.Helper()
		got.check(t, 0)
		lines := strings.Split(strings.TrimSpace(got.out), "\n")
		if len(lines) != 2 || strings.Join(strings.Fields(lines[0]), " ") != "CLUSTER UUID ATTACHED CLUSTER UUIDS OPERATION STATUS" || strings.Join(strings.Fields(lines[1]), " ") != values {
			t.Fatalf("unexpected vSwitch selection: %q", got.out)
		}
	}
	columns := []string{"-o", "table", "--fields", "clusterUuid,attachedClusterUuids,operationStatus"}
	create := []string{"create", "vswitch", "example-switch", "--zone", zone, "--resource-uuid", id,
		"--physical-interface", "example-bond", "--vswitch-type", "OvsDpdk", "--distributed=false"}
	mu.Lock()
	before = requests
	mu.Unlock()
	run(append(slices.Clone(create), "--yes")...).diagnostic(t, 2, "invalid_arguments")
	run(append(slices.Clone(create), "--system-tag", "uplink::bonding::802.3ad::invalid", "--yes")...).diagnostic(t, 2, "invalid_arguments")
	run(append(slices.Clone(create), "--system-tag", "uplink::bonding::active-backup", "--yes")...).diagnostic(t, 2, "invalid_arguments")
	create = append(create, "--system-tag", "uplink::bonding::active-backup::layer2", "--user-tag", userTag, "--tag", pattern)
	run(append(slices.Clone(create), "--tag", pattern, "--yes")...).diagnostic(t, 2, "invalid_arguments")
	run(append(slices.Clone(create), "--user-tag", " ", "--yes")...).diagnostic(t, 2, "invalid_arguments")
	mu.Lock()
	if requests != before {
		t.Error("invalid create tag options reached the API")
	}
	mu.Unlock()
	lacpArgs := append(slices.Clone(create), "--dry-run")
	lacpArgs[slices.Index(lacpArgs, "--system-tag")+1] = "uplink::bonding::802.3ad::layer2+3"
	lacp := run(lacpArgs...)
	lacp.check(t, 0)
	if !strings.Contains(lacp.out, `"bondingHashPolicy": "layer2+3"`) {
		t.Fatalf("LACP preview did not show its hash policy: %s", lacp.out)
	}
	preview := run(append(slices.Clone(create), "--dry-run")...)
	preview.check(t, 0)
	if !strings.Contains(preview.out, `"bondingMode": "active-backup"`) || !strings.Contains(preview.out, `"bondingHashPolicy": "null"`) ||
		!strings.Contains(preview.out, `"tagCount": 3`) || strings.Contains(preview.out, userTag) || strings.Contains(preview.out, pattern) {
		t.Fatalf("preview did not protect tag values or normalize the bonding mode: %s", preview.out)
	}
	mu.Lock()
	if bondReads != 0 || userReads != 0 || writes != 0 {
		t.Error("vSwitch preview touched a tag binding or sent a write")
	}
	mu.Unlock()
	run(append(slices.Clone(create), "--yes")...).check(t, 0)
	run("update", "vswitch", "example-switch", "--name", "renamed-switch", "--yes").diagnostic(t, 5, "conflict")
	run("update", "l2-network", "shared", "--name", "renamed-switch", "--yes").diagnostic(t, 5, "conflict")
	run("update", "l2-network", "ordinary-l2", "--name", "renamed-switch", "--yes").diagnostic(t, 5, "conflict")
	run("update", "l2-network", "example-switch", "--name", "renamed-switch", "--uuid-only", "--yes").diagnostic(t, 2, "invalid_arguments")
	run("delete", "l2-networks", l2, "--yes").diagnostic(t, 4, "not_found")
	run("l2-network", "attach-cluster", "ordinary-l2", "--cluster", cluster, "--yes").diagnostic(t, 5, "conflict")
	checkServiceTable(t, run("update", "vswitch", id, "--name", "renamed-switch", "--dry-run", "-o", "table", "--fields", "name,zoneUuid,operationStatus"),
		"NAME ZONE UUID OPERATION STATUS", "renamed-switch "+zone+" skipped")
	checkServiceTable(t, run("update", "l2-network", "example-switch", "--name", "renamed-switch", "--description", "", "--yes", "-o", "table", "--fields", "zoneUuid,name,operationStatus"),
		"ZONE UUID NAME OPERATION STATUS", zone+" renamed-switch succeeded")
	run("update", "vswitch", id, "--name", "renamed-switch", "--yes").check(t, 0)
	mu.Lock()
	hasPort, otherAttached, wrongL2 = true, true, true
	mu.Unlock()
	run("vswitch", "attach-cluster", id, "--cluster", cluster, "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	wrongL2, isDefault = false, true
	mu.Unlock()
	run("vswitch", "attach-cluster", id, "--cluster", foreign, "--yes").diagnostic(t, 5, "conflict")
	run("vswitch", "attach-cluster", id, "--cluster", cluster, "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	isDefault, denyTagRead = false, true
	mu.Unlock()
	run("vswitch", "attach-cluster", id, "--cluster", cluster, "--yes").diagnostic(t, 3, "authentication_failed")
	mu.Lock()
	denyTagRead = false
	mu.Unlock()
	checkTable(run(append([]string{"vswitch", "attach-cluster", id, "--cluster", cluster, "--dry-run"}, columns...)...), cluster+" ["+otherCluster+"] skipped")
	checkTable(run(append([]string{"l2-network", "attach-cluster", "renamed-switch", "--cluster", cluster, "--l2-provider-type", "LinuxBridge", "--yes"}, columns...)...), cluster+" ["+cluster+" "+otherCluster+"] succeeded")
	checkTable(run(append([]string{"vswitch", "attach-cluster", id, "--cluster", cluster, "--yes"}, columns...)...), cluster+" ["+cluster+" "+otherCluster+"] skipped")
	checkTable(run("l2-network", "--dry-run", "--fields", "clusterUuid,attachedClusterUuids,operationStatus",
		"attach-cluster", "renamed-switch", "--cluster", cluster, "-o", "table"), cluster+" ["+cluster+" "+otherCluster+"] skipped")
	run("delete", "vswitch", id, "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	hasNIC = true
	mu.Unlock()
	run("l2-network", "detach-cluster", id, "--cluster", cluster, "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	hasNIC, hasKernel = false, true
	mu.Unlock()
	run("vswitch", "detach-cluster", id, "--cluster", cluster, "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	hasKernel, staleDetach = false, true
	mu.Unlock()
	unknown := run("vswitch", "detach-cluster", id, "--cluster", cluster, "--yes")
	unknown.check(t, 5)
	if !strings.Contains(unknown.out, `"outcome": "unknown"`) {
		t.Fatal("partial detach reported a confirmed outcome")
	}
	run("vswitch", "detach-cluster", id, "--cluster", cluster, "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	attached, staleDetach = true, false
	mu.Unlock()
	checkTable(run(append([]string{"l2-network", "detach-cluster", "renamed-switch", "--cluster", cluster, "--yes"}, columns...)...), cluster+" ["+otherCluster+"] succeeded")
	mu.Lock()
	otherAttached = false
	mu.Unlock()
	run("delete", "vswitch", id, "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	hasPort = false
	mu.Unlock()
	run("delete", "l2-networks", "renamed-switch", "--yes").check(t, 0)
	mu.Lock()
	if stored != nil || writes != 6 || jobs != 1 || bondReads != 1 || userReads != 2 {
		t.Errorf("unexpected vSwitch state: writes=%d polls=%d, system tag reads=%d, user tag reads=%d", writes, jobs, bondReads, userReads)
	}
	mu.Unlock()
	t.Run("unconfirmed tag bindings after creation", func(t *testing.T) {
		for index, label := range []string{"missing bonding tag", "missing literal user tag", "API failure after persistence"} {
			mu.Lock()
			before := writes
			omitBond, omitUserTag, rejectAfterCreate = index == 0, index == 1, index == 2
			mu.Unlock()
			result := run(append(slices.Clone(create), "--yes")...)
			result.check(t, 5)
			if !strings.Contains(result.out, `"outcome": "unknown"`) || !strings.Contains(result.out, id) ||
				!strings.Contains(result.err, `"phase":"resource"`) || strings.Contains(result.err, userTag) {
				t.Fatalf("%s hid the unconfirmed vSwitch identity: %+v", label, result)
			}
			run("delete", "vswitch", id, "--yes").check(t, 0)
			mu.Lock()
			if writes != before+2 || stored != nil {
				t.Errorf("%s unexpectedly retried creation or left the test switch behind", label)
			}
			mu.Unlock()
		}
	})
}

func TestVSwitchDetailCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		api     = "/zstack/v1/"
		id      = "8e000000000000000000000000000001"
		zone    = "8e000000000000000000000000000002"
		cluster = "8e000000000000000000000000000003"
		child   = "8e000000000000000000000000000004"
		port    = "8e000000000000000000000000000005"
		binding = "8e000000000000000000000000000006"
		second  = "8e000000000000000000000000000007"
	)
	type row = map[string]any
	var mu sync.Mutex
	mode := "configured"
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		requests++
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet {
			t.Errorf("vSwitch detail sent a mutation: %s", r.Method)
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		send := func(value row) { _ = json.NewEncoder(w).Encode(value) }
		collection := func(items ...row) {
			if items == nil {
				items = []row{}
			}
			send(row{"inventories": items, "total": len(items)})
		}
		switch r.URL.Path {
		case api + "l2-networks/virtual-switch/" + id, api + "l2-networks/" + id:
			switchRow := row{"uuid": id, "type": "virtualSwitch", "isDistributed": true, "zoneUuid": zone,
				"physicalInterface": "example-bond", "attachedClusterUuids": []string{cluster}}
			if mode == "empty" {
				delete(switchRow, "physicalInterface")
				delete(switchRow, "attachedClusterUuids")
			}
			if mode == "wrong-root" && r.URL.Path == api+"l2-networks/"+id {
				switchRow["type"] = "portGroup"
			}
			send(row{"inventory": switchRow})
		case api + "l2-networks/port-group", api + "l3-networks/port-group":
			q := r.URL.Query()
			if q.Get("q") != "vSwitchUuid="+id || q.Get("replyWithCount") != "true" || q.Get("sort") != "+uuid" {
				t.Error("port group collection was not scoped and paginated by vSwitch")
			}
			if mode == "empty" {
				collection()
				return
			}
			if r.URL.Path == api+"l2-networks/port-group" {
				childClusters := []string{cluster}
				if mode == "different-clusters" {
					childClusters = []string{}
				}
				collection(row{"uuid": child, "type": "portGroup", "vSwitchUuid": id, "zoneUuid": zone, "attachedClusterUuids": childClusters})
				return
			}
			backing := child
			if mode == "wrong-backing" {
				backing = second
			}
			collection(row{"uuid": port, "type": "portGroup", "vSwitchUuid": id, "zoneUuid": zone, "l2NetworkUuid": backing,
				"vlanId": 0, "vlanMode": "ACCESS"})
		case api + "system-tags":
			q := r.URL.Query()
			if !slices.Equal(q["q"], []string{"resourceUuid=" + id, "resourceType=L2NetworkVO", "tag~=uplink::bonding::%"}) ||
				q.Get("limit") != "2" || q.Get("replyWithCount") != "true" {
				t.Error("bonding query used the wrong L2 scope or page bound")
			}
			switch mode {
			case "restricted":
				w.WriteHeader(http.StatusForbidden)
			case "empty", "missing":
				collection()
			default:
				tag := row{"uuid": binding, "resourceUuid": id, "resourceType": "L2NetworkVO",
					"tag": "uplink::bonding::802.3ad::layer2+3"}
				switch mode {
				case "duplicate":
					collection(tag, row{"uuid": second, "resourceUuid": id, "resourceType": "L2NetworkVO",
						"tag": "uplink::bonding::active-backup::null"})
				case "foreign":
					tag["resourceUuid"] = second
					collection(tag)
				default:
					collection(tag)
				}
			}
		default:
			t.Errorf("unexpected vSwitch detail path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-key", "login", server.URL, "--context-name", "vlan", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "vlan", "-o", "json", "--error-format", "json", "describe", "vswitch"}, args...)...)
	}
	mu.Lock()
	before := requests
	mu.Unlock()
	run("example-switch").diagnostic(t, 2, "invalid_arguments")
	run(id, "--request-timeout", "0s").diagnostic(t, 2, "invalid_arguments")
	mu.Lock()
	if requests != before {
		t.Error("invalid detail arguments reached the API")
	}
	mu.Unlock()
	for _, sample := range []struct {
		mode, status string
		tokens       []string
	}{
		{"configured", "configured", []string{id, child, port, cluster, `"matchesSwitchClusters": true`, `"bondingHashPolicy": "layer2+3"`}},
		{"different-clusters", "configured", []string{`"matchesSwitchClusters": false`}},
		{"restricted", "restricted", []string{child, port}},
		{"empty", "unconfigured", []string{`"l2PortGroups": []`, `"portGroups": []`, `"attachedClusterUuids": []`}},
		{"missing", "missing", []string{`"physicalInterface": "example-bond"`}},
		{"duplicate", "conflict", nil},
		{"foreign", "conflict", nil},
		{"wrong-root", "conflict", nil},
		{"wrong-backing", "conflict", nil},
	} {
		t.Run(sample.mode, func(t *testing.T) {
			mu.Lock()
			mode = sample.mode
			mu.Unlock()
			got := run(id)
			if sample.status == "conflict" {
				got.diagnostic(t, 5, "conflict")
				if got.out != "" {
					t.Fatalf("conflicting detail returned data: %s", got.out)
				}
				return
			}
			got.check(t, 0)
			var detail struct{ Uplink struct{ Status string } }
			if err := json.Unmarshal([]byte(got.out), &detail); err != nil || detail.Uplink.Status != sample.status {
				t.Fatalf("expected uplink status %s: %s", sample.status, got.out)
			}
			for _, token := range sample.tokens {
				if !strings.Contains(got.out, token) {
					t.Fatalf("detail omitted %s: %s", token, got.out)
				}
			}
		})
	}
}
