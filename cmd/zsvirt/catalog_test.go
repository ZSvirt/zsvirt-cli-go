package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

func TestGroupedInventoryCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	var calls atomic.Int32
	const filter = "type=UserVm"
	rows := []map[string]any{
		{"uuid": firstVM, "name": "example-a", "state": "Running", "memorySize": int64(9007199254740992)},
		{"uuid": secondVM, "name": "example-b", "state": "Stopped", "memorySize": int64(9007199254740993)},
		{"uuid": thirdVM, "name": "example-c", "state": "Running", "memorySize": 0},
		{"uuid": "10000000000000000000000000000004", "name": "example-d", "state": "Paused"},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/zstack/v1/vm-instances" {
			t.Errorf("unexpected grouped inventory request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		calls.Add(1)
		q := r.URL.Query()
		if q.Get("q") != filter || q.Get("groupBy") != "" || q.Get("count") != "" || q.Get("replyWithCount") != "true" {
			t.Errorf("grouping did not retain the raw query and count contract")
		}
		start, startErr := strconv.Atoi(q.Get("start"))
		limit, limitErr := strconv.Atoi(q.Get("limit"))
		if startErr != nil || limitErr != nil || start < 0 || start >= len(rows) || limit < 1 {
			t.Error("invalid raw pagination request")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		ordered := slices.Clone(rows)
		switch q.Get("sort") {
		case "-uuid":
			slices.Reverse(ordered)
		case "+uuid":
		default:
			t.Error("unexpected raw sort")
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"inventories": ordered[start:min(start+limit, len(rows))], "total": len(rows)})
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "grouped", "--ak", "synthetic-access",
		"--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "grouped", "-o", "json", "--error-format", "json",
			"get", "instances", "-q", filter}, args...)...)
	}
	run("--group-by", "unknownField").diagnostic(t, 2, "invalid_arguments")
	if calls.Load() != 0 {
		t.Fatal("an invalid grouping field contacted the service")
	}

	window := run("--group-by", "state", "--start", "1", "--limit", "1", "--reply-with-count", "--fields", "name")
	window.check(t, 0)
	var envelope struct {
		Items []map[string]string
		Total int
	}
	if err := json.Unmarshal([]byte(window.out), &envelope); err != nil || envelope.Total != 3 ||
		len(envelope.Items) != 1 || len(envelope.Items[0]) != 1 || envelope.Items[0]["name"] != "example-b" ||
		calls.Load() != 1 {
		t.Fatalf("unexpected grouped window: %+v, calls=%d", window, calls.Load())
	}

	all := run("--group-by", "state", "--all-pages", "--limit", "1", "--start", "1", "--sort=-uuid", "--fields", "uuid")
	all.check(t, 0)
	var items []map[string]string
	if err := json.Unmarshal([]byte(all.out), &items); err != nil ||
		len(items) != 2 || items[0]["uuid"] != thirdVM || items[1]["uuid"] != secondVM || calls.Load() != 5 {
		t.Fatalf("unexpected grouped full traversal: %+v, calls=%d", all, calls.Load())
	}

	count := run("--group-by", "state", "--count", "--start", "10", "--limit", "1")
	count.check(t, 0)
	if strings.TrimSpace(count.out) != "3" || calls.Load() != 6 {
		t.Fatalf("grouped count did not count every group: %+v", count)
	}
	exact := run("--group-by", "memorySizeBytes", "--fields", "memorySizeBytes")
	exact.check(t, 0)
	var capacities []struct{ MemorySizeBytes json.RawMessage }
	if err := json.Unmarshal([]byte(exact.out), &capacities); err != nil || len(capacities) != 4 ||
		string(capacities[0].MemorySizeBytes) != "9007199254740992" ||
		string(capacities[1].MemorySizeBytes) != "9007199254740993" ||
		string(capacities[2].MemorySizeBytes) != "0" || string(capacities[3].MemorySizeBytes) != "null" {
		t.Fatalf("grouping lost integer precision, explicit zero or missing data: %+v", exact)
	}
}

func TestCatalogQueryCompatibility(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		api    = "/zstack/v1/"
		parent = "87000000000000000000000000000001"
		other  = "87000000000000000000000000000002"
		child  = "87000000000000000000000000000003"
	)
	scopes := []struct{ name, route, flag, parentField string }{
		{"load-balancer-listeners", "load-balancers/listeners", "--load-balancer", "loadBalancerUuid"},
		{"load-balancer-server-groups", "load-balancers/servergroups", "--load-balancer", "loadBalancerUuid"},
		{"security-group-rules", "security-groups/rules", "--security-group", "securityGroupUuid"},
	}
	pages := []struct{ name, route string }{
		{"cdroms", "vm-instances/cdroms"}, {"long-jobs", "longjobs"}, {"snapshots", "volume-snapshots"},
		{"snapshot-groups", "volume-snapshots/group"}, {"volume-backups", "volume-backups"},
	}
	var parentReads, childReads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet {
			t.Errorf("inventory sent non-read request %s", r.Method)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		q := r.URL.Query()
		if r.URL.Path == api+"load-balancers" || r.URL.Path == api+"security-groups" {
			parentReads.Add(1)
			switch q.Get("q") {
			case "name=example-parent":
				fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"name":"example-parent"}],"total":1}`, parent)
			case "name=duplicate":
				fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"name":"duplicate"},{"uuid":%q,"name":"duplicate"}],"total":2}`, parent, other)
			default:
				t.Errorf("unexpected parent condition %q", q.Get("q"))
				w.WriteHeader(http.StatusBadRequest)
			}
			return
		}
		for _, scope := range scopes {
			if r.URL.Path != api+scope.route {
				continue
			}
			childReads.Add(1)
			if !slices.Contains(q["q"], scope.parentField+"="+parent) || !slices.Contains(q["q"], "uuid="+child) {
				t.Errorf("child request omitted its parent or explicit condition: %v", q["q"])
			}
			parentID := parent
			if slices.Contains(q["q"], "name=foreign") {
				parentID = other
			}
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,%q:%q}]}`, child, scope.parentField, parentID)
			return
		}
		for _, page := range pages {
			if r.URL.Path == api+page.route {
				if q.Get("limit") != "1" || q.Get("start") != "1" || q.Get("replyWithCount") != "true" {
					t.Errorf("pagination omitted its query options: %v", q)
				}
				fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"name":"example"}],"total":3}`, child)
				return
			}
		}
		t.Errorf("unexpected query route %s", r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "catalog", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "catalog", "-o", "json", "--error-format", "json", "get"}, args...)...)
	}
	for _, scope := range scopes {
		t.Run(scope.name, func(t *testing.T) {
			beforeParents, beforeChildren := parentReads.Load(), childReads.Load()
			run(scope.name, scope.flag, " ").diagnostic(t, 2, "invalid_arguments")
			run(scope.name, scope.flag, "duplicate").diagnostic(t, 5, "conflict")
			if parentReads.Load() != beforeParents+1 || childReads.Load() != beforeChildren {
				t.Fatal("an invalid or ambiguous parent triggered a child query")
			}
			for _, selector := range []string{"example-parent", parent} {
				got := run(scope.name, scope.flag, selector, "-q", "uuid="+child, "--fields", "uuid")
				got.check(t, 0)
				var rows []map[string]string
				if json.Unmarshal([]byte(got.out), &rows) != nil || len(rows) != 1 || len(rows[0]) != 1 || rows[0]["uuid"] != child {
					t.Fatalf("unexpected scoped projection: %s", got.out)
				}
			}
			run(scope.name, "foreign", scope.flag, parent, "-q", "uuid="+child, "--fields", "uuid").diagnostic(t, 8, "api_failed")
			if parentReads.Load() != beforeParents+2 || childReads.Load() != beforeChildren+3 {
				t.Fatal("scope resolution made an unexpected lookup")
			}
		})
	}
	for _, page := range pages {
		t.Run(page.name, func(t *testing.T) {
			got := run(page.name, "--pagination", "--start", "1", "--limit", "1", "--fields", "uuid")
			got.check(t, 0)
			var envelope struct {
				Items []map[string]string `json:"items"`
				Total int                 `json:"total"`
			}
			if json.Unmarshal([]byte(got.out), &envelope) != nil || envelope.Total != 3 ||
				len(envelope.Items) != 1 || len(envelope.Items[0]) != 1 || envelope.Items[0]["uuid"] != child {
				t.Fatalf("unexpected pagination envelope: %s", got.out)
			}
		})
	}
}

func TestCatalogCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "catalog", "-o", "json", "--error-format", "json"}, args...)...)
	}
	commands := []struct{ name, collection string }{
		{"zones", "zones"}, {"images", "images"}, {"instance-offerings", "instance-offerings"},
		{"disk-offerings", "disk-offerings"}, {"primary-storages", "primary-storage"}, {"image-storages", "backup-storage"},
		{"snapshots", "volume-snapshots"}, {"ip-ranges", "l3-networks/ip-ranges"},
		{"accounts", "accounts"}, {"roles", "identities/roles"}, {"long-jobs", "longjobs"},
		{"security-groups", "security-groups"}, {"vips", "vips"}, {"eips", "eips"}, {"load-balancers", "load-balancers"},
		{"load-balancer-listeners", "load-balancers/listeners"}, {"load-balancer-server-groups", "load-balancers/servergroups"},
		{"port-forwarding-rules", "port-forwarding"}, {"security-group-rules", "security-groups/rules"},
		{"snapshot-groups", "volume-snapshots/group"}, {"volume-backups", "volume-backups"},
		{"cdroms", "vm-instances/cdroms"}, {"virtual-router-offerings", "instance-offerings/virtual-routers"},
		{"virtual-routers", "vm-instances/appliances/virtual-routers"}, {"alarms", "zwatch/alarms"},
		{"management-nodes", "management-nodes"}, {"tags", "tags"},
		{"image-storage", "backup-storage"}, {"backup-storage", "backup-storage"}, {"backup-storages", "backup-storage"},
		{"cdrom", "vm-instances/cdroms"}, {"cd-roms", "vm-instances/cdroms"},
	}
	const id = "abcdef0123456789abcdef0123456789"
	const failedID = "abcdef00000000000000000000000001"
	var polls atomic.Int32
	requests := make(chan string, 100)
	metadataFields := map[string]string{
		"/zstack/v1/zwatch/event-records":  "id,namespace,name,createTime,emergencyLevel,resourceId,dataUuid,readStatus",
		"/zstack/v1/global-configurations": "id,name,category,description",
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- r.URL.Path
		wantFields := metadataFields[r.URL.Path]
		if r.URL.Path == "/zstack/v1/zwatch/audit-records" {
			switch r.URL.Query().Get("q") {
			case "apiName=ExampleAction":
				wantFields = "id,apiName,success"
			case "apiName=MalformedAction":
				wantFields = "id,operator"
			case "apiName=GroupedAction":
				wantFields = "apiName,id,success"
			}
		}
		if r.URL.Query().Get("count") == "true" {
			wantFields = ""
		}
		if r.Method != http.MethodGet || r.URL.Query().Get("fields") != wantFields {
			t.Error("catalog request did not preserve its read-only field scope")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/zstack/v1/zwatch/audit-records":
			q := r.URL.Query()
			if q.Get("count") == "true" {
				fmt.Fprint(w, `{"total":2}`)
				return
			}
			if q.Get("q") == "apiName=MalformedAction" {
				fmt.Fprint(w, `{"inventories":[{"id":7,"operator":{"raw":"synthetic private nested payload"}}],"total":1}`)
				return
			}
			if q.Get("q") == "apiName=DeniedAction" {
				w.WriteHeader(http.StatusForbidden)
				fmt.Fprint(w, `{"error":{"details":"synthetic private denied payload"}}`)
				return
			}
			if q.Get("q") == "apiName=CompatibleAction" {
				fmt.Fprint(w, `{"inventories":[{"id":8,"operatorAccountUuid":"synthetic-operator","resourceName":"synthetic-resource","responseDump":"synthetic private response"}],"total":1}`)
				return
			}
			if q.Get("q") == "apiName=GroupedAction" {
				fmt.Fprint(w, `{"inventories":[{"id":10,"apiName":"GroupedAction","success":true},{"id":11,"apiName":"GroupedAction","success":true}],"total":2}`)
				return
			}
			if q.Get("sort") != "+id" || q.Get("q") != "apiName=ExampleAction" {
				t.Errorf("audit pagination or scope did not match the numeric identity: %v", q)
			}
			id := "9007199254740992"
			if q.Get("start") == "1" {
				id = "9007199254740993"
			}
			fmt.Fprintf(w, `{"inventories":[{"id":%s,"apiName":"ExampleAction","success":true,"requestDump":"synthetic private request","responseDump":"synthetic private response"}],"total":2}`, id)
			return
		case "/zstack/v1/zwatch/event-records":
			if r.URL.Query().Get("q") != "namespace=Example" {
				t.Error("event filter did not use namespace")
			}
			fmt.Fprint(w, `{"inventories":[{"id":6,"namespace":"Example","labels":"synthetic private labels"}]}`)
			return
		case "/zstack/v1/global-configurations":
			if r.URL.Query().Get("q") != "category=example" {
				t.Error("global config query omitted category")
			}
			fmt.Fprint(w, `{"inventories":[{"id":7,"category":"example","value":"synthetic private value","defaultValue":"synthetic private default"}]}`)
			return
		case "/zstack/v1/l2-networks":
			q := r.URL.Query()
			if q.Get("q") != "zoneUuid="+id || q.Get("sort") != "+uuid" {
				t.Error("Layer 2 query lost its parent filter or page ordering")
			}
			if q.Get("start") == "1" {
				fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"type":"L2VlanNetwork","vlan":12}],"total":2}`, failedID)
			} else {
				fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"type":"virtualSwitch","virtualNetworkId":0}],"total":2}`, id)
			}
			return
		case "/zstack/v1/l3-networks":
			if r.URL.Query().Get("q") != "l2NetworkUuid="+id {
				t.Error("Layer 3 query lost its parent filter")
			}
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"l2NetworkUuid":%q,"type":"L3BasicNetwork","dns":["192.0.2.53","2001:db8::53"],"enableIPAM":false}]}`, failedID, id)
			return
		case "/zstack/v1/user-tags":
			q := r.URL.Query()
			if !slices.Contains(q["q"], "resourceUuid="+id) || q.Get("sort") != "+uuid" {
				t.Error("user tags were not queried by parent UUID with stable page ordering")
			}
			switch {
			case slices.Contains(q["q"], "tag=missing"):
				fmt.Fprint(w, `{"inventories":[],"total":0}`)
			case slices.Contains(q["q"], "tag=mistargeted"):
				fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"resourceUuid":%q,"tag":"mistargeted"}],"total":1}`, failedID, failedID)
			case slices.Contains(q["q"], "tag=example-binding"):
				fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"resourceUuid":%q,"resourceType":"VmInstanceVO","tag":"example-binding","tagPattern":{"private":"omitted"}}],"total":1}`, failedID, id)
			default:
				t.Error("tag selector did not use the native tag field")
				w.WriteHeader(http.StatusBadRequest)
			}
			return
		case "/zstack/v1/longjobs/" + id:
			state := "Running"
			if polls.Add(1) >= 2 {
				state = "Succeeded"
			}
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"state":%q,"jobData":"synthetic private payload"}]}`, id, state)
			return
		case "/zstack/v1/longjobs/" + failedID:
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"state":"Failed","jobResult":"synthetic private result"}]}`, failedID)
			return
		case "/zstack/v1/images/" + id, "/zstack/v1/volumes/" + id:
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"state":"Enabled","status":"Ready"}]}`, id)
			return
		}
		switch r.URL.Query().Get("q") {
		case "name=denied":
			w.WriteHeader(http.StatusForbidden)
		case "name=missing":
			fmt.Fprint(w, `{"inventories":[]}`)
		default:
			fmt.Fprintf(w, `{"inventories":[{"uuid":%q,"name":"synthetic","size":9007199254740993,"actualSize":0,"unrequested":"private-fixture"}]}`, id)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "catalog", "--access-key-id", "synthetic-access", "--access-key-secret-stdin").check(t, 0)

	for _, command := range commands {
		t.Run(command.name, func(t *testing.T) {
			got := run("get", command.name, "synthetic", "--limit", "1", "--fields", "uuid")
			got.check(t, 0)
			var rows []map[string]string
			if got.err != "" || json.Unmarshal([]byte(got.out), &rows) != nil || len(rows) != 1 ||
				len(rows[0]) != 1 || rows[0]["uuid"] != id {
				t.Fatalf("unexpected JSON projection: %+v", got)
			}
			select {
			case route := <-requests:
				if route != "/zstack/v1/"+command.collection {
					t.Fatalf("unexpected catalog route %q", route)
				}
			default:
				t.Fatal("no API request observed")
			}
		})
	}

	image := run("get", "images", "--fields", "size,actualSize,format")
	image.check(t, 0)
	var capacities []struct {
		Size       int64
		ActualSize *int64
		Format     *string
	}
	if json.Unmarshal([]byte(image.out), &capacities) != nil || len(capacities) != 1 ||
		capacities[0].Size != 9007199254740993 || capacities[0].ActualSize == nil || *capacities[0].ActualSize != 0 ||
		capacities[0].Format != nil {
		t.Fatalf("capacity, zero or missing field lost: %s", image.out)
	}
	empty := run("get", "snap", "missing")
	empty.check(t, 0)
	if strings.TrimSpace(empty.out) != "[]" {
		t.Fatalf("missing inventory is not an empty JSON array: %s", empty.out)
	}
	run("get", "accounts", "denied").diagnostic(t, 3, "authentication_failed")

	l2 := run("get", "l2-networks", "-q", "zoneUuid="+id, "--all-pages", "--limit", "1", "--fields", "uuid,type,vlan,virtualNetworkId")
	l2.check(t, 0)
	var layers []struct {
		UUID, Type string
		VLAN       int
		VirtualID  *int `json:"virtualNetworkId"`
	}
	if json.Unmarshal([]byte(l2.out), &layers) != nil || len(layers) != 2 ||
		layers[0].UUID != id || layers[0].Type != "virtualSwitch" || layers[0].VirtualID == nil || *layers[0].VirtualID != 0 ||
		layers[1].UUID != failedID || layers[1].Type != "L2VlanNetwork" || layers[1].VLAN != 12 || layers[1].VirtualID != nil {
		t.Fatalf("Layer 2 identity or subtype fields were lost: %s", l2.out)
	}
	table := binary("", "--context", "catalog", "get", "l2-networks", "-q", "zoneUuid="+id, "--all-pages", "--limit", "1")
	table.check(t, 0)
	if !strings.Contains(table.out, "VLAN") || strings.Contains(table.out, "VIRTUAL NETWORK ID") {
		t.Fatalf("Layer 2 table did not honor the default visible columns: %s", table.out)
	}
	l3 := run("get", "l3-networks", "-q", "l2NetworkUuid="+id, "--fields", "l2NetworkUuid,dns,enableIPAM")
	l3.check(t, 0)
	if !strings.Contains(l3.out, `"dns": "192.0.2.53,2001:db8::53"`) || !strings.Contains(l3.out, `"enableIPAM": false`) ||
		!strings.Contains(l3.out, `"l2NetworkUuid": "`+id+`"`) {
		t.Fatalf("Layer 3 DNS, IPAM or parent fields were lost: %s", l3.out)
	}
	run("get", "user-tags", "--resource", "example-resource").diagnostic(t, 2, "invalid_arguments")
	listTags := []string{"get", "user-tags", "--resource", id, "--all-pages", "--limit", "1"}
	bindings := run(append(listTags, "example-binding")...)
	bindings.check(t, 0)
	var bound []struct{ UUID, ResourceUUID, ResourceType, Tag string }
	if json.Unmarshal([]byte(bindings.out), &bound) != nil || len(bound) != 1 || bound[0].UUID != failedID ||
		bound[0].ResourceUUID != id || bound[0].ResourceType != "VmInstanceVO" || bound[0].Tag != "example-binding" ||
		strings.Contains(bindings.out, "omitted") {
		t.Fatalf("invalid user tag binding projection: %s", bindings.out)
	}
	removedBinding := run(append(listTags, "missing")...)
	removedBinding.check(t, 0)
	if strings.TrimSpace(removedBinding.out) != "[]" {
		t.Fatalf("a missing binding did not return an empty inventory: %s", removedBinding.out)
	}
	mistargeted := run(append(listTags, "mistargeted")...)
	mistargeted.diagnostic(t, 8, "api_failed")
	if mistargeted.out != "" {
		t.Fatalf("the out-of-scope binding reached stdout: %s", mistargeted.out)
	}

	audits := run("get", "audits", "ExampleAction", "--all-pages", "--limit", "1", "--fields", "id,apiName,success")
	audits.check(t, 0)
	for _, id := range []string{"9007199254740992", "9007199254740993"} {
		if !strings.Contains(audits.out, `"id": `+id) || strings.Contains(audits.out, "synthetic private") {
			t.Fatalf("unexpected audit record projection: %s", audits.out)
		}
	}
	count := run("get", "audits", "ExampleAction", "--count")
	count.check(t, 0)
	if strings.TrimSpace(count.out) != "2" {
		t.Fatalf("unexpected audit count: %s", count.out)
	}
	compatible := run("get", "audits", "CompatibleAction", "--fields", "operatorAccountUuid,resourceName")
	compatible.check(t, 0)
	if !strings.Contains(compatible.out, "synthetic-operator") || !strings.Contains(compatible.out, "synthetic-resource") ||
		strings.Contains(compatible.out, "synthetic private") {
		t.Fatal("compatibility read lost audit metadata or disclosed the response payload")
	}
	grouped := run("get", "audits", "GroupedAction", "--fields", "apiName", "--group-by", "success")
	grouped.check(t, 0)
	if strings.Count(grouped.out, "GroupedAction") != 1 || strings.Contains(grouped.out, "success") {
		t.Fatal("grouping failed to preserve a non-output audit metadata field")
	}
	malformed := run("get", "audits", "MalformedAction", "--fields", "id,operator")
	malformed.diagnostic(t, 8, "api_failed")
	if malformed.out != "" || strings.Contains(malformed.err, "synthetic private") {
		t.Fatal("malformed audit metadata reached the output")
	}
	denied := run("get", "audits", "DeniedAction")
	denied.diagnostic(t, 3, "authentication_failed")
	if denied.out != "" || strings.Contains(denied.err, "synthetic private") {
		t.Fatal("audit authorization exposed the server's failure payload")
	}
	events := run("get", "events", "Example")
	events.check(t, 0)
	config := run("get", "global-configs", "--category", "example")
	config.check(t, 0)
	if strings.Contains(events.out+config.out, "synthetic private") || !strings.Contains(events.out, `"id": 6`) ||
		!strings.Contains(config.out, `"id": 7`) {
		t.Fatalf("unexpected event or configuration projection: %s %s", events.out, config.out)
	}

	for _, resource := range []string{"image", "volume"} {
		got := run("wait", resource, id, "--uuid-only", "--for", "Ready")
		got.check(t, 0)
		if !strings.Contains(got.out, `"resourceType": "`+resource+`"`) ||
			!strings.Contains(got.out, `"status": "Ready"`) {
			t.Fatalf("wait did not return the expected readback: %+v", got)
		}
	}
	job := run("wait", "long-job", id, "--uuid-only", "--interval", "2ms", "--timeout", "2s")
	job.check(t, 0)
	if polls.Load() != 2 || !strings.Contains(job.out, `"state": "Succeeded"`) || strings.Contains(job.out, "synthetic private") {
		t.Fatalf("unexpected job wait: %+v, polls=%d", job, polls.Load())
	}
	failed := run("wait", "job", failedID, "--uuid-only", "--timeout", "2s")
	failed.check(t, 5)
	if !strings.Contains(failed.out, `"state": "Failed"`) || strings.Contains(failed.out, "synthetic private") ||
		!json.Valid([]byte(failed.err)) || !strings.Contains(failed.err, `"code":"conflict"`) ||
		!strings.Contains(failed.err, `"phase":"resource"`) {
		t.Fatalf("expected a redacted failed-job observation: %+v", failed)
	}
}
