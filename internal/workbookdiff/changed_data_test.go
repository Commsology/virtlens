package workbookdiff_test

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/export"
	"github.com/neil1taylor/virtlens/internal/workbookdiff"
)

const vmSheet = "Virtual machines"

// edit is one change to a cell of a VM's row, written as text.
type edit struct{ key, value string }

// TestAComparisonOfTwoRealWorkbooksWhereVMsWereAddedRemovedRenamedAndChanged is the proof that the
// comparison reports changed data, not only unchanged data. The older workbook is the real export of the
// demo fleet. The newer one is that file with rows removed, rows added, one VM renamed (same UID),
// two VMs changed in several columns and one VM whose only difference is a live reading. Every row of
// the answer is checked against what was done to the file, which is written down here and not read back
// from the comparison.
func TestAComparisonOfTwoRealWorkbooksWhereVMsWereAddedRemovedRenamedAndChanged(t *testing.T) {
	var exported bytes.Buffer
	if err := export.Workbook(&exported, demo.Snapshot(), export.Info{Version: "t", ClusterFallback: "demo"}); err != nil {
		t.Fatal(err)
	}
	oldData := exported.Bytes()

	f, err := excelize.OpenReader(bytes.NewReader(oldData))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	rows, err := f.GetRows(vmSheet)
	if err != nil {
		t.Fatal(err)
	}
	col := map[string]int{} // column key -> 1-based column number
	for i, h := range rows[0] {
		col[h] = i + 1
	}
	colOf := func(key string) int {
		c, ok := col[header(t, key)]
		if !ok {
			t.Fatalf("the exported workbook has no column %q", key)
		}
		return c
	}
	cell := func(row int, key string) string { return rows[row-1][colOf(key)-1] }
	total := len(rows) - 1
	if total < 20 {
		t.Fatalf("the demo fleet has %d VMs, too few for this test", total)
	}

	// The rows (1-based sheet rows) the test acts on.
	const r1, r2 = 3, 4             // removed
	const rRename = 6               // renamed, same UID
	const rA, rB, rLive = 8, 10, 12 // changed in several columns, changed in several columns, live reading only
	removed := []int{r1, r2}
	changes := map[int][]edit{
		rRename: {{"name", cell(rRename, "name") + "-renamed"}},
		rA:      {{"status", "Stopped-by-test"}, {"vcpus", "9"}, {"node", "node-moved-1"}},
		rB:      {{"memory", "17,179,869,184"}, {"namespace", "moved-ns"}, {"os", "Test OS 1"}, {"hostname", "changed-host"}, {"vcpus", "7"}},
		rLive:   {{"cpuUsage", "99.5"}, {"memUsage", "123456"}},
	}

	// What the answer must say, from the old file's values and the edits above.
	type want struct {
		uid, name, namespace string
		changes              []workbookdiff.Change
	}
	var wantChanged []want
	for _, row := range []int{rRename, rA, rB} {
		w := want{uid: cell(row, "uid"), name: cell(row, "name"), namespace: cell(row, "namespace")}
		for _, e := range changes[row] {
			if e.key == "name" {
				w.name = e.value
			}
			if e.key == "namespace" {
				w.namespace = e.value
			}
		}
		for _, e := range changes[row] {
			w.changes = append(w.changes, workbookdiff.Change{Column: header(t, e.key), Old: cell(row, e.key), New: e.value})
		}
		sort.SliceStable(w.changes, func(i, j int) bool { return col[w.changes[i].Column] < col[w.changes[j].Column] })
		wantChanged = append(wantChanged, w)
	}
	var wantRemoved []workbookdiff.VM
	for _, row := range removed {
		wantRemoved = append(wantRemoved, workbookdiff.VM{UID: cell(row, "uid"), Name: cell(row, "name"), Namespace: cell(row, "namespace")})
	}
	added := []workbookdiff.VM{
		{UID: "11111111-aaaa-4aaa-8aaa-000000000001", Name: "new-vm-1", Namespace: "prod"},
		{UID: "11111111-aaaa-4aaa-8aaa-000000000002", Name: "new-vm-2", Namespace: "dev"},
	}

	// Build the newer file: edit, add at the bottom, then remove (highest row first so numbers hold).
	for row, es := range changes {
		for _, e := range es {
			ref, _ := excelize.CoordinatesToCellName(colOf(e.key), row)
			if err := f.SetCellStr(vmSheet, ref, e.value); err != nil {
				t.Fatal(err)
			}
		}
	}
	for i, a := range added {
		row := total + 2 + i
		for c, v := range rows[total] { // start from a full row so no column is left half-filled
			ref, _ := excelize.CoordinatesToCellName(c+1, row)
			_ = f.SetCellStr(vmSheet, ref, v)
		}
		for key, v := range map[string]string{"uid": a.UID, "name": a.Name, "namespace": a.Namespace} {
			ref, _ := excelize.CoordinatesToCellName(colOf(key), row)
			_ = f.SetCellStr(vmSheet, ref, v)
		}
	}
	for i := len(removed) - 1; i >= 0; i-- {
		if err := f.RemoveRow(vmSheet, removed[i]); err != nil {
			t.Fatal(err)
		}
	}
	var newer bytes.Buffer
	if err := f.Write(&newer); err != nil {
		t.Fatal(err)
	}

	r := workbookdiff.Compare(read(t, oldData), read(t, newer.Bytes()))

	// Added and removed: exactly these, in namespace-then-name order.
	sortWant := func(v []workbookdiff.VM) []workbookdiff.VM {
		out := append([]workbookdiff.VM(nil), v...)
		sort.Slice(out, func(i, j int) bool {
			if out[i].Namespace != out[j].Namespace {
				return out[i].Namespace < out[j].Namespace
			}
			return out[i].Name < out[j].Name
		})
		return out
	}
	if fmt.Sprint(r.Added) != fmt.Sprint(sortWant(added)) {
		t.Errorf("added: got %v, want %v", r.Added, sortWant(added))
	}
	if fmt.Sprint(r.Removed) != fmt.Sprint(sortWant(wantRemoved)) {
		t.Errorf("removed: got %v, want %v", r.Removed, sortWant(wantRemoved))
	}

	// Changed: one row for each of the three VMs, with exactly the columns edited, in column order.
	if len(r.Changed) != len(wantChanged) {
		t.Fatalf("changed: got %d VMs (%v), want %d", len(r.Changed), r.Changed, len(wantChanged))
	}
	byUID := map[string]workbookdiff.Changed{}
	for _, c := range r.Changed {
		byUID[c.UID] = c
	}
	for _, w := range wantChanged {
		got, ok := byUID[w.uid]
		if !ok {
			t.Errorf("VM %s (%s) changed but is not listed", w.uid, w.name)
			continue
		}
		if got.Name != w.name || got.Namespace != w.namespace {
			t.Errorf("%s is shown as %s/%s, want %s/%s (the newer file's name and namespace)", w.uid, got.Namespace, got.Name, w.namespace, w.name)
		}
		if fmt.Sprint(got.Changes) != fmt.Sprint(w.changes) {
			t.Errorf("%s changes:\n got  %v\n want %v", w.uid, got.Changes, w.changes)
		}
	}
	if _, listed := byUID[cell(rLive, "uid")]; listed {
		t.Error("a VM whose only difference is a live reading was listed as changed")
	}

	// The counts add up: every old VM is removed, changed or unchanged.
	if r.Unchanged != total-len(removed)-len(wantChanged) {
		t.Errorf("unchanged %d, want %d", r.Unchanged, total-len(removed)-len(wantChanged))
	}
	if r.Old.VMs != total || r.New.VMs != total-len(removed)+len(added) {
		t.Errorf("VM counts %d and %d, want %d and %d", r.Old.VMs, r.New.VMs, total, total-len(removed)+len(added))
	}
	if len(r.Warnings) != 0 {
		t.Errorf("the same cluster warned: %v", r.Warnings)
	}
	for _, key := range []string{"cpuUsage", "memUsage"} {
		found := false
		for _, n := range r.NotCompared {
			found = found || n.Column == header(t, key)
		}
		if !found {
			t.Errorf("%s is not named under not compared", key)
		}
	}

	var text bytes.Buffer
	if err := workbookdiff.WriteText(&text, r, "before.xlsx", "after.xlsx"); err != nil {
		t.Fatal(err)
	}
	t.Log("\n" + strings.TrimRight(text.String(), "\n"))
}
