package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestZQLCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	run := testCLI(t, dir)
	const statement = "query vmInstance.uuid,name where name='测试;O''Brien+ & getapi'; count vmInstance;"
	const reply = `{"results":[{"name":"example","inventories":[{"name":"example-vm","size":9007199254740993}],"returnWith":{"exact":0.123456789012345678901}},{"total":1,"inventoryCounts":{"example":1}}]}`
	var reads atomic.Int32
	var authScheme atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "PUT /zstack/v1/accounts/login":
			fmt.Fprint(w, `{"inventory":{"uuid":"synthetic-session"}}`)
		case "DELETE /zstack/v1/accounts/sessions/synthetic-session":
			w.WriteHeader(http.StatusNoContent)
		case "GET /zstack/v1/vm-instances":
			fmt.Fprint(w, `{"inventories":[]}`)
		case "GET /zstack/v1/zql":
			reads.Add(1)
			auth := r.Header.Get("Authorization")
			if auth != "OAuth synthetic-session" && !strings.HasPrefix(auth, "ZStack synthetic-access:") {
				t.Error("ZQL did not use the selected context authorization")
			}
			query := r.URL.Query()
			if len(query) != 1 || len(query["zql"]) != 1 {
				t.Error("ZQL did not send one encoded statement")
			}
			switch query.Get("zql") {
			case statement:
				authScheme.Store(strings.SplitN(auth, " ", 2)[0])
				fmt.Fprint(w, reply)
			case "query denied":
				w.WriteHeader(http.StatusForbidden)
				fmt.Fprint(w, "synthetic private explanation")
			case "query delayed":
				<-r.Context().Done()
			case "query empty":
				fmt.Fprint(w, `{"results":[]}`)
			case "query missing":
				fmt.Fprint(w, `{}`)
			case "query malformed":
				fmt.Fprint(w, `{"results":[{"inventories":[]},{"inventories":"invalid"}]}`)
			default:
				t.Error("unexpected ZQL statement")
				w.WriteHeader(http.StatusBadRequest)
			}
		default:
			t.Errorf("unexpected ZQL request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	run("synthetic-secret", "login", server.URL, "--context-name", "key", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run("synthetic-secret", "login", server.URL, "--context-name", "account", "--username", "synthetic-user", "--password-stdin").check(t, 0)
	for _, credentials := range []struct{ context, scheme string }{{"key", "ZStack"}, {"account", "OAuth"}} {
		result := run("", "--context", credentials.context, "zql", statement)
		result.check(t, 0)
		if authScheme.Load() != credentials.scheme {
			t.Fatalf("ZQL used the wrong authentication scheme for %s", credentials.context)
		}
		for _, want := range []string{`"results":`, `"inventoryCounts":`, `"size": 9007199254740993`, `"exact": 0.123456789012345678901`} {
			if !strings.Contains(result.out, want) || result.err != "" {
				t.Fatalf("ZQL JSON lost %s or produced diagnostics: %+v", want, result)
			}
		}
	}
	query := func(args ...string) result {
		return run("", append([]string{"--context", "key", "--error-format", "json", "zql"}, args...)...)
	}
	before := reads.Load()
	for _, args := range [][]string{
		{""}, {"query"}, {"query example; example other"}, {"query example where name='unterminated"},
		{"query example where name=(getapi(api='Example',output='name'))"}, {"count example", "-o", "yaml"},
		{"count example", "--request-timeout", "0s"},
	} {
		query(args...).diagnostic(t, 2, "invalid_arguments")
	}
	if reads.Load() != before {
		t.Fatal("invalid or unsupported ZQL was sent to the service")
	}
	query("query empty").check(t, 0)
	query("query missing").diagnostic(t, 8, "api_failed")
	query("query malformed").diagnostic(t, 8, "api_failed")
	query("query delayed", "--request-timeout", "200ms").diagnostic(t, 6, "timeout")
	denied := query("query denied")
	denied.diagnostic(t, 3, "authentication_failed")
	if strings.Contains(denied.err, "synthetic private") || strings.Contains(denied.err, "query denied") {
		t.Fatal("ZQL diagnostic repeated private query or API body")
	}
	t.Run("PowerShell result set pipeline", func(t *testing.T) {
		runPowerShellScript(t, dir, "RealZql.ps1", "-Endpoint", server.URL, "-Query", statement)
	})
}
