package workbookdiff

import (
	"fmt"
	"io"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/neil1taylor/virtlens/internal/tables"
)

const notKnown = "not known"

func refOf(v VM) string {
	name := v.Name
	if v.Namespace != "" {
		name = v.Namespace + "/" + name
	}
	return name + " (" + v.UID + ")"
}

func sideLine(label, file string, s Side) string {
	cluster := "cluster not named"
	if s.Cluster != "" {
		cluster = "cluster " + s.Cluster
	}
	if s.ClusterUID != "" {
		cluster += ", ID " + s.ClusterUID
	}
	line := fmt.Sprintf("%s: %s, %s, %d VMs", label, file, cluster, s.VMs)
	if file == "" {
		line = fmt.Sprintf("%s: %s, %d VMs", label, cluster, s.VMs)
	}
	return line
}

// WriteText writes the result as plain text for a terminal. oldName and newName
// label the two workbooks.
func WriteText(w io.Writer, r *Result, oldName, newName string) error {
	var b strings.Builder
	line := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	line("%s", sideLine("Old", oldName, r.Old))
	line("%s", sideLine("New", newName, r.New))
	for _, wn := range r.Warnings {
		line("Warning: %s", wn)
	}
	line("")
	line("Added %d, removed %d, changed %d, unchanged %d.", len(r.Added), len(r.Removed), len(r.Changed), r.Unchanged)
	list := func(title string, vms []VM) {
		if len(vms) == 0 {
			return
		}
		line("")
		line("%s:", title)
		for _, v := range vms {
			line("  %s", refOf(v))
		}
	}
	list("Added", r.Added)
	list("Removed", r.Removed)
	if len(r.Changed) > 0 {
		line("")
		line("Changed:")
		for _, c := range r.Changed {
			line("  %s", refOf(c.VM))
			for _, ch := range c.Changes {
				line("    %s: %s -> %s", ch.Column, orNotKnown(ch.Old), orNotKnown(ch.New))
			}
		}
	}
	line("")
	for _, n := range notes(r) {
		if n.where != "" {
			line("%s (%s): %s", n.kind, n.where, n.detail)
		} else {
			line("%s: %s", n.kind, n.detail)
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func orNotKnown(s string) string {
	if s == "" {
		return notKnown
	}
	return s
}

type note struct{ kind, where, detail string }

// notes is everything the comparison could not do or the reader should know.
func notes(r *Result) []note {
	var out []note
	for _, w := range r.Warnings {
		out = append(out, note{"Warning", "", w})
	}
	for _, n := range r.NotCompared {
		out = append(out, note{"Not compared", n.Column, n.Reason})
	}
	for _, c := range r.OnlyOld {
		out = append(out, note{"Not in the new workbook", c, "The new workbook has no such column, so it was not compared."})
	}
	for _, c := range r.OnlyNew {
		out = append(out, note{"Not in the old workbook", c, "The old workbook has no such column, so it was not compared."})
	}
	for _, a := range r.Ambiguous {
		out = append(out, note{"Not compared, UID held by more than one row", a.UID, fmt.Sprintf("%d rows of the %s workbook hold this UID, so VirtLens does not guess which is the VM.", a.Count, a.Side)})
	}
	for _, s := range []struct {
		name string
		side Side
	}{{"old", r.Old}, {"new", r.New}} {
		if s.side.NoUID > 0 {
			out = append(out, note{"Not compared, no UID", "", fmt.Sprintf("%d rows of the %s workbook have no UID, so they cannot be matched.", s.side.NoUID, s.name)})
		}
		if s.side.IssueCount > 0 {
			out = append(out, note{"Issues in the " + s.name + " workbook", "", fmt.Sprintf("Its Issues sheet lists %d problem(s) reading the cluster, so it may not be complete.", s.side.IssueCount)})
		}
		for _, is := range s.side.Issues {
			out = append(out, note{"Issue in the " + s.name + " workbook", is.Where, is.Problem + ": " + is.Detail})
		}
	}
	return out
}

// WriteWorkbook writes the result as a workbook: Summary, Added, Removed, Changed
// (one row for each column that changed) and Notes. Text from the compared
// workbooks is neutralised, so it is never read back as a formula.
func WriteWorkbook(w io.Writer, r *Result) error {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	head, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"E0E0E0"}}})
	if err != nil {
		return err
	}
	text, err := f.NewStyle(&excelize.Style{NumFmt: 49}) // "@": text, so nothing is parsed back into a number or formula
	if err != nil {
		return err
	}
	if err := f.SetSheetName(f.GetSheetName(0), "Summary"); err != nil {
		return err
	}
	for _, n := range []string{"Added", "Removed", "Changed", "Notes"} {
		if _, err := f.NewSheet(n); err != nil {
			return err
		}
	}
	sheet := func(name string, widths []float64, header []string, rows func(put func(...any))) error {
		sw, err := f.NewStreamWriter(name)
		if err != nil {
			return err
		}
		n := 0
		put := func(vals ...any) {
			n++
			cells := make([]any, len(vals))
			for i, v := range vals {
				switch x := v.(type) {
				case string:
					cells[i] = excelize.Cell{StyleID: text, Value: tables.Neutralise(x)}
				default:
					cells[i] = v
				}
			}
			ref, _ := excelize.CoordinatesToCellName(1, n)
			_ = sw.SetRow(ref, cells)
		}
		for i, wd := range widths {
			if err := sw.SetColWidth(i+1, i+1, wd); err != nil {
				return err
			}
		}
		hs := make([]any, len(header))
		for i, h := range header {
			hs[i] = excelize.Cell{StyleID: head, Value: h}
		}
		n++
		if err := sw.SetRow("A1", hs); err != nil {
			return err
		}
		rows(put)
		return sw.Flush()
	}
	cluster := func(s Side) string {
		if s.Cluster == "" {
			return notKnown
		}
		return s.Cluster
	}
	if err := sheet("Summary", []float64{36, 60}, []string{"Item", "Value"}, func(put func(...any)) {
		put("Added", len(r.Added))
		put("Removed", len(r.Removed))
		put("Changed", len(r.Changed))
		put("Unchanged", r.Unchanged)
		put("Old workbook: cluster", cluster(r.Old))
		put("Old workbook: cluster ID", orNotKnown(r.Old.ClusterUID))
		put("Old workbook: VMs", r.Old.VMs)
		put("New workbook: cluster", cluster(r.New))
		put("New workbook: cluster ID", orNotKnown(r.New.ClusterUID))
		put("New workbook: VMs", r.New.VMs)
		put("Columns compared", len(r.Compared))
		if len(notes(r)) > 0 {
			put("Notes", "See the Notes sheet.")
		}
	}); err != nil {
		return err
	}
	vmRows := func(vms []VM) func(put func(...any)) {
		return func(put func(...any)) {
			for _, v := range vms {
				put(v.Name, v.Namespace, v.UID)
			}
		}
	}
	vmHead := []string{"VM", "Namespace", "UID"}
	if err := sheet("Added", []float64{30, 24, 40}, vmHead, vmRows(r.Added)); err != nil {
		return err
	}
	if err := sheet("Removed", []float64{30, 24, 40}, vmHead, vmRows(r.Removed)); err != nil {
		return err
	}
	if err := sheet("Changed", []float64{30, 24, 40, 28, 40, 40}, []string{"VM", "Namespace", "UID", "Column", "Old", "New"}, func(put func(...any)) {
		for _, c := range r.Changed {
			for _, ch := range c.Changes {
				put(c.Name, c.Namespace, c.UID, ch.Column, ch.Old, ch.New)
			}
		}
	}); err != nil {
		return err
	}
	if err := sheet("Notes", []float64{40, 36, 110}, []string{"Kind", "Where", "Detail"}, func(put func(...any)) {
		for _, n := range notes(r) {
			put(n.kind, n.where, n.detail)
		}
	}); err != nil {
		return err
	}
	f.SetActiveSheet(0)
	return f.Write(w)
}
