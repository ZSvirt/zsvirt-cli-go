package main

import (
	"crypto/sha512"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestIdentityCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		api         = "/zstack/v1/"
		account     = "8f000000000000000000000000000001"
		role        = "8f000000000000000000000000000002"
		system      = "8f000000000000000000000000000003"
		scopeOne    = "8f000000000000000000000000000004"
		scopeTwo    = "8f000000000000000000000000000005"
		group       = "8f000000000000000000000000000006"
		defaultRole = "80315b1f85314917826b182bf6def552"
		oldPassword = "synthetic-initial-pass"
		newPassword = "synthetic-replacement-pass"
		action      = ".header.identity.APIQueryAccountMsg"
	)
	hash := func(plain string) string { return fmt.Sprintf("%x", sha512.Sum512([]byte(plain))) }
	type row map[string]any
	var mu sync.Mutex
	var accountRow, roleRow row
	var digest string
	var direct, inherited, ownsResources, staleBinding, denied bool
	var groupBound, groupDenied, bindAfterGroupRead bool
	var grantDenialStatus int
	var writes, polls, logins, logouts int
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
		req := func(key string) row {
			var body map[string]row
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body[key] == nil {
				t.Errorf("wrong identity request envelope %s at %s", key, r.URL.Path)
			}
			return body[key]
		}
		if r.Method != http.MethodGet && r.URL.Path != api+"accounts/login" &&
			r.URL.Path != api+"accounts/sessions/synthetic-identity-session" {
			writes++
		}
		switch r.Method + " " + r.URL.Path {
		case "GET " + api + "accounts/" + account:
			detail(accountRow)
		case "POST " + api + "accounts":
			p := req("params")
			if p["name"] != "example-operator" || p["resourceUuid"] != account || p["password"] != hash(oldPassword) ||
				p["type"] != "Normal" || p["state"] != "Enabled" {
				t.Error("account creation did not carry exact metadata and the expected credential digest")
			}
			digest = hash(oldPassword)
			accountRow = row{"uuid": account, "name": p["name"], "state": p["state"], "type": p["type"]}
			detail(accountRow)
		case "PUT " + api + "accounts/" + account:
			p := req("updateAccount")
			if p["password"] != hash(newPassword) || p["oldPassword"] != hash(oldPassword) ||
				p["description"] != "example update" || p["name"] != nil {
				t.Error("account update lost a credential digest or sent an unchanged name")
			}
			digest = hash(newPassword)
			accountRow["description"] = p["description"]
			w.Header().Set("Location", api+"api-jobs/example-account")
			w.WriteHeader(http.StatusAccepted)
		case "GET " + api + "api-jobs/example-account":
			polls++
			detail(accountRow)
		case "PUT " + api + "accounts/login":
			p := req("logInByAccount")
			if accountRow == nil || p["password"] != digest || p["accountName"] != accountRow["name"] {
				w.WriteHeader(http.StatusForbidden)
				send(row{"error": row{"description": oldPassword}})
				return
			}
			logins++
			send(row{"inventory": row{"uuid": "synthetic-identity-session", "accountUuid": account}})
		case "DELETE " + api + "accounts/sessions/synthetic-identity-session":
			logouts++
			w.WriteHeader(http.StatusNoContent)
		case "GET " + api + "accounts/resources/refs":
			q := r.URL.Query()["q"]
			if r.URL.Query().Get("count") != "true" || len(q) == 0 || q[0] != "accountUuid="+account {
				t.Error("account deletion referenced a broader resource scope")
			}
			total := 0
			if len(q) == 1 {
				total++ // Accounts begin with server-managed quota references.
			} else if !slices.Equal(q, []string{"accountUuid=" + account, "resourceType!=QuotaVO"}) {
				t.Errorf("unexpected resource dependency filters: %v", q)
			}
			if ownsResources {
				total++
			}
			send(row{"total": total})
		case "DELETE " + api + "accounts/" + account:
			if r.URL.Query().Get("deleteMode") != "Permissive" || ownsResources || direct || inherited {
				t.Error("account deletion had an unexpected mode or live dependencies")
			}
			accountRow = nil
			w.WriteHeader(http.StatusNoContent)
		case "GET " + api + "identities/roles/" + system:
			detail(row{"uuid": system, "type": "System"})
		case "GET " + api + "identities/roles/" + role:
			detail(roleRow)
		case "POST " + api + "identities/roles":
			p := req("params")
			policies, _ := p["policies"].([]any)
			if p["resourceUuid"] != role || len(policies) != 2 ||
				policies[0] != "Allow: "+action+" -> "+scopeTwo ||
				policies[1] != "Allow: "+action+" -> "+scopeOne {
				t.Error("role creation did not preserve the native references")
			}
			roleRow = row{"uuid": role, "name": p["name"], "type": "Customized", "policies": []string{action + " -> " + scopeOne + "," + scopeTwo}}
			detail(roleRow)
		case "PUT " + api + "identities/roles/" + role + "/actions":
			p := req("updateRole")
			if p["clearPoliciesBeforeUpdate"] != true {
				t.Error("policy replacement did not clear the previous native policy set")
			}
			if policies, ok := p["createPolicies"].([]any); ok {
				if len(policies) != 1 || policies[0] != "Exclude: "+action {
					t.Error("role replacement sent the wrong native statement")
				}
				roleRow["policies"] = []string{"Exclude: " + action}
			} else {
				roleRow["policies"] = []string{}
			}
			detail(roleRow)
		case "DELETE " + api + "identities/roles/" + role:
			if direct || inherited || groupBound || r.URL.Query().Get("deleteMode") != "Permissive" {
				t.Error("role deletion used an unexpected mode or live relationship")
			}
			roleRow = nil
			w.WriteHeader(http.StatusNoContent)
		case "GET " + api + "account-groups":
			if r.URL.Query().Get("replyWithCount") != "true" || r.URL.Query().Get("sort") != "+uuid" {
				t.Error("role deletion did not check all account groups with stable pagination")
			}
			send(row{"inventories": []row{{"uuid": group}}, "total": 1})
		case "GET " + api + "account-groups/" + group + "/roles":
			if groupDenied {
				w.WriteHeader(http.StatusForbidden)
				send(row{"error": row{"details": "synthetic-private-grant"}})
				return
			}
			roles := []row{}
			if groupBound {
				roles = append(roles, row{"uuid": role})
			}
			send(row{"currentGroup": row{"groupUuid": group, "roles": roles}, "parentGroups": []row{}})
			if bindAfterGroupRead {
				groupBound, bindAfterGroupRead = true, false
			}
		case "GET " + api + "identities/role-account-refs":
			q := r.URL.Query()["q"]
			switch {
			case slices.Equal(q, []string{"roleUuid=" + role, "accountUuid=" + account, "accountPermissionFrom is null"}):
				refs := []row{}
				if direct {
					refs = append(refs, row{"roleUuid": role, "accountUuid": account})
				}
				send(row{"inventories": refs, "total": len(refs)})
			case slices.Equal(q, []string{"accountUuid=" + account, "roleUuid!=" + defaultRole}), slices.Equal(q, []string{"roleUuid=" + role}):
				total := 0
				if direct || inherited {
					total = 1
				}
				send(row{"total": total})
			case slices.Equal(q, []string{"accountUuid=" + account}):
				send(row{"total": 1}) // A new account has the platform's default role.
			default:
				t.Errorf("ineffective role relationship scope: %v", q)
			}
		case "POST " + api + "identities/accounts/" + account + "/roles/" + role:
			var optionalParams struct{ Params row }
			if err := json.NewDecoder(r.Body).Decode(&optionalParams); err != nil || len(optionalParams.Params) != 0 {
				t.Error("unexpected parameters for a role grant identified entirely by its path")
			}
			if denied {
				w.WriteHeader(http.StatusForbidden)
				send(row{"error": row{"description": "example grant denied"}})
				return
			}
			if grantDenialStatus != 0 {
				w.Header().Set("Location", api+"api-jobs/example-role-denial")
				w.WriteHeader(http.StatusAccepted)
				return
			}
			direct = !staleBinding
			send(row{})
		case "GET " + api + "api-jobs/example-role-denial":
			polls++
			if grantDenialStatus == http.StatusServiceUnavailable {
				w.WriteHeader(http.StatusServiceUnavailable)
				send(row{"error": row{"code": "SYS.1019", "details": "synthetic-private-grant"}})
			} else {
				send(row{"success": false, "error": row{"code": "SYS.1006", "cause": row{"code": "SYS.1019", "details": "synthetic-private-grant"}}})
			}
		case "DELETE " + api + "identities/accounts/" + account + "/roles/" + role:
			direct = false
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected identity route: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "iam-admin", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(input string, args ...string) result {
		return binary(input, append([]string{"--context", "iam-admin", "-o", "json", "--error-format", "json"}, args...)...)
	}
	check := func(value result, status int) {
		t.Helper()
		value.check(t, status)
		for _, confidential := range []string{oldPassword, newPassword, hash(oldPassword), hash(newPassword)} {
			if strings.Contains(value.out+value.err, confidential) {
				t.Fatal("identity output leaked a password or digest")
			}
		}
	}
	write := func(name, contents string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	firstSecret := write("old.txt", oldPassword+"\r\n")
	policy := write("rules.json", fmt.Sprintf(`[{"name":"query-example","effect":"Allow","actions":["org.zstack%s"],"resources":[%q]},%q]`,
		action, scopeTwo, "Allow: "+action+" -> "+scopeOne))
	clear := write("empty-rules.json", "[]")
	replacement := write("replacement-rules.json", fmt.Sprintf("[%q]", "Exclude: "+action))
	invalid := write("bad-rules.json", `[{"effect":"Deny","actions":[".header.identity.APIQueryAccountMsg"]}]`)

	run("", "create", "account", "example-operator", "--resource-uuid", account, "--yes").diagnostic(t, 2, "invalid_arguments")
	check(run("", "create", "account", "example-operator", "--resource-uuid", account, "--password-file", firstSecret, "--dry-run"), 0)
	check(run("", "create", "account", "example-operator", "--resource-uuid", account, "--password-file", firstSecret, "--yes"), 0)
	login := func(secret string) result {
		return binary(secret, "login", server.URL, "--no-switch", "--context-name", "iam-operator",
			"--username", "example-operator", "--password-stdin", "--error-format", "json")
	}
	logout := func() {
		binary("", "--context", "iam-operator", "logout", "--error-format", "json").check(t, 0)
	}
	check(login(oldPassword), 0)
	logout()
	run("", "update", "account", account, "--password-stdin", "--yes", "-o", "table", "--fields", "password").diagnostic(t, 2, "invalid_arguments")
	checkServiceTable(t, run("", "update", "account", account, "--description", "example update", "--dry-run", "-o", "table", "--fields", "description,name,operationStatus"),
		"DESCRIPTION NAME OPERATION STATUS", "example update example-operator skipped")
	check(run(newPassword, "update", "account", account, "--name", "example-operator", "--description", "example update",
		"--old-password-file", firstSecret, "--password-stdin", "--yes"), 0)
	check(login(oldPassword), 3)
	check(login(newPassword), 0)
	logout()
	run("", "create", "role", "example-query-role", "--resource-uuid", role, "--statements-file", invalid, "--yes").diagnostic(t, 2, "invalid_arguments")
	check(run("", "create", "role", "example-query-role", "--resource-uuid", role, "--statements-file", policy, "--yes"), 0)
	run("", "update", "role", role, "--statements-file", replacement, "--dry-run", "-o", "table", "--fields", "policies").diagnostic(t, 2, "invalid_arguments")
	run("", "delete", "role", system, "--yes").diagnostic(t, 5, "conflict")
	checkServiceTable(t, run("", "update", "role", role, "--statements-file", replacement, "--yes", "-o", "table", "--fields", "uuid,name,operationStatus"),
		"UUID NAME OPERATION STATUS", role+" example-query-role succeeded")
	check(run("", "update", "role", role, "--statements-file", clear, "--yes"), 0)
	check(run("", "update", "role", role, "--statements-file", clear, "--yes"), 0)

	mu.Lock()
	denied = true
	mu.Unlock()
	rejected := run("", "role", "attach-account", role, "--account", account, "--yes")
	check(rejected, 3)
	if !strings.Contains(rejected.err, `"code":"authentication_failed"`) ||
		!strings.Contains(rejected.err, `"phase":"submit"`) || !strings.Contains(rejected.out, `"status": "failed"`) {
		t.Fatal("rejected role grant did not report a failed submission")
	}
	mu.Lock()
	denied = false
	mu.Unlock()
	t.Run("an accepted grant can end in a native permission denial", func(t *testing.T) {
		for _, status := range []int{http.StatusServiceUnavailable, http.StatusOK} {
			mu.Lock()
			grantDenialStatus = status
			mu.Unlock()
			rejection := run("", "role", "attach-account", role, "--account", account, "--yes")
			rejection.check(t, 3)
			if !strings.Contains(rejection.err, `"code":"authentication_failed"`) ||
				!strings.Contains(rejection.err, `"phase":"task"`) || !strings.Contains(rejection.out, `"status": "failed"`) ||
				strings.Contains(rejection.out, "unknown") || strings.Contains(rejection.out+rejection.err, "synthetic-private-grant") {
				t.Fatal("terminal permission denial did not produce a definite, redacted job error")
			}
		}
	})
	mu.Lock()
	grantDenialStatus, staleBinding, inherited = 0, true, true
	mu.Unlock()
	unknown := run("", "role", "attach-account", role, "--account", account, "--yes")
	check(unknown, 5)
	if !strings.Contains(unknown.out, `"outcome": "unknown"`) {
		t.Fatal("unobserved ACL change was marked as successful")
	}
	mu.Lock()
	staleBinding = false
	mu.Unlock()
	check(run("", "role", "attach-account", role, "--account", account, "--yes"), 0)
	check(run("", "role", "attach-account", role, "--account", account, "--yes"), 0)
	run("", "delete", "role", role, "--yes").diagnostic(t, 5, "conflict")
	check(run("", "role", "detach-account", role, "--account", account, "--yes"), 0)
	run("", "delete", "role", role, "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	inherited, ownsResources = false, true
	mu.Unlock()
	run("", "delete", "account", account, "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	ownsResources = false
	mu.Unlock()
	check(run("", "delete", "account", account, "--yes"), 0)
	t.Run("role deletion verifies direct grants to account groups", func(t *testing.T) {
		mu.Lock()
		before := writes
		groupBound = true
		mu.Unlock()
		run("", "delete", "role", role, "--dry-run").diagnostic(t, 5, "conflict")
		run("", "delete", "role", role, "--yes").diagnostic(t, 5, "conflict")
		mu.Lock()
		groupBound, groupDenied = false, true
		mu.Unlock()
		forbidden := run("", "delete", "role", role, "--yes")
		forbidden.diagnostic(t, 3, "authentication_failed")
		if strings.Contains(forbidden.err+forbidden.out, "synthetic-private-grant") {
			t.Fatal("role dependency diagnostics disclosed a private grant")
		}
		mu.Lock()
		groupDenied, bindAfterGroupRead = false, true
		mu.Unlock()
		run("", "delete", "role", role, "--yes").diagnostic(t, 5, "conflict")
		mu.Lock()
		defer mu.Unlock()
		if writes != before || !groupBound || roleRow == nil {
			t.Fatal("the role or group grant changed despite preflight rejection")
		}
		groupBound = false
	})
	check(run("", "delete", "role", role, "--yes"), 0)
	mu.Lock()
	defer mu.Unlock()
	if accountRow != nil || roleRow != nil || direct || writes != 13 || polls != 3 || logins != 2 || logouts != 2 {
		t.Fatalf("incomplete identity end state: writes=%d polls=%d logins=%d logouts=%d", writes, polls, logins, logouts)
	}
}
