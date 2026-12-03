package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAccountGroupAccessCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		path    = "/zstack/v1/account-groups"
		child   = "91000000000000000000000000000001"
		parent  = "91000000000000000000000000000002"
		foreign = "91000000000000000000000000000003"
		member  = "91000000000000000000000000000004"
		role    = "91000000000000000000000000000005"
	)
	type row = map[string]any
	group := row{"uuid": child, "name": "synthetic-child", "parentUuid": parent, "rootGroupUuid": parent, "other": "synthetic-private"}
	roleRow := row{"uuid": role, "name": "synthetic-role", "type": "Custom", "policyData": "synthetic-private"}
	var mode atomic.Value
	mode.Store("")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet {
			t.Error("the account group command attempted a write")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		send := func(value row) { _ = json.NewEncoder(w).Encode(value) }
		switch r.URL.Path {
		case "/zstack/v1/vm-instances":
			send(row{"inventories": []row{}})
		case path:
			if r.URL.Query().Get("q") == "name=duplicate" {
				send(row{"inventories": []row{group, group}, "total": 2})
				return
			}
			send(row{"inventories": []row{group}, "total": 1})
		case path + "/" + child:
			send(row{"inventories": []row{group}})
		case path + "/" + parent:
			send(row{"inventories": []row{{"uuid": parent, "name": "synthetic-parent", "rootGroupUuid": parent}}})
		case path + "/tree":
			query := r.URL.Query()
			if query.Get("groupUuid") != child || query.Get("level") != "0" ||
				query.Get("showGroup") != "false" || query.Get("showAccount") != "true" {
				t.Error("membership query did not request only direct members of the exact group")
			}
			id := child
			if mode.Load() == "wrong-members" {
				id = foreign
			}
			if mode.Load() == "denied" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			send(row{"inventory": row{"groupUuid": id, "accounts": []row{{"uuid": member, "name": "synthetic-member", "password": "synthetic-private"}}}})
		case path + "/" + child + "/roles":
			result := row{"currentGroup": row{"groupUuid": child, "roles": []row{roleRow}}}
			if r.URL.Query().Get("includeInheritedRoles") == "true" {
				id := parent
				if mode.Load() == "foreign-grant" {
					id = foreign
				}
				result["parentGroups"] = []row{{"groupUuid": id, "groupName": "unverified-name", "roles": []row{roleRow}}}
			} else if r.URL.Query().Get("includeInheritedRoles") != "false" {
				t.Error("role query did not specify the inheritance scope")
			}
			send(result)
		default:
			t.Errorf("unexpected synthetic account group route %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "groups", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "groups", "-o", "json", "--error-format", "json"}, args...)...)
	}
	list := run("get", "account-groups", "--all-pages", "--fields", "uuid,parentUuid")
	list.check(t, 0)
	if !strings.Contains(list.out, parent) || !strings.Contains(list.out, child) {
		t.Fatalf("invalid account group list: %s", list.out)
	}
	direct := run("describe", "account-group", child, "--uuid-only")
	direct.check(t, 0)
	if !strings.Contains(direct.out, member) || !strings.Contains(direct.out, role) || strings.Contains(direct.out, "synthetic-private") {
		t.Fatalf("wrong account group detail projection: %s", direct.out)
	}
	inherited := run("describe", "account-group", "synthetic-child", "--include-inherited-roles")
	inherited.check(t, 0)
	if !strings.Contains(inherited.out, "synthetic-parent") || strings.Contains(inherited.out, "unverified-name") {
		t.Fatalf("the inherited grant did not use its verified parent's metadata: %s", inherited.out)
	}
	run("describe", "account-group", "duplicate").diagnostic(t, 5, "conflict")
	mode.Store("wrong-members")
	run("describe", "account-group", child).diagnostic(t, 8, "api_failed")
	mode.Store("foreign-grant")
	run("describe", "account-group", child, "--include-inherited-roles").diagnostic(t, 8, "api_failed")
	mode.Store("denied")
	run("describe", "account-group", child).diagnostic(t, 3, "authentication_failed")
	mode.Store("")
	t.Run("PowerShell group inventory and access", func(t *testing.T) {
		runPowerShellScript(t, dir, "RealAccountGroup.ps1", "-Endpoint", server.URL, "-Id", child, "-ParentId", parent, "-MemberId", member, "-RoleId", role)
	})
}
