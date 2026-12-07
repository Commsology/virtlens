package fixtures_test

import (
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// A NodeNetworkState is the live network of one node, as NMState reports it:
// every interface with its MAC and addresses, the routes and DNS servers in
// force, the OVS database and what the switch at the other end of each cable says
// about itself over LLDP. The real values below must all be gone from a
// sanitised bundle, and the names must still match the policy that built them.
const (
	stateNode     = "acme-w1.corp.acmecorp.com"
	stateNodeIP   = "10.243.0.17"
	stateNodeIPv6 = "fd12:3456:789a::17"
	stateMAC      = "fa:16:3e:11:22:33"
	statePermMAC  = "fa:16:3e:11:22:44"
	stateSwitch   = "sw-acme-core1.corp.acmecorp.com"
	stateSwitchHW = "00:1b:21:aa:bb:cc"
	stateSwitchIP = "10.243.64.9"
	stateGateway  = "10.243.0.1"
	stateDNS      = "10.243.64.2"
	stateDest     = "172.16.99.0/24"
	stateHostname = "acme-w1-running.acmecorp.com"
	stateEncapIP  = "10.243.0.117"
)

var realNodeStateStrings = []string{
	stateNode, stateNodeIP, stateNodeIPv6, stateMAC, statePermMAC, stateSwitch, stateSwitchHW, stateSwitchIP,
	stateGateway, stateDNS, "172.16.99.", stateHostname, stateEncapIP, "acmecorp", "acme",
	"Dallas", "Ethernet1/12", "acme-payroll-vlan", "uplink to payroll", "bond-acme0", "br-acme-prod", "acme-payroll-phys", "eno2",
}

func nodeStateBundle() *fixtures.Bundle {
	policy := snapshot.Object{
		"apiVersion": "nmstate.io/v1", "kind": "NodeNetworkConfigurationPolicy",
		"metadata": map[string]any{"name": "acme-br-acme-prod"},
		"spec": map[string]any{"desiredState": map[string]any{
			"interfaces": []any{
				map[string]any{"name": "br-acme-prod", "type": "ovs-bridge", "state": "up", "bridge": map[string]any{"port": []any{map[string]any{"name": "bond-acme0"}}}},
				map[string]any{"name": "bond-acme0", "type": "bond", "state": "up", "link-aggregation": map[string]any{"mode": "802.3ad", "port": []any{"eno1", "eno2"}}},
			},
			"ovn": map[string]any{"bridge-mappings": []any{map[string]any{"localnet": "acme-payroll-phys", "bridge": "br-acme-prod", "state": "present"}}},
		}},
	}
	state := snapshot.Object{
		"apiVersion": "nmstate.io/v1beta1", "kind": "NodeNetworkState",
		"metadata": map[string]any{"name": stateNode, "uid": "6b2c3d4e-0000-4111-8222-333344445555", "creationTimestamp": "2026-10-03T10:00:00Z",
			"ownerReferences": []any{map[string]any{"apiVersion": "v1", "kind": "Node", "name": stateNode, "uid": "7f7f7f7f-1111-4222-8333-999999999999"}}},
		"status": map[string]any{
			"lastSuccessfulUpdateTime": "2026-11-19T08:59:00Z",
			"currentState": map[string]any{
				"hostname": map[string]any{"running": stateHostname, "config": stateHostname},
				"interfaces": []any{
					map[string]any{"name": "lo", "type": "loopback", "state": "up", "mtu": float64(65536), "ipv4": map[string]any{"enabled": true, "address": []any{map[string]any{"ip": "127.0.0.1", "prefix-length": float64(8)}}}},
					map[string]any{"name": "eno1", "type": "ethernet", "state": "up", "mtu": float64(9000), "mac-address": stateMAC, "permanent-mac-address": statePermMAC, "controller": "bond-acme0",
						"ethernet":    map[string]any{"speed": float64(25000), "duplex": "full", "auto-negotiation": true},
						"description": "uplink to payroll switch of Acme Corp",
						"lldp": map[string]any{"enabled": true, "neighbors": []any{[]any{
							map[string]any{"type": float64(1), "chassis-id": stateSwitchHW, "chassis-id-type": float64(4)},
							map[string]any{"type": float64(2), "port-id": "Ethernet1/12", "port-id-type": float64(5)},
							map[string]any{"type": float64(4), "port-description": "uplink to payroll hypervisors"},
							map[string]any{"type": float64(5), "system-name": stateSwitch},
							map[string]any{"type": float64(6), "system-description": "Acme Corp core switch, Dallas DC3, ports 1-48"},
							map[string]any{"type": float64(127), "ieee-802-1-vlans": []any{map[string]any{"vid": float64(205), "name": "acme-payroll-vlan"}}},
							map[string]any{"type": float64(8), "management-addresses": []any{map[string]any{"address": stateSwitchIP, "address-subtype": "IPv4", "interface-number": float64(1), "interface-number-subtype": float64(2)}}},
						}}}},
					map[string]any{"name": "eno2", "type": "ethernet", "state": "up", "mtu": float64(9000), "mac-address": "fa:16:3e:11:22:55", "controller": "bond-acme0"},
					map[string]any{"name": "bond-acme0", "type": "bond", "state": "up", "mtu": float64(9000), "mac-address": stateMAC, "controller": "br-acme-prod",
						"link-aggregation": map[string]any{"mode": "802.3ad", "port": []any{"eno1", "eno2"}}},
					map[string]any{"name": "br-acme-prod", "type": "ovs-bridge", "state": "up", "mtu": float64(9000), "mac-address": stateMAC,
						"bridge": map[string]any{"port": []any{map[string]any{"name": "bond-acme0"}}},
						"ipv4":   map[string]any{"enabled": true, "dhcp": false, "address": []any{map[string]any{"ip": stateNodeIP, "prefix-length": float64(24)}}},
						"ipv6":   map[string]any{"enabled": true, "address": []any{map[string]any{"ip": stateNodeIPv6, "prefix-length": float64(64)}}}},
					map[string]any{"name": "eno1.205", "type": "vlan", "state": "up", "vlan": map[string]any{"base-iface": "eno1", "id": float64(205)}},
				},
				"routes": map[string]any{
					"running": []any{map[string]any{"destination": stateDest, "next-hop-address": stateGateway, "next-hop-interface": "br-acme-prod", "metric": float64(100), "table-id": float64(254)}},
					"config":  []any{map[string]any{"destination": "0.0.0.0/0", "next-hop-address": stateGateway, "next-hop-interface": "br-acme-prod"}},
				},
				"dns-resolver": map[string]any{
					"running": map[string]any{"server": []any{stateDNS}, "search": []any{"corp.acmecorp.com"}},
					"config":  map[string]any{"server": []any{stateDNS}, "search": []any{"corp.acmecorp.com"}},
				},
				"ovs-db": map[string]any{
					"external_ids": map[string]any{"hostname": stateNode, "ovn-encap-ip": stateEncapIP, "system-id": "9a8b7c6d-0000-4111-8222-aabbccddeeff", "ovn-bridge-mappings": "acme-payroll-phys:br-acme-prod"},
					"other_config": map[string]any{"description": "owned by the Acme payroll team"},
				},
				"ovn": map[string]any{"bridge-mappings": []any{map[string]any{"localnet": "acme-payroll-phys", "bridge": "br-acme-prod", "state": "present"}}},
			},
			"conditions": []any{map[string]any{"type": "Available", "status": "True", "reason": "SuccessfullyGatheredState", "message": "state of " + stateNode + " gathered",
				"lastHeartbeatTime": "2026-11-19T08:59:00Z", "lastTransitionTime": "2026-11-19T08:00:00Z"}},
		},
	}
	node := snapshot.Object{"apiVersion": "v1", "kind": "Node", "metadata": map[string]any{"name": stateNode, "labels": map[string]any{"kubernetes.io/hostname": stateNode}}}
	return &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example-cluster", CapturedAt: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{
			{Version: "v1", Resource: "nodes", Items: []snapshot.Object{node}},
			{Group: "nmstate.io", Version: "v1", Resource: "nodenetworkconfigurationpolicies", Items: []snapshot.Object{policy}},
			{Group: "nmstate.io", Version: "v1beta1", Resource: "nodenetworkstates", Items: []snapshot.Object{state}},
		},
	}
}

func sanitisedNodeStates(t *testing.T) (*fixtures.Bundle, string) {
	t.Helper()
	out, err := fixtures.Sanitise(nodeStateBundle(), fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	return out, strings.ToLower(names + content)
}

func TestNoRealStringOfANodeNetworkStateSurvives(t *testing.T) {
	_, all := sanitisedNodeStates(t)
	for _, s := range realNodeStateStrings {
		if i := strings.Index(all, strings.ToLower(s)); i >= 0 {
			t.Errorf("%q survived: ...%s...", s, all[max(0, i-60):min(len(all), i+80)])
		}
	}
}

func TestTheSameInterfaceAndBridgeNamesAreUsedInThePolicyAndTheState(t *testing.T) {
	out, _ := sanitisedNodeStates(t)
	s := out.Snapshot()
	policy := s.Of("nodenetworkconfigurationpolicies.nmstate.io")[0]
	state := s.Of("nodenetworkstates.nmstate.io")[0]
	var bridge, bond, phys string
	for _, i := range policy.List("spec", "desiredState", "interfaces") {
		switch i.Str("type") {
		case "ovs-bridge":
			bridge = i.Str("name")
		case "bond":
			bond = i.Str("name")
		}
	}
	phys = policy.List("spec", "desiredState", "ovn", "bridge-mappings")[0].Str("localnet")
	if bridge == "" || bond == "" || phys == "" || bridge == "br-acme-prod" || bond == "bond-acme0" {
		t.Fatalf("policy names were not replaced: %q %q %q", bridge, bond, phys)
	}
	byType := map[string]snapshot.Object{}
	byName := map[string]bool{}
	for _, i := range state.List("status", "currentState", "interfaces") {
		byType[i.Str("type")] = i
		byName[i.Str("name")] = true
	}
	if byType["ovs-bridge"].Str("name") != bridge || byType["bond"].Str("name") != bond {
		t.Errorf("state names bridge %q and bond %q, policy %q and %q", byType["ovs-bridge"].Str("name"), byType["bond"].Str("name"), bridge, bond)
	}
	if got := byType["ovs-bridge"].List("bridge", "port")[0].Str("name"); got != bond {
		t.Errorf("the bridge's port is %q, the bond is %q", got, bond)
	}
	ports := byType["bond"].Map("link-aggregation")["port"].([]any)
	if len(ports) != 2 || !byName[ports[0].(string)] || !byName[ports[1].(string)] {
		t.Errorf("bond ports %v are not interfaces of the state %v", ports, byName)
	}
	if got := byType["ethernet"].Str("controller"); got != bond {
		t.Errorf("the ethernet's controller is %q, the bond is %q", got, bond)
	}
	if got := state.Map("status", "currentState", "ovn")["bridge-mappings"].([]any)[0].(map[string]any); got["localnet"] != phys || got["bridge"] != bridge {
		t.Errorf("the state maps %v, the policy maps %q to %q", got, phys, bridge)
	}
	if got := byType["vlan"].Str("vlan", "base-iface"); !byName[got] {
		t.Errorf("the VLAN's base interface %q is not an interface of the state", got)
	}
	for _, r := range state.Map("status", "currentState", "routes")["running"].([]any) {
		if i := r.(map[string]any)["next-hop-interface"].(string); !byName[i] {
			t.Errorf("a route leaves by %q, which is not an interface of the state", i)
		}
	}
}

func TestTheStateIsNamedForTheNodeItDescribes(t *testing.T) {
	out, _ := sanitisedNodeStates(t)
	s := out.Snapshot()
	state := s.Of("nodenetworkstates.nmstate.io")[0]
	node := s.Nodes()[0].Str("metadata", "name")
	if state.Str("metadata", "name") != node || state.List("metadata", "ownerReferences")[0].Str("name") != node {
		t.Errorf("state %q, owner %q, node %q", state.Str("metadata", "name"), state.List("metadata", "ownerReferences")[0].Str("name"), node)
	}
}

func TestWhatTheTablesReadFromAStateSurvives(t *testing.T) {
	out, _ := sanitisedNodeStates(t)
	state := out.Snapshot().Of("nodenetworkstates.nmstate.io")[0]
	types := map[string]bool{}
	for _, i := range state.List("status", "currentState", "interfaces") {
		types[i.Str("type")] = true
		if i.Str("state") != "up" && i.Str("name") != "" {
			t.Errorf("state of %s is %q", i.Str("name"), i.Str("state"))
		}
	}
	for _, want := range []string{"loopback", "ethernet", "bond", "ovs-bridge", "vlan"} {
		if !types[want] {
			t.Errorf("interface type %q was lost", want)
		}
	}
	var eno1 snapshot.Object
	for _, i := range state.List("status", "currentState", "interfaces") {
		if i.Str("type") == "ethernet" && i.Has("lldp") {
			eno1 = i
		}
	}
	if n, ok := eno1.Int("mtu"); !ok || n != 9000 {
		t.Errorf("MTU %d %v", n, ok)
	}
	if n, ok := eno1.Int("ethernet", "speed"); !ok || n != 25000 {
		t.Errorf("speed %d %v", n, ok)
	}
	if mac := eno1.Str("mac-address"); !strings.Contains(mac, ":") || mac == stateMAC {
		t.Errorf("MAC %q is not a fake MAC", mac)
	}
	if got := eno1.Str("description"); got != "redacted" {
		t.Errorf("free text description %q", got)
	}
}

func TestTheSameMACBecomesTheSameFakeOnEveryInterfaceThatHasIt(t *testing.T) {
	out, _ := sanitisedNodeStates(t)
	state := out.Snapshot().Of("nodenetworkstates.nmstate.io")[0]
	var macs []string
	for _, i := range state.List("status", "currentState", "interfaces") {
		if i.Str("type") == "ethernet" && i.Has("lldp") || i.Str("type") == "bond" || i.Str("type") == "ovs-bridge" {
			macs = append(macs, i.Str("mac-address"))
		}
	}
	if len(macs) != 3 || macs[0] != macs[1] || macs[1] != macs[2] || macs[0] == "" {
		t.Errorf("MACs %v", macs)
	}
}

func TestEveryStringUnderLLDPIsRedactedExceptMACAndIPChassisIDsAndAddresses(t *testing.T) {
	out, _ := sanitisedNodeStates(t)
	state := out.Snapshot().Of("nodenetworkstates.nmstate.io")[0]
	var walk func(v any, key string)
	checked := 0
	walk = func(v any, key string) {
		switch x := v.(type) {
		case map[string]any:
			for k, e := range x {
				walk(e, k)
			}
		case []any:
			for _, e := range x {
				walk(e, key)
			}
		case string:
			checked++
			if key == "chassis-id" || key == "address" {
				if x == "redacted" || !strings.Contains(x, ":") && !strings.Contains(x, ".") {
					t.Errorf("%s %q: a MAC or IP address was not given its fake", key, x)
				}
				return
			}
			if x != "redacted" {
				t.Errorf("%s = %q under lldp, want redacted", key, x)
			}
		}
	}
	for _, i := range state.List("status", "currentState", "interfaces") {
		if l := i.Map("lldp"); l != nil {
			walk(map[string]any(l), "lldp")
		}
	}
	if checked < 8 {
		t.Errorf("only %d strings checked", checked)
	}
}

func TestExtraHeadersOfADataVolumeSourceAreDroppedEverywhere(t *testing.T) {
	const secret = "Bearer-acme-token-123"
	src := func() map[string]any {
		return map[string]any{"http": map[string]any{"url": "https://images.example.com/a.iso", "extraHeaders": []any{"Authorization: " + secret}, "secretExtraHeaders": []any{"acme-header-secret"}}}
	}
	dv := snapshot.Object{"metadata": map[string]any{"name": "iso", "namespace": "acme-ns"}, "spec": map[string]any{"source": src()}}
	vm := snapshot.Object{"metadata": map[string]any{"name": "vm1", "namespace": "acme-ns"}, "spec": map[string]any{
		"dataVolumeTemplates": []any{map[string]any{"metadata": map[string]any{"name": "iso"}, "spec": map[string]any{"source": src()}}}}}
	b := &fixtures.Bundle{Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "c", FullRead: true}, Lists: []fixtures.List{
		{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines", Items: []snapshot.Object{vm}},
		{Group: "cdi.kubevirt.io", Version: "v1beta1", Resource: "datavolumes", Items: []snapshot.Object{dv}},
	}}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "c"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	all := strings.ToLower(names + content)
	for _, s := range []string{"extraheaders", "secretextraheaders", strings.ToLower(secret), "acme-header-secret"} {
		if strings.Contains(all, s) {
			t.Errorf("%q survived", s)
		}
	}
}
