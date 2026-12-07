package reports_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/vmaccess"
)

// The demo shows only what a real cluster can show: the KubeVirt aggregate roles, their binding by namespace and by
// cluster, a role limited to named VMs, and the broad groups every cluster has.
func TestTheDemoClusterHasRBACObjectsThatShowEveryGradeOfEveryAction(t *testing.T) {
	s := demo.Snapshot()
	for _, id := range []string{idRoles, idRBs, idCRoles, idCRBs} {
		if len(s.Of(id)) == 0 {
			t.Fatalf("the demo has no %s", id)
		}
	}
	seen := map[string]map[string]bool{}
	for _, a := range vmaccess.Actions() {
		seen[a.Key] = map[string]bool{}
	}
	for _, r := range accessTable(t).Rows(s) {
		for key := range seen {
			if g, ok := r.Cells[key].(string); ok {
				seen[key][g] = true
			}
		}
	}
	for _, a := range vmaccess.Actions() {
		for _, g := range []string{vmaccess.Yes, vmaccess.No} {
			if !seen[a.Key][g] {
				t.Errorf("no demo row grades %s %q", a.Key, g)
			}
		}
	}
	if !seen["view"][vmaccess.Named] || !seen["console"][vmaccess.Named] {
		t.Errorf("no demo row is limited to named VMs")
	}
}

func TestTheDemoAccessTableHasNoUnknownRights(t *testing.T) {
	for _, r := range accessTable(t).Rows(demo.Snapshot()) {
		if r.Cells["reason"] != nil {
			t.Errorf("%s: %v", r.ID, r.Cells["reason"])
		}
	}
}

// The golden files hold the rows, the report and the table's state for the demo, whose aggregated admin, edit and view
// roles are complete and whose rights follow KubeVirt's roles, and for the lab bundle, which was recorded before
// VirtLens read role bindings and so must say not known.
func TestGoldenAccessOfTheDemoAndLabBundles(t *testing.T) {
	type row struct {
		ID    string         `json:"id"`
		Cells map[string]any `json:"cells"`
	}
	out := func(name string, s *snapshot.Snapshot) {
		tbl := accessTable(t)
		var rows []row
		for _, r := range tbl.Rows(s) {
			rows = append(rows, row{r.ID, r.Cells})
		}
		rep, _ := reports.Build(s, "access", reports.Rates{})
		got, err := json.MarshalIndent(map[string]any{"rows": rows, "report": rep, "state": tbl.State(s)}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, '\n')
		path := filepath.Join("testdata", "golden", name+".json")
		if os.Getenv("UPDATE_GOLDEN") != "" {
			if err := os.WriteFile(path, got, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%v (run UPDATE_GOLDEN=1 go test ./internal/reports to create it)", err)
		}
		if string(want) != string(got) {
			t.Errorf("%s differs; if the change is intended run UPDATE_GOLDEN=1 go test ./internal/reports and review the diff", path)
		}
	}
	out("access-demo", demo.Snapshot())
	lab, err := fixtures.ReadFile(filepath.Join("..", "..", "fixtures", "lab-2026-11-21.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	out("access-lab", lab.Snapshot())
}
