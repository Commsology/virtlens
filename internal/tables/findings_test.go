package tables_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/health"
	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func findingsTable(t *testing.T) tables.Table {
	t.Helper()
	tbl, ok := tables.Get("findings")
	if !ok {
		t.Fatal("findings is not a registered table")
	}
	return tbl
}

func brokenVM(ns, name, status string) snapshot.Object {
	return snapshot.Object{"metadata": map[string]any{"namespace": ns, "name": name}, "status": map[string]any{"printableStatus": status}}
}

func TestFindingsAreATableOfTheRegistryThatMapsToRVToolsVHealth(t *testing.T) {
	tbl := findingsTable(t)
	if tbl.RVSheet != "vHealth" {
		t.Errorf("RVSheet = %q", tbl.RVSheet)
	}
	for _, key := range []string{"severity", "check", "kind", "namespace", "object", "message", "impact", "fix", "related", "docUrl"} {
		if _, ok := tbl.Column(key); !ok {
			t.Errorf("no column %s", key)
		}
	}
	for _, key := range []string{"severity", "kind", "namespace"} {
		if c, _ := tbl.Column(key); c.Filter != tables.FilterEnum {
			t.Errorf("%s is not an enum filter", key)
		}
	}
	if c, _ := tbl.Column("object"); c.Type != tables.TypeLink || c.LinkKindColumn != "objectKind" {
		t.Errorf("object column: %+v", c)
	}
	if c, _ := tbl.Column("docUrl"); c.Type != tables.TypeURL {
		t.Errorf("docUrl column: %+v", c)
	}
}

func TestEachFindingIsARowWithItsSeverityObjectAndLink(t *testing.T) {
	s := &snapshot.Snapshot{Objects: map[string][]snapshot.Object{snapshot.ResVMs: {brokenVM("prod", "web", "ErrImagePull")}, snapshot.ResVMIs: nil}}
	rows := findingsTable(t).Rows(s)
	var row *tables.Row
	for i, r := range rows {
		if r.Cells["check"] == "VM001" {
			row = &rows[i]
		}
	}
	if row == nil {
		t.Fatalf("no VM001 row in %+v", rows)
	}
	want := map[string]string{"severity": "error", "kind": "vm", "namespace": "prod", "object": "web"}
	for k, v := range want {
		if row.Cells[k] != v {
			t.Errorf("%s = %v, want %s", k, row.Cells[k], v)
		}
	}
	if row.ID != "VM001/prod/web" {
		t.Errorf("row id %q", row.ID)
	}
	if u, _ := row.Cells["docUrl"].(string); !strings.HasPrefix(u, "https://kubevirt.io/") {
		t.Errorf("docUrl %v", row.Cells["docUrl"])
	}
}

func TestAFleetLineHasNoObjectAndListsItsVMsInRelated(t *testing.T) {
	win := func(name string) snapshot.Object {
		o := brokenVM("prod", name, "Running")
		o["spec"] = map[string]any{"template": map[string]any{"metadata": map[string]any{"annotations": map[string]any{"vm.kubevirt.io/os": "windows2k22"}}, "spec": map[string]any{"domain": map[string]any{}}}}
		return o
	}
	s := &snapshot.Snapshot{Objects: map[string][]snapshot.Object{snapshot.ResVMs: {win("w1"), win("w2")}}}
	for _, r := range findingsTable(t).Rows(s) {
		if r.Cells["check"] != "VM011" {
			continue
		}
		if r.Cells["object"] != nil || r.Cells["namespace"] != nil {
			t.Errorf("a fleet line has an object: %+v", r.Cells)
		}
		if got, _ := r.Cells["related"].(string); got != "prod/w1, prod/w2" {
			t.Errorf("related = %q", got)
		}
		return
	}
	t.Fatal("no VM011 row")
}

func TestNothingToReportIsNoRowsAndNoNote_ButWhatCouldNotBeCheckedIsSaid(t *testing.T) {
	tbl := findingsTable(t)
	// Everything the checks read was read: the platform and alert figures (read only with the cluster-wide right) and every namespace.
	read := &snapshot.Snapshot{TakenAt: time.Now(), Scope: snapshot.Scope{FullRead: true}, Objects: map[string][]snapshot.Object{snapshot.ResMonitoringConfig: {persistentMonitoring}}, Metrics: metrics.FromRecorded(map[string]json.RawMessage{
		"m18-hco-health": fakeprom.Vector([]string{"0"}), metrics.AlertsID: json.RawMessage(`[]`), "m22-apiserver-client-cert": fakeprom.Vector([]string{"2592000"})}, time.Now())}
	if st := tbl.State(read); st.Kind != tables.StateOK || st.Message != health.StandingCT001Notice { // CT001 always says which certificates it never reads
		t.Errorf("a snapshot with nothing to say gave %+v", st)
	}
	if st := tbl.State(&snapshot.Snapshot{TakenAt: time.Now()}); !strings.Contains(st.Message, "no metrics were read") {
		t.Errorf("a snapshot with no metrics said %q: an empty table must not read as healthy", st.Message)
	}
	refused := &snapshot.Snapshot{Scope: snapshot.Scope{Refusals: []snapshot.Refusal{{Resource: snapshot.ResVMIs, Verb: "list"}}}}
	st := tbl.State(refused)
	if st.Kind != tables.StateOK || !strings.Contains(st.Message, "Not checked") || !strings.Contains(st.Message, snapshot.ResVMIs) {
		t.Errorf("state %+v: it must say which checks did not run and why", st)
	}
}
