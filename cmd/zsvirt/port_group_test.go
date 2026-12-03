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

func TestPortGroupResourceCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		api            = "/zstack/v1/"
		path           = api + "l3-networks/port-group"
		group          = "88000000000000000000000000000001"
		parent         = "88000000000000000000000000000002"
		other          = "88000000000000000000000000000003"
		l2             = "88000000000000000000000000000004"
		pattern        = "88000000000000000000000000000005"
		userBinding    = "88000000000000000000000000000006"
		patternBinding = "88000000000000000000000000000007"
		userTag        = "synthetic-port-group-tag"
		systemTag      = "synthetic-port-group::policy"
	)
	type row map[string]any
	var mu sync.Mutex
	var present, occupied, denyKernel, retain, missingTag, failAfterCreate, legacyCreate bool
	var writes, polls, switchReads, tagReads int
	name, description := "example-port-group", "example"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		send := func(value row) { _ = json.NewEncoder(w).Encode(value) }
		detail := func(value row) { send(row{"inventory": value}) }
		properties := func() row {
			return row{"uuid": group, "name": name, "description": description, "vSwitchUuid": parent,
				"l2NetworkUuid": l2, "type": "portGroup", "vlanId": 0, "vlanMode": "TRUNK", "vlanRanges": "110-112,200", "category": "Private",
				"ipVersion": 6, "enableIPAM": false, "system": false}
		}
		switch r.Method + " " + r.URL.Path {
		case "GET " + api + "l2-networks/virtual-switch/" + parent:
			switchReads++
			detail(row{"uuid": parent})
		case "GET " + api + "l2-networks/virtual-switch/" + other:
			detail(row{"uuid": other})
		case "GET " + path + "/" + group, "GET " + api + "l3-networks/" + group:
			if present {
				detail(properties())
			} else {
				send(row{"inventories": []row{}})
			}
		case "GET " + api + "l2-networks/port-group/" + l2, "GET " + api + "l2-networks/" + l2:
			detail(row{"uuid": l2, "vSwitchUuid": parent, "type": "portGroup", "vlanId": 0, "vlanMode": "TRUNK", "vlanRanges": "110-112,200"})
		case "GET " + api + "l2-networks":
			var items []row
			switch r.URL.Query().Get("q") {
			case "name=example-backing":
				items = []row{{"uuid": l2, "name": "example-backing", "type": "portGroup"}}
			case "name=example-ordinary-l2":
				items = []row{{"uuid": other, "name": "example-ordinary-l2", "type": "L2VlanNetwork"}}
			}
			send(row{"inventories": append([]row{}, items...), "total": len(items)})
		case "GET " + api + "l3-networks":
			var items []row
			switch r.URL.Query().Get("q") {
			case "name=example-ordinary-l3":
				items = []row{{"uuid": other, "name": "example-ordinary-l3", "type": "L3BasicNetwork"}}
			case "name=example-ambiguous":
				items = []row{{"uuid": group, "name": "example-ambiguous"}, {"uuid": other, "name": "example-ambiguous"}}
			case "name=" + name:
				if present {
					items = []row{properties()}
				}
			}
			send(row{"inventories": append([]row{}, items...), "total": len(items)})
		case "GET " + api + "user-tags":
			tagReads++
			if r.URL.Query().Get("q") != "resourceUuid="+group || !present {
				t.Error("tag readback did not pin the new port group")
			}
			items := []row{}
			if !missingTag {
				items = append(items, row{"uuid": userBinding, "resourceUuid": group, "resourceType": "L3NetworkVO", "tag": userTag})
			}
			if tagReads > 1 {
				items = append(items, row{"uuid": patternBinding, "resourceUuid": group, "resourceType": "PortGroupVO", "tagPatternUuid": pattern})
			}
			send(row{"inventories": items, "total": len(items)})
		case "GET " + path:
			filter := r.URL.Query()["q"]
			if !slices.Contains(filter, "vSwitchUuid="+parent) {
				t.Error("port group name query omitted its vSwitch")
			}
			rows := []row{}
			if slices.Contains(filter, "name=example-conflict") {
				rows = append(rows, row{"uuid": other, "name": "example-conflict"})
			} else if present && slices.Contains(filter, "name="+name) {
				rows = append(rows, properties())
			}
			send(row{"inventories": rows, "total": len(rows)})
		case "GET " + api + "vm-instances/nics", "GET " + api + "l3-networks/kernel-interfaces", "GET " + api + "vips":
			if r.URL.Query().Get("q") != "l3NetworkUuid="+group || r.URL.Query().Get("count") != "true" {
				t.Error("occupancy count did not include the exact group scope")
			}
			if denyKernel && r.URL.Path == api+"l3-networks/kernel-interfaces" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			if occupied && r.URL.Path == api+"vips" {
				send(row{"total": 1})
			} else {
				send(row{"total": 0})
			}
		case "POST " + path:
			writes++
			var req struct {
				Params               row
				UserTags, SystemTags []string
			}
			if json.NewDecoder(r.Body).Decode(&req) != nil ||
				req.Params["name"] != name || req.Params["resourceUuid"] != group ||
				req.Params["vSwitchUuid"] != parent || req.Params["vlanMode"] != "TRUNK" ||
				req.Params["vlan"] != float64(0) || req.Params["vlanRanges"] != "110-112,200" ||
				req.Params["ipVersion"] != float64(6) || req.Params["enableIPAM"] != false ||
				legacyCreate && req.Params["l2NetworkUuid"] != l2 {
				t.Errorf("wrong native group create request: %+v", req)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			patterns, _ := req.Params["tagUuids"].([]any)
			if !slices.Equal(patterns, []any{pattern}) || !slices.Equal(req.UserTags, []string{userTag}) ||
				!slices.Equal(req.SystemTags, []string{systemTag}) {
				t.Error("native group create request lost its tag parameters")
			}
			if failAfterCreate {
				present = true
				w.WriteHeader(http.StatusBadRequest)
				send(row{"error": row{"details": "synthetic tag rejection after persistence"}})
				return
			}
			w.Header().Set("Location", "/zstack/v1/api-jobs/example-port-group")
			w.WriteHeader(http.StatusAccepted)
		case "GET " + api + "api-jobs/example-port-group":
			polls++
			present = true
			detail(row{"uuid": group})
		case "PUT " + path + "/" + group + "/actions":
			writes++
			var req map[string]row
			if json.NewDecoder(r.Body).Decode(&req) != nil || len(req) != 1 ||
				req["updatePortGroup"]["name"] != "example-renamed" || req["updatePortGroup"]["description"] != "" {
				t.Errorf("wrong native group update request: %+v", req)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			name, description = "example-renamed", ""
			detail(row{"uuid": group})
		case "DELETE " + path + "/" + group:
			writes++
			if !present || occupied || denyKernel || r.URL.Query().Get("deleteMode") != "Permissive" {
				t.Error("port group deletion used incorrect scope or mode")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if !retain {
				present = false
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected action %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "net", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "net", "-o", "json", "--error-format", "json"}, args...)...)
	}
	create := func(flags ...string) result {
		return run(append([]string{"create", "port-group", "example-port-group", "--resource-uuid", group, "--vswitch", parent,
			"--vlan", "0", "--vlan-mode", "TRUNK", "--vlan-ranges", "110-112,200", "--ip-version", "6", "--enable-ipam=false"}, flags...)...)
	}
	create().diagnostic(t, 2, "invalid_arguments")
	create("--dry-run").check(t, 0)
	create("--vlan-ranges", "200-110", "--yes").diagnostic(t, 2, "invalid_arguments")
	create("--tag", "invalid-uuid", "--yes").diagnostic(t, 2, "invalid_arguments")
	create("--user-tag", " ", "--yes").diagnostic(t, 2, "invalid_arguments")
	tagged := []string{"--tag", pattern, "--user-tag", userTag, "--system-tag", systemTag}
	plan := create(append(slices.Clone(tagged), "--dry-run")...)
	plan.check(t, 0)
	if !strings.Contains(plan.out, `"tagTargetUuid": "`+group+`"`) || !strings.Contains(plan.out, `"tagCount": 3`) ||
		strings.Contains(plan.out, userTag) || strings.Contains(plan.out, systemTag) {
		t.Fatalf("port group preview did not protect tag values or show the target UUID: %s", plan.out)
	}
	mu.Lock()
	if writes != 0 || tagReads != 0 {
		t.Error("port group preview contacted a tag API or caused a write")
	}
	mu.Unlock()
	created := create(append(slices.Clone(tagged), "--yes")...)
	created.check(t, 0)
	if !strings.Contains(created.out, `"l2NetworkUuid": "`+l2+`"`) {
		t.Fatalf("creation did not read back the native relationship: %s", created.out)
	}
	create("--yes").diagnostic(t, 5, "conflict")
	run("update", "port-group", group, "--vswitch", other, "--name", "example-renamed", "--yes").diagnostic(t, 5, "conflict")
	run("update", "port-group", group, "--vswitch", parent, "--name", "example-conflict", "--yes").diagnostic(t, 5, "conflict")
	previewUpdate := run("update", "port-group", group, "--vswitch", parent, "--name", "example-renamed", "--dry-run",
		"-o", "table", "--fields", "name,vlanMode,operationStatus")
	previewUpdate.check(t, 0)
	if !strings.Contains(strings.Join(strings.Fields(previewUpdate.out), " "), "example-renamed TRUNK skipped") {
		t.Fatalf("port group update preview lost requested or current values: %s", previewUpdate.out)
	}
	updated := run("update", "port-group", group, "--vswitch", parent, "--name", "example-renamed", "--description=", "--yes",
		"-o", "table", "--fields", "name,l2NetworkUuid,operationStatus")
	updated.check(t, 0)
	if !strings.Contains(strings.Join(strings.Fields(updated.out), " "), "example-renamed "+l2+" succeeded") {
		t.Fatalf("port group table did not confirm the updated metadata: %s", updated.out)
	}
	run("update", "port-group", group, "--vswitch", parent, "--name", "example-renamed", "--description=", "--yes").check(t, 0)
	remove := func(flag string) result { return run("delete", "port-group", group, "--vswitch", parent, flag) }
	mu.Lock()
	denyKernel = true
	mu.Unlock()
	remove("--yes").diagnostic(t, 3, "authentication_failed")
	mu.Lock()
	denyKernel, occupied = false, true
	mu.Unlock()
	remove("--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	occupied, retain = false, true
	mu.Unlock()
	remove("--dry-run").check(t, 0)
	unconfirmed := remove("--yes")
	unconfirmed.check(t, 5)
	if !strings.Contains(unconfirmed.out, `"outcome": "unknown"`) || !strings.Contains(unconfirmed.err, `"phase":"resource"`) {
		t.Fatalf("deletion with a retained record was not reported: %+v", unconfirmed)
	}
	mu.Lock()
	retain = false
	beforeReads := switchReads
	mu.Unlock()
	remove("--yes").check(t, 0)
	mu.Lock()
	if writes != 4 || polls != 1 || tagReads != 2 || present || switchReads != beforeReads+2 {
		t.Errorf("unexpected port group effects: writes %d, polls %d, still exists %t, parent reads %d", writes, polls, present, switchReads-beforeReads)
	}
	name, description = "example-port-group", "example"
	missingTag = true
	mu.Unlock()
	checkUnknown := func(got result) {
		t.Helper()
		got.check(t, 5)
		if !strings.Contains(got.out, `"outcome": "unknown"`) || !strings.Contains(got.out, group) ||
			!strings.Contains(got.err, `"phase":"resource"`) || strings.Contains(got.err, "synthetic tag rejection") {
			t.Fatalf("expected an unconfirmed tag result with the new port group UUID: %+v", got)
		}
	}
	checkUnknown(create(append(slices.Clone(tagged), "--yes")...))
	remove("--yes").check(t, 0)
	mu.Lock()
	failAfterCreate = true
	mu.Unlock()
	checkUnknown(create(append(slices.Clone(tagged), "--yes")...))
	remove("--yes").check(t, 0)
	mu.Lock()
	if writes != 8 || polls != 2 || tagReads != 3 || present {
		mu.Unlock()
		t.Fatal("a tag failure caused an automatic retry or left a synthetic port group behind")
	}
	mu.Unlock()

	t.Run("legacy L3 lifecycle retains native scope", func(t *testing.T) {
		mu.Lock()
		failAfterCreate, missingTag, legacyCreate = false, false, true
		mu.Unlock()
		createLegacy := func(backing string, flags ...string) result {
			args := []string{"create", "l3-network", "example-port-group", "--l2-network", backing,
				"--resource-uuid", group, "--ip-version", "6", "--enable-ipam=false"}
			return run(append(append(args, tagged...), flags...)...)
		}
		createLegacy("", "--dry-run").diagnostic(t, 2, "invalid_arguments")
		createLegacy(l2, "--type", "L3BasicNetwork", "--yes").diagnostic(t, 2, "invalid_arguments")
		createLegacy("example-ordinary-l2", "--type", "portGroup", "--yes").diagnostic(t, 5, "conflict")
		createLegacy(l2, "--vswitch", other, "--yes").diagnostic(t, 5, "conflict")
		preview := createLegacy("example-backing", "--type", "portGroup", "--dry-run")
		preview.check(t, 0)
		if !strings.Contains(preview.out, parent) || !strings.Contains(preview.out, l2) {
			t.Fatal("legacy L3 creation preview did not infer the exact native scope")
		}
		mu.Lock()
		if writes != 8 || present {
			mu.Unlock()
			t.Fatal("legacy previews or rejected requests wrote to the API")
		}
		mu.Unlock()
		createLegacy("example-backing", "--yes").check(t, 0)

		run("update", "l3-network", "example-ordinary-l3", "--description=another", "--yes").diagnostic(t, 5, "conflict")
		run("update", "l3-network", "example-ambiguous", "--description=another", "--yes").diagnostic(t, 5, "conflict")
		run("update", "l3-network", group, "--vswitch", other, "--description=another", "--yes").diagnostic(t, 5, "conflict")
		updated := run("update", "l3-network", "example-port-group", "--name", "example-renamed", "--description=", "--yes")
		updated.check(t, 0)
		if !strings.Contains(updated.out, "example-renamed") || !strings.Contains(updated.out, parent) {
			t.Fatal("legacy update did not read back the new name and its parent")
		}
		mu.Lock()
		occupied = true
		mu.Unlock()
		run("delete", "l3-network", "example-renamed", "--yes").diagnostic(t, 5, "conflict")
		mu.Lock()
		occupied = false
		mu.Unlock()
		run("delete", "l3-network", "example-renamed", "--yes").check(t, 0)
		mu.Lock()
		defer mu.Unlock()
		if writes != 11 || polls != 3 || present {
			t.Fatalf("legacy L3 lifecycle did not write each action once and clean up: writes=%d polls=%d present=%t", writes, polls, present)
		}
	})
}

func TestPortGroupExistingL2CLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		api        = "/zstack/v1/"
		path       = api + "l3-networks/port-group"
		l2Path     = api + "l2-networks/port-group/"
		group      = "8c000000000000000000000000000001"
		parent     = "8c000000000000000000000000000002"
		backing    = "8c000000000000000000000000000003"
		other      = "8c000000000000000000000000000004"
		vlanRanges = "110-112,200"
	)
	type row map[string]any
	var mu sync.Mutex
	var mismatch, deny, present, system, expectSystem, staleClassification bool
	var writes, requests int
	category := "Private"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		requests++
		w.Header().Set("Content-Type", "application/json")
		send := func(value row) { _ = json.NewEncoder(w).Encode(value) }
		switch r.Method + " " + r.URL.Path {
		case "GET " + api + "l2-networks/virtual-switch/" + parent:
			send(row{"inventory": row{"uuid": parent}})
		case "GET " + path:
			if r.URL.Query().Get("replyWithCount") != "true" ||
				!slices.Contains(r.URL.Query()["q"], "vSwitchUuid="+parent) || !slices.Contains(r.URL.Query()["q"], "name=example-reuse") {
				t.Error("new port group name query lacked exact vSwitch scope")
			}
			send(row{"inventories": []row{}, "total": 0})
		case "GET " + path + "/" + group:
			if present {
				linked := backing
				if mismatch {
					linked = other
				}
				send(row{"inventory": row{"uuid": group, "name": "example-reuse", "type": "portGroup", "vSwitchUuid": parent,
					"l2NetworkUuid": linked, "vlanId": 0, "vlanMode": "TRUNK", "vlanRanges": vlanRanges, "category": category, "system": system}})
			} else {
				send(row{"inventories": []row{}})
			}
		case "GET " + l2Path + backing:
			if deny {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			send(row{"inventory": row{"uuid": backing, "type": "portGroup", "vSwitchUuid": parent, "vlanId": 0, "vlanMode": "TRUNK", "vlanRanges": vlanRanges}})
		case "GET " + l2Path + other:
			send(row{"inventory": row{"uuid": other, "type": "portGroup", "vSwitchUuid": backing, "vlanId": 0, "vlanMode": "ACCESS"}})
		case "GET " + strings.TrimSuffix(l2Path, "/"):
			query := r.URL.Query()
			if query.Get("limit") != "2" || query.Get("replyWithCount") != "true" {
				t.Error("expected a bounded L2 name lookup")
			}
			var items = []row{}
			name := strings.TrimPrefix(query.Get("q"), "name=")
			if name == "example-backing" || name == "ambiguous-backing" {
				items = append(items, row{"uuid": backing, "name": name, "type": "portGroup", "vSwitchUuid": parent,
					"vlanId": 0, "vlanMode": "TRUNK", "vlanRanges": vlanRanges})
			}
			if name == "ambiguous-backing" {
				items = append(items, row{"uuid": other, "name": name, "type": "portGroup", "vSwitchUuid": parent,
					"vlanId": 0, "vlanMode": "ACCESS"})
			}
			send(row{"inventories": items, "total": len(items)})
		case "GET " + api + "vm-instances/nics", "GET " + api + "l3-networks/kernel-interfaces", "GET " + api + "vips":
			send(row{"total": 0})
		case "POST " + path:
			writes++
			var request struct{ Params row }
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Params["resourceUuid"] != group ||
				request.Params["l2NetworkUuid"] != backing || request.Params["vSwitchUuid"] != parent ||
				request.Params["vlan"] != float64(0) || request.Params["vlanMode"] != "TRUNK" || request.Params["vlanRanges"] != vlanRanges ||
				expectSystem && (request.Params["system"] != true || request.Params["category"] != "System") ||
				!expectSystem && (request.Params["system"] != false || request.Params["category"] != nil) {
				t.Errorf("unexpected create request for existing L2: %+v (%v)", request, err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			system, category = false, "Private"
			if expectSystem {
				system, category = true, "System"
			}
			present = true
			send(row{"inventory": row{"uuid": group}})
		case "PUT " + path + "/" + group + "/actions":
			writes++
			var request map[string]row
			err := json.NewDecoder(r.Body).Decode(&request)
			change := request["updatePortGroup"]
			requestedSystem, hasSystem := change["system"].(bool)
			requestedCategory, hasCategory := change["category"].(string)
			if err != nil || len(request) != 1 || len(change) != 2 || !hasSystem || !hasCategory ||
				requestedSystem && requestedCategory != "System" || !requestedSystem && requestedCategory != "Public" {
				t.Errorf("unexpected classification request: %+v (%v)", request, err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if !staleClassification {
				system, category = requestedSystem, requestedCategory
			}
			send(row{"inventory": row{"uuid": group, "system": requestedSystem, "category": requestedCategory}})
		case "DELETE " + path + "/" + group:
			if !present || system || r.URL.Query().Get("deleteMode") != "Permissive" {
				t.Error("unexpected cleanup")
			}
			present = false
			writes++
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected action %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "net", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "net", "-o", "json", "--error-format", "json"}, args...)...)
	}
	create := func(flags ...string) result {
		return run(append([]string{"create", "port-group", "example-reuse", "--resource-uuid", group, "--vswitch", parent}, flags...)...)
	}
	create("--dry-run").diagnostic(t, 2, "invalid_arguments")
	create("--l2-network", "", "--vlan", "0", "--dry-run").diagnostic(t, 2, "invalid_arguments")
	create("--l2-network", "existing-name", "--dry-run").diagnostic(t, 4, "not_found")
	create("--l2-network", "ambiguous-backing", "--yes").diagnostic(t, 5, "conflict")
	create("--l2-network", parent, "--dry-run").diagnostic(t, 2, "invalid_arguments")
	create("--l2-network", other, "--yes").diagnostic(t, 5, "conflict")
	for _, override := range [][]string{{"--vlan", "1"}, {"--vlan-mode", "ACCESS"}, {"--vlan-ranges", "111"}} {
		create(append([]string{"--l2-network", backing, "--yes"}, override...)...).diagnostic(t, 5, "conflict")
	}
	mu.Lock()
	deny = true
	mu.Unlock()
	create("--l2-network", backing, "--yes").diagnostic(t, 3, "authentication_failed")
	mu.Lock()
	deny = false
	mu.Unlock()
	preview := create("--l2-network", backing, "--dry-run")
	preview.check(t, 0)
	for _, expected := range []string{`"l2NetworkUuid": "` + backing + `"`, `"vlan": 0`, `"vlanMode": "TRUNK"`, `"vlanRanges": "` + vlanRanges + `"`} {
		if !strings.Contains(preview.out, expected) {
			t.Fatalf("preview omitted %s: %s", expected, preview.out)
		}
	}
	mu.Lock()
	if writes != 0 {
		t.Error("previews or rejected selectors caused a write")
	}
	mismatch = true
	mu.Unlock()
	unknown := create("--l2-network", backing, "--yes")
	unknown.check(t, 5)
	if !strings.Contains(unknown.out, `"outcome": "unknown"`) || !strings.Contains(unknown.out, backing) {
		t.Fatalf("foreign L2 binding was not reported with the requested L2: %+v", unknown)
	}
	mu.Lock()
	mismatch = false
	mu.Unlock()
	create("--l2-network", backing, "--yes").diagnostic(t, 5, "conflict")
	remove := []string{"delete", "port-group", group, "--vswitch", parent, "--yes"}
	run(remove...).check(t, 0)
	created := create("--l2-network", "example-backing", "--vlan-ranges", vlanRanges, "--yes")
	created.check(t, 0)
	if !strings.Contains(created.out, `"l2NetworkUuid": "`+backing+`"`) {
		t.Fatal("did not confirm the selected L2 binding")
	}
	run(remove...).check(t, 0)
	mu.Lock()
	if writes != 4 || present {
		t.Fatalf("unexpected L2 reuse effects: writes=%d present=%t", writes, present)
	}
	mu.Unlock()
	t.Run("system classification", func(t *testing.T) {
		update := func(args ...string) result {
			return run(append([]string{"update", "port-group", group, "--vswitch", parent}, args...)...)
		}
		mu.Lock()
		before := requests
		expectSystem = true
		mu.Unlock()
		create("--vlan", "0", "--system", "--yes").diagnostic(t, 2, "invalid_arguments")
		create("--l2-network", backing, "--system", "--category", "Public", "--dry-run").diagnostic(t, 2, "invalid_arguments")
		create("--l2-network", backing, "--category", "System", "--yes").diagnostic(t, 2, "invalid_arguments")
		update("--system=false", "--category", "System", "--yes").diagnostic(t, 2, "invalid_arguments")
		mu.Lock()
		if requests != before {
			t.Error("invalid classification reached the API")
		}
		mu.Unlock()

		preview := create("--l2-network", backing, "--system", "--dry-run")
		preview.check(t, 0)
		if !strings.Contains(preview.out, `"category": "System"`) || !strings.Contains(preview.out, `"system": true`) ||
			!strings.Contains(preview.out, backing) {
			t.Fatalf("system classification preview left out the selected values: %s", preview.out)
		}
		created := create("--l2-network", backing, "--system", "--yes")
		created.check(t, 0)
		if !strings.Contains(created.out, `"status": "succeeded"`) || strings.Count(created.out, `"system": true`) != 2 {
			t.Fatalf("system classification was not confirmed in the result: %s", created.out)
		}
		run(remove...).diagnostic(t, 5, "conflict")
		update("--system=false", "--yes").diagnostic(t, 2, "invalid_arguments")
		update("--category", "Public", "--yes").diagnostic(t, 2, "invalid_arguments")
		check := func(got result, values string) {
			t.Helper()
			got.check(t, 0)
			if !strings.Contains(strings.Join(strings.Fields(got.out), " "), values) {
				t.Fatalf("unexpected classification table: %s", got.out)
			}
		}
		selectFields := []string{"-o", "table", "--fields", "system,category,operationStatus"}
		check(update(append(slices.Clone(selectFields), "--system=false", "--category", "Public", "--dry-run")...), "false Public skipped")
		mu.Lock()
		staleClassification = true
		mu.Unlock()
		unknown := update("--system=false", "--category", "Public", "--yes")
		unknown.check(t, 5)
		if !strings.Contains(unknown.out, `"outcome": "unknown"`) || !strings.Contains(unknown.err, `"phase":"resource"`) {
			t.Fatalf("task response hid the stale system classification: %+v", unknown)
		}
		mu.Lock()
		staleClassification = false
		mu.Unlock()
		check(update(append(slices.Clone(selectFields), "--system=false", "--category", "Public", "--yes")...), "false Public succeeded")
		check(update(append(slices.Clone(selectFields), "--system=false", "--yes")...), "false Public skipped")
		detail := run("describe", "port-group", group, "--vswitch", parent)
		detail.check(t, 0)
		if !strings.Contains(detail.out, `"system": false`) || !strings.Contains(detail.out, `"category": "Public"`) {
			t.Fatalf("description did not read back the updated classification: %s", detail.out)
		}
		run(remove...).check(t, 0)
		mu.Lock()
		defer mu.Unlock()
		if writes != 8 || present {
			t.Fatalf("classification did not submit exactly once per change and allow cleanup: writes=%d present=%t", writes, present)
		}
	})
}
