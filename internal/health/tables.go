package health

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Table is one table of the table registry as the screen shows it: its rows
// (cells by column key, nil for "not known") and whether the snapshot could
// supply it.
type Table struct {
	Rows []map[string]any
	// State is TableOK, TablePartial, TableRefused or TableNotInstalled, as the
	// registry says. "" means no source gave this table: a check that reads it
	// then says nothing.
	State string
	// Message says why a table is not fully readable, in a sentence.
	Message string
}

// The states of a Table.
const (
	TableOK           = "ok"
	TablePartial      = "partial"
	TableRefused      = "refused"
	TableNotInstalled = "not_installed"
)

// TableSource gives a check the rows of a registry table. The tables package
// sets it; a check never rebuilds a judgement (orphan, pool usage, operator
// status) that a table already makes, so the Health view and the table agree.
// It is nil where no registry is linked.
var TableSource func(s *snapshot.Snapshot, id string) Table

// rowsOf gives a check the rows of a table. ok is false when the check has
// nothing to judge: no source is linked, or the table's kinds are not installed.
// A table the user may not read is a notice: it must never read as no problem.
func rowsOf(in Input, id, check string) (rows []map[string]any, ok bool, notice string) {
	if TableSource == nil {
		return nil, false, ""
	}
	t := TableSource(in.Snap, id)
	switch t.State {
	case TableOK, TablePartial:
		return t.Rows, true, ""
	case TableRefused:
		msg := strings.TrimSpace(t.Message)
		if msg == "" {
			msg = "your rights do not allow reading it"
		}
		return nil, false, fmt.Sprintf("%s was not checked. %s", check, msg)
	}
	return nil, false, ""
}

// cellStr is a table cell that is a string; "" when it is not known.
func cellStr(r map[string]any, key string) string {
	s, _ := r[key].(string)
	return s
}

// cellInt is a table cell that is a whole number.
func cellInt(r map[string]any, key string) (int64, bool) {
	switch n := r[key].(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	}
	return 0, false
}

// sizeText writes a byte count in the units a person reads: "2 GiB", "1.5 GiB".
func sizeText(n int64) string {
	units := []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB"}
	v, u := float64(n), 0
	for v >= 1024 && u < len(units)-1 {
		v /= 1024
		u++
	}
	s := strconv.FormatFloat(v, 'f', 1, 64)
	return strings.TrimSuffix(s, ".0") + " " + units[u]
}
