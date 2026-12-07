package tables_test

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/tables"
)

func records(t *testing.T, raw string, cols []string) [][]string {
	t.Helper()
	q, err := parse(t, raw)
	if err != nil {
		t.Fatal(err)
	}
	tbl, _ := tables.Get("vms")
	var buf bytes.Buffer
	if err := tables.WriteCSV(&buf, tbl, tbl.Select(sample(t), q), cols); err != nil {
		t.Fatal(err)
	}
	recs, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return recs
}

func TestCSVHasLabelsWithUnitsAndOneLinePerRowWithNothingForNotKnown(t *testing.T) {
	recs := records(t, "filter=namespace:eq:dev&sort=name", nil)
	if got := strings.Join(recs[0], "|"); got != "VM|Namespace|Status|vCPUs|Memory (bytes)|Node|Primary IP|Guest OS|Guest agent|CPU used (cores)|CPU ready %|Memory used (bytes)|Network in (per second) (bytes)|Network out (per second) (bytes)|Read IOPS|Write IOPS|vCPUs configured|Memory configured (bytes)|"+
		"Provisioned storage (bytes)|Storage may be more|Disks|NICs|All IPs|OS from template|Hostname|Run strategy|Eviction strategy|Live-migratable|Storage migratable|"+
		"Instance type|Preference|Machine type|Firmware|vTPM|Source|Created|Started|Uptime (seconds)|Labels|Annotations|Restart needed|UID|Console" {
		t.Fatalf("header %s", got)
	}
	if len(recs) != 4 {
		t.Fatalf("%d records", len(recs))
	}
	test2 := recs[2]
	if test2[0] != "test-2" || test2[3] != "" || test2[4] != "" || test2[5] != "" {
		t.Errorf("test-2 row %q: unknown values must be empty, not 0", test2)
	}
	if recs[1][4] != fmt.Sprint(2<<30) {
		t.Errorf("memory %q, want raw bytes", recs[1][4])
	}
}

func TestCSVOfTheFilteredRowsEqualsTheRowsTheScreenPagesThrough(t *testing.T) {
	const raw = "q=1&filter=status:in:Running,Stopped&sort=memory:desc"
	recs := records(t, raw, nil)
	tbl, _ := tables.Get("vms")
	var screen []tables.Row
	for page := 1; ; page++ {
		q, _ := parse(t, fmt.Sprintf("%s&page=%d&pageSize=2", raw, page))
		r := tbl.Run(sample(t), q)
		if len(r.Rows) == 0 {
			break
		}
		screen = append(screen, r.Rows...)
	}
	if len(recs)-1 != len(screen) || len(screen) == 0 {
		t.Fatalf("csv has %d rows, the screen has %d", len(recs)-1, len(screen))
	}
	for i, row := range screen {
		for j, col := range tbl.Columns {
			want := ""
			switch v := row.Cells[col.Key].(type) {
			case string:
				want = v
			case int64:
				want = fmt.Sprint(v)
			}
			if recs[i+1][j] != want {
				t.Errorf("row %s column %s: csv %q, screen %q", row.ID, col.Key, recs[i+1][j], want)
			}
		}
	}
}

func TestCSVOnlyWritesTheChosenColumnsInTheirOrder(t *testing.T) {
	recs := records(t, "sort=name", []string{"status", "name"})
	if strings.Join(recs[0], "|") != "Status|VM" || recs[1][1] != "db-1" || recs[1][0] != "Running" {
		t.Fatalf("records %q", recs[:2])
	}
}

func TestCSVNeutralisesFormulaInjectionInTextCellsOnly(t *testing.T) {
	tbl := tables.Table{
		ID:      "t",
		Columns: []tables.Column{{Key: "s", Label: "S", Type: tables.TypeString}, {Key: "n", Label: "N", Type: tables.TypeInt}},
	}
	var rows []tables.Row
	for _, s := range []string{"=1+1", "+1", "-1", "@SUM(A1)", "\t=x", "\r=x", "plain", "a=b"} {
		rows = append(rows, tables.Row{ID: s, Cells: map[string]tables.Cell{"s": s, "n": int64(-5)}})
	}
	var buf bytes.Buffer
	if err := tables.WriteCSV(&buf, tbl, rows, nil); err != nil {
		t.Fatal(err)
	}
	recs, _ := csv.NewReader(&buf).ReadAll()
	want := []string{"'=1+1", "'+1", "'-1", "'@SUM(A1)", "'\t=x", "'\r=x", "plain", "a=b"}
	for i, w := range want {
		if recs[i+1][0] != w {
			t.Errorf("cell %q: got %q, want %q", rows[i].ID, recs[i+1][0], w)
		}
		if recs[i+1][1] != "-5" {
			t.Errorf("a negative number is not text and must stay -5, got %q", recs[i+1][1])
		}
	}
}

// The OWASP list of characters a spreadsheet reads as the start of a formula, and the full-width forms of the
// four signs, which some spreadsheets fold to the ASCII ones.
func TestFormulaGuardCoversTheWholeOWASPListAndTheFullWidthSigns(t *testing.T) {
	for name, lead := range map[string]string{
		"equals": "=", "plus": "+", "minus": "-", "at": "@", "tab": "\t", "carriage return": "\r", "space": " ",
		"full-width equals": "＝", "full-width plus": "＋", "full-width minus": "－", "full-width at": "＠",
	} {
		in := lead + "1+1"
		if got := tables.Neutralise(in); got != "'"+in {
			t.Errorf("%s: %q became %q, want a leading apostrophe", name, in, got)
		}
	}
	for _, same := range []string{"", "plain", "a=b", "a b", "–", "1-2", "é=1"} {
		if got := tables.Neutralise(same); got != same {
			t.Errorf("%q must be left as it is, got %q", same, got)
		}
	}
	// A dash alone is text, so it is guarded like any other minus; a not-known cell is exported empty.
	if got := tables.Neutralise("-"); got != "'-" {
		t.Errorf("a lone hyphen became %q", got)
	}
}
