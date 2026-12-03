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

func TestStorageLifecycleCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		api         = "/zstack/v1/"
		local       = "95000000000000000000000000000001"
		nfs         = "95000000000000000000000000000002"
		imageStore  = "95000000000000000000000000000003"
		zoneA       = "95000000000000000000000000000004"
		zoneB       = "95000000000000000000000000000005"
		clusterA    = "95000000000000000000000000000006"
		clusterB    = "95000000000000000000000000000007"
		foreign     = "95000000000000000000000000000008"
		privatePath = "/synthetic-storage-path"
		privateSSH  = "synthetic-storage-credential"
		privateHost = "synthetic-storage.example.test"
	)
	type row map[string]any
	var mu sync.Mutex
	stores := map[string]row{}
	jobs := map[string]row{}
	writes := map[string]int{}
	var requests int
	var blockDetach, volumeUse, backupUse, rejectImage bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		requests++
		w.Header().Set("Content-Type", "application/json")
		send := func(data row) { _ = json.NewEncoder(w).Encode(data) }
		detail := func(data row) {
			if data == nil {
				send(row{"inventories": []row{}})
			} else {
				send(row{"inventory": data})
			}
		}
		route := strings.TrimPrefix(r.URL.Path, api)
		parts := strings.Split(route, "/")
		if r.Method != http.MethodGet {
			writes[r.Method+" "+route]++
		}
		switch r.Method {
		case http.MethodGet:
			switch parts[0] {
			case "zones":
				if len(parts) == 2 && (parts[1] == zoneA || parts[1] == zoneB) {
					detail(row{"uuid": parts[1], "name": "example-zone"})
					return
				}
			case "clusters":
				if len(parts) == 2 && slices.Contains([]string{clusterA, clusterB, foreign}, parts[1]) {
					zone := zoneA
					if parts[1] == foreign {
						zone = zoneB
					}
					detail(row{"uuid": parts[1], "zoneUuid": zone})
					return
				}
			case "primary-storage":
				if len(parts) == 1 {
					q := r.URL.Query()
					filter := q.Get("q")
					id := strings.TrimPrefix(filter, "uuid=")
					if filter != "uuid="+id || !slices.Contains([]string{local, nfs}, id) || q.Get("replyWithCount") != "true" {
						t.Error("expected an exact primary storage readback query")
					}
					rows := []row{}
					if value := stores[id]; value != nil {
						rows = append(rows, value)
					}
					send(row{"inventories": rows, "total": len(rows)})
					return
				}
			case "backup-storage":
				if len(parts) == 2 && parts[1] == imageStore {
					detail(stores[parts[1]])
					return
				}
			case "api-jobs":
				if len(parts) == 2 && jobs[parts[1]] != nil {
					detail(jobs[parts[1]])
					return
				}
			case "volumes", "volume-snapshots", "images", "volume-backups":
				q := r.URL.Query()
				filter := q.Get("q")
				primary := parts[0] == "volumes" || parts[0] == "volume-snapshots"
				if q.Get("count") != "true" ||
					(primary && filter != "primaryStorageUuid="+nfs && filter != "primaryStorageUuid="+local) ||
					(!primary && filter != "backupStorage.uuid="+imageStore) {
					t.Error("storage dependency preflight used an unexpected filter")
				}
				total := 0
				if parts[0] == "volumes" && volumeUse || parts[0] == "volume-backups" && backupUse {
					total = 1
				}
				send(row{"total": total})
				return
			}
		case http.MethodPost:
			var request row
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
			}
			p, _ := request["params"].(map[string]any)
			switch route {
			case "primary-storage/local-storage", "primary-storage/nfs", "backup-storage/image-store":
				id, kind, attach, address := local, "LocalStorage", "attachedClusterUuids", privatePath
				if route == "primary-storage/nfs" {
					id, kind, address = nfs, "NFS", "nfs.example.test:"+privatePath
				}
				if route == "backup-storage/image-store" {
					id, kind, attach = imageStore, "ImageStoreBackupStorage", "attachedZoneUuids"
					if p["hostname"] != privateHost || p["username"] != "root" || p["password"] != privateSSH || p["sshPort"] != float64(2222) || p["importImages"] != true {
						t.Error("ImageStore creation lost connection parameters")
					}
					if rejectImage {
						w.WriteHeader(http.StatusForbidden)
						send(row{"error": row{"details": privateSSH + " " + privatePath}})
						return
					}
				} else if p["zoneUuid"] != zoneA {
					t.Error("primary storage creation lost its exact Zone")
				}
				if p["resourceUuid"] != id || p["type"] != kind || p["url"] != address {
					t.Error("storage creation used incorrect metadata")
				}
				value := row{"uuid": id, "url": address, "name": p["name"], "type": kind, "status": "Connected", attach: []string{}}
				if id != imageStore {
					value["zoneUuid"] = zoneA
				} else {
					value["hostname"], value["password"] = privateHost, privateSSH
				}
				stores[id], jobs[id] = value, row{"uuid": id}
				w.Header().Set("Location", api+"api-jobs/"+id)
				w.WriteHeader(http.StatusAccepted)
				return
			}
			if len(parts) == 4 && p != nil && stores[parts[3]] != nil {
				attach := "attachedClusterUuids"
				if parts[0] == "zones" && parts[2] == "backup-storage" {
					attach = "attachedZoneUuids"
				} else if parts[0] != "clusters" || parts[2] != "primary-storage" {
					break
				}
				value := stores[parts[3]]
				value[attach] = append(value[attach].([]string), parts[1])
				detail(row{"uuid": parts[3]})
				return
			}
		case http.MethodPut:
			if len(parts) == 3 && parts[2] == "actions" && stores[parts[1]] != nil {
				var request map[string]row
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Error(err)
				}
				wrapper := "updatePrimaryStorage"
				if parts[0] == "backup-storage" {
					wrapper = "updateBackupStorage"
				}
				updates := request[wrapper]
				if updates == nil {
					t.Error("storage update used the wrong action wrapper")
				}
				for k, v := range updates {
					stores[parts[1]][k] = v
				}
				detail(row{"uuid": parts[1]})
				return
			}
		case http.MethodDelete:
			if len(parts) == 4 && stores[parts[3]] != nil {
				if !blockDetach {
					field := "attachedClusterUuids"
					if parts[0] == "zones" && parts[2] == "backup-storage" {
						field = "attachedZoneUuids"
					} else if parts[0] != "clusters" || parts[2] != "primary-storage" {
						t.Error("unexpected storage detach route")
					}
					value := stores[parts[3]]
					value[field] = slices.DeleteFunc(value[field].([]string), func(id string) bool { return id == parts[1] })
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}
			if len(parts) == 2 && stores[parts[1]] != nil {
				if r.URL.Query().Get("deleteMode") != "Permissive" {
					t.Error("storage deletion used an unexpected mode")
				}
				delete(stores, parts[1])
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		t.Errorf("unexpected storage request: %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "storage", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	runWith := func(input string, args ...string) result {
		return binary(input, append([]string{"--context", "storage", "-o", "json", "--error-format", "json"}, args...)...)
	}
	run := func(args ...string) result { return runWith("", args...) }
	checkTable := func(got result, header, values string) {
		t.Helper()
		got.check(t, 0)
		lines := strings.Split(strings.TrimSpace(got.out), "\n")
		if len(lines) != 2 || strings.Join(strings.Fields(lines[0]), " ") != header ||
			strings.Join(strings.Fields(lines[1]), " ") != values {
			t.Fatalf("storage table = %q, want %q and %q", got.out, header, values)
		}
	}
	addLocal := []string{"primary-storage", "add-local", "example-local", "--url", privatePath, "--zone", zoneA, "--resource-uuid", local, "--uuid-only"}
	addNFS := []string{"primary-storage", "add-nfs", "example-nfs", "--url", "nfs.example.test:" + privatePath, "--zone", zoneA, "--resource-uuid", nfs, "--uuid-only"}
	addImage := []string{"backup-storage", "add-image-store", "example-images", "--url", privatePath, "--hostname", privateHost, "--ssh-port", "2222", "--import-images", "--resource-uuid", imageStore, "--password-stdin"}
	run(addLocal...).diagnostic(t, 2, "invalid_arguments")
	run(append(addLocal, "--type", "NFS", "--yes")...).diagnostic(t, 2, "invalid_arguments")
	mu.Lock()
	beforeFields := requests
	mu.Unlock()
	run(append(addLocal, "--fields", "uuid", "--yes")...).diagnostic(t, 2, "invalid_arguments")
	run(append(addImage, "--fields", "url", "-o", "table", "--yes")...).diagnostic(t, 2, "invalid_arguments")
	run("primary-storage", "attach-cluster", nfs, "--cluster", clusterA, "--fields", "password", "-o", "table", "--yes").diagnostic(t, 2, "invalid_arguments")
	mu.Lock()
	if requests != beforeFields {
		t.Error("invalid table fields sent storage API requests")
	}
	mu.Unlock()
	checkTable(run(append(addLocal, "--dry-run", "-o", "table", "--fields", "type,zoneUuid,uuid,operationStatus")...),
		"TYPE ZONE UUID UUID OPERATION STATUS", "LocalStorage "+zoneA+" "+local+" skipped")
	checkTable(run(append(addImage, "--dry-run", "-o", "table", "--fields", "importImages,name,operationStatus")...),
		"IMPORT IMAGES NAME OPERATION STATUS", "true example-images skipped")
	run(append(addImage, "--dry-run")...).check(t, 0)
	mu.Lock()
	if len(writes) != 0 {
		t.Error("storage preview or rejected request changed remote state")
	}
	mu.Unlock()
	first := run(append(addLocal, "--yes")...)
	first.check(t, 0)
	run(append(addLocal, "--yes")...).diagnostic(t, 5, "conflict")
	checkTable(run(append(addNFS, "--yes", "-o", "table", "--fields", "status,uuid,operationStatus")...),
		"STATUS UUID OPERATION STATUS", "Connected "+nfs+" succeeded")
	mu.Lock()
	rejectImage = true
	mu.Unlock()
	refused := runWith(privateSSH, append(addImage, "--yes")...)
	refused.check(t, 3)
	if !strings.Contains(refused.err, `"code":"authentication_failed"`) {
		t.Fatal("storage authorization failure lost its diagnostic")
	}
	mu.Lock()
	rejectImage = false
	mu.Unlock()
	images := runWith(privateSSH, append(addImage, "--yes", "-o", "table", "--fields", "type,uuid,operationStatus")...)
	checkTable(images, "TYPE UUID OPERATION STATUS", "ImageStoreBackupStorage "+imageStore+" succeeded")
	changed := run("update", "primary-storage", nfs, "--description", "", "--url", "nfs.example.test:"+privatePath+"-new", "--yes")
	changed.check(t, 0)
	checkTable(run("update", "primary-storage", nfs, "--name", "example-nfs-renamed", "--dry-run", "-o", "table", "--fields", "operation,name,uuid,operationStatus"),
		"OPERATION NAME UUID OPERATION STATUS", "update example-nfs-renamed "+nfs+" skipped")
	relabelled := run("update", "backup-storage", imageStore, "--name", "example-archive", "--yes", "-o", "table", "--fields", "operation,name,uuid,operationStatus")
	checkTable(relabelled, "OPERATION NAME UUID OPERATION STATUS", "update example-archive "+imageStore+" succeeded")
	for _, output := range []result{first, refused, images, changed, relabelled} {
		if strings.Contains(output.out+output.err, "synthetic-storage") {
			t.Fatal("storage output exposed a private address or credential")
		}
	}
	run("primary-storage", "attach-cluster", nfs, "--cluster", foreign, "--yes").diagnostic(t, 5, "conflict")
	checkTable(run("primary-storage", "attach-cluster", nfs, "--cluster", clusterA, "--yes", "-o", "table", "--fields", "clusterUuid,attachedClusterUuids,operationStatus"),
		"CLUSTER UUID ATTACHED CLUSTER UUIDS OPERATION STATUS", clusterA+" ["+clusterA+"] succeeded")
	checkTable(run("primary-storage", "attach-cluster", nfs, "--cluster", clusterA, "--yes", "-o", "table", "--fields", "clusterUuid,attachedClusterUuids,operationStatus"),
		"CLUSTER UUID ATTACHED CLUSTER UUIDS OPERATION STATUS", clusterA+" ["+clusterA+"] skipped")
	run("primary-storage", "attach-cluster", nfs, "--cluster", clusterB, "--yes").check(t, 0)
	run("delete", "primary-storage", nfs, "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	blockDetach = true
	mu.Unlock()
	unknown := run("primary-storage", "detach-cluster", nfs, "--cluster", clusterA, "--yes")
	unknown.check(t, 5)
	if !strings.Contains(unknown.out, `"outcome": "unknown"`) {
		t.Fatal("stale storage attachment was reported as successful")
	}
	mu.Lock()
	blockDetach = false
	mu.Unlock()
	detach := run("primary-storage", "detach-cluster", nfs, "--cluster", clusterA, "--yes")
	detach.check(t, 0)
	if !strings.Contains(detach.out, clusterB) {
		t.Fatal("storage detach did not retain the unrelated attachment")
	}
	checkTable(run("primary-storage", "detach-cluster", nfs, "--cluster", clusterB, "--yes", "-o", "table", "--fields", "clusterUuid,attachedClusterUuids,operationStatus"),
		"CLUSTER UUID ATTACHED CLUSTER UUIDS OPERATION STATUS", clusterB+" [] succeeded")
	mu.Lock()
	volumeUse = true
	mu.Unlock()
	run("delete", "primary-storage", nfs, "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	volumeUse = false
	mu.Unlock()
	run("delete", "primary-storage", local, "--yes").check(t, 0)
	run("delete", "primary-storage", nfs, "--yes").check(t, 0)
	checkTable(run("backup-storage", "attach-zone", imageStore, "--zone", zoneA, "--yes", "-o", "table", "--fields", "zoneUuid,attachedZoneUuids,operationStatus"),
		"ZONE UUID ATTACHED ZONE UUIDS OPERATION STATUS", zoneA+" ["+zoneA+"] succeeded")
	run("backup-storage", "attach-zone", imageStore, "--zone", zoneB, "--yes").check(t, 0)
	run("delete", "backup-storage", imageStore, "--yes").diagnostic(t, 5, "conflict")
	run("backup-storage", "detach-zone", imageStore, "--zone", zoneA, "--yes").check(t, 0)
	checkTable(run("backup-storage", "detach-zone", imageStore, "--zone", zoneB, "--yes", "-o", "table", "--fields", "zoneUuid,attachedZoneUuids,operationStatus"),
		"ZONE UUID ATTACHED ZONE UUIDS OPERATION STATUS", zoneB+" [] succeeded")
	mu.Lock()
	backupUse = true
	mu.Unlock()
	run("delete", "backup-storage", imageStore, "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	backupUse = false
	mu.Unlock()
	run("delete", "backup-storage", imageStore, "--dry-run").check(t, 0)
	run("delete", "backup-storage", imageStore, "--yes").check(t, 0)
	mu.Lock()
	defer mu.Unlock()
	if len(stores) != 0 || writes["POST clusters/"+clusterA+"/primary-storage/"+nfs] != 1 ||
		writes["DELETE clusters/"+clusterA+"/primary-storage/"+nfs] != 2 || writes["DELETE backup-storage/"+imageStore] != 1 {
		t.Fatal("storage actions retried a write or failed to clean up the expected objects")
	}
}
