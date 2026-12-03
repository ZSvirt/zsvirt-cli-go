package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestBasicL3SettingsCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		api       = "/zstack/v1/"
		l3        = "83000000000000000000000000000001"
		l2        = "83000000000000000000000000000002"
		zone      = "83000000000000000000000000000003"
		v4        = "83000000000000000000000000000004"
		v6        = "83000000000000000000000000000005"
		other     = "83000000000000000000000000000006"
		tag       = "83000000000000000000000000000007"
		dns       = "2001:db8::53"
		storedDNS = "2001:db8:0:0:0:0:0:53"
		prefix    = "203.0.113.0/24"
		gateway   = "192.0.2.1"
	)
	type row = map[string]any
	var mu sync.Mutex
	var dnsPresent, routePresent, badZone, used, ambiguous bool
	var writes int
	mask4 := net.IP(net.CIDRMask(24, 32)).String()
	mask6 := netip.AddrFrom16([16]byte(net.CIDRMask(126, 128))).String()
	ranges := map[string]row{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		send := func(v row) { _ = json.NewEncoder(w).Encode(v) }
		detail := func(v row) { send(row{"inventory": v}) }
		list := func(items []row) { send(row{"inventories": items, "total": len(items)}) }
		record := func() row {
			addresses := []string{}
			routes := []row{}
			if dnsPresent {
				addresses = append(addresses, storedDNS)
			}
			if routePresent {
				routes = append(routes, row{"l3NetworkUuid": l3, "prefix": prefix, "nexthop": gateway})
			}
			return row{"uuid": l3, "type": "L3BasicNetwork", "l2NetworkUuid": l2, "zoneUuid": zone, "name": "example-basic",
				"enableIPAM": true, "dns": addresses, "hostRoute": routes}
		}
		switch r.Method + " " + r.URL.Path {
		case "GET " + api + "l3-networks/" + l3:
			detail(record())
		case "GET " + api + "l3-networks":
			if r.URL.Query().Get("q") != "name=example-basic" {
				t.Error("L3 lookup used the wrong name")
			}
			list([]row{record()})
		case "GET " + api + "l2-networks/" + l2:
			owner := zone
			if badZone {
				owner = other
			}
			detail(row{"uuid": l2, "type": "L2VlanNetwork", "zoneUuid": owner})
		case "POST " + api + "l3-networks/" + l3 + "/dns", "POST " + api + "l3-networks/" + l3 + "/hostroute":
			writes++
			var req struct{ Params row }
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("missing typed L3 setting request: %v", err)
			}
			if strings.HasSuffix(r.URL.Path, "/dns") {
				if req.Params["dns"] != dns || dnsPresent {
					t.Error("wrong or repeated DNS request")
				}
				dnsPresent = true
			} else {
				if req.Params["prefix"] != prefix || req.Params["nexthop"] != gateway || routePresent {
					t.Error("wrong or repeated host route request")
				}
				routePresent = true
			}
			detail(record())
		case "DELETE " + api + "l3-networks/" + l3 + "/dns/" + storedDNS:
			writes++
			dnsPresent = false
			detail(record())
		case "DELETE " + api + "l3-networks/" + l3 + "/hostroute":
			writes++
			if r.URL.Query().Get("prefix") != prefix {
				t.Error("route removal did not select the exact prefix")
			}
			routePresent = false
			detail(record())
		case "GET " + api + "l3-networks/ip-ranges":
			filters := r.URL.Query()["q"]
			items := []row{}
			scoped := slices.Contains(filters, "l3NetworkUuid="+l3)
			for _, entry := range ranges {
				if slices.Contains(filters, "name="+entry["name"].(string)) {
					items = append(items, entry)
				}
			}
			if !scoped && ambiguous && slices.Contains(filters, "name=example-v4") {
				items = append(items, row{"uuid": other, "name": "example-v4", "l3NetworkUuid": zone})
			}
			list(items)
		case "POST " + api + "l3-networks/" + l3 + "/ip-ranges":
			writes++
			var req struct {
				Params   row
				UserTags []string
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Params["resourceUuid"] != v4 ||
				req.Params["name"] != "example-v4" || req.Params["startIp"] != "192.0.2.10" ||
				req.Params["endIp"] != "192.0.2.20" || req.Params["gateway"] != gateway ||
				!slices.Equal(req.UserTags, []string{"example-range-tag"}) {
				t.Errorf("IPv4 request did not pin identity and bounds: %+v", req)
			}
			ranges[v4] = row{"uuid": v4, "l3NetworkUuid": l3, "name": "example-v4",
				"startIp": "192.0.2.10", "endIp": "192.0.2.20", "gateway": gateway, "netmask": mask4, "networkCidr": "192.0.2.0/24"}
			detail(ranges[v4])
		case "POST " + api + "l3-networks/" + l3 + "/ipv6-ranges/by-cidr":
			writes++
			var req struct{ Params row }
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Params["resourceUuid"] != v6 ||
				req.Params["networkCidr"] != "2001:db8::/126" || req.Params["addressMode"] != "Stateful-DHCP" {
				t.Errorf("IPv6 CIDR request did not pin identity and size: %+v", req)
			}
			ranges[v6] = row{"uuid": v6, "l3NetworkUuid": l3, "name": "example-v6", "ipRangeType": "Normal",
				"startIp": "2001:db8::2", "endIp": "2001:db8::3", "gateway": "2001:db8::1", "networkCidr": "2001:db8::/126",
				"netmask": mask6, "addressMode": "Stateful-DHCP", "prefixLen": 126, "ipVersion": 6}
			detail(ranges[v6])
		case "GET " + api + "user-tags":
			if !slices.Equal(r.URL.Query()["q"], []string{"resourceUuid=" + l3, "resourceType=L3NetworkVO"}) {
				t.Error("basic L3 range tags did not stay on the L3 network")
			}
			list([]row{{"uuid": tag, "resourceType": "L3NetworkVO", "resourceUuid": l3, "tag": "example-range-tag"}})
		case "GET " + api + "l3-networks/ip-ranges/" + v4, "GET " + api + "l3-networks/ip-ranges/" + v6:
			id := r.URL.Path[strings.LastIndexByte(r.URL.Path, '/')+1:]
			if entry := ranges[id]; entry != nil {
				detail(entry)
			} else {
				list([]row{})
			}
		case "GET " + api + "l3-networks/ip-address":
			q := r.URL.Query()
			if q.Get("count") != "true" || q.Get("q") != "ipRangeUuid="+v4 && q.Get("q") != "ipRangeUuid="+v6 {
				t.Error("delete did not check allocations for the exact IP range")
			}
			total := 0
			if used {
				total = 1
			}
			send(row{"total": total})
		case "DELETE " + api + "l3-networks/ip-ranges/" + v4, "DELETE " + api + "l3-networks/ip-ranges/" + v6:
			writes++
			delete(ranges, r.URL.Path[strings.LastIndexByte(r.URL.Path, '/')+1:])
			send(row{})
		default:
			t.Errorf("unexpected basic L3 request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "basic-l3", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "basic-l3", "-o", "json", "--error-format", "json"}, args...)...)
	}

	run("l3-network", "add-dns", l3, "--vswitch", zone, "--dns", dns, "--dry-run").diagnostic(t, 2, "invalid_arguments")
	mu.Lock()
	badZone = true
	mu.Unlock()
	run("l3-network", "add-dns", l3, "--dns", dns, "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	badZone = false
	mu.Unlock()
	checkServiceTable(t, run("l3-network", "add-dns", "example-basic", "--dns", dns,
		"--dry-run", "-o", "table", "--fields", "l3NetworkUuid,l2NetworkUuid,zoneUuid,operationStatus"),
		"L3 NETWORK UUID L2 NETWORK UUID ZONE UUID OPERATION STATUS", l3+" "+l2+" "+zone+" skipped")
	run("l3-network", "add-dns", "example-basic", "--dns", dns, "--yes").check(t, 0)
	run("l3-network", "add-dns", l3, "--dns", storedDNS, "--yes").check(t, 0)
	run("l3-network", "remove-dns", l3, "--dns", dns, "--yes").check(t, 0)
	run("l3-network", "add-host-route", l3, "--prefix", prefix, "--nexthop", gateway, "--yes").check(t, 0)
	run("l3-network", "add-host-route", l3, "--prefix", prefix, "--nexthop", "192.0.2.2", "--yes").diagnostic(t, 5, "conflict")
	run("l3-network", "remove-host-route", "example-basic", "--prefix", prefix, "--yes").check(t, 0)

	run("l3-network", "add-ip-range", "example-basic", "--name", "example-v4", "--resource-uuid", v4,
		"--start-ip", "192.0.2.10", "--end-ip", "192.0.2.20", "--netmask", mask4, "--gateway", gateway,
		"--user-tag", "example-range-tag", "--yes").check(t, 0)
	run("l3-network", "add-ip-range", l3, "--name", "example-v6", "--resource-uuid", v6,
		"--cidr", "2001:db8::/126", "--address-mode", "Stateful-DHCP", "--yes").check(t, 0)

	mu.Lock()
	ambiguous, used = true, true
	mu.Unlock()
	run("delete", "ip-range", "example-v4", "--yes").diagnostic(t, 5, "conflict")
	run("delete", "ip-range", "example-v4", "--l3-network", "example-basic", "--yes").diagnostic(t, 5, "conflict")
	mu.Lock()
	used = false
	mu.Unlock()
	run("delete", "ip-ranges", "example-v4", "--l3-network", l3, "--dry-run").check(t, 0)
	run("delete", "ip-ranges", "example-v4", "--l3-network", l3, "--yes").check(t, 0)
	run("delete", "ip-range", v6, "--yes").check(t, 0)
	mu.Lock()
	defer mu.Unlock()
	if dnsPresent || routePresent || len(ranges) != 0 || writes != 8 {
		t.Fatalf("basic L3 did not round-trip: writes=%d dns=%t route=%t ranges=%d", writes, dnsPresent, routePresent, len(ranges))
	}
}
