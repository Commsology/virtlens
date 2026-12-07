package tables_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

const brVMPolicy = `{"metadata":{"name":"br-vm"},"spec":{"nodeSelector":{"node-role.kubernetes.io/worker":"","kubernetes.io/arch":"amd64"},
 "desiredState":{"interfaces":[{"name":"br-vm","type":"ovs-bridge","state":"up"},{"name":"eno1","type":"ethernet"}],
 "ovn":{"bridge-mappings":[{"localnet":"vpc-vlans","bridge":"br-vm","state":"present"}]}}},
 "status":{"conditions":[{"type":"Available","status":"True","reason":"SuccessfullyConfigured","message":"3/3 nodes successfully configured","lastTransitionTime":"2026-11-19T09:05:00Z"}]}}`

func nnce(node, policy, conds string) string {
	return `{"metadata":{"name":"` + node + `.` + policy + `","labels":{"nmstate.io/node":"` + node + `","nmstate.io/policy":"` + policy + `"}},"status":{"conditions":[` + conds + `]}}`
}

func cond(typ, status, reason, msg, at string) string {
	return `{"type":"` + typ + `","status":"` + status + `","reason":"` + reason + `","message":"` + msg + `","lastTransitionTime":"` + at + `"}`
}

func TestAnEnactmentIsARowPerPolicyAndNodeWithTheConditionThatIsTrue(t *testing.T) {
	rows := netSnap{nncps: []string{brVMPolicy}, nnces: []string{
		nnce("node-1", "br-vm", cond("Available", "True", "SuccessfullyConfigured", "ok", "2026-11-19T09:05:00Z")+","+cond("Failing", "False", "", "", "2026-11-19T09:00:00Z")),
		nnce("node-2", "br-vm", cond("Available", "False", "", "", "2026-11-19T09:01:00Z")+","+cond("Failing", "True", "FailedToConfigure", "bridge br-vm: port enp1 not found", "2026-11-19T09:06:00Z")),
		nnce("node-3", "br-vm", cond("Progressing", "True", "ConfigurationProgressing", "applying", "2026-11-19T09:07:00Z")),
		nnce("node-4", "br-vm", cond("Pending", "True", "MaxUnavailableLimitReached", "waiting", "2026-11-19T09:08:00Z")),
		nnce("node-5", "br-vm", cond("Available", "False", "", "", "2026-11-19T09:08:00Z")),
	}}.rows(t, "nodeNetwork")
	if len(rows) != 5 {
		t.Fatalf("%d rows: %v", len(rows), keys(rows))
	}
	for id, want := range map[string]map[string]tables.Cell{
		"node-1.br-vm": {"policy": "br-vm", "node": "node-1", "status": "Available", "policyStatus": "Available", "message": "ok", "reason": "SuccessfullyConfigured", "lastChange": "2026-11-19T09:05:00Z",
			"interfaces": "br-vm (ovs-bridge), eno1 (ethernet)", "bridgeMappings": "vpc-vlans: br-vm", "nodeSelector": "kubernetes.io/arch=amd64, node-role.kubernetes.io/worker"},
		"node-2.br-vm": {"node": "node-2", "status": "Failing", "message": "bridge br-vm: port enp1 not found", "reason": "FailedToConfigure", "lastChange": "2026-11-19T09:06:00Z"},
		"node-3.br-vm": {"status": "Progressing", "message": "applying"},
		"node-4.br-vm": {"status": "Pending", "message": "waiting"},
		"node-5.br-vm": {"status": nil, "message": nil, "lastChange": nil},
	} {
		got := rows[id]
		for k, w := range want {
			if got[k] != w {
				t.Errorf("%s %s = %#v, want %#v", id, k, got[k], w)
			}
		}
	}
}

func TestAFailingConditionWinsOverAnAvailableOneThatIsAlsoTrue(t *testing.T) {
	c := cond("Available", "True", "", "was fine", "2026-11-19T09:00:00Z") + "," + cond("Failing", "True", "FailedToConfigure", "now broken", "2026-11-19T09:10:00Z")
	if got := (netSnap{nncps: []string{brVMPolicy}, nnces: []string{nnce("node-1", "br-vm", c)}}).rows(t, "nodeNetwork")["node-1.br-vm"]; got["status"] != "Failing" || got["message"] != "now broken" {
		t.Errorf("%v", got)
	}
}

func TestAPolicyNoEnactmentAnswersIsARowWithNoNodeAndItsOwnStatus(t *testing.T) {
	orphan := `{"metadata":{"name":"orphan"},"spec":{"nodeSelector":{"role":"gpu"}},"status":{"conditions":[` +
		cond("Degraded", "True", "NoMatchingNode", "no node matches the selector", "2026-11-19T09:00:00Z") + `]}}`
	rows := netSnap{nncps: []string{orphan}}.rows(t, "nodeNetwork")
	c := rows["policy/orphan"]
	if c == nil || len(rows) != 1 {
		t.Fatalf("rows %v", keys(rows))
	}
	for k, w := range map[string]tables.Cell{"policy": "orphan", "node": nil, "status": "Degraded", "policyStatus": "Degraded", "message": "no node matches the selector", "reason": "NoMatchingNode", "nodeSelector": "role=gpu"} {
		if c[k] != w {
			t.Errorf("%s = %#v, want %#v", k, c[k], w)
		}
	}
}

func TestAnEnactmentWhosePolicyIsGoneIsStillARow(t *testing.T) {
	rows := netSnap{nnces: []string{nnce("node-1", "deleted", cond("Available", "True", "", "ok", "2026-11-19T09:00:00Z"))}}.rows(t, "nodeNetwork")
	c := rows["node-1.deleted"]
	if c["policy"] != "deleted" || c["node"] != "node-1" || c["status"] != "Available" || c["policyStatus"] != nil {
		t.Errorf("%v", c)
	}
}

func TestTheNodeIsReadFromTheNameWhenTheLabelIsMissing(t *testing.T) {
	e := `{"metadata":{"name":"10.243.64.9.br-vm","labels":{"nmstate.io/policy":"br-vm"}},"status":{"conditions":[` + cond("Available", "True", "", "ok", "2026-11-19T09:00:00Z") + `]}}`
	if got := (netSnap{nncps: []string{brVMPolicy}, nnces: []string{e}}).rows(t, "nodeNetwork")["10.243.64.9.br-vm"]["node"]; got != "10.243.64.9" {
		t.Errorf("node %v", got)
	}
	noLabels := `{"metadata":{"name":"mystery"}}`
	c := netSnap{nnces: []string{noLabels}}.rows(t, "nodeNetwork")["mystery"]
	if c["node"] != nil || c["policy"] != nil {
		t.Errorf("an enactment that names neither is not guessed at: %v", c)
	}
}

func TestWithoutEnactmentsThePoliciesAreRowsAndTheNodeIsNotKnown(t *testing.T) {
	rows := netSnap{nncps: []string{brVMPolicy}, missing: []string{idNNCEs}}.rows(t, "nodeNetwork")
	c := rows["policy/br-vm"]
	if c == nil || c["node"] != nil || c["status"] != "Available" {
		t.Errorf("%v", rows)
	}
}

func TestNodeNetworkReadsTwoKindsAndIsNotInstalledOnlyWithoutBoth(t *testing.T) {
	tbl := netTable(t, "nodeNetwork")
	if tbl.Title != "Node network policies" || tbl.Needs != idNNCPs {
		t.Errorf("%q needs %q", tbl.Title, tbl.Needs)
	}
	if st := tbl.State(&snapshot.Snapshot{Missing: []string{idNNCPs, idNNCEs}}); st.Kind != tables.StateNotInstalled || !allContain(st.Message, idNNCPs, idNNCEs, "not installed") {
		t.Errorf("both missing: %+v", st)
	}
	if st := tbl.State(&snapshot.Snapshot{Missing: []string{idNNCEs}}); st.Kind != tables.StateOK || !allContain(st.Message, idNNCEs, "not installed") {
		t.Errorf("enactments missing: %+v", st)
	}
	st := tbl.State(&snapshot.Snapshot{Scope: snapshot.Scope{Refusals: []snapshot.Refusal{{Resource: idNNCPs, Verb: "list"}, {Resource: idNNCEs, Verb: "list"}}}})
	if st.Kind != tables.StateRefused || !strings.Contains(st.Message, "notice") {
		t.Errorf("both refused: %+v", st)
	}
}

func TestNodeNetworkLinksTheNodeToTheNodesTable(t *testing.T) {
	c, ok := netTable(t, "nodeNetwork").Column("node")
	if !ok || c.Type != tables.TypeLink || c.LinkTable != "nodes" || c.LinkColumn != "name" {
		t.Errorf("%+v", c)
	}
	for _, k := range []string{"policy", "node", "status", "policyStatus", "message", "reason", "lastChange", "interfaces", "bridgeMappings", "nodeSelector"} {
		if _, ok := netTable(t, "nodeNetwork").Column(k); !ok {
			t.Errorf("no column %s", k)
		}
	}
}
