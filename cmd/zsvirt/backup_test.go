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

func TestBackupChainCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		volume      = "82000000000000000000000000000001"
		rootVolume  = "82000000000000000000000000000002"
		storage     = "82000000000000000000000000000003"
		backup      = "82000000000000000000000000000004"
		groupID     = "82000000000000000000000000000005"
		rootBackup  = "82000000000000000000000000000006"
		dataBackup  = "82000000000000000000000000000007"
		newRoot     = "82000000000000000000000000000008"
		newData     = "82000000000000000000000000000009"
		offering    = "82000000000000000000000000000010"
		cluster     = "82000000000000000000000000000011"
		zone        = "82000000000000000000000000000012"
		primary     = "82000000000000000000000000000013"
		otherStore  = "82000000000000000000000000000014"
		basicL3     = "82000000000000000000000000000015"
		backingL2   = "82000000000000000000000000000016"
		restoredNIC = "82000000000000000000000000000017"
		api         = "/zstack/v1"
	)
	var backedUp, grouped, created, reverted, stopped, storageMissing, partialBackup, partialRestore atomic.Bool
	var protectChain, logicallyDeleted, hideRestoredData atomic.Bool
	var incompleteCleanup, retainedGroup, foreignBackup atomic.Bool
	var isolated, unexpectedNIC, wrongRootStorage atomic.Bool
	var basicNetwork, missingBasicNIC, foreignL2Cluster atomic.Bool
	var writes, polls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		send := func(row string) { fmt.Fprintf(w, `{"inventory":%s}`, row) }
		list := func(rows ...string) {
			fmt.Fprintf(w, `{"inventories":[%s],"total":%d}`, strings.Join(rows, ","), len(rows))
		}
		event := func(id string) {
			w.Header().Set("Location", api+"/api-jobs/"+id)
			w.WriteHeader(http.StatusAccepted)
		}
		row := func(id, source, group, kind string) string {
			copyID := storage
			if storageMissing.Load() {
				copyID = offering
			}
			vm, status := firstVM, "Ready"
			if id == dataBackup && foreignBackup.Load() {
				vm = secondVM
			}
			if id == dataBackup && retainedGroup.Load() {
				status = "Deleted"
			}
			return fmt.Sprintf(`{"uuid":%q,"volumeUuid":%q,"vmInstanceUuid":%q,"groupUuid":%q,"type":%q,"status":%q,"state":"Enabled","metadata":"synthetic-private-metadata","backupStorageRefs":[{"backupStorageUuid":%q,"status":%q,"installPath":"synthetic-private-path"}]}`, id, source, vm, group, kind, status, copyID, status)
		}
		disk := func(id, owner, kind string) string {
			placement := primary
			if wrongRootStorage.Load() {
				placement = otherStore
			}
			return fmt.Sprintf(`{"uuid":%q,"vmInstanceUuid":%q,"type":%q,"status":"Ready","primaryStorageUuid":%q}`, id, owner, kind, placement)
		}
		vm := func(id, root, name, state string) string {
			return fmt.Sprintf(`{"uuid":%q,"rootVolumeUuid":%q,"name":%q,"state":%q,"zoneUuid":%q,"clusterUuid":%q,"description":"synthetic restore"}`,
				id, root, name, state, zone, cluster)
		}
		switch r.Method + " " + r.URL.Path {
		case "GET " + api + "/backup-storage/" + storage:
			send(fmt.Sprintf(`{"uuid":%q,"type":"ImageStoreBackupStorage","status":"Connected","state":"Enabled"}`, storage))
		case "GET " + api + "/volumes/" + volume:
			send(disk(volume, firstVM, "Data"))
		case "GET " + api + "/volumes/" + rootVolume:
			send(disk(rootVolume, firstVM, "Root"))
		case "GET " + api + "/volumes/" + newRoot:
			send(disk(newRoot, secondVM, "Root"))
		case "GET " + api + "/volumes":
			switch r.URL.Query().Get("q") {
			case "vmInstanceUuid=" + firstVM:
				list(disk(volume, firstVM, "Data"), disk(rootVolume, firstVM, "Root"))
			case "vmInstanceUuid=" + secondVM:
				if hideRestoredData.Load() {
					list(disk(newRoot, secondVM, "Root"))
				} else {
					list(disk(newRoot, secondVM, "Root"), disk(newData, secondVM, "Data"))
				}
			default:
				t.Error("volume query has an unexpected owner")
				list()
			}
		case "GET " + api + "/vm-instances/" + firstVM:
			state := "Running"
			if stopped.Load() {
				state = "Stopped"
			}
			send(vm(firstVM, rootVolume, "original", state))
		case "GET " + api + "/vm-instances/" + secondVM:
			if created.Load() {
				send(vm(secondVM, newRoot, "recovered-copy", "Stopped"))
			} else {
				list()
			}
		case "GET " + api + "/volume-backups":
			if r.URL.Query().Get("q") != "groupUuid="+groupID {
				t.Error("backup group query used an unrelated UUID")
			}
			if grouped.Load() {
				list(row(rootBackup, rootVolume, groupID, "Root"), row(dataBackup, volume, groupID, "Data"))
			} else if retainedGroup.Load() {
				list(row(dataBackup, volume, groupID, "Data"))
			} else {
				list()
			}
		case "GET " + api + "/volume-backups/" + backup:
			if backedUp.Load() {
				value := row(backup, volume, "", "Data")
				if logicallyDeleted.Load() {
					value = strings.ReplaceAll(value, `"status":"Ready"`, `"status":"Deleted"`)
				}
				send(value)
			} else {
				list()
			}
		case "GET " + api + "/volume-backups/" + rootBackup:
			if grouped.Load() {
				send(row(rootBackup, rootVolume, groupID, "Root"))
			} else {
				list()
			}
		case "GET " + api + "/volume-backups/" + dataBackup:
			if grouped.Load() || retainedGroup.Load() {
				send(row(dataBackup, volume, groupID, "Data"))
			} else {
				list()
			}
		case "GET " + api + "/instance-offerings/" + offering:
			send(fmt.Sprintf(`{"uuid":%q}`, offering))
		case "GET " + api + "/clusters/" + cluster:
			send(fmt.Sprintf(`{"uuid":%q,"zoneUuid":%q,"state":"Enabled"}`, cluster, zone))
		case "GET " + api + "/primary-storage":
			switch r.URL.Query().Get("q") {
			case "uuid=" + primary:
				list(fmt.Sprintf(`{"uuid":%q,"zoneUuid":%q,"state":"Enabled","status":"Connected","attachedClusterUuids":[%q]}`, primary, zone, cluster))
			case "uuid=" + otherStore:
				list(fmt.Sprintf(`{"uuid":%q,"zoneUuid":%q,"state":"Enabled","status":"Connected","attachedClusterUuids":[]}`, otherStore, zone))
			default:
				t.Error("restore attempted an unexpected primary storage lookup")
			}
		case "GET " + api + "/vm-instances/nics":
			if basicNetwork.Load() {
				conditions := r.URL.Query()["q"]
				if !slices.Contains(conditions, "vmInstanceUuid="+secondVM) || !slices.Contains(conditions, "l3NetworkUuid="+basicL3) {
					t.Error("basic L3 NIC readback omitted the exact VM or L3")
				}
				if missingBasicNIC.Load() {
					list()
				} else {
					list(fmt.Sprintf(`{"uuid":%q,"vmInstanceUuid":%q,"l3NetworkUuid":%q}`, restoredNIC, secondVM, basicL3))
				}
				break
			}
			if r.URL.Query().Get("q") != "vmInstanceUuid="+secondVM {
				t.Error("restore checked NICs for an unexpected owner")
			}
			if unexpectedNIC.Load() {
				list(fmt.Sprintf(`{"uuid":%q,"vmInstanceUuid":%q}`, groupB, secondVM))
			} else {
				list()
			}
		case "GET " + api + "/l3-networks/port-group/" + groupB:
			send(fmt.Sprintf(`{"uuid":%q,"vSwitchUuid":%q}`, groupB, switchB))
		case "GET " + api + "/l2-networks/virtual-switch/" + switchB:
			send(fmt.Sprintf(`{"uuid":%q}`, switchB))
		case "GET " + api + "/l3-networks/" + basicL3, "GET " + api + "/l3-networks":
			network := fmt.Sprintf(`{"uuid":%q,"name":"example-basic","type":"L3BasicNetwork","l2NetworkUuid":%q,"zoneUuid":%q}`, basicL3, backingL2, zone)
			if r.URL.Path == api+"/l3-networks" {
				if r.URL.Query().Get("q") != "name=example-basic" {
					t.Error("basic L3 collection read did not use the exact name")
				}
				list(network)
			} else {
				send(network)
			}
		case "GET " + api + "/l2-networks/" + backingL2:
			attached := cluster
			if foreignL2Cluster.Load() {
				attached = otherStore
			}
			send(fmt.Sprintf(`{"uuid":%q,"type":"L2VlanNetwork","zoneUuid":%q,"attachedClusterUuids":[%q]}`, backingL2, zone, attached))
		case "POST " + api + "/volumes/" + volume + "/volume-backups":
			writes.Add(1)
			checkCreateBackupBody(t, r, "example-data", backup, storage)
			event("volume-backup")
		case "GET " + api + "/api-jobs/volume-backup":
			polls.Add(1)
			backedUp.Store(true)
			send(row(backup, volume, "", "Data"))
		case "POST " + api + "/volumes/" + rootVolume + "/vm-backups":
			writes.Add(1)
			checkCreateBackupBody(t, r, "example-group", groupID, storage)
			event("vm-backup")
		case "GET " + api + "/api-jobs/vm-backup":
			polls.Add(1)
			grouped.Store(true)
			if partialBackup.Load() {
				list(row(rootBackup, rootVolume, groupID, "Root"))
			} else {
				list(row(dataBackup, volume, groupID, "Data"), row(rootBackup, rootVolume, groupID, "Root"))
			}
		case "POST " + api + "/vm-instances/from/vm-backups/" + groupID:
			writes.Add(1)
			var request struct {
				Params struct {
					Name, ResourceUUID, BackupStorageUUID, InstanceOfferingUUID, Strategy string
					Description, ClusterUUID, PrimaryStorageUUIDForRootVolume             string
					ZoneUUID                                                              string
					L3NetworkUUIDs                                                        []string
				}
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Params.Name != "recovered-copy" ||
				request.Params.ResourceUUID != secondVM || request.Params.Strategy != "CreateStopped" ||
				request.Params.BackupStorageUUID != storage || request.Params.InstanceOfferingUUID != offering {
				t.Errorf("unexpected create-from-backup request: %+v", request)
			}
			if isolated.Load() {
				if len(request.Params.L3NetworkUUIDs) != 0 || request.Params.ClusterUUID != cluster ||
					request.Params.PrimaryStorageUUIDForRootVolume != primary || request.Params.Description != "synthetic restore" {
					t.Errorf("unexpected isolated backup restore request: %+v", request)
				}
			} else if basicNetwork.Load() {
				if !slices.Equal(request.Params.L3NetworkUUIDs, []string{basicL3}) || request.Params.ZoneUUID != zone || request.Params.ClusterUUID != cluster {
					t.Errorf("unexpected basic L3 restore network or placement: %+v", request)
				}
			} else if len(request.Params.L3NetworkUUIDs) != 1 || request.Params.L3NetworkUUIDs[0] != groupB {
				t.Errorf("unexpected backup restore network: %+v", request)
			}
			event("new-vm")
		case "GET " + api + "/api-jobs/new-vm":
			polls.Add(1)
			created.Store(true)
			send(vm(secondVM, newRoot, "recovered-copy", "Stopped"))
		case "PUT " + api + "/vm-backups/" + groupID + "/actions":
			writes.Add(1)
			var request struct {
				RevertVmFromVmBackup struct{ BackupStorageUUID, Strategy string }
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.RevertVmFromVmBackup.Strategy != "CreateStopped" ||
				request.RevertVmFromVmBackup.BackupStorageUUID != storage {
				t.Errorf("unexpected original VM restore request: %+v", request)
			}
			event("revert-vm")
		case "GET " + api + "/api-jobs/revert-vm":
			polls.Add(1)
			if partialRestore.Load() {
				fmt.Fprint(w, `{"success":false,"error":{"details":"synthetic-private-error"}}`)
			} else {
				reverted.Store(true)
				fmt.Fprint(w, `{"success":true}`)
			}
		case "DELETE " + api + "/volume-backups/" + backup:
			writes.Add(1)
			if r.URL.Query().Get("handleDependency") != "true" {
				t.Error("single backup deletion did not preserve live dependencies")
			}
			if protectChain.Load() {
				logicallyDeleted.Store(true)
			} else {
				backedUp.Store(false)
			}
			w.WriteHeader(http.StatusNoContent)
		case "DELETE " + api + "/vm-backups/" + groupID:
			writes.Add(1)
			query := r.URL.Query()
			if query.Get("handleDependency") != "true" || query.Get("deleteMode") != "Permissive" || len(query["backupStorageUuids"]) != 0 {
				t.Error("VM backup deletion did not target the complete group with live dependency protection")
			}
			event("delete-vm-backup")
		case "GET " + api + "/api-jobs/delete-vm-backup":
			polls.Add(1)
			if !incompleteCleanup.Load() {
				grouped.Store(false)
			}
			fmt.Fprint(w, `{"success":true}`)
		default:
			t.Errorf("unexpected backup request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "backups", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "backups", "-o", "json", "--error-format", "json"}, args...)...)
	}
	makeVolume := []string{"volume", "backup", volume, "--name", "example-data", "--resource-uuid", backup, "--backup-storage", storage, "--mode", "full"}
	makeGroup := []string{"instance", "backup", firstVM, "--name", "example-group", "--resource-uuid", groupID, "--backup-storage", storage, "--mode", "full"}
	run(makeVolume...).diagnostic(t, 2, "invalid_arguments")
	run(append(makeVolume, "--dry-run")...).check(t, 0)
	run(append(makeGroup, "--dry-run")...).check(t, 0)
	run(append(slices.Clone(makeGroup), "--yes", "-o", "table", "--fields", "unknown")...).
		diagnostic(t, 2, "invalid_arguments")
	run(append(slices.Clone(makeGroup), "--dry-run", "-o", "table", "--fields", "groupUuid,vmUuid,operationStatus")...).
		checkActionTable(t, "GROUP UUID VM UUID OPERATION STATUS", groupID+" "+firstVM+" skipped")
	if writes.Load() != 0 {
		t.Fatal("backup preview sent a mutation")
	}
	run(append(makeVolume, "--yes")...).check(t, 0)
	run(append(makeVolume, "--yes")...).diagnostic(t, 5, "conflict")
	partialBackup.Store(true)
	incomplete := run(append(makeGroup, "--yes")...)
	incomplete.check(t, 8)
	if !strings.Contains(incomplete.out, `"outcome": "unknown"`) || !strings.Contains(incomplete.out, groupID) {
		t.Fatalf("incomplete VM backup did not identify the group: %+v", incomplete)
	}
	run(append(makeGroup, "--yes")...).diagnostic(t, 5, "conflict")
	partialBackup.Store(false)
	grouped.Store(false)
	done := run(append(slices.Clone(makeGroup), "--yes", "-o", "table", "--fields", "groupUuid,uuid,volumeUuid,operationStatus")...)
	done.checkActionTable(t, "GROUP UUID UUID VOLUME UUID OPERATION STATUS",
		groupID+" "+rootBackup+" "+rootVolume+" succeeded", groupID+" "+dataBackup+" "+volume+" succeeded")
	if !strings.Contains(done.out, rootBackup) || !strings.Contains(done.out, dataBackup) || strings.Contains(done.out, "synthetic-private") {
		t.Fatalf("unexpected backup result: %+v", done)
	}
	copyVM := []string{"instance", "create-from-backup", groupID, "--name", "recovered-copy", "--resource-uuid", secondVM,
		"--backup-storage", storage, "--instance-offering", offering, "--port-group", groupB, "--strategy", "CreateStopped"}
	storageMissing.Store(true)
	run(append(copyVM, "--yes")...).diagnostic(t, 5, "conflict")
	storageMissing.Store(false)
	hideRestoredData.Store(true)
	copyIncomplete := run(append(copyVM, "--yes")...)
	copyIncomplete.check(t, 5)
	if !strings.Contains(copyIncomplete.out, `"outcome": "unknown"`) || !strings.Contains(copyIncomplete.out, secondVM) {
		t.Fatalf("missing restored volume was not classified safely: %+v", copyIncomplete)
	}
	run(append(copyVM, "--yes")...).diagnostic(t, 5, "conflict")
	hideRestoredData.Store(false)
	created.Store(false)
	run(append(slices.Clone(copyVM), "--yes", "-o", "table", "--fields", "uuid,groupUuid,rootVolumeUuid,operationStatus")...).
		checkActionTable(t, "UUID GROUP UUID ROOT VOLUME UUID OPERATION STATUS", secondVM+" "+groupID+" "+newRoot+" succeeded")
	run(append(copyVM, "--yes")...).diagnostic(t, 5, "conflict")
	revert := []string{"instance", "revert-backup", groupID, "--backup-storage", storage, "--instance"}
	run(append(revert, secondVM, "--yes")...).diagnostic(t, 5, "conflict")
	run(append(revert, firstVM, "--yes")...).diagnostic(t, 5, "conflict")
	stopped.Store(true)
	partialRestore.Store(true)
	failed := run(append(revert, firstVM, "--yes")...)
	failed.check(t, 8)
	if !strings.Contains(failed.out, `"outcome": "unknown"`) || strings.Contains(failed.err, "synthetic-private") {
		t.Fatalf("partial restore was not classified safely: %+v", failed)
	}
	partialRestore.Store(false)
	run(append(revert, firstVM, "--yes")...).check(t, 0)
	run("delete", "volume-backup", backup, "--volume", rootVolume, "--yes").diagnostic(t, 5, "conflict")
	protectChain.Store(true)
	deferred := run("delete", "volume-backup", backup, "--volume", volume, "--yes")
	deferred.check(t, 0)
	if !strings.Contains(deferred.out, `"retained": true`) || !strings.Contains(deferred.out, `"status": "Deleted"`) {
		t.Fatalf("logically deleted backup was not reported as retained: %+v", deferred)
	}
	protectChain.Store(false)
	run("delete", "volume-backup", backup, "--volume", volume, "--yes").check(t, 0)
	if !grouped.Load() || !created.Load() || !reverted.Load() || backedUp.Load() || writes.Load() != 9 || polls.Load() != 7 {
		t.Fatalf("unexpected backup write or verification state: writes=%d polls=%d", writes.Load(), polls.Load())
	}
	del := []string{"delete", "vm-backup", groupID}
	run(del...).diagnostic(t, 2, "invalid_arguments")
	run(append(del, "--instance", secondVM, "--yes")...).diagnostic(t, 5, "conflict")
	foreignBackup.Store(true)
	run(append(del, "--yes")...).diagnostic(t, 5, "conflict")
	foreignBackup.Store(false)
	preview := run(append(del, "--dry-run")...)
	preview.check(t, 0)
	if !strings.Contains(preview.out, rootBackup) || !strings.Contains(preview.out, dataBackup) || strings.Contains(preview.out, "synthetic-private") || writes.Load() != 9 {
		t.Fatalf("VM backup cleanup preview was unsafe: %+v", preview)
	}
	incompleteCleanup.Store(true)
	uncertain := run(append(del, "--yes")...)
	uncertain.check(t, 5)
	if !strings.Contains(uncertain.out, `"outcome": "unknown"`) || !strings.Contains(uncertain.out, dataBackup) {
		t.Fatalf("active backup members were not reported safely: %+v", uncertain)
	}
	incompleteCleanup.Store(false)
	retainedGroup.Store(true)
	retained := run(append(del, "--instance", firstVM, "--yes")...)
	retained.check(t, 0)
	if !strings.Contains(retained.out, `"retained": true`) || !strings.Contains(retained.out, dataBackup) || strings.Contains(retained.out, rootBackup) {
		t.Fatalf("VM backup cleanup did not report the retained member: %+v", retained)
	}
	run(append(del, "--yes")...).diagnostic(t, 5, "conflict")
	retainedGroup.Store(false)
	grouped.Store(true)
	run(append(del, "--yes")...).check(t, 0)
	run(append(del, "--yes")...).diagnostic(t, 4, "not_found")
	if grouped.Load() || !created.Load() || !reverted.Load() || writes.Load() != 12 || polls.Load() != 10 {
		t.Fatalf("unexpected final backup state: writes=%d polls=%d", writes.Load(), polls.Load())
	}

	t.Run("restore without NICs", func(t *testing.T) {
		grouped.Store(true)
		created.Store(false)
		isolated.Store(true)
		args := []string{"instance", "create-from-backup", groupID, "--name", "recovered-copy", "--resource-uuid", secondVM,
			"--backup-storage", storage, "--instance-offering", offering, "--strategy", "CreateStopped",
			"--no-network", "--cluster", cluster, "--description", "synthetic restore"}
		run(append(args, "--yes")...).diagnostic(t, 2, "invalid_arguments")
		run(append(args, "--primary-storage", primary, "--l3-network", groupB, "--yes")...).diagnostic(t, 2, "invalid_arguments")
		run(append(args, "--primary-storage", otherStore, "--yes")...).diagnostic(t, 5, "conflict")
		args = append(args, "--primary-storage", primary)
		plan := run(append(args, "--dry-run")...)
		plan.check(t, 0)
		if !strings.Contains(plan.out, `"noNetwork": true`) || !strings.Contains(plan.out, primary) || writes.Load() != 12 {
			t.Fatalf("isolation or placement missing from read-only preview: %+v", plan)
		}
		for _, mismatch := range []*atomic.Bool{&unexpectedNIC, &wrongRootStorage} {
			mismatch.Store(true)
			pending := run(append(args, "--yes")...)
			pending.check(t, 5)
			if !strings.Contains(pending.out, `"outcome": "unknown"`) {
				t.Fatalf("incorrect restore readback was treated as definitive: %+v", pending)
			}
			mismatch.Store(false)
			created.Store(false)
		}
		run(append(args, "--yes")...).check(t, 0)
		run(append(args, "--yes")...).diagnostic(t, 5, "conflict")
		if writes.Load() != 15 || polls.Load() != 13 {
			t.Fatalf("unexpected isolated restore receipts: writes=%d polls=%d", writes.Load(), polls.Load())
		}
	})

	t.Run("restore with a basic L3", func(t *testing.T) {
		isolated.Store(false)
		created.Store(false)
		basicNetwork.Store(true)
		args := []string{"instance", "create-from-backup", groupID, "--name", "recovered-copy", "--resource-uuid", secondVM,
			"--backup-storage", storage, "--instance-offering", offering, "--strategy", "CreateStopped", "--cluster", cluster}
		preview := run(append(slices.Clone(args), "--l3-network", "example-basic", "--dry-run")...)
		preview.check(t, 0)
		if !strings.Contains(preview.out, basicL3) || !strings.Contains(preview.out, zone) || writes.Load() != 15 {
			t.Fatalf("basic L3 preview did not show the exact network and Zone: %+v", preview)
		}
		run(append(slices.Clone(args), "--l3-network", "example-basic,"+basicL3, "--yes")...).diagnostic(t, 2, "invalid_arguments")
		args = append(args, "--l3-network", basicL3)
		foreignL2Cluster.Store(true)
		run(append(slices.Clone(args), "--yes")...).diagnostic(t, 5, "conflict")
		foreignL2Cluster.Store(false)
		missingBasicNIC.Store(true)
		unknown := run(append(slices.Clone(args), "--yes")...)
		unknown.check(t, 5)
		if !strings.Contains(unknown.out, `"outcome": "unknown"`) || !strings.Contains(unknown.out, secondVM) || writes.Load() != 16 {
			t.Fatalf("missing basic L3 NIC was not classified as unknown: %+v", unknown)
		}
		missingBasicNIC.Store(false)
		created.Store(false)
		run(append(args, "--yes")...).check(t, 0)
		if writes.Load() != 17 || polls.Load() != 15 {
			t.Fatalf("unexpected basic L3 restore receipts: writes=%d polls=%d", writes.Load(), polls.Load())
		}
	})
}

func checkCreateBackupBody(t *testing.T, r *http.Request, name, uuid, storage string) {
	t.Helper()
	var request struct {
		Params struct{ Name, ResourceUUID, BackupStorageUUID, Mode string }
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Params.Name != name ||
		request.Params.ResourceUUID != uuid || request.Params.BackupStorageUUID != storage || request.Params.Mode != "full" {
		t.Errorf("unexpected backup create request: %+v", request)
	}
}
