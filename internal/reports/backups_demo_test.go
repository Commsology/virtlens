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
	"github.com/neil1taylor/virtlens/internal/tables"
)

// The demo shows only what a real cluster can show. OADP is installed there, so it has Velero backups
// and schedules, and its VMs fall into every group the report names except "not known".
func TestTheDemoClusterHasVeleroObjectsAndEveryCoverageGroupButNotKnown(t *testing.T) {
	s := demo.Snapshot()
	if len(s.Of(idBackups)) == 0 || len(s.Of(idSchedules)) == 0 {
		t.Fatalf("the demo has %d backups and %d schedules", len(s.Of(idBackups)), len(s.Of(idSchedules)))
	}
	tbl, ok := tables.Get("backups")
	if !ok {
		t.Fatal("no backups table is registered")
	}
	got := map[string]int{}
	for _, r := range tbl.Rows(s) {
		c, _ := r.Cells["coverage"].(string)
		got[c]++
	}
	for _, want := range []string{covBoth, covSnapshot, covBackup, covNone} {
		if got[want] == 0 {
			t.Errorf("no demo VM is %q: %v", want, got)
		}
	}
	if got[covUnknown] != 0 {
		t.Errorf("a demo VM is not known: %v", got)
	}
	vms, _ := tables.Get("vms")
	if n := len(vms.Rows(s)); n != len(tbl.Rows(s)) {
		t.Errorf("%d VMs but %d backup rows", n, len(tbl.Rows(s)))
	}
}

func TestGoldenBackupCoverageOfTheDemoAndLabBundles(t *testing.T) {
	type row struct {
		ID    string         `json:"id"`
		Cells map[string]any `json:"cells"`
	}
	out := func(name string, s *snapshot.Snapshot) {
		tbl, ok := tables.Get("backups")
		if !ok {
			t.Fatal("no backups table is registered")
		}
		var rows []row
		for _, r := range tbl.Rows(s) {
			rows = append(rows, row{r.ID, r.Cells})
		}
		rep, _ := reports.Build(s, "backups", reports.Rates{})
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
	out("backups-demo", demo.Snapshot())
	lab, err := fixtures.ReadFile(filepath.Join("..", "..", "fixtures", "lab-2026-11-21.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	out("backups-lab", lab.Snapshot())
}
