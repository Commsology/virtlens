package reports_test

import (
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func everyBundle(t *testing.T) map[string]*snapshot.Snapshot {
	t.Helper()
	out := map[string]*snapshot.Snapshot{"demo": demo.Snapshot()}
	paths, err := filepath.Glob("../../fixtures/edge/*.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	paths = append(paths, "../../fixtures/lab-2026-11-21.tar.gz")
	for _, p := range paths {
		b, err := fixtures.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.Base(p)] = b.Snapshot()
	}
	return out
}

func TestEveryReportHasADocAndEveryCardAndListIsDocumentedBothWays(t *testing.T) {
	seenCards, seenLists := map[string]bool{}, map[string]bool{}
	for _, e := range reports.Index() {
		doc, ok := reports.DocOf(e.ID)
		if !ok || strings.TrimSpace(doc.What) == "" {
			t.Errorf("report %s has no Doc.What", e.ID)
		}
		for _, d := range append(append([]reports.ItemDoc(nil), doc.Cards...), doc.Lists...) {
			if strings.TrimSpace(d.Means) == "" || strings.TrimSpace(d.Unknown) == "" {
				t.Errorf("report %s, item %s: Means and Unknown may not be empty", e.ID, d.ID)
			}
		}
		for name, s := range everyBundle(t) {
			r, ok := reports.Build(s, e.ID, reports.Rates{})
			if !ok {
				t.Fatalf("%s: no report", e.ID)
			}
			for _, c := range r.Summary.Cards {
				seenCards[e.ID+"/"+c.ID] = true
				if !hasItem(doc.Cards, c.ID) {
					t.Errorf("%s on %s: the card %q is not in the report's Doc", e.ID, name, c.ID)
				}
			}
			for _, l := range r.Summary.Lists {
				seenLists[e.ID+"/"+l.ID] = true
				if !hasItem(doc.Lists, l.ID) {
					t.Errorf("%s on %s: the list %q is not in the report's Doc", e.ID, name, l.ID)
				}
			}
		}
		for _, d := range doc.Cards {
			if !seenCards[e.ID+"/"+d.ID] {
				t.Errorf("report %s documents the card %q, which no bundle's report holds", e.ID, d.ID)
			}
		}
		for _, d := range doc.Lists {
			if !seenLists[e.ID+"/"+d.ID] {
				t.Errorf("report %s documents the list %q, which no bundle's report holds", e.ID, d.ID)
			}
		}
	}
	if len(seenCards) == 0 {
		t.Fatal("no card was seen")
	}
}

func TestNoDocBelongsToAReportThatDoesNotExist(t *testing.T) {
	var have []string
	for _, e := range reports.Index() {
		have = append(have, e.ID)
	}
	sort.Strings(have)
	got := reports.DocIDs()
	sort.Strings(got)
	if strings.Join(have, ",") != strings.Join(got, ",") {
		t.Errorf("reports are %v but docs are for %v", have, got)
	}
}

func hasItem(items []reports.ItemDoc, id string) bool {
	for _, i := range items {
		if i.ID == id {
			return true
		}
	}
	return false
}
