package httpapi_test

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/neil1taylor/virtlens/internal/tables"
)

const xlsxType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

var xlsxName = regexp.MustCompile(`^attachment; filename="virtlens-[a-z0-9._-]+-\d{8}-\d{4}\.xlsx"$`)

func openWorkbook(t *testing.T, body []byte) *excelize.File {
	t.Helper()
	f, err := excelize.OpenReader(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("the response is not a workbook: %v (%.80q)", err, body)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func TestWorkbookIsAnXLSXAttachmentNamedForTheClusterAndTheMinute(t *testing.T) {
	srv := newDemoServer(t)
	res := get(t, srv.URL+"/api/v1/export.xlsx?layout=native", nil)
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != xlsxType {
		t.Fatalf("%d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	if cd := res.Header.Get("Content-Disposition"); !xlsxName.MatchString(cd) || !strings.Contains(cd, "virtlens-demo-cluster-") {
		t.Errorf("Content-Disposition %q", cd)
	}
	if res.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control %q", res.Header.Get("Cache-Control"))
	}
	f := openWorkbook(t, body)
	if got := f.GetSheetList(); got[0] != "Summary" || got[1] != "Cluster" {
		t.Fatalf("sheets %q", got)
	}
	plain := get(t, srv.URL+"/api/v1/export.xlsx", nil)
	if plain.StatusCode != 200 {
		t.Errorf("no layout is the native one, got %d", plain.StatusCode)
	}
}

func TestOnlyTheNativeAndRVToolsLayoutsAreServed(t *testing.T) {
	srv := newDemoServer(t)
	for _, layout := range []string{"other", "RVTools", ""} {
		res := get(t, srv.URL+"/api/v1/export.xlsx?layout="+layout, nil)
		if layout == "" {
			if res.StatusCode != 200 {
				t.Errorf("an empty layout gave %d", res.StatusCode)
			}
			continue
		}
		var out map[string]string
		_ = json.NewDecoder(res.Body).Decode(&out)
		if res.StatusCode != 400 || !strings.Contains(out["error"], "native") || !strings.Contains(out["error"], "rvtools") {
			t.Errorf("layout %q: %d %v", layout, res.StatusCode, out)
		}
	}
}

// ---- screen = CSV = XLSX ----

func neutral(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func scaledText(v, scale int64) string {
	whole, frac := v/scale, v%scale
	out := strconv.FormatInt(whole, 10)
	if frac != 0 {
		out += "." + strings.TrimRight(strconv.FormatInt(frac+scale, 10)[1:], "0")
	}
	return out
}

// want is the text a cell reads as in the CSV, after type conversion.
func want(c tables.Column, v any) string {
	switch x := v.(type) {
	case string:
		return neutral(x)
	case float64: // a JSON number
		n := int64(x)
		switch c.Type {
		case tables.TypeCores:
			return scaledText(n, 1000)
		case tables.TypeRatio:
			return scaledText(n, 100)
		}
		return strconv.FormatInt(n, 10)
	}
	return ""
}

// sheetText is what the workbook holds in a cell, written the way the CSV would
// write it: dates back to RFC 3339 in UTC, numbers as numbers.
func sheetText(t *testing.T, c tables.Column, raw string, expected string) string {
	t.Helper()
	if c.Type == tables.TypeTime && raw != "" {
		if _, err := time.Parse(time.RFC3339, expected); err == nil {
			serial, err := strconv.ParseFloat(raw, 64)
			if err != nil {
				t.Fatalf("%s: a time is %q, want an Excel date", c.Key, raw)
			}
			d, err := excelize.ExcelDateToTime(serial, false)
			if err != nil {
				t.Fatal(err)
			}
			return d.UTC().Round(time.Second).Format(time.RFC3339)
		}
	}
	return raw
}

func header(c tables.Column) string {
	if c.Unit != "" {
		return c.Label + " (" + c.Unit + ")"
	}
	return c.Label
}

func indexOf(h []string, s string) int {
	for i, x := range h {
		if x == s {
			return i
		}
	}
	return -1
}

func TestEveryTableAgreesOnScreenInTheCSVAndInTheWorkbook(t *testing.T) {
	srv := newDemoServer(t)
	res := get(t, srv.URL+"/api/v1/export.xlsx?layout=native", nil)
	body, _ := io.ReadAll(res.Body)
	f := openWorkbook(t, body)
	sheets := f.GetSheetList()
	checked := 0
	for i, tb := range tables.All() {
		t.Run(tb.ID, func(t *testing.T) {
			var api []map[string]any
			for page := 1; ; page++ {
				r := get(t, srv.URL+fmt.Sprintf("/api/v1/tables/%s?pageSize=500&page=%d", tb.ID, page), nil)
				var out tableResponse
				if err := json.NewDecoder(r.Body).Decode(&out); err != nil {
					t.Fatal(err)
				}
				if len(out.Rows) == 0 {
					break
				}
				for _, row := range out.Rows {
					api = append(api, row.Cells)
				}
			}
			cr := get(t, srv.URL+"/api/v1/tables/"+tb.ID+".csv", nil)
			recs, err := csv.NewReader(cr.Body).ReadAll()
			if err != nil {
				t.Fatal(err)
			}
			xrows, err := f.GetRows(sheets[i+2], excelize.Options{RawCellValue: true})
			if err != nil {
				t.Fatal(err)
			}
			if len(recs)-1 != len(api) || len(xrows)-1 != len(api) {
				t.Fatalf("rows: screen %d, csv %d, xlsx %d", len(api), len(recs)-1, len(xrows)-1)
			}
			for _, c := range tb.Columns {
				ci, xi := indexOf(recs[0], header(c)), indexOf(xrows[0], header(c))
				if ci < 0 || xi < 0 {
					t.Fatalf("column %q: csv %d, xlsx %d", header(c), ci, xi)
				}
				for r := range api {
					exp := want(c, api[r][c.Key])
					if got := recs[r+1][ci]; got != exp {
						t.Errorf("%s row %d: csv %q, screen %q", c.Key, r, got, exp)
					}
					raw := ""
					if xi < len(xrows[r+1]) {
						raw = xrows[r+1][xi]
					}
					if got := sheetText(t, c, raw, exp); got != exp {
						t.Errorf("%s row %d: xlsx %q, screen %q", c.Key, r, got, exp)
					}
					checked++
				}
			}
			for _, name := range []string{"Cluster", "Cluster UID"} {
				if indexOf(recs[0], name) < 0 || indexOf(xrows[0], name) < 0 {
					t.Errorf("no %q column in the CSV or the sheet", name)
				}
			}
		})
	}
	if checked < 1000 {
		t.Fatalf("only %d cells were compared", checked)
	}
}

// ---- sign-in, expiry and scope ----

func TestWorkbookWithoutASessionIsAJSON401NeverAFile(t *testing.T) {
	e := newInvEnv(t, nil)
	r := e.do(t, "GET", "/api/v1/export.xlsx?layout=native", nil)
	if r.StatusCode != 401 || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") || r.Header.Get("Content-Disposition") != "" {
		t.Fatalf("%d %s %q", r.StatusCode, r.Header.Get("Content-Type"), r.Body)
	}
}

func TestALimitedUsersWorkbookHoldsNoOtherNamespacesRowAndNamesWhoExported(t *testing.T) {
	for _, order := range []string{"admin loads the shared snapshot first", "alice goes first"} {
		t.Run(order, func(t *testing.T) {
			e := newInvEnv(t, nil)
			if strings.HasPrefix(order, "admin") {
				admin, _ := e.signIn(t, "tok-admin")
				if r := e.get(t, "/api/v1/export.xlsx", admin); r.StatusCode != 200 {
					t.Fatalf("admin %d", r.StatusCode)
				}
			}
			alice, _ := e.signIn(t, "tok-alice")
			r := e.get(t, "/api/v1/export.xlsx?layout=native", alice)
			if r.StatusCode != 200 {
				t.Fatalf("%d %s", r.StatusCode, r.Body)
			}
			f := openWorkbook(t, r.Body)
			sawOwn := false
			for _, sheet := range f.GetSheetList() {
				rs, _ := f.GetRows(sheet)
				for _, row := range rs {
					for _, v := range row {
						for _, secret := range otherTeams {
							if strings.Contains(v, secret) {
								t.Errorf("sheet %s holds %q, which names another namespace's object (%s)", sheet, v, secret)
							}
						}
						if v == "a-vm" {
							sawOwn = true
						}
					}
				}
			}
			if !sawOwn {
				t.Error("the limited user's own VM is not in the workbook")
			}
			rs, _ := f.GetRows("Summary")
			var summary = map[string]string{}
			for _, row := range rs[1:] {
				if len(row) > 1 {
					summary[row[0]] = row[1]
				}
			}
			if summary["Exported by"] != "alice" || summary["Scope"] != "Limited" || !strings.Contains(summary["Namespaces"], "team-a") {
				t.Errorf("summary %v", summary)
			}
		})
	}
}

func TestACSVRowOfALimitedUserCarriesTheClusterNameToo(t *testing.T) {
	e := newInvEnv(t, nil)
	alice, _ := e.signIn(t, "tok-alice")
	r := e.get(t, "/api/v1/tables/vms.csv", alice)
	recs, err := csv.NewReader(bytes.NewReader(r.Body)).ReadAll()
	if err != nil || len(recs) != 2 {
		t.Fatalf("%v %q", err, r.Body)
	}
	n := len(recs[0])
	if recs[0][n-2] != "Cluster" || recs[0][n-1] != "Cluster UID" || recs[1][n-2] == "" {
		t.Fatalf("%q", recs)
	}
}

// workbookText is every cell of every sheet of a workbook, one per line.
func workbookText(t *testing.T, body []byte) string {
	t.Helper()
	f := openWorkbook(t, body)
	var out strings.Builder
	for _, sheet := range f.GetSheetList() {
		rs, _ := f.GetRows(sheet)
		for _, row := range rs {
			out.WriteString(strings.Join(row, "\n"))
			out.WriteString("\n")
		}
	}
	return out.String()
}
