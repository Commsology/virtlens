// Package xlsxtest builds the hostile workbooks that the upload limits are tested
// with, and measures what reading one costs. It is for tests only.
package xlsxtest

import (
	"archive/zip"
	"bufio"
	"bytes"
	"compress/flate"
	"fmt"
	"hash/crc32"
	"io"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/xuri/excelize/v2"
)

// Part is one file of the zip, written by a function so that a part of tens of
// megabytes is never held whole.
type Part struct {
	Name  string
	Write func(w io.Writer) error
}

// Text is a part with fixed content.
func Text(name, content string) Part {
	return Part{name, func(w io.Writer) error { _, err := io.WriteString(w, content); return err }}
}

// Repeat is a part made of head, n copies of unit, then tail.
func Repeat(name, head, unit string, n int, tail string) Part {
	return Part{name, func(w io.Writer) error {
		if _, err := io.WriteString(w, head); err != nil {
			return err
		}
		per := max(1, 65536/max(1, len(unit)))
		block := bytes.Repeat([]byte(unit), per)
		for left := n; left > 0; {
			k := min(left, per)
			if _, err := w.Write(block[:k*len(unit)]); err != nil {
				return err
			}
			left -= k
		}
		_, err := io.WriteString(w, tail)
		return err
	}}
}

// Zip writes the parts as a deflated zip.
func Zip(parts ...Part) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, p := range parts {
		w, err := zw.Create(p.Name)
		if err == nil {
			err = p.Write(w)
		}
		if err != nil {
			panic(err)
		}
	}
	if err := zw.Close(); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

// LyingZip is a zip whose headers say that the part is size bytes once expanded
// when it holds the whole of p.
func LyingZip(declared uint64, p Part, others ...Part) []byte {
	var raw bytes.Buffer
	fw, _ := flate.NewWriter(&raw, flate.BestSpeed)
	crc := crc32.NewIEEE()
	var n uint64
	if err := p.Write(io.MultiWriter(fw, crc, countWriter{&n})); err != nil {
		panic(err)
	}
	_ = fw.Close()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.CreateRaw(&zip.FileHeader{Name: p.Name, Method: zip.Deflate, CRC32: crc.Sum32(), CompressedSize64: uint64(raw.Len()), UncompressedSize64: declared})
	if err == nil {
		_, err = w.Write(raw.Bytes())
	}
	if err != nil {
		panic(err)
	}
	for _, o := range others {
		w, err := zw.Create(o.Name)
		if err == nil {
			err = o.Write(w)
		}
		if err != nil {
			panic(err)
		}
	}
	_ = zw.Close()
	return buf.Bytes()
}

// ZeroBomb is a zip with one part of expanded bytes of zeros, for which the headers state
// the true size. The deflated zeros take about a thousandth of that, so 16 GiB is 16 MB.
// Nothing here holds more than 1 MiB.
func ZeroBomb(name string, expanded int64, others ...Part) []byte {
	const unit = 1 << 20
	var one bytes.Buffer
	fw, _ := flate.NewWriter(&one, flate.BestSpeed)
	_, _ = fw.Write(make([]byte, unit))
	_ = fw.Flush()
	block := append([]byte(nil), one.Bytes()...)
	var raw bytes.Buffer
	for range expanded / unit {
		raw.Write(block)
	}
	tail, _ := flate.NewWriter(&raw, flate.BestSpeed)
	_ = tail.Close()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.CreateRaw(&zip.FileHeader{Name: name, Method: zip.Deflate, CompressedSize64: uint64(raw.Len()), UncompressedSize64: uint64(expanded)})
	if err == nil {
		_, err = w.Write(raw.Bytes())
	}
	if err != nil {
		panic(err)
	}
	for _, o := range others {
		w, err := zw.Create(o.Name)
		if err == nil {
			err = o.Write(w)
		}
		if err != nil {
			panic(err)
		}
	}
	_ = zw.Close()
	return buf.Bytes()
}

type countWriter struct{ n *uint64 }

func (c countWriter) Write(p []byte) (int, error) { *c.n += uint64(len(p)); return len(p), nil }

const (
	contentTypes = `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/></Types>`
	rootRels     = `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`
	sheetHead    = `<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`
	sheetTail    = `</sheetData></worksheet>`
)

// Frame is the parts every workbook has, for sheets of the given names, in order:
// sheet n is xl/worksheets/sheet<n>.xml, which the caller supplies.
func Frame(sheets ...string) []Part {
	var wb, rels bytes.Buffer
	wb.WriteString(`<?xml version="1.0" encoding="UTF-8"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>`)
	rels.WriteString(`<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for i, s := range sheets {
		fmt.Fprintf(&wb, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, s, i+1, i+1)
		fmt.Fprintf(&rels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, i+1, i+1)
	}
	fmt.Fprintf(&rels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings" Target="sharedStrings.xml"/></Relationships>`, len(sheets)+1)
	wb.WriteString(`</sheets></workbook>`)
	return []Part{
		Text("[Content_Types].xml", contentTypes), Text("_rels/.rels", rootRels),
		Text("xl/workbook.xml", wb.String()), Text("xl/_rels/workbook.xml.rels", rels.String()),
	}
}

const sstHead = `<?xml version="1.0" encoding="UTF-8"?><sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`

// Strings is the shared strings part: first, then n tiny entries.
func Strings(first string, n int) Part {
	return Repeat("xl/sharedStrings.xml", sstHead+"<si><t>"+first+"</t></si>", "<si><t>x</t></si>", n, "</sst>")
}

// HeaderSheet is a sheet whose one row has a shared-string cell, so that reading it
// loads the shared strings.
func HeaderSheet(n int) Part {
	return Text(fmt.Sprintf("xl/worksheets/sheet%d.xml", n), sheetHead+`<row r="1"><c r="A1" t="s"><v>0</v></c></row>`+sheetTail)
}

// SharedStringBomb is a workbook whose sheet is named sheet and whose shared strings
// are n entries of 17 bytes each, so 3.5 million entries expand to about 60 MiB and
// compress to a few hundred KiB.
func SharedStringBomb(sheet, first string, n int) []byte {
	return Zip(append(Frame(sheet), Strings(first, n), HeaderSheet(1))...)
}

// Rows is a sheet of n rows, each holding cells cells of the given XML.
func Rows(sheet int, n int, cell string, cells int) Part {
	row := `<row>` + string(bytes.Repeat([]byte(cell), cells)) + `</row>`
	return Repeat(fmt.Sprintf("xl/worksheets/sheet%d.xml", sheet), sheetHead+`<row r="1"><c r="A1" t="s"><v>0</v></c></row>`, row, n, sheetTail)
}

// Nested is a part of head, then n elements nested one in another, then tail. Nothing here
// holds more than a block of it.
func Nested(name, head string, n int, tail string) Part {
	return Part{name, func(w io.Writer) error {
		if _, err := io.WriteString(w, head); err != nil {
			return err
		}
		for _, unit := range []string{"<a>", "</a>"} {
			if err := (Repeat("", "", unit, n, "")).Write(w); err != nil {
				return err
			}
		}
		_, err := io.WriteString(w, tail)
		return err
	}}
}

// NamespaceNest is a part of head, then 99 elements nested in one another, each with perElement
// namespace declarations, then the closing tags and tail.
func NamespaceNest(name, head string, perElement int, tail string) Part {
	return Part{name, func(w io.Writer) error {
		if _, err := io.WriteString(w, head); err != nil {
			return err
		}
		var b bytes.Buffer
		for e := 0; e < 99; e++ {
			b.Reset()
			b.WriteString("<n")
			for i := 0; i < perElement; i++ {
				fmt.Fprintf(&b, ` xmlns:p%d="u"`, i)
			}
			b.WriteString(">")
			if _, err := w.Write(b.Bytes()); err != nil {
				return err
			}
		}
		for e := 0; e < 99; e++ {
			if _, err := io.WriteString(w, "</n>"); err != nil {
				return err
			}
		}
		_, err := io.WriteString(w, tail)
		return err
	}}
}

const bombHead = `<?xml version="1.0"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData><row r="1"><c r="A1" t="s"><v>0</v></c></row>`

func bombSheet(sheet Part, others ...Part) []byte {
	return Zip(append(append(Frame("vInfo"), sheet, Strings("VM", 1)), others...)...)
}

// NestedBomb is a workbook whose sheet has n elements nested in one another.
func NestedBomb(n int) []byte {
	return bombSheet(Nested("xl/worksheets/sheet1.xml", bombHead, n, sheetTail))
}

// CommentBomb is a workbook whose sheet holds a comment of mebibytes MiB.
func CommentBomb(mebibytes int) []byte {
	return bombSheet(Repeat("xl/worksheets/sheet1.xml", bombHead+"<!--", "<", mebibytes<<20, "-->"+sheetTail))
}

// CDATABomb is a workbook whose sheet holds a CDATA section of mebibytes MiB in an inline string.
func CDATABomb(mebibytes int) []byte {
	return bombSheet(Repeat("xl/worksheets/sheet1.xml", bombHead+`<row><c t="inlineStr"><is><t><![CDATA[`, "<", mebibytes<<20, `]]></t></is></c></row>`+sheetTail))
}

// NamespaceBomb is a workbook whose sheet nests 99 elements of perElement namespace declarations each.
func NamespaceBomb(perElement int) []byte {
	return bombSheet(NamespaceNest("xl/worksheets/sheet1.xml", bombHead, perElement, sheetTail))
}

// DuplicateEntryBomb is a workbook with a clean sheet and, after it, a second entry of the
// same name that has n nested elements.
func DuplicateEntryBomb(n int) []byte {
	clean := Text("xl/worksheets/sheet1.xml", bombHead+sheetTail)
	return bombSheet(clean, Nested("xl/worksheets/sheet1.xml", bombHead, n, sheetTail))
}

// Wide is a workbook whose sheet has the given headings and then extraHeads more of them, each
// different, and then rows of data rows, each with cellsPerRow cells: the first two are
// "vm<n>" and "uid<n>", the rest "x". Strings are inline, so they cost no shared string.
func Wide(sheet string, heads []string, extraHeads, rows, cellsPerRow int) []byte {
	part := Part{"xl/worksheets/sheet1.xml", func(w io.Writer) error {
		bw := bufio.NewWriterSize(w, 1<<16)
		put := func(s string) { _, _ = bw.WriteString(s) }
		cell := func(s string) { put(`<c t="inlineStr"><is><t>` + s + `</t></is></c>`) }
		put(sheetHead + `<row>`)
		for _, h := range heads {
			cell(h)
		}
		for i := 0; i < extraHeads; i++ {
			cell("h" + strconv.Itoa(i))
		}
		put(`</row>`)
		for r := 0; r < rows; r++ {
			put(`<row>`)
			for c := 0; c < cellsPerRow; c++ {
				switch c {
				case 0:
					cell("vm" + strconv.Itoa(r))
				case 1:
					cell("uid" + strconv.Itoa(r))
				default:
					cell("x")
				}
			}
			put(`</row>`)
		}
		put(sheetTail)
		return bw.Flush()
	}}
	return Zip(append(Frame(sheet), part, Strings("VM", 1))...)
}

// Changed is a workbook whose sheet has the given headings and then columns more, each of chars
// characters and different, and vms rows with the same UIDs in every such workbook and the
// given value in every other cell.
func Changed(sheet string, heads []string, columns, chars, vms int, value string) []byte {
	return ChangedFilled(sheet, heads, columns, chars, "n", vms, value)
}

// ChangedFilled is Changed with column names made of filler (one character, written as XML) in place of "n".
func ChangedFilled(sheet string, heads []string, columns, chars int, filler string, vms int, value string) []byte {
	part := Part{"xl/worksheets/sheet1.xml", func(w io.Writer) error {
		bw := bufio.NewWriterSize(w, 1<<16)
		put := func(s string) { _, _ = bw.WriteString(s) }
		cell := func(s string) { put(`<c t="inlineStr"><is><t>` + s + `</t></is></c>`) }
		put(sheetHead + `<row>`)
		for _, h := range heads {
			cell(h)
		}
		for i := 0; i < columns-len(heads); i++ {
			name := "c" + strconv.Itoa(i)
			cell(name + strings.Repeat(filler, max(0, chars-len(name))))
		}
		put(`</row>`)
		for r := 0; r < vms; r++ {
			put(`<row>`)
			cell("vm" + strconv.Itoa(r))
			cell("uid" + strconv.Itoa(r))
			for c := 2; c < columns; c++ {
				cell(value)
			}
			put(`</row>`)
		}
		put(sheetTail)
		return bw.Flush()
	}}
	return Zip(append(Frame(sheet), part, Strings("VM", 1))...)
}

// RichLast is a workbook with the given headings and one VM row, whose cell under the last heading is
// a rich-text inline string of runs runs of runBytes bytes each (the byte fill, repeated), every other
// cell being the VM's name and UID. No single run is long; the cell is runs times as long.
func RichLast(sheet string, heads []string, runs, runBytes int, fill byte) []byte {
	part := Part{"xl/worksheets/sheet1.xml", func(w io.Writer) error {
		bw := bufio.NewWriterSize(w, 1<<16)
		put := func(s string) { _, _ = bw.WriteString(s) }
		put(sheetHead + `<row>`)
		for _, h := range heads {
			put(`<c t="inlineStr"><is><t>` + h + `</t></is></c>`)
		}
		put(`</row><row><c t="inlineStr"><is><t>vm0</t></is></c><c t="inlineStr"><is><t>uid0</t></is></c>`)
		for i := 2; i < len(heads)-1; i++ {
			put(`<c t="inlineStr"><is><t>v</t></is></c>`)
		}
		put(`<c t="inlineStr"><is>`)
		run := `<r><t>` + strings.Repeat(string(fill), runBytes) + `</t></r>`
		for i := 0; i < runs; i++ {
			put(run)
		}
		put(`</is></c></row>` + sheetTail)
		return bw.Flush()
	}}
	return Zip(append(Frame(sheet), part, Strings("VM", 1))...)
}

// Texty is a workbook of vms VMs and columns columns (the headings first). The first longNames of the other
// columns are named with nameChars characters of filler (one character, written as XML), the others
// are short; every cell is the tail, and in the first longRows rows the first longCols other columns
// hold valueChars characters of filler before it. It is the worst case for a book's text: many
// characters that are several bytes in the JSON the reader sends back.
func Texty(sheet string, heads []string, columns, vms, longNames, nameChars, longRows, longCols, valueChars int, filler, tail string) []byte {
	part := Part{"xl/worksheets/sheet1.xml", func(w io.Writer) error {
		bw := bufio.NewWriterSize(w, 1<<16)
		put := func(s string) { _, _ = bw.WriteString(s) }
		cell := func(s string) { put(`<c t="inlineStr"><is><t>` + s + `</t></is></c>`) }
		put(sheetHead + `<row>`)
		for _, h := range heads {
			cell(h)
		}
		for i := 0; i < columns-len(heads); i++ {
			name := "c" + strconv.Itoa(i)
			if i < longNames {
				name += strings.Repeat(filler, max(0, nameChars-len(name)))
			}
			cell(name)
		}
		put(`</row>`)
		long := strings.Repeat(filler, valueChars-1) + tail
		for r := 0; r < vms; r++ {
			put(`<row>`)
			cell("vm" + strconv.Itoa(r))
			cell("uid" + strconv.Itoa(r))
			for c := 2; c < columns; c++ {
				if r < longRows && c-2 < longCols {
					cell(long)
				} else {
					cell(tail)
				}
			}
			put(`</row>`)
		}
		put(sheetTail)
		return bw.Flush()
	}}
	return Zip(append(Frame(sheet), part, Strings("VM", 1))...)
}

// Duplicated is a workbook of vms rows whose UIDs each appear twice.
func Duplicated(sheet string, heads []string, vms int) []byte {
	part := Part{"xl/worksheets/sheet1.xml", func(w io.Writer) error {
		bw := bufio.NewWriterSize(w, 1<<16)
		put := func(s string) { _, _ = bw.WriteString(s) }
		cell := func(s string) { put(`<c t="inlineStr"><is><t>` + s + `</t></is></c>`) }
		put(sheetHead + `<row>`)
		for _, h := range heads {
			cell(h)
		}
		put(`</row>`)
		for r := 0; r < 2*vms; r++ {
			put(`<row>`)
			cell("vm" + strconv.Itoa(r))
			cell("uid" + strconv.Itoa(r/2))
			put(`</row>`)
		}
		put(sheetTail)
		return bw.Flush()
	}}
	return Zip(append(Frame(sheet), part, Strings("VM", 1))...)
}

// Sample is what Measure reports.
type Sample struct {
	Took time.Duration
	// Peak is the most heap in use, above what was in use before, seen while fn ran.
	Peak uint64
}

// Measure runs fn and reports its time and its peak heap, sampled every millisecond.
// The heap counts garbage not yet collected, so it is what the process would hold.
func Measure(fn func()) Sample {
	runtime.GC()
	var base runtime.MemStats
	runtime.ReadMemStats(&base)
	var peak uint64
	stop, done := make(chan struct{}), sync.WaitGroup{}
	done.Add(1)
	go func() {
		defer done.Done()
		var m runtime.MemStats
		for {
			runtime.ReadMemStats(&m)
			peak = max(peak, m.HeapAlloc)
			select {
			case <-stop:
				return
			case <-time.After(time.Millisecond):
			}
		}
	}()
	start := time.Now()
	fn()
	took := time.Since(start)
	close(stop)
	done.Wait()
	return Sample{Took: took, Peak: peak - min(peak, base.HeapAlloc)}
}

// Shape says how large a workbook RVToolsLike writes.
type Shape struct {
	VMs int
	// Cols, Unique and PerVM are, for each sheet, its columns, the strings of a row that
	// no other row shares, and its rows for each VM.
	Sheets []SheetShape
}

// SheetShape is one sheet of a Shape.
type SheetShape struct {
	Name                string
	Cols, Unique, PerVM int
	// Heads are the headings of the first columns; the rest are "Heading n".
	Heads []string
}

// RVToolsShape is a large RVTools export of vms VMs, written to be harder on memory
// than a real one: about 45 strings per VM that no other VM shares, where a real file
// shares most of its values.
func RVToolsShape(vms int) Shape {
	return Shape{VMs: vms, Sheets: []SheetShape{
		{Name: "vInfo", Cols: 24, Unique: 14, PerVM: 1}, {Name: "vCPU", Cols: 8, PerVM: 1}, {Name: "vMemory", Cols: 6, PerVM: 1},
		{Name: "vDisk", Cols: 10, Unique: 4, PerVM: 2}, {Name: "vPartition", Cols: 6, Unique: 3, PerVM: 2},
		{Name: "vNetwork", Cols: 8, Unique: 3, PerVM: 2}, {Name: "vFileInfo", Cols: 4, Unique: 3, PerVM: 2}, {Name: "vTools", Cols: 5, Unique: 2, PerVM: 1},
	}}
}

// Build writes the shape as a workbook with shared strings, as Excel does, and says
// how many shared strings and cells it has.
func (sh Shape) Build() (data []byte, strs, cells int) {
	index := map[string]int{}
	var order []string
	str := func(v string) int {
		i, ok := index[v]
		if !ok {
			i = len(order)
			index[v] = i
			order = append(order, v)
		}
		return i
	}
	var names []string
	var parts []Part
	for n, s := range sh.Sheets {
		names = append(names, s.Name)
		var b bytes.Buffer
		b.WriteString(sheetHead)
		row := 0
		put := func(cs func(c int) (string, float64, bool)) {
			row++
			fmt.Fprintf(&b, `<row r="%d">`, row)
			for c := 0; c < s.Cols; c++ {
				ref, _ := excelize.CoordinatesToCellName(c+1, row)
				text, num, isText := cs(c)
				cells++
				if isText {
					fmt.Fprintf(&b, `<c r="%s" t="s"><v>%d</v></c>`, ref, str(text))
				} else {
					fmt.Fprintf(&b, `<c r="%s"><v>%g</v></c>`, ref, num)
				}
			}
			b.WriteString(`</row>`)
		}
		put(func(c int) (string, float64, bool) {
			if c < len(s.Heads) {
				return s.Heads[c], 0, true
			}
			if c == 0 {
				return "VM", 0, true
			}
			return fmt.Sprintf("Heading %d", c), 0, true
		})
		for v := 0; v < sh.VMs; v++ {
			for r := 0; r < s.PerVM; r++ {
				put(func(c int) (string, float64, bool) {
					switch {
					case c == 0:
						return fmt.Sprintf("vm-%06d", v), 0, true
					case c <= s.Unique:
						return fmt.Sprintf("%s-%d-%d-%d-value", s.Name, c, v, r), 0, true
					case c%3 == 0:
						return "", float64(v%97 + c), false
					default:
						return fmt.Sprintf("shared %d", c%7), 0, true
					}
				})
			}
		}
		b.WriteString(sheetTail)
		parts = append(parts, Text(fmt.Sprintf("xl/worksheets/sheet%d.xml", n+1), b.String()))
	}
	var sst bytes.Buffer
	sst.WriteString(sstHead)
	for _, v := range order {
		sst.WriteString("<si><t>" + v + "</t></si>")
	}
	sst.WriteString("</sst>")
	parts = append(parts, Text("xl/sharedStrings.xml", sst.String()))
	return Zip(append(Frame(names...), parts...)...), len(order), cells
}

// Dense is a workbook of strs shared strings of 50 characters (the first ones are the
// headings, which the sheet's first row uses), with the sheet named sheet and zeros to
// bring it to about expanded bytes once expanded: what the library holds for it is the
// expanded bytes and the strings. The sheet's other rows are cells cells of a shared string.
func Dense(sheet string, heads []string, strs int, cells int, expanded int64) []byte {
	var sst bytes.Buffer
	sst.WriteString(sstHead)
	for _, h := range heads {
		sst.WriteString("<si><t>" + h + "</t></si>")
	}
	body := strings.Repeat("x", 50)
	for i := len(heads); i < strs; i++ {
		sst.WriteString("<si><t>" + body + "</t></si>")
	}
	sst.WriteString("</sst>")
	var row bytes.Buffer
	row.WriteString(sheetHead + `<row r="1">`)
	for i := range heads {
		ref, _ := excelize.CoordinatesToCellName(i+1, 1)
		fmt.Fprintf(&row, `<c r="%s" t="s"><v>%d</v></c>`, ref, i)
	}
	row.WriteString(`</row>`)
	const perRow = 40
	unit := `<row>` + strings.Repeat(`<c t="s"><v>1</v></c>`, perRow) + `</row>`
	body2 := Repeat("xl/worksheets/sheet1.xml", row.String(), unit, cells/perRow, sheetTail)
	var sheetLen int64
	_ = body2.Write(sizeWriter{&sheetLen})
	pad := max(0, expanded-int64(sst.Len())-sheetLen)
	return Zip(append(Frame(sheet), Text("xl/sharedStrings.xml", sst.String()), body2, Repeat("xl/media/pad.bin", "", "\x00", int(pad), ""))...)
}

type sizeWriter struct{ n *int64 }

func (w sizeWriter) Write(p []byte) (int, error) { *w.n += int64(len(p)); return len(p), nil }
