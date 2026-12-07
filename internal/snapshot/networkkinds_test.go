package snapshot_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The ids are written out, not taken from constants, so a test fails on a
// misspelt plural or group as well as on a missing kind.
func TestTheNetworkKindsAreRegisteredWithTheirGroupsVersionsAndScopes(t *testing.T) {
	for _, want := range []struct {
		id, group, version, resource string
		namespaced                   bool
	}{
		{"network-attachment-definitions.k8s.cni.cncf.io", "k8s.cni.cncf.io", "v1", "network-attachment-definitions", true},
		{"userdefinednetworks.k8s.ovn.org", "k8s.ovn.org", "v1", "userdefinednetworks", true},
		{"clusteruserdefinednetworks.k8s.ovn.org", "k8s.ovn.org", "v1", "clusteruserdefinednetworks", false},
		{"nodenetworkconfigurationpolicies.nmstate.io", "nmstate.io", "v1", "nodenetworkconfigurationpolicies", false},
		{"nodenetworkconfigurationenactments.nmstate.io", "nmstate.io", "v1beta1", "nodenetworkconfigurationenactments", false},
	} {
		k, ok := find(want.id)
		if !ok {
			t.Errorf("%s is not registered", want.id)
			continue
		}
		if k.Group != want.group || k.Version != want.version || k.Resource != want.resource || k.Namespaced != want.namespaced {
			t.Errorf("%s registered as %+v", want.id, k)
		}
		if k.Namespace != "" || k.LabelSelector != "" {
			t.Errorf("%s is read in %q with selector %q; it is read cluster-wide", want.id, k.Namespace, k.LabelSelector)
		}
	}
}

func TestAnEnactmentIsKeptAsWhatTheNodeNetworkTableReads(t *testing.T) {
	k, ok := find("nodenetworkconfigurationenactments.nmstate.io")
	if !ok || k.Project == nil {
		t.Fatal("enactments have no projection, so each node's whole desired and captured network state (addresses, MACs, routes) would be stored and captured")
	}
	in := snapshot.Object{
		"apiVersion": "nmstate.io/v1beta1", "kind": "NodeNetworkConfigurationEnactment",
		"metadata": map[string]any{"name": "10.243.0.5.br-vm", "uid": "u-1", "resourceVersion": "9", "creationTimestamp": "2026-11-19T09:00:00Z",
			"labels":          map[string]any{"nmstate.io/node": "10.243.0.5", "nmstate.io/policy": "br-vm"},
			"ownerReferences": []any{map[string]any{"kind": "Node", "name": "10.243.0.5", "uid": "n-1"}}},
		"status": map[string]any{
			"policyGeneration": float64(2),
			"desiredState":     map[string]any{"interfaces": []any{map[string]any{"name": "eno1", "ipv4": map[string]any{"address": []any{map[string]any{"ip": "10.243.0.5"}}}}}},
			"capturedStates":   map[string]any{"x": map[string]any{"state": map[string]any{"routes": "big"}}},
			"conditions":       []any{map[string]any{"type": "Failing", "status": "True", "reason": "FailedToConfigure", "message": "boom", "lastTransitionTime": "2026-11-19T09:05:00Z", "lastHeartbeatTime": "2026-11-19T09:06:00Z"}},
		},
	}
	out := k.Project(in)
	if out.Str("metadata", "name") != "10.243.0.5.br-vm" || out.Str("metadata", "labels", "nmstate.io/node") != "10.243.0.5" ||
		out.Str("metadata", "labels", "nmstate.io/policy") != "br-vm" {
		t.Fatalf("lost what the table reads: %v", out)
	}
	c := out.List("status", "conditions")
	if len(c) != 1 || c[0].Str("type") != "Failing" || c[0].Str("status") != "True" || c[0].Str("reason") != "FailedToConfigure" ||
		c[0].Str("message") != "boom" || c[0].Str("lastTransitionTime") != "2026-11-19T09:05:00Z" {
		t.Fatalf("conditions: %v", c)
	}
	for _, gone := range [][]string{{"metadata", "uid"}, {"metadata", "resourceVersion"}, {"metadata", "ownerReferences"}, {"status", "desiredState"}, {"status", "capturedStates"}} {
		if out.Has(gone...) {
			t.Errorf("%v survived the projection", gone)
		}
	}
}

func TestAPolicyIsKeptAsItsSelectorItsInterfacesItsBridgeMappingsAndItsConditions(t *testing.T) {
	k, ok := find("nodenetworkconfigurationpolicies.nmstate.io")
	if !ok || k.Project == nil {
		t.Fatal("policies have no projection, so every address, route and DNS server in a policy would be stored and captured")
	}
	in := snapshot.Object{
		"metadata": map[string]any{"name": "br-vm", "uid": "u-1", "generation": float64(3), "annotations": map[string]any{"kubectl.kubernetes.io/last-applied-configuration": "{}"}},
		"spec": map[string]any{
			"nodeSelector": map[string]any{"node-role.kubernetes.io/worker": ""},
			"desiredState": map[string]any{
				"interfaces": []any{
					map[string]any{"name": "br-vm", "type": "ovs-bridge", "state": "up", "ipv4": map[string]any{"enabled": false}, "bridge": map[string]any{"port": []any{map[string]any{"name": "enp174s0np0"}}}},
					map[string]any{"name": "eno1", "type": "ethernet", "mac-address": "fa:16:3e:5a:6b:7c", "ipv4": map[string]any{"address": []any{map[string]any{"ip": "10.243.0.5", "prefix-length": float64(24)}}}},
				},
				"routes":       map[string]any{"config": []any{map[string]any{"destination": "0.0.0.0/0", "next-hop-address": "10.243.0.1"}}},
				"dns-resolver": map[string]any{"config": map[string]any{"server": []any{"10.243.0.2"}}},
				"ovn":          map[string]any{"bridge-mappings": []any{map[string]any{"localnet": "vpc-vlans", "bridge": "br-vm", "state": "present"}}},
			},
		},
		"status": map[string]any{"conditions": []any{map[string]any{"type": "Available", "status": "True", "reason": "SuccessfullyConfigured", "message": "3/3 nodes successfully configured", "lastTransitionTime": "2026-11-19T09:05:00Z"}}},
	}
	out := k.Project(in)
	if out.Str("metadata", "name") != "br-vm" || out.Str("spec", "nodeSelector", "node-role.kubernetes.io/worker") != "" || !out.Has("spec", "nodeSelector", "node-role.kubernetes.io/worker") {
		t.Fatalf("lost the name or the selector: %v", out)
	}
	ifs := out.List("spec", "desiredState", "interfaces")
	if len(ifs) != 2 || ifs[0].Str("name") != "br-vm" || ifs[0].Str("type") != "ovs-bridge" || ifs[0].Str("state") != "up" || ifs[1].Str("name") != "eno1" || ifs[1].Str("type") != "ethernet" {
		t.Fatalf("interfaces: %v", ifs)
	}
	maps := out.List("spec", "desiredState", "ovn", "bridge-mappings")
	if len(maps) != 1 || maps[0].Str("localnet") != "vpc-vlans" || maps[0].Str("bridge") != "br-vm" || maps[0].Str("state") != "present" {
		t.Fatalf("bridge mappings: %v", maps)
	}
	if c := out.List("status", "conditions"); len(c) != 1 || c[0].Str("type") != "Available" || c[0].Str("message") != "3/3 nodes successfully configured" {
		t.Fatalf("conditions: %v", c)
	}
	for _, gone := range [][]string{{"metadata", "uid"}, {"metadata", "annotations"}, {"spec", "desiredState", "routes"}, {"spec", "desiredState", "dns-resolver"}} {
		if out.Has(gone...) {
			t.Errorf("%v survived the projection", gone)
		}
	}
	for i, in := range ifs {
		for _, gone := range []string{"mac-address", "ipv4", "bridge"} {
			if in.Has(gone) {
				t.Errorf("interface %d keeps %s", i, gone)
			}
		}
	}
}
