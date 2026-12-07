package export_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/export"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func buildCombined(t *testing.T, parts []export.ClusterPart, left []export.NotIncluded) *excelize.File {
	t.Helper()
	var buf bytes.Buffer
	if err := export.CombinedWorkbook(&buf, parts, left, export.Info{User: "kube:admin", Version: "v9.9.9", At: at}); err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(&buf)
	if err != nil {
		t.Fatalf("the workbook does not open: %v", err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func demoNamed(name string) *snapshot.Snapshot {
	s := demo.Snapshot()
	s.ClusterName = name
	return s
}

func TestACombinedWorkbookLabelsEveryRowOfEverySheetWithItsCluster(t *testing.T) {
	f := buildCombined(t, []export.ClusterPart{{Name: "east", Snap: demoNamed("east")}, {Name: "west", Snap: demoNamed("west")}}, nil)
	single := build(t, demoNamed("east"))
	for _, tbl := range tables.All() {
		sheet := export.SheetName(tbl.ID)
		one := rows(t, single, sheet)
		both := rows(t, f, sheet)
		if len(one) == 0 {
			continue
		}
		wantRows := 2*(len(one)-1) + 1
		if len(both) != wantRows {
			t.Errorf("sheet %s: %d rows, want %d (the same rows from each of two clusters and a header)", sheet, len(both), wantRows)
			continue
		}
		head := both[0]
		ci := len(head) - 2
		if head[ci] != "Cluster" || head[ci+1] != "Cluster UID" {
			t.Errorf("sheet %s: header ends %v, want Cluster and Cluster UID", sheet, head[ci:])
		}
		counts := map[string]int{}
		for _, r := range both[1:] {
			counts[cell(r, ci)]++
		}
		if counts["east"] != len(one)-1 || counts["west"] != len(one)-1 {
			t.Errorf("sheet %s: rows by cluster = %v", sheet, counts)
		}
	}
}

func TestACombinedWorkbookSaysWhichClustersAreNotInItAndWhy(t *testing.T) {
	f := buildCombined(t,
		[]export.ClusterPart{{Name: "east", Snap: demoNamed("east")}},
		[]export.NotIncluded{{Name: "west", State: "Not signed in", Reason: "You are not signed in to this cluster."}, {Name: "lab", State: "Did not answer", Reason: "No answer within 20 seconds."}})
	sum := rows(t, f, "Summary")
	text := ""
	for _, r := range sum {
		text += strings.Join(r, "|") + "\n"
	}
	for _, want := range []string{"east", "west", "Not signed in", "lab", "Did not answer", "No answer within 20 seconds."} {
		if !strings.Contains(text, want) {
			t.Errorf("the Summary sheet does not mention %q:\n%s", want, text)
		}
	}
	// A cluster that was not read has no VM count: not zero.
	for _, r := range sum {
		if cell(r, 0) == "west" || cell(r, 0) == "lab" {
			if cell(r, 2) != "" {
				t.Errorf("cluster %s has VMs %q; one that was not read has none known", cell(r, 0), cell(r, 2))
			}
		}
	}
	issues := ""
	for _, r := range rows(t, f, "Issues") {
		issues += strings.Join(r, "|") + "\n"
	}
	for _, want := range []string{"west", "lab"} {
		if !strings.Contains(issues, want) {
			t.Errorf("the Issues sheet does not mention %q:\n%s", want, issues)
		}
	}
}

func TestACombinedWorkbookPutsTheClusterNameBeforeEachIssue(t *testing.T) {
	limited := demoNamed("east")
	limited.Scope = snapshot.Scope{FullRead: false, Namespaces: []string{"prod"}, Refusals: []snapshot.Refusal{{Resource: "nodes.", Verb: "list", Role: "Ask for the view role."}}}
	f := buildCombined(t, []export.ClusterPart{{Name: "east", Snap: limited}, {Name: "west", Snap: demoNamed("west")}}, nil)
	found := false
	for _, r := range rows(t, f, "Issues")[1:] {
		if strings.Contains(cell(r, 0), "nodes") {
			found = true
			if !strings.HasPrefix(cell(r, 0), "east: ") {
				t.Errorf("an issue of east reads %q, which does not say it is east's", cell(r, 0))
			}
		}
	}
	if !found {
		t.Error("no issue about the refused nodes")
	}
}

func TestACombinedWorkbookWithNoClusterReadIsStillAWorkbookThatSaysSo(t *testing.T) {
	f := buildCombined(t, nil, []export.NotIncluded{{Name: "east", State: "Not signed in", Reason: "You are not signed in to this cluster."}})
	if len(rows(t, f, "Summary")) < 2 {
		t.Error("the Summary sheet is empty")
	}
}
