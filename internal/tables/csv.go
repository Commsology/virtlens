package tables

import (
	"encoding/csv"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// WriteCSV writes rows as CSV with one column per key in columns (all of the
// table's columns, when nil). A cell that is not known is empty, never 0.
// Numbers are written plain; bytes are bytes, and the header says so; cores and
// ratios are decimals (95.5, 3.2), not the millicores and hundredths they are held as.
//
// A text cell that starts with = + - @, a tab or a carriage return would be
// read as a formula by a spreadsheet, so it is prefixed with an apostrophe.
func WriteCSV(w io.Writer, t Table, rows []Row, columns []string) error {
	return writeCSV(w, t, rows, columns, nil)
}

// WriteCSVMerged is WriteCSVFor for rows read from several clusters (see
// Table.SelectAcross): each row ends with the name and UID of the cluster its
// "cluster" cell names. A row whose cluster is not in parts gets an empty UID.
func WriteCSVMerged(w io.Writer, t Table, rows []Row, columns []string, parts []ClusterPart) error {
	byName := make(map[string]ClusterInfo, len(parts))
	for _, p := range parts {
		byName[p.Info.Name] = p.Info
	}
	return writeCSV(w, t, rows, columns, func(r Row) ClusterInfo {
		name, _ := r.Cells[ClusterColumnKey].(string)
		info := byName[name]
		info.Name = name
		return info
	})
}

// WriteCSVFor is WriteCSV with two more columns after the others, Cluster and
// Cluster UID, on every row, so a file merged from several clusters stays
// separable.
func WriteCSVFor(w io.Writer, t Table, rows []Row, columns []string, c ClusterInfo) error {
	return writeCSV(w, t, rows, columns, func(Row) ClusterInfo { return c })
}

func writeCSV(w io.Writer, t Table, rows []Row, columns []string, clusterOf func(Row) ClusterInfo) error {
	cols := t.Columns
	if columns != nil {
		cols = make([]Column, 0, len(columns))
		for _, k := range columns {
			if c, ok := t.Column(k); ok {
				cols = append(cols, c)
			}
		}
	}
	cw := csv.NewWriter(w)
	header := make([]string, len(cols), len(cols)+2)
	for i, col := range cols {
		header[i] = HeaderOf(col)
	}
	if clusterOf != nil {
		header = append(header, ClusterColumnLabel, ClusterUIDColumnLabel)
	}
	if err := cw.Write(header); err != nil {
		return err
	}
	rec := make([]string, len(header))
	for _, r := range rows {
		if clusterOf != nil {
			c := clusterOf(r)
			rec[len(cols)], rec[len(cols)+1] = neutralise(c.Name), neutralise(c.UID)
		}
		for i, col := range cols {
			switch v := r.Cells[col.Key].(type) {
			case string:
				rec[i] = neutralise(v)
			case int64:
				if scale := scaleOf(col.Type); scale != 0 {
					rec[i] = formatScaled(v, scale)
				} else {
					rec[i] = strconv.FormatInt(v, 10)
				}
			default:
				rec[i] = ""
			}
		}
		if err := cw.Write(rec); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// The labels of the two columns every export row ends with.
const (
	ClusterColumnLabel    = "Cluster"
	ClusterUIDColumnLabel = "Cluster UID"
)

// HeaderOf is a column's heading in an export: its label, with the unit in
// brackets when it has one.
func HeaderOf(c Column) string {
	if c.Unit != "" {
		return c.Label + " (" + c.Unit + ")"
	}
	return c.Label
}

// Neutralise prefixes text that a spreadsheet would read as a formula with an
// apostrophe. That is text that starts with one of = + - @, a tab, a carriage
// return or a space (the OWASP list), or with the full-width form of = + - @,
// which some spreadsheets fold to the ASCII sign.
func Neutralise(s string) string { return neutralise(s) }

const formulaStarts = "=+-@\t\r \uff1d\uff0b\uff0d\uff20"

func neutralise(s string) string {
	if first, _ := utf8.DecodeRuneInString(s); s != "" && strings.ContainsRune(formulaStarts, first) {
		return "'" + s
	}
	return s
}
