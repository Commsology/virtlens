// Package export writes the native workbook: a Summary sheet, a Cluster sheet,
// one sheet per registry table and an Issues sheet, built from the registry and
// one snapshot, so what a sheet holds is what the screen and the CSV hold.
package export

import (
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// Info is what the workbook says about its own making.
type Info struct {
	User    string    // who exported
	Version string    // the VirtLens version
	At      time.Time // when
	// ClusterFallback names the cluster when the snapshot does not: the name the
	// user signed in to. It is used only if it is a usable name.
	ClusterFallback string
}

// UnknownCluster names a cluster nothing could name, in the workbook and its file.
const UnknownCluster = "unknown-cluster"

// ClusterOf is the cluster's identity for an export: what the snapshot says, and
// else the fallback name, and else UnknownCluster.
func ClusterOf(snap *snapshot.Snapshot, fallback string) tables.ClusterInfo {
	c := tables.ClusterOf(snap)
	if c.Name == "" {
		c.Name = UnknownCluster
		if tables.UsableClusterName(fallback) {
			c.Name = fallback
		}
	}
	return c
}

var unsafeName = regexp.MustCompile(`[^a-z0-9._]+`)

// FileName is virtlens-<cluster>-<yyyymmdd-hhmm>.xlsx, the time in UTC and the
// cluster name reduced to characters a file name may hold.
func FileName(cluster string, at time.Time) string {
	return fileStem(cluster, at) + ".xlsx"
}

func fileStem(cluster string, at time.Time) string {
	name := strings.Trim(unsafeName.ReplaceAllString(strings.ToLower(cluster), "-"), "-.")
	if name == "" {
		name = UnknownCluster
	}
	return "virtlens-" + name + "-" + at.UTC().Format("20060102-1504")
}

const (
	summarySheet = "Summary"
	clusterSheet = "Cluster"
	issuesSheet  = "Issues"
	maxSheetName = 31
)

type styles struct{ header, text, integer, decimal, ratio, date int }

// Workbook writes the native layout.
func Workbook(w io.Writer, snap *snapshot.Snapshot, info Info) error {
	cluster := ClusterOf(snap, info.ClusterFallback)
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	st, err := newStyles(f)
	if err != nil {
		return err
	}
	all := tables.All()

	// Sheets are created in their final order; the default sheet becomes Summary.
	if err := f.SetSheetName(f.GetSheetName(0), summarySheet); err != nil {
		return err
	}
	sheetNames := tableSheetNames(all)
	for _, name := range append([]string{clusterSheet}, append(sheetNames, issuesSheet)...) {
		if _, err := f.NewSheet(name); err != nil {
			return err
		}
	}

	issues := collectIssues(snap, all)
	issues = append(issues, summaryIssues(snap)...)
	cuts, err := writeTable(f, st, clusterSheet, tables.ClusterTable(), snap, cluster)
	if err != nil {
		return err
	}
	issues = append(issues, cuts...)
	for i, t := range all {
		cuts, err := writeTable(f, st, sheetNames[i], t, snap, cluster)
		if err != nil {
			return err
		}
		issues = append(issues, cuts...)
	}
	if err := writeSummary(f, st, snap, cluster, info, len(issues)); err != nil {
		return err
	}
	if err := writeIssues(f, st, issues); err != nil {
		return err
	}
	f.SetActiveSheet(0)
	return f.Write(w)
}

func newStyles(f *excelize.File) (styles, error) {
	var s styles
	var err error
	mk := func(st *excelize.Style) int {
		if err != nil {
			return 0
		}
		var id int
		id, err = f.NewStyle(st)
		return id
	}
	s.header = mk(&excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"E0E0E0"}}})
	s.text = mk(&excelize.Style{NumFmt: 49}) // "@": text, so nothing is parsed back into a number or formula
	s.integer = mk(&excelize.Style{CustomNumFmt: ptr("#,##0")})
	s.decimal = mk(&excelize.Style{CustomNumFmt: ptr("#,##0.###")})
	s.ratio = mk(&excelize.Style{CustomNumFmt: ptr("0.00")})
	s.date = mk(&excelize.Style{CustomNumFmt: ptr(`yyyy-mm-dd hh:mm:ss "UTC"`)})
	return s, err
}

func ptr(s string) *string { return &s }

// tableSheetNames is the sheet of each table, in registry order.
func tableSheetNames(all []tables.Table) []string {
	names := map[string]bool{strings.ToLower(summarySheet): true, strings.ToLower(clusterSheet): true, strings.ToLower(issuesSheet): true}
	out := make([]string, len(all))
	for i, t := range all {
		out[i] = uniqueSheetName(t.Title, names)
	}
	return out
}

// SheetName is the name of the sheet the workbook writes a registry table on, "" if
// the registry has no such table.
func SheetName(tableID string) string {
	all := tables.All()
	for i, n := range tableSheetNames(all) {
		if all[i].ID == tableID {
			return n
		}
	}
	return ""
}

// IssuesSheet is the name of the sheet that lists what the export could not read.
const IssuesSheet = issuesSheet

// uniqueSheetName is the title cut to Excel's rules: at most 31 characters, none
// of []:*?/\, and different (ignoring case) from every other sheet.
func uniqueSheetName(title string, taken map[string]bool) string {
	clean := strings.NewReplacer("[", "", "]", "", ":", "", "*", "", "?", "", "/", "-", `\`, "-").Replace(title)
	clean = strings.Trim(clean, "' ")
	if clean == "" {
		clean = "Sheet"
	}
	name := cut(clean, maxSheetName)
	for n := 2; taken[strings.ToLower(name)]; n++ {
		suffix := " " + strconv.Itoa(n)
		name = cut(clean, maxSheetName-len(suffix)) + suffix
	}
	taken[strings.ToLower(name)] = true
	return name
}

func cut(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n]))
}

// ordered is the table's columns with the ones shown by default first, then the
// rest, each group in registry order.
func ordered(t tables.Table) []tables.Column {
	out := make([]tables.Column, 0, len(t.Columns))
	for _, vis := range []bool{true, false} {
		for _, c := range t.Columns {
			if c.Default == vis {
				out = append(out, c)
			}
		}
	}
	return out
}

// tableSource is one cluster's snapshot and identity, whose rows a sheet holds.
type tableSource struct {
	snap    *snapshot.Snapshot
	cluster tables.ClusterInfo
}

// writeTable writes one sheet and returns an issue for each cell it had to cut.
func writeTable(f *excelize.File, st styles, sheet string, t tables.Table, snap *snapshot.Snapshot, cluster tables.ClusterInfo) ([]issue, error) {
	return writeTableFrom(f, st, sheet, t, []tableSource{{snap, cluster}})
}

// writeTableFrom writes one sheet holding the rows of each source in turn, every
// row ending with its own cluster's name and UID.
func writeTableFrom(f *excelize.File, st styles, sheet string, t tables.Table, sources []tableSource) ([]issue, error) {
	cols := ordered(t)
	sw, err := f.NewStreamWriter(sheet)
	if err != nil {
		return nil, err
	}
	head := make([]any, 0, len(cols)+2)
	for _, c := range cols {
		head = append(head, excelize.Cell{StyleID: st.header, Value: tables.HeaderOf(c)})
	}
	head = append(head, excelize.Cell{StyleID: st.header, Value: tables.ClusterColumnLabel}, excelize.Cell{StyleID: st.header, Value: tables.ClusterUIDColumnLabel})
	if err := sw.SetPanes(&excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"}); err != nil {
		return nil, err
	}
	if err := sw.SetColWidth(1, len(head), 18); err != nil {
		return nil, err
	}
	if err := sw.SetRow("A1", head); err != nil {
		return nil, err
	}
	line := make([]any, len(head))
	var cuts []issue
	n := 0
	for _, src := range sources {
		for _, r := range t.Select(src.snap, tables.Query{}) {
			for j, c := range cols {
				cell, cut := typed(st, c, r.Cells[c.Key])
				line[j] = cell
				if cut > 0 {
					where := fmt.Sprintf("%s, row %d, column %q", sheet, n+2, tables.HeaderOf(c))
					if len(sources) > 1 {
						where = src.cluster.Name + ": " + where
					}
					cuts = append(cuts, issue{where, "Cut",
						fmt.Sprintf("The value had %d characters; Excel holds at most %d in a cell, so it was cut and ends with a marker.", cut, maxCellChars)})
				}
			}
			line[len(cols)] = excelize.Cell{StyleID: st.text, Value: tables.Neutralise(src.cluster.Name)}
			line[len(cols)+1] = excelize.Cell{StyleID: st.text, Value: tables.Neutralise(src.cluster.UID)}
			ref, _ := excelize.CoordinatesToCellName(1, n+2)
			if err := sw.SetRow(ref, line); err != nil {
				return nil, err
			}
			n++
		}
	}
	return cuts, sw.Flush()
}

// maxCellChars is the most characters Excel keeps in one cell; excelize would
// cut the rest without saying so.
const maxCellChars = 32767

// typed is the cell a table cell becomes, and how many characters it had before a cut (0 if none). A number is a number; bytes stay raw
// bytes, as in the CSV, with the unit in the heading; cores and ratios are
// decimals; a time is an Excel date in UTC; text is neutralised against formulas.
// A cell that is not known is empty, never 0.
func typed(st styles, c tables.Column, v tables.Cell) (cell any, cut int) {
	switch x := v.(type) {
	case string:
		if c.Type == tables.TypeTime {
			if t, err := time.Parse(time.RFC3339, x); err == nil {
				return excelize.Cell{StyleID: st.date, Value: t.UTC()}, 0
			}
		}
		x = tables.Neutralise(x)
		if r := []rune(x); len(r) > maxCellChars {
			marker := fmt.Sprintf("… [cut: %d characters]", len(r))
			x = string(r[:maxCellChars-len([]rune(marker))]) + marker
			cut = len(r)
		}
		return excelize.Cell{StyleID: st.text, Value: x}, cut
	case int64:
		switch c.Type {
		case tables.TypeCores:
			return excelize.Cell{StyleID: st.decimal, Value: float64(x) / 1000}, 0
		case tables.TypeRatio:
			return excelize.Cell{StyleID: st.ratio, Value: float64(x) / 100}, 0
		}
		return excelize.Cell{StyleID: st.integer, Value: x}, 0
	}
	return nil, 0
}

// ---- Issues ------------------------------------------------------------------

type issue struct{ where, problem, detail string }

// collectIssues lists everything the snapshot could not supply: each table that
// is not wholly readable, each refused read and each kind the cluster does not
// serve, so a partial export never looks complete.
func collectIssues(snap *snapshot.Snapshot, all []tables.Table) []issue {
	var out []issue
	for _, t := range all {
		s := t.State(snap)
		switch s.Kind {
		case tables.StateRefused:
			out = append(out, issue{t.Title, "Refused", s.Message})
		case tables.StateNotInstalled:
			out = append(out, issue{t.Title, "Not installed", s.Message})
		case tables.StatePartial:
			out = append(out, issue{t.Title, "Partly shown", s.Message})
		default:
			if s.Message != "" {
				out = append(out, issue{t.Title, "Note", s.Message})
			}
		}
	}
	if snap != nil {
		for _, r := range snap.Scope.Refusals {
			where := r.Resource
			if r.Namespace != "" {
				where += " in " + r.Namespace
			}
			if r.Capped > 0 {
				out = append(out, issue{where, "Not complete", r.Why + ". " + r.Role})
				continue
			}
			out = append(out, issue{where, "Refused", fmt.Sprintf("The cluster refused %s. %s", r.Verb, r.Role)})
		}
		missing := append([]string(nil), snap.Missing...)
		sort.Strings(missing)
		for _, id := range missing {
			out = append(out, issue{id, "Not installed", "The cluster does not serve " + id + "."})
		}
	}
	return out
}

func writeIssues(f *excelize.File, st styles, issues []issue) error {
	rows := [][]any{{cellOf(st.header, "Where"), cellOf(st.header, "Problem"), cellOf(st.header, "Detail")}}
	for _, is := range issues {
		rows = append(rows, []any{cellOf(st.text, tables.Neutralise(is.where)), cellOf(st.text, is.problem), cellOf(st.text, tables.Neutralise(is.detail))})
	}
	return writeRows(f, issuesSheet, rows, []float64{34, 16, 120})
}

func cellOf(style int, v any) excelize.Cell { return excelize.Cell{StyleID: style, Value: v} }

func writeRows(f *excelize.File, sheet string, rows [][]any, widths []float64) error {
	sw, err := f.NewStreamWriter(sheet)
	if err != nil {
		return err
	}
	for i, w := range widths {
		if err := sw.SetColWidth(i+1, i+1, w); err != nil {
			return err
		}
	}
	for i, r := range rows {
		ref, _ := excelize.CoordinatesToCellName(1, i+1)
		if err := sw.SetRow(ref, r); err != nil {
			return err
		}
	}
	return sw.Flush()
}
