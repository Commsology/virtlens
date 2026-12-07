package tables_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func netTable(t *testing.T, id string) tables.Table {
	t.Helper()
	tbl, ok := tables.Get(id)
	if !ok {
		t.Fatalf("no %s table is registered", id)
	}
	return tbl
}

// Kind ids written out, so a test does not depend on the constants it tests.
const (
	idVMs   = "virtualmachines.kubevirt.io"
	idVMIs  = "virtualmachineinstances.kubevirt.io"
	idNADs  = "network-attachment-definitions.k8s.cni.cncf.io"
	idUDNs  = "userdefinednetworks.k8s.ovn.org"
	idCUDNs = "clusteruserdefinednetworks.k8s.ovn.org"
	idNNCPs = "nodenetworkconfigurationpolicies.nmstate.io"
	idNNCEs = "nodenetworkconfigurationenactments.nmstate.io"
)

type netSnap struct {
	vms, vmis, nads, udns, cudns, nncps, nnces []string
	scope                                      snapshot.Scope
	missing                                    []string
}

func (n netSnap) snapshot(t *testing.T) *snapshot.Snapshot {
	t.Helper()
	sc := n.scope
	if sc.Namespaces == nil && !sc.FullRead && len(sc.Refusals) == 0 {
		sc.FullRead = true
	}
	return &snapshot.Snapshot{Scope: sc, Missing: n.missing, Objects: map[string][]snapshot.Object{
		idVMs: objs(t, n.vms...), idVMIs: objs(t, n.vmis...), idNADs: objs(t, n.nads...), idUDNs: objs(t, n.udns...),
		idCUDNs: objs(t, n.cudns...), idNNCPs: objs(t, n.nncps...), idNNCEs: objs(t, n.nnces...),
	}}
}

func (n netSnap) rows(t *testing.T, table string) map[string]map[string]tables.Cell {
	t.Helper()
	out := map[string]map[string]tables.Cell{}
	for _, r := range netTable(t, table).Rows(n.snapshot(t)) {
		out[r.ID] = r.Cells
	}
	return out
}

// vmWith is a VM in namespace team with the given interfaces and networks.
func vmWith(name, ifaces, networks string) string {
	return `{"metadata":{"name":"` + name + `","namespace":"team"},"spec":{"runStrategy":"Always","template":{"spec":{
	  "networks":[` + networks + `],"domain":{"devices":{"interfaces":[` + ifaces + `]}}}}}}`
}

func vmiWith(name, ifaces string) string {
	return `{"metadata":{"name":"` + name + `","namespace":"team"},"status":{"nodeName":"node-1","interfaces":[` + ifaces + `]}}`
}

func TestEveryNetworkBindingIsNamedNeverBlank(t *testing.T) {
	ifaces := `{"name":"a","masquerade":{}},{"name":"b","bridge":{}},{"name":"c","sriov":{}},{"name":"d","macvtap":{}},{"name":"e","passt":{}},` +
		`{"name":"f","slirp":{}},{"name":"g","binding":{"name":"l2bridge"}},{"name":"h","binding":{"name":"passt"}},{"name":"i","binding":{"name":"macvtap"}}`
	var networks []string
	for _, n := range "abcdefghi" {
		networks = append(networks, `{"name":"`+string(n)+`","pod":{}}`)
	}
	rows := netSnap{vms: []string{vmWith("v", ifaces, strings.Join(networks, ","))}}.rows(t, "nics")
	for name, want := range map[string]string{"a": "masquerade", "b": "bridge", "c": "sriov", "d": "macvtap", "e": "passt", "f": "slirp", "g": "l2bridge", "h": "passt", "i": "macvtap"} {
		if got := rows["team/v/"+name]["binding"]; got != want {
			t.Errorf("interface %s binding %v, want %q", name, got, want)
		}
	}
}

func TestABindingTheVMDoesNotSetIsTakenFromTheRunningInstanceAndOtherwiseNotKnown(t *testing.T) {
	vm := `{"metadata":{"name":"v","namespace":"team"},"spec":{"template":{"spec":{"networks":[{"name":"n","multus":{"networkName":"x"}}],"domain":{"devices":{"interfaces":[{"name":"n"}]}}}}}}`
	vmi := `{"metadata":{"name":"v","namespace":"team"},"spec":{"domain":{"devices":{"interfaces":[{"name":"n","binding":{"name":"l2bridge"}}]}}}}`
	if got := (netSnap{vms: []string{vm}, vmis: []string{vmi}}).rows(t, "nics")["team/v/n"]["binding"]; got != "l2bridge" {
		t.Errorf("binding from the instance %v", got)
	}
	if got := (netSnap{vms: []string{vm}}).rows(t, "nics")["team/v/n"]["binding"]; got != nil {
		t.Errorf("a binding nothing names is %v, want not known", got)
	}
}

func TestAnInterfaceHasModelMACAndTheGuestsAddresses(t *testing.T) {
	vm := vmWith("v", `{"name":"default","model":"virtio","masquerade":{},"macAddress":"02:00:00:aa:bb:01"}`, `{"name":"default","pod":{}}`)
	vmi := vmiWith("v", `{"name":"default","mac":"02:00:00:aa:bb:01","ipAddress":"10.0.2.5","ipAddresses":["10.0.2.5","fd10:0:2::5","fe80::1234"],"linkState":"up","interfaceName":"enp1s0","infoSource":"domain, guest-agent","queueCount":2}`)
	c := netSnap{vms: []string{vm}, vmis: []string{vmi}}.rows(t, "nics")["team/v/default"]
	want := map[string]tables.Cell{
		"vm": "v", "namespace": "team", "name": "default", "model": "virtio", "binding": "masquerade", "mac": "02:00:00:aa:bb:01",
		"ipv4": "10.0.2.5", "ipv6": "fd10:0:2::5", "linkState": "up", "interfaceName": "enp1s0", "infoSource": "domain, guest-agent",
		"queueCount": int64(2), "node": "node-1", "network": "Pod network", "nad": nil,
	}
	for k, w := range want {
		if c[k] != w {
			t.Errorf("%s = %#v, want %#v", k, c[k], w)
		}
	}
}

func TestIPv6SkipsLinkLocalAndAnOnlyLinkLocalAddressIsNotKnown(t *testing.T) {
	vm := vmWith("v", `{"name":"a","bridge":{}},{"name":"b","bridge":{}},{"name":"c","bridge":{}}`, `{"name":"a","pod":{}},{"name":"b","pod":{}},{"name":"c","pod":{}}`)
	vmi := vmiWith("v", `{"name":"a","ipAddresses":["fe80::1","2001:db8::7","2001:db8::8","169.254.1.1"]},{"name":"b","ipAddress":"fe80::2"},{"name":"c","ipAddress":"fe80::3","ipAddresses":["fe80::3","10.1.1.1"]}`)
	rows := netSnap{vms: []string{vm}, vmis: []string{vmi}}.rows(t, "nics")
	if got := rows["team/v/a"]["ipv6"]; got != "2001:db8::7, 2001:db8::8" {
		t.Errorf("a ipv6 %v: link-local is skipped, routable ones are all listed", got)
	}
	if got := rows["team/v/a"]["ipv4"]; got != nil {
		t.Errorf("a ipv4 %v: 169.254 is link-local", got)
	}
	if got := rows["team/v/b"]["ipv6"]; got != nil {
		t.Errorf("b ipv6 %v: only link-local, so not known", got)
	}
	if got := rows["team/v/c"]["ipv6"]; got != nil || rows["team/v/c"]["ipv4"] != "10.1.1.1" {
		t.Errorf("c: ipv6 %v ipv4 %v", got, rows["team/v/c"]["ipv4"])
	}
}

func TestAStoppedVMsInterfacesHaveNoRunningFacts(t *testing.T) {
	vm := vmWith("v", `{"name":"a","bridge":{},"macAddress":"02:00:00:00:00:09"}`, `{"name":"a","multus":{"networkName":"vlan10"}}`)
	c := netSnap{vms: []string{vm}}.rows(t, "nics")["team/v/a"]
	for _, k := range []string{"ipv4", "ipv6", "linkState", "interfaceName", "infoSource", "queueCount", "node"} {
		if c[k] != nil {
			t.Errorf("%s = %#v, want not known for a VM that is not running", k, c[k])
		}
	}
	if c["mac"] != "02:00:00:00:00:09" || c["binding"] != "bridge" {
		t.Errorf("configured facts lost: %v", c)
	}
}

func TestAVMThatListsNoInterfaceHasTheDefaultPodNetworkOneUnlessItTurnsItOff(t *testing.T) {
	plain := `{"metadata":{"name":"p","namespace":"team"},"spec":{"template":{"spec":{"domain":{"devices":{}}}}}}`
	off := `{"metadata":{"name":"o","namespace":"team"},"spec":{"template":{"spec":{"domain":{"devices":{"autoattachPodInterface":false}}}}}}`
	rows := netSnap{vms: []string{plain, off}}.rows(t, "nics")
	if len(rows) != 1 || rows["team/p/default"] == nil {
		t.Fatalf("rows %v", rows)
	}
	if c := rows["team/p/default"]; c["network"] != "Pod network" || c["binding"] != nil {
		t.Errorf("default interface %v", c)
	}
}

func TestTheNetworkOfAnInterfaceIsThePodNetworkASecondaryNADOrAPrimaryUserDefinedNetwork(t *testing.T) {
	vm := vmWith("v", `{"name":"default","binding":{"name":"l2bridge"}},{"name":"vlan","bridge":{}},{"name":"other","bridge":{}},{"name":"same","bridge":{}}`,
		`{"name":"default","pod":{}},{"name":"vlan","multus":{"networkName":"team/vlan-205"}},{"name":"other","multus":{"networkName":"infra/shared-net"}},{"name":"same","multus":{"networkName":"vlan-205"}}`)
	nads := []string{
		`{"metadata":{"name":"payroll","namespace":"team","ownerReferences":[{"kind":"UserDefinedNetwork","name":"payroll"}]},"spec":{"config":"{\"type\":\"ovn-k8s-cni-overlay\",\"topology\":\"layer2\",\"role\":\"primary\"}"}}`,
		`{"metadata":{"name":"vlan-205","namespace":"team"},"spec":{"config":"{\"type\":\"cnv-bridge\",\"bridge\":\"br-vm\",\"vlan\":205}"}}`,
	}
	rows := netSnap{vms: []string{vm}, nads: nads, udns: []string{`{"metadata":{"name":"payroll","namespace":"team"},"spec":{"topology":"Layer2","layer2":{"role":"Primary"}}}`}}.rows(t, "nics")
	for name, want := range map[string][2]tables.Cell{
		"default": {"Primary UDN", "team/payroll"},
		"vlan":    {"Secondary network", "team/vlan-205"},
		"other":   {"Secondary network", "infra/shared-net"},
		"same":    {"Secondary network", "team/vlan-205"},
	} {
		c := rows["team/v/"+name]
		if c["network"] != want[0] || c["nad"] != want[1] {
			t.Errorf("%s: network %v nad %v, want %v", name, c["network"], c["nad"], want)
		}
	}
}

func TestAPrimaryClusterUserDefinedNetworkIsFoundFromTheNADItMade(t *testing.T) {
	vm := vmWith("v", `{"name":"default","binding":{"name":"passt"}}`, `{"name":"default","pod":{}}`)
	nad := `{"metadata":{"name":"tenant","namespace":"team","ownerReferences":[{"kind":"ClusterUserDefinedNetwork","name":"tenant"}]},"spec":{"config":"{\"type\":\"ovn-k8s-cni-overlay\",\"topology\":\"layer3\",\"role\":\"primary\"}"}}`
	c := netSnap{vms: []string{vm}, nads: []string{nad}}.rows(t, "nics")["team/v/default"]
	if c["network"] != "Primary CUDN" || c["nad"] != "team/tenant" || c["binding"] != "passt" {
		t.Errorf("%v", c)
	}
}

func TestWithoutTheNADsThePodNetworkIsShownAsThePodNetwork(t *testing.T) {
	vm := vmWith("v", `{"name":"default","binding":{"name":"l2bridge"}}`, `{"name":"default","pod":{}}`)
	c := netSnap{vms: []string{vm}, missing: []string{idNADs}}.rows(t, "nics")["team/v/default"]
	if c["network"] != "Pod network" || c["nad"] != nil {
		t.Errorf("%v", c)
	}
}

func TestOnlyTheInterfaceOnTheMainNetworkIsPrimary(t *testing.T) {
	// A pod network is the main network. A multus network marked default replaces it.
	podVM := vmWith("pod", `{"name":"a","bridge":{}},{"name":"b","bridge":{}}`, `{"name":"a","multus":{"networkName":"x"}},{"name":"b","pod":{}}`)
	defVM := vmWith("def", `{"name":"a","bridge":{}},{"name":"b","bridge":{}}`, `{"name":"a","multus":{"networkName":"x"}},{"name":"b","multus":{"networkName":"y","default":true}}`)
	secVM := vmWith("sec", `{"name":"a","bridge":{}},{"name":"b","bridge":{}}`, `{"name":"a","multus":{"networkName":"x"}},{"name":"b","multus":{"networkName":"y"}}`)
	rows := netSnap{vms: []string{podVM, defVM, secVM}}.rows(t, "nics")
	for id, want := range map[string]string{
		"team/pod/a": "No", "team/pod/b": "Yes", "team/def/a": "No", "team/def/b": "Yes", "team/sec/a": "Yes", "team/sec/b": "No",
	} {
		if got := rows[id]["primary"]; got != want {
			t.Errorf("%s primary %v, want %s", id, got, want)
		}
	}
}

func TestThePrimaryIPOfAVMWithNoPodNetworkIsThatOfItsMainNetwork(t *testing.T) {
	// The second interface is the default multus network; the first has an address too.
	vm := `{"metadata":{"name":"v","namespace":"team"},"spec":{"template":{"spec":{"networks":[{"name":"a","multus":{"networkName":"x"}},{"name":"b","multus":{"networkName":"y","default":true}}]}}}}`
	vmi := `{"metadata":{"name":"v","namespace":"team"},"status":{"interfaces":[{"name":"a","ipAddress":"192.0.2.10"},{"name":"b","ipAddress":"198.51.100.20"}]}}`
	rows := netSnap{vms: []string{vm}, vmis: []string{vmi}}.rows(t, "vms")
	if got := rows["team/v"]["ip"]; got != "198.51.100.20" {
		t.Errorf("primary IP %v, want the address on the default multus network", got)
	}
}

func TestOnTheSecondaryNetworkOnlyEdgeBundleThePrimaryIPAndTheInterfacesAgree(t *testing.T) {
	s := netEdge(t, "secondary-network-only").Snapshot()
	vms := map[string]map[string]tables.Cell{}
	for _, r := range netTable(t, "vms").Rows(s) {
		vms[r.ID] = r.Cells
	}
	nics := map[string]map[string]tables.Cell{}
	for _, r := range netTable(t, "nics").Rows(s) {
		nics[r.ID] = r.Cells
	}
	// 198.51.100.10 is the only routable address; fe80::1 is link-local.
	if vms["net/sec-running"]["ip"] != "198.51.100.10" {
		t.Errorf("VM primary IP %v", vms["net/sec-running"]["ip"])
	}
	run := nics["net/sec-running/vlan10"]
	if run["ipv4"] != "198.51.100.10" || run["ipv6"] != nil || run["primary"] != "Yes" || run["network"] != "Secondary network" || run["nad"] != "net/vlan10-nad" || run["binding"] != "bridge" {
		t.Errorf("running VM's interface %v", run)
	}
	if st := nics["net/sec-stopped/vlan10"]; st == nil || st["ipv4"] != nil || st["primary"] != "Yes" {
		t.Errorf("stopped VM's interface %v", st)
	}
	for id := range nics {
		if strings.HasPrefix(id, "net/sec-no-nic/") {
			t.Errorf("a VM with no interface has the row %s", id)
		}
	}
	if len(nics) != 2 {
		t.Errorf("%d rows, want 2 (sec-running and sec-stopped)", len(nics))
	}
}

func TestNicsLinksToTheVMTheNodeAndTheNetwork(t *testing.T) {
	cols := map[string]tables.Column{}
	for _, c := range netTable(t, "nics").Columns {
		cols[c.Key] = c
	}
	for key, want := range map[string][2]string{"vm": {"vms", "name"}, "node": {"nodes", "name"}, "nad": {"networks", "ref"}} {
		c := cols[key]
		if c.Type != tables.TypeLink || c.LinkTable != want[0] || c.LinkColumn != want[1] {
			t.Errorf("%s column: %+v", key, c)
		}
	}
	if _, ok := netTable(t, "networks").Column("ref"); !ok {
		t.Error("the networks table has no ref column for the link to land on")
	}
}

func TestNicsIsNotInstalledWithoutKubeVirtAndEveryRowIsAVMsInterface(t *testing.T) {
	tbl := netTable(t, "nics")
	if tbl.Needs != idVMs {
		t.Errorf("needs %q", tbl.Needs)
	}
	st := tbl.State(&snapshot.Snapshot{Missing: []string{idVMs}})
	if st.Kind != tables.StateNotInstalled {
		t.Errorf("state %+v", st)
	}
}

func TestNicsHasTheColumnsOfTheDataModel(t *testing.T) {
	tbl := netTable(t, "nics")
	if tbl.Title != "Network interfaces" || tbl.RVSheet != "vNetwork" {
		t.Errorf("%q %q", tbl.Title, tbl.RVSheet)
	}
	for _, k := range []string{"vm", "namespace", "name", "model", "binding", "network", "nad", "mac", "ipv4", "ipv6", "linkState", "interfaceName", "infoSource", "queueCount", "node", "primary"} {
		if _, ok := tbl.Column(k); !ok {
			t.Errorf("no column %s", k)
		}
	}
}

func netEdge(t *testing.T, name string) *fixtures.Bundle {
	t.Helper()
	b, ok := demo.EdgeBundles()[name]
	if !ok {
		t.Fatalf("no edge bundle %q", name)
	}
	return b
}
