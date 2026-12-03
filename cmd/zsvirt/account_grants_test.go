package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAccountRoleGrantsCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		account = "93000000000000000000000000000001"
		role    = "93000000000000000000000000000002"
		group   = "93000000000000000000000000000003"
		parent  = "93000000000000000000000000000004"
		other   = "93000000000000000000000000000005"
	)
	type row = map[string]any
	identity := row{"uuid": account, "name": "synthetic-reader", "type": "Normal", "password": "synthetic-private"}
	direct := row{"accountUuid": account, "roleUuid": role, "policy": "synthetic-private"}
	fromGroup := row{"accountUuid": account, "roleUuid": role, "accountPermissionFrom": group}
	fromParent := row{"accountUuid": account, "roleUuid": role, "accountPermissionFrom": parent}
	var mode atomic.Value
	mode.Store("")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet {
			t.Error("account role lookup attempted a write")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		send := func(value row) { _ = json.NewEncoder(w).Encode(value) }
		switch r.URL.Path {
		case "/zstack/v1/vm-instances":
			send(row{"inventories": []row{}})
		case "/zstack/v1/accounts", "/zstack/v1/accounts/" + account:
			send(row{"inventories": []row{identity}, "total": 1})
		case "/zstack/v1/identities/role-account-refs":
			q := r.URL.Query()
			if q.Get("limit") != "100" || q.Get("replyWithCount") != "true" || q.Get("sort") != "+roleUuid" {
				t.Errorf("unexpected role grant pagination: %v", q)
			}
			items, total := []row{direct, fromGroup, fromParent}, 3
			switch {
			case slices.Equal(q["q"], []string{"accountUuid=" + account, "accountPermissionFrom is null"}):
				items, total = []row{direct}, 1
			case !slices.Equal(q["q"], []string{"accountUuid=" + account}):
				t.Errorf("role query was outside the selected account or inheritance scope: %v", q["q"])
			}
			switch mode.Load() {
			case "wrong-account":
				items, total = []row{{"accountUuid": other, "roleUuid": role}}, 1
			case "wrong-scope":
				items, total = []row{fromGroup}, 1
			case "wrong-origin":
				items, total = []row{{"accountUuid": account, "roleUuid": role, "accountPermissionFrom": false}}, 1
			case "paged", "repeated":
				if q.Get("start") == "100" {
					items = []row{fromParent}
					if mode.Load() == "repeated" {
						items = []row{fromGroup}
					}
				} else {
					items = []row{direct, fromGroup}
					for i := 2; i < 100; i++ {
						items = append(items, row{"accountUuid": account, "roleUuid": fmt.Sprintf("%032x", i)})
					}
				}
				total = 101
			case "denied":
				w.WriteHeader(http.StatusForbidden)
				return
			case "rbac-denied":
				w.WriteHeader(http.StatusServiceUnavailable)
				send(row{"error": row{"code": "SYS.1019", "details": "synthetic-private-grant"}})
				return
			case "rbac-resource":
				w.WriteHeader(http.StatusServiceUnavailable)
				send(row{"error": row{"code": "SYS.1018", "details": "synthetic-private-grant"}})
				return
			case "unrelated":
				w.WriteHeader(http.StatusServiceUnavailable)
				send(row{"error": row{"code": "SYS.1006", "details": "synthetic-private-grant mentions SYS.1019"}})
				return
			}
			send(row{"inventories": items, "total": total})
		default:
			t.Errorf("unexpected role grant route %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "grants", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(selector string, flags ...string) result {
		return binary("", append([]string{"--context", "grants", "-o", "json", "--error-format", "json", "describe", "account", selector}, flags...)...)
	}
	for _, scenario := range []struct {
		mode, selector    string
		flags             []string
		direct, inherited int
	}{
		{"", account, []string{"--uuid-only"}, 1, 0},
		{"", "synthetic-reader", []string{"--include-inherited-roles"}, 1, 2},
		{"paged", account, []string{"--include-inherited-roles"}, 99, 2},
	} {
		mode.Store(scenario.mode)
		value := run(scenario.selector, scenario.flags...)
		value.check(t, 0)
		var detail struct {
			Account             row
			DirectRoleGrants    []row
			InheritedRoleGrants []row
		}
		if err := json.Unmarshal([]byte(value.out), &detail); err != nil {
			t.Fatal(err)
		}
		if detail.Account["uuid"] != account || strings.Contains(value.out, "synthetic-private") ||
			len(detail.DirectRoleGrants) != scenario.direct || len(detail.InheritedRoleGrants) != scenario.inherited ||
			detail.DirectRoleGrants[0]["roleUuid"] != role {
			t.Fatalf("unexpected role grant detail: %s", value.out)
		}
		for index, grant := range detail.InheritedRoleGrants {
			if grant["roleUuid"] != role || grant["sourceGroupUuid"] != []string{group, parent}[index] {
				t.Fatalf("role source was discarded: %v", grant)
			}
		}
	}
	for _, invalid := range []string{"wrong-account", "wrong-scope", "wrong-origin"} {
		mode.Store(invalid)
		run(account).diagnostic(t, 8, "api_failed")
	}
	mode.Store("repeated")
	run(account, "--include-inherited-roles").diagnostic(t, 8, "api_failed")
	mode.Store("denied")
	run(account).diagnostic(t, 3, "authentication_failed")
	t.Run("classified native permission denials preserve redaction", func(t *testing.T) {
		for _, failure := range []struct {
			mode, code string
			exit       int
		}{
			{"rbac-denied", "authentication_failed", 3},
			{"rbac-resource", "authentication_failed", 3},
			{"unrelated", "api_failed", 8},
		} {
			mode.Store(failure.mode)
			denial := run(account)
			denial.diagnostic(t, failure.exit, failure.code)
			if strings.Contains(denial.err, "synthetic-private-grant") {
				t.Fatal("permission failure returned private details or a successful inventory")
			}
		}
	})
	mode.Store("")
	t.Run("PowerShell role grants", func(t *testing.T) {
		runPowerShellScript(t, dir, "RealAccountGrants.ps1", "-Endpoint", server.URL, "-Id", account, "-RoleId", role, "-GroupId", group, "-ParentId", parent)
	})
}
