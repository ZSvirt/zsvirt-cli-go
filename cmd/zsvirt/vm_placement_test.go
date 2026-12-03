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

func TestVMPlacementCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		api         = "/zstack/v1/"
		vm          = "87000000000000000000000000000001"
		clone       = "87000000000000000000000000000002"
		hostA       = "87000000000000000000000000000003"
		hostB       = "87000000000000000000000000000004"
		unavailable = "87000000000000000000000000000005"
		storeA      = "87000000000000000000000000000006"
		storeB      = "87000000000000000000000000000007"
		root        = "87000000000000000000000000000008"
		data        = "87000000000000000000000000000009"
		cloneRoot   = "87000000000000000000000000000010"
		cloneData   = "87000000000000000000000000000011"
		snapshot    = "87000000000000000000000000000012"
		cdrom       = "87000000000000000000000000000013"
		iso         = "87000000000000000000000000000014"
	)
	type row map[string]any
	sourceHost, rootStore, dataStore, snapStore := hostA, storeA, storeA, storeA
	sourceState, storeType, storageHost := "Running", "Ceph", hostA
	destinationState := "Enabled"
	var disableAfterCandidateCheck, detachAfterCandidateCheck, removeSnapshotAfterCandidateCheck bool
	sourceStoreType, sourcePlatform, mountedISO := "Ceph", "Linux", ""
	attachedData := true
	snapshotPresent := true
	var cloneName, cloneState, pending string
	var cloneFull, withData, withSnapshots bool
	var partial bool
	var writes, polls int
	var lock sync.Mutex
	source := func() row {
		return row{"uuid": vm, "name": "example-source", "hostUuid": sourceHost, "type": "UserVm", "state": sourceState, "rootVolumeUuid": root, "platform": sourcePlatform}
	}
	cloned := func() row {
		return row{"uuid": clone, "name": cloneName, "type": "UserVm", "state": cloneState, "rootVolumeUuid": cloneRoot}
	}
	volume := func(id, owner, kind, store string, size int64) row {
		return row{"uuid": id, "type": kind, "vmInstanceUuid": owner, "primaryStorageUuid": store, "size": size, "status": "Ready"}
	}
	snap := func() row {
		return row{"uuid": snapshot, "volumeUuid": root, "primaryStorageUuid": snapStore}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lock.Lock()
		defer lock.Unlock()
		w.Header().Set("Content-Type", "application/json")
		send := func(value any) { _ = json.NewEncoder(w).Encode(value) }
		list := func(rows ...row) {
			if rows == nil {
				rows = []row{}
			}
			send(row{"inventories": rows, "total": len(rows)})
		}
		detail := func(value row) { send(row{"inventory": value}) }
		filter := r.URL.Query()["q"]
		switch r.Method + " " + r.URL.Path {
		case "GET " + api + "vm-instances":
			switch {
			case slices.Contains(filter, "uuid="+vm):
				list(source())
			case slices.Contains(filter, "uuid="+clone) && cloneName != "":
				list(cloned())
			case len(filter) == 0:
				list()
			case cloneName != "" && slices.Contains(filter, "name="+cloneName):
				list(cloned())
			default:
				list()
			}
		case "GET " + api + "vm-instances/" + vm:
			detail(source())
		case "GET " + api + "vm-instances/" + clone:
			detail(cloned())
		case "GET " + api + "hosts/" + hostA:
			detail(row{"uuid": hostA, "state": "Enabled", "status": "Connected"})
		case "GET " + api + "hosts/" + hostB:
			detail(row{"uuid": hostB, "state": "Enabled", "status": "Connected"})
		case "GET " + api + "hosts/" + unavailable:
			detail(row{"uuid": unavailable, "state": "Enabled", "status": "Connected"})
		case "GET " + api + "primary-storage":
			switch {
			case slices.Equal(filter, []string{"uuid=" + storeA}):
				list(row{"uuid": storeA, "type": sourceStoreType, "state": "Enabled", "status": "Connected"})
			case slices.Equal(filter, []string{"uuid=" + storeB}):
				list(row{"uuid": storeB, "type": storeType, "state": destinationState, "status": "Connected"})
			default:
				t.Error("primary storage lookup omitted its exact UUID")
				list()
			}
		case "GET " + api + "primary-storage/local-storage/resource-refs":
			if !slices.Contains(filter, "resourceUuid="+root) {
				t.Error("local storage binding omitted the exact volume UUID")
			}
			list(row{"resourceUuid": root, "primaryStorageUuid": rootStore, "hostUuid": storageHost})
		case "GET " + api + "vm-instances/" + vm + "/migration-target-hosts":
			list(row{"uuid": hostB})
		case "GET " + api + "vm-instances/" + vm + "/storage-migration-candidates":
			if r.URL.Query().Get("withDataVolumes") == "" || r.URL.Query().Get("migrateStorageOnly") == "" {
				t.Error("storage candidate lookup missing migration options")
			}
			list(row{"uuid": storeB})
			if disableAfterCandidateCheck {
				destinationState, disableAfterCandidateCheck = "Disabled", false
			}
			if detachAfterCandidateCheck {
				attachedData, detachAfterCandidateCheck = false, false
			}
			if removeSnapshotAfterCandidateCheck {
				snapshotPresent, removeSnapshotAfterCandidateCheck = false, false
			}
		case "GET " + api + "primary-storage/hosts/" + vm + "/migration-candidates":
			if r.URL.Query().Get("dstPrimaryStorageUuid") != storeB {
				t.Error("storage host candidates omitted the destination storage")
			}
			list(row{"uuid": hostB})
		case "GET " + api + "volumes/" + root:
			detail(volume(root, vm, "Root", rootStore, 8<<30))
		case "GET " + api + "volumes":
			switch {
			case slices.Contains(filter, "vmInstanceUuid="+vm):
				disks := []row{volume(root, vm, "Root", rootStore, 8<<30)}
				if attachedData {
					disks = append(disks, volume(data, vm, "Data", dataStore, 4<<30))
				}
				list(disks...)
			case slices.Contains(filter, "vmInstanceUuid="+clone):
				disks := []row{volume(cloneRoot, clone, "Root", storeA, 8<<30)}
				if cloneFull && !partial {
					disks = append(disks, volume(cloneData, clone, "Data", storeA, 4<<30))
				}
				list(disks...)
			default:
				t.Error("volume query missing exact VM ownership")
				list()
			}
		case "GET " + api + "vm-instances/cdroms":
			if !slices.Equal(filter, []string{"vmInstanceUuid=" + vm}) {
				t.Error("CD-ROM lookup omitted the exact VM UUID")
			}
			list(row{"uuid": cdrom, "vmInstanceUuid": vm, "isoUuid": mountedISO})
		case "GET " + api + "volume-snapshots":
			if slices.Contains(filter, "volumeUuid="+root) {
				if snapshotPresent {
					list(snap())
				} else {
					list()
				}
			} else if slices.Contains(filter, "volumeUuid="+data) {
				list()
			} else {
				t.Error("snapshot query missing exact volume ownership")
				list()
			}
		case "GET " + api + "volume-snapshots/" + snapshot:
			detail(snap())
		case "PUT " + api + "vm-instances/" + vm + "/actions":
			var request map[string]struct {
				Names                                                  []string
				Full, WithDataVolumes, WithSnapshots                   *bool
				Strategy, HostUuid, DstHostUuid, DstPrimaryStorageUuid string
			}
			if json.NewDecoder(r.Body).Decode(&request) != nil || len(request) != 1 {
				t.Error("placement request omitted a single action")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			writes++
			for key, value := range request {
				pending = key
				switch key {
				case "cloneVmInstance":
					if len(value.Names) != 1 || value.Full == nil || value.Strategy != "CreateStopped" {
						t.Error("invalid clone request")
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					cloneName, cloneState, cloneFull = value.Names[0], "Stopped", *value.Full
				case "migrateVm":
					if value.HostUuid != hostB {
						t.Error("host migration target was not pinned")
					}
				case "primaryStorageMigrateVm":
					if value.DstPrimaryStorageUuid != storeB || value.WithDataVolumes == nil || value.WithSnapshots == nil ||
						value.DstHostUuid != "" && value.DstHostUuid != hostB {
						t.Error("invalid storage migration request")
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					withData, withSnapshots = *value.WithDataVolumes, *value.WithSnapshots
				default:
					t.Errorf("unexpected placement action %s", key)
				}
			}
			w.Header().Set("Location", "/zstack/v1/api-jobs/example-placement")
			w.WriteHeader(http.StatusAccepted)
		case "GET " + api + "api-jobs/example-placement":
			polls++
			switch pending {
			case "cloneVmInstance":
				send(row{"result": row{"numberOfClonedVm": 1, "inventories": []row{{"inventory": cloned()}}}})
			case "migrateVm":
				if !partial {
					sourceHost = hostB
				}
				detail(source())
			case "primaryStorageMigrateVm":
				rootStore = storeB
				if withData {
					dataStore = storeB
				}
				if withSnapshots && !partial {
					snapStore = storeB
				}
				if sourceState == "Stopped" && !partial {
					storageHost = hostB
				}
				detail(source())
			default:
				t.Error("job polled without a placement request")
			}
			pending = ""
		default:
			t.Errorf("unexpected route %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "placement", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "placement", "--error-format", "json", "-o", "json", "instance"}, args...)...)
	}
	unknown := func(value result) {
		t.Helper()
		value.check(t, 5)
		if !strings.Contains(value.out, `"outcome": "unknown"`) || !strings.Contains(value.err, `"phase":"resource"`) {
			t.Fatalf("expected unknown readback result, got %+v", value)
		}
	}
	run("migrate", vm, "--host", unavailable, "--yes").diagnostic(t, 5, "conflict")
	run("migrate", vm, "--host", hostB).diagnostic(t, 2, "invalid_arguments")
	run("migrate", vm, "--host", hostB, "--uuid-only", "--dry-run", "-o", "table", "--fields", "sourceUuid,destinationHostUuid,operationStatus").
		checkActionTable(t, "SOURCE UUID DESTINATION HOST UUID OPERATION STATUS", vm+" "+hostB+" skipped")
	lock.Lock()
	if writes != 0 {
		t.Error("preflight and preview wrote to the API")
	}
	partial = true
	lock.Unlock()
	unknown(run("migrate", vm, "--host", hostB, "--yes"))
	lock.Lock()
	partial = false
	lock.Unlock()
	run("migrate", vm, "--host", hostB, "--yes", "-o", "table", "--fields", "uuid,hostUuid,operationStatus").
		checkActionTable(t, "UUID HOST UUID OPERATION STATUS", vm+" "+hostB+" succeeded")
	run("migrate", vm, "--host", hostB, "--yes").check(t, 0)
	run("clone", vm, "--name", "example-clone", "--strategy", "CreateStopped", "--full", "--dry-run").check(t, 0)
	lock.Lock()
	partial = true
	lock.Unlock()
	unknown(run("clone", vm, "--name", "example-clone", "--strategy", "CreateStopped", "--full", "--yes"))
	run("clone", vm, "--name", "example-clone", "--strategy", "CreateStopped", "--full", "--yes").diagnostic(t, 5, "conflict")
	lock.Lock()
	partial = false
	lock.Unlock()
	run("clone", vm, "--name", "example-other-clone", "--strategy", "CreateStopped", "--yes").check(t, 0)
	run("migrate-storage", vm, "--primary-storage", storeB, "--without-snapshots", "--yes").diagnostic(t, 2, "invalid_arguments")
	run("migrate-storage", vm, "--primary-storage", storeB, "--host", hostB, "--dry-run").check(t, 0)
	t.Run("rechecks storage migration before submitting", func(t *testing.T) {
		lock.Lock()
		disableAfterCandidateCheck = true
		before := writes
		lock.Unlock()
		disabled := run("migrate-storage", vm, "--primary-storage", storeB, "--yes")
		lock.Lock()
		destinationState = "Enabled"
		writesAfterDisabled := writes
		detachAfterCandidateCheck = true
		lock.Unlock()
		disabled.diagnostic(t, 5, "conflict")
		changed := run("migrate-storage", vm, "--primary-storage", storeB, "--yes")
		lock.Lock()
		attachedData = true
		writesAfterChanged := writes
		removeSnapshotAfterCandidateCheck = true
		lock.Unlock()
		changed.diagnostic(t, 5, "conflict")
		missingSnapshot := run("migrate-storage", vm, "--primary-storage", storeB, "--yes")
		lock.Lock()
		snapshotPresent = true
		writesAfterSnapshotChange := writes
		lock.Unlock()
		missingSnapshot.diagnostic(t, 5, "conflict")
		if writesAfterDisabled != before || writesAfterChanged != before || writesAfterSnapshotChange != before {
			t.Fatal("storage migration submitted with changed eligibility or migration scope")
		}
	})
	lock.Lock()
	partial = true
	lock.Unlock()
	unknown(run("migrate-storage", vm, "--primary-storage", storeB, "--with-data-volumes=false", "--yes"))
	run("migrate-storage", vm, "--primary-storage", storeB, "--with-data-volumes=false", "--yes").diagnostic(t, 5, "conflict")
	lock.Lock()
	partial = false
	rootStore = storeA
	lock.Unlock()
	run("migrate-storage", vm, "--primary-storage", storeB, "--with-data-volumes=false", "--yes").check(t, 0)
	lock.Lock()
	if writes != 6 || polls != 6 || sourceHost != hostB || rootStore != storeB || dataStore != storeA || snapStore != storeB {
		t.Errorf("migration or clone submitted an unexpected change: writes %d, polls %d", writes, polls)
	}
	sourceHost, rootStore, dataStore, snapStore = hostA, storeA, storeA, storeA
	lock.Unlock()
	t.Run("PowerShell placement pipeline", func(t *testing.T) {
		runPowerShellIntegration(t, dir, "RealPlacement.ps1", "-Endpoint", server.URL, "-VMId", vm,
			"-CloneId", clone, "-HostId", hostB, "-StorageId", storeB)
		lock.Lock()
		defer lock.Unlock()
		if writes != 9 || polls != 9 || sourceHost != hostB || rootStore != storeB || dataStore != storeB || snapStore != storeB {
			t.Errorf("unexpected PowerShell placement: writes %d, polls %d, host %q", writes, polls, sourceHost)
		}
	})
	t.Run("stopped VM local storage binding", func(t *testing.T) {
		lock.Lock()
		before := writes
		sourceState, storeType, sourceHost, rootStore, storageHost = "Stopped", "LocalStorage", "", storeA, hostA
		partial = true
		lock.Unlock()
		migrate := func() result {
			return run("migrate-storage", vm, "--primary-storage", storeB, "--host", hostB,
				"--with-data-volumes=false", "--with-snapshots=false", "--yes")
		}
		unknown(migrate())
		lock.Lock()
		partial = false
		rootStore = storeA
		lock.Unlock()
		migrate().check(t, 0)
		lock.Lock()
		defer lock.Unlock()
		if writes != before+2 || storageHost != hostB || sourceHost != "" || withSnapshots {
			t.Error("stopped VM placement did not verify the explicit disk binding")
		}
	})
	t.Run("LocalStorage host migration", func(t *testing.T) {
		for _, scenario := range []struct {
			name, platform, iso, diagnostic string
			data                            bool
		}{
			{name: "attached data disk", platform: "Linux", data: true, diagnostic: "data volumes"},
			{name: "non-Linux guest", platform: "Windows", diagnostic: "Linux guest"},
			{name: "mounted ISO", platform: "Linux", iso: iso, diagnostic: "mounted ISO"},
		} {
			t.Run(scenario.name, func(t *testing.T) {
				lock.Lock()
				beforeWrites, beforePolls := writes, polls
				sourceState, sourceHost, rootStore, sourceStoreType = "Running", hostA, storeA, "LocalStorage"
				sourcePlatform, attachedData, mountedISO = scenario.platform, scenario.data, scenario.iso
				lock.Unlock()
				for _, confirm := range []string{"--dry-run", "--yes"} {
					value := run("migrate", vm, "--host", hostB, "--uuid-only", confirm)
					value.diagnostic(t, 5, "conflict")
					if !strings.Contains(value.err, scenario.diagnostic) {
						t.Errorf("%s did not explain the migration restriction: %s", confirm, value.err)
					}
				}
				lock.Lock()
				defer lock.Unlock()
				if writes != beforeWrites || polls != beforePolls || sourceHost != hostA {
					t.Error("unsupported LocalStorage migration submitted a change")
				}
			})
		}
		lock.Lock()
		beforeWrites, beforePolls := writes, polls
		sourcePlatform, attachedData, mountedISO = "Linux", false, ""
		lock.Unlock()
		run("migrate", vm, "--host", hostB, "--uuid-only", "--dry-run").check(t, 0)
		run("migrate", vm, "--host", hostB, "--uuid-only", "--yes").check(t, 0)
		run("migrate", vm, "--host", hostB, "--uuid-only", "--yes").check(t, 0)
		lock.Lock()
		defer lock.Unlock()
		if writes != beforeWrites+1 || polls != beforePolls+1 || sourceHost != hostB {
			t.Error("supported LocalStorage migration did not submit exactly one change")
		}
	})
}
