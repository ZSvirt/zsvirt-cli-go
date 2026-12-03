package main

import (
	"bytes"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/client"
)

type result struct {
	out  string
	err  string
	code int
}

func (r result) check(t *testing.T, code int) {
	t.Helper()
	if r.code != code {
		t.Fatalf("exit %d, expected %d. stdout=%q stderr=%q", r.code, code, r.out, r.err)
	}
}

func (r result) diagnostic(t *testing.T, code int, name string) {
	t.Helper()
	r.check(t, code)
	var value struct {
		Error struct {
			Code     string
			ExitCode int
		}
	}
	if r.out != "" || json.Unmarshal([]byte(r.err), &value) != nil || value.Error.Code != name || value.Error.ExitCode != code {
		t.Fatalf("unexpected diagnostic: %+v", r)
	}
}

func (r result) checkActionTable(t *testing.T, columns string, values ...string) {
	t.Helper()
	r.check(t, 0)
	lines := strings.Split(strings.TrimSpace(r.out), "\n")
	if len(lines) != len(values)+1 || strings.Join(strings.Fields(lines[0]), " ") != columns || r.err != "" {
		t.Fatalf("unexpected result table: stdout=%q stderr=%q", r.out, r.err)
	}
	for i, value := range values {
		if got := strings.Join(strings.Fields(lines[i+1]), " "); got != value {
			t.Fatalf("unexpected row %d: got %q, expected %q", i+1, got, value)
		}
	}
}

func hasManagementTransport() bool {
	_, ok := any(sdk.DefaultZSConfig("manager.example.test")).(interface {
		WithAPITransport(string, *http.Transport) *sdk.ZSConfig
	})
	return ok
}

func requireManagementTransport(t *testing.T) {
	t.Helper()
	if hasManagementTransport() {
		return
	}
	const reason = "the pinned SDK does not include management transport"
	if os.Getenv("ZSVIRT_REQUIRE_MANAGEMENT_CONTRACTS") == "1" {
		t.Fatal(reason)
	}
	t.Skip(reason)
}

func TestManagementSDKTransport(t *testing.T) {
	requireManagementTransport(t)
}

func TestActionGroupFlagPlacement(t *testing.T) {
	run := testCLI(t, t.TempDir())
	for _, action := range []struct{ group, leaf string }{
		{"instance", "start"}, {"update", "instance"}, {"snapshot", "create"}, {"volume", "resize"},
		{"image", "sync"}, {"host", "add-kvm"}, {"primary-storage", "add-local"}, {"backup-storage", "add-image-store"},
		{"global-config", "set"}, {"security-group", "attach-l3"}, {"eip", "attach"},
		{"port-forwarding", "detach"}, {"load-balancer", "add-nic"}, {"job", "resume"},
		{"create", "instance"}, {"delete", "instance"}, {"expunge", "volume"},
	} {
		t.Run(action.group, func(t *testing.T) {
			flags := []string{"--dry-run"}
			switch action.group {
			case "job":
			case "create", "delete", "expunge":
				flags = append(flags, "-v")
			default:
				flags = append(flags, "--fields", "uuid")
			}
			before := run("", append(append([]string{action.group}, flags...), action.leaf, "--help")...)
			after := run("", append([]string{action.group, action.leaf, "--help"}, flags...)...)
			before.check(t, 0)
			after.check(t, 0)
			if before.out != after.out || before.err != after.err || !strings.Contains(before.out, "Usage:") {
				t.Fatal("flag location changed the selected command or its help")
			}
		})
	}
}

func testCLI(t *testing.T, dir string) func(string, ...string) result {
	t.Helper()
	binary := filepath.Join(dir, "zsvirt")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if data, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, data)
	}
	return func(input string, args ...string) result {
		cmd := exec.Command(binary, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		cmd.Stdin = strings.NewReader(input)
		err := cmd.Run()
		code := 0
		if err != nil {
			if exit, ok := err.(*exec.ExitError); ok {
				code = exit.ExitCode()
			} else {
				panic(err)
			}
		}
		return result{stdout.String(), stderr.String(), code}
	}
}

func TestEpicOneCLI(t *testing.T) {
	dir := t.TempDir()
	store := filepath.Join(dir, "config", "config.yaml")
	t.Setenv("ZSVIRT_CONFIG", store)
	t.Setenv("ZSVIRT_CA_FILE", "")
	run := testCLI(t, dir)
	t.Run("offline commands and errors", func(t *testing.T) {
		help := run("", "--help")
		help.check(t, 0)
		if !strings.Contains(help.out, "zsvirt [flags]") || strings.Contains(help.out, "zsvirt-cli") {
			t.Fatalf("unexpected command name in help: %s", help.out)
		}
		for _, name := range []string{"login", "logout", "config", "doctor", "completion", "version"} {
			if !strings.Contains(help.out, name) {
				t.Errorf("help misses %s", name)
			}
		}
		version := run("", "version", "-o", "json")
		version.check(t, 0)
		if !json.Valid([]byte(version.out)) || version.err != "" {
			t.Fatalf("version output: %+v", version)
		}
		for _, args := range [][]string{{"unknown"}, {"config", "use-context"}, {"--bogus", "version"}, {"version", "-o", "invalid"}} {
			run("", append([]string{"--error-format", "json"}, args...)...).diagnostic(t, 2, "invalid_arguments")
		}
		empty := run("", "config", "contexts", "-o", "json")
		empty.check(t, 0)
		if strings.TrimSpace(empty.out) != "[]" {
			t.Fatalf("unexpected empty contexts: %+v", empty)
		}
		completion := run("", "completion", "zsh")
		completion.check(t, 0)
		if !strings.Contains(completion.out, "#compdef zsvirt") || strings.Contains(completion.out, "zsvirt-cli") {
			t.Fatal("completion uses the wrong command name")
		}
		if _, err := os.Stat(store); !os.IsNotExist(err) {
			t.Fatalf("offline reads created configuration: %v", err)
		}
	})
	t.Run("context mutations and concurrent writers", func(t *testing.T) {
		var wg sync.WaitGroup
		results := make(chan result, 8)
		for i := 0; i < cap(results); i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				results <- run("synthetic-test-key", "login", "manager.example.test", "--context-name", fmt.Sprintf("env%d", i), "--ak", "synthetic-id", "--access-key-secret-stdin", "--no-switch")
			}(i)
		}
		wg.Wait()
		close(results)
		for r := range results {
			r.check(t, 0)
		}
		run("", "config", "use-context", "env0").check(t, 0)
		selected := run("", "--context", "env1", "config", "current-context", "-o", "text")
		selected.check(t, 0)
		if strings.TrimSpace(selected.out) != "env1" {
			t.Fatalf("override: %+v", selected)
		}
		current := run("", "config", "current-context")
		current.check(t, 0)
		if strings.TrimSpace(current.out) != "env0" {
			t.Fatalf("persistent selection: %+v", current)
		}
		view := run("", "config", "view", "-o", "yaml")
		view.check(t, 0)
		if strings.Contains(view.out, "synthetic-test-key") || strings.Contains(view.out, "synthetic-id") {
			t.Fatal("config view exposed access-key credentials")
		}
		list := run("", "config", "get-contexts", "-o", "json")
		list.check(t, 0)
		var rows []map[string]any
		if err := json.Unmarshal([]byte(list.out), &rows); err != nil || len(rows) != 8 {
			t.Fatalf("lost concurrent contexts: %+v", list)
		}
		run("", "config", "rename-context", "env1", "renamed").check(t, 0)
		run("", "config", "delete-context", "renamed").check(t, 0)
		run("", "--context", "missing", "--error-format", "json", "doctor").diagnostic(t, 4, "not_found")
		run("", "--context", "env2", "doctor", "--offline").check(t, 0)
		if runtime.GOOS != "windows" {
			info, err := os.Stat(store)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != 0600 {
				t.Fatal("configuration is not owner-only")
			}
		}
	})
	t.Run("SDK login TLS and streams", func(t *testing.T) {
		var requests, revocations, queries, loginStatus atomic.Int32
		var slowSession atomic.Bool
		secret := "synthetic-account-secret"
		serve := func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodPut && r.URL.Path == "/zstack/v1/accounts/login":
				body, _ := io.ReadAll(r.Body)
				if strings.Contains(string(body), secret) {
					t.Error("login sent the plain password")
				}
				switch loginStatus.Load() {
				case http.StatusForbidden:
					w.WriteHeader(http.StatusForbidden)
					fmt.Fprintf(w, `{"error":{"details":"%s"}}`, secret)
				case http.StatusTemporaryRedirect:
					w.Header().Set("Location", "http://"+r.Host+r.URL.Path)
					w.WriteHeader(http.StatusTemporaryRedirect)
				default:
					fmt.Fprint(w, `{"inventory":{"uuid":"synthetic-session"}}`)
				}
			case r.Method == http.MethodDelete && r.URL.Path == "/zstack/v1/accounts/sessions/synthetic-session":
				if r.Header.Get("Authorization") != "OAuth synthetic-session" {
					t.Error("logout used wrong session")
				}
				revocations.Add(1)
				w.WriteHeader(http.StatusNoContent)
			case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/valid"):
				if slowSession.Load() {
					select {
					case <-r.Context().Done():
					case <-time.After(3 * time.Second):
					}
					return
				}
				fmt.Fprint(w, `{"valid":true}`)
			case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/zones":
				if r.URL.Query().Get("limit") != "1" {
					t.Error("doctor did not bound the zone query")
				}
				queries.Add(1)
				fmt.Fprint(w, `{"inventories":[]}`)
			default:
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		}
		server := httptest.NewUnstartedServer(http.HandlerFunc(serve))
		server.Config.ErrorLog = log.New(io.Discard, "", 0)
		server.StartTLS()
		defer server.Close()
		login := func(endpoint string) result {
			return run(secret, "login", endpoint, "--context-name", "tls", "--no-switch", "--username", "synthetic-admin", "--password-stdin", "--save-password=false", "-o", "json", "--error-format", "json")
		}
		if !hasManagementTransport() {
			login(server.URL).diagnostic(t, 1, "operation_failed")
			if requests.Load() != 0 {
				t.Fatal("reference SDK build attempted online login")
			}
			requireManagementTransport(t)
			return
		}
		login(server.URL).diagnostic(t, 7, "connection_failed")
		if requests.Load() != 0 {
			t.Fatal("untrusted endpoint received HTTP request")
		}
		ca := filepath.Join(dir, "test-ca.crt")
		cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
		if err := os.WriteFile(ca, cert, 0600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("ZSVIRT_CA_FILE", ca)
		hostnameMismatch := strings.Replace(server.URL, strings.Split(server.Listener.Addr().String(), ":")[0], "localhost", 1)
		login(hostnameMismatch).diagnostic(t, 7, "connection_failed")
		if requests.Load() != 0 {
			t.Fatal("hostname mismatch reached HTTP server")
		}
		r := login(server.URL)
		r.check(t, 0)
		if r.err != "" || !json.Valid([]byte(r.out)) || strings.Contains(r.out, "synthetic-session") {
			t.Fatalf("unexpected login output: %+v", r)
		}
		content, err := os.ReadFile(store)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(content, []byte(secret)) {
			t.Fatal("stdin password saved")
		}
		offline := run("", "--context", "tls", "doctor", "--offline", "-o", "json")
		offline.check(t, 0)
		if requests.Load() != 1 {
			t.Fatal("offline doctor made a request")
		}
		run("", "--context", "tls", "doctor", "-o", "json").check(t, 0)
		slowSession.Store(true)
		start := time.Now()
		timedOut := run("", "--context", "tls", "doctor", "--request-timeout", "150ms", "--error-format", "json")
		timedOut.check(t, 6)
		if time.Since(start) >= 2*time.Second || !strings.Contains(timedOut.err, `"code":"timeout"`) {
			t.Fatalf("doctor failed to observe its deadline: %+v", timedOut)
		}
		slowSession.Store(false)
		run("", "--context", "tls", "logout").check(t, 0)
		if revocations.Load() != 1 || queries.Load() != 1 {
			t.Fatal("expected one revocation and one query")
		}
		run("", "--context", "env2", "doctor", "--offline").check(t, 0)
		loginStatus.Store(http.StatusForbidden)
		login(server.URL).diagnostic(t, 3, "authentication_failed")
		loginStatus.Store(http.StatusTemporaryRedirect)
		prev := requests.Load()
		login(server.URL).diagnostic(t, 8, "api_failed")
		if requests.Load() != prev+1 {
			t.Fatal("login retried the redirect")
		}
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		closedAddress := "https://" + listener.Addr().String()
		listener.Close()
		login(closedAddress).diagnostic(t, 7, "connection_failed")
	})
}
