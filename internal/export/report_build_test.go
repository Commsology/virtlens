package export_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/export"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

var info = export.Info{User: "kube:admin", Version: "v9.9.9", At: at, ClusterFallback: "fallback"}

func report(t *testing.T, snap *snapshot.Snapshot, raw string) *export.Report {
	t.Helper()
	sel, err := export.ParseSelection(query(t, raw))
	if err != nil {
		t.Fatal(err)
	}
	return export.BuildReport(snap, info, sel)
}

func ids(rows []tables.Row) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.ID
	}
	return out
}

func section(t *testing.T, r *export.Report, id string) export.Section {
	t.Helper()
	for _, s := range r.Sections {
		if s.Table.ID == id {
			return s
		}
	}
	t.Fatalf("no section %q", id)
	return export.Section{}
}

func TestWithNoSelectionTheReportHoldsEveryTableInRegistryOrderWithTheRowsOfTheScreen(t *testing.T) {
	snap := demo.Snapshot()
	r := report(t, snap, "")
	if len(r.Sections) != len(tables.All()) {
		t.Fatalf("%d sections for %d tables", len(r.Sections), len(tables.All()))
	}
	for i, tb := range tables.All() {
		s := r.Sections[i]
		if s.Table.ID != tb.ID {
			t.Fatalf("section %d is %q, want %q", i, s.Table.ID, tb.ID)
		}
		if !slices.Equal(ids(s.Rows), ids(tb.Select(snap, tables.Query{}))) {
			t.Errorf("%s: the rows differ from the table's", tb.ID)
		}
		if s.Narrowed {
			t.Errorf("%s: narrowed with no selection", tb.ID)
		}
	}
	if len(r.VMs) != 50 {
		t.Errorf("%d VMs, want 50", len(r.VMs))
	}
	if r.Cluster.Name == "" {
		t.Error("the report does not name the cluster")
	}
}

func TestSectionsChosenAreTheOnlyOnesWrittenAndInRegistryOrder(t *testing.T) {
	r := report(t, demo.Snapshot(), "section=nics,vms")
	got := []string{r.Sections[0].Table.ID, r.Sections[1].Table.ID}
	if len(r.Sections) != 2 || got[0] != "vms" || got[1] != "nics" {
		t.Fatalf("sections %v", got)
	}
	if len(r.VMs) != 50 {
		t.Errorf("VMs are read for the inventory even when their section is not chosen: %d", len(r.VMs))
	}
}

func TestVMSelectorsNarrowTheVMsAndEveryTableThatBelongsToAVM(t *testing.T) {
	snap := demo.Snapshot()
	cases := []struct {
		name, query string
		want        func(c map[string]any) bool
	}{
		{"namespace", "namespace=prod", func(c map[string]any) bool { return c["namespace"] == "prod" }},
		{"two namespaces", "namespace=prod,dev", func(c map[string]any) bool { return c["namespace"] == "prod" || c["namespace"] == "dev" }},
		{"node", "node=node-1", func(c map[string]any) bool { return c["node"] == "node-1" }},
		{"label", "label=app=etl-01", func(c map[string]any) bool { return c["labels"] == "app=etl-01" }},
		{"label key only", "label=app", func(c map[string]any) bool { return strings.HasPrefix(fmt.Sprint(c["labels"]), "app=") }},
		{"namespace and label", "namespace=data&label=app=etl-01", func(c map[string]any) bool { return c["namespace"] == "data" && c["labels"] == "app=etl-01" }},
	}
	vt, _ := tables.Get("vms")
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var want []string
			for _, row := range vt.Select(snap, tables.Query{}) {
				if c.want(row.Cells) {
					want = append(want, row.ID)
				}
			}
			if len(want) == 0 {
				t.Fatal("the case selects nothing, so it proves nothing")
			}
			r := report(t, snap, c.query)
			if !slices.Equal(ids(r.VMs), want) {
				t.Fatalf("VMs %v, want %v", ids(r.VMs), want)
			}
			if got := ids(section(t, r, "vms").Rows); !slices.Equal(got, want) || !section(t, r, "vms").Narrowed {
				t.Errorf("the VMs section holds %v (narrowed %v)", got, section(t, r, "vms").Narrowed)
			}
			chosen := map[string]bool{}
			for _, id := range want {
				chosen[id] = true
			}
			for _, s := range r.Sections {
				_, hasVM := s.Table.Column("vm")
				_, hasNS := s.Table.Column("namespace")
				if s.Table.ID == "vms" {
					continue
				}
				if !hasVM || !hasNS {
					if s.Narrowed {
						t.Errorf("%s has no VM column but is narrowed", s.Table.ID)
					}
					continue
				}
				if !s.Narrowed {
					t.Errorf("%s belongs to a VM but is not narrowed", s.Table.ID)
				}
				for _, row := range s.Rows {
					vm, _ := row.Cells["vm"].(string)
					ns, _ := row.Cells["namespace"].(string)
					if !chosen[ns+"/"+vm] {
						t.Errorf("%s holds a row of %s/%s, which is not selected", s.Table.ID, ns, vm)
					}
				}
			}
		})
	}
}

func TestASelectionThatMatchesNoVMGivesZeroRowsNotAnError(t *testing.T) {
	r := report(t, demo.Snapshot(), "namespace=prod&node=node-6&label=app=nothing")
	if len(r.VMs) != 0 || len(section(t, r, "vms").Rows) != 0 {
		t.Fatalf("%d VMs", len(r.VMs))
	}
}

func TestTheReportSaysWhoAskedWhenAndWhatScope(t *testing.T) {
	r := report(t, demo.Snapshot(), "")
	if r.Info.User != "kube:admin" || !r.Info.At.Equal(at) || !r.TakenAt.Equal(demo.Snapshot().TakenAt) || !r.FullRead {
		t.Fatalf("%+v %v %v", r.Info, r.TakenAt, r.FullRead)
	}
	lim := demo.Snapshot()
	lim.Scope = snapshot.Scope{Namespaces: []string{"prod"}, Refusals: []snapshot.Refusal{{Resource: "nodes", Verb: "list", Role: "cluster-reader"}}}
	r = report(t, lim, "")
	if r.FullRead || !slices.Equal(r.Namespaces, []string{"prod"}) {
		t.Fatalf("limited scope not carried: %+v", r)
	}
}

func TestEverythingTheReadCouldNotSupplyIsAnIssueAndTheSectionSaysSo(t *testing.T) {
	snap := demo.Snapshot()
	classes, _ := tables.Get("storageClasses")
	snap.Missing = []string{classes.Needs}
	snap.Scope = snapshot.Scope{Namespaces: []string{"prod"}, Refusals: []snapshot.Refusal{{Resource: "nodes", Verb: "list", Role: "cluster-reader"}}}
	r := report(t, snap, "")
	s := section(t, r, "storageClasses")
	if s.State.Kind != tables.StateNotInstalled || len(s.Rows) != 0 || s.State.Message == "" {
		t.Fatalf("storage classes section: %+v with %d rows", s.State, len(s.Rows))
	}
	var where []string
	for _, is := range r.Issues {
		where = append(where, is.Where+"|"+is.Problem)
	}
	joined := strings.Join(where, "\n")
	for _, w := range []string{classes.Title + "|Not installed", "nodes|Refused"} {
		if !strings.Contains(joined, w) {
			t.Errorf("no issue %q in:\n%s", w, joined)
		}
	}
}

func TestAnIssueFreeReadHasNoIssues(t *testing.T) {
	for _, is := range report(t, demo.Snapshot(), "").Issues {
		if is.Problem == "Refused" || is.Problem == "Not installed" {
			t.Errorf("the demo reports %+v", is)
		}
	}
}
