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

func TestGlobalConfigCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		collection = "/zstack/v1/global-configurations"
		name       = "example.setting"
		identity   = "sample." + name
		after      = "synthetic-new-value"
		before     = "synthetic-old-value"
	)
	var lock sync.Mutex
	var requests, writes, polls int
	var stale, denied bool
	current, proposed := before, ""
	var configID int64 = 9007199254740993
	var afterFirstRead func()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lock.Lock()
		defer lock.Unlock()
		requests++
		w.Header().Set("Content-Type", "application/json")
		send := func(data any) { _ = json.NewEncoder(w).Encode(data) }
		switch r.Method + " " + r.URL.Path {
		case "GET " + collection:
			if !slices.Equal(r.URL.Query()["q"], []string{"category=sample", "name=" + name}) {
				t.Error("global configuration lookup did not use the full key")
			}
			send(map[string]any{"inventories": []map[string]any{{"category": "sample", "name": name, "id": configID,
				"value": current, "defaultValue": "synthetic-default-value"}}, "total": 1})
			if afterFirstRead != nil {
				afterFirstRead()
				afterFirstRead = nil
			}
		case "PUT " + collection + "/sample/" + name + "/actions":
			writes++
			var req struct {
				UpdateGlobalConfig struct{ Value *string }
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.UpdateGlobalConfig.Value == nil {
				t.Errorf("unexpected update envelope: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			proposed = *req.UpdateGlobalConfig.Value
			if denied {
				w.WriteHeader(http.StatusForbidden)
				send(map[string]any{"error": map[string]any{"description": proposed}})
				return
			}
			w.Header().Set("Location", "/zstack/v1/api-jobs/example-config")
			w.WriteHeader(http.StatusAccepted)
		case "GET /zstack/v1/api-jobs/example-config":
			polls++
			if !stale {
				current = proposed
			}
			// The Java event from GlobalConfigInventory.valueOf(GlobalConfig) omits category.
			send(map[string]any{"inventory": map[string]any{"name": name, "value": proposed}})
		default:
			t.Errorf("unexpected global config route: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "admin", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(stdin, key string, args ...string) result {
		return binary(stdin, append([]string{"--context", "admin", "-o", "json", "--error-format", "json", "global-config", "set", key}, args...)...)
	}
	noValue := func(value result, code int, status string) {
		t.Helper()
		value.check(t, code)
		if strings.Contains(value.out+value.err, "synthetic-") || !strings.Contains(value.out, status) {
			t.Fatal("configuration output disclosed a value or reported the wrong status")
		}
	}
	run("", identity).diagnostic(t, 2, "invalid_arguments")
	run("", "sample./example", "--value", after, "--yes").diagnostic(t, 2, "invalid_arguments")
	run("", identity, "--value", after).diagnostic(t, 2, "invalid_arguments")
	lock.Lock()
	initial := requests
	lock.Unlock()
	run("", identity, "--value-stdin", "--yes", "-o", "table", "--fields", "value").diagnostic(t, 2, "invalid_arguments")
	run("", identity, "--value-stdin", "--dry-run", "-o", "table", "--fields", "defaultValue").diagnostic(t, 2, "invalid_arguments")
	lock.Lock()
	if requests != initial {
		t.Error("unsafe column selection reached the API")
	}
	lock.Unlock()
	checkServiceTable(t, run("", identity, "--value-stdin", "--dry-run", "-o", "table", "--fields", "name,category,operationStatus"),
		"NAME CATEGORY OPERATION STATUS", name+" sample skipped")
	noValue(run("", identity, "--value", after, "--dry-run"), 0, "skipped")
	noValue(run("", identity, "--value-stdin", "--dry-run"), 0, "skipped")
	noValue(run(after, identity, "--value-stdin", "--yes"), 0, "succeeded")
	noValue(run("", identity, "--value", after, "--yes"), 0, "skipped")
	lock.Lock()
	stale = true
	lock.Unlock()
	noValue(run("", identity, "--value", before, "--yes"), 5, "unknown")
	lock.Lock()
	stale, denied = false, true
	lock.Unlock()
	rejected := run("", identity, "--value", before, "--yes")
	rejected.diagnostic(t, 3, "authentication_failed")
	if strings.Contains(rejected.err, before) {
		t.Fatal("configuration diagnostics disclosed the rejected value")
	}
	lock.Lock()
	denied = false
	lock.Unlock()
	verified := run("", identity, "--value", before, "--yes", "-o", "table", "--fields", "category,name,operationStatus")
	noValue(verified, 0, "succeeded")
	checkServiceTable(t, verified, "CATEGORY NAME OPERATION STATUS", "sample "+name+" succeeded")
	lock.Lock()
	if current != before || writes != 4 || polls != 3 {
		t.Errorf("unexpected write, poll or recovery count: %d writes, %d polls", writes, polls)
	}
	lock.Unlock()
	t.Run("automatic confirmation rechecks the previous value and identity", func(t *testing.T) {
		for _, change := range []struct {
			label   string
			replace func()
		}{
			{"value", func() { current = "synthetic-concurrent-value" }},
			{"numeric identity", func() { configID-- }},
		} {
			lock.Lock()
			current = before
			afterFirstRead = change.replace
			priorWrites, priorPolls := writes, polls
			lock.Unlock()

			rejected := run(after, identity, "--value-stdin", "--yes")
			rejected.diagnostic(t, 5, "conflict")
			if strings.Contains(rejected.out+rejected.err, "synthetic-") {
				t.Fatal("configuration conflict disclosed a value")
			}
			lock.Lock()
			unchanged := afterFirstRead == nil && writes == priorWrites && polls == priorPolls
			lock.Unlock()
			if !unchanged {
				t.Fatalf("concurrent change of %s reached the write or polling route", change.label)
			}
		}
	})
}
