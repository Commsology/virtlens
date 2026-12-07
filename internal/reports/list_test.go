package reports_test

import (
	"slices"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func TestTheIndexOfReportsIsEveryIdBuildAcceptsAndNoOther(t *testing.T) {
	snap := demo.Snapshot()
	var listed []string
	for _, r := range reports.Index() {
		listed = append(listed, r.ID)
		if _, ok := reports.Build(snap, r.ID, reports.Rates{}); !ok {
			t.Errorf("%s is listed but Build does not know it", r.ID)
		}
		tbl, ok := tables.Get(r.ID)
		if !ok || r.Title == "" || r.Title != tbl.Title {
			t.Errorf("%s is listed with title %q; its table's title is %q", r.ID, r.Title, tbl.Title)
		}
	}
	for _, tbl := range tables.All() {
		if _, ok := reports.Build(snap, tbl.ID, reports.Rates{}); ok && !slices.Contains(listed, tbl.ID) {
			t.Errorf("Build makes a report of %s but the list leaves it out", tbl.ID)
		}
	}
	if len(listed) < 9 {
		t.Errorf("only %d reports listed: %v", len(listed), listed)
	}
}
