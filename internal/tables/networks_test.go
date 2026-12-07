package tables_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func nad(ns, name, config string, owner string) string {
	own := ""
	if owner != "" {
		own = `,"ownerReferences":[{"kind":"` + strings.Split(owner, "/")[0] + `","name":"` + strings.Split(owner, "/")[1] + `"}]`
	}
	return `{"metadata":{"name":"` + name + `","namespace":"` + ns + `"` + own + `},"spec":{"config":` + jsonString(config) + `}}`
}

func jsonString(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}

const (
	bridgeNAD  = `{"cniVersion":"0.3.1","name":"vlan-205","type":"cnv-bridge","bridge":"br-vm","vlan":205,"mtu":1500,"ipam":{"type":"whereabouts","range":"10.205.4.0/24"}}`
	localnetNA = `{"cniVersion":"1.0.0","name":"vpc","type":"ovn-k8s-cni-overlay","netAttachDefName":"team/vpc","topology":"localnet","physicalNetworkName":"vpc-vlans","vlanID":301,"mtu":8900,"subnets":"10.77.0.0/16,fd12::/64"}`
	udnNAD     = `{"cniVersion":"1.0.0","name":"team.payroll","type":"ovn-k8s-cni-overlay","netAttachDefName":"team/payroll","topology":"layer2","role":"primary","subnets":"172.31.8.0/22","mtu":8900}`
)

func TestEveryNADIsARowWithWhatItsConfigSays(t *testing.T) {
	rows := netSnap{nads: []string{
		nad("team", "vlan-205", bridgeNAD, ""),
		nad("team", "vpc", localnetNA, ""),
		nad("team", "bare", `{"cniVersion":"0.3.1","name":"bare","type":"bridge","bridge":"br1"}`, ""),
		nad("team", "broken", `not json`, ""),
		nad("team", "mac", `{"type":"macvlan","master":"ens3","ipam":{"type":"dhcp"}}`, ""),
	}}.rows(t, "networks")
	for id, want := range map[string]map[string]tables.Cell{
		"NAD/team/vlan-205": {"kind": "NAD", "name": "vlan-205", "namespaces": "team", "ref": "team/vlan-205", "plugin": "cnv-bridge", "topology": "bridge", "role": "secondary",
			"subnets": "10.205.4.0/24", "mtu": int64(1500), "bridge": "br-vm", "vlan": int64(205), "physicalNetwork": nil, "managedBy": "none", "status": nil},
		"NAD/team/vpc": {"plugin": "ovn-k8s-cni-overlay", "topology": "localnet", "role": "secondary", "subnets": "10.77.0.0/16, fd12::/64", "mtu": int64(8900),
			"physicalNetwork": "vpc-vlans", "vlan": int64(301), "bridge": nil},
		"NAD/team/bare":   {"plugin": "bridge", "topology": "bridge", "bridge": "br1", "subnets": "none", "vlan": nil, "mtu": nil},
		"NAD/team/broken": {"plugin": nil, "topology": nil, "role": nil, "subnets": nil, "mtu": nil, "vlan": nil, "bridge": nil},
		"NAD/team/mac":    {"plugin": "macvlan", "topology": "macvlan", "bridge": "ens3", "subnets": "dhcp"},
	} {
		got := rows[id]
		if got == nil {
			t.Errorf("no row %s in %v", id, keys(rows))
			continue
		}
		for k, w := range want {
			if got[k] != w {
				t.Errorf("%s %s = %#v, want %#v", id, k, got[k], w)
			}
		}
	}
}

func keys[V any](m map[string]V) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestAUserDefinedNetworkIsARowWithItsTopologyRoleSubnetsAndStatus(t *testing.T) {
	l2 := `{"metadata":{"name":"payroll","namespace":"team"},"spec":{"topology":"Layer2","layer2":{"role":"Primary","subnets":["172.31.8.0/22"],"mtu":8900}},
	  "status":{"conditions":[{"type":"NetworkCreated","status":"True","reason":"NetworkAttachmentDefinitionCreated","lastTransitionTime":"2026-10-01T10:00:05Z"}]}}`
	l3 := `{"metadata":{"name":"tenant","namespace":"dev"},"spec":{"topology":"Layer3","layer3":{"role":"Secondary","subnets":[{"cidr":"192.168.40.0/24","hostSubnet":26}]}},
	  "status":{"conditions":[{"type":"NetworkCreated","status":"False","reason":"SyncError","message":"cannot create"}]}}`
	bare := `{"metadata":{"name":"nostatus","namespace":"dev"},"spec":{"topology":"Layer2","layer2":{"role":"Secondary"}}}`
	rows := netSnap{udns: []string{l2, l3, bare}}.rows(t, "networks")
	for id, want := range map[string]map[string]tables.Cell{
		"UDN/team/payroll": {"kind": "UDN", "name": "payroll", "namespaces": "team", "topology": "layer2", "role": "primary", "subnets": "172.31.8.0/22", "mtu": int64(8900),
			"status": "Ready", "conditions": "NetworkCreated=True", "plugin": "ovn-k8s-cni-overlay", "ref": "team/payroll", "managedBy": nil, "vlan": nil},
		"UDN/dev/tenant":   {"topology": "layer3", "role": "secondary", "subnets": "192.168.40.0/24 (/26 per node)", "mtu": nil, "status": "Not ready", "conditions": "NetworkCreated=False"},
		"UDN/dev/nostatus": {"topology": "layer2", "role": "secondary", "subnets": "none", "status": nil, "conditions": nil},
	} {
		got := rows[id]
		if got == nil {
			t.Errorf("no row %s in %v", id, keys(rows))
			continue
		}
		for k, w := range want {
			if got[k] != w {
				t.Errorf("%s %s = %#v, want %#v", id, k, got[k], w)
			}
		}
	}
}

const cudnLocalnet = `{"metadata":{"name":"acme-localnet"},"spec":{"namespaceSelector":{"matchLabels":{"net":"yes"}},"network":{"topology":"Localnet",
	"localnet":{"role":"Secondary","physicalNetworkName":"vpc-vlans","subnets":["10.77.0.0/16"],"vlan":{"mode":"Access","access":{"id":205}}}}},
	"status":{"conditions":[{"type":"NetworkCreated","status":"True","lastTransitionTime":"2026-10-02T10:00:05Z"}]}}`

func TestAClusterUserDefinedNetworkIsARowWithItsNamespacesFromTheNADsItMade(t *testing.T) {
	owned := func(ns string) string {
		return nad(ns, "acme-localnet", localnetNA, "ClusterUserDefinedNetwork/acme-localnet")
	}
	rows := netSnap{cudns: []string{cudnLocalnet}, nads: []string{owned("team"), owned("infra")}}.rows(t, "networks")
	c := rows["CUDN/acme-localnet"]
	for k, w := range map[string]tables.Cell{"kind": "CUDN", "name": "acme-localnet", "namespaces": "infra, team", "topology": "localnet", "role": "secondary",
		"physicalNetwork": "vpc-vlans", "vlan": int64(205), "subnets": "10.77.0.0/16", "mtu": nil, "status": "Ready", "ref": "acme-localnet", "plugin": "ovn-k8s-cni-overlay"} {
		if c[k] != w {
			t.Errorf("%s = %#v, want %#v", k, c[k], w)
		}
	}
	// The NADs it made are rows too, saying who made them.
	for _, id := range []string{"NAD/team/acme-localnet", "NAD/infra/acme-localnet"} {
		if got := rows[id]["managedBy"]; got != "CUDN acme-localnet" {
			t.Errorf("%s managedBy %v", id, got)
		}
	}
}

func TestACUDNsNamespacesAreNotKnownWhenTheNADsCannotBeRead(t *testing.T) {
	for name, s := range map[string]netSnap{
		"missing": {cudns: []string{cudnLocalnet}, missing: []string{idNADs}},
		"refused": {cudns: []string{cudnLocalnet}, scope: snapshot.Scope{FullRead: true, Refusals: []snapshot.Refusal{{Resource: idNADs, Verb: "list"}}}},
	} {
		c := s.rows(t, "networks")["CUDN/acme-localnet"]
		if c["namespaces"] != nil || c["vmCount"] != nil {
			t.Errorf("%s: namespaces %v, VMs %v: with no NADs read neither is known", name, c["namespaces"], c["vmCount"])
		}
	}
	// And a CUDN no namespace selects has none, which is known.
	if got := (netSnap{cudns: []string{cudnLocalnet}}).rows(t, "networks")["CUDN/acme-localnet"]["namespaces"]; got != "none" {
		t.Errorf("namespaces %v, want none", got)
	}
}

func TestVMCountIsTheVMsWithAnInterfaceOnTheNetwork(t *testing.T) {
	udn := `{"metadata":{"name":"payroll","namespace":"team"},"spec":{"topology":"Layer2","layer2":{"role":"Primary"}}}`
	vms := []string{
		// v1: default pod network, which is the namespace's primary UDN. v2: only a secondary NAD. v3: both.
		vmWith("v1", `{"name":"default","binding":{"name":"l2bridge"}}`, `{"name":"default","pod":{}}`),
		vmWith("v2", `{"name":"vlan","bridge":{}}`, `{"name":"vlan","multus":{"networkName":"vlan-205"}}`),
		vmWith("v3", `{"name":"default","binding":{"name":"l2bridge"}},{"name":"vlan","bridge":{}},{"name":"vlan2","bridge":{}}`,
			`{"name":"default","pod":{}},{"name":"vlan","multus":{"networkName":"team/vlan-205"}},{"name":"vlan2","multus":{"networkName":"vlan-205"}}`),
	}
	nads := []string{nad("team", "payroll", udnNAD, "UserDefinedNetwork/payroll"), nad("team", "vlan-205", bridgeNAD, "")}
	rows := netSnap{vms: vms, nads: nads, udns: []string{udn}}.rows(t, "networks")
	if got := rows["NAD/team/vlan-205"]["vmCount"]; got != int64(2) {
		t.Errorf("vlan-205 VMs %v: v2 and v3, v3 counted once though it has two interfaces on it", got)
	}
	for _, id := range []string{"UDN/team/payroll", "NAD/team/payroll"} {
		if got := rows[id]["vmCount"]; got != int64(2) {
			t.Errorf("%s VMs %v: v1 and v3 through the pod network", id, got)
		}
	}
}

func TestACUDNsVMCountIsTheVMsOnAnyNADItMade(t *testing.T) {
	owned := func(ns string) string {
		return nad(ns, "acme-localnet", localnetNA, "ClusterUserDefinedNetwork/acme-localnet")
	}
	vm := func(name, ns string) string {
		return strings.Replace(vmWith(name, `{"name":"n","bridge":{}}`, `{"name":"n","multus":{"networkName":"acme-localnet"}}`), `"namespace":"team"`, `"namespace":"`+ns+`"`, 1)
	}
	rows := netSnap{cudns: []string{cudnLocalnet}, nads: []string{owned("team"), owned("infra")}, vms: []string{vm("a", "team"), vm("b", "infra"), vm("c", "infra")}}.rows(t, "networks")
	if got := rows["CUDN/acme-localnet"]["vmCount"]; got != int64(3) {
		t.Errorf("CUDN VMs %v, want 3", got)
	}
	if got := rows["NAD/infra/acme-localnet"]["vmCount"]; got != int64(2) {
		t.Errorf("infra NAD VMs %v, want 2", got)
	}
}

func TestVMCountIsNotKnownUnlessTheUserMayReadEveryVMAndZeroWithoutKubeVirt(t *testing.T) {
	nads := []string{nad("team", "vlan-205", bridgeNAD, "")}
	vm := vmWith("v", `{"name":"vlan","bridge":{}}`, `{"name":"vlan","multus":{"networkName":"vlan-205"}}`)
	for name, tc := range map[string]struct {
		s    netSnap
		want tables.Cell
	}{
		"full read":    {netSnap{nads: nads, vms: []string{vm}}, int64(1)},
		"limited user": {netSnap{nads: nads, vms: []string{vm}, scope: snapshot.Scope{Namespaces: []string{"team"}}}, nil},
		"VMs refused":  {netSnap{nads: nads, scope: snapshot.Scope{FullRead: true, Refusals: []snapshot.Refusal{{Resource: idVMs, Verb: "list"}}}}, nil},
		"no KubeVirt":  {netSnap{nads: nads, missing: []string{idVMs}}, int64(0)},
	} {
		if got := tc.s.rows(t, "networks")["NAD/team/vlan-205"]["vmCount"]; got != tc.want {
			t.Errorf("%s: %#v, want %#v", name, got, tc.want)
		}
	}
}

func TestNetworksReadsThreeKindsAndIsNotInstalledOnlyWhenNoneIsServed(t *testing.T) {
	tbl := netTable(t, "networks")
	if tbl.Title != "Networks" || tbl.Needs != idNADs {
		t.Errorf("%q needs %q", tbl.Title, tbl.Needs)
	}
	all := []string{idNADs, idUDNs, idCUDNs}
	if st := tbl.State(&snapshot.Snapshot{Missing: all}); st.Kind != tables.StateNotInstalled || !allContain(st.Message, all...) || !strings.Contains(st.Message, "not installed") {
		t.Errorf("none served: %+v", st)
	}
	st := tbl.State(&snapshot.Snapshot{Missing: []string{idUDNs, idCUDNs}})
	if st.Kind != tables.StateOK || !allContain(st.Message, idUDNs, idCUDNs, "not installed") || strings.Contains(st.Message, idNADs) {
		t.Errorf("two of three missing: %+v; the rows of the third are shown and the note names the other two", st)
	}
	if st := tbl.State(&snapshot.Snapshot{}); st.Kind != tables.StateOK || st.Message != "" {
		t.Errorf("all served: %+v", st)
	}
}

func TestNetworksIsRefusedWhenEveryKindIsMissingOrRefusedAndOneIsRefused(t *testing.T) {
	tbl := netTable(t, "networks")
	refuse := func(ids ...string) []snapshot.Refusal {
		var out []snapshot.Refusal
		for _, id := range ids {
			out = append(out, snapshot.Refusal{Resource: id, Verb: "list"})
		}
		return out
	}
	st := tbl.State(&snapshot.Snapshot{Scope: snapshot.Scope{Refusals: refuse(idNADs, idUDNs, idCUDNs)}})
	if st.Kind != tables.StateRefused || !allContain(st.Message, idNADs, idUDNs, idCUDNs, "notice") {
		t.Errorf("all refused: %+v", st)
	}
	st = tbl.State(&snapshot.Snapshot{Missing: []string{idUDNs, idCUDNs}, Scope: snapshot.Scope{Refusals: refuse(idNADs)}})
	if st.Kind != tables.StateRefused || !strings.Contains(st.Message, idNADs) {
		t.Errorf("one refused, two missing: %+v", st)
	}
	st = tbl.State(&snapshot.Snapshot{Scope: snapshot.Scope{Refusals: refuse(idUDNs)}})
	if st.Kind != tables.StateOK || !allContain(st.Message, idUDNs, "notice") {
		t.Errorf("one refused: %+v; the note says what the user cannot read", st)
	}
}

func allContain(s string, parts ...string) bool {
	for _, p := range parts {
		if !strings.Contains(s, p) {
			return false
		}
	}
	return true
}

func TestNetworksHasTheColumnsOfTheDataModel(t *testing.T) {
	tbl := netTable(t, "networks")
	for _, k := range []string{"name", "kind", "namespaces", "topology", "role", "subnets", "mtu", "physicalNetwork", "bridge", "vlan", "vmCount", "status", "conditions", "managedBy", "plugin", "ref"} {
		if _, ok := tbl.Column(k); !ok {
			t.Errorf("no column %s", k)
		}
	}
}
