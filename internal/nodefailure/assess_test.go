package nodefailure_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/nodefailure"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

type M = map[string]any
type L = []any

// A cluster of three workers (a, b with pool=blue; c with pool=red) and one control-plane node, with a
// VM running on each of a, b and c and none on the control-plane node. Each test changes it.
type cluster struct {
	nodes   []snapshot.Object
	nhc     []snapshot.Object
	mhc     []snapshot.Object
	vms     []snapshot.Object
	vmis    []snapshot.Object
	missing []string
	unread  []string
	scope   snapshot.Scope
}

func node(name string, labels M) snapshot.Object {
	return snapshot.Object{"metadata": M{"name": name, "labels": labels}}
}

func vmOn(name, nodeName string) (snapshot.Object, snapshot.Object) {
	return snapshot.Object{"metadata": M{"namespace": "prod", "name": name}},
		snapshot.Object{"metadata": M{"namespace": "prod", "name": name}, "status": M{"phase": "Running", "nodeName": nodeName}}
}

func base() *cluster {
	c := &cluster{nodes: []snapshot.Object{
		node("a", M{"node-role.kubernetes.io/worker": "", "pool": "blue"}),
		node("b", M{"node-role.kubernetes.io/worker": "", "pool": "blue"}),
		node("c", M{"node-role.kubernetes.io/worker": "", "pool": "red"}),
		node("cp", M{"node-role.kubernetes.io/control-plane": "", "node-role.kubernetes.io/master": ""}),
	}}
	for _, p := range [][2]string{{"vm-a", "a"}, {"vm-b", "b"}, {"vm-c", "c"}} {
		vm, vmi := vmOn(p[0], p[1])
		c.vms, c.vmis = append(c.vms, vm), append(c.vmis, vmi)
	}
	return c
}

func (c *cluster) snap() *snapshot.Snapshot {
	return &snapshot.Snapshot{Missing: c.missing, Unread: c.unread, Scope: c.scope, Objects: map[string][]snapshot.Object{
		snapshot.ResNodes: c.nodes, snapshot.ResVMs: c.vms, snapshot.ResVMIs: c.vmis,
		snapshot.ResNodeHealthChecks: c.nhc, snapshot.ResMachineHealthChecks: c.mhc,
	}}
}

func nhc(name, phase string, selector M) snapshot.Object {
	o := snapshot.Object{"metadata": M{"name": name}, "spec": M{"selector": selector,
		"remediationTemplate": M{"kind": "SelfNodeRemediationTemplate", "name": "snr", "namespace": "openshift-workload-availability"}}, "status": M{}}
	if phase != "" {
		o["status"].(M)["phase"] = phase
	}
	return o
}

func workerByName(t *testing.T, a nodefailure.Assessment, name string) nodefailure.Worker {
	t.Helper()
	for _, w := range a.Workers {
		if w.Name == name {
			return w
		}
	}
	t.Fatalf("no worker %s in %+v", name, a.Workers)
	return nodefailure.Worker{}
}

func TestOnlyWorkersAreAssessedAndEachNamesTheVMsRunningOnIt(t *testing.T) {
	a := nodefailure.Assess(base().snap())
	if len(a.Workers) != 3 {
		t.Fatalf("workers: %+v", a.Workers)
	}
	for _, w := range a.Workers {
		if w.Name == "cp" {
			t.Errorf("the control-plane node is assessed as a worker")
		}
	}
	w := workerByName(t, a, "a")
	if len(w.VMs) != 1 || w.VMs[0].Name != "vm-a" || w.VMs[0].Namespace != "prod" {
		t.Errorf("VMs of a: %+v", w.VMs)
	}
}

func TestANodeWithNoRoleLabelIsAWorkerLikeCheckPL004TreatsIt(t *testing.T) {
	c := base()
	c.nodes = append(c.nodes, node("plain", nil))
	if len(nodefailure.Assess(c.snap()).Workers) != 4 {
		t.Errorf("a node with no role label is not counted as a worker")
	}
}

func TestAWorkerThatANodeHealthCheckSelectsIsCoveredByItAndOneItDoesNotSelectIsNot(t *testing.T) {
	c := base()
	c.nhc = []snapshot.Object{nhc("blue-nhc", "Enabled", M{"matchLabels": M{"pool": "blue"}})}
	c.missing = []string{snapshot.ResMachineHealthChecks}
	a := nodefailure.Assess(c.snap())
	for _, n := range []string{"a", "b"} {
		if w := workerByName(t, a, n); w.Coverage != nodefailure.Covered || len(w.By) != 1 || w.By[0] != "blue-nhc" {
			t.Errorf("%s: %+v", n, w)
		}
	}
	w := workerByName(t, a, "c")
	if w.Coverage != nodefailure.NotCovered || !strings.Contains(w.Reason, "no NodeHealthCheck selects it") {
		t.Errorf("c: %+v", w)
	}
	if len(w.VMs) != 1 {
		t.Errorf("the VMs on the worker that is not covered are not named: %+v", w)
	}
}

func TestAnEmptySelectorSelectsEveryNodeAsTheOperatorsOwnTypeSaysForOldObjects(t *testing.T) {
	c := base()
	c.nhc = []snapshot.Object{nhc("all", "Enabled", M{})}
	c.missing = []string{snapshot.ResMachineHealthChecks}
	for _, w := range nodefailure.Assess(c.snap()).Workers {
		if w.Coverage != nodefailure.Covered {
			t.Errorf("%s: %+v", w.Name, w)
		}
	}
}

func TestSelectorExpressionsAreEvaluatedAgainstTheNodesLabels(t *testing.T) {
	for _, tc := range []struct {
		name string
		sel  M
		want map[string]bool // worker -> selected
	}{
		{"In", M{"matchExpressions": L{M{"key": "pool", "operator": "In", "values": L{"red", "green"}}}}, map[string]bool{"a": false, "b": false, "c": true}},
		{"NotIn", M{"matchExpressions": L{M{"key": "pool", "operator": "NotIn", "values": L{"red"}}}}, map[string]bool{"a": true, "b": true, "c": false}},
		{"Exists", M{"matchExpressions": L{M{"key": "node-role.kubernetes.io/worker", "operator": "Exists"}}}, map[string]bool{"a": true, "b": true, "c": true}},
		{"DoesNotExist", M{"matchExpressions": L{M{"key": "pool", "operator": "DoesNotExist"}}}, map[string]bool{"a": false, "b": false, "c": false}},
		{"labels and expressions are both needed", M{"matchLabels": M{"pool": "blue"}, "matchExpressions": L{M{"key": "node-role.kubernetes.io/worker", "operator": "Exists"}}}, map[string]bool{"a": true, "b": true, "c": false}},
		{"NotIn selects a node without the label", M{"matchExpressions": L{M{"key": "zone", "operator": "NotIn", "values": L{"x"}}}}, map[string]bool{"a": true, "b": true, "c": true}},
	} {
		c := base()
		c.nhc = []snapshot.Object{nhc("n", "Enabled", tc.sel)}
		c.missing = []string{snapshot.ResMachineHealthChecks}
		a := nodefailure.Assess(c.snap())
		for n, want := range tc.want {
			if got := workerByName(t, a, n).Coverage == nodefailure.Covered; got != want {
				t.Errorf("%s: worker %s covered = %v, want %v", tc.name, n, got, want)
			}
		}
	}
}

func TestASelectorWithAnOperatorVirtLensDoesNotKnowCoversNothingAndIsNotKnown(t *testing.T) {
	c := base()
	c.nhc = []snapshot.Object{nhc("odd", "Enabled", M{"matchExpressions": L{M{"key": "pool", "operator": "Gt", "values": L{"1"}}}})}
	c.missing = []string{snapshot.ResMachineHealthChecks}
	w := workerByName(t, nodefailure.Assess(c.snap()), "a")
	if w.Coverage != nodefailure.NotKnown || !strings.Contains(w.Reason, "Gt") {
		t.Errorf("a: %+v", w)
	}
}

func TestACheckThatIsDisabledOrPausedDoesNotCoverWhatItSelectsAndTheReasonIsSaid(t *testing.T) {
	for _, phase := range []string{"Disabled", "Paused"} {
		c := base()
		o := nhc("n", phase, M{})
		o["status"].(M)["reason"] = "RemediationTemplate not found"
		c.nhc = []snapshot.Object{o}
		c.missing = []string{snapshot.ResMachineHealthChecks}
		w := workerByName(t, nodefailure.Assess(c.snap()), "a")
		if w.Coverage != nodefailure.NotCovered || !strings.Contains(w.Reason, "n is "+strings.ToLower(phase)) || !strings.Contains(w.Reason, "RemediationTemplate not found") {
			t.Errorf("%s: %+v", phase, w)
		}
	}
}

func TestACheckThatReportsNoPhaseIsNotKnownToCoverAndRemediatingStillCovers(t *testing.T) {
	c := base()
	c.nhc = []snapshot.Object{nhc("n", "", M{})}
	c.missing = []string{snapshot.ResMachineHealthChecks}
	if w := workerByName(t, nodefailure.Assess(c.snap()), "a"); w.Coverage != nodefailure.NotKnown || !strings.Contains(w.Reason, "reports no phase") {
		t.Errorf("no phase: %+v", w)
	}
	c.nhc = []snapshot.Object{nhc("n", "Remediating", M{})}
	if w := workerByName(t, nodefailure.Assess(c.snap()), "a"); w.Coverage != nodefailure.Covered {
		t.Errorf("remediating: %+v", w)
	}
}

func TestACoveredWorkerStaysCoveredWhateverElseIsNotKnown(t *testing.T) {
	c := base()
	c.nhc = []snapshot.Object{nhc("n", "Enabled", M{})}
	c.mhc = []snapshot.Object{{"metadata": M{"name": "m", "namespace": "openshift-machine-api"}}}
	c.scope.Refusals = []snapshot.Refusal{{Resource: snapshot.ResMachineHealthChecks, Verb: "list"}}
	if w := workerByName(t, nodefailure.Assess(c.snap()), "a"); w.Coverage != nodefailure.Covered {
		t.Errorf("%+v", w)
	}
}

// Not served is a fact about the cluster: nothing the check reads selects the worker. It does not say that
// nothing else remediates, and the reason does not say so either.
func TestWhenNeitherKindIsServedNoWorkerIsCoveredAndTheReasonSaysWhatWasLookedFor(t *testing.T) {
	c := base()
	c.nhc = nil
	c.missing = []string{snapshot.ResNodeHealthChecks, snapshot.ResMachineHealthChecks}
	a := nodefailure.Assess(c.snap())
	w := workerByName(t, a, "a")
	if w.Coverage != nodefailure.NotCovered {
		t.Fatalf("%+v", w)
	}
	for _, want := range []string{"NodeHealthCheck", "MachineHealthCheck", "not served"} {
		if !strings.Contains(w.Reason, want) {
			t.Errorf("the reason %q does not say %q", w.Reason, want)
		}
	}
	for _, bad := range []string{"no remediation", "nothing remediates"} {
		if strings.Contains(strings.ToLower(w.Reason), bad) {
			t.Errorf("the reason claims %q: %s", bad, w.Reason)
		}
	}
	if a.NodeHealthChecks != nodefailure.NotServed || a.MachineHealthChecks != nodefailure.NotServed {
		t.Errorf("source states %v %v", a.NodeHealthChecks, a.MachineHealthChecks)
	}
}

func TestAMachineHealthCheckMakesAWorkerNoOneSelectsNotKnownBecauseMachinesAreNotRead(t *testing.T) {
	c := base()
	c.nhc = []snapshot.Object{nhc("blue-nhc", "Enabled", M{"matchLabels": M{"pool": "blue"}})}
	c.mhc = []snapshot.Object{{"metadata": M{"name": "m", "namespace": "openshift-machine-api"}, "spec": M{"selector": M{}}}}
	a := nodefailure.Assess(c.snap())
	w := workerByName(t, a, "c")
	if w.Coverage != nodefailure.NotKnown || !strings.Contains(w.Reason, "MachineHealthCheck") || !strings.Contains(w.Reason, "Machines") {
		t.Errorf("c: %+v", w)
	}
	if workerByName(t, a, "a").Coverage != nodefailure.Covered {
		t.Errorf("a worker a NodeHealthCheck selects is not covered")
	}
}

func TestKindsThatCouldNotBeReadMakeAWorkerNoCheckSelectsNotKnownNeverNotCovered(t *testing.T) {
	for _, tc := range []struct {
		name  string
		edit  func(c *cluster)
		state nodefailure.Source
		word  string
	}{
		{"node health checks refused", func(c *cluster) {
			c.missing = []string{snapshot.ResMachineHealthChecks}
			c.scope.Refusals = []snapshot.Refusal{{Resource: snapshot.ResNodeHealthChecks, Verb: "list"}}
		}, nodefailure.Refused, "rights do not allow"},
		{"node health checks not read by the bundle", func(c *cluster) {
			c.missing = []string{snapshot.ResMachineHealthChecks}
			c.unread = []string{snapshot.ResNodeHealthChecks}
		}, nodefailure.Unread, "captured before"},
		{"machine health checks refused", func(c *cluster) {
			c.missing = []string{snapshot.ResNodeHealthChecks}
			c.scope.Refusals = []snapshot.Refusal{{Resource: snapshot.ResMachineHealthChecks, Verb: "list"}}
		}, nodefailure.Refused, "rights do not allow"},
		{"machine health checks not read by the bundle", func(c *cluster) {
			c.missing = []string{snapshot.ResNodeHealthChecks}
			c.unread = []string{snapshot.ResMachineHealthChecks}
		}, nodefailure.Unread, "captured before"},
	} {
		c := base()
		tc.edit(c)
		a := nodefailure.Assess(c.snap())
		w := workerByName(t, a, "a")
		if w.Coverage != nodefailure.NotKnown || !strings.Contains(w.Reason, tc.word) {
			t.Errorf("%s: %+v", tc.name, w)
		}
		if a.NodeHealthChecks != tc.state && a.MachineHealthChecks != tc.state {
			t.Errorf("%s: states %v %v", tc.name, a.NodeHealthChecks, a.MachineHealthChecks)
		}
	}
}

func TestACheckRowSaysWhatItSelectsWhenItActsAndWhatItDoes(t *testing.T) {
	c := base()
	o := nhc("blue-nhc", "Remediating", M{"matchLabels": M{"pool": "blue"}})
	o["spec"].(M)["minHealthy"] = "51%"
	o["spec"].(M)["unhealthyConditions"] = L{M{"type": "Ready", "status": "False", "duration": "300s"}, M{"type": "Ready", "status": "Unknown", "duration": "60s"}}
	o["status"].(M)["observedNodes"] = int64(2)
	o["status"].(M)["healthyNodes"] = int64(1)
	o["status"].(M)["unhealthyNodes"] = L{M{"name": "a", "remediations": L{M{"resource": M{"kind": "SelfNodeRemediation"}}}}}
	c.nhc = []snapshot.Object{o}
	c.missing = []string{snapshot.ResMachineHealthChecks}
	a := nodefailure.Assess(c.snap())
	if len(a.Checks) != 1 {
		t.Fatalf("%+v", a.Checks)
	}
	ch := a.Checks[0]
	if ch.Kind != "NodeHealthCheck" || ch.Name != "blue-nhc" || ch.State != "Remediating" {
		t.Errorf("%+v", ch)
	}
	if strings.Join(ch.Workers, ",") != "a,b" || ch.VMs != 2 {
		t.Errorf("selected workers %v, VMs %d", ch.Workers, ch.VMs)
	}
	if ch.Selector != "pool=blue" {
		t.Errorf("selector %q", ch.Selector)
	}
	if ch.Unhealthy != "Ready=False for 300s; Ready=Unknown for 60s" {
		t.Errorf("unhealthy %q", ch.Unhealthy)
	}
	if ch.Threshold != "min healthy 51%" || ch.Remediator != "SelfNodeRemediationTemplate" {
		t.Errorf("threshold %q remediator %q", ch.Threshold, ch.Remediator)
	}
	if ch.Observed == nil || *ch.Observed != 2 || ch.Healthy == nil || *ch.Healthy != 1 || ch.Remediating != 1 {
		t.Errorf("counts: %+v", ch)
	}
}

func TestAnEscalatingCheckNamesItsRemediatorsInOrderAndAMaxUnhealthyIsSaidAsSuch(t *testing.T) {
	c := base()
	o := nhc("n", "Enabled", M{})
	delete(o["spec"].(M), "remediationTemplate")
	o["spec"].(M)["maxUnhealthy"] = int64(1)
	o["spec"].(M)["escalatingRemediations"] = L{
		M{"order": int64(2), "remediationTemplate": M{"kind": "FenceAgentsRemediationTemplate"}},
		M{"order": int64(1), "remediationTemplate": M{"kind": "SelfNodeRemediationTemplate"}},
	}
	c.nhc = []snapshot.Object{o}
	c.missing = []string{snapshot.ResMachineHealthChecks}
	ch := nodefailure.Assess(c.snap()).Checks[0]
	if ch.Remediator != "SelfNodeRemediationTemplate, then FenceAgentsRemediationTemplate" || ch.Threshold != "max unhealthy 1" {
		t.Errorf("%q %q", ch.Remediator, ch.Threshold)
	}
}

func TestAMachineHealthCheckIsListedAndSaysItsWorkersAreNotKnown(t *testing.T) {
	c := base()
	c.missing = []string{snapshot.ResNodeHealthChecks}
	c.mhc = []snapshot.Object{{"metadata": M{"name": "m", "namespace": "openshift-machine-api"}, "spec": M{
		"selector": M{"matchLabels": M{"machine.openshift.io/cluster-api-machine-role": "worker"}}, "maxUnhealthy": "40%",
		"unhealthyConditions": L{M{"type": "Ready", "status": "Unknown", "timeout": "300s"}}}}}
	ch := nodefailure.Assess(c.snap()).Checks[0]
	if ch.Kind != "MachineHealthCheck" || ch.Namespace != "openshift-machine-api" || ch.Workers != nil || ch.State != "" {
		t.Errorf("%+v", ch)
	}
	if ch.Unhealthy != "Ready=Unknown for 300s" || ch.Threshold != "max unhealthy 40%" {
		t.Errorf("%+v", ch)
	}
}

func TestAVMWithNoRunningInstanceIsNotCountedOnAWorker(t *testing.T) {
	c := base()
	c.vmis = c.vmis[:2] // vm-c has no instance
	w := workerByName(t, nodefailure.Assess(c.snap()), "c")
	if len(w.VMs) != 0 {
		t.Errorf("%+v", w.VMs)
	}
}

// A node that does not carry the label a check asks for is not selected: only a worker with the label and
// the value is.
func TestAWorkerWithoutTheLabelACheckAsksForIsNotSelected(t *testing.T) {
	c := base()
	c.nodes = append(c.nodes, node("d", M{"node-role.kubernetes.io/worker": ""}))
	c.nhc = []snapshot.Object{nhc("blue-nhc", "Enabled", M{"matchLabels": M{"pool": "blue"}})}
	c.missing = []string{snapshot.ResMachineHealthChecks}
	w := workerByName(t, nodefailure.Assess(c.snap()), "d")
	if w.Coverage != nodefailure.NotCovered {
		t.Errorf("d has no pool label: %+v", w)
	}
}
