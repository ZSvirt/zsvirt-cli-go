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

func TestDataVolumeActionsCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		id       = "81000000000000000000000000000001"
		rootID   = "81000000000000000000000000000002"
		storage  = "81000000000000000000000000000003"
		host     = "81000000000000000000000000000004"
		cluster  = "81000000000000000000000000000005"
		foreign  = "81000000000000000000000000000006"
		offering = "81000000000000000000000000000007"
		pattern  = "81000000000000000000000000000008"
		tokenTag = "81000000000000000000000000000009"
		literal  = `synthetic "owner,stage"`
		volumes  = "/zstack/v1/volumes"
	)
	var size, expectedResize atomic.Int64
	expectedResize.Store(16 << 30)
	var owner atomic.Value
	owner.Store("")
	var status, recoveryStatus atomic.Value
	status.Store("Ready")
	recoveryStatus.Store("NotInstantiated")
	var retainOnExpunge atomic.Bool
	var requestOffering, wrongCreationSize atomic.Bool
	var requestTags, omitUserTag, omitPattern atomic.Bool
	var tagReads atomic.Int32
	var writes, jobs atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		inventory := func() {
			offeringID := ""
			if requestOffering.Load() {
				offeringID = offering
			}
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"name":"data-one","primaryStorageUuid":%q,"diskOfferingUuid":%q,"type":"Data","size":%d,"vmInstanceUuid":%q,"status":%q}}`,
				id, storage, offeringID, size.Load(), owner.Load(), status.Load())
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == volumes:
			if size.Load() == 0 {
				fmt.Fprint(w, `{"inventories":[],"total":0}`)
			} else {
				fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"name":"data-one","primaryStorageUuid":%q,"type":"Data","size":%d,"vmInstanceUuid":%q,"status":%q}],"total":1}`,
					id, storage, size.Load(), owner.Load(), status.Load())
			}
		case r.Method == http.MethodGet && r.URL.Path == volumes+"/"+id:
			if size.Load() == 0 {
				fmt.Fprint(w, `{"inventories":[]}`)
			} else {
				inventory()
			}
		case r.Method == http.MethodGet && r.URL.Path == volumes+"/"+rootID:
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"type":"Root","size":%d}}`, rootID, 8<<30)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/primary-storage":
			if r.URL.Query().Get("q") != "uuid="+storage {
				t.Error("primary storage lookup omitted its exact UUID")
			}
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"type":"LocalStorage","attachedClusterUuids":[%q]}],"total":1}`, storage, cluster)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/hosts/"+host:
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"clusterUuid":%q,"state":"Enabled","status":"Connected"}}`, host, cluster)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/hosts/"+foreign:
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"clusterUuid":%q,"state":"Enabled","status":"Connected"}}`, foreign, foreign)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/disk-offerings/"+offering:
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"diskSize":%d}}`, offering, 8<<30)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/disk-offerings":
			if r.URL.Query().Get("q") != "uuid="+offering {
				t.Error("disk offering lookup omitted its exact UUID")
			}
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"diskSize":%d}],"total":1}`, offering, 8<<30)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/tags/"+pattern:
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"type":"simple"}}`, pattern)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/tags/"+tokenTag:
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"type":"withToken"}}`, tokenTag)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/user-tags":
			q := r.URL.Query()["q"]
			if !slices.Contains(q, "resourceUuid="+id) || !slices.Contains(q, "resourceType=VolumeVO") ||
				r.URL.Query().Get("replyWithCount") != "true" || size.Load() == 0 {
				t.Errorf("tag readback omitted exact volume scope: %v", q)
			}
			var bindings []string
			if !omitUserTag.Load() {
				bindings = append(bindings, fmt.Sprintf(`{"uuid":"8100000000000000000000000000000a","resourceUuid":%q,"resourceType":"VolumeVO","tag":%q}`, id, literal))
			}
			if (tagReads.Add(1) > 1 || omitUserTag.Load()) && !omitPattern.Load() {
				bindings = append(bindings, fmt.Sprintf(`{"uuid":"8100000000000000000000000000000b","resourceUuid":%q,"resourceType":"VolumeVO","tag":"pattern-value","tagPatternUuid":%q}`, id, pattern))
			}
			fmt.Fprintf(w, `{"inventories":[%s],"total":%d}`, strings.Join(bindings, ","), len(bindings))
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/primary-storage/local-storage/resource-refs":
			if r.URL.Query().Get("q") != "resourceUuid="+id || r.URL.Query().Get("replyWithCount") != "true" {
				t.Error("local volume readback omitted its exact association")
			}
			fmt.Fprintf(w, `{"inventories":[{"resourceUuid":%q,"primaryStorageUuid":%q,"hostUuid":%q}],"total":1}`, id, storage, host)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/vm-instances/"+firstVM:
			fmt.Fprintf(w, `{"inventory":{"uuid":%q,"state":"Stopped"}}`, firstVM)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/vm-instances":
			selectedVM := firstVM
			if r.URL.Query().Get("q") == "uuid="+secondVM {
				selectedVM = secondVM
			}
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"state":"Stopped"}],"total":1}`, selectedVM)
		case r.Method == http.MethodPost && r.URL.Path == volumes+"/data":
			writes.Add(1)
			tagReads.Store(0)
			var request struct {
				SystemTags []string
				UserTags   []string
				Params     struct {
					ResourceUUID, PrimaryStorageUUID, Name, DiskOfferingUUID string
					DiskSize                                                 int64
					TagUuids                                                 []string
				}
			}
			requestedSize, requestedOffering := int64(8<<30), ""
			if requestOffering.Load() {
				requestedSize, requestedOffering = 0, offering
			}
			expectedSystemTags := []string{"localStorage::hostUuid::" + host}
			var expectedPatterns, expectedUserTags []string
			if requestTags.Load() {
				expectedSystemTags = append([]string{"volume::fastCreate"}, expectedSystemTags...)
				expectedPatterns = []string{pattern}
				expectedUserTags = []string{literal}
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil ||
				request.Params.ResourceUUID != id || request.Params.PrimaryStorageUUID != storage ||
				request.Params.Name != "data-one" || request.Params.DiskSize != requestedSize ||
				request.Params.DiskOfferingUUID != requestedOffering ||
				!slices.Equal(request.SystemTags, expectedSystemTags) ||
				!slices.Equal(request.UserTags, expectedUserTags) || !slices.Equal(request.Params.TagUuids, expectedPatterns) {
				t.Errorf("unexpected volume create request: %+v", request)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.Header().Set("Location", "/zstack/v1/api-jobs/synthetic-volume")
			w.WriteHeader(http.StatusAccepted)
		case r.Method == http.MethodGet && r.URL.Path == "/zstack/v1/api-jobs/synthetic-volume":
			jobs.Add(1)
			size.Store(8 << 30)
			if wrongCreationSize.Load() {
				size.Store(16 << 30)
			}
			inventory()
		case r.Method == http.MethodPost && r.URL.Path == volumes+"/"+id+"/vm-instances/"+firstVM:
			writes.Add(1)
			owner.Store(firstVM)
			inventory()
		case r.Method == http.MethodPut && r.URL.Path == volumes+"/data/resize/"+id+"/actions":
			writes.Add(1)
			var update struct {
				ResizeDataVolume struct{ Size int64 }
			}
			if err := json.NewDecoder(r.Body).Decode(&update); err != nil || update.ResizeDataVolume.Size != expectedResize.Load() {
				t.Errorf("unexpected volume resize body: %+v", update)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			size.Store(update.ResizeDataVolume.Size)
			inventory()
		case r.Method == http.MethodDelete && r.URL.Path == volumes+"/"+id+"/vm-instances":
			if r.URL.Query().Get("vmUuid") != firstVM || owner.Load() != firstVM {
				t.Error("detach omitted the selected owner")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			writes.Add(1)
			owner.Store("")
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodDelete && r.URL.Path == volumes+"/"+id:
			writes.Add(1)
			if r.URL.Query().Get("deleteMode") != "Permissive" || owner.Load() != "" || status.Load() == "Deleted" {
				t.Error("invalid data volume deletion scope, state or mode")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			status.Store("Deleted")
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPut && r.URL.Path == volumes+"/"+id+"/actions":
			writes.Add(1)
			var change map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&change); err != nil || len(change) != 1 || status.Load() != "Deleted" || owner.Load() != "" {
				t.Error("invalid deleted volume action")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			switch {
			case string(change["recoverDataVolume"]) == "{}":
				status.Store(recoveryStatus.Load())
				inventory()
			case string(change["expungeDataVolume"]) == "{}":
				if !retainOnExpunge.Load() {
					size.Store(0)
				}
				w.WriteHeader(http.StatusNoContent)
			default:
				t.Error("unexpected deleted volume action")
				w.WriteHeader(http.StatusBadRequest)
			}
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "storage", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "storage", "-o", "json", "--error-format", "json"}, args...)...)
	}
	create := func(flags ...string) result {
		return run(append([]string{"create", "volume", "data-one", "--size", "8GiB",
			"--resource-uuid", id, "--primary-storage", storage, "--host", host}, flags...)...)
	}
	run("create", "volume", "data-one", "--size", "8GiB", "--resource-uuid", id, "--primary-storage", storage, "--yes").
		diagnostic(t, 5, "conflict")
	create("--host", foreign, "--yes").diagnostic(t, 5, "conflict")
	create().diagnostic(t, 2, "invalid_arguments")
	create("--dry-run").check(t, 0)
	create("--uuid-only").diagnostic(t, 2, "invalid_arguments")
	create("--uuid-only", "--dry-run", "-o", "table").diagnostic(t, 2, "invalid_arguments")
	create("--tag", "a-name", "--dry-run").diagnostic(t, 2, "invalid_arguments")
	create("--tag", pattern+","+pattern, "--dry-run").diagnostic(t, 2, "invalid_arguments")
	create("--tag="+tokenTag, "--dry-run").diagnostic(t, 5, "conflict")
	create("--user-tag=", "--dry-run").diagnostic(t, 2, "invalid_arguments")
	create("--system-tag", "localStorage::hostUuid::"+host, "--dry-run").diagnostic(t, 2, "invalid_arguments")
	tagOptions := []string{"--tag", pattern, "--user-tag", `"synthetic ""owner,stage"""`, "--system-tag", "volume::fastCreate"}
	create(append(slices.Clone(tagOptions), "--dry-run")...).check(t, 0)
	checkExactVolumeResult := func(t *testing.T, result result, expectedStatus, expectedUUID string) {
		t.Helper()
		result.check(t, 0)
		var fields map[string]string
		fieldCount := 3
		if expectedUUID != "" {
			fieldCount++
		}
		if err := json.Unmarshal([]byte(result.out), &fields); err != nil || len(fields) != fieldCount ||
			fields["operation"] != "create-volume" || fields["targetUuid"] != id ||
			fields["uuid"] != expectedUUID || fields["status"] != expectedStatus {
			t.Fatalf("unexpected fixed volume result: %+v", result)
		}
	}
	checkExactVolumeResult(t, create("--uuid-only", "--dry-run"), "skipped", "")
	if writes.Load() != 0 {
		t.Fatal("volume preview sent a write")
	}
	checkExactVolumeResult(t, create("--uuid-only", "--yes"), "succeeded", id)
	create("--yes").diagnostic(t, 5, "conflict")
	run("instance", "attach-volume", firstVM, "--volume", id, "--uuid-only", "--yes", "--fields", "uuid").
		diagnostic(t, 2, "invalid_arguments")
	run("instance", "attach-volume", firstVM, "--volume", id, "--uuid-only", "--yes", "-o", "table", "--fields", "unknown").
		diagnostic(t, 2, "invalid_arguments")
	run("instance", "attach-volume", firstVM, "--volume", id, "--uuid-only", "--dry-run", "-o", "table", "--fields", "uuid,vmUuid,operationStatus").
		checkActionTable(t, "UUID VM UUID OPERATION STATUS", id+" "+firstVM+" skipped")
	run("instance", "attach-volume", firstVM, "--volume", id, "--uuid-only", "--yes", "-o", "table", "--fields", "operationStatus,uuid,status").
		checkActionTable(t, "OPERATION STATUS UUID STATUS", "succeeded "+id+" Ready")
	detail := run("describe", "volume", id, "--uuid-only")
	detail.check(t, 0)
	if !strings.Contains(detail.out, `"kind": "volume"`) ||
		!strings.Contains(detail.out, `"sizeBytes": 8589934592`) ||
		!strings.Contains(detail.out, `"primaryStorage":`) || !strings.Contains(detail.out, `"instance":`) {
		t.Fatalf("invalid volume details: %+v", detail)
	}
	run("volume", "attach", id, "--instance", firstVM, "--uuid-only", "--yes").check(t, 0)
	run("volume", "attach", id, "--instance", secondVM, "--uuid-only", "--yes").diagnostic(t, 5, "conflict")
	run("delete", "volume", id, "--yes").diagnostic(t, 5, "conflict")
	run("volume", "resize", rootID, "--size", "16G", "--yes").diagnostic(t, 5, "conflict")
	run("volume", "resize", id, "--size", "7G", "--yes").diagnostic(t, 5, "conflict")
	run("volume", "resize", id, "--size", "999999999999999999P", "--yes").diagnostic(t, 2, "invalid_arguments")
	resized := run("volume", "resize", id, "--size", "16G", "--yes")
	resized.check(t, 0)
	if !strings.Contains(resized.out, `"sizeBytes": 17179869184`) || writes.Load() != 3 || jobs.Load() != 1 {
		t.Fatalf("wrong storage readback or write count: %+v, writes=%d jobs=%d", resized, writes.Load(), jobs.Load())
	}
	run("volume", "detach", id, "--instance", secondVM, "--yes").diagnostic(t, 5, "conflict")
	run("volume", "detach", id, "--instance", firstVM, "--dry-run").check(t, 0)
	detached := run("instance", "detach-volume", firstVM, "--volume", id, "--uuid-only", "--yes")
	detached.check(t, 0)
	if !strings.Contains(detached.out, `"attached": "No"`) || !strings.Contains(detached.out, `"sizeBytes": 17179869184`) {
		t.Fatalf("detachment did not preserve the volume: %s", detached.out)
	}
	run("volume", "detach", id, "--instance", firstVM, "--yes").check(t, 0)
	if writes.Load() != 4 || owner.Load() != "" || size.Load() != 16<<30 {
		t.Fatalf("detachment had an unexpected side effect or repeated: writes=%d, size=%d", writes.Load(), size.Load())
	}
	run("expunge", "volume", id, "--dry-run").diagnostic(t, 5, "conflict")
	run("volume", "recover", id, "--yes").diagnostic(t, 5, "conflict")
	run("delete", "volume", id, "--uuid-only").diagnostic(t, 2, "invalid_arguments")
	run("delete", "volume", id, "--uuid-only", "--dry-run").check(t, 0)
	run("delete", "volume", id, "--uuid-only", "--yes").check(t, 0)
	run("delete", "volume", id, "--yes").check(t, 0)
	recovered := run("volume", "recover", id, "--yes")
	recovered.check(t, 0)
	if !strings.Contains(recovered.out, `"status": "NotInstantiated"`) || writes.Load() != 6 {
		t.Fatalf("unexpected deletion or recovery result: %s, writes=%d", recovered.out, writes.Load())
	}
	run("delete", "volume", id, "--yes").check(t, 0)
	retainOnExpunge.Store(true)
	unknown := run("expunge", "volume", id, "--uuid-only", "--yes")
	unknown.check(t, 5)
	if !strings.Contains(unknown.out, `"outcome": "unknown"`) ||
		!strings.Contains(unknown.err, `"phase":"resource"`) || writes.Load() != 8 {
		t.Fatalf("missing expunge readback safeguard: %s, writes=%d", unknown.out, writes.Load())
	}
	retainOnExpunge.Store(false)
	run("expunge", "volume", id, "--uuid-only", "--dry-run").check(t, 0)
	run("expunge", "volume", id, "--uuid-only", "--yes").check(t, 0)
	run("volume", "recover", id, "--yes").diagnostic(t, 4, "not_found")

	t.Run("PowerShell data volume pipeline with the CLI and SDK", func(t *testing.T) {
		size.Store(0)
		status.Store("Ready")
		recoveryStatus.Store("Ready")
		expectedResize.Store(16<<30 + 1<<29)
		requestTags.Store(true)
		defer requestTags.Store(false)
		requestOffering.Store(true)
		defer requestOffering.Store(false)
		runPowerShellIntegration(t, dir, "RealStorage.ps1", "-Endpoint", server.URL, "-Id", id,
			"-VmId", firstVM, "-PrimaryStorageId", storage, "-HostId", host, "-TagId", pattern,
			"-DiskOfferingId", offering, "-OtherVmId", secondVM)
		if writes.Load() != 15 || jobs.Load() != 2 || owner.Load() != "" || size.Load() != expectedResize.Load() || status.Load() != "Ready" {
			t.Fatalf("unexpected PowerShell data volume result: writes=%d jobs=%d size=%d",
				writes.Load(), jobs.Load(), size.Load())
		}
		if tagReads.Load() < 2 {
			t.Fatal("the PowerShell creation returned before the tag binding became visible")
		}
	})
	t.Run("exact offering capacity is verified before reporting volume creation", func(t *testing.T) {
		size.Store(0)
		status.Store("Ready")
		requestOffering.Store(true)
		offered := func() result {
			return run("create", "volume", "data-one", "--resource-uuid", id, "--disk-offering", offering,
				"--primary-storage", storage, "--host", host, "--uuid-only", "--yes")
		}
		wrongCreationSize.Store(true)
		beforeWrites, beforeJobs := writes.Load(), jobs.Load()
		failed := offered()
		failed.diagnostic(t, 5, "conflict")
		if !strings.Contains(failed.err, `"phase":"resource"`) ||
			writes.Load() != beforeWrites+1 || jobs.Load() != beforeJobs+1 {
			t.Fatalf("expected one volume submission and a readback failure: %+v", failed)
		}
		run("delete", "volume", id, "--uuid-only", "--yes").check(t, 0)
		run("expunge", "volume", id, "--uuid-only", "--yes").check(t, 0)
		status.Store("Ready")
		wrongCreationSize.Store(false)
		checkExactVolumeResult(t, offered(), "succeeded", id)
		run("delete", "volume", id, "--uuid-only", "--yes").check(t, 0)
		run("expunge", "volume", id, "--uuid-only", "--yes").check(t, 0)
	})
	t.Run("a missing literal tag returns an unconfirmed outcome without a retry", func(t *testing.T) {
		status.Store("Ready")
		requestOffering.Store(false)
		requestTags.Store(true)
		omitUserTag.Store(true)
		beforeWrites, beforeJobs := writes.Load(), jobs.Load()
		failed := create(append(slices.Clone(tagOptions), "--yes")...)
		failed.check(t, 5)
		if !strings.Contains(failed.out, `"outcome": "unknown"`) || !strings.Contains(failed.out, id) ||
			!strings.Contains(failed.err, `"phase":"resource"`) ||
			writes.Load() != beforeWrites+1 || jobs.Load() != beforeJobs+1 || tagReads.Load() != 1 {
			t.Fatalf("expected one submission and an unconfirmed tag result: %+v", failed)
		}
		run("delete", "volume", id, "--uuid-only", "--yes").check(t, 0)
		run("expunge", "volume", id, "--uuid-only", "--yes").check(t, 0)
	})
	t.Run("an unsettled pattern exhausts the deadline without a repeat write", func(t *testing.T) {
		status.Store("Ready")
		omitUserTag.Store(false)
		omitPattern.Store(true)
		beforeWrites, beforeJobs := writes.Load(), jobs.Load()
		failed := create(append(slices.Clone(tagOptions), "--uuid-only", "--yes", "--request-timeout", "1s")...)
		failed.diagnostic(t, 6, "timeout")
		if !strings.Contains(failed.err, `"phase":"resource"`) ||
			writes.Load() != beforeWrites+1 || jobs.Load() != beforeJobs+1 || tagReads.Load() < 2 {
			t.Fatalf("expected a bounded readback with a single write: %+v", failed)
		}
		run("delete", "volume", id, "--uuid-only", "--yes").check(t, 0)
		run("expunge", "volume", id, "--uuid-only", "--yes").check(t, 0)
	})
}
