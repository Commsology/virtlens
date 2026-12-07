package manualgen_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"

	_ "github.com/neil1taylor/virtlens/internal/activity" // registers the activity table
	_ "github.com/neil1taylor/virtlens/internal/reports"  // registers the report tables
)

func TestEveryTableAndColumnSaysWhatTheManualPrints(t *testing.T) {
	for _, tb := range tables.All() {
		if strings.TrimSpace(tb.Title) == "" || strings.TrimSpace(tb.About) == "" {
			t.Errorf("table %s has no Title or About", tb.ID)
		}
		for _, c := range tb.Columns {
			for what, v := range map[string]string{"Label": c.Label, "Help": c.Help, "Source": c.Source, "Unknown": c.Unknown} {
				if strings.TrimSpace(v) == "" {
					t.Errorf("table %s, column %s has no %s", tb.ID, c.Key, what)
				}
			}
		}
	}
}

func bundles(t *testing.T) map[string]*snapshot.Snapshot {
	t.Helper()
	out := map[string]*snapshot.Snapshot{"demo": demo.Snapshot()}
	paths, err := filepath.Glob("../../fixtures/edge/*.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	paths = append(paths, "../../fixtures/lab-2026-11-21.tar.gz", "../../fixtures/demo/demo.tar.gz")
	for _, p := range paths {
		b, err := fixtures.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.Base(p)] = b.Snapshot()
	}
	return out
}

// A column whose Unknown says "Never." promises a value in every row. Every bundle the repository holds is
// read, so one row with an empty cell breaks the promise where a test can see it.
func TestAColumnThatSaysItIsNeverNotKnownHasAValueInEveryRowOfEveryBundle(t *testing.T) {
	never := map[string]map[string]bool{}
	for _, tb := range tables.All() {
		never[tb.ID] = map[string]bool{}
		for _, c := range tb.Columns {
			if strings.HasPrefix(c.Unknown, "Never.") {
				never[tb.ID][c.Key] = true
			}
		}
	}
	checked := 0
	for name, s := range bundles(t) {
		for _, tb := range tables.All() {
			for _, r := range tb.Rows(s) {
				for key := range never[tb.ID] {
					checked++
					if r.Cells[key] == nil {
						t.Errorf("%s: table %s, row %s: column %s says it is never not known and has no value", name, tb.ID, r.ID, key)
					}
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("no cell was checked: no column says Never")
	}
}
