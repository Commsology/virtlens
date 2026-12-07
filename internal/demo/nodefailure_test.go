package demo_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/health"
	"github.com/neil1taylor/virtlens/internal/nodefailure"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// The demo cluster is configured to recover from a node failure in part: one check acts on the workers of
// two zones, a second is disabled because the template it names is missing, one worker no check selects,
// the fence agents operator failed to install, a VM is Manual, and a VM keeps its data on the node.
// Each is a state a real cluster can be in. The wording of an operator's message is the demo's own.
func TestTheDemoClusterIsPartlyConfiguredForNodeFailure(t *testing.T) {
	a := nodefailure.Assess(demo.Snapshot())
	want := map[string]nodefailure.Coverage{
		"node-1": nodefailure.Covered, "node-2": nodefailure.Covered, "node-4": nodefailure.Covered, "node-5": nodefailure.Covered,
		"node-3": nodefailure.NotCovered, "node-6": nodefailure.NotCovered,
	}
	for _, w := range a.Workers {
		if w.Coverage != want[w.Name] {
			t.Errorf("%s: %s (%s), want %s", w.Name, w.Coverage, w.Reason, want[w.Name])
		}
		if len(w.VMs) == 0 {
			t.Errorf("%s runs no VM in the demo", w.Name)
		}
	}
	var states []string
	for _, c := range a.Checks {
		states = append(states, c.Kind+" "+c.Name+" "+c.State)
	}
	if len(a.Checks) != 3 {
		t.Errorf("checks: %v", states)
	}
}

func TestTheNodeFailureChecksFireOnTheDemoCluster(t *testing.T) {
	got := map[string][]health.Finding{}
	for _, f := range health.Run(demo.Snapshot()).Findings {
		got[f.CheckID+"/"+f.Variant] = append(got[f.CheckID+"/"+f.Variant], f)
	}
	for _, key := range []string{"NR001/uncovered", "NR001/disabled", "NR001/operator", "NR002/Manual", "NR003/local"} {
		if len(got[key]) == 0 {
			t.Errorf("%s never fires on the demo cluster", key)
		}
	}
	// node-3 is selected only by the check that is disabled, node-6 by none: both are named, and the
	// disabled check is named once more by its own finding.
	var uncovered []string
	for _, f := range got["NR001/uncovered"] {
		uncovered = append(uncovered, f.Object.Name)
	}
	if strings.Join(uncovered, ",") != "node-3,node-6" {
		t.Errorf("the uncovered workers named are %v, want node-3 and node-6", uncovered)
	}
	if f := got["NR002/Manual"]; len(f) == 1 && !strings.Contains(f[0].Message, "dev/build-01") {
		t.Errorf("NR002: %s", f[0].Message)
	}
	if f := got["NR003/local"]; len(f) == 1 && !strings.Contains(f[0].Message, "data/etl-01") {
		t.Errorf("NR003: %s", f[0].Message)
	}
	if f := got["NR001/operator"]; len(f) == 1 && !strings.Contains(f[0].Message, "fence-agents-remediation") {
		t.Errorf("NR001 operator: %s", f[0].Message)
	}
}

func TestTheDemoNodeFailureTableAndOperatorsShowWhatIsThere(t *testing.T) {
	rows := demoRows(t, "nodeRemediation")
	byID := map[string]map[string]tables.Cell{}
	for _, r := range rows {
		byID[r.ID] = r.Cells
	}
	for _, id := range []string{"NodeHealthCheck/workers-zones-1-2", "NodeHealthCheck/node-3-fence", "MachineHealthCheck/openshift-machine-api/machine-api-termination-handler", "Node/node-3", "Node/node-6"} {
		if byID[id] == nil {
			t.Errorf("no row %s in %d rows", id, len(rows))
		}
	}
	if c := byID["NodeHealthCheck/workers-zones-1-2"]; c["state"] != "Enabled" || c["workers"] != int64(4) {
		t.Errorf("the check that acts: %v", c)
	}
	if c := byID["NodeHealthCheck/node-3-fence"]; c["state"] != "Disabled" || !strings.Contains(fmt.Sprint(c["reason"]), "not found") {
		t.Errorf("the disabled check: %v", c)
	}
	ops := map[string]map[string]tables.Cell{}
	for _, r := range demoRows(t, "operators") {
		if r.Cells["kind"] == "ClusterServiceVersion" {
			ops[fmt.Sprint(r.Cells["operator"])] = r.Cells
		}
	}
	for op, status := range map[string]string{"Node Health Check": "Available", "Self Node Remediation": "Available", "Fence Agents Remediation": "Degraded", "Node Maintenance": "Available"} {
		if ops[op] == nil || ops[op]["status"] != status || ops[op]["version"] == nil {
			t.Errorf("%s: %v", op, ops[op])
		}
	}
}
