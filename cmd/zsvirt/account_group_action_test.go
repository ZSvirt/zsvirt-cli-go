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

func TestAccountGroupLifecycleCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		api     = "/zstack/v1/"
		path    = api + "account-groups"
		root    = "94000000000000000000000000000001"
		child   = "94000000000000000000000000000002"
		partial = "94000000000000000000000000000003"
		other   = "94000000000000000000000000000004"
	)
	type row = map[string]any
	var lock sync.Mutex
	groups := map[string]row{}
	var receipt row
	var mode string
	var writes, polls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lock.Lock()
		defer lock.Unlock()
		w.Header().Set("Content-Type", "application/json")
		send := func(payload row) { _ = json.NewEncoder(w).Encode(payload) }
		submit := func(payload row) {
			writes++
			receipt = payload
			w.Header().Set("Location", api+"api-jobs/account-group-action")
			w.WriteHeader(http.StatusAccepted)
		}
		read := func(key string) row {
			var request map[string]row
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request[key] == nil {
				t.Errorf("invalid group request envelope for %s", r.URL.Path)
			}
			return request[key]
		}
		switch r.Method + " " + r.URL.Path {
		case "GET " + api + "vm-instances":
			send(row{"inventories": []row{}})
		case "GET " + api + "api-jobs/account-group-action":
			polls++
			send(receipt)
		case "POST " + path:
			request := read("params")
			id, _ := request["resourceUuid"].(string)
			group := row{"uuid": id, "name": request["name"], "description": request["description"], "rootGroupUuid": id}
			switch id {
			case root:
				if request["parentUuid"] != nil || request["name"] != "synthetic-root" || request["description"] != "root group" {
					t.Error("invalid root group request")
				}
			case child, partial:
				if request["parentUuid"] != root || request["name"] != "synthetic-child" {
					t.Error("invalid child group request")
				}
				if id == partial {
					groups[id] = group
					submit(row{"success": false, "error": row{"description": "synthetic move failure"}})
					return
				}
				group["parentUuid"], group["rootGroupUuid"] = root, root
			default:
				t.Error("write outside the synthetic groups")
			}
			groups[id] = group
			submit(row{"inventory": group})
		case "PUT " + path + "/" + child + "/actions":
			request := read("updateAccountGroup")
			if request["name"] != "synthetic-renamed" || request["description"] != "" || request["parentUuid"] != nil {
				t.Error("group update lost explicit empty description or added a hierarchy change")
			}
			group := groups[child]
			group["name"], group["description"] = request["name"], request["description"]
			if mode == "wrong-hierarchy" {
				group["rootGroupUuid"] = other
			}
			submit(row{"inventory": group})
		case "GET " + path:
			q := r.URL.Query()
			if q.Get("count") != "true" || !strings.HasPrefix(q.Get("q"), "parentUuid=") {
				t.Error("deletion did not check the exact child-group relation")
			}
			total := 0
			for _, group := range groups {
				if group["parentUuid"] == strings.TrimPrefix(q.Get("q"), "parentUuid=") {
					total++
				}
			}
			send(row{"total": total})
		case "GET " + path + "/tree":
			q := r.URL.Query()
			if groups[q.Get("groupUuid")] == nil || q.Get("level") != "0" || q.Get("showAccount") != "true" {
				t.Error("account member lookup escaped the exact group")
			}
			members := []row{}
			if mode == "member" {
				members = append(members, row{"uuid": other})
			}
			send(row{"inventory": row{"groupUuid": q.Get("groupUuid"), "accounts": members}})
		case "GET " + path + "/" + child + "/roles", "GET " + path + "/" + root + "/roles":
			if r.URL.Query().Get("includeInheritedRoles") != "false" {
				t.Error("deletion must read direct role grants")
			}
			roles := []row{}
			if mode == "role" {
				roles = append(roles, row{"uuid": other})
			}
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, path+"/"), "/roles")
			send(row{"currentGroup": row{"groupUuid": id, "roles": roles}})
		case "GET " + path + "/" + child + "/resources", "GET " + path + "/" + root + "/resources":
			if r.URL.Query().Get("includeInheritedResources") != "false" {
				t.Error("deletion must read directly shared resources")
			}
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, path+"/"), "/resources")
			resources := []row{}
			if mode == "share" {
				resources = append(resources, row{"uuid": other})
			}
			if mode == "denied" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			current := row{"groupUuid": id}
			if mode != "missing" {
				current["resources"] = resources
			}
			send(row{"currentGroup": current})
		case "DELETE " + path + "/" + child, "DELETE " + path + "/" + root:
			if mode != "" || r.URL.Query().Get("deleteMode") != "Permissive" {
				t.Error("group deletion had an unexpected mode or live relationships")
			}
			delete(groups, strings.TrimPrefix(r.URL.Path, path+"/"))
			submit(row{})
		default:
			if id := strings.TrimPrefix(r.URL.Path, path+"/"); r.Method == http.MethodGet && (id == root || id == child || id == partial) {
				if found := groups[id]; found != nil {
					send(row{"inventory": found})
				} else {
					send(row{"inventories": []row{}})
				}
				return
			}
			t.Errorf("unexpected account group route: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "group-writes", "--access-key-id", "synthetic-key", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "group-writes", "-o", "json", "--error-format", "json"}, args...)...)
	}
	setMode := func(value string) {
		lock.Lock()
		defer lock.Unlock()
		mode = value
	}
	assertUnknown := func(value result, code int, name string) {
		t.Helper()
		value.check(t, code)
		var state struct{ Status, Outcome string }
		var diagnostic struct{ Error struct{ Code, Phase string } }
		if json.Unmarshal([]byte(value.out), &state) != nil || state.Status != "failed" || state.Outcome != "unknown" ||
			json.Unmarshal([]byte(value.err), &diagnostic) != nil || diagnostic.Error.Code != name || diagnostic.Error.Phase != "resource" {
			t.Fatalf("expected an unknown resource outcome: %+v", value)
		}
	}
	createRoot := []string{"create", "account-group", "synthetic-root", "--description", "root group", "--resource-uuid", root}
	run(append(createRoot, "--dry-run")...).check(t, 0)
	run(append(createRoot, "--yes")...).check(t, 0)
	createChild := []string{"create", "account-group", "synthetic-child", "--parent", root, "--resource-uuid", child}
	run(append(createChild, "--yes")...).check(t, 0)
	run("delete", "account-group", root, "--uuid-only", "--yes").diagnostic(t, 5, "conflict")
	failedMove := run("create", "account-group", "synthetic-child", "--parent", root, "--resource-uuid", partial, "--yes")
	assertUnknown(failedMove, 8, "api_failed")
	partialRetry := run("create", "account-group", "synthetic-child", "--parent", root, "--resource-uuid", partial, "--yes")
	partialRetry.diagnostic(t, 5, "conflict")

	update := []string{"update", "account-group", child, "--name", "synthetic-renamed", "--description=", "--yes"}
	checkServiceTable(t, run("update", "account-group", child, "--name", "synthetic-renamed", "--dry-run", "-o", "table", "--fields", "parentUuid,name,operationStatus"),
		"PARENT UUID NAME OPERATION STATUS", root+" synthetic-renamed skipped")
	setMode("wrong-hierarchy")
	bad := run(update...)
	assertUnknown(bad, 5, "conflict")
	lock.Lock()
	groups[child]["rootGroupUuid"], groups[child]["name"], groups[child]["description"] = root, "synthetic-child", "old description"
	lock.Unlock()
	setMode("")
	checkServiceTable(t, run(append(update, "-o", "table", "--fields", "rootGroupUuid,name,operationStatus")...),
		"ROOT GROUP UUID NAME OPERATION STATUS", root+" synthetic-renamed succeeded")
	run(update...).check(t, 0) // Subsequent identical updates skip submission.
	for _, dependency := range []string{"member", "role", "share", "denied"} {
		setMode(dependency)
		value := run("delete", "account-group", child, "--uuid-only", "--yes")
		if dependency == "denied" {
			value.diagnostic(t, 3, "authentication_failed")
		} else {
			value.diagnostic(t, 5, "conflict")
		}
	}
	setMode("missing")
	run("delete", "account-group", child, "--uuid-only", "--yes").diagnostic(t, 8, "api_failed")
	setMode("")
	run("delete", "account-group", child, "--uuid-only", "--dry-run").check(t, 0)
	run("delete", "account-group", child, "--uuid-only", "--yes").check(t, 0)
	run("delete", "account-group", root, "--uuid-only", "--yes").check(t, 0)
	lock.Lock()
	defer lock.Unlock()
	if writes != 7 || polls != 7 || len(groups) != 1 || groups[partial]["parentUuid"] != nil {
		t.Errorf("unexpected group writes or outcomes: writes=%d polls=%d groups=%d", writes, polls, len(groups))
	}
}
