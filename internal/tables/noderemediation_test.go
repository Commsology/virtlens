package tables_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/tables"
)

func worker(name, pool string) string {
	return `{"metadata":{"name":"` + name + `","labels":{"node-role.kubernetes.io/worker":"","pool":"` + pool + `"}}}`
}

func remediationCluster() catSnap {
	return catSnap{of: map[string][]string{
		"nodes":                       {worker("a", "blue"), worker("b", "blue"), worker("c", "red"), `{"metadata":{"name":"cp","labels":{"node-role.kubernetes.io/control-plane":""}}}`},
		"virtualmachines.kubevirt.io": {`{"metadata":{"namespace":"prod","name":"vm-a"}}`, `{"metadata":{"namespace":"prod","name":"vm-c"}}`},
		"virtualmachineinstances.kubevirt.io": {`{"metadata":{"namespace":"prod","name":"vm-a"},"status":{"phase":"Running","nodeName":"a"}}`,
			`{"metadata":{"namespace":"prod","name":"vm-c"},"status":{"phase":"Running","nodeName":"c"}}`},
		rNHC: {`{"metadata":{"name":"blue"},"spec":{"selector":{"matchLabels":{"pool":"blue"}},"minHealthy":"51%",
		  "unhealthyConditions":[{"type":"Ready","status":"Unknown","duration":"60s"}],"remediationTemplate":{"kind":"SelfNodeRemediationTemplate","name":"snr"}},
		  "status":{"phase":"Enabled","observedNodes":2,"healthyNodes":2}}`},
	}, missing: []string{rMHC}}
}

func TestTheNodeFailureTableDefinesItsColumns(t *testing.T) {
	want := []string{"kind", "name", "namespace", "state", "selector", "workers", "workerNames", "vms", "unhealthy", "threshold", "remediator", "observed", "healthy", "remediating", "reason", "console"}
	if got := catColumns(t, "nodeRemediation"); !slices.Equal(got, want) {
		t.Errorf("columns %v, want %v", got, want)
	}
	if tbl := catTable(t, "nodeRemediation"); tbl.Title != "Node failure handling" {
		t.Errorf("title %q", tbl.Title)
	}
}

func TestTheNodeFailureTableListsEachCheckAndEachWorkerNoActingCheckCovers(t *testing.T) {
	rows := remediationCluster().rows(t, "nodeRemediation")
	catWant(t, "nodeRemediation", rows, map[string]map[string]tables.Cell{
		"NodeHealthCheck/blue": {"kind": "NodeHealthCheck", "name": "blue", "namespace": nil, "state": "Enabled", "selector": "pool=blue", "workers": int64(2), "workerNames": "a, b",
			"vms": int64(1), "unhealthy": "Ready=Unknown for 60s", "threshold": "min healthy 51%", "remediator": "SelfNodeRemediationTemplate",
			"observed": int64(2), "healthy": int64(2), "remediating": int64(0), "reason": nil},
		// The worker no check covers is a row of kind Node, which the view links to the Nodes table, with the VMs it runs.
		"Node/c": {"kind": "Node", "name": "c", "state": "Not covered", "vms": int64(1), "workers": nil, "selector": nil, "reason": "no NodeHealthCheck selects it; MachineHealthCheck is not served by this cluster."},
	})
	for _, id := range []string{"Node/a", "Node/b", "Node/cp"} {
		if _, ok := rows[id]; ok {
			t.Errorf("a row for %s, which is covered or is not a worker", id)
		}
	}
}

func TestAWorkerThatIsNotKnownToBeCoveredIsARowThatSaysNotKnownAndWhy(t *testing.T) {
	c := remediationCluster()
	c.missing = nil
	c.of[rMHC] = []string{`{"metadata":{"name":"m","namespace":"openshift-machine-api"},"spec":{"selector":{},"unhealthyConditions":[{"type":"Ready","status":"Unknown","timeout":"300s"}]}}`}
	rows := c.rows(t, "nodeRemediation")
	catWant(t, "nodeRemediation", rows, map[string]map[string]tables.Cell{
		"Node/c": {"state": "Not known", "vms": int64(1)},
		"MachineHealthCheck/openshift-machine-api/m": {"kind": "MachineHealthCheck", "namespace": "openshift-machine-api", "state": nil, "workers": nil, "workerNames": nil, "unhealthy": "Ready=Unknown for 300s"},
	})
	if r, _ := rows["Node/c"]["reason"].(string); !strings.Contains(r, "Machines") {
		t.Errorf("reason %q", r)
	}
}

func TestTheVMCountsAreNotKnownWhenTheVMsCouldNotBeRead(t *testing.T) {
	c := remediationCluster()
	c.scope = refusedAll("virtualmachineinstances.kubevirt.io")
	rows := c.rows(t, "nodeRemediation")
	catWant(t, "nodeRemediation", rows, map[string]map[string]tables.Cell{
		"NodeHealthCheck/blue": {"vms": nil},
		"Node/c":               {"vms": nil},
	})
}

func TestTheNodeFailureTableIsNeverNotInstalledAndSaysWhatItCouldNotRead(t *testing.T) {
	c := remediationCluster()
	c.missing = []string{rNHC, rMHC}
	if st := c.state(t, "nodeRemediation"); st.Kind != tables.StateOK || !strings.Contains(st.Message, "NodeHealthCheck is not served") {
		t.Errorf("nothing served: %+v", st)
	}
	c = remediationCluster()
	c.scope = refusedAll(rNHC)
	if st := c.state(t, "nodeRemediation"); st.Kind != tables.StateOK || !strings.Contains(st.Message, "rights do not allow listing NodeHealthChecks") {
		t.Errorf("refused: %+v", st)
	}
	if st := remediationCluster().state(t, "nodeRemediation"); st.Message != "" {
		t.Errorf("a fully read cluster has a note: %q", st.Message)
	}
}

func TestTheStateColumnSaysThatOnlyAChecksPhaseIsReadNotItsLimitsOrStorms(t *testing.T) {
	c, ok := catTable(t, "nodeRemediation").Column("state")
	if !ok {
		t.Fatal("no state column")
	}
	for _, want := range []string{"minHealthy", "StormActive", "not modelled"} {
		if !strings.Contains(c.Help, want) {
			t.Errorf("the help of the state column does not say %q: %s", want, c.Help)
		}
	}
}
