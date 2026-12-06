package command

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSandboxCommandContract(t *testing.T) {
	const base = "/api/v1alpha1/sandboxes"
	data := []byte{0, 0x80, 0xff}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	var requests, mutations atomic.Int32
	var badChecksum atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Header.Get("Authorization") != "Bearer tenant-test" {
			t.Errorf("incorrect tenant authorization")
		}
		if r.Method != "GET" {
			mutations.Add(1)
			if r.Header.Get("Idempotency-Key") != "stable-test" {
				t.Error("request key missing")
			}
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "POST " + base:
			w.WriteHeader(202)
			_, _ = io.WriteString(w, `{"sandboxId":"box","operationId":"operation"}`)
		case "GET " + base:
			if r.URL.Query().Get("limit") != "50" || r.URL.Query().Get("offset") != "0" {
				t.Error("pagination defaults changed")
			}
			_, _ = io.WriteString(w, `{"items":[{"sandboxId":"box","state":"Ready"}]}`)
		case "GET " + base + "/box":
			_, _ = io.WriteString(w, `{"sandboxId":"box","state":"Destroyed","reclaimedAt":"2026-01-01T00:00:00Z"}`)
		case "GET " + base + "/box/connect":
			_, _ = io.WriteString(w, `{"ready":true,"protocolVersion":2}`)
		case "PUT " + base + "/box/files/nested/file":
			got, _ := io.ReadAll(r.Body)
			if !bytes.Equal(got, data) || r.Header.Get("X-Content-SHA256") != digest {
				t.Error("write payload or digest changed")
			}
			_, _ = fmt.Fprintf(w, `{"sha256":%q}`, digest)
		case "GET " + base + "/box/files/nested/file":
			w.Header().Set("Content-Type", "application/octet-stream")
			if badChecksum.Load() {
				w.Header().Set("X-Content-SHA256", strings.Repeat("0", 64))
			} else {
				w.Header().Set("X-Content-SHA256", digest)
			}
			_, _ = w.Write(data)
		case "POST " + base + "/box/executions":
			var body struct{ Argv []string }
			_ = json.NewDecoder(r.Body).Decode(&body)
			if len(body.Argv) != 2 || body.Argv[1] != "--literal" {
				t.Errorf("argv not preserved: %v", body.Argv)
				w.WriteHeader(400)
				return
			}
			state, code := "Exited", 1
			switch body.Argv[0] {
			case "cancel":
				state, code = "Cancelled", 0
			case "timeout":
				state = "TimedOut"
			case "unknown":
				state = "Unknown"
			case "no-ack":
				w.Header().Set("X-Execution-ID", "exec")
				w.WriteHeader(409)
				_, _ = io.WriteString(w, `{"error":"OUTCOME_UNKNOWN"}`)
				return
			}
			_, _ = fmt.Fprintf(w, `{"executionId":"exec","state":%q,"exitCode":%d}`, state, code)
		case "GET " + base + "/box/executions/exec":
			_, _ = io.WriteString(w, `{"executionId":"exec","state":"Exited","exitCode":1,"stderr":"known failure"}`)
		case "GET " + base + "/box/executions/exec/events":
			switch r.Header.Get("Last-Event-ID") {
			case "20":
				w.WriteHeader(409)
				_, _ = io.WriteString(w, `{"error":"CURSOR_GAP"}`)
			case "6":
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, "id: 7\nevent: stdout\ndata: {\"cursor\":7,\"type\":\"stdout\",\"data\":\"NDI=\"}\n\n")
			case "7":
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, "id: 8\nevent: exit\ndata: {\"cursor\":8,\"type\":\"exit\",\"exitCode\":0}\n\nevent: end\ndata: {}\n\n")
			default:
				t.Error("missing expected continuation cursor")
			}
		case "POST " + base + "/box/executions/exec/cancel":
			_, _ = io.WriteString(w, `{"executionId":"exec","state":"Cancelled","exitCode":0}`)
		case "DELETE " + base + "/box":
			w.WriteHeader(202)
			_, _ = io.WriteString(w, `{}`)
		case "GET " + base + "/denied":
			w.WriteHeader(403)
			_, _ = io.WriteString(w, `{"error":"FORBIDDEN"}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	t.Setenv("ZSVIRT_SANDBOX_ENDPOINT", server.URL)
	t.Setenv("ZSVIRT_SANDBOX_TOKEN", "tenant-test")
	t.Setenv("ZSVIRT_CONFIG", t.TempDir()+"/unrelated.yaml")
	run := func(in io.Reader, want int, args ...string) (string, string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		base := []string{"--error-format", "json", "sandbox"}
		if code := Execute(context.Background(), append(base, args...), in, &stdout, &stderr, "test", "synthetic"); code != want {
			t.Fatalf("%v: got exit %d want %d, stdout=%s stderr=%s", args, code, want, stdout.String(), stderr.String())
		}
		return stdout.String(), stderr.String()
	}
	key := []string{"--request-key", "stable-test", "--yes"}
	mutate := func(in io.Reader, want int, args ...string) (string, string) {
		return run(in, want, append(args, key...)...)
	}
	if out, _ := mutate(nil, 0, "create", "approved"); !strings.Contains(out, `"sandboxId":"box"`) {
		t.Fatal(out)
	}
	mutate(nil, 0, "create", "approved")
	run(nil, 0, "list")
	run(nil, 0, "get", "box")
	run(nil, 0, "wait", "box")
	run(nil, 0, "connect", "box")
	mutate(bytes.NewReader(data), 0, "write", "box", "nested/file")
	if out, _ := run(nil, 0, "read", "box", "nested/file", "-o", "yaml"); out != string(data) {
		t.Fatal("read must write raw bytes")
	}
	badChecksum.Store(true)
	if out, _ := run(nil, 7, "read", "box", "nested/file"); out != "" {
		t.Fatal("unverified file bytes leaked to stdout")
	}
	for i, state := range []string{"fail", "cancel", "timeout", "unknown"} {
		out, _ := run(nil, 10+i, append(append([]string{"exec", "box"}, key...), "--", state, "--literal")...)
		if !strings.Contains(out, `"executionId":"exec"`) {
			t.Fatal(out)
		}
	}
	_, lost := run(nil, 5, append(append([]string{"exec", "box"}, key...), "--", "no-ack", "--literal")...)
	if !strings.Contains(lost, `"executionId":"exec"`) || !strings.Contains(lost, "OUTCOME_UNKNOWN") {
		t.Fatal(lost)
	}
	run(nil, 0, "execution", "box", "exec")
	out, _ := run(nil, 7, "events", "box", "exec", "--after", "6", "-o", "text")
	if !strings.Contains(out, `"cursor":7`) {
		t.Fatal(out)
	}
	out, _ = run(nil, 0, "events", "box", "exec", "--after", "7")
	if !strings.Contains(out, `"cursor":8`) {
		t.Fatal(out)
	}
	_, gap := run(nil, 5, "events", "box", "exec", "--after", "20")
	if !strings.Contains(gap, "CURSOR_GAP") {
		t.Fatal(gap)
	}
	mutate(nil, 0, "cancel", "box", "exec")
	out, _ = mutate(nil, 0, "destroy", "box", "--wait")
	if !strings.Contains(out, `"accepted":true`) || !strings.Contains(out, `"reclaimedAt":`) {
		t.Fatal(out)
	}
	_, denied := run(nil, 3, "get", "denied")
	if !strings.Contains(denied, "FORBIDDEN") {
		t.Fatal(denied)
	}
	before := requests.Load()
	run(nil, 2, "write", "box", "nested/file", "--request-key", "stable-test")
	run(nil, 2, "get", "box", "--context", "old-manager")
	run(sandboxUnreadable{t}, 0, "write", "box", "nested/file", "--request-key", "stable-test", "--dry-run")
	t.Setenv("ZSVIRT_SANDBOX_TOKEN", "")
	run(nil, 3, "get", "box")
	if before != requests.Load() || mutations.Load() != 10 {
		t.Fatalf("requests or mutations differ: before=%d after=%d mutations=%d", before, requests.Load(), mutations.Load())
	}
}

type sandboxUnreadable struct{ t *testing.T }

func (r sandboxUnreadable) Read([]byte) (int, error) {
	r.t.Fatal("dry-run consumed stdin")
	return 0, io.EOF
}
