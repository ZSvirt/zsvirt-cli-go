package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestImageStorageLifecycleCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		api     = "/zstack/v1/"
		id      = "93000000000000000000000000000001"
		first   = "93000000000000000000000000000002"
		second  = "93000000000000000000000000000003"
		foreign = "93000000000000000000000000000004"
		source  = "https://example.test/example.iso?ticket=synthetic-private-ticket"
	)
	type row map[string]any
	var mu sync.Mutex
	var image row
	copies := map[string]string{}
	var ignoreDelete, disconnected bool
	var moveInferredCopy bool
	var copyStateOnStoreRead string
	var disconnectStoreRead int
	var ignoreSync bool
	var writes, polls, syncPolls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		send := func(value row) { _ = json.NewEncoder(w).Encode(value) }
		current := func() row {
			if image == nil {
				return nil
			}
			refs, status := []row{}, "Deleted"
			for _, bs := range []string{first, second} {
				if state := copies[bs]; state != "" {
					refs = append(refs, row{"imageUuid": id, "backupStorageUuid": bs, "status": state, "installPath": "synthetic-private-path"})
					if state == "Ready" {
						status = "Ready"
					}
				}
			}
			image["backupStorageRefs"], image["status"] = refs, status
			return image
		}
		detail := func(value row) {
			if value == nil {
				send(row{"inventories": []row{}})
			} else {
				send(row{"inventory": value})
			}
		}
		if r.Method != http.MethodGet {
			writes++
		}
		switch r.Method + " " + r.URL.Path {
		case "GET " + api + "images/" + id:
			detail(current())
		case "GET " + api + "images":
			send(row{"inventories": []row{current()}})
		case "GET " + api + "backup-storage/" + first, "GET " + api + "backup-storage/" + second, "GET " + api + "backup-storage/" + foreign:
			parts := strings.Split(r.URL.Path, "/")
			status := "Connected"
			if disconnected {
				status = "Disconnected"
			}
			if disconnectStoreRead > 0 {
				disconnectStoreRead--
				if disconnectStoreRead == 0 {
					status = "Disconnected"
				}
			}
			if moveInferredCopy {
				delete(copies, first)
				copies[second] = "Ready"
				moveInferredCopy = false
			}
			if copyStateOnStoreRead != "" {
				copies[first] = copyStateOnStoreRead
				copyStateOnStoreRead = ""
			}
			detail(row{"uuid": parts[len(parts)-1], "status": status, "availableCapacity": 10 << 30, "type": "ImageStoreBackupStorage"})
		case "POST " + api + "images":
			var request struct{ Params row }
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
			}
			p := request.Params
			storages, _ := p["backupStorageUuids"].([]any)
			if p["resourceUuid"] != id || p["name"] != "example-image" || p["url"] != source ||
				p["format"] != "iso" || p["mediaType"] != "ISO" || p["virtio"] != true ||
				!slices.Equal(storages, []any{first, second}) {
				t.Error("image import did not preserve its exact parameters or scope")
			}
			image = row{"uuid": id, "name": p["name"], "virtio": true, "system": false, "url": source,
				"format": p["format"], "mediaType": p["mediaType"], "architecture": p["architecture"], "size": 7200000}
			w.Header().Set("Location", api+"api-jobs/example-image")
			w.WriteHeader(http.StatusAccepted)
		case "GET " + api + "api-jobs/example-image":
			polls++
			copies[first], copies[second] = "Ready", "Ready"
			detail(current())
		case "PUT " + api + "backup-storage/image-store/" + first + "/actions":
			var request map[string]row
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request) != 1 ||
				request["syncImage"] == nil || len(request["syncImage"]) != 0 {
				t.Error("metadata sync did not identify the ImageStore action")
			}
			w.Header().Set("Location", api+"api-jobs/example-sync")
			w.WriteHeader(http.StatusAccepted)
		case "GET " + api + "api-jobs/example-sync":
			syncPolls++
			if !ignoreSync && copies[first] == "" {
				copies[first] = "Ready"
			}
			send(row{})
		case "PUT " + api + "images/" + id + "/actions":
			var request map[string]row
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
			}
			if p := request["updateImage"]; p != nil {
				if p["name"] != "renamed-image" || p["virtio"] != false || p["description"] != "" {
					t.Error("image update lost an explicit false or empty description")
				}
				image["name"], image["virtio"], image["description"] = p["name"], p["virtio"], p["description"]
				detail(current())
				return
			}
			if p := request["recoverImage"]; p != nil {
				ids, _ := p["backupStorageUuids"].([]any)
				if !slices.Equal(ids, []any{first}) || copies[first] != "Deleted" {
					t.Error("recovery did not pin the Deleted copy")
				}
				copies[first] = "Ready"
				detail(current())
				return
			}
			if p := request["expungeImage"]; p != nil {
				ids, _ := p["backupStorageUuids"].([]any)
				if len(ids) != 1 {
					t.Error("permanent removal did not pin a single storage")
					break
				}
				target, _ := ids[0].(string)
				if copies[target] != "Deleted" {
					t.Error("permanent removal selected a live copy")
				}
				delete(copies, target)
				if len(copies) == 0 {
					image = nil
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}
			t.Error("unexpected image action")
		case "DELETE " + api + "images/" + id:
			query := r.URL.Query()
			targets := query["backupStorageUuids"]
			if len(targets) != 1 || query.Get("deleteMode") != "Permissive" {
				t.Error("image deletion used an unexpected scope or mode")
				break
			}
			if !ignoreDelete {
				copies[targets[0]] = "Deleted"
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected image route: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "image", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "image", "-o", "json", "--error-format", "json"}, args...)...)
	}
	spec := filepath.Join(dir, "image.yaml")
	content := fmt.Sprintf("kind: Image\nmetadata:\n  name: example-image\n  uuid: %s\nspec:\n  url: %q\n  imageStorageName: [%s, %s]\n  mediaType: ISO\n  virtio: true\n", id, source, second, first)
	if err := os.WriteFile(spec, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	disconnected = true
	mu.Unlock()
	run("create", "image", "--file", spec, "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	disconnected = false
	mu.Unlock()
	preview := run("create", "image", "--file", spec, "--dry-run")
	preview.check(t, 0)
	groupPreview := run("create", "--dry-run", "-f", spec, "image", "--verbose")
	if groupPreview != preview {
		t.Fatalf("the group flags changed file-based image preview: %+v", groupPreview)
	}
	created := run("create", "image", "--file", spec, "--yes")
	created.check(t, 0)
	updated := run("update", "image", id, "--name", "renamed-image", "--description", "", "--virtio=false", "--yes")
	updated.check(t, 0)
	listed := run("get", "images", "--fields", "uuid,backupStorageStates")
	listed.check(t, 0)
	for _, output := range []result{preview, created, updated, listed} {
		if strings.Contains(output.out+output.err, "synthetic-private") {
			t.Fatal("image output leaked a source URL or storage path")
		}
		if !strings.Contains(output.out, first) || !strings.Contains(output.out, second) {
			t.Fatal("image result omitted requested backup storage scope")
		}
	}
	run("image", "sync", id, "--yes").diagnostic(t, 5, "conflict")
	run("image", "sync", id, "--image-storage=", "--yes").diagnostic(t, 2, "invalid_arguments")
	run("image", "sync", id, "--image-storage", first, "--yes", "--fields", "scope").diagnostic(t, 2, "invalid_arguments")
	run("image", "sync", id, "--image-storage", first, "--dry-run", "-o", "table", "--fields", "imageStoreUuid,scope,operationStatus").
		checkActionTable(t, "IMAGE STORE UUID SCOPE OPERATION STATUS", first+" all image metadata on this ImageStore skipped")
	mu.Lock()
	delete(copies, second)
	moveInferredCopy = true
	mu.Unlock()
	run("image", "sync", id, "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	disconnectStoreRead = 2
	mu.Unlock()
	run("image", "sync", id, "--image-storage", first, "--yes").diagnostic(t, 5, "conflict")
	sync := run("image", "sync", id, "--image-storage", first, "--yes", "-o", "table", "--fields", "uuid,scope,operationStatus")
	sync.checkActionTable(t, "UUID SCOPE OPERATION STATUS", id+" all image metadata on this ImageStore succeeded")
	if !strings.Contains(sync.out, "all image metadata on this ImageStore") {
		t.Fatal("sync did not report its storage-wide scope")
	}
	t.Run("sync rejects existing non-ready copies and changed explicit targets", func(t *testing.T) {
		mu.Lock()
		beforeWrites, beforePolls := writes, syncPolls
		copies[first] = "Deleted"
		mu.Unlock()
		rejected := run("image", "sync", id, "--image-storage", first, "--yes")
		rejected.diagnostic(t, 5, "conflict")
		if !strings.Contains(rejected.err, "image recover") || strings.Contains(rejected.out, "unknown") {
			t.Fatal("a deleted copy should direct the caller to recovery without submitting a sync")
		}
		mu.Lock()
		copies[first] = "Downloading"
		mu.Unlock()
		run("image", "sync", id, "--image-storage", first, "--dry-run").diagnostic(t, 5, "conflict")
		mu.Lock()
		copies[first] = "Ready"
		copyStateOnStoreRead = "Deleted"
		mu.Unlock()
		run("image", "sync", id, "--image-storage", first, "--yes").diagnostic(t, 5, "conflict")
		mu.Lock()
		defer mu.Unlock()
		if writes != beforeWrites || syncPolls != beforePolls || copies[first] != "Deleted" {
			t.Fatal("an ineligible or changed target reached the whole-store sync action")
		}
		copies[first] = "Ready"
	})
	t.Run("sync reports a successful task without the selected copy as unknown", func(t *testing.T) {
		mu.Lock()
		delete(copies, first)
		ignoreSync = true
		beforeWrites, beforePolls := writes, syncPolls
		mu.Unlock()
		unverified := run("image", "sync", id, "--image-storage", first, "--yes")
		unverified.check(t, 5)
		if !strings.Contains(unverified.out, `"outcome": "unknown"`) || !strings.Contains(unverified.err, `"phase":"resource"`) {
			t.Fatal("an empty terminal task did not require independent image readback")
		}
		mu.Lock()
		defer mu.Unlock()
		if writes != beforeWrites+1 || syncPolls != beforePolls+1 {
			t.Fatal("an unknown synchronization did not submit and poll exactly once")
		}
		ignoreSync = false
		copies[first] = "Ready"
	})
	run("expunge", "image", id, "--backup-storage", first, "--yes").diagnostic(t, 5, "conflict")
	run("delete", "image", id, "--backup-storage", foreign, "--yes").diagnostic(t, 5, "conflict")
	run("delete", "image", id, "--backup-storage", first, "--yes").check(t, 0)
	run("image", "recover", id, "--backup-storage", first, "--yes", "-o", "table", "--fields", "uuid,operationStatus").
		checkActionTable(t, "UUID OPERATION STATUS", id+" succeeded")
	run("image", "recover", id, "--backup-storage", first, "--yes").check(t, 0)
	run("delete", "image", id, "--backup-storage", first, "--yes").check(t, 0)
	partial := run("expunge", "image", id, "--backup-storage", first, "--yes")
	partial.check(t, 0)
	if !strings.Contains(partial.out, second) || !strings.Contains(partial.out, "Ready") {
		t.Fatal("permanent removal did not preserve the unselected copy")
	}
	mu.Lock()
	ignoreDelete = true
	mu.Unlock()
	unknown := run("delete", "image", id, "--yes")
	unknown.check(t, 5)
	if !strings.Contains(unknown.out, `"outcome": "unknown"`) {
		t.Fatal("stale image copy status was reported as successful")
	}
	mu.Lock()
	ignoreDelete = false
	mu.Unlock()
	run("delete", "image", id, "--yes").check(t, 0)
	run("expunge", "image", id, "--yes").check(t, 0)
	mu.Lock()
	defer mu.Unlock()
	if writes != 11 || polls != 1 || syncPolls != 2 || image != nil || len(copies) != 0 {
		t.Fatalf("unexpected image lifecycle state: writes=%d image polls=%d sync polls=%d remaining=%d", writes, polls, syncPolls, len(copies))
	}
}

func TestDataVolumeImageTemplatesCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		api      = "/zstack/v1/"
		volume   = "94000000000000000000000000000001"
		snapshot = "94000000000000000000000000000002"
		tree     = "94000000000000000000000000000003"
		storage  = "94000000000000000000000000000004"
		first    = "94000000000000000000000000000005"
		second   = "94000000000000000000000000000006"
		third    = "94000000000000000000000000000007"
		vm       = "94000000000000000000000000000008"
	)
	type row map[string]any
	images := map[string]row{}
	var mu sync.Mutex
	var writes, polls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		send := func(doc row) { _ = json.NewEncoder(w).Encode(doc) }
		detail := func(value row) { send(row{"inventory": value}) }
		switch r.Method + " " + r.URL.Path {
		case "GET " + api + "volumes/" + volume:
			attached := vm
			if images[third] != nil {
				attached = ""
			}
			detail(row{"uuid": volume, "state": "Enabled", "status": "Ready", "size": 9007199254740993,
				"vmInstanceUuid": attached, "primaryStorageUuid": storage})
		case "GET " + api + "volume-snapshots/" + snapshot:
			detail(row{"uuid": snapshot, "volumeUuid": volume, "treeUuid": tree, "state": "Enabled", "status": "Ready"})
		case "GET " + api + "backup-storage/" + storage:
			detail(row{"uuid": storage, "availableCapacity": 10 << 30, "status": "Connected"})
		case "GET " + api + "images/" + first, "GET " + api + "images/" + second, "GET " + api + "images/" + third:
			id := strings.TrimPrefix(r.URL.Path, api+"images/")
			if image := images[id]; image != nil {
				detail(image)
			} else {
				send(row{"inventories": []row{}})
			}
		case "POST " + api + "images/data-volume-templates/from/volumes/" + volume,
			"POST " + api + "images/data-volume-templates/from/volume-snapshots/" + snapshot:
			writes++
			var request struct {
				Params     row
				SystemTags []string
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
			}
			p := request.Params
			id, _ := p["resourceUuid"].(string)
			copies, _ := p["backupStorageUuids"].([]any)
			isSnapshot := strings.Contains(r.URL.Path, "/volume-snapshots/")
			if p["name"] != "data-template" || !(id == first || id == second || id == third) ||
				isSnapshot != (id == second) || isSnapshot && !slices.Equal(copies, []any{storage}) ||
				!isSnapshot && len(copies) != 0 || !slices.Equal(request.SystemTags, []string{"synthetic::test"}) {
				t.Error("template request used the wrong source, storage or metadata")
			}
			images[id] = row{"uuid": id, "name": p["name"], "mediaType": "DataVolumeTemplate", "status": "Ready",
				"backupStorageRefs": []row{{"imageUuid": id, "backupStorageUuid": storage, "status": "Ready"}}}
			w.Header().Set("Location", api+"api-jobs/"+id)
			w.WriteHeader(http.StatusAccepted)
		case "GET " + api + "api-jobs/" + first, "GET " + api + "api-jobs/" + second, "GET " + api + "api-jobs/" + third:
			polls++
			detail(images[strings.TrimPrefix(r.URL.Path, api+"api-jobs/")])
		default:
			t.Errorf("unexpected template route: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "image", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(operation, source, id string, args ...string) result {
		base := []string{"--context", "image", "-o", "json", "--error-format", "json",
			"image", operation, source, "--uuid-only", "--resource-uuid", id, "--name", "data-template",
			"--system-tag", "synthetic::test"}
		return binary("", append(base, args...)...)
	}
	run("create-from-snapshot", snapshot, second, "--require-backup-storage=false", "--yes").diagnostic(t, 2, "invalid_arguments")
	run("create-from-volume", volume, first, "--require-backup-storage", "--yes").diagnostic(t, 2, "invalid_arguments")
	preview := run("create-from-volume", volume, first, "--dry-run")
	preview.check(t, 0)
	if !strings.Contains(preview.out, `"automaticBackupStorage": true`) {
		t.Fatal("preview omitted automatic backup storage selection")
	}
	run("create-from-volume", volume, first, "--yes").check(t, 0)
	run("create-from-snapshot", snapshot, second, "--backup-storage", storage, "--yes", "-o", "table", "--fields", "uuid,sourceUuid,mediaType,operationStatus").
		checkActionTable(t, "UUID SOURCE UUID MEDIA TYPE OPERATION STATUS", second+" "+snapshot+" DataVolumeTemplate succeeded")
	unknown := run("create-from-volume", volume, third, "--yes")
	unknown.check(t, 5)
	if !strings.Contains(unknown.out, `"outcome": "unknown"`) {
		t.Fatal("a changed source volume was reported as successful")
	}
	mu.Lock()
	defer mu.Unlock()
	if writes != 3 || polls != 3 || len(images) != 3 {
		t.Fatalf("expected one write and one receipt poll per template: writes=%d polls=%d", writes, polls)
	}
}
