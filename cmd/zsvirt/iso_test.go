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

func TestISOCommandsCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		driveID    = "83000000000000000000000000000001"
		isoID      = "83000000000000000000000000000002"
		otherISO   = "83000000000000000000000000000003"
		otherDrive = "83000000000000000000000000000004"
		api        = "/zstack/v1"
	)
	var inserted, duplicate, hideReadback atomic.Bool
	var writes, polls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		vm := fmt.Sprintf(`{"uuid":%q,"name":"example-vm","state":"Stopped"}`, firstVM)
		drive := func(id string, media bool) string {
			image, occupant := "", ""
			if media {
				image, occupant = isoID, "ISO"
			}
			return fmt.Sprintf(`{"uuid":%q,"name":"example-drive","vmInstanceUuid":%q,"isoUuid":%q,"deviceId":0,"occupant":%q,"isoInstallPath":"synthetic-private-path"}`,
				id, firstVM, image, occupant)
		}
		send := func(row string) { fmt.Fprintf(w, `{"inventory":%s}`, row) }
		list := func(rows ...string) {
			fmt.Fprintf(w, `{"inventories":[%s],"total":%d}`, strings.Join(rows, ","), len(rows))
		}
		image := fmt.Sprintf(`{"uuid":%q,"name":"example-iso","mediaType":"ISO","status":"Ready","state":"Enabled"}`, isoID)
		switch r.Method + " " + r.URL.Path {
		case "GET " + api + "/vm-instances":
			if slices.Contains(r.URL.Query()["q"], "uuid="+secondVM) {
				list(fmt.Sprintf(`{"uuid":%q,"state":"Stopped"}`, secondVM))
			} else {
				list(vm)
			}
		case "GET " + api + "/vm-instances/" + firstVM:
			send(vm)
		case "GET " + api + "/vm-instances/" + secondVM:
			send(fmt.Sprintf(`{"uuid":%q,"state":"Stopped"}`, secondVM))
		case "GET " + api + "/images":
			list(image)
		case "GET " + api + "/images/" + isoID:
			send(image)
		case "GET " + api + "/images/" + otherISO:
			send(fmt.Sprintf(`{"uuid":%q,"mediaType":"RootVolumeTemplate","status":"Ready","state":"Enabled"}`, otherISO))
		case "GET " + api + "/vm-instances/cdroms":
			filter := strings.Join(r.URL.Query()["q"], ",")
			if strings.Contains(filter, "vmInstanceUuid="+secondVM) {
				list()
			} else if !strings.Contains(filter, "vmInstanceUuid="+firstVM) {
				t.Error("CD-ROM query did not verify VM identity")
				list()
			} else if duplicate.Load() {
				list(drive(driveID, inserted.Load()), drive(otherDrive, true))
			} else {
				list(drive(driveID, inserted.Load()))
			}
		case "GET " + api + "/vm-instances/cdroms/" + driveID:
			send(drive(driveID, inserted.Load() && !hideReadback.Load()))
		case "POST " + api + "/vm-instances/" + firstVM + "/iso/" + isoID:
			writes.Add(1)
			var body struct{ SystemTags []string }
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.SystemTags) != 1 || body.SystemTags[0] != "cdromUuid::"+driveID {
				t.Errorf("ISO insertion did not pin the drive: %+v", body)
			}
			w.Header().Set("Location", api+"/api-jobs/attach-iso")
			w.WriteHeader(http.StatusAccepted)
		case "GET " + api + "/api-jobs/attach-iso":
			polls.Add(1)
			inserted.Store(true)
			send(vm)
		case "DELETE " + api + "/vm-instances/" + firstVM + "/iso":
			writes.Add(1)
			if r.URL.Query().Get("isoUuid") != isoID || !inserted.Load() {
				t.Error("ISO ejection was not scoped to the mounted media")
			}
			inserted.Store(false)
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected ISO request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "media", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "media", "-o", "json", "--error-format", "json"}, args...)...)
	}
	mount := []string{"instance", "attach-iso", firstVM, "--cdrom", driveID, "--iso", isoID, "--uuid-only"}
	run(mount...).diagnostic(t, 2, "invalid_arguments")
	run(append(mount, "--dry-run")...).check(t, 0)
	run(append(slices.Clone(mount), "--dry-run", "-o", "table", "--fields", "cdromUuid,requestedIsoUuid,operationStatus")...).
		checkActionTable(t, "CDROM UUID REQUESTED ISO UUID OPERATION STATUS", driveID+" "+isoID+" skipped")
	run("instance", "attach-iso", secondVM, "--cdrom", driveID, "--iso", isoID, "--yes").diagnostic(t, 5, "conflict")
	run("instance", "attach-iso", firstVM, "--cdrom", driveID, "--iso", otherISO, "--yes").diagnostic(t, 5, "conflict")
	if writes.Load() != 0 {
		t.Fatal("unconfirmed or unrelated drive request wrote to the API")
	}
	hideReadback.Store(true)
	first := run(append(mount, "--yes")...)
	first.check(t, 5)
	if !strings.Contains(first.out, `"outcome": "unknown"`) || writes.Load() != 1 || polls.Load() != 1 {
		t.Fatalf("ISO insertion readback mismatch was not reported: %+v", first)
	}
	hideReadback.Store(false)
	run(append(slices.Clone(mount), "--yes", "-o", "table", "--fields", "uuid,isoUuid,operationStatus")...).
		checkActionTable(t, "UUID ISO UUID OPERATION STATUS", driveID+" "+isoID+" skipped")
	run("instance", "detach-iso", firstVM, "--cdrom", driveID, "--iso", otherISO, "--yes").diagnostic(t, 5, "conflict")
	duplicate.Store(true)
	run("instance", "detach-iso", firstVM, "--cdrom", driveID, "--yes").diagnostic(t, 5, "conflict")
	duplicate.Store(false)
	ejected := run("instance", "detach-iso", firstVM, "--cdrom", driveID, "--iso", isoID, "--uuid-only", "--yes")
	ejected.check(t, 0)
	if inserted.Load() || writes.Load() != 2 || strings.Contains(first.out+ejected.out, "synthetic-private") {
		t.Fatalf("ISO ejection or output sanitization failed: %+v", ejected)
	}
	t.Run("PowerShell CD drive pipeline", func(t *testing.T) {
		runPowerShellIntegration(t, dir, "RealCDDrive.ps1", "-Endpoint", server.URL, "-VmId", firstVM,
			"-DriveId", driveID, "-IsoId", isoID, "-OtherVmId", secondVM)
		if inserted.Load() || writes.Load() != 4 || polls.Load() != 2 {
			t.Fatalf("unexpected PowerShell media state or submissions: inserted=%t writes=%d polls=%d", inserted.Load(), writes.Load(), polls.Load())
		}
	})
}
