package tables_test

import (
	"encoding/json"
	"time"

	"github.com/neil1taylor/virtlens/internal/health"
	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func TestAnObjectOpensTheTableOfItsOwnKind(t *testing.T) {
	cases := []struct {
		kind, table string
		namespaced  bool
	}{
		{"VirtualMachine", "vms", true},
		{"Node", "nodes", false},
		{"PersistentVolumeClaim", "pvcs", true},
		{"StorageClass", "storageClasses", false},
		{"DataVolume", "dataVolumes", true},
		{"VolumeSnapshot", "snapshots", true},
		{"VirtualMachineSnapshot", "snapshots", true},
		{"VolumeSnapshotContent", "snapshotContents", false},
	}
	for _, c := range cases {
		got, ok := tables.LinkFor(c.kind)
		if !ok || got.Table != c.table || got.Namespaced != c.namespaced {
			t.Errorf("%s opens %+v (found %v), want %s namespaced=%v", c.kind, got, ok, c.table, c.namespaced)
		}
		if _, ok := tables.Get(got.Table); !ok {
			t.Errorf("%s opens %q, which is not a registered table", c.kind, got.Table)
		}
	}
	for _, kind := range []string{"Alert", "CephCluster", "HyperConverged", "KubeDescheduler", "VirtualMachines", ""} {
		if got, ok := tables.LinkFor(kind); ok {
			t.Errorf("%q opens %+v, but no table lists it: a link there would lead to the wrong rows", kind, got)
		}
	}
}

func TestTheObjectColumnOfFindingsFollowsTheKindOfObjectNotOneTable(t *testing.T) {
	tbl := findingsTable(t)
	obj, _ := tbl.Column("object")
	if obj.Type != tables.TypeLink || obj.LinkKindColumn != "objectKind" || obj.LinkTable != "" || obj.LinkColumn != "" {
		t.Errorf("object column: %+v", obj)
	}
	kind, ok := tbl.Column("objectKind")
	if !ok || kind.Default || kind.Filter != tables.FilterEnum {
		t.Errorf("objectKind column: %+v (found %v): it must exist, be hidden by default and filter as an enum", kind, ok)
	}
}

func TestANodeFindingRowSaysItsObjectIsANode(t *testing.T) {
	node := snapshot.Object{"metadata": map[string]any{"name": "worker-1"}, "status": map[string]any{"conditions": []any{map[string]any{"type": "Ready", "status": "False"}}}}
	s := &snapshot.Snapshot{Objects: map[string][]snapshot.Object{snapshot.ResNodes: {node}}}
	for _, r := range findingsTable(t).Rows(s) {
		if r.Cells["check"] == "ND001" {
			if r.Cells["objectKind"] != "Node" || r.Cells["object"] != "worker-1" {
				t.Errorf("ND001 row: %+v", r.Cells)
			}
			return
		}
	}
	t.Fatal("no ND001 row")
}

func TestANodeRowCountsItsFindingsAndAnUncheckedNodeIsNotZero(t *testing.T) {
	tbl, _ := tables.Get("nodes")
	if c, ok := tbl.Column("findings"); !ok || c.Type != tables.TypeInt || !c.Default || c.Filter != tables.FilterRange {
		t.Fatalf("findings column: %+v (found %v)", c, ok)
	}
	bad := snapshot.Object{"metadata": map[string]any{"name": "worker-1"}, "status": map[string]any{"conditions": []any{map[string]any{"type": "Ready", "status": "False"}}}}
	s := &snapshot.Snapshot{Objects: map[string][]snapshot.Object{snapshot.ResNodes: {bad}}}
	rows := tbl.Rows(s)
	if got, _ := rows[0].Cells["findings"].(int64); got < 1 {
		t.Errorf("a node that is not ready has findings cell %v", rows[0].Cells["findings"])
	}
	ok := snapshot.Object{"metadata": map[string]any{"name": "worker-2"}, "status": map[string]any{"conditions": []any{
		map[string]any{"type": "Ready", "status": "True"}, map[string]any{"type": "MemoryPressure", "status": "False"},
		map[string]any{"type": "DiskPressure", "status": "False"}, map[string]any{"type": "PIDPressure", "status": "False"}}}}
	s = &snapshot.Snapshot{Objects: map[string][]snapshot.Object{snapshot.ResNodes: {ok}}}
	if got := tbl.Rows(s)[0].Cells["findings"]; got != nil {
		t.Errorf("a node with no finding, on a snapshot where checks could not run (no metrics were read), has findings cell %v: nothing found is not the same as nothing wrong", got)
	}
}

// persistentMonitoring is the monitoring configuration as VirtLens keeps it, with a volumeClaimTemplate for Prometheus.
var persistentMonitoring = snapshot.Object{"metadata": map[string]any{"name": "cluster-monitoring-config", "namespace": "openshift-monitoring"},
	"prometheusK8s": map[string]any{"volumeClaimTemplate": true}}

func healthyNodeSnapshot() *snapshot.Snapshot {
	ok := snapshot.Object{"metadata": map[string]any{"name": "worker-2"}, "status": map[string]any{"conditions": []any{
		map[string]any{"type": "Ready", "status": "True"}, map[string]any{"type": "MemoryPressure", "status": "False"},
		map[string]any{"type": "DiskPressure", "status": "False"}, map[string]any{"type": "PIDPressure", "status": "False"}}}}
	handler := snapshot.Object{"metadata": map[string]any{"namespace": "openshift-cnv", "name": "virt-handler-x", "labels": map[string]any{"kubevirt.io": "virt-handler"}},
		"spec": map[string]any{"nodeName": "worker-2"}, "status": map[string]any{"phase": "Running", "conditions": []any{map[string]any{"type": "Ready", "status": "True"}}}}
	return &snapshot.Snapshot{TakenAt: time.Now(), Scope: snapshot.Scope{FullRead: true}, Objects: map[string][]snapshot.Object{snapshot.ResNodes: {ok}, snapshot.ResPods: {handler}, snapshot.ResMonitoringConfig: {persistentMonitoring}},
		Metrics: metrics.FromRecorded(map[string]json.RawMessage{"m18-hco-health": fakeprom.Vector([]string{"0"}), metrics.AlertsID: json.RawMessage(`[]`),
			"m20-kubelet-client-cert": fakeprom.Vector([]string{"node", "worker-2", "2592000"}), "m21-kubelet-serving-cert": fakeprom.Vector([]string{"node", "worker-2", "2592000"}),
			"m22-apiserver-client-cert": fakeprom.Vector([]string{"2592000"})}, time.Now())}
}

func TestAHealthyNodeIsZeroOnlyWhenEveryCheckCouldRun(t *testing.T) {
	s := healthyNodeSnapshot()
	if n := findingsTable(t).State(s).Message; n != health.StandingCT001Notice { // CT001 always says which certificates it never reads
		t.Fatalf("the checks still have something to say (%q), so this snapshot cannot show a zero: fix the snapshot", n)
	}
	tbl, _ := tables.Get("nodes")
	row := tbl.Rows(s)[0]
	if row.Cells["findings"] != int64(0) || row.Cells["findingsPartial"] != nil {
		t.Errorf("findings = %v, partial = %v: every check ran and found nothing about the node, which is 0", row.Cells["findings"], row.Cells["findingsPartial"])
	}
}

func TestACheckThatConcernsOtherThingsDoesNotBlankACleanNode(t *testing.T) {
	s := healthyNodeSnapshot()
	vm := snapshot.Object{"metadata": map[string]any{"namespace": "prod", "name": "mystery"}, "status": map[string]any{"printableStatus": "Stopped"}}
	s.Objects[snapshot.ResVMs] = []snapshot.Object{vm}
	res := tables.HealthOf(s)
	if len(res.Notices) == 0 {
		t.Fatal("the VM was meant to give a notice (guest OS not known); fix the snapshot")
	}
	if len(res.NodeNotices) != 0 {
		t.Fatalf("node notices %v: a VM check's notice is not about nodes", res.NodeNotices)
	}
	tbl, _ := tables.Get("nodes")
	if got := tbl.Rows(s)[0].Cells["findings"]; got != int64(0) {
		t.Errorf("findings = %v, want 0: every check that concerns nodes ran", got)
	}
}

func TestACountWithANodeCheckThatCouldNotRunIsALowerBoundAndNoneIsNotKnown(t *testing.T) {
	build := func() *snapshot.Snapshot {
		s := healthyNodeSnapshot()
		s.Metrics = nil // ND006 cannot tell without CPU ready figures
		s.Objects[snapshot.ResVMs] = []snapshot.Object{{"metadata": map[string]any{"namespace": "prod", "name": "v"}}}
		s.Objects[snapshot.ResVMIs] = []snapshot.Object{{"metadata": map[string]any{"namespace": "prod", "name": "v"}, "status": map[string]any{"phase": "Running", "nodeName": "worker-2"}}}
		// A check that selects every node and acts, so that NR001 (T50) has nothing to say about the
		// worker the VM runs on: the finding this test wants is the node check that could not run.
		s.Objects[snapshot.ResNodeHealthChecks] = []snapshot.Object{{"metadata": map[string]any{"name": "all"}, "spec": map[string]any{"selector": map[string]any{}}, "status": map[string]any{"phase": "Enabled"}}}
		return s
	}
	s := build()
	res := tables.HealthOf(s)
	if len(res.NodeNotices) == 0 {
		t.Fatal("no node check gave a notice; fix the snapshot")
	}
	tbl, _ := tables.Get("nodes")
	if got := tbl.Rows(s)[0]; got.Cells["findings"] != nil || got.Cells["findingsPartial"] != nil {
		t.Errorf("none found with a node check unable to run: findings %v, partial %v; want not known", got.Cells["findings"], got.Cells["findingsPartial"])
	}
	s = build() // a snapshot keeps its health result, so change a new one
	s.Objects[snapshot.ResNodes][0]["status"] = map[string]any{"conditions": []any{map[string]any{"type": "Ready", "status": "False"}}}
	got := tbl.Rows(s)[0]
	if n, _ := got.Cells["findings"].(int64); n < 1 || got.Cells["findingsPartial"] != "Yes" {
		t.Errorf("findings %v, partial %v: one finding with a node check unable to run is a lower bound", got.Cells["findings"], got.Cells["findingsPartial"])
	}
	if c, _ := tbl.Column("findings"); c.LowerBoundColumn != "findingsPartial" {
		t.Errorf("findings column names %q as its lower-bound column", c.LowerBoundColumn)
	}
}

func TestTheHealthChecksReadTheNodesWithoutTheFindingsAndND004StillRuns(t *testing.T) {
	tbl, _ := tables.Get("nodes")
	if tbl.HealthRows == nil {
		t.Fatal("the nodes table has no HealthRows")
	}
	for _, r := range tbl.HealthRows(healthyNodeSnapshot()) {
		if _, has := r.Cells["findings"]; has {
			t.Errorf("health rows hold a findings cell: %+v", r.Cells)
		}
	}
	s := healthyNodeSnapshot()
	s.Objects[snapshot.ResPods] = []snapshot.Object{{"metadata": map[string]any{"namespace": "other", "name": "p"}}} // no virt-handler on worker-2
	var found bool
	for _, f := range tables.HealthOf(s).Findings {
		found = found || f.CheckID == "ND004" && f.Object.Name == "worker-2"
	}
	if !found {
		t.Error("ND004 gave no finding for a node with no virt-handler: it no longer reads the nodes table")
	}
}
