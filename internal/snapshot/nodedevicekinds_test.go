package snapshot_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func TestTheNodeNetworkStateIsRegisteredAsAClusterKindAtV1beta1(t *testing.T) {
	k, ok := find("nodenetworkstates.nmstate.io")
	if !ok {
		t.Fatal("nodenetworkstates.nmstate.io is not registered")
	}
	if k.Group != "nmstate.io" || k.Version != "v1beta1" || k.Resource != "nodenetworkstates" || k.Namespaced || k.Namespace != "" || k.LabelSelector != "" {
		t.Errorf("registered as %+v", k)
	}
}

func TestAStateIsKeptAsItsInterfacesAndDropsRoutesDNSLLDPAndTheOVSDatabase(t *testing.T) {
	k, ok := find("nodenetworkstates.nmstate.io")
	if !ok || k.Project == nil {
		t.Fatal("node network states have no projection, so each node's routes, DNS servers, LLDP neighbours and OVS database would be stored and captured")
	}
	in := snapshot.Object{
		"apiVersion": "nmstate.io/v1beta1", "kind": "NodeNetworkState",
		"metadata": map[string]any{"name": "node-1", "uid": "u-1", "resourceVersion": "9", "ownerReferences": []any{map[string]any{"kind": "Node", "name": "node-1"}}, "creationTimestamp": "2026-11-19T09:00:00Z"},
		"status": map[string]any{
			"lastSuccessfulUpdateTime": "2026-11-19T09:05:00Z",
			"currentState": map[string]any{
				"hostname":     map[string]any{"running": "node-1.example.com"},
				"routes":       map[string]any{"running": []any{map[string]any{"destination": "0.0.0.0/0"}}},
				"dns-resolver": map[string]any{"running": map[string]any{"server": []any{"10.0.0.2"}}},
				"ovs-db":       map[string]any{"external_ids": map[string]any{"hostname": "node-1"}},
				"interfaces": []any{map[string]any{
					"name": "eno1", "type": "ethernet", "state": "up", "mtu": float64(9000), "mac-address": "aa:bb:cc:dd:ee:ff", "permanent-mac-address": "aa:bb:cc:dd:ee:00",
					"description": "free text", "profile-name": "Wired connection 1", "controller": "bond0", "identifier": "name",
					"ethernet":         map[string]any{"speed": float64(25000), "duplex": "full", "sr-iov": map[string]any{"total-vfs": float64(8)}},
					"ipv4":             map[string]any{"enabled": true, "dhcp": true, "address": []any{map[string]any{"ip": "10.0.0.5", "prefix-length": float64(24)}}, "auto-dns": true},
					"ipv6":             map[string]any{"enabled": false},
					"lldp":             map[string]any{"enabled": true, "neighbors": []any{[]any{map[string]any{"system-name": "sw1"}}}},
					"link-aggregation": map[string]any{"mode": "802.3ad", "port": []any{"eno1"}, "options": map[string]any{"miimon": float64(100)}},
					"bridge":           map[string]any{"port": []any{map[string]any{"name": "eno1", "stp-hairpin-mode": false}}, "options": map[string]any{"stp": map[string]any{"enabled": false}}},
					"vlan":             map[string]any{"base-iface": "eno1", "id": float64(205)},
				}},
			},
			"conditions": []any{map[string]any{"type": "Available", "status": "True", "reason": "SuccessfullyGatheredState", "message": "ok", "lastHeartbeatTime": "x"}},
		},
	}
	out := k.Project(in)
	if out.Str("metadata", "name") != "node-1" {
		t.Fatalf("lost the name: %v", out)
	}
	ifaces := out.List("status", "currentState", "interfaces")
	if len(ifaces) != 1 {
		t.Fatalf("interfaces %v", ifaces)
	}
	i := ifaces[0]
	for _, path := range [][]string{{"name"}, {"type"}, {"state"}, {"mtu"}, {"mac-address"}, {"controller"}, {"ethernet", "speed"}, {"ipv4", "enabled"}, {"ipv4", "address"}, {"ipv6", "enabled"},
		{"link-aggregation", "mode"}, {"link-aggregation", "port"}, {"bridge", "port"}, {"vlan", "base-iface"}, {"vlan", "id"}} {
		if !i.Has(path...) {
			t.Errorf("%v was dropped from the interface", path)
		}
	}
	for _, gone := range [][]string{{"description"}, {"profile-name"}, {"lldp"}, {"permanent-mac-address"}, {"ethernet", "sr-iov"}} {
		if i.Has(gone...) {
			t.Errorf("%v survived on the interface", gone)
		}
	}
	for _, gone := range [][]string{{"metadata", "uid"}, {"metadata", "resourceVersion"}, {"metadata", "ownerReferences"}, {"status", "currentState", "routes"},
		{"status", "currentState", "dns-resolver"}, {"status", "currentState", "ovs-db"}, {"status", "currentState", "hostname"}, {"status", "conditions"}} {
		if out.Has(gone...) {
			t.Errorf("%v survived the projection", gone)
		}
	}
}

func TestTheKubeVirtObjectKeepsThePermittedHostDevicesButNotTheOtherSettings(t *testing.T) {
	k, ok := find("kubevirts.kubevirt.io")
	if !ok || k.Project == nil {
		t.Fatal("kubevirts has no projection")
	}
	out := k.Project(snapshot.Object{
		"metadata": map[string]any{"name": "kv", "namespace": "openshift-cnv", "uid": "u"},
		"spec": map[string]any{"configuration": map[string]any{
			"cpuModel": "Nehalem", "developerConfiguration": map[string]any{"featureGates": []any{"x"}},
			"permittedHostDevices": map[string]any{
				"pciHostDevices":  []any{map[string]any{"pciDeviceSelector": "10DE:1EB8", "resourceName": "nvidia.com/T4", "externalResourceProvider": true}},
				"mediatedDevices": []any{map[string]any{"mdevNameSelector": "GRID T4-2Q", "resourceName": "nvidia.com/GRID_T4-2Q"}},
				"usb":             []any{map[string]any{"resourceName": "kubevirt.io/peripherals", "selectors": []any{map[string]any{"vendor": "046d", "product": "c52b"}}}},
			}}},
	})
	if out.Str("spec", "configuration", "cpuModel") != "Nehalem" {
		t.Errorf("the CPU model was lost: %v", out)
	}
	for _, key := range []string{"pciHostDevices", "mediatedDevices", "usb"} {
		l := out.List("spec", "configuration", "permittedHostDevices", key)
		if len(l) != 1 || l[0].Str("resourceName") == "" {
			t.Errorf("%s: %v", key, l)
			continue
		}
		if l[0].Has("pciDeviceSelector") || l[0].Has("mdevNameSelector") || l[0].Has("selectors") {
			t.Errorf("%s kept a selector: %v", key, l[0])
		}
	}
	if out.Has("spec", "configuration", "developerConfiguration") {
		t.Error("developerConfiguration survived")
	}
}
