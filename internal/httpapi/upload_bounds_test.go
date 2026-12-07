package httpapi_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/xlsxguard"
	"github.com/neil1taylor/virtlens/internal/xlsxguard/xlsxtest"
)

// hostile is a file that is small to send and large to read, with the sheet named as
// the route wants it and the sentence that the refusal must contain.
type hostile struct {
	name string
	want string
	file func(sheet, first string) []byte
}

var hostileFiles = []hostile{
	{"shared strings", "shared strings", func(sheet, first string) []byte {
		return xlsxtest.SharedStringBomb(sheet, first, 3_500_000)
	}},
	{"text runs in one cell", "text runs", func(sheet, first string) []byte {
		sheetXML := xlsxtest.Repeat("xl/worksheets/sheet1.xml", `<?xml version="1.0"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData><row><c t="inlineStr"><is>`, `<r><t>x</t></r>`, xlsxguard.MaxRunsPerCell*4, `</is></c></row></sheetData></worksheet>`)
		return xlsxtest.Zip(append(xlsxtest.Frame(sheet), sheetXML, xlsxtest.Strings(first, 1))...)
	}},
	{"cells", "cells", func(sheet, first string) []byte {
		return xlsxtest.Zip(append(xlsxtest.Frame(sheet), xlsxtest.Rows(1, 10, `<c/>`, xlsxguard.MaxCells/10+1), xlsxtest.Strings(first, 1))...)
	}},
	{"rows", "rows", func(sheet, first string) []byte {
		return xlsxtest.Zip(append(xlsxtest.Frame(sheet), xlsxtest.Rows(1, xlsxguard.MaxRows+1, ``, 0), xlsxtest.Strings(first, 1))...)
	}},
	{"sheets", "sheets", func(sheet, first string) []byte {
		names := []string{sheet}
		parts := []xlsxtest.Part{xlsxtest.HeaderSheet(1)}
		for i := 2; i <= xlsxguard.MaxSheets+1; i++ {
			names = append(names, fmt.Sprint("sheet-", i))
			parts = append(parts, xlsxtest.HeaderSheet(i))
		}
		return xlsxtest.Zip(append(append(xlsxtest.Frame(names...), parts...), xlsxtest.Strings(first, 1))...)
	}},
	{"elements nested in a sheet", "nested", func(sheet, first string) []byte {
		head := `<?xml version="1.0"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData><row r="1"><c r="A1" t="s"><v>0</v></c></row>`
		return xlsxtest.Zip(append(xlsxtest.Frame(sheet), xlsxtest.Strings(first, 1), xlsxtest.Nested("xl/worksheets/sheet1.xml", head, 8_000_000, `</sheetData></worksheet>`))...)
	}},
	{"elements nested in the shared strings", "nested", func(sheet, first string) []byte {
		head := `<?xml version="1.0"?><sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><si><t>` + first + `</t></si>`
		return xlsxtest.Zip(append(xlsxtest.Frame(sheet), xlsxtest.HeaderSheet(1), xlsxtest.Nested("xl/sharedStrings.xml", head, 8_000_000, `</sst>`))...)
	}},
	{"a text run in the styles", "damaged", func(sheet, first string) []byte {
		styles := xlsxtest.Repeat("xl/styles.xml", `<styleSheet><a>`, "0123456789abcdef", 40<<20/16, `</a></styleSheet>`)
		return xlsxtest.Zip(append(xlsxtest.Frame(sheet), styles, xlsxtest.HeaderSheet(1), xlsxtest.Strings(first, 1))...)
	}},
	{"too much to read in all", "too large to read", func(sheet, first string) []byte {
		return xlsxtest.Dense(sheet, []string{first}, 700_000, 0, 120<<20)
	}},
	{"header that lies about the size", "damaged", func(sheet, first string) []byte {
		return xlsxtest.LyingZip(100, xlsxtest.Strings(first, 4_000_000), append(xlsxtest.Frame(sheet), xlsxtest.HeaderSheet(1))...)
	}},
}

// shapes are the hostile files a test uses. With the race detector, which makes building
// and reading them several times slower, only the first is used: the guard's own tests
// cover every shape in the same run.
func shapes() []hostile {
	if xlsxtest.Race {
		return hostileFiles[:1]
	}
	return hostileFiles
}

// A refused file costs little memory and leaves the slot free, on both routes. The tests measure the
// live heap (liveHeap), so garbage that earlier tests left cannot count against the file.
const refusalHeap = 96 << 20

func TestAHostileWorkbookIsRefusedCheaplyByTheMigrationCheck(t *testing.T) {
	liveHeap(t)
	srv := newDemoServer(t)
	token := decodeCheck(t, send(t, "GET", srv.URL+checkPath, nil, "")).CSRFToken
	for _, h := range shapes() {
		data := h.file("vInfo", "VM")
		var r resp
		s := xlsxtest.Measure(func() { r = upload(t, srv.URL, data, withCSRF(token)) })
		if r.StatusCode != 400 || !strings.Contains(string(r.Body), h.want) {
			t.Errorf("%s: %d %.300s", h.name, r.StatusCode, r.Body)
		}
		if s.Peak > refusalHeap {
			t.Errorf("%s: the request held %d MiB while it was refused (file %d KiB)", h.name, s.Peak>>20, len(data)>>10)
		}
	}
	if r := upload(t, srv.URL, rvtoolsFile(t, "a"), withCSRF(token)); r.StatusCode != 200 {
		t.Errorf("after the refusals a good file got %d %s: a slot was not freed", r.StatusCode, r.Body)
	}
}

func TestAHostileWorkbookIsRefusedCheaplyByTheWorkbookComparisonWhicheverSideItIsOn(t *testing.T) {
	liveHeap(t)
	srv := newDemoServer(t)
	token := diffToken(t, srv.URL)
	good := demoWorkbookBytes(t)
	for _, h := range shapes() {
		bad := h.file("Virtual machines", "Name")
		sides := []string{"old", "new"}
		if h.name != hostileFiles[0].name {
			sides = sides[1:] // the second file is read after the first was kept
		}
		for _, side := range sides {
			oldData, newData := good, bad
			if side == "old" {
				oldData, newData = bad, good
			}
			var r resp
			s := xlsxtest.Measure(func() { r = postDiff(t, srv.URL, oldData, newData, withCSRF(token)) })
			if r.StatusCode != 400 || !strings.Contains(string(r.Body), side+" workbook") || !strings.Contains(string(r.Body), h.want) {
				t.Errorf("%s as %s: %d %.300s", h.name, side, r.StatusCode, r.Body)
			}
			if s.Peak > refusalHeap {
				t.Errorf("%s as %s: the request held %d MiB while it was refused", h.name, side, s.Peak>>20)
			}
		}
	}
	if r := postDiff(t, srv.URL, good, good, withCSRF(token)); r.StatusCode != 200 {
		t.Errorf("after the refusals a good pair got %d %.200s: a slot was not freed", r.StatusCode, r.Body)
	}
}

// Two hostile files in one request are each refused at the first, so the second is never read.
func TestTwoHostileFilesInOneComparisonAreRefusedAtTheFirst(t *testing.T) {
	liveHeap(t)
	srv := newDemoServer(t)
	token := diffToken(t, srv.URL)
	bomb := xlsxtest.SharedStringBomb("Virtual machines", "Name", 3_500_000)
	var r resp
	s := xlsxtest.Measure(func() { r = postDiff(t, srv.URL, bomb, bomb, withCSRF(token)) })
	if r.StatusCode != 400 || !strings.Contains(string(r.Body), "old workbook") {
		t.Errorf("%d %.300s", r.StatusCode, r.Body)
	}
	if s.Peak > refusalHeap {
		t.Errorf("held %d MiB", s.Peak>>20)
	}
}
