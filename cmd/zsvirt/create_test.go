package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

func TestVMCreateCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const image = "80000000000000000000000000000001"
	const offering = "80000000000000000000000000000002"
	const orphan = "80000000000000000000000000000003"
	const cluster = "80000000000000000000000000000004"
	const storage = "80000000000000000000000000000005"
	const zone = "80000000000000000000000000000006"
	const root = "80000000000000000000000000000007"
	const staleGroup = "80000000000000000000000000000008"
	const template = "80000000000000000000000000000009"
	const dataDisk = "8000000000000000000000000000000a"
	const vmRoute = "/zstack/v1/vm-instances"
	var writes, polls, deletes, expunges, restores, updates atomic.Int32
	var isolated, explicitSizing, automaticID atomic.Bool
	var withTemplate atomic.Bool
	var incorrectName atomic.Bool
	var removalFault, faultyRemovals atomic.Int32
	var removalDelay, pendingRemovalReads, observedRemovalReads atomic.Int32
	var guardedAttempts atomic.Int32
	var preserveDestroyedOnRecover, replaceRootOnRecover atomic.Bool
	var replaceRootAfterSelection atomic.Bool
	var removedState atomic.Value
	removedState.Store("")
	var stateAfterLookup, rootVolume atomic.Value
	stateAfterLookup.Store("")
	rootVolume.Store(root)
	var cpu, memory atomic.Int64
	var vmID, state, name, description atomic.Value
	vmID.Store(thirdVM)
	state.Store("")
	name.Store("")
	description.Store("")
	observeRemoval := func(final string) {
		if delay := removalDelay.Load(); delay > 0 {
			removedState.Store(final)
			pendingRemovalReads.Store(delay)
			return
		}
		state.Store(final)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		currentID := vmID.Load().(string)
		switch {
		case r.Method == http.MethodGet && (r.URL.Path == vmRoute+"/"+currentID || r.URL.Path == vmRoute ||
			automaticID.Load() && state.Load() == "" && strings.HasPrefix(r.URL.Path, vmRoute+"/")):
			if r.URL.Path == vmRoute+"/"+currentID && pendingRemovalReads.Load() > 0 {
				observedRemovalReads.Add(1)
				if pendingRemovalReads.Add(-1) == 0 {
					state.Store(removedState.Load().(string))
				}
			}
			if current := state.Load().(string); current != "" {
				fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"name":%q,"description":%q,"state":%q,"cpuNum":%d,"memorySize":%d,"zoneUuid":%q,"clusterUuid":%q,"rootVolumeUuid":%q}],"total":1}`,
					currentID, name.Load(), description.Load(), current, cpu.Load(), memory.Load(), zone, cluster, rootVolume.Load())
				if next := stateAfterLookup.Swap("").(string); next != "" {
					state.Store(next)
				}
				if r.URL.Path == vmRoute && slices.Contains(r.URL.Query()["q"], "uuid="+currentID) && replaceRootAfterSelection.Swap(false) {
					rootVolume.Store(dataDisk)
				}
			} else {
				fmt.Fprint(w, `{"inventories":[],"total":0}`)
			}
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/images/"+image:
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q}]}`, image)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/images/"+template:
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"mediaType":"DataVolumeTemplate","size":1073741824,"state":"Enabled","status":"Ready","backupStorageRefs":[{"imageUuid":%q,"backupStorageUuid":%q,"status":"Ready"}]}}`, template, template, storage)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/images":
			id := image
			if r.URL.Query().Get("q") == "uuid="+template {
				id = template
			}
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"name":"image"}],"total":1}`, id)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/instance-offerings/"+offering:
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q}]}`, offering)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/instance-offerings":
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"name":"offering","cpuNum":2,"memorySize":1073741824}],"total":1}`, offering)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/volumes/"+root:
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"vmInstanceUuid":%q,"type":"Root","primaryStorageUuid":%q}}`, root, currentID, storage)
		case withTemplate.Load() && r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/volumes":
			if r.URL.Query().Get("q") != "vmInstanceUuid="+currentID {
				t.Error("template data disk query omitted the owning VM")
			}
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"type":"Root","size":2147483648,"status":"Ready","primaryStorageUuid":%q,"vmInstanceUuid":%q},{"uuid":%q,"type":"Data","size":1073741824,"status":"Ready","primaryStorageUuid":%q,"vmInstanceUuid":%q,"rootImageUuid":%q}],"total":2}`,
				root, storage, currentID, dataDisk, storage, currentID, template)
		case isolated.Load() && r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/clusters/"+cluster:
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"zoneUuid":%q,"state":"Enabled"}]}`, cluster, zone)
		case isolated.Load() && r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/primary-storage":
			if r.URL.Query().Get("q") != "uuid="+storage {
				t.Error("isolated PowerShell create did not select the exact primary storage")
			}
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"zoneUuid":%q,"state":"Enabled","status":"Connected","attachedClusterUuids":[%q]}],"total":1}`,
				storage, zone, cluster)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/l3-networks/port-group/"+orphan:
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q}]}`, orphan)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/l3-networks/port-group/"+groupB:
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"vSwitchUuid":%q}]}`, groupB, switchB)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/l3-networks/"+groupB:
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"type":"portGroup"}]}`, groupB)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/l3-networks/port-group":
			if r.URL.Query().Get("q") == "uuid="+staleGroup {
				fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"type":"portGroup","l2NetworkUuid":%q,"zoneUuid":%q,"vSwitchUuid":%q}],"total":1}`,
					staleGroup, l2B, zone, switchB)
			} else {
				fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"name":"group","type":"portGroup","l2NetworkUuid":%q,"zoneUuid":%q,"vSwitchUuid":%q}],"total":1}`,
					groupB, l2A, zone, switchB)
			}
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/l3-networks":
			var selected, kind string
			switch r.URL.Query().Get("q") {
			case "uuid=" + groupB:
				selected, kind = groupB, "portGroup"
			case "uuid=" + staleGroup:
				selected, kind = staleGroup, "portGroup"
			case "uuid=" + orphan:
				selected, kind = orphan, "L3VpcNetwork"
			default:
				t.Error("PowerShell queried an unexpected deployment network")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"name":"network","type":%q,"l2NetworkUuid":%q,"zoneUuid":%q}],"total":1}`,
				selected, kind, l2A, zone)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/l2-networks/virtual-switch/"+switchB:
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q}]}`, switchB)
		case r.Method == http.MethodPost && r.URL.Path == vmRoute:
			writes.Add(1)
			type diskSource struct {
				Boot                           bool
				Size                           int64
				TemplateUUID, DiskOfferingUUID string
			}
			var request struct {
				Params struct {
					Name, ResourceUUID, ImageUUID, InstanceOfferingUUID, Strategy string
					ClusterUUID, PrimaryStorageUUIDForRootVolume                  string
					L3NetworkUUIDs                                                []string
					CPUNum, MemorySize                                            int64
					DiskAOs                                                       []diskSource
				}
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil ||
				request.Params.Name != "synthetic-new" ||
				request.Params.ImageUUID != image ||
				request.Params.Strategy != "CreateStopped" {
				t.Errorf("unexpected VM create request: %+v", request)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			p := request.Params
			if withTemplate.Load() && !slices.Equal(p.DiskAOs, []diskSource{{Boot: true}, {TemplateUUID: template}}) {
				t.Errorf("unexpected PowerShell template-disk request: %+v", p.DiskAOs)
			}
			if automaticID.Load() {
				id, err := hex.DecodeString(p.ResourceUUID)
				if err != nil || len(id) != 16 || p.ResourceUUID == thirdVM {
					t.Errorf("invalid generated VM resource UUID: %q", p.ResourceUUID)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
			} else if p.ResourceUUID != thirdVM {
				t.Errorf("supplied VM resource UUID was not retained: %q", p.ResourceUUID)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			vmID.Store(p.ResourceUUID)
			if explicitSizing.Load() {
				if p.InstanceOfferingUUID != "" || p.CPUNum != 2 || p.MemorySize != 1610612736 {
					t.Errorf("unexpected explicit PowerShell create sizing: %+v", p)
				}
			} else if p.InstanceOfferingUUID != offering {
				t.Errorf("create did not retain the selected offering: %+v", p)
			}
			cpu.Store(p.CPUNum)
			memory.Store(p.MemorySize)
			if isolated.Load() {
				if len(p.L3NetworkUUIDs) != 0 || p.ClusterUUID != cluster || p.PrimaryStorageUUIDForRootVolume != storage {
					t.Errorf("unexpected isolated VM placement: %+v", p)
				}
			} else if !slices.Equal(p.L3NetworkUUIDs, []string{groupB}) ||
				p.ClusterUUID != "" || p.PrimaryStorageUUIDForRootVolume != "" {
				t.Errorf("unexpected port-group VM placement: %+v", p)
			}
			w.Header().Set("Location", "/zstack/v1/api-jobs/synthetic-create")
			w.WriteHeader(http.StatusAccepted)
			if incorrectName.Load() {
				name.Store("unexpected-name")
			} else {
				name.Store("synthetic-new")
			}
			description.Store("")
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/api-jobs/synthetic-create":
			polls.Add(1)
			state.Store("Stopped")
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"name":"synthetic-new","state":"Stopped"}}`, currentID)
		case r.Method == http.MethodDelete && r.URL.Path == vmRoute+"/"+currentID:
			guardedAttempts.Add(1)
			if r.URL.Query().Get("deleteMode") != "Permissive" || state.Load() != "Stopped" {
				t.Error("deletion requires the known stopped VM with the expected SDK delete mode")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			switch removalFault.Load() {
			case 1:
				removalFault.Store(2)
				faultyRemovals.Add(1)
				w.WriteHeader(http.StatusForbidden)
				return
			case 2:
				removalFault.Store(0)
				faultyRemovals.Add(1)
				w.WriteHeader(http.StatusNoContent)
				return
			}
			deletes.Add(1)
			observeRemoval("Destroyed")
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPut && r.URL.Path == vmRoute+"/"+currentID+"/actions":
			var request map[string]json.RawMessage
			if json.NewDecoder(r.Body).Decode(&request) != nil || len(request) != 1 {
				t.Error("expected exactly one VM action")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if request["expungeVmInstance"] != nil || request["recoverVmInstance"] != nil {
				guardedAttempts.Add(1)
			}
			switch {
			case string(request["expungeVmInstance"]) == "{}" && state.Load() == "Destroyed":
				expunges.Add(1)
				w.WriteHeader(http.StatusAccepted)
				fmt.Fprint(w, `{"location":"/zstack/v1/api-jobs/synthetic-expunge"}`)
			case string(request["recoverVmInstance"]) == "{}" && state.Load() == "Destroyed":
				restores.Add(1)
				if !preserveDestroyedOnRecover.Load() {
					state.Store("Stopped")
				}
				if replaceRootOnRecover.Load() {
					rootVolume.Store(dataDisk)
				}
				fmt.Fprintf(w, `{"inventory":{"uuid":%q,"state":"Stopped"}}`, currentID)
			case request["updateVmInstance"] != nil && state.Load() == "Stopped":
				var change struct {
					Name, Description  string
					CPUNum, MemorySize *int64
				}
				if err := json.Unmarshal(request["updateVmInstance"], &change); err != nil || change.Name != "synthetic-updated" || change.Description != "synthetic-description" {
					t.Errorf("unexpected PowerShell metadata request: %+v", change)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				updates.Add(1)
				if explicitSizing.Load() {
					if change.CPUNum == nil || *change.CPUNum != 4 || change.MemorySize == nil || *change.MemorySize != 2415919104 {
						t.Error("PowerShell update did not send the requested CPU and exact number of memory bytes")
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					cpu.Store(*change.CPUNum)
					memory.Store(*change.MemorySize)
				} else if change.CPUNum != nil || change.MemorySize != nil {
					t.Error("metadata update sent unexpected sizing fields")
				}
				name.Store(change.Name)
				description.Store(change.Description)
				fmt.Fprintf(w, `{"inventory":{"uuid":%q,"state":"Stopped"}}`, currentID)
			default:
				t.Error("unexpected VM action or invalid state")
				w.WriteHeader(http.StatusBadRequest)
			}
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/api-jobs/synthetic-expunge":
			observeRemoval("")
			fmt.Fprint(w, `{"success":true}`)
		default:
			t.Errorf("unexpected synthetic request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "compute", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "compute", "-o", "json", "--error-format", "json"}, args...)...)
	}
	create := func(group string, flags ...string) result {
		return run(append([]string{"create", "instance", "synthetic-new", "--resource-uuid", thirdVM,
			"--image", image, "--instance-offering", offering, "--port-group", group,
			"--strategy", "CreateStopped"}, flags...)...)
	}
	create(groupB).diagnostic(t, 2, "invalid_arguments")
	create(groupB+","+groupB, "--yes").diagnostic(t, 2, "invalid_arguments")
	create(orphan, "--yes").diagnostic(t, 5, "conflict")
	create(groupB, "--dry-run").check(t, 0)
	create(groupB, "--uuid-only").diagnostic(t, 2, "invalid_arguments")
	create(groupB, "--uuid-only", "--dry-run", "-o", "yaml").diagnostic(t, 2, "invalid_arguments")
	create(groupB, "--uuid-only", "--dry-run", "--l3-network", groupB).diagnostic(t, 2, "invalid_arguments")
	create(groupB, "--uuid-only", "--dry-run", "--default-l3-network", orphan).diagnostic(t, 2, "invalid_arguments")
	create(groupB, "--uuid-only", "--dry-run", "--strategy", "").diagnostic(t, 2, "invalid_arguments")
	exactArgs := []string{"instance", "synthetic-new", "--resource-uuid", thirdVM,
		"--image", image, "--instance-offering", offering, "--l3-network", groupB,
		"--strategy", "CreateStopped", "--uuid-only"}
	exactCreate := func(flags ...string) result {
		return run(append(append([]string{"create"}, exactArgs...), flags...)...)
	}
	preview := exactCreate("--dry-run", "--default-l3-network", groupB)
	preview.check(t, 0)
	groupPreview := run(append(append([]string{"create", "--dry-run", "-v"}, exactArgs...), "--default-l3-network", groupB)...)
	if groupPreview != preview {
		t.Fatalf("the reference preview spelling changed the result: %+v", groupPreview)
	}
	var previewJSON struct {
		Operation string
		Items     []struct {
			UUID, Status string
			Inventory    json.RawMessage
		}
	}
	if err := json.Unmarshal([]byte(preview.out), &previewJSON); err != nil || previewJSON.Operation != "create" ||
		len(previewJSON.Items) != 1 || previewJSON.Items[0].UUID != thirdVM || previewJSON.Items[0].Status != "skipped" ||
		previewJSON.Items[0].Inventory != nil {
		t.Fatalf("unexpected fixed VM preview result: %+v", preview)
	}
	if writes.Load() != 0 || polls.Load() != 0 {
		t.Fatal("unconfirmed or invalid creation reached the write route")
	}
	created := exactCreate("--yes")
	created.check(t, 0)
	if !strings.Contains(created.out, `"operation": "create"`) || !strings.Contains(created.out, `"status": "succeeded"`) {
		t.Fatalf("unexpected creation result: %+v", created)
	}
	run("wait", "instance", thirdVM, "--uuid-only", "--for", "Stopped").check(t, 0)
	create(groupB, "--yes").diagnostic(t, 5, "conflict")
	if writes.Load() != 1 || polls.Load() != 1 {
		t.Fatalf("wrong writes or polls: %d, %d", writes.Load(), polls.Load())
	}
	run("expunge", "instance", thirdVM, "--yes").diagnostic(t, 5, "conflict")
	run("delete", "instance", thirdVM, "--yes", "--interval", "0s").diagnostic(t, 2, "invalid_arguments")
	run("delete", "instance", thirdVM, "--dry-run").check(t, 0)
	run("delete", "--dry-run", "instance", thirdVM, "--verbose").check(t, 0)
	run("delete", "-f", "synthetic.yml", "instance", thirdVM, "--yes").diagnostic(t, 2, "invalid_arguments")
	if deletes.Load() != 0 || expunges.Load() != 0 {
		t.Fatal("preview or invalid expunge reached the write route")
	}
	removalDelay.Store(2)
	removed := run("delete", "instance", thirdVM, "--yes", "--uuid-only", "--interval", "20ms")
	removed.check(t, 0)
	if !strings.Contains(removed.out, `"state": "Destroyed"`) {
		t.Fatalf("deletion state was not read back: %+v", removed)
	}
	run("delete", "instance", thirdVM, "--yes", "--uuid-only").check(t, 0)
	run("expunge", "--dry-run", "-v", "instance", thirdVM).check(t, 0)
	run("expunge", "instance", thirdVM, "--yes", "--uuid-only", "--interval", "20ms").check(t, 0)
	removalDelay.Store(0)
	run("describe", "instance", thirdVM, "--uuid-only").diagnostic(t, 4, "not_found")
	if deletes.Load() != 1 || expunges.Load() != 1 || observedRemovalReads.Load() != 4 {
		t.Fatalf("wrong removal counts: deletes=%d expunges=%d", deletes.Load(), expunges.Load())
	}
	t.Run("PowerShell provisioning with the CLI and SDK", func(t *testing.T) {
		withTemplate.Store(true)
		defer withTemplate.Store(false)
		removalFault.Store(1)
		defer removalFault.Store(0)
		removalDelay.Store(2)
		defer removalDelay.Store(0)
		beforeReads := observedRemovalReads.Load()
		runPowerShellIntegration(t, dir, "RealProvisioning.ps1",
			"-Endpoint", server.URL, "-Id", thirdVM, "-Image", image, "-InstanceOffering", offering, "-PortGroup", groupB,
			"-DeploymentObjects", "-DataDiskTemplate", template, "-OrdinaryL3", orphan, "-StalePortGroup", staleGroup,
			"-CheckUncertainRemoval", "-PollSeconds", "1")
		if state.Load() != "" || writes.Load() != 2 || polls.Load() != 2 || deletes.Load() != 3 ||
			expunges.Load() != 2 || restores.Load() != 1 || updates.Load() != 1 || faultyRemovals.Load() != 2 || observedRemovalReads.Load() != beforeReads+6 {
			t.Fatalf("unexpected PowerShell provisioning or cleanup: state=%s creates=%d deletes=%d expunges=%d restores=%d updates=%d",
				state.Load(), writes.Load(), deletes.Load(), expunges.Load(), restores.Load(), updates.Load())
		}
	})
	t.Run("PowerShell isolated provisioning with the CLI and SDK", func(t *testing.T) {
		isolated.Store(true)
		runPowerShellIntegration(t, dir, "RealProvisioning.ps1",
			"-Endpoint", server.URL, "-Id", thirdVM, "-Image", image, "-InstanceOffering", offering,
			"-ClusterId", cluster, "-PrimaryStorageId", storage)
		if state.Load() != "" || writes.Load() != 3 || polls.Load() != 3 || deletes.Load() != 5 ||
			expunges.Load() != 3 || restores.Load() != 2 || updates.Load() != 2 {
			t.Fatalf("unexpected isolated PowerShell provisioning or cleanup: state=%s creates=%d deletes=%d expunges=%d restores=%d updates=%d",
				state.Load(), writes.Load(), deletes.Load(), expunges.Load(), restores.Load(), updates.Load())
		}
	})
	t.Run("PowerShell explicit VM sizing with the CLI and SDK", func(t *testing.T) {
		isolated.Store(true)
		explicitSizing.Store(true)
		automaticID.Store(true)
		runPowerShellIntegration(t, dir, "RealProvisioning.ps1",
			"-Endpoint", server.URL, "-Id", thirdVM, "-Image", image, "-InstanceOffering", offering,
			"-ClusterId", cluster, "-PrimaryStorageId", storage, "-ExplicitSizing", "-AutomaticId")
		if state.Load() != "" || writes.Load() != 4 || polls.Load() != 4 || deletes.Load() != 7 ||
			expunges.Load() != 4 || restores.Load() != 3 || updates.Load() != 3 {
			t.Fatalf("unexpected explicit PowerShell provisioning or cleanup: state=%s creates=%d deletes=%d expunges=%d restores=%d updates=%d",
				state.Load(), writes.Load(), deletes.Load(), expunges.Load(), restores.Load(), updates.Load())
		}
	})
	t.Run("exact VM creation rejects a metadata mismatch on readback", func(t *testing.T) {
		isolated.Store(false)
		explicitSizing.Store(false)
		automaticID.Store(false)
		vmID.Store(thirdVM)
		incorrectName.Store(true)
		beforeWrites, beforePolls := writes.Load(), polls.Load()
		unconfirmed := exactCreate("--yes")
		unconfirmed.check(t, 5)
		if !strings.Contains(unconfirmed.out, `"outcome": "unknown"`) || !strings.Contains(unconfirmed.out, thirdVM) ||
			!strings.Contains(unconfirmed.err, `"phase":"resource"`) ||
			writes.Load() != beforeWrites+1 || polls.Load() != beforePolls+1 {
			t.Fatalf("exact creation retried or failed to report requested identity: %+v", unconfirmed)
		}
		run("delete", "instance", thirdVM, "--yes", "--uuid-only").check(t, 0)
		run("expunge", "instance", thirdVM, "--yes", "--uuid-only").check(t, 0)
	})
	t.Run("removal readback deadline preserves an unknown outcome", func(t *testing.T) {
		state.Store("Stopped")
		removalDelay.Store(100)
		beforeWrites, beforeReads := deletes.Load(), observedRemovalReads.Load()
		failed := run("delete", "instance", thirdVM, "--yes", "--uuid-only", "--interval", "2s", "--request-timeout", "350ms")
		failed.check(t, 6)
		if !json.Valid([]byte(failed.err)) || !strings.Contains(failed.err, `"code":"timeout"`) ||
			!strings.Contains(failed.err, `"phase":"resource"`) || !strings.Contains(failed.out, `"outcome": "unknown"`) ||
			deletes.Load() != beforeWrites+1 || observedRemovalReads.Load() != beforeReads+1 {
			t.Fatalf("expected one write followed by bounded readback: %+v", failed)
		}
		pendingRemovalReads.Store(0)
		removalDelay.Store(0)
		state.Store("Destroyed")
		run("expunge", "instance", thirdVM, "--yes", "--uuid-only").check(t, 0)
	})
	t.Run("revalidates lifecycle state before submitting", func(t *testing.T) {
		for _, change := range []struct {
			command  []string
			from, to string
		}{
			{[]string{"delete", "instance"}, "Stopped", "Running"},
			{[]string{"expunge", "instance"}, "Destroyed", "Stopped"},
			{[]string{"instance", "recover"}, "Destroyed", "Stopped"},
		} {
			state.Store(change.from)
			stateAfterLookup.Store(change.to)
			before := guardedAttempts.Load()
			run(append(slices.Clone(change.command), thirdVM, "--yes", "--uuid-only")...).diagnostic(t, 5, "conflict")
			if guardedAttempts.Load() != before || state.Load() != change.to {
				t.Fatalf("%s submitted after the VM changed state", strings.Join(change.command, " "))
			}
		}
	})
	t.Run("recover reports stale state or changed root as unknown", func(t *testing.T) {
		for _, problem := range []struct{ staleState, changedRoot bool }{{true, false}, {false, true}} {
			state.Store("Destroyed")
			rootVolume.Store(root)
			preserveDestroyedOnRecover.Store(problem.staleState)
			replaceRootOnRecover.Store(problem.changedRoot)
			before := restores.Load()
			outcome := run("instance", "recover", thirdVM, "--yes", "--uuid-only")
			outcome.check(t, 5)
			if restores.Load() != before+1 || !strings.Contains(outcome.out, `"outcome": "unknown"`) ||
				!strings.Contains(outcome.err, `"phase":"resource"`) {
				t.Fatalf("recover did not report a single submission and unverified state: %+v", outcome)
			}
		}
	})
	t.Run("PowerShell confirmation stays bound to the selected VM root", func(t *testing.T) {
		preserveDestroyedOnRecover.Store(false)
		replaceRootOnRecover.Store(false)
		for _, operation := range []struct{ name, state string }{{"delete", "Stopped"}, {"expunge", "Destroyed"}, {"recover", "Destroyed"}} {
			state.Store(operation.state)
			rootVolume.Store(root)
			replaceRootAfterSelection.Store(true)
			before := guardedAttempts.Load()
			runPowerShellScript(t, dir, "RealVMConfirmation.ps1", "-Endpoint", server.URL, "-Id", thirdVM, "-Operation", operation.name)
			if replaceRootAfterSelection.Load() || guardedAttempts.Load() != before || state.Load() != operation.state {
				t.Fatalf("PowerShell %s did not reject the changed root before submitting", operation.name)
			}
		}
	})
}

func TestVMCreatePlacementCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		image          = "85000000000000000000000000000001"
		offering       = "85000000000000000000000000000002"
		cluster        = "85000000000000000000000000000003"
		zone           = "85000000000000000000000000000004"
		storage        = "85000000000000000000000000000005"
		unattached     = "85000000000000000000000000000006"
		isolatedVM     = "85000000000000000000000000000007"
		multiNetworkVM = "85000000000000000000000000000008"
		wrongStoreVM   = "85000000000000000000000000000009"
		host           = "8500000000000000000000000000000a"
		wrongZone      = "8500000000000000000000000000000b"
		root           = "8500000000000000000000000000000c"
		l2A            = "8500000000000000000000000000000d"
		l2B            = "8500000000000000000000000000000e"
		otherCluster   = "8500000000000000000000000000000f"
		testNIC        = "85000000000000000000000000000010"
		namedVM        = "85000000000000000000000000000011"
		wrongImageVM   = "85000000000000000000000000000012"
		vmRoute        = "/zstack/v1/vm-instances"
		jobRoute       = "/zstack/v1/api-jobs/synthetic-placement"
	)
	var writes, polls, nameQueries atomic.Int32
	var requestedID atomic.Value
	requestedID.Store("")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if q := r.URL.Query(); r.Method == http.MethodGet && strings.HasPrefix(q.Get("q"), "name=") {
			nameQueries.Add(1)
			name := strings.TrimPrefix(q.Get("q"), "name=")
			known := map[string]struct{ route, id string }{
				"example-image": {"images", image}, "example-compute": {"instance-offerings", offering},
				"example-zone": {"zones", zone}, "example-cluster": {"clusters", cluster},
				"example-host": {"hosts", host}, "example-storage": {"primary-storage", storage},
				"example-group-a": {"l3-networks/port-group", groupA}, "example-group-b": {"l3-networks/port-group", groupB},
				"ambiguous-image": {"images", image}, "missing-image": {"images", ""},
			}
			entry := known[name]
			routeOK := r.URL.Path == "/zstack/v1/"+entry.route ||
				entry.route == "l3-networks/port-group" && r.URL.Path == "/zstack/v1/l3-networks"
			if !routeOK || q.Get("limit") != "2" || q.Get("replyWithCount") != "true" {
				t.Error("expected a count-enabled exact-name lookup for the selected resource")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			switch name {
			case "ambiguous-image":
				fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"name":%q},{"uuid":%q,"name":%q}],"total":2}`, image, name, wrongImageVM, name)
			case "missing-image":
				fmt.Fprint(w, `{"inventories":[],"total":0}`)
			default:
				fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"name":%q}],"total":1}`, entry.id, name)
			}
			return
		}
		switch {
		case r.Method == http.MethodGet && (r.URL.Path == vmRoute+"/"+isolatedVM || r.URL.Path == vmRoute+"/"+multiNetworkVM ||
			r.URL.Path == vmRoute+"/"+wrongStoreVM || r.URL.Path == vmRoute+"/"+namedVM || r.URL.Path == vmRoute+"/"+wrongImageVM):
			id := requestedID.Load().(string)
			if r.URL.Path != vmRoute+"/"+id {
				fmt.Fprint(w, `{"inventories":[]}`)
				return
			}
			readImage := image
			if id == wrongImageVM {
				readImage = wrongImageVM
			}
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"name":"synthetic-placement","state":"Stopped","zoneUuid":%q,"clusterUuid":%q,"lastHostUuid":%q,"rootVolumeUuid":%q,"defaultL3NetworkUuid":%q,"imageUuid":%q,"instanceOfferingUuid":%q}}`, id, zone, cluster, host, root, groupA, readImage, offering)
		case r.Method == http.MethodGet && r.URL.Path == vmRoute+"/nics":
			id := requestedID.Load().(string)
			if !slices.Contains(r.URL.Query()["q"], "vmInstanceUuid="+id) ||
				!slices.Contains(r.URL.Query()["q"], "l3NetworkUuid="+groupA) {
				t.Error("default port group NIC readback omitted the exact VM or network")
			}
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"vmInstanceUuid":%q,"l3NetworkUuid":%q}],"total":1}`, testNIC, id, groupA)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/images/"+image:
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q}]}`, image)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/instance-offerings/"+offering:
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q}]}`, offering)
		case r.Method == http.MethodGet && (r.URL.Path == "/zstack/v1/zones/"+zone || r.URL.Path == "/zstack/v1/zones/"+wrongZone):
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"state":"Enabled"}}`, strings.TrimPrefix(r.URL.Path, "/zstack/v1/zones/"))
		case r.Method == http.MethodGet && (r.URL.Path == "/zstack/v1/clusters/"+cluster || r.URL.Path == "/zstack/v1/clusters/"+otherCluster):
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"zoneUuid":%q,"state":"Enabled"}]}`, strings.TrimPrefix(r.URL.Path, "/zstack/v1/clusters/"), zone)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/hosts/"+host:
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"zoneUuid":%q,"clusterUuid":%q,"state":"Enabled","status":"Connected"}}`, host, zone, cluster)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/volumes/"+root:
			owner, physical := requestedID.Load().(string), storage
			if owner == wrongStoreVM {
				physical = unattached
			}
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"vmInstanceUuid":%q,"type":"Root","primaryStorageUuid":%q}}`, root, owner, physical)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/primary-storage":
			q := r.URL.Query()
			if q.Get("limit") != "2" || q.Get("replyWithCount") != "true" {
				t.Error("expected a bounded count-enabled primary storage query")
			}
			switch q.Get("q") {
			case "uuid=" + storage:
				fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"zoneUuid":%q,"state":"Enabled","status":"Connected","attachedClusterUuids":[%q]}],"total":1}`, storage, zone, cluster)
			case "uuid=" + unattached:
				fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"zoneUuid":%q,"state":"Enabled","status":"Connected","attachedClusterUuids":[]}],"total":1}`, unattached, zone)
			default:
				t.Error("expected the exact primary storage UUID filter")
				w.WriteHeader(http.StatusBadRequest)
			}
		case r.Method == http.MethodGet && (r.URL.Path == "/zstack/v1/l3-networks/port-group/"+groupA ||
			r.URL.Path == "/zstack/v1/l3-networks/port-group/"+groupB || r.URL.Path == "/zstack/v1/l3-networks/"+groupA ||
			r.URL.Path == "/zstack/v1/l3-networks/"+groupB):
			id := filepath.Base(r.URL.Path)
			l2 := l2A
			if id == groupB {
				l2 = l2B
			}
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"type":"portGroup","vSwitchUuid":%q,"l2NetworkUuid":%q,"zoneUuid":%q,"vlanId":0}]}`, id, switchB, l2, zone)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/l2-networks/virtual-switch/"+switchB:
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"zoneUuid":%q,"attachedClusterUuids":[%q]}]}`, switchB, zone, cluster)
		case r.Method == http.MethodGet && (r.URL.Path == "/zstack/v1/l2-networks/port-group/"+l2A || r.URL.Path == "/zstack/v1/l2-networks/port-group/"+l2B):
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"type":"portGroup","vSwitchUuid":%q,"vlanId":0}}`, strings.TrimPrefix(r.URL.Path, "/zstack/v1/l2-networks/port-group/"), switchB)
		case r.Method == http.MethodPost && r.URL.Path == vmRoute:
			writes.Add(1)
			var request struct {
				Params struct {
					ResourceUUID, ClusterUUID, PrimaryStorageUUIDForRootVolume, DefaultL3NetworkUUID, Strategy string
					ZoneUUID, HostUUID, ImageUUID, InstanceOfferingUUID                                        string
					L3NetworkUUIDs                                                                             []string
				}
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Errorf("decode creation: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			p := request.Params
			if p.ImageUUID != image || p.InstanceOfferingUUID != offering {
				t.Errorf("VM creation did not send the exact image and offering UUIDs: %+v", p)
			}
			switch p.ResourceUUID {
			case isolatedVM, wrongStoreVM:
				if p.ClusterUUID != cluster || p.PrimaryStorageUUIDForRootVolume != storage ||
					p.ZoneUUID != zone || p.HostUUID != host ||
					len(p.L3NetworkUUIDs) != 0 || p.DefaultL3NetworkUUID != "" || p.Strategy != "CreateStopped" {
					t.Errorf("unexpected isolated placement: %+v", p)
				}
			case multiNetworkVM:
				if !slices.Equal(p.L3NetworkUUIDs, []string{groupB, groupA}) ||
					p.DefaultL3NetworkUUID != groupA || p.ClusterUUID != cluster || p.PrimaryStorageUUIDForRootVolume != storage {
					t.Errorf("unexpected default port group: %+v", p)
				}
			case namedVM, wrongImageVM:
				if !slices.Equal(p.L3NetworkUUIDs, []string{groupB, groupA}) || p.DefaultL3NetworkUUID != groupA ||
					p.ZoneUUID != zone || p.ClusterUUID != cluster || p.HostUUID != host || p.PrimaryStorageUUIDForRootVolume != storage {
					t.Errorf("named placement was not pinned to exact UUIDs: %+v", p)
				}
			default:
				t.Errorf("unexpected resource UUID %q", p.ResourceUUID)
			}
			requestedID.Store(p.ResourceUUID)
			w.Header().Set("Location", jobRoute)
			w.WriteHeader(http.StatusAccepted)
		case r.Method == http.MethodGet && r.URL.Path == jobRoute:
			polls.Add(1)
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"state":"Stopped"}}`, requestedID.Load())
		default:
			t.Errorf("unexpected synthetic request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "placement", "--ak", "synthetic-access",
		"--access-key-secret-stdin").check(t, 0)
	create := func(id string, flags ...string) result {
		return binary("", append([]string{"--context", "placement", "-o", "json", "--error-format", "json",
			"create", "instance", "synthetic-placement", "--resource-uuid", id, "--image", image, "--instance-offering", offering,
			"--strategy", "CreateStopped"}, flags...)...)
	}
	create(isolatedVM, "--no-network", "--yes").diagnostic(t, 2, "invalid_arguments")
	create(isolatedVM, "--no-network", "--cluster", cluster, "--primary-storage", storage, "--port-group", groupA, "--yes").
		diagnostic(t, 2, "invalid_arguments")
	create(isolatedVM, "--no-network", "--cluster", cluster, "--primary-storage", unattached, "--yes").diagnostic(t, 5, "conflict")
	create(isolatedVM, "--no-network", "--zone", wrongZone, "--host", host, "--primary-storage", storage, "--yes").diagnostic(t, 5, "conflict")
	create(isolatedVM, "--no-network", "--cluster", otherCluster, "--host", host, "--primary-storage", storage, "--dry-run").diagnostic(t, 5, "conflict")
	create(multiNetworkVM, "--port-group", groupB, "--default-port-group", groupA, "--yes").diagnostic(t, 2, "invalid_arguments")
	create(multiNetworkVM, "--port-group", groupB, "--cluster", otherCluster, "--dry-run").diagnostic(t, 5, "conflict")
	beforeNames := nameQueries.Load()
	create(namedVM, "--image", "example-image", "--port-group", groupA, "--uuid-only", "--dry-run").diagnostic(t, 2, "invalid_arguments")
	if nameQueries.Load() != beforeNames {
		t.Fatal("exact mode attempted to resolve a name")
	}
	create(namedVM, "--image", "ambiguous-image", "--port-group", groupA, "--yes").diagnostic(t, 5, "conflict")
	create(namedVM, "--image", "missing-image", "--port-group", groupA, "--yes").diagnostic(t, 4, "not_found")
	create(namedVM, "--port-group", "example-group-a,"+groupA, "--yes").diagnostic(t, 2, "invalid_arguments")
	create(namedVM, "--port-group", "example-group-b", "--default-port-group", "example-group-a", "--yes").diagnostic(t, 5, "conflict")
	named := []string{"--image", "example-image", "--instance-offering", "example-compute", "--zone", "example-zone",
		"--cluster", "example-cluster", "--host", "example-host", "--primary-storage", "example-storage",
		"--port-group", "example-group-b," + groupA, "--default-port-group", "example-group-a"}
	namedPreview := create(namedVM, append(slices.Clone(named), "--dry-run")...)
	namedPreview.check(t, 0)
	for _, want := range []string{`"imageUuid": "` + image + `"`, `"instanceOfferingUuid": "` + offering + `"`,
		`"l3NetworkUuids":`, `"defaultL3NetworkUuid": "` + groupA + `"`, `"primaryStorageUuidForRootVolume": "` + storage + `"`} {
		if !strings.Contains(namedPreview.out, want) {
			t.Fatalf("preview missed %s: %s", want, namedPreview.out)
		}
	}
	hostPlacement := []string{"--no-network", "--zone", zone, "--host", host, "--primary-storage", storage}
	preview := create(isolatedVM, append(slices.Clone(hostPlacement), "--dry-run")...)
	preview.check(t, 0)
	if !strings.Contains(preview.out, `"hostUuid": "`+host+`"`) || !strings.Contains(preview.out, `"clusterUuid": "`+cluster+`"`) {
		t.Fatalf("preview omitted host or its cluster: %s", preview.out)
	}
	if writes.Load() != 0 || polls.Load() != 0 {
		t.Fatal("a rejected or previewed placement sent a write")
	}
	create(isolatedVM, append(slices.Clone(hostPlacement), "--yes")...).check(t, 0)
	create(multiNetworkVM, "--port-group", groupB+","+groupA, "--cluster", cluster, "--primary-storage", storage,
		"--default-port-group", groupA, "--yes").check(t, 0)
	unknown := create(wrongStoreVM, append(slices.Clone(hostPlacement), "--yes")...)
	unknown.check(t, 5)
	if !strings.Contains(unknown.out, `"outcome": "unknown"`) || !strings.Contains(unknown.err, `"phase":"resource"`) {
		t.Fatalf("unexpected storage placement readback returned success: %+v", unknown)
	}
	file := filepath.Join(dir, "named-placement.yaml")
	manifest := fmt.Sprintf(`name: synthetic-placement
resourceUuid: %s
image: example-image
instanceOffering: example-compute
zone: example-zone
cluster: example-cluster
host: example-host
primaryStorage: example-storage
l3Networks: [example-group-b, example-group-a]
defaultL3Network: example-group-a
strategy: CreateStopped
`, namedVM)
	if err := os.WriteFile(file, []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	binary("", "--context", "placement", "-o", "json", "--error-format", "json", "create", "instance", "-f", file, "--yes").check(t, 0)
	unknown = create(wrongImageVM, append(slices.Clone(named), "--yes")...)
	unknown.check(t, 5)
	if !strings.Contains(unknown.out, `"outcome": "unknown"`) || !strings.Contains(unknown.err, `"phase":"resource"`) {
		t.Fatalf("wrong selected VM image was reported as successful: %+v", unknown)
	}
	if writes.Load() != 5 || polls.Load() != 5 {
		t.Fatalf("unexpected create receipts: writes=%d polls=%d", writes.Load(), polls.Load())
	}
}

func TestVMCreateExplicitSizing(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		api       = "/zstack/v1/"
		image     = "88000000000000000000000000000001"
		cluster   = "88000000000000000000000000000002"
		storage   = "88000000000000000000000000000003"
		zone      = "88000000000000000000000000000004"
		offering  = "88000000000000000000000000000005"
		vm        = "88000000000000000000000000000006"
		withPlan  = "88000000000000000000000000000007"
		mismatch  = "88000000000000000000000000000008"
		root      = "88000000000000000000000000000009"
		multiVM   = "8800000000000000000000000000000a"
		wrongVM   = "8800000000000000000000000000000b"
		rootSpec  = "8800000000000000000000000000000c"
		dataSpec  = "8800000000000000000000000000000d"
		first     = "8800000000000000000000000000000e"
		second    = "8800000000000000000000000000000f"
		third     = "88000000000000000000000000000010"
		fileVM    = "88000000000000000000000000000011"
		tag       = "88000000000000000000000000000012"
		template  = "88000000000000000000000000000013"
		dataFrom  = "88000000000000000000000000000014"
		wrongFrom = "88000000000000000000000000000015"
		job       = api + "api-jobs/sizing"
	)
	var writes, polls atomic.Int32
	var target atomic.Value
	target.Store("")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		targetID := target.Load().(string)
		switch r.Method + " " + r.URL.Path {
		case "GET " + api + "images/" + image:
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"mediaType":"RootVolumeTemplate","size":536870912}}`, image)
		case "GET " + api + "images/" + template:
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"mediaType":"DataVolumeTemplate","size":2147483648,"state":"Enabled","status":"Ready","backupStorageRefs":[{"imageUuid":%q,"backupStorageUuid":%q,"status":"Ready"}]}}`, template, template, storage)
		case "GET " + api + "clusters/" + cluster:
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"zoneUuid":%q,"state":"Enabled"}}`, cluster, zone)
		case "GET " + api + "primary-storage":
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"zoneUuid":%q,"state":"Enabled","status":"Connected","attachedClusterUuids":[%q]}],"total":1}`,
				storage, zone, cluster)
		case "GET " + api + "instance-offerings/" + offering:
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"cpuNum":4,"memorySize":2147483648}}`, offering)
		case "GET " + api + "l3-networks/port-group/" + groupA, "GET " + api + "l3-networks/" + groupA:
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"vSwitchUuid":%q,"type":"portGroup"}}`, groupA, switchA)
		case "GET " + api + "l2-networks/virtual-switch/" + switchA:
			fmt.Fprintf(w, `{"inventory":{"uuid":%q}}`, switchA)
		case "GET " + api + "disk-offerings/" + rootSpec:
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"state":"Enabled","diskSize":3221225472}}`, rootSpec)
		case "GET " + api + "disk-offerings/" + dataSpec:
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"state":"Enabled","diskSize":4294967296}}`, dataSpec)
		case "GET " + api + "vm-instances/" + vm, "GET " + api + "vm-instances/" + withPlan, "GET " + api + "vm-instances/" + mismatch,
			"GET " + api + "vm-instances/" + multiVM, "GET " + api + "vm-instances/" + wrongVM, "GET " + api + "vm-instances/" + fileVM,
			"GET " + api + "vm-instances/" + wrongFrom:
			if targetID == "" || r.URL.Path != api+"vm-instances/"+targetID {
				fmt.Fprint(w, `{"inventories":[]}`)
				return
			}
			cpu, memory := 2, int64(1<<30)
			if targetID == withPlan {
				cpu, memory = 4, 2<<30
			}
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"name":"file-override","description":"fixture note","type":"UserVm","state":"Stopped","cpuNum":%d,"memorySize":%d,"rootVolumeUuid":%q,"zoneUuid":%q,"clusterUuid":%q}}`,
				targetID, cpu, memory, root, zone, cluster)
		case "GET " + api + "volumes/" + root:
			size := int64(2 << 30)
			if targetID == mismatch {
				size = 1 << 30
			}
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"vmInstanceUuid":%q,"type":"Root","size":%d,"primaryStorageUuid":%q}}`, root, targetID, size, storage)
		case "GET " + api + "volumes":
			if r.URL.Query().Get("q") != "vmInstanceUuid="+targetID || targetID != multiVM && targetID != wrongVM && targetID != fileVM && targetID != wrongFrom {
				t.Error("readback omitted the exact VM disk scope")
			}
			disk := func(id, kind, offer string, size int64) map[string]any {
				return map[string]any{"uuid": id, "type": kind, "diskOfferingUuid": offer, "size": size,
					"vmInstanceUuid": targetID, "status": "Ready", "primaryStorageUuid": storage}
			}
			lastSpec := dataSpec
			if targetID == wrongVM {
				lastSpec = rootSpec
			}
			rows := []map[string]any{disk(first, "Data", "", 2<<30), disk(root, "Root", rootSpec, 3<<30),
				disk(second, "Data", dataSpec, 4<<30), disk(third, "Data", lastSpec, 4<<30)}
			if targetID == fileVM || targetID == wrongFrom {
				sourced := disk(dataFrom, "Data", "", 2<<30)
				sourced["rootImageUuid"] = template
				if targetID == wrongFrom {
					// Keep every size and offering the same while returning a disk from the wrong image.
					sourced["rootImageUuid"] = image
				}
				rows = append(rows, sourced)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"inventories": rows, "total": len(rows)})
		case "POST " + api + "vm-instances":
			type nativeDisk struct {
				Boot             bool
				Size             int64
				DiskOfferingUUID string
				TemplateUUID     string
				SystemTags       []string
			}
			var body struct {
				SystemTags, UserTags []string
				Params               struct {
					ResourceUUID, InstanceOfferingUUID, RootDiskOfferingUUID string
					Name, Description, Type, Strategy                        string
					CPUNum                                                   int
					MemorySize, RootDiskSize                                 int64
					TagUuids                                                 []string
					DataDiskOfferingUUIDs                                    []string
					DataDiskSizes                                            []int64
					DiskAOs                                                  []nativeDisk
				}
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decoding VM sizing request: %v", err)
			}
			p := body.Params
			wantOffering := ""
			if p.ResourceUUID == withPlan {
				wantOffering = offering
			}
			if p.CPUNum != 2 || p.MemorySize != 1<<30 || p.InstanceOfferingUUID != wantOffering {
				t.Errorf("unexpected VM sizing request %+v", p)
			}
			if p.ResourceUUID == multiVM || p.ResourceUUID == wrongVM || p.ResourceUUID == fileVM || p.ResourceUUID == wrongFrom {
				want := []nativeDisk{{Boot: true, Size: 3 << 30, DiskOfferingUUID: rootSpec},
					{DiskOfferingUUID: dataSpec}, {DiskOfferingUUID: dataSpec}, {Size: 2 << 30}}
				if p.ResourceUUID == fileVM || p.ResourceUUID == wrongFrom {
					want = append(want, nativeDisk{TemplateUUID: template})
				}
				if p.ResourceUUID == fileVM {
					want[0].SystemTags = []string{"synthetic-root::policy"}
					for i := 1; i < len(want); i++ {
						want[i].SystemTags = []string{"synthetic-data::policy"}
					}
					if p.Name != "file-override" || p.Description != "fixture note" || p.Type != "UserVm" || p.Strategy != "CreateStopped" ||
						!slices.Equal(p.TagUuids, []string{tag}) || !slices.Equal(body.SystemTags, []string{"synthetic-vm::policy"}) ||
						!slices.Equal(body.UserTags, []string{"flag-label"}) {
						t.Error("VM spec did not retain metadata, UUID tags or CLI overrides")
					}
				}
				if p.RootDiskOfferingUUID != "" || p.RootDiskSize != 0 || len(p.DataDiskOfferingUUIDs)+len(p.DataDiskSizes) != 0 ||
					!reflect.DeepEqual(p.DiskAOs, want) {
					t.Errorf("unexpected VM disk size or offering options: %+v", p)
				}
			} else if p.RootDiskSize != 2<<30 || p.RootDiskOfferingUUID != "" || len(p.DataDiskSizes)+len(p.DataDiskOfferingUUIDs)+len(p.DiskAOs) != 0 {
				t.Errorf("unexpected request for explicitly sized root disk: %+v", p)
			}
			target.Store(p.ResourceUUID)
			writes.Add(1)
			w.Header().Set("Location", job)
			w.WriteHeader(http.StatusAccepted)
		case "GET " + job:
			polls.Add(1)
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"state":"Stopped"}}`, targetID)
		default:
			if targetID == "" && r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, api+"vm-instances/") {
				fmt.Fprint(w, `{"inventories":[]}`)
				return
			}
			t.Errorf("unexpected synthetic request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "sizing", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	create := func(id string, flags ...string) result {
		return binary("", append([]string{"--context", "sizing", "-o", "json", "--error-format", "json",
			"create", "instance", "example-sizing", "--resource-uuid", id, "--image", image, "--no-network",
			"--cluster", cluster, "--primary-storage", storage, "--strategy", "CreateStopped"}, flags...)...)
	}
	create(vm, "--cpu", "2", "--yes").diagnostic(t, 2, "invalid_arguments")
	create(vm, "--cpu", "2147483648", "--memory", "1G", "--yes").diagnostic(t, 2, "invalid_arguments")
	create(vm, "--cpu", "2", "--memory", "0", "--yes").diagnostic(t, 2, "invalid_arguments")
	create(vm, "--cpu", "2", "--memory", "1G", "--root-disk-size", "256MiB", "--yes").diagnostic(t, 5, "conflict")
	preview := create(vm, "--cpu", "2", "--memory", "1G", "--root-disk-size", "2GiB", "--dry-run")
	preview.check(t, 0)
	if !strings.Contains(preview.out, `"cpuNum": 2`) || !strings.Contains(preview.out, `"memorySize": 1073741824`) ||
		!strings.Contains(preview.out, `"rootDiskSize": 2147483648`) {
		t.Fatalf("preview omitted requested capacities: %s", preview.out)
	}
	preview = create(withPlan, "--instance-offering", offering, "--cpu", "2", "--memory", "1G", "--dry-run")
	preview.check(t, 0)
	if !strings.Contains(preview.out, `"cpuNum": 4`) || !strings.Contains(preview.out, `"memorySize": 2147483648`) {
		t.Fatalf("preview did not show the effective offering capacity: %s", preview.out)
	}
	disks := []string{"--cpu", "2", "--memory", "1G", "--root-disk-size", "256MiB", "--root-disk-offering", rootSpec,
		"--data-disk-offering", dataSpec + "," + dataSpec, "--data-disk-size", "2GiB"}
	writeSpec := func(name, contents string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	write := func(args ...string) result {
		return binary("", append([]string{"--context", "sizing", "-o", "json", "--error-format", "json", "create", "instance"}, args...)...)
	}
	config := writeSpec("vm.yaml", fmt.Sprintf(`kind: Instance
apiVersion: v1
metadata:
  name: file-name
  uuid: "%s"
  description: fixture note
  tags: ["%s"]
spec:
  image: "%s"
  type: UserVm
  cpuNum: 1
  memorySize: 1GiB
  noNetwork: true
  cluster: "%s"
  primaryStorage: "%s"
  rootDiskOffering: "%s"
  dataDiskOfferings: ["%s", "%s"]
  dataDiskSizes: [2GiB]
  dataDiskTemplates: ["%s"]
  systemTags: ["synthetic-vm::policy"]
  userTags: [file-label]
  rootVolumeSystemTags: ["synthetic-root::policy"]
  dataVolumeSystemTags: ["synthetic-data::policy"]
`, fileVM, tag, image, cluster, storage, rootSpec, dataSpec, dataSpec, template))
	flat := writeSpec("flat.json", fmt.Sprintf(`{"name":"example-network","image":%q,"l3Networks":[%q],"defaultL3Network":%q,"dataDiskTemplates":[%q],"cpuNum":2,"memorySize":"1GiB"}`, image, groupA, groupA, template))
	plan := write("-f", flat, "--dry-run")
	plan.check(t, 0)
	var previewSpec struct {
		Items []struct {
			UUID      string
			Inventory struct {
				DefaultL3NetworkUUID string
				DataDiskTemplates    []string
			}
		}
	}
	if err := json.Unmarshal([]byte(plan.out), &previewSpec); err != nil || len(previewSpec.Items) != 1 ||
		len(previewSpec.Items[0].UUID) != 32 || previewSpec.Items[0].Inventory.DefaultL3NetworkUUID != groupA ||
		!slices.Equal(previewSpec.Items[0].Inventory.DataDiskTemplates, []string{template}) {
		t.Fatalf("flat preview omitted generated UUID or legacy network fields: %s", plan.out)
	}
	write("-f", config).diagnostic(t, 2, "invalid_arguments")
	write("-f", config, "--resource-uuid=", "--dry-run").diagnostic(t, 2, "invalid_arguments")
	write("-f", writeSpec("unknown.yaml", "name: fixture\nyes: true\n"), "--yes").diagnostic(t, 2, "invalid_arguments")
	write("-f", writeSpec("multiple.yaml", "name: first\n---\nname: second\n"), "--yes").diagnostic(t, 2, "invalid_arguments")
	write("-f", writeSpec("bad-kind.yaml", "kind: Image\n"), "--yes").diagnostic(t, 2, "invalid_arguments")
	write("-f", writeSpec("both.yaml", "l3Networks: []\nportGroups: []\n"), "--yes").diagnostic(t, 2, "invalid_arguments")
	plan = write("file-override", "-f", config, "--cpu", "2", "--strategy", "CreateStopped", "--dry-run")
	plan.check(t, 0)
	if !strings.Contains(plan.out, `"name": "file-override"`) || !strings.Contains(plan.out, fileVM) ||
		!strings.Contains(plan.out, `"dataDiskTemplates":`) || !strings.Contains(plan.out, template) {
		t.Fatalf("wrapped file preview lost the metadata UUID or name override: %s", plan.out)
	}
	preview = create(multiVM, append(slices.Clone(disks), "--dry-run")...)
	preview.check(t, 0)
	if !strings.Contains(preview.out, `"rootDiskSize": 3221225472`) || !strings.Contains(preview.out, `"dataDiskSizes":`) ||
		strings.Count(preview.out, "4294967296") != 2 {
		t.Fatalf("preview did not show effective root and data disk capacities: %s", preview.out)
	}
	create(multiVM, "--cpu", "2", "--memory", "1G", "--data-disk-offering", "invalid", "--yes").diagnostic(t, 2, "invalid_arguments")
	create(multiVM, "--cpu", "2", "--memory", "1G", "--data-disk-size", "0", "--yes").diagnostic(t, 2, "invalid_arguments")
	create(vm, "--cpu", "2", "--memory", "1G", "--data-disk-template", image, "--yes").diagnostic(t, 5, "conflict")
	create(vm, "--cpu", "2", "--memory", "1G", "--data-disk-template", "wrong", "--yes").diagnostic(t, 2, "invalid_arguments")
	if writes.Load() != 0 || polls.Load() != 0 {
		t.Fatal("sizing preview or rejection submitted a write")
	}
	create(vm, "--cpu", "2", "--memory", "1G", "--root-disk-size", "2GiB", "--yes").check(t, 0)
	create(withPlan, "--instance-offering", offering, "--cpu", "2", "--memory", "1G", "--root-disk-size", "2GiB", "--yes").check(t, 0)
	unknown := create(mismatch, "--cpu", "2", "--memory", "1G", "--root-disk-size", "2GiB", "--yes")
	unknown.check(t, 5)
	if !strings.Contains(unknown.out, `"outcome": "unknown"`) || !strings.Contains(unknown.err, `"phase":"resource"`) {
		t.Fatalf("sizing mismatch did not report an unknown resource outcome: %+v", unknown)
	}
	create(multiVM, append(slices.Clone(disks), "--yes")...).check(t, 0)
	unknown = create(wrongVM, append(slices.Clone(disks), "--yes")...)
	unknown.check(t, 5)
	if !strings.Contains(unknown.out, `"outcome": "unknown"`) || !strings.Contains(unknown.err, `"phase":"resource"`) {
		t.Fatalf("wrong data disk offering did not report an unknown outcome: %+v", unknown)
	}
	write("file-override", "-f", config, "--cpu", "2", "--strategy", "CreateStopped", "--user-tag", "flag-label", "--yes").check(t, 0)
	write("file-override", "-f", config, "--cpu", "2", "--strategy", "CreateStopped", "--yes").diagnostic(t, 5, "conflict")
	unknown = create(wrongFrom, append(slices.Clone(disks), "--data-disk-template", template, "--yes")...)
	unknown.check(t, 5)
	if !strings.Contains(unknown.out, `"outcome": "unknown"`) || !strings.Contains(unknown.err, `"phase":"resource"`) {
		t.Fatalf("wrong data disk template did not report an unknown outcome: %+v", unknown)
	}
	if writes.Load() != 7 || polls.Load() != 7 {
		t.Fatal("create submitted or polled an unexpected number of times")
	}
}
