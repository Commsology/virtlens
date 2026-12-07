package health

import (
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"strings"
	"testing"
)

// NW001 judges by the netPolicies table, as the checks of T22 judge by theirs; the tables package tests
// the table against real objects. A row's coverage is one of the table's four words, written out here.
func nwRow(ns, vm, iface, network, coverage, reason string) map[string]any {
	r := map[string]any{"vm": vm, "namespace": ns, "interface": iface, "network": network, "coverage": coverage}
	if reason != "" {
		r["reason"] = reason
	}
	return r
}

// nwDirs sets the direction cells of a row: what a policy that selects the interface names.
func nwDirs(r map[string]any, ingress, egress string) map[string]any {
	r["ingress"], r["egress"] = ingress, egress
	return r
}

const (
	dirSel  = "Selected by a policy"
	dirNone = "No policy VirtLens can see"
)

var nw001Cases = []tcase{
	{name: "a policy that selects only egress leaves ingress unsaid: an information line names the VM and the direction", id: "NW001",
		edit:     withTable("netPolicies", TableOK, nwDirs(nwRow("prod", "web", "default", "Pod network", "Policy selects it", ""), dirNone, dirSel)),
		findings: 1,
		in: func(t *testing.T, f []Finding) {
			t.Helper()
			if f[0].Severity != SevInfo || f[0].Variant != "one-direction" {
				t.Errorf("%+v", f[0])
			}
			said("prod/web (ingress)", "no policy VirtLens can see selects", "rules are not read")(t, f)
		}},
	{name: "and the reverse names egress", id: "NW001",
		edit:     withTable("netPolicies", TableOK, nwDirs(nwRow("prod", "web", "default", "Pod network", "Policy selects it", ""), dirSel, dirNone)),
		findings: 1, in: said("prod/web (egress)")},
	{name: "a VM with an interface missing each direction names both", id: "NW001",
		edit: withTable("netPolicies", TableOK,
			nwDirs(nwRow("prod", "web", "default", "Pod network", "Policy selects it", ""), dirNone, dirSel),
			nwDirs(nwRow("prod", "web", "other", "Pod network", "Policy selects it", ""), dirSel, dirNone)),
		findings: 1, in: said("prod/web (ingress, egress)")},
	{name: "both directions selected is not reported", id: "NW001",
		edit:     withTable("netPolicies", TableOK, nwDirs(nwRow("prod", "web", "default", "Pod network", "Policy selects it", ""), dirSel, dirSel)),
		findings: 0},
	{name: "a direction that is not known is not reported as not selected", id: "NW001",
		edit:     withTable("netPolicies", TableOK, nwDirs(nwRow("prod", "web", "default", "Pod network", "Policy selects it", ""), "", dirSel)),
		findings: 0},
	{name: "no policy in either direction is still the warning, not the information line", id: "NW001",
		edit:     withTable("netPolicies", TableOK, nwDirs(nwRow("prod", "web", "default", "Pod network", "No policy VirtLens can see", ""), dirNone, dirNone)),
		findings: 1, in: func(t *testing.T, f []Finding) {
			t.Helper()
			if f[0].Severity != SevWarning || f[0].Variant != "none" {
				t.Errorf("%+v", f[0])
			}
		}},
	{name: "an interface no policy selects is a warning that says what VirtLens reads and does not", id: "NW001",
		edit:     withTable("netPolicies", TableOK, nwRow("prod", "web", "default", "Pod network", "No policy VirtLens can see", "")),
		findings: 1,
		in: func(t *testing.T, f []Finding) {
			t.Helper()
			if f[0].Severity != SevWarning || f[0].Variant != "none" || f[0].Kind != KindVM {
				t.Errorf("%+v", f[0])
			}
			said("prod/web", "no policy VirtLens can see", "AdminNetworkPolicy", "EgressFirewall", "security groups", "may still be restricted")(t, f)
			text := strings.ToLower(f[0].Message + f[0].Impact + f[0].Fix)
			for _, bad := range []string{"unprotected", "not protected", "is open", "are open", "open to everything"} {
				if strings.Contains(text, bad) {
					t.Errorf("the finding says %q", bad)
				}
			}
			if len(f[0].Related) != 1 || f[0].Related[0].Name != "web" || f[0].Related[0].Kind != "VirtualMachine" {
				t.Errorf("related %+v", f[0].Related)
			}
		}},
	{name: "an interface a policy selects is not reported", id: "NW001",
		edit:     withTable("netPolicies", TableOK, nwRow("prod", "web", "default", "Pod network", "Policy selects it", "")),
		findings: 0},
	{name: "a secondary interface with MultiNetworkPolicy off is an information line of its own, not a warning", id: "NW001",
		edit: withTable("netPolicies", TableOK,
			nwRow("prod", "web", "vlan", "Secondary network", "Not enforceable here", "MultiNetworkPolicy is switched off"),
			nwRow("prod", "web", "default", "Pod network", "Policy selects it", "")),
		findings: 1,
		in: func(t *testing.T, f []Finding) {
			t.Helper()
			if f[0].Severity != SevInfo || f[0].Variant != "not-enforceable" {
				t.Errorf("%+v", f[0])
			}
			said("prod/web", "secondary", "NetworkPolicy does not apply", "MultiNetworkPolicy", "none VirtLens can see")(t, f)
			if strings.Contains(f[0].Message+f[0].Impact, "No policy in the cluster") {
				t.Errorf("the finding says no policy in the cluster can restrict the traffic: %q", f[0].Message)
			}
		}},
	{name: "both lines when there are both kinds of interface, one line each for the cluster, each VM once", id: "NW001",
		edit: withTable("netPolicies", TableOK,
			nwRow("prod", "web", "default", "Pod network", "No policy VirtLens can see", ""),
			nwRow("prod", "web", "vlan", "Secondary network", "No policy VirtLens can see", ""),
			nwRow("prod", "db", "vlan", "Secondary network", "Not enforceable here", "")),
		findings: 2,
		in:       related(1)},
	{name: "cannot tell: the coverage of an interface is not known", id: "NW001",
		edit:     withTable("netPolicies", TableOK, nwRow("prod", "web", "default", "Pod network", "Not known", "NetworkPolicy objects were not captured in this bundle, so they are not known.")),
		findings: 0, notice: true},
	{name: "cannot tell: some interfaces are known and one is not", id: "NW001",
		edit: withTable("netPolicies", TableOK,
			nwRow("prod", "db", "default", "Pod network", "Policy selects it", ""),
			nwRow("prod", "web", "default", "Pod network", "Not known", "Your rights do not allow listing NetworkPolicy objects, so they are not known.")),
		findings: 0, notice: true},
	{name: "cannot tell: the table is refused", id: "NW001", edit: refusedTable("netPolicies"), findings: 0, notice: true},
	{name: "a partly read table still gives what it can", id: "NW001",
		edit:     withTable("netPolicies", TablePartial, nwRow("prod", "web", "default", "Pod network", "No policy VirtLens can see", "")),
		findings: 1},
	{name: "nothing to judge without interfaces", id: "NW001", edit: withTable("netPolicies", TableOK), findings: 0},
}

func TestNW001(t *testing.T) { runT22(t, nw001Cases) }

func TestNW001IsRegisteredWithItsFieldsAndAPageOfTheRegistry(t *testing.T) {
	for _, c := range Checks() {
		if c.ID != "NW001" {
			continue
		}
		if c.Title == "" || c.Kind != KindVM || c.Run == nil || docURL("NW001") != "https://kubevirt.io/user-guide/network/networkpolicy/" {
			t.Errorf("%+v %s", c, docURL("NW001"))
		}
		return
	}
	t.Error("NW001 is not registered")
}

func TestNW001NamesWhatCouldNotBeToldInItsNotice(t *testing.T) {
	fakeTables = map[string]Table{}
	old := TableSource
	TableSource = func(_ *snapshot.Snapshot, id string) Table { return fakeTables[id] }
	defer func() { TableSource = old }()
	w := healthy()
	withTable("netPolicies", TableOK, nwRow("prod", "web", "default", "Pod network", "Not known", "Your rights do not allow listing NetworkPolicy objects, so they are not known."))(w)
	_, notices := w.run(t, "NW001")
	if len(notices) != 1 || !strings.Contains(notices[0], "1 VM interface") || !strings.Contains(notices[0], "Your rights do not allow listing NetworkPolicy objects") {
		t.Errorf("%v", notices)
	}
}

func TestNW001NamesAtMostFiveVMsAndSaysHowManyMore(t *testing.T) {
	for _, c := range []struct {
		vms  []string
		want string
	}{
		{[]string{"a", "b", "c", "d", "e"}, "prod/d and prod/e"},
		{[]string{"a", "b", "c", "d", "e", "f"}, "prod/a, prod/b, prod/c, prod/d, prod/e and 1 more"},
		{[]string{"a", "b", "c", "d", "e", "f", "g"}, "prod/a, prod/b, prod/c, prod/d, prod/e and 2 more"},
	} {
		var rows []map[string]any
		for _, vm := range c.vms {
			rows = append(rows, nwRow("prod", vm, "default", "Pod network", "No policy VirtLens can see", ""))
		}
		fakeTables = map[string]Table{}
		old := TableSource
		TableSource = func(_ *snapshot.Snapshot, id string) Table { return fakeTables[id] }
		w := healthy()
		withTable("netPolicies", TableOK, rows...)(w)
		findings, _ := w.run(t, "NW001")
		TableSource = old
		if len(findings) != 1 || !strings.Contains(findings[0].Message, c.want) || len(findings[0].Related) != len(c.vms) {
			t.Errorf("%d VMs: %+v", len(c.vms), findings)
		}
	}
}

func TestNW001SaysTheSentenceEverySecondaryReasonEndsWithOnceAtTheEndOfItsNotice(t *testing.T) {
	const tail = "A NetworkPolicy does not police a secondary network (measured on a ROVS cluster), and neither does an admin network policy; only a MultiNetworkPolicy can."
	fakeTables = map[string]Table{}
	old := TableSource
	TableSource = func(_ *snapshot.Snapshot, id string) Table { return fakeTables[id] }
	defer func() { TableSource = old }()
	w := healthy()
	withTable("netPolicies", TableOK,
		nwRow("prod", "a", "vlan", "Secondary network", "Not known", "The network attachment definition prod/x was not read. "+tail),
		nwRow("prod", "b", "vlan", "Secondary network", "Not known", "This network uses the \"bridge\" plugin. "+tail))(w)
	_, notices := w.run(t, "NW001")
	if len(notices) != 1 || strings.Count(notices[0], tail) != 1 || !strings.HasSuffix(notices[0], tail) || !strings.Contains(notices[0], "2 VM interfaces") {
		t.Errorf("%q", notices)
	}
}
