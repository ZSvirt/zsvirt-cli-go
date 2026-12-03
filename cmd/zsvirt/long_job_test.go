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

func TestLongJobActionsCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const id = "81000000000000000000000000000041"
	const collection = "/zstack/v1/longjobs"
	const receipt = "/zstack/v1/api-jobs/resume-long-job"
	var state atomic.Value
	state.Store("Suspended")
	var backgroundCompletes, resumeReadbackUnknown atomic.Bool
	var readsAfterResume, requests, writes, polls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		row := func() string {
			return fmt.Sprintf(`{"uuid":%q,"name":"example-job","state":%q,"jobName":"ExampleWorker","jobData":"synthetic private job data","jobResult":"synthetic private result"}`, id, state.Load())
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /zstack/v1/vm-instances":
			fmt.Fprint(w, `{"inventories":[]}`)
		case "GET " + collection:
			fmt.Fprintf(w, `{"inventories":[%s],"total":1}`, row())
		case "GET " + collection + "/" + id:
			if backgroundCompletes.Load() && state.Load() == "Running" && readsAfterResume.Add(1) > 1 {
				state.Store("Succeeded")
			}
			fmt.Fprintf(w, `{"inventory":%s}`, row())
		case "PUT " + collection + "/" + id + "/actions":
			writes.Add(1)
			switch state.Load() {
			case "Suspended":
				checkSnapshotActionBody(t, r, "resumeLongJob")
				w.Header().Set("Location", receipt)
				w.WriteHeader(http.StatusAccepted)
			case "Canceling":
				checkSnapshotActionBody(t, r, "cleanLongJob")
				state.Store("Canceled")
				w.WriteHeader(http.StatusNoContent)
			default:
				t.Errorf("unexpected long job mutation in %s", state.Load())
				w.WriteHeader(http.StatusConflict)
			}
		case "GET " + receipt:
			polls.Add(1)
			if !resumeReadbackUnknown.Load() {
				state.Store("Running")
			}
			fmt.Fprintf(w, `{"inventory":%s}`, row())
		default:
			t.Errorf("unexpected long job request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "jobs", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "jobs", "-o", "json", "--error-format", "json"}, args...)...)
	}
	run("job", "--dry-run", "resume", id, "--uuid-only").check(t, 0)
	run("job", "resume", id, "--uuid-only").diagnostic(t, 2, "invalid_arguments")
	if requests.Load() != 0 {
		t.Fatal("preview or unconfirmed action contacted the server")
	}
	detail := run("describe", "long-job", id, "--fields", "uuid,state")
	detail.check(t, 0)
	if !strings.Contains(detail.out, id) || !strings.Contains(detail.out, "Suspended") ||
		strings.Contains(detail.out, "synthetic private") || strings.Contains(detail.out, "jobName") {
		t.Fatalf("invalid long job metadata: %+v", detail)
	}
	run("describe", "job", id, "--fields", "jobData").diagnostic(t, 2, "invalid_arguments")
	run("job", "clean", id, "--yes").diagnostic(t, 5, "conflict")
	resumed := run("job", "resume", id, "--uuid-only", "--yes")
	resumed.check(t, 0)
	if !strings.Contains(resumed.out, `"state": "Running"`) || strings.Contains(resumed.out+resumed.err, "synthetic private") {
		t.Fatalf("invalid job readback: %+v", resumed)
	}
	run("job", "resume", id, "--uuid-only", "--yes").diagnostic(t, 5, "conflict")
	state.Store("Canceling")
	cleaned := run("job", "clean", id, "--yes")
	cleaned.check(t, 0)
	if !strings.Contains(cleaned.out, `"state": "Canceled"`) || writes.Load() != 2 || polls.Load() != 1 {
		t.Fatalf("unexpected long job cleanup: %+v, writes=%d polls=%d", cleaned, writes.Load(), polls.Load())
	}
	t.Run("PowerShell resume and wait in separate processes", func(t *testing.T) {
		state.Store("Suspended")
		backgroundCompletes.Store(true)
		runPowerShellIntegration(t, dir, "RealLongJob.ps1", "-Endpoint", server.URL, "-JobId", id)
		runPowerShellScript(t, dir, "RealLongJob.ps1", "-Endpoint", server.URL, "-JobId", id, "-Stage", "Wait")
		if state.Load() != "Succeeded" || writes.Load() != 3 || polls.Load() != 2 {
			t.Fatalf("unexpected PowerShell job state or submissions: state=%s writes=%d polls=%d", state.Load(), writes.Load(), polls.Load())
		}
	})
	t.Run("PowerShell reports the three terminal states", func(t *testing.T) {
		before := writes.Load()
		for _, terminal := range []string{"Succeeded", "Failed", "Canceled"} {
			state.Store(terminal)
			runPowerShellScript(t, dir, "RealLongJob.ps1", "-Endpoint", server.URL, "-JobId", id,
				"-Stage", "Terminal", "-TerminalState", terminal)
		}
		if writes.Load() != before {
			t.Fatal("waiting wrote to the management API")
		}
	})
	t.Run("PowerShell retains an unknown resume outcome without resubmission", func(t *testing.T) {
		state.Store("Suspended")
		resumeReadbackUnknown.Store(true)
		before, beforePolls := writes.Load(), polls.Load()
		runPowerShellScript(t, dir, "RealLongJob.ps1", "-Endpoint", server.URL, "-JobId", id, "-Stage", "Unknown")
		if writes.Load() != before+1 || polls.Load() != beforePolls+1 {
			t.Fatal("an unconfirmed resume was not submitted exactly once")
		}
	})
}
