package demo_test

import (
	"net/netip"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func TestEveryNetworkTheDemoVMsNameIsAnObjectOfTheDemo(t *testing.T) {
	s := demo.Generate(demo.DefaultSeed)
	nads := map[string]snapshot.Object{}
	for _, n := range s.Of("network-attachment-definitions.k8s.cni.cncf.io") {
		nads[n.Str("metadata", "namespace")+"/"+n.Str("metadata", "name")] = n
	}
	for _, vm := range s.VMs() {
		ns := vm.Str("metadata", "namespace")
		spec := vm.Map("spec", "template", "spec")
		nets := map[string]bool{}
		for _, n := range spec.List("networks") {
			nets[n.Str("name")] = true
			// vlan-300 is a network attachment definition that was deleted while VMs
			// still name it, so that health check VM015 has something to report.
			if name := n.Str("multus", "networkName"); name != "" && name != "vlan-300" && nads[ns+"/"+name] == nil {
				t.Errorf("%s/%s names the network %q, which is not a NAD of its namespace", ns, vm.Str("metadata", "name"), name)
			}
		}
		for _, i := range spec.Map("domain", "devices").List("interfaces") {
			if !nets[i.Str("name")] {
				t.Errorf("%s/%s: interface %s names no network", ns, vm.Str("metadata", "name"), i.Str("name"))
			}
		}
	}
	owners := map[string]bool{}
	for _, o := range s.Of("userdefinednetworks.k8s.ovn.org") {
		owners["UserDefinedNetwork/"+o.Str("metadata", "name")] = true
	}
	for _, o := range s.Of("clusteruserdefinednetworks.k8s.ovn.org") {
		owners["ClusterUserDefinedNetwork/"+o.Str("metadata", "name")] = true
	}
	for id, n := range nads {
		for _, ref := range n.List("metadata", "ownerReferences") {
			if !owners[ref.Str("kind")+"/"+ref.Str("name")] {
				t.Errorf("NAD %s is owned by %s/%s, which is not in the demo", id, ref.Str("kind"), ref.Str("name"))
			}
		}
	}
}

func TestTheVMsOnAPrimaryNetworkHaveAddressesInItsSubnet(t *testing.T) {
	s := demo.Generate(demo.DefaultSeed)
	subnet := map[string]netip.Prefix{"dev": netip.MustParsePrefix("172.31.8.0/22"), "edge": netip.MustParsePrefix("172.31.16.0/22")}
	checked := 0
	for _, vmi := range s.VMIs() {
		p, ok := subnet[vmi.Str("metadata", "namespace")]
		if !ok {
			continue
		}
		for _, i := range vmi.List("status", "interfaces") {
			if i.Str("name") != "default" || i.Str("ipAddress") == "" {
				continue
			}
			checked++
			if a, err := netip.ParseAddr(i.Str("ipAddress")); err != nil || !p.Contains(a) {
				t.Errorf("%s/%s has %s, outside %s", vmi.Str("metadata", "namespace"), vmi.Str("metadata", "name"), i.Str("ipAddress"), p)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no VM on a primary network has an address")
	}
}

func TestEveryEnactmentNamesAPolicyAndANodeOfTheDemo(t *testing.T) {
	s := demo.Generate(demo.DefaultSeed)
	policies, nodes := map[string]bool{}, map[string]bool{}
	for _, p := range s.Of("nodenetworkconfigurationpolicies.nmstate.io") {
		policies[p.Str("metadata", "name")] = true
	}
	for _, n := range s.Nodes() {
		nodes[n.Str("metadata", "name")] = true
	}
	list := s.Of("nodenetworkconfigurationenactments.nmstate.io")
	if len(list) != len(policies)*len(nodes) {
		t.Errorf("%d enactments for %d policies on %d nodes", len(list), len(policies), len(nodes))
	}
	for _, e := range list {
		node, policy := e.Str("metadata", "labels", "nmstate.io/node"), e.Str("metadata", "labels", "nmstate.io/policy")
		if !nodes[node] || !policies[policy] || e.Str("metadata", "name") != node+"."+policy {
			t.Errorf("enactment %s: node %q policy %q", e.Str("metadata", "name"), node, policy)
		}
	}
}

func TestTheDemoShowsEveryBindingAndNetworkKindAndOneFailingEnactment(t *testing.T) {
	s := demo.Generate(demo.DefaultSeed)
	nics, _ := tables.Get("nics")
	seen := map[string]bool{}
	for _, r := range nics.Rows(s) {
		seen["binding:"+str(r.Cells["binding"])] = true
		seen["network:"+str(r.Cells["network"])] = true
		if v6 := str(r.Cells["ipv6"]); v6 != "" {
			seen["ipv6"] = true
			if strings.Contains(v6, "fe80") {
				t.Errorf("%s shows the link-local address %s in IPv6", r.ID, v6)
			}
		} else {
			seen["no ipv6"] = true
		}
	}
	for _, want := range []string{"binding:masquerade", "binding:bridge", "binding:l2bridge", "binding:passt", "network:Pod network", "network:Primary UDN", "network:Primary CUDN", "network:Secondary network", "ipv6", "no ipv6"} {
		if !seen[want] {
			t.Errorf("no interface with %s", want)
		}
	}
	nets, _ := tables.Get("networks")
	kinds := map[string]bool{}
	for _, r := range nets.Rows(s) {
		kinds[str(r.Cells["kind"])+"/"+str(r.Cells["topology"])] = true
	}
	for _, want := range []string{"NAD/bridge", "NAD/localnet", "UDN/layer2", "UDN/layer3", "CUDN/layer2", "CUDN/localnet"} {
		if !kinds[want] {
			t.Errorf("no %s network", want)
		}
	}
	nn, _ := tables.Get("nodeNetwork")
	status := map[string]int{}
	for _, r := range nn.Rows(s) {
		status[str(r.Cells["status"])]++
	}
	if status["Failing"] != 1 || status["Available"] != 11 {
		t.Errorf("enactment states %v, want one Failing and eleven Available", status)
	}
}

func str(c tables.Cell) string {
	s, _ := c.(string)
	return strings.TrimSpace(s)
}
