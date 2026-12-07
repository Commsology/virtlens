package xlsxguard_test

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/xlsxguard"
	"github.com/neil1taylor/virtlens/internal/xlsxguard/xlsxtest"
	"github.com/xuri/excelize/v2"
)

// check is Check with a time limit that a test run under the race detector, on a busy
// machine, cannot reach: the limit itself is tested apart.
func check(data []byte) error { return xlsxguard.CheckWithin(data, 10*time.Minute) }

func refused(t *testing.T, data []byte, want ...string) {
	t.Helper()
	var s xlsxtest.Sample
	var err error
	s = xlsxtest.Measure(func() { err = check(data) })
	if err == nil {
		t.Fatal("the file was accepted")
	}
	for _, w := range want {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("message %q does not say %q", err, w)
		}
	}
	if !strings.HasSuffix(err.Error(), ".") || err.Error()[0] < 'A' || err.Error()[0] > 'Z' {
		t.Errorf("message %q is not a sentence", err)
	}
	// Refusing must not cost what reading would have: the heap stays small, and
	// the work is cut short at the limit.
	if s.Peak > 32<<20 || s.Took > 30*time.Second {
		t.Errorf("refusing took %v and held %d MiB", s.Took, s.Peak>>20)
	}
}

func TestAWorkbookOfTheSizeOfALargeExportIsAccepted(t *testing.T) {
	data, strs, cells := xlsxtest.RVToolsShape(10000).Build()
	if err := check(data); err != nil {
		t.Fatalf("%v (file of %d strings and %d cells)", err, strs, cells)
	}
	// The limits leave room: this file, which shares fewer strings than a real one, is under 60 % of each.
	if strs*10 > xlsxguard.MaxStrings*6 || cells*10 > xlsxguard.MaxCells*6 {
		t.Errorf("the large export has %d strings and %d cells; limits %d and %d", strs, cells, xlsxguard.MaxStrings, xlsxguard.MaxCells)
	}
}

func TestAWorkbookWrittenByTheSpreadsheetLibraryIsAccepted(t *testing.T) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	_ = f.SetCellStr("Sheet1", "A1", "VM")
	var b bytes.Buffer
	_ = f.Write(&b)
	if err := check(b.Bytes()); err != nil {
		t.Fatal(err)
	}
}

func TestFilesThatAreNotWorkbooksAreRefused(t *testing.T) {
	refused(t, []byte("not a zip"), "not an Excel workbook")
	refused(t, nil, "not an Excel workbook")
}

func TestTinySharedStringsAreRefusedAtTheLimit(t *testing.T) {
	refused(t, xlsxtest.SharedStringBomb("vInfo", "VM", 3_500_000), "shared strings", "750 000", "fewer")
}

func TestSharedStringsAtTheLimitAreAcceptedAndOneMoreIsNot(t *testing.T) {
	if err := check(xlsxtest.SharedStringBomb("vInfo", "VM", xlsxguard.MaxStrings-1)); err != nil {
		t.Fatalf("at the limit: %v", err)
	}
	refused(t, xlsxtest.SharedStringBomb("vInfo", "VM", xlsxguard.MaxStrings), "shared strings")
}

func TestRichTextRunsCountAsStrings(t *testing.T) {
	runs := xlsxtest.Repeat("xl/sharedStrings.xml", `<?xml version="1.0"?><sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><si><t>VM</t></si><si>`, `<r><t>x</t></r>`, xlsxguard.MaxStrings, `</si></sst>`)
	refused(t, xlsxtest.Zip(append(xlsxtest.Frame("vInfo"), runs, xlsxtest.HeaderSheet(1))...), "shared strings")
}

// An inline string is not an object the library keeps, so it costs what its cell costs and
// is limited by the cell limit; the runs of one cell's string are limited on their own.
func TestTooManyTextRunsInOneCellAreRefused(t *testing.T) {
	sheet := xlsxtest.Repeat("xl/worksheets/sheet1.xml", sheetOpen+`<row><c t="inlineStr"><is>`, `<r><t>x</t></r>`, xlsxguard.MaxRunsPerCell+1, `</is></c></row></sheetData></worksheet>`)
	refused(t, xlsxtest.Zip(append(xlsxtest.Frame("vInfo"), sheet, xlsxtest.Strings("VM", 1))...), "32 768 text runs")
	ok := xlsxtest.Repeat("xl/worksheets/sheet1.xml", sheetOpen+`<row><c t="inlineStr"><is>`, `<r><t>x</t></r>`, xlsxguard.MaxRunsPerCell, `</is></c></row></sheetData></worksheet>`)
	if err := check(xlsxtest.Zip(append(xlsxtest.Frame("vInfo"), ok, xlsxtest.Strings("VM", 1))...)); err != nil {
		t.Errorf("at the limit: %v", err)
	}
}

// One run of text is limited to 1 MiB, and so is the text of one cell: a rich-text string of eight
// runs of 1 MiB less a little made a cell of 8 MiB, which a comparison then copied into its answer.
func TestTheTextOfOneCellIsLimitedWhateverItsRuns(t *testing.T) {
	heads := []string{"Name", "UID", "Cluster"}
	refused(t, xlsxtest.RichLast("vInfo", heads, 8, 1<<20-1024, 'x'), "text", "1 MiB")
	refused(t, xlsxtest.RichLast("vInfo", heads, 4, 262_200, 'x'), "text", "1 MiB")
	if err := check(xlsxtest.RichLast("vInfo", heads, 4, 262_000, 'x')); err != nil {
		t.Errorf("a cell of 1 048 000 bytes of text in four runs: %v", err)
	}
}

func TestTheTextOfOneSharedStringIsLimitedWhateverItsRuns(t *testing.T) {
	run := `<r><t>` + strings.Repeat("x", 262_200) + `</t></r>`
	sst := xlsxtest.Text("xl/sharedStrings.xml", `<?xml version="1.0"?><sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><si><t>VM</t></si><si>`+strings.Repeat(run, 4)+`</si></sst>`)
	refused(t, xlsxtest.Zip(append(xlsxtest.Frame("vInfo"), sst, xlsxtest.HeaderSheet(1))...), "text", "1 MiB")
}

func TestTheRunsOfSeveralCellsAreCountedOneCellAtATime(t *testing.T) {
	cell := `<c t="inlineStr"><is>` + strings.Repeat(`<r><t>x</t></r>`, xlsxguard.MaxRunsPerCell/2+1) + `</is></c>`
	sheet := xlsxtest.Text("xl/worksheets/sheet1.xml", sheetOpen+`<row>`+cell+cell+cell+`</row></sheetData></worksheet>`)
	if err := check(xlsxtest.Zip(append(xlsxtest.Frame("vInfo"), sheet, xlsxtest.Strings("VM", 1))...)); err != nil {
		t.Errorf("three cells of %d runs each: %v", xlsxguard.MaxRunsPerCell/2+1, err)
	}
}

func TestAHugeNumberOfEmptyRowsIsRefused(t *testing.T) {
	sheet := xlsxtest.Rows(1, xlsxguard.MaxRows+1, ``, 0)
	refused(t, xlsxtest.Zip(append(xlsxtest.Frame("vInfo"), sheet, xlsxtest.Strings("VM", 1))...), "rows", "250 000")
}

func TestAHugeNumberOfCellsIsRefused(t *testing.T) {
	sheet := xlsxtest.Rows(1, 10, `<c/>`, xlsxguard.MaxCells/10+1)
	refused(t, xlsxtest.Zip(append(xlsxtest.Frame("vInfo"), sheet, xlsxtest.Strings("VM", 1))...), "cells", "4 000 000")
}

func TestTooManySheetPartsAreRefusedWhateverTheWorkbookPartLists(t *testing.T) {
	parts := append(xlsxtest.Frame("only"), xlsxtest.Strings("VM", 1), xlsxtest.HeaderSheet(1))
	for i := 2; i <= xlsxguard.MaxSheets+1; i++ {
		parts = append(parts, xlsxtest.HeaderSheet(i))
	}
	refused(t, xlsxtest.Zip(parts...), "sheets", "200")
}

func TestTooManySheetsListedInTheWorkbookPartAreRefusedWhateverPartsThereAre(t *testing.T) {
	var names []string
	for i := 1; i <= xlsxguard.MaxSheets+1; i++ {
		names = append(names, fmt.Sprint("sheet-", i))
	}
	refused(t, xlsxtest.Zip(append(xlsxtest.Frame(names...), xlsxtest.Strings("VM", 1), xlsxtest.HeaderSheet(1))...), "sheets", "200")
}

func TestTooManyPartsInTheZipAreRefusedBeforeTheyAreListed(t *testing.T) {
	var parts []xlsxtest.Part
	for i := 0; i <= xlsxguard.MaxParts; i++ {
		parts = append(parts, xlsxtest.Text(fmt.Sprint("junk/", i, ".bin"), "x"))
	}
	refused(t, xlsxtest.Zip(parts...), "parts", "1 000")
}

func TestAZipWhoseEndRecordUnderstatesItsPartsIsStillCounted(t *testing.T) {
	var parts []xlsxtest.Part
	for i := 0; i < 200000; i++ {
		parts = append(parts, xlsxtest.Text(fmt.Sprint("p/", i, ".bin"), ""))
	}
	data := xlsxtest.Zip(parts...)
	// The zip library writes a larger count in a second record; this file has only the
	// first, whose count is 16 bits: make it say 200000 mod 65536. The library would
	// list 200 000 parts, about 50 MB, before it found that the count was wrong.
	n := len(data) - 22
	if binary.LittleEndian.Uint32(data[n:]) != 0x06054b50 {
		t.Fatal("the end record is not where the test expects")
	}
	binary.LittleEndian.PutUint16(data[n+8:], 200000%65536)
	binary.LittleEndian.PutUint16(data[n+10:], 200000%65536)
	binary.LittleEndian.PutUint32(data[n+16:], findDirectory(t, data))
	refused(t, data, "parts", "1 000")
}

// findDirectory is where the central directory starts: at the first header signature.
func findDirectory(t *testing.T, data []byte) uint32 {
	t.Helper()
	i := bytes.Index(data, []byte{'P', 'K', 1, 2})
	if i < 0 {
		t.Fatal("no central directory")
	}
	return uint32(i)
}

func TestAnEndRecordThatSendsTheReaderToASecondRecordIsRefused(t *testing.T) {
	data, _, _ := xlsxtest.RVToolsShape(10).Build()
	for name, patch := range map[string]func(end []byte){
		"a count of 0xFFFF":       func(end []byte) { binary.LittleEndian.PutUint16(end[10:], 0xFFFF) },
		"an offset of 0xFFFFFFFF": func(end []byte) { binary.LittleEndian.PutUint32(end[16:], 0xFFFFFFFF) },
	} {
		d := bytes.Clone(data)
		patch(d[len(d)-22:])
		t.Run(name, func(t *testing.T) { refused(t, d, "parts") })
	}
}

func TestAnXMLPartOtherThanASheetThatFansOutIsRefused(t *testing.T) {
	styles := xlsxtest.Repeat("xl/styles.xml", `<styleSheet><cellXfs>`, `<xf/>`, xlsxguard.MaxOtherElements+1, `</cellXfs></styleSheet>`)
	refused(t, xlsxtest.Zip(append(xlsxtest.Frame("vInfo"), styles, xlsxtest.HeaderSheet(1), xlsxtest.Strings("VM", 1))...), "styles.xml", "500 000")
}

// The zip library fails a read that goes past the size a header states, and the check
// counts the bytes it reads and not the sizes in the headers, so a part that is larger than
// its header says is refused either way, and cheaply.
func TestAPartLargerThanItsHeaderSaysIsRefusedWithoutBeingReadIn(t *testing.T) {
	big := xlsxtest.Strings("VM", 4_000_000)
	data := xlsxtest.LyingZip(100, big, append(xlsxtest.Frame("vInfo"), xlsxtest.HeaderSheet(1))...)
	refused(t, data, "damaged")
}

func TestAPartOfNoKnownKindThatIsLargerThanItsHeaderSaysIsRefusedToo(t *testing.T) {
	junk := xlsxtest.Repeat("xl/media/x.bin", "", "0123456789abcdef", 5<<20, "")
	data := xlsxtest.LyingZip(10, junk, append(xlsxtest.Frame("vInfo"), xlsxtest.HeaderSheet(1), xlsxtest.Strings("VM", 1))...)
	refused(t, data, "xl/media/x.bin", "damaged")
}

func TestPartsThatAreEachUnderTheLimitButTogetherOverItAreRefused(t *testing.T) {
	var parts []xlsxtest.Part
	for i := range 5 {
		parts = append(parts, xlsxtest.Repeat(fmt.Sprint("xl/media/", i, ".bin"), "", "0123456789abcdef", 3_500_000, ""))
	}
	err := check(xlsxtest.Zip(append(append(xlsxtest.Frame("vInfo"), xlsxtest.HeaderSheet(1), xlsxtest.Strings("VM", 1)), parts...)...))
	if !errors.Is(err, xlsxguard.ErrExpanded) {
		t.Fatalf("error %v, want ErrExpanded", err)
	}
}

func TestAPartThatExpandsToGigabytesIsStoppedAtTheLimitWithoutBeingReadToTheEnd(t *testing.T) {
	// 16 GiB of zeros in 16 MB: reading it all takes about as long as a minute of this test's budget.
	for _, name := range []string{"xl/media/x.bin", "xl/worksheets/sheet1.xml", "xl/sharedStrings.xml"} {
		data := xlsxtest.ZeroBomb(name, 16<<30)
		var err error
		s := xlsxtest.Measure(func() { err = check(data) })
		if err == nil || (!errors.Is(err, xlsxguard.ErrExpanded) && !strings.Contains(err.Error(), "damaged")) {
			t.Fatalf("%s: error %v", name, err)
		}
		if s.Took > 20*time.Second || s.Peak > 32<<20 {
			t.Errorf("%s: took %v and held %d MiB", name, s.Took, s.Peak>>20)
		}
	}
}

// A file whose headers state more than 64 MiB is refused from the headers, before any part
// is read: this one's data is garbage, which reading it would call damaged.
func TestAnHonestFileThatStatesMoreThanTheLimitIsRefusedWithoutBeingRead(t *testing.T) {
	var raw bytes.Buffer
	zw := zip.NewWriter(&raw)
	w, err := zw.CreateRaw(&zip.FileHeader{Name: "xl/worksheets/sheet1.xml", Method: zip.Deflate, CompressedSize64: 16, UncompressedSize64: xlsxguard.MaxExpanded + 1})
	if err == nil {
		_, err = w.Write(bytes.Repeat([]byte{0xFF}, 16))
	}
	if err != nil {
		t.Fatal(err)
	}
	_ = zw.Close()
	if err := check(raw.Bytes()); !errors.Is(err, xlsxguard.ErrExpanded) {
		t.Fatalf("error %v, want ErrExpanded", err)
	}
}

func TestTheCheckGivesUpWhenItsTimeIsUp(t *testing.T) {
	data, _, _ := xlsxtest.RVToolsShape(2000).Build()
	err := xlsxguard.CheckWithin(data, time.Nanosecond)
	if err == nil || !strings.Contains(err.Error(), "too long") {
		t.Fatalf("error %v", err)
	}
}

const sstOpen = `<?xml version="1.0"?><sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><si><t>VM</t></si>`
const sheetOpen = `<?xml version="1.0"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData><row r="1"><c r="A1" t="s"><v>0</v></c></row>`

// deep is a workbook whose sheet or shared strings (which) holds elements nested n deep.
func deep(which string, n int) []byte {
	frame := xlsxtest.Frame("vInfo")
	if which == "sheet" {
		return xlsxtest.Zip(append(frame, xlsxtest.Strings("VM", 1), xlsxtest.Nested("xl/worksheets/sheet1.xml", sheetOpen, n, `</sheetData></worksheet>`))...)
	}
	return xlsxtest.Zip(append(frame, xlsxtest.HeaderSheet(1), xlsxtest.Nested("xl/sharedStrings.xml", sstOpen, n, `</sst>`))...)
}

func TestElementsNestedDeeperThanTheLimitAreRefusedInEveryKindOfPart(t *testing.T) {
	for _, which := range []string{"sheet", "strings"} {
		if err := check(deep(which, xlsxguard.MaxDepth-4)); err != nil {
			t.Errorf("%s at the depth limit: %v", which, err)
		}
		refused(t, deep(which, 4_000_000), "nested more than 100 deep")
	}
	styles := xlsxtest.Nested("xl/styles.xml", `<styleSheet>`, 4_000_000, `</styleSheet>`)
	refused(t, xlsxtest.Zip(append(xlsxtest.Frame("vInfo"), styles, xlsxtest.HeaderSheet(1), xlsxtest.Strings("VM", 1))...), "nested")
}

func TestMoreElementsThanARealSheetOrSharedStringsHoldAreRefusedWhateverTheyAreCalled(t *testing.T) {
	sheet := xlsxtest.Repeat("xl/worksheets/sheet1.xml", sheetOpen, `<x/>`, xlsxguard.MaxSheetElements+1, `</sheetData></worksheet>`)
	refused(t, xlsxtest.Zip(append(xlsxtest.Frame("vInfo"), sheet, xlsxtest.Strings("VM", 1))...), "12 000 000 elements", "xl/worksheets/sheet1.xml")
	sst := xlsxtest.Repeat("xl/sharedStrings.xml", sstOpen, `<x/>`, xlsxguard.MaxStringsElements+1, `</sst>`)
	refused(t, xlsxtest.Zip(append(xlsxtest.Frame("vInfo"), sst, xlsxtest.HeaderSheet(1))...), "3 000 000 elements", "xl/sharedStrings.xml")
}

func TestARunOfTextBetweenElementsIsRefusedWhateverThePart(t *testing.T) {
	text := xlsxtest.Repeat("xl/styles.xml", `<styleSheet><a>`, "0123456789abcdef", 1<<20/16*2, `</a></styleSheet>`)
	refused(t, xlsxtest.Zip(append(xlsxtest.Frame("vInfo"), text, xlsxtest.HeaderSheet(1), xlsxtest.Strings("VM", 1))...), "styles.xml", "damaged")
	attr := xlsxtest.Repeat("xl/workbook.xml", `<workbook><a b="`, "0123456789abcdef", 1<<20/16*2, `"/></workbook>`)
	frame := xlsxtest.Frame("vInfo")
	frame[2] = attr
	refused(t, xlsxtest.Zip(append(frame, xlsxtest.HeaderSheet(1), xlsxtest.Strings("VM", 1))...), "xl/workbook.xml", "damaged")
	// 2 MiB of text in a sheet is refused too, and the text run is refused on its own,
	// not by the limit on what a file expands to.
	sheet := xlsxtest.Repeat("xl/worksheets/sheet1.xml", sheetOpen+"<x>", "0123456789abcdef", 1<<20/16*2, `</x></sheetData></worksheet>`)
	refused(t, xlsxtest.Zip(append(xlsxtest.Frame("vInfo"), sheet, xlsxtest.Strings("VM", 1))...), "damaged")
}

func TestMoreDefinedNamesThanARealWorkbookHasAreRefused(t *testing.T) {
	names := xlsxtest.Repeat("xl/workbook.xml", `<workbook><definedNames>`, `<definedName name="n">x</definedName>`, xlsxguard.MaxDefinedNames+1, `</definedNames></workbook>`)
	frame := xlsxtest.Frame("vInfo")
	frame[2] = names
	refused(t, xlsxtest.Zip(append(frame, xlsxtest.HeaderSheet(1), xlsxtest.Strings("VM", 1))...), "20 000 defined names")
}

// A sheet is whatever the workbook's relationships say it is, not only what is called
// xl/worksheets/sheetN.xml.
func TestASheetReachedThroughTheRelationshipsUnderAnotherNameIsCounted(t *testing.T) {
	frame := xlsxtest.Frame("vInfo")
	frame[3] = xlsxtest.Text("xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="data/s1.dat"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings" Target="/xl/strings.bin"/></Relationships>`)
	cells := xlsxtest.Repeat("xl/data/s1.dat", sheetOpen, `<c/>`, xlsxguard.MaxCells+1, `</sheetData></worksheet>`)
	refused(t, xlsxtest.Zip(append(frame, cells, xlsxtest.Strings("VM", 1))...), "cells")
	strs := xlsxtest.Repeat("xl/strings.bin", sstOpen, `<si><t>x</t></si>`, xlsxguard.MaxStrings, `</sst>`)
	refused(t, xlsxtest.Zip(append(frame, xlsxtest.Text("xl/data/s1.dat", sheetOpen+`</sheetData></worksheet>`), strs)...), "shared strings")
}

func TestSeveralSheetsThatAreTheSamePartAreRefused(t *testing.T) {
	frame := xlsxtest.Frame("a", "b")
	frame[2] = xlsxtest.Text("xl/workbook.xml", `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="a" sheetId="1" r:id="rId1"/><sheet name="b" sheetId="2" r:id="rId1"/></sheets></workbook>`)
	refused(t, xlsxtest.Zip(append(frame, xlsxtest.HeaderSheet(1), xlsxtest.HeaderSheet(2), xlsxtest.Strings("VM", 1))...), "same part")
	frame = xlsxtest.Frame("a", "b")
	frame[3] = xlsxtest.Text("xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`)
	refused(t, xlsxtest.Zip(append(frame, xlsxtest.HeaderSheet(1), xlsxtest.Strings("VM", 1))...), "same part")
}

func TestWhatTheLibraryNeedsToHoldIsLimitedAsAWholeNotOnlyPartByPart(t *testing.T) {
	// 600 000 strings and 220 MiB of other parts: each under its own limit, but the two
	// together need about 780 MiB to read.
	pad := xlsxtest.Repeat("xl/media/x.bin", "", "0123456789abcdef", 220<<20/16, "")
	data := xlsxtest.Zip(append(append(xlsxtest.Frame("vInfo"), xlsxtest.HeaderSheet(1), xlsxtest.Strings("VM", 600_000)), pad)...)
	refused(t, data, "too large to read", "MiB")
}

func TestTheTimeTheCheckAllowsItselfIsShort(t *testing.T) {
	if xlsxguard.DefaultTime > 60*time.Second || xlsxguard.DefaultTime < 10*time.Second {
		t.Errorf("the check may take %v", xlsxguard.DefaultTime)
	}
}

func TestPhoneticRunsCountAsStrings(t *testing.T) {
	runs := xlsxtest.Repeat("xl/sharedStrings.xml", sstOpen+`<si>`, `<rPh><t>x</t></rPh>`, xlsxguard.MaxStrings, `</si></sst>`)
	refused(t, xlsxtest.Zip(append(xlsxtest.Frame("vInfo"), runs, xlsxtest.HeaderSheet(1))...), "shared strings")
}

func TestAFileJustUnderTheMemoryEstimateIsAcceptedAndOneJustOverIsNot(t *testing.T) {
	// Expanded bytes count 2.4 times each: 185 MiB is 444 MiB of the 445 MiB allowed.
	if err := check(xlsxtest.Dense("vInfo", []string{"VM"}, 10, 0, 185<<20)); err != nil {
		t.Fatalf("under the limit: %v", err)
	}
	refused(t, xlsxtest.Dense("vInfo", []string{"VM"}, 10, 0, 190<<20), "too large to read")
}

func TestTheStringsAndTheExpandedBytesCountTogetherAtTheirOwnWeights(t *testing.T) {
	// 700 000 strings are about 254 MiB of the 445 MiB allowed; the rest is 2.4 per expanded byte.
	if err := check(xlsxtest.Dense("vInfo", []string{"VM"}, 700_000, 0, 79<<20)); err != nil {
		t.Fatalf("under the limit: %v", err)
	}
	refused(t, xlsxtest.Dense("vInfo", []string{"VM"}, 700_000, 0, 83<<20), "too large to read")
}

// ---- constructs the XML decoder buffers whole: comments, CDATA, processing instructions,
// ---- document type declarations, and tags with many attributes or namespace declarations

func sheetWith(inside string) []byte {
	return xlsxtest.Zip(append(xlsxtest.Frame("vInfo"), xlsxtest.Text("xl/worksheets/sheet1.xml", sheetOpen+inside+`</sheetData></worksheet>`), xlsxtest.Strings("VM", 1))...)
}

func TestAPartWithTheSamePartNameTwiceIsRefusedWhicheverRouteReadsIt(t *testing.T) {
	clean := xlsxtest.Text("xl/worksheets/sheet1.xml", sheetOpen+`</sheetData></worksheet>`)
	again := xlsxtest.Nested("xl/worksheets/sheet1.xml", sheetOpen, 4_000_000, `</sheetData></worksheet>`)
	refused(t, xlsxtest.Zip(append(xlsxtest.Frame("vInfo"), clean, again, xlsxtest.Strings("VM", 1))...), "two parts with the same name")
	refused(t, xlsxtest.Zip(append(xlsxtest.Frame("vInfo"), xlsxtest.HeaderSheet(1), xlsxtest.Strings("VM", 1), xlsxtest.Strings("VM", 1))...), "two parts with the same name")
}

func TestACommentADocumentTypeOrAProcessingInstructionIsRefusedWhateverItsSize(t *testing.T) {
	big := strings.Repeat("<", 4<<20) // a "<" every byte, so that a count of text since the last "<" never grows
	refused(t, sheetWith(`<!--`+big+`-->`), "damaged")
	refused(t, sheetWith(`<!-- x -->`), "damaged")
	refused(t, sheetWith(`<?target `+big+`?>`), "damaged")
	refused(t, sheetWith(`<!DOCTYPE a [<!ENTITY e "x">]>`), "damaged")
	refused(t, sheetWith(`<?target x?>`), "damaged")
	long := xlsxtest.Text("xl/worksheets/sheet1.xml", `<?xml version="1.0"`+strings.Repeat(" ", 2000)+`?>`+strings.TrimPrefix(sheetOpen, `<?xml version="1.0"?>`)+`</sheetData></worksheet>`)
	refused(t, xlsxtest.Zip(append(xlsxtest.Frame("vInfo"), long, xlsxtest.Strings("VM", 1))...), "damaged")
	theme := xlsxtest.Text("xl/theme/theme1.xml", `<a><!--`+big+`--></a>`)
	refused(t, xlsxtest.Zip(append(xlsxtest.Frame("vInfo"), theme, xlsxtest.HeaderSheet(1), xlsxtest.Strings("VM", 1))...), "xl/theme/theme1.xml")
}

func TestCDATAIsAllowedInASheetUpToAMebibyteAndNoMore(t *testing.T) {
	small := `<row><c t="inlineStr"><is><t><![CDATA[` + strings.Repeat("<a&b>", 20_000) + `]]></t></is></c></row>`
	if err := check(sheetWith(small)); err != nil {
		t.Errorf("a CDATA section of 100 KB: %v", err)
	}
	huge := `<row><c t="inlineStr"><is><t><![CDATA[` + strings.Repeat("<", 4<<20) + `]]></t></is></c></row>`
	refused(t, sheetWith(huge), "damaged")
}

func TestATagWithManyAttributesOrManyNamespaceDeclarationsIsRefused(t *testing.T) {
	var attrs strings.Builder
	for i := 0; i <= xlsxguard.MaxAttributes; i++ {
		fmt.Fprintf(&attrs, ` a%d="v"`, i)
	}
	refused(t, sheetWith(`<row><c`+attrs.String()+`/></row>`), "more than 64 attributes")
	// 40 nested elements of 60 namespace declarations each: 2 400 open at once.
	var nested, ends strings.Builder
	for e := 0; e < 40; e++ {
		nested.WriteString("<n")
		for i := 0; i < 60; i++ {
			fmt.Fprintf(&nested, ` xmlns:p%d="u"`, i)
		}
		nested.WriteString(">")
		ends.WriteString("</n>")
	}
	refused(t, sheetWith(nested.String()+ends.String()), "namespace declarations", "1 000")
	// Namespace declarations are counted while they are open: a hundred siblings of sixty are fine.
	var siblings strings.Builder
	for e := 0; e < 100; e++ {
		siblings.WriteString("<n")
		for i := 0; i < 60; i++ {
			fmt.Fprintf(&siblings, ` xmlns:p%d="u"`, i)
		}
		siblings.WriteString("/>")
	}
	if err := check(sheetWith(siblings.String())); err != nil {
		t.Errorf("100 siblings of 60 declarations: %v", err)
	}
	// A tag over 256 KiB is refused without being read to its end.
	refused(t, sheetWith(`<row><c r="`+strings.Repeat("a", 300<<10)+`"/></row>`), "damaged")
}

// A ">" inside an attribute value is legal XML: it is read, and a value of more than a mebibyte of
// them is a run of text too long, which is refused.
func TestAGreaterThanSignInAnAttributeIsReadAndAHugeRunOfThemIsNot(t *testing.T) {
	if err := check(sheetWith(`<row><c r="a>b" s=">>>>"/></row>`)); err != nil {
		t.Errorf("a > in a value: %v", err)
	}
	refused(t, sheetWith(`<row><c r="`+strings.Repeat(">", 2<<20)+`"/></row>`), "damaged")
	refused(t, sheetWith(`<row><c r="`+strings.Repeat("><", 200<<10)+`"/></row>`), "damaged")
}

func TestADeclaredLatin1OrASCIIEncodingIsReadAndUTF16IsRefused(t *testing.T) {
	latin := xlsxtest.Text("xl/worksheets/sheet1.xml", `<?xml version="1.0" encoding="ISO-8859-1"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData><row><c t="inlineStr"><is><t>caf`+"\xe9"+`</t></is></c></row></sheetData></worksheet>`)
	for _, label := range []string{"ISO-8859-1", "US-ASCII", "windows-1252"} {
		part := xlsxtest.Text("xl/worksheets/sheet1.xml", strings.Replace(partText(latin), "ISO-8859-1", label, 1))
		if err := check(xlsxtest.Zip(append(xlsxtest.Frame("vInfo"), part, xlsxtest.Strings("VM", 1))...)); err != nil {
			t.Errorf("%s: %v", label, err)
		}
	}
	utf16 := xlsxtest.Text("xl/worksheets/sheet1.xml", `<?xml version="1.0" encoding="UTF-16"?><worksheet/>`)
	refused(t, xlsxtest.Zip(append(xlsxtest.Frame("vInfo"), utf16, xlsxtest.Strings("VM", 1))...), "damaged")
}

func partText(p xlsxtest.Part) string {
	var b bytes.Buffer
	_ = p.Write(&b)
	return b.String()
}
