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

func TestGoldenDRStatusOfTheDemoAndLabBundles(t *testing.T) {
	type row struct {
		ID    string         `json:"id"`
		Cells map[string]any `json:"cells"`
	}
	out := func(name string, s *snapshot.Snapshot) {
		tbl, ok := tables.Get("drStatus")
		if !ok {
			t.Fatal("no drStatus table is registered")
		}
		var rows []row
		for _, r := range tbl.Rows(s) {
			rows = append(rows, row{r.ID, r.Cells})
		}
		rep, _ := reports.Build(s, "drStatus", reports.Rates{})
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
	out("drstatus-demo", demo.Snapshot())
	lab, err := fixtures.ReadFile(filepath.Join("..", "..", "fixtures", "lab-2026-11-21.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	out("drstatus-lab", lab.Snapshot())
}
