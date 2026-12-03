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

func TestPortGroupIPRangesCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		api     = "/zstack/v1/"
		port    = "8a000000000000000000000000000001"
		parent  = "8a000000000000000000000000000002"
		l2      = "8a000000000000000000000000000003"
		exact   = "8a000000000000000000000000000004"
		first   = "8a000000000000000000000000000005"
		second  = "8a000000000000000000000000000006"
		foreign = "8a000000000000000000000000000007"
		pattern = "8a000000000000000000000000000008"
		userTag = "8a000000000000000000000000000009"
		link    = "8a00000000000000000000000000000a"
		user    = "synthetic-network-tag"
		system  = "synthetic-network::policy"
	)
	type row map[string]any
	var lock sync.Mutex
	var writes, polls, tagReads int
	var partial, used, denyIPAM, verifyTags, wrongOwner, rejectAfterRange bool
	rows := make(map[string]row)
	mask := net.IP(net.CIDRMask(24, 32)).String()
	makeRange := func(id, name, start, end, cidr, gateway string) row {
		return row{"uuid": id, "l3NetworkUuid": port, "name": name, "startIp": start, "endIp": end,
			"networkCidr": cidr, "gateway": gateway, "netmask": mask}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lock.Lock()
		defer lock.Unlock()
		w.Header().Set("Content-Type", "application/json")
		send := func(value row) { _ = json.NewEncoder(w).Encode(value) }
		detail := func(value row) { send(row{"inventory": value}) }
		switch r.Method + " " + r.URL.Path {
		case "GET " + api + "l2-networks/virtual-switch/" + parent:
			detail(row{"uuid": parent})
		case "GET " + api + "l3-networks/port-group/" + port, "GET " + api + "l3-networks/" + port:
			detail(row{"uuid": port, "vSwitchUuid": parent, "l2NetworkUuid": l2,
				"type": "portGroup", "vlanId": 100, "vlanMode": "ACCESS", "enableIPAM": !denyIPAM})
		case "GET " + api + "l3-networks":
			if r.URL.Query().Get("q") != "name=example-port-group" || r.URL.Query().Get("limit") != "2" {
				t.Error("legacy range creation did not resolve the exact L3 name")
			}
			send(row{"inventories": []row{{"uuid": port, "name": "example-port-group", "type": "portGroup"}}, "total": 1})
		case "GET " + api + "l2-networks/port-group/" + l2:
			detail(row{"uuid": l2, "vSwitchUuid": parent, "type": "portGroup", "vlanId": 100, "vlanMode": "ACCESS"})
		case "GET " + api + "user-tags":
			tagReads++
			if r.URL.Query().Get("q") != "resourceUuid="+port {
				t.Error("IP range tag lookup did not pin the port group")
			}
			owner := port
			if wrongOwner {
				owner = exact
			}
			items := []row{{"uuid": userTag, "resourceUuid": owner, "resourceType": "L3NetworkVO", "tag": user}}
			if tagReads > 1 {
				items = append(items, row{"uuid": link, "resourceUuid": owner, "resourceType": "PortGroupVO", "tagPatternUuid": pattern})
			}
			send(row{"inventories": items, "total": len(items)})
		case "GET " + api + "l3-networks/ip-address":
			if r.URL.Query().Get("count") != "true" || r.URL.Query().Get("q") != "ipRangeUuid="+exact {
				t.Error("allocations query lacked exact range scope")
			}
			total := 0
			if used {
				total = 1
			}
			send(row{"total": total})
		case "GET " + api + "l3-networks/ip-ranges":
			var selected = []row{}
			filter := r.URL.Query()["q"]
			if !slices.Contains(filter, "l3NetworkUuid="+port) {
				t.Error("range list did not pin the port group")
			}
			for _, candidate := range rows {
				if slices.Contains(filter, "name="+candidate["name"].(string)) {
					selected = append(selected, candidate)
				}
			}
			send(row{"inventories": selected, "total": len(selected)})
		case "GET " + api + "l3-networks/ip-ranges/" + foreign:
			detail(row{"uuid": foreign, "l3NetworkUuid": l2})
		case "GET " + api + "l3-networks/ip-ranges/" + exact, "GET " + api + "l3-networks/ip-ranges/" + first,
			"GET " + api + "l3-networks/ip-ranges/" + second:
			id := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
			if found := rows[id]; found != nil {
				detail(found)
			} else {
				send(row{"inventories": []row{}})
			}
		case "POST " + api + "l3-networks/" + port + "/ip-ranges":
			writes++
			var req struct {
				Params   map[string]any
				UserTags []string
			}
			if json.NewDecoder(r.Body).Decode(&req) != nil || req.Params["resourceUuid"] != exact ||
				req.Params["startIp"] != "198.51.100.10" || req.Params["endIp"] != "198.51.100.20" ||
				req.Params["gateway"] != "198.51.100.1" || req.Params["netmask"] != mask || !slices.Equal(req.UserTags, []string{user}) {
				t.Error("incorrect explicit IP interval request")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			rows[exact] = makeRange(exact, req.Params["name"].(string), req.Params["startIp"].(string), req.Params["endIp"].(string), "198.51.100.0/24", req.Params["gateway"].(string))
			if rejectAfterRange {
				w.WriteHeader(http.StatusBadRequest)
				send(row{"error": row{"details": "synthetic tag rejection after persistence"}})
				return
			}
			detail(rows[exact])
		case "POST " + api + "l3-networks/" + port + "/ip-ranges/by-cidr":
			writes++
			var req struct {
				Params               map[string]any
				UserTags, SystemTags []string
			}
			if json.NewDecoder(r.Body).Decode(&req) != nil || req.Params["resourceUuid"] != nil ||
				req.Params["networkCidr"] != "192.0.2.0/24" || req.Params["gateway"] != "192.0.2.100" ||
				req.Params["name"] != "example-split" {
				t.Error("split CIDR request incorrectly used a single range identity")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			patterns, _ := req.Params["tagUuids"].([]any)
			if verifyTags && (!slices.Equal(patterns, []any{pattern}) || !slices.Equal(req.UserTags, []string{user}) ||
				!slices.Equal(req.SystemTags, []string{system})) {
				t.Error("split CIDR request lost the requested tags")
			}
			w.Header().Set("Location", "/zstack/v1/api-jobs/example-cidr")
			w.WriteHeader(http.StatusAccepted)
		case "GET " + api + "api-jobs/example-cidr":
			polls++
			rows[first] = makeRange(first, "example-split", "192.0.2.1", "192.0.2.99", "192.0.2.0/24", "192.0.2.100")
			rows[second] = makeRange(second, "example-split", "192.0.2.101", "192.0.2.254", "192.0.2.0/24", "192.0.2.100")
			if partial {
				detail(rows[first])
			} else {
				send(row{"inventory": rows[first], "inventories": []row{rows[first], rows[second]}})
			}
		case "DELETE " + api + "l3-networks/ip-ranges/" + exact:
			writes++
			if used || r.URL.Query().Get("deleteMode") != "Permissive" {
				t.Error("incorrect IP range deletion")
			}
			delete(rows, exact)
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected route %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "range", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "range", "-o", "json", "--error-format", "json"}, args...)...)
	}
	split := func(flags ...string) result {
		return run(append([]string{"port-group", "add-ip-range", port, "--vswitch", parent, "--name", "example-split",
			"--cidr", "192.0.2.0/24", "--gateway", "192.0.2.100"}, flags...)...)
	}
	split("--resource-uuid", exact, "--yes").diagnostic(t, 2, "invalid_arguments")
	split("--tag", "bad-uuid", "--yes").diagnostic(t, 2, "invalid_arguments")
	split("--tag", pattern+","+strings.ToUpper(pattern), "--yes").diagnostic(t, 2, "invalid_arguments")
	split("--system-tag", " ", "--yes").diagnostic(t, 2, "invalid_arguments")
	split("--dry-run").check(t, 0)
	legacySplit := func(flags ...string) result {
		return run(append([]string{"l3-network", "add-ip-range", "example-port-group", "--name", "example-split",
			"--cidr", "192.0.2.0/24", "--gateway", "192.0.2.100"}, flags...)...)
	}
	preview := legacySplit("--tag", pattern, "--user-tag", user, "--system-tag", system, "--dry-run")
	preview.check(t, 0)
	if !strings.Contains(preview.out, `"tagTargetUuid": "`+port+`"`) || !strings.Contains(preview.out, `"tagCount": 3`) ||
		strings.Contains(preview.out, user) || strings.Contains(preview.out, system) {
		t.Fatalf("range preview did not identify the parent tag target without tag values: %s", preview.out)
	}
	lock.Lock()
	if writes != 0 || tagReads != 0 {
		t.Fatal("range preview contacted a tag API or caused a write")
	}
	partial, denyIPAM = true, true
	lock.Unlock()
	split("--yes").diagnostic(t, 5, "conflict")
	lock.Lock()
	denyIPAM = false
	lock.Unlock()
	unknown := split("--yes")
	unknown.check(t, 5)
	if !strings.Contains(unknown.out, `"outcome": "unknown"`) {
		t.Fatalf("partial CIDR result was accepted: %+v", unknown)
	}
	split("--yes").diagnostic(t, 5, "conflict")
	lock.Lock()
	partial, verifyTags = false, true
	delete(rows, first)
	delete(rows, second)
	lock.Unlock()
	verified := legacySplit("--tag", pattern, "--user-tag", user, "--system-tag", system, "--yes", "-o", "table", "--fields", "startIp,uuid,portGroupUuid,operationStatus")
	verified.check(t, 0)
	rowsOut := strings.Split(strings.TrimSpace(verified.out), "\n")
	if len(rowsOut) != 3 || strings.Join(strings.Fields(rowsOut[0]), " ") != "START IP UUID PORT GROUP UUID OPERATION STATUS" ||
		strings.Join(strings.Fields(rowsOut[1]), " ") != "192.0.2.1 "+first+" "+port+" succeeded" ||
		strings.Join(strings.Fields(rowsOut[2]), " ") != "192.0.2.101 "+second+" "+port+" succeeded" {
		t.Fatalf("split result did not show both confirmed range rows: %s", verified.out)
	}
	lock.Lock()
	wrongOwner = true
	lock.Unlock()
	explicit := func() result {
		return run("port-group", "add-ip-range", port, "--vswitch", parent, "--name", "example-exact", "--resource-uuid", exact,
			"--start-ip", "198.51.100.10", "--end-ip", "198.51.100.20", "--netmask", mask, "--gateway", "198.51.100.1", "--user-tag", user, "--yes")
	}
	foreignTags := explicit()
	foreignTags.check(t, 8)
	if !strings.Contains(foreignTags.out, `"outcome": "unknown"`) || !strings.Contains(foreignTags.out, exact) {
		t.Fatalf("foreign tag readback hid the confirmed range identity: %+v", foreignTags)
	}
	run("delete", "ip-range", foreign, "--port-group", port, "--vswitch", parent, "--yes").diagnostic(t, 5, "conflict")
	remove := func(flag string) result {
		return run("delete", "ip-range", exact, "--port-group", port, "--vswitch", parent, flag)
	}
	lock.Lock()
	used = true
	lock.Unlock()
	remove("--yes").diagnostic(t, 5, "conflict")
	lock.Lock()
	used = false
	lock.Unlock()
	remove("--dry-run").check(t, 0)
	run("delete", "ip-range", exact, "--yes").check(t, 0)
	lock.Lock()
	rejectAfterRange = true
	lock.Unlock()
	failed := explicit()
	failed.check(t, 5)
	if !strings.Contains(failed.out, `"outcome": "unknown"`) || !strings.Contains(failed.out, exact) ||
		!strings.Contains(failed.err, `"phase":"resource"`) || strings.Contains(failed.err, "synthetic tag rejection") {
		t.Fatalf("tag rejection after persistence should report an unknown resource result: %+v", failed)
	}
	remove("--yes").check(t, 0)
	lock.Lock()
	defer lock.Unlock()
	if writes != 6 || polls != 2 || tagReads != 3 || rows[exact] != nil || len(rows) != 2 {
		t.Errorf("unexpected range effects: writes %d, polls %d, remaining %d", writes, polls, len(rows))
	}
}

func TestPortGroupIPv6RangesCLI(t *testing.T) {
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		api       = "/zstack/v1/"
		port      = "8b000000000000000000000000000001"
		parent    = "8b000000000000000000000000000002"
		l2        = "8b000000000000000000000000000003"
		cidrID    = "8b000000000000000000000000000004"
		interval  = "8b000000000000000000000000000005"
		job       = "synthetic-ipv6-cidr"
		network   = "l3-networks/"
		stateful  = "Stateful-DHCP"
		stateless = "Stateless-DHCP"
		systemTag = "synthetic-ipv6::policy"
	)
	type row map[string]any
	var lock sync.Mutex
	var writes, polls int
	var wrongMode, cidrPool bool
	rows := map[string]row{}
	mask := func(prefix int) string {
		return netip.AddrFrom16([16]byte(net.CIDRMask(prefix, 128))).StringExpanded()
	}
	makeRange := func(id, name, start, end, network, gateway, mask, mode string, prefix int) row {
		return row{"uuid": id, "l3NetworkUuid": port, "name": name, "startIp": start, "endIp": end, "networkCidr": network,
			"gateway": gateway, "netmask": mask, "ipRangeType": "Normal", "ipVersion": 6, "addressMode": mode, "prefixLen": prefix}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lock.Lock()
		defer lock.Unlock()
		w.Header().Set("Content-Type", "application/json")
		send := func(value row) { _ = json.NewEncoder(w).Encode(value) }
		detail := func(value row) { send(row{"inventory": value}) }
		switch r.Method + " " + r.URL.Path {
		case "GET " + api + "l2-networks/virtual-switch/" + parent:
			detail(row{"uuid": parent})
		case "GET " + api + network + "port-group/" + port:
			detail(row{"uuid": port, "vSwitchUuid": parent, "l2NetworkUuid": l2, "type": "portGroup", "vlanId": 100, "vlanMode": "ACCESS", "enableIPAM": true})
		case "GET " + api + "l2-networks/port-group/" + l2:
			detail(row{"uuid": l2, "vSwitchUuid": parent, "type": "portGroup", "vlanId": 100, "vlanMode": "ACCESS"})
		case "GET " + api + network + "ip-ranges":
			filter := r.URL.Query()["q"]
			if !slices.Contains(filter, "l3NetworkUuid="+port) {
				t.Error("range lookup did not pin the port group")
			}
			selected := []row{}
			for _, value := range rows {
				if slices.Contains(filter, "name="+value["name"].(string)) {
					selected = append(selected, value)
				}
			}
			send(row{"inventories": selected, "total": len(selected)})
		case "GET " + api + network + "ip-ranges/" + cidrID, "GET " + api + network + "ip-ranges/" + interval:
			id := r.URL.Path[strings.LastIndexByte(r.URL.Path, '/')+1:]
			if found := rows[id]; found != nil {
				detail(found)
			} else {
				send(row{"inventories": []row{}})
			}
		case "POST " + api + network + port + "/ipv6-ranges/by-cidr":
			writes++
			var request struct {
				Params     row
				SystemTags []string
			}
			cidr, mode, kind := "2001:db8::/126", stateful, "Normal"
			if cidrPool {
				cidr, mode, kind = "2001:db8::/64", "SLAAC", "AddressPool"
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Params["resourceUuid"] != cidrID ||
				request.Params["name"] != "synthetic-cidr" || request.Params["networkCidr"] != cidr ||
				request.Params["addressMode"] != mode || request.Params["ipRangeType"] != kind ||
				request.Params["gateway"] != nil || request.Params["prefixLen"] != nil || !slices.Equal(request.SystemTags, []string{systemTag}) {
				t.Errorf("unexpected IPv6 CIDR request: %+v (%v)", request, err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.Header().Set("Location", api+"api-jobs/"+job)
			w.WriteHeader(http.StatusAccepted)
		case "GET " + api + "api-jobs/" + job:
			polls++
			rows[cidrID] = makeRange(cidrID, "synthetic-cidr", "2001:db8::2", "2001:db8::3", "2001:db8:0:0:0:0:0:0/126", "2001:db8::1", mask(126), stateful, 126)
			if cidrPool {
				rows[cidrID] = makeRange(cidrID, "synthetic-cidr", "2001:db8::2", "2001:db8::ffff:ffff:ffff:ffff", "2001:db8::/64", "", mask(64), "SLAAC", 64)
				rows[cidrID]["ipRangeType"] = "AddressPool"
				delete(rows[cidrID], "gateway")
			}
			send(row{"inventory": rows[cidrID], "inventories": []row{rows[cidrID]}})
		case "POST " + api + network + port + "/ipv6-ranges":
			writes++
			var request struct {
				Params     row
				SystemTags []string
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Params["resourceUuid"] != interval ||
				request.Params["name"] != "synthetic-interval" || request.Params["startIp"] != "2001:db8:1::10" ||
				request.Params["endIp"] != "2001:db8:1::20" || request.Params["gateway"] != "2001:db8:1::1" ||
				request.Params["prefixLen"] != float64(64) || request.Params["addressMode"] != stateless || request.Params["netmask"] != nil ||
				!slices.Equal(request.SystemTags, []string{systemTag}) {
				t.Errorf("unexpected IPv6 interval request: %+v (%v)", request, err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			mode := stateless
			if wrongMode {
				mode = stateful
			}
			rows[interval] = makeRange(interval, "synthetic-interval", "2001:db8:1:0:0:0:0:10", "2001:db8:1::20", "2001:db8:1::/64", "2001:DB8:1:0:0:0:0:1", mask(64), mode, 64)
			detail(rows[interval])
		default:
			t.Errorf("unexpected route %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "range", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "range", "-o", "json", "--error-format", "json", "port-group", "add-ip-range", port, "--vswitch", parent}, args...)...)
	}
	for _, flags := range [][]string{
		{"--cidr", "2001:db8::/64"},
		{"--cidr", "2001:db8::/126", "--address-mode", "SLAAC"},
		{"--cidr", "2001:db8::/64", "--address-mode", stateful, "--gateway", "2001:db8::1"},
		{"--cidr", "2001:db8::2/64", "--address-mode", stateful},
		{"--cidr", "192.0.2.0/24", "--address-mode", stateful},
		{"--start-ip", "2001:db8:1::10", "--end-ip", "2001:db8:1::20", "--gateway", "2001:db8:1::11", "--prefix-len", "64", "--address-mode", stateless},
	} {
		run(append([]string{"--name", "synthetic-invalid", "--yes"}, flags...)...).diagnostic(t, 2, "invalid_arguments")
	}
	cidrArgs := []string{"--name", "synthetic-cidr", "--resource-uuid", cidrID, "--address-mode", stateful, "--cidr", "2001:0DB8::/126", "--system-tag", systemTag}
	run(append(cidrArgs, "--dry-run")...).check(t, 0)
	run(append(cidrArgs, "--yes")...).check(t, 0)
	lock.Lock()
	delete(rows, cidrID)
	cidrPool = true
	lock.Unlock()
	run("--name", "synthetic-cidr", "--resource-uuid", cidrID, "--address-mode", "SLAAC", "--cidr", "2001:db8::/64", "--type", "AddressPool", "--system-tag", systemTag, "--yes").check(t, 0)
	intervalArgs := []string{"--name", "synthetic-interval", "--resource-uuid", interval, "--address-mode", stateless, "--prefix-len", "64",
		"--start-ip", "2001:0db8:0001:0:0:0:0:10", "--end-ip", "2001:db8:1::20", "--gateway", "2001:db8:1::1", "--system-tag", systemTag}
	run(append(intervalArgs, "--yes")...).check(t, 0)
	lock.Lock()
	delete(rows, interval)
	wrongMode = true
	lock.Unlock()
	unknown := run(append(intervalArgs, "--yes")...)
	unknown.check(t, 5)
	if !strings.Contains(unknown.out, `"outcome": "unknown"`) || !strings.Contains(unknown.out, interval) {
		t.Fatalf("wrong IPv6 address mode must preserve the confirmed UUID and mark the result unknown: %+v", unknown)
	}
	lock.Lock()
	defer lock.Unlock()
	if writes != 4 || polls != 2 {
		t.Fatalf("unexpected IPv6 writes or job polls: %d writes, %d polls", writes, polls)
	}
}
