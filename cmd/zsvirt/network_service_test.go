package main

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestNetworkServiceCLI(t *testing.T) {
	t.Run("native port group", func(t *testing.T) { testNetworkServiceCLI(t, false) })
	t.Run("basic L3", func(t *testing.T) { testNetworkServiceCLI(t, true) })
}

func testNetworkServiceCLI(t *testing.T, basic bool) {
	t.Helper()
	requireManagementTransport(t)
	dir := t.TempDir()
	t.Setenv("ZSVIRT_CONFIG", filepath.Join(dir, "config.yaml"))
	t.Setenv("ZSVIRT_CA_FILE", "")
	binary := testCLI(t, dir)
	const (
		api        = "/zstack/v1/"
		port       = "8a000000000000000000000000000001"
		parent     = "8a000000000000000000000000000002"
		l2         = "8a000000000000000000000000000003"
		vm         = "8a000000000000000000000000000004"
		nic        = "8a000000000000000000000000000005"
		other      = "8a000000000000000000000000000006"
		groupID    = "8a000000000000000000000000000007"
		ruleID     = "8a000000000000000000000000000008"
		defaultID  = "8a000000000000000000000000000009"
		vipID      = "8a000000000000000000000000000010"
		eipID      = "8a000000000000000000000000000011"
		rangeID    = "8a000000000000000000000000000012"
		usedIP     = "8a000000000000000000000000000013"
		foreignIP  = "8a000000000000000000000000000014"
		tagID      = "8a000000000000000000000000000015"
		vipIPv4    = "8a000000000000000000000000000016"
		forwardID  = "8a000000000000000000000000000017"
		zone       = "8a000000000000000000000000000018"
		driftZone  = "8a000000000000000000000000000019"
		balancerID = "8a00000000000000000000000000001a"
		backendID  = "8a00000000000000000000000000001b"
		publicIP   = "2001:db8:1::10"
		guestIP    = "2001:db8:2::10"
	)
	type row map[string]any
	var lock sync.Mutex
	var group, rule, vip, eip, forwarding, balancer row
	var ruleReceipt row
	var attached, member, falseAttachment bool
	var disableService, driftVIPNetwork bool
	var externalGroupRule bool
	var omitNewRuleInReceipt bool
	var retainEIPBinding bool
	var eipBindingRead, nicOwnerRead int
	var requests, writes, polls, candidatePages int
	defaultRule := row{"uuid": defaultID, "securityGroupUuid": groupID, "remoteSecurityGroupUuid": groupID, "priority": 0}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lock.Lock()
		defer lock.Unlock()
		requests++
		w.Header().Set("Content-Type", "application/json")
		send := func(value row) { _ = json.NewEncoder(w).Encode(value) }
		detail := func(value row) {
			if value == nil {
				send(row{"inventories": []row{}})
			} else {
				send(row{"inventory": value})
			}
		}
		groupView := func() row {
			if group != nil {
				ports := []string{}
				if attached {
					ports = append(ports, port)
				}
				group["attachedL3NetworkUuids"] = ports
			}
			return group
		}
		request := func(key string) row {
			var request map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request[key] == nil {
				t.Errorf("missing typed request envelope %s at %s: %v", key, r.URL.Path, err)
			}
			var params row
			if err := json.Unmarshal(request[key], &params); err != nil {
				t.Errorf("invalid typed request at %s: %v", r.URL.Path, err)
			}
			if r.Method == http.MethodPost && r.URL.Path == api+"vips" {
				systemTags, userTags := string(request["systemTags"]), string(request["userTags"])
				tags, _ := params["tagUuids"].([]any)
				if systemTags != `["example-system"]` || userTags != `["example-user"]` || len(tags) != 1 || tags[0] != tagID {
					t.Error("VIP creation did not retain the tag UUIDs and top-level tags")
				}
			}
			return params
		}
		create := func(id string) row {
			p := request("params")
			if p["resourceUuid"] != id || p["name"] != "example-service" {
				t.Errorf("unexpected identity in creation for %s: %+v", id, p)
			}
			return row{"uuid": id, "name": p["name"], "state": "Enabled"}
		}
		update := func(value row, key string) {
			p := request(key)
			if p["name"] != "example-renamed" || p["description"] != "example description" {
				t.Errorf("unexpected update for %s: %+v", key, p)
			}
			value["name"], value["description"] = p["name"], p["description"]
			detail(value)
		}
		if r.Method != http.MethodGet {
			writes++
		}
		switch r.Method + " " + r.URL.Path {
		case "GET " + api + "l2-networks/virtual-switch/" + parent:
			detail(row{"uuid": parent})
		case "GET " + api + "l2-networks/port-group/" + l2:
			detail(row{"uuid": l2, "vSwitchUuid": parent, "type": "portGroup", "vlanId": 100, "vlanMode": "ACCESS"})
		case "GET " + api + "l3-networks/port-group/" + port:
			if basic {
				detail(nil)
			} else {
				detail(row{"uuid": port, "vSwitchUuid": parent, "l2NetworkUuid": l2, "type": "portGroup", "vlanId": 100, "vlanMode": "ACCESS",
					"networkServices": []row{{"networkServiceType": "SecurityGroup"}}})
			}
		case "GET " + api + "l3-networks/" + port, "GET " + api + "l3-networks":
			l3 := row{"uuid": port, "name": "example-basic", "type": "portGroup"}
			if basic {
				l3["type"], l3["l2NetworkUuid"], l3["zoneUuid"] = "L3BasicNetwork", l2, zone
				if !disableService {
					l3["networkServices"] = []row{{"networkServiceType": "SecurityGroup"}}
				}
			}
			if r.URL.Path == api+"l3-networks" {
				if !basic || r.URL.Query().Get("q") != "name=example-basic" {
					t.Error("unexpected network name lookup")
				}
				send(row{"inventories": []row{l3}, "total": 1})
			} else {
				detail(l3)
			}
		case "GET " + api + "l2-networks/" + l2:
			zoneID := zone
			if driftVIPNetwork && vip != nil {
				zoneID = driftZone
			}
			detail(row{"uuid": l2, "type": "L2VlanNetwork", "zoneUuid": zoneID})
		case "GET " + api + "l3-networks/ip-ranges/" + rangeID:
			detail(row{"uuid": rangeID, "l3NetworkUuid": port, "startIp": "2001:db8:1::2", "endIp": "2001:db8:1::ff", "ipVersion": 6})
		case "GET " + api + "vm-instances/" + vm:
			detail(row{"uuid": vm, "zoneUuid": zone})
		case "GET " + api + "vm-instances/nics/" + nic:
			detail(row{"uuid": nic, "vmInstanceUuid": vm, "l3NetworkUuid": port, "ip": guestIP})
		case "GET " + api + "vm-instances/nics/" + other:
			owner := vm
			if nicOwnerRead > 0 {
				nicOwnerRead--
				if nicOwnerRead == 0 {
					owner = nic
				}
			}
			detail(row{"uuid": other, "vmInstanceUuid": owner, "l3NetworkUuid": port, "ip": "192.0.2.10"})
		case "GET " + api + "l3-networks/ip-address/" + usedIP:
			detail(row{"uuid": usedIP, "vmNicUuid": other, "l3NetworkUuid": other, "ip": guestIP})
		case "GET " + api + "l3-networks/ip-address/" + foreignIP:
			detail(row{"uuid": foreignIP, "vmNicUuid": nic, "l3NetworkUuid": other, "ip": guestIP})
		case "GET " + api + "security-groups/" + groupID:
			detail(groupView())
		case "POST " + api + "security-groups":
			group = create(groupID)
			detail(groupView())
		case "PUT " + api + "security-groups/" + groupID + "/actions":
			update(group, "updateSecurityGroup")
		case "POST " + api + "security-groups/" + groupID + "/l3-networks/" + port:
			attached = true
			detail(groupView())
		case "DELETE " + api + "security-groups/" + groupID + "/l3-networks/" + port:
			attached = false
			detail(groupView())
		case "GET " + api + "security-groups/vm-instances/nics":
			filters := r.URL.Query()["q"]
			if len(filters) == 0 || filters[0] != "securityGroupUuid="+groupID {
				t.Errorf("unscoped security group NIC lookup: %v", filters)
			}
			if len(filters) > 1 && strings.HasPrefix(filters[1], "vmNic.l3NetworkUuid=") && filters[1] != "vmNic.l3NetworkUuid="+port {
				t.Error("NIC dependency lookup used a different L3")
			}
			members := []row{}
			if member {
				members = append(members, row{"securityGroupUuid": groupID, "vmNicUuid": nic, "vmInstanceUuid": vm})
			}
			send(row{"inventories": members, "total": len(members)})
		case "POST " + api + "security-groups/" + groupID + "/vm-instances/nics":
			p := request("params")
			nics, _ := p["vmNicUuids"].([]any)
			if len(nics) != 1 || nics[0] != nic {
				t.Errorf("unscoped NIC addition: %+v", p)
			}
			w.Header().Set("Location", api+"api-jobs/example-member")
			w.WriteHeader(http.StatusAccepted)
		case "GET " + api + "api-jobs/example-member":
			polls++
			member = !falseAttachment
			send(row{})
		case "DELETE " + api + "security-groups/" + groupID + "/vm-instances/nics":
			if r.URL.Query().Get("vmNicUuids") != nic {
				t.Error("NIC deletion needs the exact relationship")
			}
			member = false
			w.WriteHeader(http.StatusNoContent)
		case "GET " + api + "security-groups/rules":
			rows := []row{}
			filters := r.URL.Query()["q"]
			switch {
			case len(filters) == 1 && filters[0] == "securityGroupUuid="+groupID:
				rows = append(rows, defaultRule)
				if rule != nil {
					rows = append(rows, rule)
				}
			case len(filters) > 0 && filters[0] == "remoteSecurityGroupUuid="+groupID:
				if len(filters) == 1 {
					rows = append(rows, defaultRule)
				} else if len(filters) != 2 || filters[1] != "securityGroupUuid!="+groupID {
					t.Errorf("unexpected scope for dependency lookup: %v", filters)
				}
				if externalGroupRule {
					rows = append(rows, row{"uuid": ruleID, "securityGroupUuid": other, "remoteSecurityGroupUuid": groupID})
				}
			default:
				t.Errorf("unexpected scope for group rule lookup: %v", filters)
			}
			send(row{"inventories": rows, "total": len(rows)})
		case "GET " + api + "security-groups/rules/" + ruleID:
			detail(rule)
		case "GET " + api + "security-groups/rules/" + defaultID:
			detail(defaultRule)
		case "POST " + api + "security-groups/" + groupID + "/rules":
			p := request("params")
			rules, _ := p["rules"].([]any)
			if len(rules) != 1 {
				t.Errorf("expected one rule: %+v", p)
				break
			}
			requested, _ := rules[0].(map[string]any)
			if requested["type"] != "Ingress" || requested["protocol"] != "TCP" ||
				requested["srcIpRange"] != "192.0.2.0/24" || requested["dstPortRange"] != "443" ||
				requested["action"] != "ACCEPT" || requested["state"] != "Enabled" ||
				requested["ipVersion"] != float64(4) || p["priority"] != float64(1) {
				t.Errorf("unexpected rule parameters: %+v", p)
			}
			rule = requested
			rule["uuid"], rule["securityGroupUuid"], rule["priority"] = ruleID, groupID, 1
			receiptRules := []row{defaultRule}
			if !omitNewRuleInReceipt {
				receiptRules = append(receiptRules, rule)
			}
			ruleReceipt = row{"uuid": groupID, "rules": receiptRules}
			w.Header().Set("Location", api+"api-jobs/example-rule")
			w.WriteHeader(http.StatusAccepted)
		case "GET " + api + "api-jobs/example-rule":
			polls++
			detail(ruleReceipt)
		case "DELETE " + api + "security-groups/rules":
			if r.URL.Query().Get("ruleUuids") != ruleID {
				t.Error("rule deletion omitted its exact UUID")
			}
			rule = nil
			detail(groupView())
		case "DELETE " + api + "security-groups/" + groupID:
			group = nil
			w.WriteHeader(http.StatusNoContent)
		case "GET " + api + "vips/" + vipID:
			detail(vip)
		case "GET " + api + "vips/" + vipIPv4:
			detail(row{"uuid": vipIPv4, "l3NetworkUuid": other, "ip": "198.51.100.5", "state": "Enabled"})
		case "POST " + api + "vips":
			p := request("params")
			if p["resourceUuid"] != vipID || p["name"] != "example-service" || p["ipVersion"] != float64(6) ||
				p["l3NetworkUuid"] != port || p["ipRangeUuid"] != rangeID || p["requiredIp"] != publicIP {
				t.Errorf("VIP wire parameters did not preserve the typed detail and IP family: %+v", p)
			}
			vip = row{"uuid": vipID, "name": p["name"], "state": "Enabled", "system": false, "l3NetworkUuid": port, "ipRangeUuid": rangeID, "ip": publicIP}
			detail(vip)
		case "PUT " + api + "vips/" + vipID + "/actions":
			update(vip, "updateVip")
		case "DELETE " + api + "vips/" + vipID:
			vip = nil
			w.WriteHeader(http.StatusNoContent)
		case "GET " + api + "load-balancers/" + balancerID:
			detail(balancer)
		case "POST " + api + "load-balancers":
			p := request("params")
			if !basic || vip == nil || vip["l3NetworkUuid"] != port || p["vipUuid"] != vipID || p["resourceUuid"] != balancerID {
				t.Error("load balancer creation lost the basic L3 VIP identity")
			}
			balancer = row{"uuid": balancerID, "name": p["name"], "type": p["type"], "vipUuid": vipID, "serverGroupUuid": backendID}
			vip["useFor"] = "LoadBalancer"
			detail(balancer)
		case "GET " + api + "load-balancers/listeners", "GET " + api + "load-balancers/servergroups",
			"GET " + api + "load-balancers/servergroups/" + backendID:
			path := r.URL.Path
			group := row{"uuid": backendID, "loadBalancerUuid": balancerID}
			if path == api+"load-balancers/servergroups/"+backendID {
				if balancer == nil {
					detail(nil)
				} else {
					detail(group)
				}
				break
			}
			if r.URL.Query().Get("q") != "loadBalancerUuid="+balancerID {
				t.Error("load balancer lookup omitted the exact parent")
			}
			items := []row{}
			if path == api+"load-balancers/servergroups" && balancer != nil {
				items = append(items, group)
			}
			send(row{"inventories": items, "total": len(items)})
		case "DELETE " + api + "load-balancers/" + balancerID:
			balancer = nil
			delete(vip, "useFor")
			w.WriteHeader(http.StatusNoContent)
		case "GET " + api + "eips":
			items := []row{}
			switch r.URL.Query().Get("q") {
			case "vipUuid=" + vipID:
				if eip != nil {
					items = append(items, eip)
				}
			case "name=example-renamed":
				if eip != nil && eip["name"] == "example-renamed" {
					items = append(items, eip)
				}
			default:
				t.Error("EIP read must use an exact name or VIP scope")
			}
			send(row{"inventories": items, "total": len(items)})
		case "GET " + api + "eips/" + eipID:
			if eipBindingRead > 0 {
				eipBindingRead--
				if eipBindingRead == 0 {
					observed := maps.Clone(eip)
					observed["vmNicUuid"] = nic
					detail(observed)
					break
				}
			}
			detail(eip)
		case "POST " + api + "eips":
			eip = create(eipID)
			eip["vipUuid"], eip["vipIp"] = vipID, publicIP
			detail(eip)
		case "PUT " + api + "eips/" + eipID + "/actions":
			update(eip, "updateEip")
		case "GET " + api + "eips/" + eipID + "/vm-instances/candidate-nics":
			candidatePages++
			if r.URL.Query().Get("vmUuid") != vm {
				t.Error("EIP candidates must be scoped to the owner VM")
			}
			switch r.URL.Query().Get("start") {
			case "0":
				send(row{"inventories": []row{{"uuid": nic}}, "more": true, "start": 100})
			case "100":
				send(row{"inventories": []row{{"uuid": other, "vmInstanceUuid": vm}}, "more": false})
			default:
				t.Error("invalid EIP candidate cursor")
			}
		case "POST " + api + "eips/" + eipID + "/vm-instances/nics/" + other:
			if p := request("params"); p["usedIpUuid"] != usedIP {
				t.Error("EIP attachment omitted its exact address allocation")
			}
			eip["vmNicUuid"], eip["guestIp"] = other, guestIP
			detail(eip)
		case "DELETE " + api + "eips/" + eipID + "/vm-instances/nics":
			if !retainEIPBinding {
				delete(eip, "vmNicUuid")
				delete(eip, "guestIp")
			}
			detail(eip)
		case "DELETE " + api + "eips/" + eipID:
			eip = nil
			w.WriteHeader(http.StatusNoContent)
		case "GET " + api + "port-forwarding":
			items := []row{}
			selector := r.URL.Query().Get("q")
			if selector != "name=example-forwarding" && selector != "vipUuid="+vipID {
				t.Error("forwarding read must use an exact name or VIP scope")
			}
			if forwarding != nil && (selector == "name="+forwarding["name"].(string) || selector == "vipUuid="+forwarding["vipUuid"].(string)) {
				items = append(items, forwarding)
			}
			send(row{"inventories": items, "total": len(items)})
		case "GET " + api + "port-forwarding/" + forwardID:
			detail(forwarding)
		case "POST " + api + "port-forwarding":
			p := request("params")
			if p["resourceUuid"] != forwardID || p["vipUuid"] != vipIPv4 || p["protocolType"] != "TCP" ||
				p["vipPortStart"] != float64(8443) || p["vipPortEnd"] != float64(8444) ||
				p["privatePortStart"] != float64(443) || p["privatePortEnd"] != float64(444) || p["allowedCidr"] != "203.0.113.0/24" {
				t.Errorf("forwarding contract changed: %+v", p)
			}
			forwarding = p
			forwarding["uuid"], forwarding["vipIp"], forwarding["state"] = forwardID, "198.51.100.5", "Enabled"
			detail(forwarding)
		case "GET " + api + "port-forwarding/" + forwardID + "/vm-instances/candidate-nics":
			send(row{"inventories": []row{{"uuid": other}}})
		case "POST " + api + "port-forwarding/" + forwardID + "/vm-instances/nics/" + other:
			forwarding["vmNicUuid"], forwarding["guestIp"] = other, "192.0.2.10"
			detail(forwarding)
		case "DELETE " + api + "port-forwarding/" + forwardID + "/vm-instances/nics":
			delete(forwarding, "vmNicUuid")
			delete(forwarding, "guestIp")
			detail(forwarding)
		case "DELETE " + api + "port-forwarding/" + forwardID:
			forwarding = nil
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected service route: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	binary("synthetic-secret", "login", server.URL, "--context-name", "network-services", "--ak", "synthetic-access", "--access-key-secret-stdin").check(t, 0)
	run := func(args ...string) result {
		return binary("", append([]string{"--context", "network-services", "-o", "json", "--error-format", "json"}, args...)...)
	}
	lock.Lock()
	before := requests
	lock.Unlock()
	run("eip", "attach", eipID, "--nic", other, "--yes", "--fields", "vipUuid").diagnostic(t, 2, "invalid_arguments")
	run("port-forwarding", "detach", forwardID, "--nic", other, "--dry-run", "-o", "table", "--fields", "unknown").diagnostic(t, 2, "invalid_arguments")
	run("security-group", "delete-rule", ruleID, "--yes", "-o", "table", "--fields", "unknown").diagnostic(t, 2, "invalid_arguments")
	lock.Lock()
	after := requests
	lock.Unlock()
	if after != before {
		t.Fatal("invalid table selection reached the management API")
	}
	run("create", "security-group", "example-service", "--resource-uuid", groupID).diagnostic(t, 2, "invalid_arguments")
	preview := run("create", "security-group", "example-service", "--resource-uuid", groupID, "--dry-run")
	preview.check(t, 0)
	if !strings.Contains(preview.out, `"status": "skipped"`) {
		t.Fatalf("expected a preview, got %s", preview.out)
	}
	run("create", "security-group", "example-service", "--resource-uuid", groupID, "--yes").check(t, 0)
	checkServiceTable(t, run("update", "security-group", groupID, "--name", "example-renamed", "--description", "example description", "--yes", "-o", "table", "--fields", "name,uuid,operationStatus"),
		"NAME UUID OPERATION STATUS", "example-renamed "+groupID+" succeeded")
	run("security-group", "add-nic", groupID, "--nic", nic, "--yes").diagnostic(t, 5, "conflict")
	attach := []string{"security-group", "attach-l3", groupID, "--l3-network", port}
	detach := []string{"security-group", "detach-port-group", groupID, "--port-group", port, "--yes"}
	vipSelector := []string{"--port-group", port}
	column, header := "portGroupUuid", "PORT GROUP UUID"
	if basic {
		attach[4] = "example-basic"
		detach = []string{"security-group", "detach-l3", groupID, "--l3-network", port, "--yes"}
		vipSelector = []string{"--l3-network", "example-basic"}
		column, header = "l3NetworkUuid", "L3 NETWORK UUID"
		run("security-group", "attach-l3", groupID, "--l3-network", port, "--vswitch", parent, "--yes").diagnostic(t, 2, "invalid_arguments")
		lock.Lock()
		disableService = true
		lock.Unlock()
		run(append(attach, "--yes")...).diagnostic(t, 5, "conflict")
		lock.Lock()
		disableService = false
		lock.Unlock()
	} else {
		attach = append(attach, "--vswitch", parent)
	}
	checkServiceTable(t, run(append(attach, "--dry-run", "-o", "table", "--fields", column+",attachedL3NetworkUuids,operationStatus")...),
		header+" ATTACHED L3 NETWORK UUIDS OPERATION STATUS", port+" [] skipped")
	groupPreview := append([]string{"sg", "--dry-run", "--fields", column + ",attachedL3NetworkUuids,operationStatus"}, attach[1:]...)
	checkServiceTable(t, run(append(groupPreview, "-o", "table")...),
		header+" ATTACHED L3 NETWORK UUIDS OPERATION STATUS", port+" [] skipped")
	checkServiceTable(t, run(append(attach, "--yes", "-o", "table", "--fields", column+",attachedL3NetworkUuids,operationStatus")...),
		header+" ATTACHED L3 NETWORK UUIDS OPERATION STATUS", port+" ["+port+"] succeeded")
	checkServiceTable(t, run("security-group", "add-nic", groupID, "--nic", nic, "--vm", vm, "--yes", "-o", "table", "--fields", "nicUuid,vmUuid,member,operationStatus"),
		"NIC UUID VM UUID MEMBER OPERATION STATUS", nic+" "+vm+" true succeeded")
	run(detach...).diagnostic(t, 5, "conflict")
	run("delete", "security-group", groupID, "--yes").diagnostic(t, 5, "conflict")
	run("security-group", "add-rule", groupID, "--type", "Ingress", "--protocol", "TCP", "--start-port", "443", "--yes").diagnostic(t, 2, "invalid_arguments")
	checkServiceTable(t, run("security-group", "add-rule", groupID, "--type", "Ingress", "--protocol", "TCP",
		"--start-port", "443", "--end-port", "443", "--cidr", "192.0.2.7/24", "--priority", "1", "--dry-run", "-o", "table", "--fields", "securityGroupUuid,ruleUuid,uuid,srcIpRange,operationStatus"),
		"SECURITY GROUP UUID RULE UUID UUID SRC IP RANGE OPERATION STATUS", groupID+" 192.0.2.0/24 skipped")
	lock.Lock()
	omitNewRuleInReceipt = true
	lock.Unlock()
	unboundRule := run("security-group", "add-rule", groupID, "--type", "Ingress", "--protocol", "TCP",
		"--start-port", "443", "--end-port", "443", "--cidr", "192.0.2.7/24", "--priority", "1", "--yes")
	unboundRule.check(t, 5)
	if !strings.Contains(unboundRule.out, `"outcome": "unknown"`) || strings.Contains(unboundRule.out, ruleID) {
		t.Fatalf("rule readback accepted an identity absent from the receipt: %s", unboundRule.out)
	}
	run("security-group", "delete-rule", ruleID, "--security-group", groupID, "--yes").check(t, 0)
	lock.Lock()
	omitNewRuleInReceipt = false
	lock.Unlock()
	checkServiceTable(t, run("security-group", "add-rule", groupID, "--type", "Ingress", "--protocol", "TCP",
		"--start-port", "443", "--end-port", "443", "--cidr", "192.0.2.7/24", "--priority", "1", "--yes", "-o", "table", "--fields", "securityGroupUuid,ruleUuid,uuid,priority,operationStatus"),
		"SECURITY GROUP UUID RULE UUID UUID PRIORITY OPERATION STATUS", groupID+" "+ruleID+" "+ruleID+" 1 succeeded")
	run("security-group", "delete-rule", defaultID, "--yes").diagnostic(t, 5, "conflict")
	run("security-group", "delete-rule", ruleID, "--security-group", other, "--yes").diagnostic(t, 5, "conflict")
	checkServiceTable(t, run("security-group", "delete-rule", ruleID, "--security-group", groupID, "--yes", "-o", "table", "--fields", "ruleUuid,securityGroupUuid,protocol,operationStatus"),
		"RULE UUID SECURITY GROUP UUID PROTOCOL OPERATION STATUS", ruleID+" "+groupID+" TCP succeeded")
	checkServiceTable(t, run("security-group", "remove-nic", groupID, "--nic", nic, "--yes", "-o", "table", "--fields", "member,nicUuid,operationStatus"),
		"MEMBER NIC UUID OPERATION STATUS", "false "+nic+" succeeded")
	lock.Lock()
	falseAttachment = true
	lock.Unlock()
	unobserved := run("security-group", "add-nic", groupID, "--nic", nic, "--yes")
	unobserved.check(t, 5)
	if !strings.Contains(unobserved.out, `"outcome": "unknown"`) {
		t.Fatalf("expected unknown outcome after stale readback: %s", unobserved.out)
	}
	checkServiceTable(t, run(append(detach, "-o", "table", "--fields", column+",attachedL3NetworkUuids,operationStatus")...),
		header+" ATTACHED L3 NETWORK UUIDS OPERATION STATUS", port+" [] succeeded")
	lock.Lock()
	externalGroupRule = true
	lock.Unlock()
	run("delete", "security-group", groupID, "--yes").diagnostic(t, 5, "conflict")
	lock.Lock()
	externalGroupRule = false
	lock.Unlock()
	run("delete", "security-group", groupID, "--yes").check(t, 0)
	createVIP := append([]string{"create", "vip", "example-service", "--resource-uuid", vipID, "--ip-range", rangeID, "--ip-version", "6"}, vipSelector...)
	run(append(createVIP, "--required-ip", "2001:db8:3::1", "--yes")...).diagnostic(t, 5, "conflict")
	createVIP = append(createVIP, "--required-ip", publicIP, "--tag", tagID, "--system-tag", "example-system", "--user-tag", "example-user")
	if basic {
		preview := run(append(createVIP, "--dry-run")...)
		preview.check(t, 0)
		if !strings.Contains(preview.out, `"zoneUuid": "`+zone+`"`) || !strings.Contains(preview.out, `"l3NetworkUuid": "`+port+`"`) || strings.Contains(preview.out, "vSwitchUuid") {
			t.Fatalf("basic VIP preview returned the wrong network scope: %s", preview.out)
		}
	}
	run(append(createVIP, "--yes")...).check(t, 0)
	checkServiceTable(t, run("update", "vip", vipID, "--name", "example-renamed", "--description", "example description", "--yes", "-o", "table", "--fields", "l3NetworkUuid,name,operationStatus"),
		"L3 NETWORK UUID NAME OPERATION STATUS", port+" example-renamed succeeded")
	run("create", "eip", "example-service", "--resource-uuid", eipID, "--vip", vipID, "--yes").check(t, 0)
	checkServiceTable(t, run("update", "eip", eipID, "--name", "example-renamed", "--dry-run", "-o", "table", "--fields", "vipUuid,name,operationStatus"),
		"VIP UUID NAME OPERATION STATUS", vipID+" example-renamed skipped")
	run("update", "eip", eipID, "--name", "example-renamed", "--description", "example description", "--yes").check(t, 0)
	run("delete", "vip", vipID, "--yes").diagnostic(t, 5, "conflict")
	run("eip", "attach", eipID, "--yes").diagnostic(t, 2, "invalid_arguments")
	run("eip", "attach", eipID, "--nic", nic, "--yes").diagnostic(t, 5, "conflict")
	run("eip", "attach", eipID, "--nic", other, "--used-ip", foreignIP, "--yes").diagnostic(t, 5, "conflict")
	checkServiceTable(t, run("eip", "attach", eipID, "--nic", other, "--vm", vm, "--used-ip", usedIP, "--yes", "-o", "table", "--fields", "vipUuid,vmNicUuid,usedIpUuid,guestIp,operationStatus"),
		"VIP UUID VM NIC UUID USED IP UUID GUEST IP OPERATION STATUS", vipID+" "+other+" "+usedIP+" "+guestIP+" succeeded")
	run("eip", "detach", eipID, "--nic", nic, "--yes").diagnostic(t, 5, "conflict")
	run("eip", "detach", eipID).diagnostic(t, 2, "invalid_arguments")
	run("eip", "detach", eipID, "--nic=", "--dry-run").diagnostic(t, 2, "invalid_arguments")
	run("eip", "detach", eipID, "--vm", nic, "--yes").diagnostic(t, 5, "conflict")
	lock.Lock()
	eip["vmNicUuid"] = []string{other}
	lock.Unlock()
	run("eip", "detach", eipID, "--dry-run").diagnostic(t, 8, "api_failed")
	lock.Lock()
	eip["vmNicUuid"] = other
	lock.Unlock()
	run("delete", "eip", eipID, "--yes").diagnostic(t, 5, "conflict")
	checkServiceTable(t, run("eip", "--dry-run", "--fields", "nicUuid,vmNicUuid,vmUuid,operationStatus", "detach", eipID, "--nic", other, "--vm", vm, "-o", "table"),
		"NIC UUID VM NIC UUID VM UUID OPERATION STATUS", other+" "+other+" "+vm+" skipped")
	checkServiceTable(t, run("eips", "--dry-run", "--fields", "nicUuid,vmNicUuid,vmUuid,operationStatus", "detach", "example-renamed", "-o", "table"),
		"NIC UUID VM NIC UUID VM UUID OPERATION STATUS", other+" "+other+" "+vm+" skipped")
	lock.Lock()
	eipBindingRead = 2
	lock.Unlock()
	run("eips", "detach", eipID, "--yes").diagnostic(t, 5, "conflict")
	lock.Lock()
	retainEIPBinding = true
	lock.Unlock()
	unknownDetach := run("eips", "detach", eipID, "--yes")
	unknownDetach.check(t, 5)
	if !strings.Contains(unknownDetach.out, `"outcome": "unknown"`) || !strings.Contains(unknownDetach.out, other) {
		t.Fatalf("unchanged NIC binding was treated as known: %s", unknownDetach.out)
	}
	lock.Lock()
	retainEIPBinding = false
	lock.Unlock()
	checkServiceTable(t, run("eip", "detach", eipID, "--vm", vm, "--yes", "-o", "table", "--fields", "nicUuid,vmNicUuid,vmUuid,operationStatus"),
		"NIC UUID VM NIC UUID VM UUID OPERATION STATUS", other+" "+vm+" succeeded")
	checkServiceTable(t, run("eip", "detach", eipID, "--yes", "-o", "table", "--fields", "uuid,vmNicUuid,operationStatus"),
		"UUID VM NIC UUID OPERATION STATUS", eipID+" skipped")
	run("delete", "eip", eipID, "--yes").check(t, 0)
	expectedWrites := 23
	if basic {
		run("create", "load-balancer", "example-balancer", "--resource-uuid", balancerID, "--vip", vipID, "--yes").check(t, 0)
		run("delete", "vip", vipID, "--yes").diagnostic(t, 5, "conflict")
		run("delete", "load-balancer", balancerID, "--yes").check(t, 0)
		expectedWrites += 2
	}
	run("delete", "vip", vipID, "--yes").check(t, 0)
	createForwarding := []string{"create", "port-forwarding", "example-forwarding", "--resource-uuid", forwardID,
		"--protocol", "TCP", "--vip-port", "8443", "--vip-port-end", "8444", "--private-port", "443"}
	run(append(append([]string{}, createForwarding...), "--vip", vipIPv4, "--yes")...).diagnostic(t, 2, "invalid_arguments")
	createForwarding = append(createForwarding, "--private-port-end", "444", "--allowed-cidr", "203.0.113.5/24", "--vip", vipIPv4)
	run(append(append([]string{}, createForwarding...), "--dry-run")...).check(t, 0)
	run(append(createForwarding, "--yes")...).check(t, 0)
	run("port-forwarding", "attach", forwardID, "--nic", nic, "--yes").diagnostic(t, 5, "conflict")
	checkServiceTable(t, run("port-forwarding", "attach", forwardID, "--nic", other, "--vm", vm, "--yes", "-o", "table", "--fields", "vmNicUuid,vipPortStart,privatePortEnd,operationStatus"),
		"VM NIC UUID VIP PORT START PRIVATE PORT END OPERATION STATUS", other+" 8443 444 succeeded")
	run("delete", "port-forwarding", forwardID, "--yes").diagnostic(t, 5, "conflict")
	run("port-forwarding", "detach", forwardID, "--nic", nic, "--yes").diagnostic(t, 5, "conflict")
	checkServiceTable(t, run("port-forwarding", "--dry-run", "--fields", "nicUuid,vmNicUuid,vipPortStart,operationStatus", "detach", forwardID, "--nic", other, "--vm", vm, "-o", "table"),
		"NIC UUID VM NIC UUID VIP PORT START OPERATION STATUS", other+" "+other+" 8443 skipped")
	lock.Lock()
	nicOwnerRead = 2
	lock.Unlock()
	run("pf", "detach", forwardID, "--yes").diagnostic(t, 5, "conflict")
	checkServiceTable(t, run("pf", "detach", "example-forwarding", "--yes", "-o", "table", "--fields", "nicUuid,vmNicUuid,vipPortStart,operationStatus"),
		"NIC UUID VM NIC UUID VIP PORT START OPERATION STATUS", other+" 8443 succeeded")
	checkServiceTable(t, run("pf", "detach", forwardID, "--yes", "-o", "table", "--fields", "uuid,vmNicUuid,operationStatus"),
		"UUID VM NIC UUID OPERATION STATUS", forwardID+" skipped")
	run("delete", "port-forwarding", forwardID, "--yes").check(t, 0)
	if basic {
		lock.Lock()
		driftVIPNetwork = true
		lock.Unlock()
		unknown := run(append(createVIP, "--yes")...)
		unknown.check(t, 5)
		if !strings.Contains(unknown.out, `"outcome": "unknown"`) || !strings.Contains(unknown.out, vipID) {
			t.Fatalf("changed VIP backing L2 scope was treated as known: %s", unknown.out)
		}
		run("delete", "vip", vipID, "--yes").check(t, 0)
		expectedWrites += 2
	}
	lock.Lock()
	defer lock.Unlock()
	if writes != expectedWrites+2 || polls != 4 || candidatePages != 2 || group != nil || rule != nil || vip != nil || eip != nil || forwarding != nil || balancer != nil || attached || member {
		t.Fatalf("unexpected end state after cleanup: writes=%d polls=%d candidatePages=%d", writes, polls, candidatePages)
	}
}

func checkServiceTable(t *testing.T, got result, header, values string) {
	t.Helper()
	got.check(t, 0)
	lines := strings.Split(strings.TrimSpace(got.out), "\n")
	if len(lines) != 2 || strings.Join(strings.Fields(lines[0]), " ") != header || strings.Join(strings.Fields(lines[1]), " ") != values {
		t.Fatalf("unexpected service table: %q", got.out)
	}
}
