package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

func TestPowerShellCatalogCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CA_FILE", "")
	testCLI(t, dir)
	const zone = "86000000000000000000000000000001"
	const vswitch = "86000000000000000000000000000002"
	const portGroup = "86000000000000000000000000000003"
	const vip = "86000000000000000000000000000004"
	const loadBalancer = "86000000000000000000000000000005"
	const securityGroup = "86000000000000000000000000000006"
	const l3Network = "86000000000000000000000000000009"
	const clusterID = "8600000000000000000000000000000a"
	const wrongCluster = "8600000000000000000000000000000b"
	const imageID = "8600000000000000000000000000000c"
	const isoID = "8600000000000000000000000000000d"
	const attached = "8600000000000000000000000000000e"
	const detached = "8600000000000000000000000000000f"
	const emptyVM = "86000000000000000000000000000010"
	const denied = "860000000000000000000000000000ff"
	resources := map[string]struct {
		row      map[string]any
		parent   string
		parentID string
	}{
		"zones": {row: map[string]any{"uuid": zone, "name": "example-zone"}},
		"instance-offerings": {row: map[string]any{"name": "example-compute", "cpuNum": 3,
			"memorySize": int64(2147483648), "allocatorStrategy": "Example"}},
		"disk-offerings": {row: map[string]any{"name": "example-disk", "diskSize": int64(17) * 1024 * 1024 * 1024}},
		"backup-storage": {row: map[string]any{"name": "example-image-store", "availableCapacity": int64(0)}},
		"primary-storage": {row: map[string]any{"name": "example-storage", "totalCapacity": int64(9007199254740993)},
			parent: "zoneUuid", parentID: zone},
		"l2-networks/virtual-switch": {row: map[string]any{"uuid": vswitch, "name": "example-switch"},
			parent: "zoneUuid", parentID: zone},
		"l3-networks/port-group": {row: map[string]any{"uuid": portGroup, "name": "example-port-group", "l2NetworkUuid": l2A},
			parent: "vSwitchUuid", parentID: vswitch},
		"l2-networks": {row: map[string]any{"uuid": l2A, "name": "example-layer-two", "type": "L2VlanNetwork", "virtualNetworkId": 0},
			parent: "zoneUuid", parentID: zone},
		"l3-networks": {row: map[string]any{"uuid": l3Network, "name": "example-layer-three", "type": "L3BasicNetwork", "enableIPAM": false},
			parent: "l2NetworkUuid", parentID: l2A},
		"l3-networks/ip-ranges": {row: map[string]any{"name": "example-range", "networkCidr": "192.0.2.0/24"},
			parent: "l3NetworkUuid", parentID: portGroup},
		"accounts":         {row: map[string]any{"name": "example-account", "type": "Normal"}},
		"identities/roles": {row: map[string]any{"name": "example-role", "type": "Custom", "policies": []string{"synthetic-omitted-policy"}}},
		"security-groups":  {row: map[string]any{"uuid": securityGroup, "name": "example-security-group", "ipVersion": 4}},
		"security-groups/rules": {row: map[string]any{"type": "Ingress", "startPort": 443},
			parent: "securityGroupUuid", parentID: securityGroup},
		"vips": {row: map[string]any{"uuid": vip, "name": "example-vip", "ip": "192.0.2.2", "system": false}},
		"load-balancers": {row: map[string]any{"uuid": loadBalancer, "name": "example-load-balancer"},
			parent: "vipUuid", parentID: vip},
		"load-balancers/listeners": {row: map[string]any{"name": "example-listener", "loadBalancerPort": 443},
			parent: "loadBalancerUuid", parentID: loadBalancer},
		"load-balancers/servergroups": {row: map[string]any{"name": "example-backends"},
			parent: "loadBalancerUuid", parentID: loadBalancer},
	}
	var listeners, ranges, clusters, volumes atomic.Int32
	var unfilteredVolumes atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet {
			t.Errorf("unexpected catalog write: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.URL.Path == "/zstack/v1/vm-instances" {
			fmt.Fprint(w, `{"inventories":[]}`)
			return
		}
		key := strings.TrimPrefix(r.URL.Path, "/zstack/v1/")
		query := r.URL.Query()
		var typedRows []map[string]any
		switch key {
		case "clusters":
			clusters.Add(1)
			if !slices.Contains(query["q"], "zoneUuid="+zone) {
				t.Error("missing exact zone query on the cluster inventory")
			}
			id, owner := clusterID, zone
			if slices.Contains(query["q"], "uuid="+wrongCluster) {
				id, owner = wrongCluster, denied
			}
			typedRows = []map[string]any{{"uuid": id, "zoneUuid": owner, "name": "example-cluster"}}
		case "images":
			typedRows = []map[string]any{
				{"uuid": imageID, "name": "example-template", "mediaType": "RootVolumeTemplate"},
				{"uuid": isoID, "name": "example-iso", "mediaType": "ISO"},
			}
		case "volumes":
			volumes.Add(1)
			if len(query["q"]) == 0 {
				unfilteredVolumes.Add(1)
			}
			typedRows = []map[string]any{
				{"uuid": attached, "name": "example-attached", "vmInstanceUuid": firstVM, "size": 1024},
				{"uuid": detached, "name": "example-detached", "vmInstanceUuid": nil, "size": 1024},
				{"uuid": emptyVM, "name": "example-unassigned", "vmInstanceUuid": "", "size": 1024},
			}
		}
		if typedRows != nil {
			rows := make([]map[string]any, 0, len(typedRows))
			for _, row := range typedRows {
				if len(query["q"]) == 0 || slices.Contains(query["q"], "uuid="+row["uuid"].(string)) ||
					key == "clusters" && len(query["q"]) == 1 {
					rows = append(rows, row)
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"inventories": rows, "total": len(rows)})
			return
		}
		entry, found := resources[key]
		if !found {
			t.Errorf("unexpected catalog route: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		genericIPRange := key == "l3-networks/ip-ranges" && slices.Contains(query["q"], "l3NetworkUuid="+l3Network)
		if genericIPRange {
			entry.parentID = l3Network
		}
		if query.Get("replyWithCount") != "true" || query.Get("sort") != "+uuid" {
			t.Error("PowerShell did not request bounded and sorted inventory")
		}
		if entry.parent != "" && !slices.Contains(query["q"], entry.parent+"="+entry.parentID) {
			t.Errorf("missing expected parent filter for %s", key)
		}
		if slices.Contains(query["q"], "uuid="+denied) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		const fixtureID = "86000000000000000000000000000007"
		row := map[string]any{"uuid": fixtureID}
		for key, val := range entry.row {
			row[key] = val
		}
		if entry.parent != "" {
			row[entry.parent] = entry.parentID
		}
		if key == "load-balancers/listeners" {
			listeners.Add(1)
		}
		if key == "l3-networks/ip-ranges" && !genericIPRange && ranges.Add(1) == 2 {
			row["l3NetworkUuid"] = "86000000000000000000000000000008"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"inventories": []any{row}, "total": 1})
	}))
	defer server.Close()
	runPowerShellScript(t, dir, "RealCatalog.ps1", "-Endpoint", server.URL, "-ZoneId", zone, "-DeniedId", denied,
		"-ClusterId", clusterID, "-WrongClusterId", wrongCluster, "-TemplateId", imageID, "-IsoId", isoID,
		"-AttachedId", attached, "-DetachedId", detached)
	if listeners.Load() != 1 || ranges.Load() != 2 {
		t.Fatalf("unexpected parent queries: listeners=%d, ranges=%d", listeners.Load(), ranges.Load())
	}
	if clusters.Load() != 2 || volumes.Load() != 9 || unfilteredVolumes.Load() != 2 {
		t.Fatalf("unexpected scoped inventory queries: clusters=%d, volumes=%d, unfiltered=%d",
			clusters.Load(), volumes.Load(), unfilteredVolumes.Load())
	}
}
