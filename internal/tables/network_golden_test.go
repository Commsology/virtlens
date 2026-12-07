package tables_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// netGolden is a whole table, rows and state, for one snapshot.
func netGolden(t *testing.T, id string, s *snapshot.Snapshot) []byte {
	t.Helper()
	tbl := netTable(t, id)
	st := tbl.State(s)
	out := struct {
		State, Message string
		Rows           []tables.Row
	}{st.Kind, st.Message, tbl.Rows(s)}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestTheNetworkTablesMatchTheirGoldenFilesOnEveryBundle(t *testing.T) {
	lab, err := fixtures.ReadFile("../../fixtures/lab-2026-11-21.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	demoBundle, err := fixtures.ReadFile("../../fixtures/demo/demo.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	type tc struct {
		table, name string
		s           *snapshot.Snapshot
	}
	var cases []tc
	for _, id := range []string{"nics", "networks", "nodeNetwork"} {
		cases = append(cases, tc{id, "demo", demoBundle.Snapshot()}, tc{id, "lab", lab.Snapshot()})
	}
	for table, edges := range map[string][]string{
		"nics":        {"secondary-network-only", "nic-states", "network-kinds"},
		"networks":    {"network-kinds"},
		"nodeNetwork": {"node-network-states"},
	} {
		for _, e := range edges {
			cases = append(cases, tc{table, "edge-" + e, netEdge(t, e).Snapshot()})
		}
	}
	for _, c := range cases {
		path := filepath.Join("testdata", "golden", c.table+"-"+c.name+".json")
		got := netGolden(t, c.table, c.s)
		if os.Getenv("UPDATE_GOLDEN") != "" {
			if err := os.WriteFile(path, got, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("%s: %v (run UPDATE_GOLDEN=1 go test ./internal/tables, and review the file)", path, err)
			continue
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s differs from %s; if the change is intended run UPDATE_GOLDEN=1 go test ./internal/tables and review the diff", c.table, path)
		}
	}
}

// The lab bundle holds the cluster's one network attachment definition (the
// platform's default OVN-Kubernetes one, in openshift-ovn-kubernetes), two
// node network configuration policies (an OVS bridge and a localnet bridge
// mapping) enacted on all three nodes, and no user-defined networks. Hand
// count from the raw objects: 44 VMs with one interface each, all on the pod
// network; 1 network; 2 policies x 3 nodes = 6 enactments.
func TestTheLabBundleHoldsOneNADTwoPoliciesOnThreeNodesAndNoUserDefinedNetworks(t *testing.T) {
	lab, err := fixtures.ReadFile("../../fixtures/lab-2026-11-21.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	s := lab.Snapshot()
	nics := cellsOf(t, "nics", s)
	if len(nics) != 44 {
		t.Errorf("%d interface rows for 44 VMs with one interface each", len(nics))
	}
	for id, c := range nics {
		if c["network"] != "Pod network" || c["binding"] != "masquerade" || c["primary"] != "Yes" || c["nad"] != nil {
			t.Errorf("%s: network %v binding %v primary %v nad %v, every lab VM is on the pod network, masquerade", id, c["network"], c["binding"], c["primary"], c["nad"])
		}
	}
	nets := cellsOf(t, "networks", s)
	if len(nets) != 1 {
		t.Fatalf("networks has %d rows, want the one default NAD", len(nets))
	}
	for id, c := range nets {
		if c["kind"] != "NAD" || c["name"] != "default" || c["plugin"] != "ovn-k8s-cni-overlay" || c["vmCount"] != int64(0) || id != "NAD/openshift-ovn-kubernetes/default" {
			t.Errorf("%s: %v", id, c)
		}
	}
	enacted := cellsOf(t, "nodeNetwork", s)
	if len(enacted) != 6 {
		t.Fatalf("nodeNetwork has %d rows, want 2 policies on 3 nodes", len(enacted))
	}
	perNode := map[string]int{}
	for id, c := range enacted {
		perNode[c["node"].(string)]++
		if c["status"] != "Available" || c["reason"] != "SuccessfullyConfigured" {
			t.Errorf("%s: status %v reason %v", id, c["status"], c["reason"])
		}
	}
	if len(perNode) != 3 {
		t.Errorf("enactments per node %v, want 2 on each of 3 nodes", perNode)
	}
	for n, k := range perNode {
		if k != 2 {
			t.Errorf("node %s has %d enactments, want 2", n, k)
		}
	}
}

func cellsOf(t *testing.T, id string, s *snapshot.Snapshot) map[string]map[string]tables.Cell {
	t.Helper()
	out := map[string]map[string]tables.Cell{}
	for _, r := range netTable(t, id).Rows(s) {
		out[r.ID] = r.Cells
	}
	return out
}

func TestTheNICStatesEdgeBundleMatchesTheHandCalculation(t *testing.T) {
	s := netEdge(t, "nic-states").Snapshot()
	nics := cellsOf(t, "nics", s)
	for id, want := range map[string]map[string]tables.Cell{
		// Dual stack: the link-local fe80::5 is skipped, both routable addresses shown.
		"nic/ds-01/default": {"ipv4": "10.0.2.5", "ipv6": "fd10:0:2::5", "queueCount": int64(4), "interfaceName": "enp1s0", "binding": "masquerade", "primary": "Yes"},
		// Only link-local addresses (fe80::1, 169.254.5.5): none is routable, so none is shown.
		"nic/ll-01/default": {"ipv4": nil, "ipv6": nil, "binding": "passt", "linkState": "up"},
		"nic/ll-01/second":  {"ipv4": nil, "binding": "passt", "network": "Secondary network", "nad": "net/ll-nad", "primary": "No"},
		// data is marked default, so it is the main network and mgmt is not.
		"nic/def-01/mgmt":     {"primary": "No", "ipv4": "192.0.2.10", "binding": "bridge"},
		"nic/def-01/data":     {"primary": "Yes", "ipv4": "198.51.100.20", "nad": "nic/data-nad"},
		"nic/down-01/default": {"linkState": "down", "model": "e1000e", "infoSource": "domain"},
	} {
		for k, w := range want {
			if nics[id][k] != w {
				t.Errorf("%s %s = %#v, want %#v", id, k, nics[id][k], w)
			}
		}
	}
	if got := cellsOf(t, "vms", s)["nic/def-01"]["ip"]; got != "198.51.100.20" {
		t.Errorf("def-01 primary IP %v, want the default network's", got)
	}
	if got := cellsOf(t, "vms", s)["nic/ll-01"]["ip"]; got != nil {
		t.Errorf("ll-01 primary IP %v: it has only link-local addresses", got)
	}
}

func TestTheNetworkKindsEdgeBundleMatchesTheHandCalculation(t *testing.T) {
	s := netEdge(t, "network-kinds").Snapshot()
	rows := cellsOf(t, "networks", s)
	for id, want := range map[string]tables.Cell{
		"NAD/team/vlan-205": int64(2), "UDN/team/payroll": int64(2), "NAD/team/payroll": int64(2), "CUDN/acme-localnet": int64(3),
		"NAD/infra/acme-localnet": int64(2), "NAD/team/acme-localnet": int64(1), "NAD/team/bare": int64(0), "UDN/dev/tenant": int64(0),
	} {
		if got := rows[id]["vmCount"]; got != want {
			t.Errorf("%s VMs %v, want %v", id, got, want)
		}
	}
	if got := rows["CUDN/acme-localnet"]["namespaces"]; got != "infra, team" {
		t.Errorf("CUDN namespaces %v", got)
	}
	if got := rows["UDN/dev/tenant"]["status"]; got != "Not ready" {
		t.Errorf("tenant status %v", got)
	}
	nics := cellsOf(t, "nics", s)
	if c := nics["team/v1/default"]; c["network"] != "Primary UDN" || c["nad"] != "team/payroll" || c["binding"] != "l2bridge" {
		t.Errorf("v1 default interface %v", c)
	}
	if c := nics["team/v3/vlan2"]; c["network"] != "Secondary network" || c["nad"] != "team/vlan-205" {
		t.Errorf("v3 vlan2 interface %v", c)
	}
}

func TestTheNodeNetworkStatesEdgeBundleMatchesTheHandCalculation(t *testing.T) {
	rows := cellsOf(t, "nodeNetwork", netEdge(t, "node-network-states").Snapshot())
	// policy-a x3, policy-b x3, policy-c with no enactment (1), one stale enactment, one named only: 9 rows.
	if len(rows) != 9 {
		t.Fatalf("%d rows: %v", len(rows), keys(rows))
	}
	for id, want := range map[string][2]tables.Cell{
		"node-1.policy-a": {"Available", "Available"}, "node-1.policy-b": {"Failing", "Degraded"}, "node-2.policy-b": {"Progressing", "Degraded"},
		"node-3.policy-b": {"Pending", "Degraded"}, "policy/policy-c": {"Degraded", "Degraded"}, "node-1.deleted-policy": {"Available", nil},
	} {
		if rows[id]["status"] != want[0] || rows[id]["policyStatus"] != want[1] {
			t.Errorf("%s: status %v policy status %v, want %v", id, rows[id]["status"], rows[id]["policyStatus"], want)
		}
	}
	if c := rows["node-2.policy-a-copy"]; c["policy"] != nil || c["node"] != nil || c["status"] != "Available" {
		t.Errorf("an enactment that names neither policy nor node: %v", c)
	}
}
