package export

import (
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// ClusterPart is one cluster's snapshot, as the exporting user may read it, and
// the name the operator gave the cluster.
type ClusterPart struct {
	Name string
	Snap *snapshot.Snapshot
}

// NotIncluded is a cluster the workbook holds nothing of, and why: the user is
// not signed in to it, or it did not answer. The workbook says so, so a missing
// cluster never reads as a cluster with no VMs.
type NotIncluded struct {
	Name   string
	State  string // short, for example "Not signed in"
	Reason string // a sentence
}

// CombinedWorkbook writes the native layout for several clusters at once: the
// same sheets as Workbook, every table sheet holding each cluster's rows with the
// cluster's name and UID on every row. The Summary sheet has a line for every
// cluster, including those not read, and the Issues sheet says what each cluster
// refused and which clusters are missing.
func CombinedWorkbook(w io.Writer, parts []ClusterPart, left []NotIncluded, info Info) error {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	st, err := newStyles(f)
	if err != nil {
		return err
	}
	all := tables.All()
	if err := f.SetSheetName(f.GetSheetName(0), summarySheet); err != nil {
		return err
	}
	sheetNames := tableSheetNames(all)
	for _, name := range append([]string{clusterSheet}, append(sheetNames, issuesSheet)...) {
		if _, err := f.NewSheet(name); err != nil {
			return err
		}
	}
	sources := make([]tableSource, len(parts))
	for i, p := range parts {
		c := ClusterOf(p.Snap, p.Name)
		c.Name = p.Name
		sources[i] = tableSource{p.Snap, c}
	}
	var issues []issue
	for _, src := range sources {
		for _, is := range append(collectIssues(src.snap, all), summaryIssues(src.snap)...) {
			is.where = src.cluster.Name + ": " + is.where
			issues = append(issues, is)
		}
	}
	for _, l := range left {
		issues = append(issues, issue{l.Name, l.State, l.Reason + " Nothing of this cluster is in the workbook."})
	}
	for _, sheet := range append([]struct {
		name string
		t    tables.Table
	}{{clusterSheet, tables.ClusterTable()}}, tableSheets(all, sheetNames)...) {
		cuts, err := writeTableFrom(f, st, sheet.name, sheet.t, sources)
		if err != nil {
			return err
		}
		issues = append(issues, cuts...)
	}
	if err := writeCombinedSummary(f, st, sources, left, info, len(issues)); err != nil {
		return err
	}
	if err := writeIssues(f, st, issues); err != nil {
		return err
	}
	f.SetActiveSheet(0)
	return f.Write(w)
}

func tableSheets(all []tables.Table, names []string) []struct {
	name string
	t    tables.Table
} {
	out := make([]struct {
		name string
		t    tables.Table
	}, len(all))
	for i, t := range all {
		out[i].name, out[i].t = names[i], t
	}
	return out
}

func writeCombinedSummary(f *excelize.File, st styles, sources []tableSource, left []NotIncluded, info Info, issues int) error {
	head := func(labels ...string) []any {
		row := make([]any, len(labels))
		for i, l := range labels {
			row[i] = cellOf(st.header, l)
		}
		return row
	}
	rows := [][]any{head("Cluster", "State", "VMs", "Nodes", "Scope", "Note")}
	count := func(table string, snap *snapshot.Snapshot) (any, string) {
		t, _ := tables.Get(table)
		if s := t.State(snap); s.Kind == tables.StateRefused || s.Kind == tables.StateNotInstalled {
			return nil, "Not known: " + s.Message
		}
		return cellOf(st.integer, int64(len(t.Select(snap, tables.Query{})))), ""
	}
	for _, src := range sources {
		vms, vmNote := count("vms", src.snap)
		nodes, nodeNote := count("nodes", src.snap)
		scope, _, _ := scopeOf(src.snap)
		note := vmNote
		if note == "" {
			note = nodeNote
		}
		rows = append(rows, []any{cellOf(st.text, tables.Neutralise(src.cluster.Name)), cellOf(st.text, "In this file"), vms, nodes, cellOf(st.text, scope), textCell(st, note)})
	}
	for _, l := range left {
		rows = append(rows, []any{cellOf(st.text, tables.Neutralise(l.Name)), cellOf(st.text, l.State), nil, nil, nil, textCell(st, l.Reason)})
	}
	rows = append(rows, []any{},
		[]any{cellOf(st.text, "Exported at (UTC)"), excelize.Cell{StyleID: st.date, Value: info.At.UTC()}},
		[]any{cellOf(st.text, "VirtLens version"), cellOf(st.text, info.Version)},
		[]any{cellOf(st.text, "Exported by"), textCell(st, info.User)},
		[]any{cellOf(st.text, "Clusters in this file"), cellOf(st.integer, int64(len(sources)))},
		[]any{cellOf(st.text, "Clusters not in this file"), cellOf(st.integer, int64(len(left)))},
		[]any{cellOf(st.text, "Issues"), cellOf(st.integer, int64(issues)), textCell(st, combinedIssuesNote(issues, len(left)))})
	return writeRows(f, summarySheet, rows, []float64{28, 18, 12, 12, 12, 80})
}

func combinedIssuesNote(issues, left int) string {
	switch {
	case left > 0:
		return fmt.Sprintf("%d cluster(s) are missing from this file, so it is not complete. See the Issues sheet.", left)
	case issues > 0:
		return issuesNote(issues)
	}
	return ""
}

// CombinedFileName is virtlens-all-<n>-clusters-<yyyymmdd-hhmm>.xlsx.
func CombinedFileName(clusters int, at time.Time) string {
	return fileStem("all-"+strconv.Itoa(clusters)+"-clusters", at) + ".xlsx"
}
