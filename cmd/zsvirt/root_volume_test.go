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

func TestRootVolumeResizeCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		rootVolume = "82000000000000000000000000000001"
		initial    = 8 << 30
		aligned    = 12 << 30
		jobPath    = "/zstack/v1/api-jobs/synthetic-root-resize"
	)
	var size, submitted, expectedResize atomic.Int64
	size.Store(initial)
	expectedResize.Store(aligned)
	var writes, polls, scopedReads atomic.Int32
	var running, wrongRoot, mismatchedReadback atomic.Bool
	var startAfterRootCheck, resizeAfterRootCheck atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		inventory := func() string {
			return fmt.Sprintf(`{"uuid":%q,"name":"synthetic-root","type":"Root","vmInstanceUuid":%q,"size":%d,"status":"Ready","state":"Enabled"}`,
				rootVolume, firstVM, size.Load())
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/volumes/"+rootVolume:
			fmt.Fprintf(w, `{"inventory":%s}`, inventory())
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/volumes":
			q := r.URL.Query()["q"]
			if !slices.Contains(q, "uuid="+rootVolume) {
				t.Errorf("root volume read did not select its disk: %v", q)
			}
			if slices.Contains(q, "vmInstanceUuid="+firstVM) {
				scopedReads.Add(1)
			}
			fmt.Fprintf(w, `{"inventories":[%s],"total":1}`, inventory())
		case r.Method == http.MethodGet && (r.URL.Path == "/zstack/v1/vm-instances" || r.URL.Path == "/zstack/v1/vm-instances/"+firstVM):
			state, disk := "Stopped", rootVolume
			if running.Load() {
				state = "Running"
			}
			if wrongRoot.Load() {
				disk = secondVM
			}
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"state":%q,"rootVolumeUuid":%q}],"total":1}`, firstVM, state, disk)
			if startAfterRootCheck.Swap(false) {
				running.Store(true)
			}
			if resizeAfterRootCheck.Swap(false) {
				size.Store(aligned)
			}
		case r.Method == http.MethodPut && r.URL.Path == "/zstack/v1/volumes/resize/"+rootVolume+"/actions":
			writes.Add(1)
			var request struct {
				ResizeRootVolume struct {
					Size           int64
					VmInstanceUuid string
				}
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil ||
				request.ResizeRootVolume.VmInstanceUuid != firstVM || request.ResizeRootVolume.Size != expectedResize.Load() {
				t.Errorf("unexpected root volume submission: %+v", request)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			submitted.Store(request.ResizeRootVolume.Size)
			w.Header().Set("Location", jobPath)
			w.WriteHeader(http.StatusAccepted)
		case r.Method == http.MethodGet && r.URL.Path == jobPath:
			polls.Add(1)
			size.Store(submitted.Load())
			if mismatchedReadback.Load() {
				wrongRoot.Store(true)
			}
			fmt.Fprintf(w, `{"inventory":%s}`, inventory())
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "storage", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(size string, flags ...string) result {
		args := []string{"--context", "storage", "-o", "json", "--error-format", "json",
			"volume", "resize", rootVolume, "--uuid-only", "--size", size}
		return binary("", append(args, flags...)...)
	}
	run("12GiB").diagnostic(t, 2, "invalid_arguments")
	run("12GiB", "--instance", secondVM, "--dry-run").diagnostic(t, 5, "conflict")
	running.Store(true)
	run("12GiB", "--yes").diagnostic(t, 5, "conflict")
	running.Store(false)
	wrongRoot.Store(true)
	run("12GiB", "--yes").diagnostic(t, 5, "conflict")
	wrongRoot.Store(false)
	run("8GiB", "--yes").check(t, 0)
	run("7GiB", "--yes").diagnostic(t, 5, "conflict")
	run(fmt.Sprint(initial+1), "--yes").diagnostic(t, 5, "conflict")
	preview := run(fmt.Sprint(aligned-1), "--instance", firstVM, "--dry-run")
	preview.check(t, 0)
	if !strings.Contains(preview.out, fmt.Sprintf(`"sizeBytes": %d`, aligned)) ||
		!strings.Contains(preview.out, firstVM) || writes.Load() != 0 || polls.Load() != 0 {
		t.Fatalf("unexpected root resize preview: %+v", preview)
	}
	startAfterRootCheck.Store(true)
	run("12GiB", "--yes").diagnostic(t, 5, "conflict")
	if writes.Load() != 0 || polls.Load() != 0 || size.Load() != initial {
		t.Fatal("root resize submitted after the VM started")
	}
	running.Store(false)
	resizeAfterRootCheck.Store(true)
	alreadyResized := run("12GiB", "--yes")
	alreadyResized.check(t, 0)
	if !strings.Contains(alreadyResized.out, `"status": "skipped"`) || writes.Load() != 0 || polls.Load() != 0 {
		t.Fatal("root resize resubmitted a capacity that had already been reached")
	}
	size.Store(initial)
	confirmed := run(fmt.Sprint(aligned-1), "--instance", firstVM, "--yes")
	confirmed.check(t, 0)
	if !strings.Contains(confirmed.out, `"status": "succeeded"`) || size.Load() != aligned ||
		writes.Load() != 1 || polls.Load() != 1 {
		t.Fatalf("resize did not settle after a single submission: %+v", confirmed)
	}
	size.Store(initial)
	mismatchedReadback.Store(true)
	unconfirmed := run("12GiB", "--yes")
	unconfirmed.check(t, 5)
	if !strings.Contains(unconfirmed.out, `"outcome": "unknown"`) ||
		!strings.Contains(unconfirmed.err, `"phase":"resource"`) || writes.Load() != 2 || polls.Load() != 2 {
		t.Fatalf("root association mismatch did not report an unknown outcome: %+v", unconfirmed)
	}
	wrongRoot.Store(false)
	mismatchedReadback.Store(false)
	t.Run("PowerShell root disk pipeline", func(t *testing.T) {
		size.Store(initial)
		expectedResize.Store(12<<30 + 1<<29)
		runPowerShellIntegration(t, dir, "RealRootVolume.ps1", "-Endpoint", server.URL, "-VmId", firstVM, "-RootVolumeId", rootVolume)
		if size.Load() != expectedResize.Load() || writes.Load() != 3 || polls.Load() != 3 || scopedReads.Load() == 0 {
			t.Fatal("PowerShell preview, root resize or idempotent readback did not settle")
		}
	})
}
