package fixtures_test

import (
	"encoding/json"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Real-looking values of the network objects of a ROVS cluster. Every string in
// realNetworkStrings must be gone from the sanitised bundle. The VLAN numbers,
// the plugin names and the topology words are not identifying and must stay.
const (
	netNS1        = "acme-lab"
	netNS2        = "acme-dev"
	netNAD        = "vlan-205-payroll"
	netUDN        = "payroll-primary"
	netCUDN       = "acme-localnet"
	netPolicy     = "acme-br-acme-prod"
	netSubnetV4   = "10.205.4.0/24"
	netRangeStart = "10.205.4.20"
	netRangeEnd   = "10.205.4.220"
	netGateway    = "10.205.4.1"
	netOvnSubnet  = "10.77.0.0/16"
	netOvnV6      = "fd12:3456:789a::/64"
	netUDNSubnet  = "172.31.8.0/22"
	netHostSubnet = "192.168.40.0/24"
	netNodeMAC    = "fa:16:3e:5a:6b:7c"
	netDNS        = "10.243.64.2"
	netNextHop    = "10.243.64.1"
	netDest       = "172.16.99.0/24"
	netDomain     = "corp.acmecorp.com"
)

var realNetworkStrings = []string{
	netNS1, netNS2, netNAD, netUDN, netCUDN, netPolicy, "acme-payroll-phys", "br-acme-prod", "bond-acme0",
	"10.205.4.", netRangeStart, netRangeEnd, netGateway, "10.77.0.", "fd12:3456", "172.31.8.", "192.168.40.",
	netNodeMAC, netDNS, netNextHop, "172.16.99.", nodeIP, "acmecorp", "acme",
}

func nadObject(ns, name, config string, owner map[string]any) snapshot.Object {
	meta := map[string]any{"name": name, "namespace": ns, "uid": "1b2c3d4e-0000-4111-8222-333344445555", "creationTimestamp": "2026-10-01T10:00:00Z",
		"annotations": map[string]any{"k8s.v1.cni.cncf.io/resourceName": "openshift.io/" + name, "description": "Payroll VLAN for " + netDomain}}
	if owner != nil {
		meta["ownerReferences"] = []any{owner}
		meta["labels"] = map[string]any{"k8s.ovn.org/user-defined-network": ""}
	}
	return snapshot.Object{"apiVersion": "k8s.cni.cncf.io/v1", "kind": "NetworkAttachmentDefinition", "metadata": meta, "spec": map[string]any{"config": config}}
}

func networkBundle() *fixtures.Bundle {
	bridgeConfig := `{"cniVersion":"0.3.1","name":"` + netNAD + `","type":"cnv-bridge","bridge":"br-acme-prod","vlan":205,"macspoofchk":true,` +
		`"ipam":{"type":"whereabouts","range":"` + netSubnetV4 + `","range_start":"` + netRangeStart + `","range_end":"` + netRangeEnd + `","gateway":"` + netGateway + `"}}`
	ovnConfig := `{"cniVersion":"1.0.0","name":"cluster_udn_` + netCUDN + `","type":"ovn-k8s-cni-overlay","netAttachDefName":"` + netNS1 + `/` + netCUDN + `",` +
		`"topology":"localnet","role":"secondary","physicalNetworkName":"acme-payroll-phys","vlanID":205,"mtu":8900,"subnets":"` + netOvnSubnet + `,` + netOvnV6 + `"}`
	udnConfig := `{"cniVersion":"1.0.0","name":"` + netNS1 + `.` + netUDN + `","type":"ovn-k8s-cni-overlay","netAttachDefName":"` + netNS1 + `/` + netUDN + `",` +
		`"topology":"layer2","role":"primary","subnets":"` + netUDNSubnet + `","mtu":8900}`
	udn := snapshot.Object{
		"apiVersion": "k8s.ovn.org/v1", "kind": "UserDefinedNetwork",
		"metadata": map[string]any{"name": netUDN, "namespace": netNS1, "uid": "2b2c3d4e-0000-4111-8222-333344445555", "creationTimestamp": "2026-10-01T10:00:00Z"},
		"spec":     map[string]any{"topology": "Layer2", "layer2": map[string]any{"role": "Primary", "subnets": []any{netUDNSubnet}, "mtu": float64(8900)}},
		"status": map[string]any{"conditions": []any{map[string]any{"type": "NetworkCreated", "status": "True", "reason": "NetworkAttachmentDefinitionCreated",
			"message": "NetworkAttachmentDefinition has been created", "lastTransitionTime": "2026-10-01T10:00:05Z"}}},
	}
	l3 := snapshot.Object{
		"apiVersion": "k8s.ovn.org/v1", "kind": "UserDefinedNetwork",
		"metadata": map[string]any{"name": "tenant-l3", "namespace": netNS2},
		"spec":     map[string]any{"topology": "Layer3", "layer3": map[string]any{"role": "Primary", "subnets": []any{map[string]any{"cidr": netHostSubnet, "hostSubnet": float64(26)}}}},
	}
	cudn := snapshot.Object{
		"apiVersion": "k8s.ovn.org/v1", "kind": "ClusterUserDefinedNetwork",
		"metadata": map[string]any{"name": netCUDN, "uid": "3b2c3d4e-0000-4111-8222-333344445555", "creationTimestamp": "2026-10-02T10:00:00Z"},
		"spec": map[string]any{
			"namespaceSelector": map[string]any{"matchExpressions": []any{map[string]any{"key": "kubernetes.io/metadata.name", "operator": "In", "values": []any{netNS1, netNS2}}}},
			"network": map[string]any{"topology": "Localnet", "localnet": map[string]any{"role": "Secondary", "physicalNetworkName": "acme-payroll-phys", "mtu": float64(8900),
				"subnets": []any{netOvnSubnet, netOvnV6}, "vlan": map[string]any{"mode": "Access", "access": map[string]any{"id": float64(205)}},
				"ipam": map[string]any{"mode": "Enabled", "lifecycle": "Persistent"}}},
		},
		"status": map[string]any{"conditions": []any{map[string]any{"type": "NetworkCreated", "status": "True", "reason": "NetworkAttachmentDefinitionCreated",
			"message": "NetworkAttachmentDefinition has been created in following namespaces: [" + netNS1 + ", " + netNS2 + "]", "lastTransitionTime": "2026-10-02T10:00:05Z"}}},
	}
	policy := snapshot.Object{
		"apiVersion": "nmstate.io/v1", "kind": "NodeNetworkConfigurationPolicy",
		"metadata": map[string]any{"name": netPolicy, "uid": "4b2c3d4e-0000-4111-8222-333344445555", "creationTimestamp": "2026-10-03T10:00:00Z",
			"annotations": map[string]any{"kubectl.kubernetes.io/last-applied-configuration": `{"metadata":{"name":"` + netPolicy + `"}}`}},
		"spec": map[string]any{
			"nodeSelector": map[string]any{"kubernetes.io/hostname": nodeIP},
			"desiredState": map[string]any{
				"interfaces": []any{
					map[string]any{"name": "br-acme-prod", "type": "ovs-bridge", "state": "up", "ipv4": map[string]any{"enabled": false}, "ipv6": map[string]any{"enabled": false},
						"bridge": map[string]any{"options": map[string]any{"stp": false}, "port": []any{map[string]any{"name": "bond-acme0"}}}},
					map[string]any{"name": "eno1", "type": "ethernet", "state": "up", "mac-address": netNodeMAC,
						"ipv4": map[string]any{"enabled": true, "dhcp": false, "address": []any{map[string]any{"ip": nodeIP, "prefix-length": float64(24)}}}},
				},
				"routes":       map[string]any{"config": []any{map[string]any{"destination": netDest, "next-hop-address": netNextHop, "next-hop-interface": "eno1"}}},
				"dns-resolver": map[string]any{"config": map[string]any{"server": []any{netDNS}, "search": []any{netDomain}}},
				"ovn":          map[string]any{"bridge-mappings": []any{map[string]any{"localnet": "acme-payroll-phys", "bridge": "br-acme-prod", "state": "present"}}},
			},
		},
		"status": map[string]any{"conditions": []any{map[string]any{"type": "Available", "status": "True", "reason": "SuccessfullyConfigured",
			"message": "3/3 nodes successfully configured", "lastTransitionTime": "2026-10-03T10:01:00Z"}}},
	}
	// The enactment is named <node>.<policy>; on IBM Cloud the node is named by its address.
	enactment := snapshot.Object{
		"apiVersion": "nmstate.io/v1beta1", "kind": "NodeNetworkConfigurationEnactment",
		"metadata": map[string]any{"name": nodeIP + "." + netPolicy, "uid": "5b2c3d4e-0000-4111-8222-333344445555", "creationTimestamp": "2026-10-03T10:00:30Z",
			"labels":          map[string]any{"nmstate.io/node": nodeIP, "nmstate.io/policy": netPolicy},
			"ownerReferences": []any{map[string]any{"apiVersion": "v1", "kind": "Node", "name": nodeIP, "uid": "7f7f7f7f-1111-4222-8333-999999999999"}}},
		"status": map[string]any{
			"policyGeneration": float64(1),
			"desiredState":     map[string]any{"interfaces": []any{map[string]any{"name": "eno1", "ipv4": map[string]any{"address": []any{map[string]any{"ip": nodeIP, "prefix-length": float64(24)}}}}}},
			"conditions": []any{map[string]any{"type": "Available", "status": "True", "reason": "SuccessfullyConfigured",
				"message": "successfully reconciled on " + nodeIP + " with " + netDNS, "lastTransitionTime": "2026-10-03T10:01:00Z"}},
		},
	}
	node := snapshot.Object{"apiVersion": "v1", "kind": "Node", "metadata": map[string]any{"name": nodeIP, "labels": map[string]any{"kubernetes.io/hostname": nodeIP}}}
	vm := snapshot.Object{
		"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachine",
		"metadata": map[string]any{"name": "payroll-01", "namespace": netNS1},
		"spec": map[string]any{"template": map[string]any{"spec": map[string]any{
			"networks": []any{map[string]any{"name": "default", "pod": map[string]any{}}, map[string]any{"name": "vlan", "multus": map[string]any{"networkName": netNS1 + "/" + netNAD}}},
			"domain": map[string]any{"devices": map[string]any{"interfaces": []any{
				map[string]any{"name": "default", "binding": map[string]any{"name": "l2bridge"}}, map[string]any{"name": "vlan", "bridge": map[string]any{}}}}},
		}}},
	}
	return &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example-cluster", CapturedAt: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC), FullRead: true,
			Namespaces: []string{netNS1, netNS2}},
		Lists: []fixtures.List{
			{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines", Items: []snapshot.Object{vm}},
			{Version: "v1", Resource: "nodes", Items: []snapshot.Object{node}},
			{Group: "k8s.cni.cncf.io", Version: "v1", Resource: "network-attachment-definitions", Items: []snapshot.Object{
				nadObject(netNS1, netNAD, bridgeConfig, nil),
				nadObject(netNS1, netCUDN, ovnConfig, map[string]any{"apiVersion": "k8s.ovn.org/v1", "kind": "ClusterUserDefinedNetwork", "name": netCUDN, "uid": "3b2c3d4e-0000-4111-8222-333344445555", "controller": true}),
				nadObject(netNS1, netUDN, udnConfig, map[string]any{"apiVersion": "k8s.ovn.org/v1", "kind": "UserDefinedNetwork", "name": netUDN, "uid": "2b2c3d4e-0000-4111-8222-333344445555", "controller": true}),
			}},
			{Group: "k8s.ovn.org", Version: "v1", Resource: "userdefinednetworks", Items: []snapshot.Object{udn, l3}},
			{Group: "k8s.ovn.org", Version: "v1", Resource: "clusteruserdefinednetworks", Items: []snapshot.Object{cudn}},
			{Group: "nmstate.io", Version: "v1", Resource: "nodenetworkconfigurationpolicies", Items: []snapshot.Object{policy}},
			{Group: "nmstate.io", Version: "v1beta1", Resource: "nodenetworkconfigurationenactments", Items: []snapshot.Object{enactment}},
		},
	}
}

func sanitisedNetworks(t *testing.T) (*fixtures.Bundle, string) {
	t.Helper()
	out, err := fixtures.Sanitise(networkBundle(), fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	return out, strings.ToLower(names + content)
}

func TestNoRealStringOfTheNetworkObjectsSurvives(t *testing.T) {
	_, all := sanitisedNetworks(t)
	for _, s := range realNetworkStrings {
		if i := strings.Index(all, strings.ToLower(s)); i >= 0 {
			t.Errorf("%q survived: ...%s...", s, all[max(0, i-60):min(len(all), i+80)])
		}
	}
	if strings.Contains(all, "last-applied") {
		t.Error("last-applied survived")
	}
}

func TestVLANNumbersPluginsAndTopologyWordsSurviveSanitising(t *testing.T) {
	out, all := sanitisedNetworks(t)
	for _, s := range []string{"cnv-bridge", "ovn-k8s-cni-overlay", "whereabouts", "ovs-bridge", "localnet", "layer3"} {
		if !strings.Contains(all, s) {
			t.Errorf("%q was lost", s)
		}
	}
	s := out.Snapshot()
	configs := map[string]map[string]any{} // by plugin, the localnet network for the OVN plugin
	for _, nad := range s.Of("network-attachment-definitions.k8s.cni.cncf.io") {
		var cfg map[string]any
		if err := json.Unmarshal([]byte(nad.Str("spec", "config")), &cfg); err != nil {
			t.Fatalf("NAD %s config is no longer JSON: %v\n%s", nad.Str("metadata", "name"), err, nad.Str("spec", "config"))
		}
		if cfg["type"] == "ovn-k8s-cni-overlay" && cfg["topology"] != "localnet" {
			continue
		}
		configs[cfg["type"].(string)] = cfg
	}
	if got := configs["cnv-bridge"]["vlan"]; got != float64(205) {
		t.Errorf("bridge VLAN %#v", got)
	}
	ovn := configs["ovn-k8s-cni-overlay"]
	if ovn["vlanID"] != float64(205) || ovn["topology"] != "localnet" || ovn["role"] != "secondary" || ovn["mtu"] != float64(8900) {
		t.Errorf("OVN config %v", ovn)
	}
	cudn := s.Of("clusteruserdefinednetworks.k8s.ovn.org")[0]
	if n, ok := cudn.Int("spec", "network", "localnet", "vlan", "access", "id"); !ok || n != 205 {
		t.Errorf("the CUDN's VLAN id is %d, %v", n, ok)
	}
	if n, ok := cudn.Int("spec", "network", "localnet", "mtu"); !ok || n != 8900 {
		t.Errorf("the CUDN's MTU is %d, %v", n, ok)
	}
	if got := cudn.Str("spec", "network", "localnet", "role"); got != "Secondary" {
		t.Errorf("role %q", got)
	}
}

func TestSubnetsAndAddressesBecomeFakesThatAreStillSubnetsAndAddresses(t *testing.T) {
	out, _ := sanitisedNetworks(t)
	s := out.Snapshot()
	fake := func(v any, bits string) {
		t.Helper()
		c, ok := v.(string)
		if !ok {
			t.Errorf("%#v is not a string", v)
			return
		}
		addr, prefix, found := strings.Cut(c, "/")
		_, err := netip.ParseAddr(addr)
		if !found || err != nil || prefix != bits || !strings.HasPrefix(addr, "198.") {
			t.Errorf("%q is not a fake subnet that keeps its /%s", c, bits)
		}
		if p, err := netip.ParsePrefix(c); err != nil || p.Masked() != p {
			t.Errorf("%q is not a network address: its host bits are not zero", c)
		}
	}
	for _, u := range s.Of("userdefinednetworks.k8s.ovn.org") {
		if l2 := u.Map("spec", "layer2"); l2 != nil {
			fake(l2["subnets"].([]any)[0], "22")
		}
		if l3 := u.Map("spec", "layer3"); l3 != nil {
			sub := l3["subnets"].([]any)[0].(map[string]any)
			fake(sub["cidr"], "24")
			if sub["hostSubnet"] != float64(26) {
				t.Errorf("hostSubnet %v", sub["hostSubnet"])
			}
		}
	}
	cudn := s.Of("clusteruserdefinednetworks.k8s.ovn.org")[0]
	fake(cudn.Map("spec", "network", "localnet")["subnets"].([]any)[0], "16")
	for _, o := range s.Of("network-attachment-definitions.k8s.cni.cncf.io") {
		if cfg := o.Str("spec", "config"); !strings.Contains(cfg, "198.") {
			t.Errorf("NAD %s config holds no fake address: %s", o.Str("metadata", "name"), cfg)
		}
	}
}

func TestObjectsThatNameEachOtherStillMatchAfterSanitising(t *testing.T) {
	out, _ := sanitisedNetworks(t)
	s := out.Snapshot()
	vm := s.VMs()[0]
	var multus string
	for _, n := range vm.List("spec", "template", "spec", "networks") {
		if v := n.Str("multus", "networkName"); v != "" {
			multus = v
		}
	}
	ns, name, _ := strings.Cut(multus, "/")
	found := false
	for _, nad := range s.Of("network-attachment-definitions.k8s.cni.cncf.io") {
		if nad.Str("metadata", "namespace") == ns && nad.Str("metadata", "name") == name {
			found = true
		}
	}
	if !found {
		t.Errorf("the VM's network %q is no longer a NAD of the bundle", multus)
	}
	// An owner reference names the UDN or CUDN that made the NAD.
	for _, nad := range s.Of("network-attachment-definitions.k8s.cni.cncf.io") {
		for _, ref := range nad.List("metadata", "ownerReferences") {
			var owners []snapshot.Object
			if ref.Str("kind") == "ClusterUserDefinedNetwork" {
				owners = s.Of("clusteruserdefinednetworks.k8s.ovn.org")
			} else {
				owners = s.Of("userdefinednetworks.k8s.ovn.org")
			}
			ok := false
			for _, o := range owners {
				ok = ok || o.Str("metadata", "name") == ref.Str("name")
			}
			if !ok {
				t.Errorf("NAD %s names owner %v, which is not in the bundle", nad.Str("metadata", "name"), ref)
			}
		}
	}
	// The enactment is named <node>.<policy> and its labels name both.
	e := s.Of("nodenetworkconfigurationenactments.nmstate.io")[0]
	node := s.Nodes()[0].Str("metadata", "name")
	policy := s.Of("nodenetworkconfigurationpolicies.nmstate.io")[0].Str("metadata", "name")
	if got := e.Str("metadata", "labels", "nmstate.io/node"); got != node {
		t.Errorf("enactment node label %q, node %q", got, node)
	}
	if got := e.Str("metadata", "labels", "nmstate.io/policy"); got != policy {
		t.Errorf("enactment policy label %q, policy %q", got, policy)
	}
	if got, want := e.Str("metadata", "name"), node+"."+policy; got != want {
		t.Errorf("enactment name %q, want %q", got, want)
	}
	if got := e.List("metadata", "ownerReferences")[0].Str("name"); got != node {
		t.Errorf("enactment owner %q, node %q", got, node)
	}
	// The policy's node selector names the node.
	if got := s.Of("nodenetworkconfigurationpolicies.nmstate.io")[0].Str("spec", "nodeSelector", "kubernetes.io/hostname"); got != node {
		t.Errorf("node selector %q, node %q", got, node)
	}
}

func TestAnEnactmentNamedByAnAddressAndPolicyHidesTheAddress(t *testing.T) {
	// The address is followed by ".<policy>", which an address match must not
	// mistake for a longer address.
	b := &fixtures.Bundle{Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example-cluster"}, Lists: []fixtures.List{
		{Group: "nmstate.io", Version: "v1beta1", Resource: "nodenetworkconfigurationenactments", Items: []snapshot.Object{
			{"metadata": map[string]any{"name": "10.243.64.9.localnet-bridge"}},
		}}}}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "example-cluster"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	if all := names + content; strings.Contains(all, "10.243.64.9") {
		t.Errorf("the address survived: %s", all)
	}
}

// The physical network a NAD, a CUDN and a policy's bridge mapping name must
// still be one name, and so must a bridge and the interface a mapping points at.
func TestNetworkNamesTheCustomerChoseBecomeOneFakeEverywhere(t *testing.T) {
	out, _ := sanitisedNetworks(t)
	s := out.Snapshot()
	var phys []string
	for _, nad := range s.Of("network-attachment-definitions.k8s.cni.cncf.io") {
		var cfg map[string]any
		if err := json.Unmarshal([]byte(nad.Str("spec", "config")), &cfg); err != nil {
			t.Fatal(err)
		}
		if p, _ := cfg["physicalNetworkName"].(string); p != "" {
			phys = append(phys, p)
		}
		if b, _ := cfg["bridge"].(string); b != "" && strings.Contains(b, "acme") {
			t.Errorf("bridge %q", b)
		}
	}
	cudn := s.Of("clusteruserdefinednetworks.k8s.ovn.org")[0]
	phys = append(phys, cudn.Str("spec", "network", "localnet", "physicalNetworkName"))
	pol := s.Of("nodenetworkconfigurationpolicies.nmstate.io")[0]
	m := pol.List("spec", "desiredState", "ovn", "bridge-mappings")[0]
	phys = append(phys, m.Str("localnet"))
	for _, p := range phys {
		if p == "" || p != phys[0] {
			t.Errorf("physical network names differ: %v", phys)
			break
		}
	}
	ifaces := pol.List("spec", "desiredState", "interfaces")
	if ifaces[0].Str("name") != m.Str("bridge") {
		t.Errorf("the bridge %q and the mapping's bridge %q differ", ifaces[0].Str("name"), m.Str("bridge"))
	}
	for _, name := range []string{phys[0], m.Str("bridge")} {
		if strings.Contains(name, "acme") || name == "" {
			t.Errorf("name %q was not replaced", name)
		}
	}
}

func TestFakeSubnetsAreNetworkAddressesAndDistinctSubnetsStayDistinct(t *testing.T) {
	out, _ := sanitisedNetworks(t)
	s := out.Snapshot()
	cudn := s.Of("clusteruserdefinednetworks.k8s.ovn.org")[0]
	var subs []string
	for _, v := range cudn.Map("spec", "network", "localnet")["subnets"].([]any) {
		subs = append(subs, v.(string))
	}
	for _, u := range s.Of("userdefinednetworks.k8s.ovn.org") {
		if l2 := u.Map("spec", "layer2"); l2 != nil {
			subs = append(subs, l2["subnets"].([]any)[0].(string))
		}
	}
	seen := map[string]bool{}
	for _, c := range subs {
		p, err := netip.ParsePrefix(c)
		if err != nil || p.Masked() != p {
			t.Errorf("%q is not a canonical subnet", c)
		}
		if seen[c] {
			t.Errorf("two subnets became %q", c)
		}
		seen[c] = true
	}
	if len(subs) != 3 {
		t.Errorf("subnets %v", subs)
	}
}
