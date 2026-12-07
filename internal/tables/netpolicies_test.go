package tables_test

import (
	"os"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// The words of the table, written out so a test does not depend on the constants it tests.
const (
	covSelected       = "Policy selects it"
	covNone           = "No policy VirtLens can see"
	covNotEnforceable = "Not enforceable here"
	covUnknown        = "Not known"
)

// policyRows are the rows of the netPolicies table by id.
func policyRows(t *testing.T, s *snapshot.Snapshot) map[string]map[string]tables.Cell {
	t.Helper()
	out := map[string]map[string]tables.Cell{}
	for _, r := range netTable(t, "netPolicies").Rows(s) {
		out[r.ID] = r.Cells
	}
	return out
}

func str(c tables.Cell) string {
	s, _ := c.(string)
	return s
}

type policyWant struct {
	network, nad, coverage, policies, ingress, egress, denyAll string
	reason                                                     []string // each must be in the reason
}

func checkPolicyRow(t *testing.T, rows map[string]map[string]tables.Cell, id string, w policyWant) {
	t.Helper()
	c, ok := rows[id]
	if !ok {
		t.Errorf("no row %s", id)
		return
	}
	for key, exp := range map[string]string{"network": w.network, "nad": w.nad, "coverage": w.coverage, "policies": w.policies, "ingress": w.ingress, "egress": w.egress, "denyAll": w.denyAll} {
		if got, isNil := str(c[key]), c[key] == nil; got != exp || isNil != (exp == "") {
			t.Errorf("%s %s: %v, want %q", id, key, c[key], exp)
		}
	}
	for _, r := range w.reason {
		if !strings.Contains(str(c["reason"]), r) {
			t.Errorf("%s: the reason %q does not say %q", id, str(c["reason"]), r)
		}
	}
}

// Hand calculation, from the comment above the case in internal/demo/edge_netpolicy.go.
func TestThePodNetworkWithAndWithoutADefaultDeny(t *testing.T) {
	rows := policyRows(t, netEdge(t, "netpolicy-pod-network").Snapshot())
	if len(rows) != 6 {
		t.Errorf("%d rows, want 6 (one pod network interface for each of 6 VMs)", len(rows))
	}
	both := policyWant{network: "Pod network", coverage: covSelected, policies: "default-deny", ingress: "Selected by a policy", egress: "Selected by a policy", denyAll: "Ingress and egress"}
	checkPolicyRow(t, rows, "shop/web-1/default", both)
	stopped := both
	stopped.reason = []string{"not running"}
	checkPolicyRow(t, rows, "shop/legacy-1/default", stopped)
	if str(rows["shop/legacy-1/default"]["status"]) != "Stopped" {
		t.Errorf("status %v", rows["shop/legacy-1/default"]["status"])
	}
	checkPolicyRow(t, rows, "data/db-1/default", policyWant{network: "Pod network", coverage: covSelected, policies: "allow-db", ingress: "Selected by a policy", egress: covNone, denyAll: "None"})
	none := policyWant{network: "Pod network", coverage: covNone, ingress: covNone, egress: covNone, denyAll: "None"}
	checkPolicyRow(t, rows, "data/cache-1/default", none)
	checkPolicyRow(t, rows, "batch/batch-1/default", none)
	checkPolicyRow(t, rows, "lookup/look-1/default", policyWant{network: "Pod network", coverage: covUnknown, reason: []string{"by-vm-name", "vm.kubevirt.io/name"}})
}

func TestAPrimaryUserDefinedNetworkIsPolicedByANetworkPolicy(t *testing.T) {
	rows := policyRows(t, netEdge(t, "netpolicy-primary-udn").Snapshot())
	checkPolicyRow(t, rows, "team/pay-1/default", policyWant{network: "Primary UDN", nad: "team/payroll", coverage: covSelected, policies: "allow-pay", ingress: "Selected by a policy", egress: covNone, denyAll: "None"})
	checkPolicyRow(t, rows, "team/pay-2/default", policyWant{network: "Primary UDN", nad: "team/payroll", coverage: covNone, ingress: covNone, egress: covNone, denyAll: "None"})
}

func TestASecondaryNetworkWithMultiNetworkPolicyOffIsNotEnforceableHereWhateverNetworkPolicyIsInForce(t *testing.T) {
	rows := policyRows(t, netEdge(t, "netpolicy-secondary-off").Snapshot())
	checkPolicyRow(t, rows, "net/s1/default", policyWant{network: "Pod network", coverage: covSelected, policies: "deny-all", ingress: "Selected by a policy", egress: "Selected by a policy", denyAll: "Ingress and egress"})
	for id, nad := range map[string]string{"net/s1/vlan": "net/vlan-205", "net/s2/vlan": "net/vlan-205", "net/s3/legacy": "net/legacy-bridge"} {
		checkPolicyRow(t, rows, id, policyWant{network: "Secondary network", nad: nad, coverage: covNotEnforceable, reason: []string{"MultiNetworkPolicy is switched off", "NetworkPolicy does not"}})
	}
}

func TestASecondaryNetworkWithMultiNetworkPolicyOnIsSelectedOnlyByAPolicyThatNamesIt(t *testing.T) {
	rows := policyRows(t, netEdge(t, "netpolicy-secondary-on").Snapshot())
	checkPolicyRow(t, rows, "net/s1/default", policyWant{network: "Pod network", coverage: covSelected, policies: "deny-all", ingress: "Selected by a policy", egress: "Selected by a policy", denyAll: "Ingress and egress"})
	checkPolicyRow(t, rows, "net/s1/vlan", policyWant{network: "Secondary network", nad: "net/vlan-205", coverage: covSelected, policies: "vlan-in", ingress: "Selected by a policy", egress: covNone, denyAll: "Ingress",
		reason: []string{"NetworkPolicy does not", "localnet"}})
	checkPolicyRow(t, rows, "net/s2/vlan", policyWant{network: "Secondary network", nad: "net/vlan-205", coverage: covNone, ingress: covNone, egress: covNone, denyAll: "None", reason: []string{"NetworkPolicy does not"}})
	checkPolicyRow(t, rows, "net/s3/legacy", policyWant{network: "Secondary network", nad: "net/legacy-bridge", coverage: covUnknown, reason: []string{"cnv-bridge", "OVN-Kubernetes"}})
}

// The rule of the ticket, on every bundle: an interface on a secondary network is never counted as covered
// by a NetworkPolicy. deny-all selects every pod of the namespace, and none of these rows may list it.
func TestNoSecondaryInterfaceIsEverCoveredByANetworkPolicy(t *testing.T) {
	for _, name := range []string{"netpolicy-secondary-off", "netpolicy-secondary-on", "netpolicy-pod-network"} {
		for id, c := range policyRows(t, netEdge(t, name).Snapshot()) {
			if str(c["network"]) == "Secondary network" && strings.Contains(str(c["policies"]), "deny-all") {
				t.Errorf("%s %s lists a NetworkPolicy for a secondary interface: %v", name, id, c)
			}
		}
	}
	demo, err := fixtures.ReadFile("../../fixtures/demo/demo.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	covered := 0
	for id, c := range policyRows(t, demo.Snapshot()) {
		if str(c["network"]) == "Secondary network" && str(c["coverage"]) == covSelected {
			covered++
			if !strings.Contains(str(c["reason"]), "NetworkPolicy does not") {
				t.Errorf("%s: a secondary interface is covered and the reason does not say a NetworkPolicy does not police it: %v", id, c["reason"])
			}
		}
	}
	if covered == 0 {
		t.Error("the demo has no secondary interface selected by a MultiNetworkPolicy")
	}
}

func TestANetworkWhoseAttachmentDefinitionsWereRefusedIsNotKnownSoNeitherIsItsCoverage(t *testing.T) {
	s := netEdge(t, "netpolicy-pod-network").Snapshot()
	s.Scope = snapshot.Scope{Refusals: []snapshot.Refusal{{Resource: "network-attachment-definitions.k8s.cni.cncf.io", Verb: "list", Role: "a role"}}}
	for id, c := range policyRows(t, s) {
		if c["network"] != nil || str(c["coverage"]) != covUnknown || !strings.Contains(str(c["reason"]), "network") {
			t.Errorf("%s: %v", id, c)
		}
	}
}

func TestAKindThatWasNeverCapturedMakesEveryInterfaceNotKnownAndTheNoteSaysSo(t *testing.T) {
	s := netEdge(t, "netpolicy-pod-network").Snapshot()
	s.Unread = []string{"networkpolicies.networking.k8s.io"}
	tbl := netTable(t, "netPolicies")
	for id, c := range policyRows(t, s) {
		if str(c["coverage"]) != covUnknown || !strings.Contains(str(c["reason"]), "not captured") || c["policies"] != nil || c["ingress"] != nil {
			t.Errorf("%s: %v", id, c)
		}
	}
	if st := tbl.State(s); st.Kind != tables.StateOK || !strings.Contains(st.Message, "NetworkPolicy objects were not captured") {
		t.Errorf("%+v", st)
	}
}

// The lab (21 November 2026) lists the policy kinds. It holds 119 NetworkPolicies, none in the five namespaces
// that hold VMs (ns-23 to ns-27; the policies of ns-05, ns-08, ns-20 and ns-29 select no VM), no
// MultiNetworkPolicy, and the Network operator with useMultiNetworkPolicy true. So each of the 44 interfaces, all on
// the pod network, has "No policy VirtLens can see", which says nothing about whether the network is open.
func TestTheLabBundleHoldsNoPolicyInTheNamespacesOfItsVMsSoEveryInterfaceSaysNoPolicyVirtLensCanSee(t *testing.T) {
	lab, err := fixtures.ReadFile("../../fixtures/lab-2026-11-21.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	rows := policyRows(t, lab.Snapshot())
	if len(rows) != 44 {
		t.Fatalf("%d rows, want one for each of the 44 interfaces", len(rows))
	}
	for id, c := range rows {
		if str(c["coverage"]) != covNone || str(c["network"]) != "Pod network" || c["policies"] != nil {
			t.Errorf("%s: %v", id, c)
		}
	}
}

func TestTheNetPoliciesTableSaysWhatItReadsAndWhatItDoesNotAndNeverCallsAnInterfaceUnprotected(t *testing.T) {
	tbl := netTable(t, "netPolicies")
	if tbl.Title != "Network policy coverage" || tbl.Needs != "virtualmachines.kubevirt.io" {
		t.Errorf("%q %q", tbl.Title, tbl.Needs)
	}
	for _, k := range []string{"vm", "namespace", "interface", "status", "network", "nad", "coverage", "policies", "ingress", "egress", "denyAll", "reason"} {
		if _, ok := tbl.Column(k); !ok {
			t.Errorf("no column %s", k)
		}
	}
	note := tbl.State(netEdge(t, "netpolicy-pod-network").Snapshot()).Message
	for _, w := range []string{"NetworkPolicy", "MultiNetworkPolicy", "AdminNetworkPolicy", "EgressFirewall", "security groups"} {
		if !strings.Contains(note, w) {
			t.Errorf("the note does not name %s: %q", w, note)
		}
	}
	help := ""
	for _, c := range tbl.Columns {
		help += " " + c.Label + " " + c.Help
	}
	for _, text := range []string{strings.ToLower(note), strings.ToLower(help)} {
		for _, bad := range []string{"unprotected", "not protected", "open to everything"} {
			if strings.Contains(text, bad) {
				t.Errorf("the table says %q", bad)
			}
		}
	}
	if c, _ := tbl.Column("vm"); c.LinkTable != "vms" {
		t.Errorf("the VM is not a link to the VMs table: %+v", c)
	}
	if c, _ := tbl.Column("nad"); c.LinkTable != "networks" || c.LinkColumn != "ref" {
		t.Errorf("the network attachment is not a link to the Networks table: %+v", c)
	}
}

func TestTheNetPoliciesTableIsNotInstalledWithoutKubeVirtAndRefusedWithoutVMs(t *testing.T) {
	tbl := netTable(t, "netPolicies")
	if st := tbl.State(&snapshot.Snapshot{Missing: []string{"virtualmachines.kubevirt.io"}}); st.Kind != tables.StateNotInstalled {
		t.Errorf("%+v", st)
	}
	s := &snapshot.Snapshot{Scope: snapshot.Scope{Refusals: []snapshot.Refusal{{Resource: "virtualmachines.kubevirt.io", Verb: "list", Role: "a role"}}}}
	if st := tbl.State(s); st.Kind != tables.StateRefused {
		t.Errorf("%+v", st)
	}
}

func TestARefusedPolicyKindMakesTheTablePartial(t *testing.T) {
	s := netEdge(t, "netpolicy-pod-network").Snapshot()
	s.Scope = snapshot.Scope{Refusals: []snapshot.Refusal{{Resource: "networkpolicies.networking.k8s.io", Verb: "list", Role: "a role"}}}
	if st := netTable(t, "netPolicies").State(s); st.Kind != tables.StatePartial || !strings.Contains(st.Message, "networkpolicies.networking.k8s.io") {
		t.Errorf("%+v", st)
	}
}

func TestTheNetPoliciesGoldenFilesAreWhatTheTableMakesOnEveryBundle(t *testing.T) {
	lab, err := fixtures.ReadFile("../../fixtures/lab-2026-11-21.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	demoBundle, err := fixtures.ReadFile("../../fixtures/demo/demo.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]*snapshot.Snapshot{"demo": demoBundle.Snapshot(), "lab": lab.Snapshot()}
	for _, e := range []string{"netpolicy-pod-network", "netpolicy-primary-udn", "netpolicy-secondary-off", "netpolicy-secondary-on"} {
		cases["edge-"+e] = netEdge(t, e).Snapshot()
	}
	for name, s := range cases {
		path := "testdata/golden/netPolicies-" + name + ".json"
		got := netGolden(t, "netPolicies", s)
		if os.Getenv("UPDATE_GOLDEN") != "" {
			if err := os.WriteFile(path, got, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		wantFile, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("%s: %v (run UPDATE_GOLDEN=1 go test ./internal/tables, and review the file)", path, err)
			continue
		}
		if string(got) != string(wantFile) {
			t.Errorf("%s differs; if the change is intended run UPDATE_GOLDEN=1 go test ./internal/tables and review the diff", path)
		}
	}
}
