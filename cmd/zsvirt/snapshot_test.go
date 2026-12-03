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

func TestSnapshotCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		volume        = "81000000000000000000000000000011"
		rootVolume    = "81000000000000000000000000000012"
		snapshot      = "81000000000000000000000000000021"
		group         = "81000000000000000000000000000022"
		rootSnapshot  = "81000000000000000000000000000023"
		groupSnapshot = "81000000000000000000000000000024"
		tree          = "81000000000000000000000000000031"
		rootTree      = "81000000000000000000000000000032"
		snapsPath     = "/zstack/v1/volume-snapshots"
		volumesPath   = "/zstack/v1/volumes"
		jobsPath      = "/zstack/v1/api-jobs/"
	)
	var exists, grouped, reverted, groupReverted, running, partial, missingReceipt, hasChild atomic.Bool
	var writes, polls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		vmState := "Stopped"
		if running.Load() {
			vmState = "Running"
		}
		snapshotRow := func(id, name, vol, treeID string, latest bool) string {
			return fmt.Sprintf(`{"uuid":%q,"name":%q,"volumeUuid":%q,"treeUuid":%q,"state":"Enabled","status":"Ready","latest":%t,"primaryStorageInstallPath":"synthetic-private-path"}`, id, name, vol, treeID, latest)
		}
		groupRow := fmt.Sprintf(`{"uuid":%q,"name":"example-group","vmInstanceUuid":%q,"snapshotCount":2,"volumeSnapshotRefs":[{"volumeUuid":%q,"volumeType":"Root","volumeSnapshotUuid":%q},{"volumeUuid":%q,"volumeType":"Data","volumeSnapshotUuid":%q}]}`,
			group, firstVM, rootVolume, rootSnapshot, volume, groupSnapshot)
		send := func(row string) { fmt.Fprintf(w, `{"inventory":%s}`, row) }
		job := func(name string) {
			w.Header().Set("Location", jobsPath+name)
			w.WriteHeader(http.StatusAccepted)
		}
		switch r.Method + " " + r.URL.Path {
		case "GET " + snapsPath:
			if r.URL.Query().Get("q") == "parentUuid="+snapshot {
				if hasChild.Load() {
					fmt.Fprintf(w, `{"inventories":[%s]}`, snapshotRow(rootSnapshot, "child", volume, tree, false))
					return
				}
			} else if exists.Load() {
				fmt.Fprintf(w, `{"inventories":[%s],"total":1}`, snapshotRow(snapshot, "example-point", volume, tree, reverted.Load()))
				return
			}
			fmt.Fprint(w, `{"inventories":[],"total":0}`)
		case "GET /zstack/v1/vm-instances/" + firstVM:
			send(fmt.Sprintf(`{"uuid":%q,"state":%q,"rootVolumeUuid":%q}`, firstVM, vmState, rootVolume))
		case "GET /zstack/v1/vm-instances":
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"state":%q}],"total":1}`, firstVM, vmState)
		case "GET " + volumesPath + "/" + volume:
			send(fmt.Sprintf(`{"uuid":%q,"type":"Data","status":"Ready","vmInstanceUuid":%q}`, volume, firstVM))
		case "GET " + volumesPath:
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"name":"example-volume","type":"Data","status":"Ready","vmInstanceUuid":%q,"size":1024}],"total":1}`, volume, firstVM)
		case "GET " + volumesPath + "/" + rootVolume:
			send(fmt.Sprintf(`{"uuid":%q,"type":"Root","status":"Ready","vmInstanceUuid":%q}`, rootVolume, firstVM))
		case "GET " + snapsPath + "/" + snapshot:
			if !exists.Load() {
				fmt.Fprint(w, `{"inventories":[]}`)
			} else {
				send(snapshotRow(snapshot, "example-point", volume, tree, reverted.Load()))
			}
		case "GET " + snapsPath + "/" + groupSnapshot:
			if grouped.Load() {
				send(snapshotRow(groupSnapshot, "data-member", volume, tree, groupReverted.Load()))
			} else {
				fmt.Fprint(w, `{"inventories":[]}`)
			}
		case "GET " + snapsPath + "/" + rootSnapshot:
			if grouped.Load() {
				send(snapshotRow(rootSnapshot, "root-member", rootVolume, rootTree, groupReverted.Load()))
			} else {
				fmt.Fprint(w, `{"inventories":[]}`)
			}
		case "GET " + snapsPath + "/group/" + group:
			if !grouped.Load() {
				fmt.Fprint(w, `{"inventories":[]}`)
			} else {
				send(groupRow)
			}
		case "GET " + snapsPath + "/trees/" + tree:
			send(fmt.Sprintf(`{"uuid":%q,"volumeUuid":%q,"current":%t}`, tree, volume, reverted.Load() || groupReverted.Load()))
		case "GET " + snapsPath + "/trees/" + rootTree:
			send(fmt.Sprintf(`{"uuid":%q,"volumeUuid":%q,"current":%t}`, rootTree, rootVolume, groupReverted.Load()))
		case "POST " + volumesPath + "/" + volume + "/volume-snapshots":
			writes.Add(1)
			var request struct {
				Params struct{ Name, ResourceUUID string }
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Params.Name != "example-point" || request.Params.ResourceUUID != snapshot {
				t.Errorf("unexpected snapshot creation body: %+v", request)
			}
			job("make-snapshot")
		case "GET " + jobsPath + "make-snapshot":
			polls.Add(1)
			exists.Store(true)
			send(snapshotRow(snapshot, "example-point", volume, tree, false))
		case "PUT " + snapsPath + "/" + snapshot + "/actions":
			writes.Add(1)
			checkSnapshotActionBody(t, r, "revertVolumeFromSnapshot")
			if missingReceipt.Load() {
				w.WriteHeader(http.StatusAccepted)
				return
			}
			job("revert-snapshot")
		case "GET " + jobsPath + "revert-snapshot":
			polls.Add(1)
			reverted.Store(true)
			fmt.Fprint(w, `{"success":true}`)
		case "DELETE " + snapsPath + "/" + snapshot:
			writes.Add(1)
			if r.URL.Query().Get("scope") != "single" {
				t.Error("single snapshot deletion could affect the chain")
			}
			exists.Store(false)
			w.WriteHeader(http.StatusNoContent)
		case "POST " + snapsPath + "/group":
			writes.Add(1)
			var request struct {
				Params struct {
					Name, ResourceUUID, RootVolumeUUID string
					WithMemory                         bool
				}
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Params.Name != "example-group" ||
				request.Params.ResourceUUID != group || request.Params.RootVolumeUUID != rootVolume || request.Params.WithMemory {
				t.Errorf("unexpected snapshot group body: %+v", request)
			}
			job("make-group")
		case "GET " + jobsPath + "make-group":
			polls.Add(1)
			grouped.Store(true)
			send(groupRow)
		case "PUT " + snapsPath + "/group/" + group + "/actions":
			writes.Add(1)
			checkSnapshotActionBody(t, r, "revertVmFromSnapshotGroup")
			job("revert-group")
		case "GET " + jobsPath + "revert-group":
			polls.Add(1)
			failed := partial.Load()
			groupReverted.Store(!failed)
			errorBody := "null"
			if failed {
				errorBody = `{"details":"synthetic private error"}`
			}
			fmt.Fprintf(w, `{"results":[{"volumeUuid":%q,"snapshotUuid":%q,"success":true},{"volumeUuid":%q,"snapshotUuid":%q,"success":%t,"error":%s}]}`, rootVolume, rootSnapshot, volume, groupSnapshot, !failed, errorBody)
		case "DELETE " + snapsPath + "/group/" + group:
			writes.Add(1)
			if r.URL.Query().Get("scope") != "single" {
				t.Error("snapshot group deletion could affect other snapshot chains")
			}
			job("delete-group")
		case "GET " + jobsPath + "delete-group":
			polls.Add(1)
			grouped.Store(false)
			fmt.Fprintf(w, `{"results":[{"volumeUuid":%q,"snapshotUuid":%q,"success":true},{"volumeUuid":%q,"snapshotUuid":%q,"success":true}]}`, rootVolume, rootSnapshot, volume, groupSnapshot)
		default:
			if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, snapsPath+"/") &&
				len(strings.TrimPrefix(r.URL.Path, snapsPath+"/")) == 32 {
				fmt.Fprint(w, `{"inventories":[]}`)
				return
			}
			t.Errorf("unexpected snapshot request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "snapshots", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "snapshots", "-o", "json", "--error-format", "json"}, args...)...)
	}
	create := []string{"snapshot", "create", volume, "--name", "example-point", "--resource-uuid", snapshot, "--uuid-only"}
	run(create...).diagnostic(t, 2, "invalid_arguments")
	run(append(create, "--dry-run")...).check(t, 0)
	run(append(slices.Clone(create), "--dry-run", "-o", "table", "--fields", "uuid,volumeUuid,operationStatus")...).
		checkActionTable(t, "UUID VOLUME UUID OPERATION STATUS", snapshot+" "+volume+" skipped")
	preview := run("snapshot", "create", volume, "--name", "generated-id", "--dry-run")
	preview.check(t, 0)
	var previewValue struct{ UUID string }
	if err := json.Unmarshal([]byte(preview.out), &previewValue); err != nil || len(previewValue.UUID) != 32 {
		t.Fatalf("snapshot preview did not generate an identity: %+v", preview)
	}
	if writes.Load() != 0 {
		t.Fatal("snapshot preview sent a write")
	}
	created := run(append(slices.Clone(create), "--yes", "-o", "table", "--fields", "uuid,volumeUuid,status,operationStatus")...)
	created.checkActionTable(t, "UUID VOLUME UUID STATUS OPERATION STATUS", snapshot+" "+volume+" Ready succeeded")
	if !strings.Contains(created.out, volume) || strings.Contains(created.out, "synthetic-private") {
		t.Fatalf("invalid snapshot readback: %+v", created)
	}
	run(append(create, "--yes")...).diagnostic(t, 5, "conflict")
	run("snapshot", "revert", snapshot, "--volume", rootVolume, "--yes").diagnostic(t, 5, "conflict")
	running.Store(true)
	run("snapshot", "revert", snapshot, "--volume", volume, "--yes").diagnostic(t, 5, "conflict")
	running.Store(false)
	missingReceipt.Store(true)
	unconfirmed := run("snapshot", "revert", snapshot, "--volume", volume, "--yes")
	unconfirmed.check(t, 8)
	if !strings.Contains(unconfirmed.out, `"outcome": "unknown"`) || polls.Load() != 1 {
		t.Fatalf("missing receipt was reported as successful: %+v", unconfirmed)
	}
	missingReceipt.Store(false)
	restored := run("snapshot", "revert", snapshot, "--volume", volume, "--yes")
	restored.check(t, 0)
	if !strings.Contains(restored.out, `"latest": true`) || !reverted.Load() {
		t.Fatalf("recovery point was not read back: %+v", restored)
	}
	run("delete", "snapshot", snapshot, "--volume", rootVolume, "--yes").diagnostic(t, 5, "conflict")
	hasChild.Store(true)
	run("delete", "snapshot", snapshot, "--volume", volume, "--yes").diagnostic(t, 5, "conflict")
	hasChild.Store(false)
	run("delete", "snapshot", snapshot, "--volume", volume, "--yes").check(t, 0)
	if exists.Load() {
		t.Fatal("snapshot remained after single deletion")
	}
	createGroup := []string{"snapshot", "create-group", firstVM, "--name", "example-group", "--resource-uuid", group, "--yes"}
	run(append(createGroup, "--with-memory")...).diagnostic(t, 5, "conflict")
	run(createGroup...).check(t, 0)
	run("snapshot", "revert-group", group, "--instance", secondVM, "--yes").diagnostic(t, 5, "conflict")
	run("snapshot", "revert-group", group, "--instance", firstVM, "--dry-run").check(t, 0)
	partial.Store(true)
	failed := run("snapshot", "revert-group", group, "--instance", firstVM, "--yes")
	failed.check(t, 8)
	if !strings.Contains(failed.out, `"outcome": "unknown"`) || strings.Contains(failed.err, "synthetic private") {
		t.Fatalf("partial recovery was not reported safely: %+v", failed)
	}
	partial.Store(false)
	ok := run("snapshot", "revert-group", group, "--instance", firstVM, "--yes")
	ok.check(t, 0)
	if !strings.Contains(ok.out, rootSnapshot) || !strings.Contains(ok.out, groupSnapshot) || !groupReverted.Load() || writes.Load() != 7 || polls.Load() != 5 {
		t.Fatalf("unexpected snapshot operation counts or group readback: %+v, writes=%d polls=%d", ok, writes.Load(), polls.Load())
	}
	run("delete", "snapshot-group", group, "--instance", secondVM, "--yes").diagnostic(t, 5, "conflict")
	run("delete", "snapshot-group", group, "--instance", firstVM, "--dry-run").check(t, 0)
	run("delete", "snapshot-group", group, "--instance", firstVM, "--yes").check(t, 0)
	if grouped.Load() || writes.Load() != 8 || polls.Load() != 6 {
		t.Fatalf("snapshot group cleanup: grouped=%t writes=%d polls=%d", grouped.Load(), writes.Load(), polls.Load())
	}
	t.Run("PowerShell snapshot pipeline", func(t *testing.T) {
		reverted.Store(false)
		runPowerShellIntegration(t, dir, "RealSnapshot.ps1", "-Endpoint", server.URL, "-VolumeId", volume, "-SnapshotId", snapshot)
		if exists.Load() || !reverted.Load() || writes.Load() != 11 || polls.Load() != 8 {
			t.Fatalf("unexpected PowerShell snapshot state: exists=%t reverted=%t writes=%d polls=%d",
				exists.Load(), reverted.Load(), writes.Load(), polls.Load())
		}
	})
}

func checkSnapshotActionBody(t *testing.T, r *http.Request, action string) {
	t.Helper()
	var body map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body) != 1 || string(body[action]) != "{}" {
		t.Errorf("unexpected snapshot action body: %v", body)
	}
}
