package workbookdiff_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/neil1taylor/virtlens/internal/workbookdiff"
)

func sample(t testing.TB) *workbookdiff.Result {
	t.Helper()
	old := []vmRow{defaultRow("u1", "web-01"), defaultRow("u2", "db-01"), defaultRow("u3", "gone")}
	now := []vmRow{with(defaultRow("u1", "web-01"), "status", "Stopped", "vcpus", "4"), defaultRow("u2", "db-01"),
		defaultRow("u9", "=HYPERLINK(\"http://x\")"), with(defaultRow("u8", "b"), "node", "x")}
	return compare(t, []string{"name", "namespace", "status", "vcpus", "memory", "cpuUsage", "uid"}, []string{"name", "namespace", "status", "vcpus", "memory", "cpuUsage", "uid", "node"}, old, now)
}

func workbookOf(t testing.TB, r *workbookdiff.Result) *excelize.File {
	t.Helper()
	var b bytes.Buffer
	if err := workbookdiff.WriteWorkbook(&b, r); err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(&b)
	if err != nil {
		t.Fatalf("the diff workbook does not open: %v", err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func TestTheDiffWorkbookHasSummaryAddedRemovedChangedAndNotes(t *testing.T) {
	f := workbookOf(t, sample(t))
	if got := strings.Join(f.GetSheetList(), ","); got != "Summary,Added,Removed,Changed,Notes" {
		t.Fatalf("sheets: %s", got)
	}
	rows, _ := f.GetRows("Changed")
	if len(rows) != 3 { // heading and one row for each of the two columns that changed
		t.Fatalf("changed: %v", rows)
	}
	if strings.Join(rows[0], "|") != "VM|Namespace|UID|Column|Old|New" || strings.Join(rows[1], "|") != "web-01|prod|u1|Status|Running|Stopped" || strings.Join(rows[2], "|") != "web-01|prod|u1|vCPUs|2|4" {
		t.Errorf("changed: %v", rows)
	}
	removed, _ := f.GetRows("Removed")
	if len(removed) != 2 || removed[1][2] != "u3" {
		t.Errorf("removed: %v", removed)
	}
	summary, _ := f.GetRows("Summary")
	text := fmtRows(summary)
	for _, want := range []string{"Added", "Removed", "Changed", "Unchanged"} {
		if !strings.Contains(text, want) {
			t.Errorf("the summary lacks %q: %s", want, text)
		}
	}
}

func fmtRows(rows [][]string) string {
	var s []string
	for _, r := range rows {
		s = append(s, strings.Join(r, "|"))
	}
	return strings.Join(s, "\n")
}

func TestTextFromAnotherWorkbookIsNeverWrittenAsAFormula(t *testing.T) {
	f := workbookOf(t, sample(t))
	rows, _ := f.GetRows("Added")
	var found bool
	for _, r := range rows {
		if r[0] == "'=HYPERLINK(\"http://x\")" {
			found = true
		}
		for _, c := range r {
			if strings.HasPrefix(c, "=") {
				t.Errorf("a cell starts with =: %q", c)
			}
		}
	}
	if !found {
		t.Errorf("the VM name is not neutralised: %v", rows)
	}
	formulas, _ := f.GetCellFormula("Added", "A2")
	if formulas != "" {
		t.Errorf("a formula was written: %q", formulas)
	}
}

func TestTheNotesSheetNamesWhatWasNotComparedAndNotInOneWorkbook(t *testing.T) {
	f := workbookOf(t, sample(t))
	rows, _ := f.GetRows("Notes")
	text := fmtRows(rows)
	for _, want := range []string{"Not compared", "CPU used (cores)", "Not in the old workbook", "Node"} {
		if !strings.Contains(text, want) {
			t.Errorf("the notes lack %q:\n%s", want, text)
		}
	}
}

func TestTheTextNamesEveryDifferenceAndSaysNotKnownForAnEmptyValue(t *testing.T) {
	old := []vmRow{with(defaultRow("u1", "web-01"), "node", "node-1")}
	now := []vmRow{with(defaultRow("u1", "web-01"), "node", "", "status", "Stopped")}
	r := compare(t, defaultKeys, defaultKeys, old, now)
	var b bytes.Buffer
	if err := workbookdiff.WriteText(&b, r, "monday.xlsx", "tuesday.xlsx"); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"monday.xlsx", "tuesday.xlsx", "Added 0, removed 0, changed 1, unchanged 0", "prod/web-01 (u1)", "Status: Running -> Stopped", "Node: node-1 -> not known", "Not compared (CPU used (cores)): "} {
		if !strings.Contains(out, want) {
			t.Errorf("the text lacks %q:\n%s", want, out)
		}
	}
}
