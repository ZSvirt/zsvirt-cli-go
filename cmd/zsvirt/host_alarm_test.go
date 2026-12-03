package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestHostLifecycleCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		api        = "/zstack/v1/"
		id         = "96000000000000000000000000000001"
		cluster    = "96000000000000000000000000000002"
		other      = "96000000000000000000000000000003"
		zone       = "96000000000000000000000000000004"
		host       = "synthetic-hypervisor.example.test"
		newAddress = "synthetic-readdressed.example.test"
		secret     = "synthetic-ssh-secret"
	)
	passwordFile := filepath.Join(dir, "test-credential")
	if err := os.WriteFile(passwordFile, []byte(secret+"\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	type row map[string]any
	var mu sync.Mutex
	var current row
	var posts, updates, deletions, polls int
	var refused, localDisk, hasVM, staleDelete bool
	var vmArrivesAfterCheck, hostMovesAfterCheck bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		send := func(doc row) { _ = json.NewEncoder(w).Encode(doc) }
		detail := func(value row) {
			if value == nil {
				send(row{"inventories": []row{}})
			} else {
				send(row{"inventory": value})
			}
		}
		switch r.Method + " " + r.URL.Path {
		case "GET " + api + "clusters/" + cluster:
			detail(row{"uuid": cluster, "zoneUuid": zone, "hypervisorType": "KVM"})
		case "GET " + api + "clusters/" + other:
			detail(row{"uuid": other, "zoneUuid": zone, "hypervisorType": "other"})
		case "GET " + api + "hosts/" + id:
			detail(current)
		case "POST " + api + "hosts/kvm":
			posts++
			var request struct{ Params row }
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
			}
			p := request.Params
			if p["password"] != secret || p["managementIp"] != host || p["clusterUuid"] != cluster ||
				p["resourceUuid"] != id || p["username"] != "root" || p["sshPort"] != float64(22) {
				t.Error("host provisioning request lost its SSH parameters or resource identities")
			}
			if refused {
				w.WriteHeader(http.StatusForbidden)
				send(row{"error": row{"details": secret + " " + host}})
				return
			}
			current = row{"uuid": id, "name": p["name"], "description": p["description"], "managementIp": host,
				"clusterUuid": cluster, "zoneUuid": zone, "hypervisorType": "KVM", "state": "Enabled", "status": "Connected"}
			w.Header().Set("Location", api+"api-jobs/add-host")
			w.WriteHeader(http.StatusAccepted)
		case "GET " + api + "api-jobs/add-host":
			polls++
			detail(row{"uuid": id})
		case "PUT " + api + "hosts/" + id + "/actions":
			updates++
			var request map[string]row
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
			}
			update := request["updateHost"]
			if update["description"] != "" || update["managementIp"] != newAddress || update["name"] != "renamed" {
				t.Error("host update lost the metadata, including the empty description")
			}
			for field, value := range update {
				current[field] = value
			}
			detail(row{"uuid": id})
		case "GET " + api + "vm-instances", "GET " + api + "primary-storage/local-storage/resource-refs":
			if q := r.URL.Query(); q.Get("q") != "hostUuid="+id || q.Get("count") != "true" {
				t.Error("host deletion did not target exact dependencies")
			}
			total := 0
			if strings.HasSuffix(r.URL.Path, "/vm-instances") && hasVM ||
				strings.HasSuffix(r.URL.Path, "/resource-refs") && localDisk {
				total = 1
			}
			send(row{"total": total})
			if strings.HasSuffix(r.URL.Path, "/resource-refs") && vmArrivesAfterCheck {
				hasVM, vmArrivesAfterCheck = true, false
			}
			if strings.HasSuffix(r.URL.Path, "/resource-refs") && hostMovesAfterCheck {
				current["clusterUuid"], hostMovesAfterCheck = other, false
			}
		case "DELETE " + api + "hosts/" + id:
			deletions++
			if r.URL.Query().Get("deleteMode") != "Permissive" {
				t.Error("host deletion did not preserve native dependency checks")
			}
			if !staleDelete {
				current = nil
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected host route: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "host", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(input string, args ...string) result {
		return binary(input, append([]string{"--context", "host", "-o", "json", "--error-format", "json"}, args...)...)
	}
	add := []string{"host", "add-kvm", "example", "--cluster", cluster, "--management-ip", host, "--resource-uuid", id, "--description", "original"}
	run("", append(add, "--yes")...).diagnostic(t, 2, "invalid_arguments")
	run("", append(add, "--cluster", other, "--password-stdin", "--yes")...).diagnostic(t, 5, "conflict")
	preview := run("", append(add, "--password-stdin", "--dry-run")...)
	preview.check(t, 0)
	for _, field := range []string{"managementIp", "password"} {
		run("", append(add, "--password-stdin", "--yes", "-o", "table", "--fields", field)...).diagnostic(t, 2, "invalid_arguments")
	}
	checkServiceTable(t, run("", append(add, "--password-stdin", "--dry-run", "-o", "table", "--fields", "description,clusterUuid,operationStatus")...),
		"DESCRIPTION CLUSTER UUID OPERATION STATUS", "original "+cluster+" skipped")
	mu.Lock()
	if posts != 0 {
		t.Error("host previews or rejected placement performed a write")
	}
	refused = true
	mu.Unlock()
	failed := run(secret, append(add, "--password-stdin", "--yes")...)
	failed.check(t, 3)
	mu.Lock()
	refused = false
	mu.Unlock()
	added := run("", append(add, "--password-file", passwordFile, "--yes")...)
	added.check(t, 0)
	checkServiceTable(t, run("", "update", "host", id, "--name", "renamed", "--dry-run", "-o", "table", "--fields", "name,description,operationStatus"),
		"NAME DESCRIPTION OPERATION STATUS", "renamed original skipped")
	changed := run("", "update", "host", id, "--cluster", cluster, "--name", "renamed", "--management-ip", newAddress, "--description", "", "--yes", "-o", "table", "--fields", "name,clusterUuid,updateManagementIp,operationStatus")
	checkServiceTable(t, changed, "NAME CLUSTER UUID UPDATE MANAGEMENT IP OPERATION STATUS", "renamed "+cluster+" true succeeded")
	run("", "update", "host", id, "--management-ip", newAddress, "--yes").check(t, 0)
	for _, res := range []result{preview, failed, added, changed} {
		if strings.Contains(res.out+res.err, secret) || strings.Contains(res.out+res.err, host) || strings.Contains(res.out+res.err, newAddress) {
			t.Fatal("host operation displayed sensitive fields")
		}
	}
	run("", "delete", "host", id, "--cluster", other, "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	hasVM = true
	mu.Unlock()
	run("", "delete", "host", id, "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	hasVM, localDisk = false, true
	mu.Unlock()
	run("", "delete", "host", id, "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	localDisk, staleDelete, vmArrivesAfterCheck = false, true, true
	mu.Unlock()
	run("", "delete", "host", id, "--cluster", cluster, "--uuid-only", "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	if deletions != 0 || current == nil || !hasVM {
		t.Error("host deletion submitted after a VM acquired a new host reference")
	}
	hasVM, hostMovesAfterCheck = false, true
	mu.Unlock()
	run("", "delete", "host", id, "--cluster", cluster, "--uuid-only", "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	if deletions != 0 || current == nil || current["clusterUuid"] != other {
		t.Error("host deletion submitted after the host changed clusters")
	}
	current["clusterUuid"] = cluster
	mu.Unlock()
	unknown := run("", "delete", "host", id, "--yes")
	unknown.check(t, 5)
	if !strings.Contains(unknown.out, `"outcome": "unknown"`) {
		t.Fatal("stale host inventory was reported as deleted")
	}
	mu.Lock()
	staleDelete = false
	mu.Unlock()
	run("", "delete", "host", id, "--cluster", cluster, "--uuid-only", "--yes").check(t, 0)
	run("", "delete", "host", id, "--yes").diagnostic(t, 4, "not_found")
	mu.Lock()
	defer mu.Unlock()
	if posts != 2 || updates != 1 || deletions != 2 || polls != 1 || current != nil {
		t.Fatalf("unexpected host operation counts: posts=%d updates=%d deletions=%d polls=%d", posts, updates, deletions, polls)
	}
}

func TestAlarmLifecycleCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		api    = "/zstack/v1/"
		id     = "97000000000000000000000000000001"
		action = "97000000000000000000000000000002"
		other  = "97000000000000000000000000000003"
	)
	type row map[string]any
	var mu sync.Mutex
	var current row
	var posts, deletes, polls int
	var badReadback, staleDelete bool
	var emptyLabel, omitLabelValue bool
	var snsTopicAbsent, snsTopicDenied bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		send := func(doc row) { _ = json.NewEncoder(w).Encode(doc) }
		switch r.Method + " " + r.URL.Path {
		case "GET " + api + "sns/topics/" + action:
			switch {
			case snsTopicDenied:
				w.WriteHeader(http.StatusForbidden)
				send(row{"error": row{"details": "synthetic-private-notification-target"}})
			case snsTopicAbsent:
				send(row{"inventories": []row{}})
			default:
				send(row{"inventories": []row{{"uuid": action, "state": "Enabled", "name": "synthetic-private-notification-target"}}})
			}
		case "GET " + api + "zwatch/alarms/" + id:
			if current == nil {
				send(row{"inventories": []row{}})
			} else {
				send(row{"inventory": current})
			}
		case "GET " + api + "zwatch/alarms":
			if r.URL.Query().Get("q") != "name=demo" {
				t.Error("alarm name resolution queried the wrong name")
			}
			send(row{"total": 2, "inventories": []row{{"uuid": id, "name": "demo"}, {"uuid": other, "name": "demo"}}})
		case "POST " + api + "zwatch/alarms":
			posts++
			var request struct {
				Params struct {
					Name, ResourceUUID, Namespace, MetricName, ComparisonOperator, Type, EmergencyLevel string
					Threshold                                                                           *float64
					Period, RepeatInterval, RepeatCount                                                 *int
					EnableRecovery                                                                      *bool
					Labels, Actions                                                                     []row
				}
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
			}
			p := request.Params
			labelValue := other
			if emptyLabel {
				labelValue = ""
			}
			if p.Name != "demo" || p.ResourceUUID != id || p.Namespace != "ZStack/VM" || p.MetricName != "CPUIdleUtilization" ||
				p.ComparisonOperator != "LessThanOrEqualTo" || p.Type != "Average" || p.EmergencyLevel != "Important" ||
				p.Threshold == nil || *p.Threshold != 0 || p.Period == nil || *p.Period != 60 ||
				p.RepeatInterval == nil || *p.RepeatInterval != 0 || p.RepeatCount == nil || *p.RepeatCount != -1 ||
				p.EnableRecovery == nil || *p.EnableRecovery || len(p.Labels) != 1 || p.Labels[0]["key"] != "VMUuid" ||
				p.Labels[0]["value"] != labelValue || len(p.Actions) != 1 || p.Actions[0]["actionUuid"] != action || p.Actions[0]["actionType"] != "sns" {
				t.Error("alarm creation lost exact configuration, zero values or action identities")
			}
			actionOwner := id
			if badReadback {
				actionOwner = other
			}
			label := row{"key": "VMUuid", "operator": "Equal", "value": labelValue}
			if omitLabelValue {
				delete(label, "value")
			}
			current = row{"uuid": id, "name": p.Name, "namespace": p.Namespace, "metricName": p.MetricName,
				"comparisonOperator": p.ComparisonOperator, "threshold": 0, "period": 60, "repeatInterval": 0,
				"repeatCount": -1, "enableRecovery": false, "emergencyLevel": "Important",
				"labels":  []row{label},
				"actions": []row{{"actionUuid": action, "actionType": "sns", "alarmUuid": actionOwner}}}
			w.Header().Set("Location", api+"api-jobs/add-alarm")
			w.WriteHeader(http.StatusAccepted)
		case "GET " + api + "api-jobs/add-alarm":
			polls++
			send(row{"inventory": row{"uuid": id}})
		case "DELETE " + api + "zwatch/alarms/" + id:
			deletes++
			if r.URL.Query().Get("deleteMode") != "Permissive" {
				t.Error("alarm deletion mode was not explicit")
			}
			if !staleDelete {
				current = nil
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected alarm route: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "alarm", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "alarm", "-o", "json", "--error-format", "json"}, args...)...)
	}
	add := []string{"create", "alarm", "demo", "--namespace", "ZStack/VM", "--metric", "CPUIdleUtilization",
		"--operator", "LessThanOrEqualTo", "--resource-uuid", id, "--label", "VMUuid=" + other, "--action", action,
		"--type", "Average", "--period", "60", "--repeat-count", "-1", "--repeat-interval", "0",
		"--enable-recovery=false", "--emergency-level", "Important"}
	run(append(add, "--yes")...).diagnostic(t, 2, "invalid_arguments")
	add = append(add, "--threshold", "0")
	run(append(add, "--label", "VMUuid="+id, "--yes")...).diagnostic(t, 2, "invalid_arguments")
	preview := run(append(add, "--dry-run")...)
	preview.check(t, 0)
	if strings.Contains(preview.out+preview.err, "synthetic-private-notification-target") {
		t.Fatal("alarm preview disclosed a notification target name")
	}
	mu.Lock()
	snsTopicAbsent = true
	mu.Unlock()
	run(append(add, "--dry-run")...).diagnostic(t, 4, "not_found")
	mu.Lock()
	snsTopicAbsent, snsTopicDenied = false, true
	mu.Unlock()
	denied := run(append(add, "--dry-run")...)
	denied.diagnostic(t, 3, "authentication_failed")
	if strings.Contains(denied.out+denied.err, "synthetic-private-notification-target") {
		t.Fatal("alarm permission check disclosed a notification target")
	}
	mu.Lock()
	snsTopicDenied = false
	mu.Unlock()
	run("delete", "alarm", "demo", "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	if posts != 0 || deletes != 0 {
		t.Error("alarm previews or rejected input performed a write")
	}
	badReadback = true
	mu.Unlock()
	uncertain := run(append(add, "--yes")...)
	uncertain.check(t, 5)
	if !strings.Contains(uncertain.out, `"outcome": "unknown"`) {
		t.Fatal("alarm creation reported success with a mismatched action")
	}
	run(append(add, "--yes")...).diagnostic(t, 5, "conflict")
	run("delete", "alarm", id, "--yes").check(t, 0)
	mu.Lock()
	badReadback = false
	mu.Unlock()
	run(append(add, "--yes")...).check(t, 0)
	run("delete", "alarm", id, "--uuid-only", "--dry-run").check(t, 0)
	mu.Lock()
	staleDelete = true
	mu.Unlock()
	stale := run("delete", "alarm", id, "--yes")
	stale.check(t, 5)
	if !strings.Contains(stale.out, `"outcome": "unknown"`) {
		t.Fatal("alarm deletion reported success while the alarm was still visible")
	}
	mu.Lock()
	staleDelete = false
	mu.Unlock()
	run("delete", "alarm", id, "--yes").check(t, 0)
	run("delete", "alarm", id, "--yes").diagnostic(t, 4, "not_found")

	emptyLabelArgs := append([]string(nil), add...)
	for i, arg := range emptyLabelArgs {
		if arg == "VMUuid="+other {
			emptyLabelArgs[i] = "VMUuid="
		}
	}
	mu.Lock()
	emptyLabel, omitLabelValue = true, true
	mu.Unlock()
	missing := run(append(emptyLabelArgs, "--yes")...)
	missing.check(t, 5)
	if !strings.Contains(missing.out, `"outcome": "unknown"`) {
		t.Fatal("alarm create treated a missing label value as an explicit empty value")
	}
	run("delete", "alarm", id, "--uuid-only", "--yes").check(t, 0)
	mu.Lock()
	omitLabelValue = false
	mu.Unlock()
	run(append(emptyLabelArgs, "--yes")...).check(t, 0)
	run("delete", "alarm", id, "--uuid-only", "--yes").check(t, 0)

	mu.Lock()
	defer mu.Unlock()
	if current != nil || posts != 4 || polls != 4 || deletes != 5 {
		t.Fatalf("unexpected alarm operation counts: posts=%d polls=%d deletes=%d", posts, polls, deletes)
	}
}
