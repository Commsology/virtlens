// Package xlsxguard refuses a workbook that would take too much memory to read, before
// the spreadsheet library is given it. The library holds one object for each shared
// string and reads every part whole, so a file of a few hundred KiB can expand to
// gigabytes. The check reads each part that can fan out with a streaming decoder,
// keeps nothing, counts what the library would hold, and stops at the first limit.
package xlsxguard

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"
	"unicode/utf8"
)

// Refusal is an error whose text is written for the person who uploaded the file:
// a sentence with a capital letter and a full stop.
type Refusal string

func (r Refusal) Error() string { return string(r) }

// What a workbook may hold. They follow from the memory the upload slot may use (see
// docs/manual/limits-and-sizing.md): the library keeps every part expanded in memory and
// holds about 350 bytes for each shared string, and the check refuses a file whose
// expanded bytes and strings together would need more than MaxEstimate.
const (
	// MaxAttributes is the most attributes, namespace declarations included, on one element; MaxNamespaces the most namespace declarations open at once.
	MaxAttributes = 64
	MaxNamespaces = 1000
	// MaxRunsPerCell is the most text runs in the inline string of one cell: Excel holds at
	// most 32 767 characters in a cell.
	MaxRunsPerCell = 32_768
	// MaxStrings is the most shared strings, with the rich-text and phonetic runs in them,
	// in the shared strings part.
	MaxStrings = 750_000
	// MaxRows is the most rows in one sheet: two and a half times the 100 000 that the
	// migration check and the workbook comparison read from a sheet, so that a sheet they
	// do not read (vFileInfo of a large export) is not refused. A row costs time, not memory.
	MaxRows = 250_000
	// MaxCells is the most cells in one sheet. A sheet is read a row at a time, but the
	// workbook comparison keeps every cell of the one sheet it reads.
	MaxCells = 4_000_000
	// MaxSheets is the most sheets (a VirtLens workbook has about forty).
	MaxSheets = 200
	// MaxParts is the most parts in the zip (a workbook of 200 sheets has about 220).
	MaxParts = 1000
	// MaxDepth is the most elements nested in one another in any part. A sheet nests 7
	// deep, and the deepest part of a VirtLens export or an RVTools-style file, measured,
	// 8; the library holds each open element, so a part of millions of nested elements
	// took 2 GiB.
	MaxDepth = 100
	// MaxSheetElements and MaxStringsElements are the most elements of any name in one
	// sheet and in the shared strings: three for each cell the sheet may have, and four
	// for each string.
	MaxSheetElements   = 12_000_000
	MaxStringsElements = 3_000_000
	// MaxOtherElements is the most XML elements in one part that is neither a sheet nor
	// the shared strings: styles, the workbook, relationships. Excel allows 64 000 cell
	// formats, so a real styles part has under 300 000 elements.
	MaxOtherElements = 500_000
	// MaxDefinedNames is the most defined names in the workbook part; neither VirtLens nor
	// RVTools writes any.
	MaxDefinedNames = 20_000
	// MaxExpanded is the most all parts may hold once expanded, counted from the bytes
	// read and not from the sizes the zip headers state.
	MaxExpanded = 256 << 20
	// MaxEstimate is the most memory, in bytes, that reading the workbook may need: its
	// expanded bytes counted ExpandedPercent per cent, plus BytesPerString for each shared
	// string. A file under every other limit is refused when the two together pass it.
	MaxEstimate = 445 << 20
	// ExpandedPercent is what reading costs for each expanded byte, measured as 1.0 times for
	// one file and up to 2.4 times for the two files of a comparison (the library holds each part,
	// and the first workbook is kept while the second is read).
	ExpandedPercent = 240
	// BytesPerString is what the library holds for one shared string, measured.
	BytesPerString = 380
	// DefaultTime is how long the check may take. Reading a workbook at the limit takes
	// about two seconds on one free core; the time allows for a pod that is held to one
	// core while it does other work, and is well under the two minutes an upload may take.
	DefaultTime = 60 * time.Second
	// maxTextRun is the most bytes of text between two elements, or in a CDATA section, that
	// any part may have: Excel holds at most 32 767 characters in a cell.
	maxTextRun = 1 << 20
)

const (
	// ErrExpanded is the refusal for a workbook that expands to more than MaxExpanded.
	ErrExpanded Refusal = "The workbook is larger than 256 MiB once expanded, which is more than VirtLens reads."
	// ErrNotWorkbook is the refusal for a file that is not a zip.
	ErrNotWorkbook Refusal = "The file is not an Excel workbook (.xlsx)."
	// ErrDamaged is the refusal for a sheet or shared-strings part that is not well-formed UTF-8 XML.
	ErrDamaged Refusal = "A sheet of the workbook is cut short or damaged, so VirtLens cannot tell which VMs it lists. Export the workbook again."

	shrink = " Export fewer sheets, or one vCenter or cluster at a time."
)

// Check refuses the workbook if it holds more than the limits allow, within DefaultTime.
// It is a variable so that a test can switch the check off, to show that the process that
// reads a workbook is a safety net by itself; nothing else assigns it.
var Check = func(data []byte) error { return CheckWithin(data, DefaultTime) }

// CheckWithin is Check with its own time limit.
func CheckWithin(data []byte, limit time.Duration) error {
	c := &checker{deadline: time.Now().Add(limit), sheets: map[string]bool{}}
	return c.run(data)
}

type checker struct {
	deadline time.Time
	tokens   int
	expanded int64           // bytes read from the parts so far
	strings  int             // shared strings and inline strings so far, in all parts
	sheets   map[string]bool // parts the workbook's relationships say are sheets
	sstPart  string          // the part they say holds the shared strings
	read     map[string]bool // parts already read
	cellText int             // bytes of text in the cell or shared string being read
}

// estimate is what the library would hold for what has been counted so far.
func (c *checker) estimate() int64 {
	return c.expanded*ExpandedPercent/100 + int64(c.strings)*BytesPerString
}

func (c *checker) tooLarge() error {
	return Refusal(fmt.Sprintf("The workbook is too large to read: it is %d MiB once expanded and holds %s shared strings, which together need about %d MiB to read, more than the %d MiB that VirtLens allows for one file.%s",
		c.expanded>>20, number(c.strings), c.estimate()>>20, MaxEstimate>>20, shrink))
}

func (c *checker) run(data []byte) error {
	if err := countParts(data); err != nil {
		return err
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return ErrNotWorkbook
	}
	if len(zr.File) > MaxParts {
		return tooManyParts()
	}
	// The sizes the headers state are a quick way to refuse an honest file that is too
	// large, without reading it. They are not trusted to accept one: the bytes really
	// read are counted as well, below.
	var stated uint64
	byName := map[string]*zip.File{}
	for _, f := range zr.File {
		if stated += f.UncompressedSize64; f.UncompressedSize64 > MaxExpanded || stated > MaxExpanded {
			return ErrExpanded
		}
		if byName[f.Name] != nil {
			return Refusal("The workbook has two parts with the same name, which a real workbook never has, so VirtLens cannot tell which to read.")
		}
		byName[f.Name] = f
	}
	c.read = map[string]bool{}
	// The workbook's own parts come first: they say which part is a sheet.
	for _, name := range []string{"xl/_rels/workbook.xml.rels", "xl/workbook.xml"} {
		if f := byName[name]; f != nil {
			if err := c.part(f, xmlPart, c.workbookReader(name)); err != nil {
				return err
			}
		}
	}
	sheetParts := 0
	for _, f := range zr.File {
		if c.read[f.Name] {
			continue
		}
		k := c.kindOf(f.Name)
		if k == sheetPart {
			if sheetParts++; sheetParts > MaxSheets {
				return tooManySheets()
			}
		}
		if err := c.part(f, k, nil); err != nil {
			return err
		}
	}
	if c.estimate() > MaxEstimate {
		return c.tooLarge()
	}
	return nil
}

type kind int

const (
	otherPart    kind = iota // read only for its size
	xmlPart                  // a part of the workbook: well-formed XML, or refused
	looseXMLPart             // a part nothing reads (properties, custom XML): XML, but not refused when it is not well formed
	sheetPart
	stringsPart
)

func (c *checker) kindOf(name string) kind {
	switch {
	case c.sheets[name] || strings.HasPrefix(name, "xl/worksheets/") && strings.HasSuffix(name, ".xml"):
		return sheetPart
	case name == c.sstPart || name == "xl/sharedStrings.xml":
		return stringsPart
	case strings.HasPrefix(name, "docProps/") || strings.HasPrefix(name, "customXml/"):
		return looseXMLPart
	case strings.HasSuffix(name, ".xml") || strings.HasSuffix(name, ".rels"):
		return xmlPart
	}
	return otherPart
}

// workbookReader notes, in the workbook's relationships, which part is each sheet and
// which holds the shared strings, and refuses two sheets that are one part, which the
// workbook part (two sheets with one relationship) or the relationships (two
// relationships with one target) can say.
func (c *checker) workbookReader(name string) func(xml.StartElement) error {
	seenID := map[string]bool{}
	return func(s xml.StartElement) error {
		attr := func(local string) string {
			for _, a := range s.Attr {
				if a.Name.Local == local {
					return a.Value
				}
			}
			return ""
		}
		switch {
		case name == "xl/workbook.xml" && s.Name.Local == "sheet":
			if id := attr("id"); id != "" {
				if seenID[id] {
					return sameSheet()
				}
				seenID[id] = true
			}
		case s.Name.Local == "Relationship" && attr("TargetMode") != "External":
			target := attr("Target")
			target = strings.TrimPrefix(path.Clean("/xl/"+target), "/")
			if strings.HasPrefix(attr("Target"), "/") {
				target = strings.TrimPrefix(path.Clean(attr("Target")), "/")
			}
			switch {
			case strings.HasSuffix(attr("Type"), "/worksheet"):
				if c.sheets[target] {
					return sameSheet()
				}
				c.sheets[target] = true
			case strings.HasSuffix(attr("Type"), "/sharedStrings"):
				c.sstPart = target
			}
		}
		return nil
	}
}

func sameSheet() error {
	return Refusal("The workbook has two sheets that are the same part of the file, which a real workbook never has.")
}

func tooManyParts() error {
	return Refusal(fmt.Sprintf("The workbook has more than %s parts, which a real workbook never has.", number(MaxParts)))
}

func tooManySheets() error {
	return Refusal(fmt.Sprintf("The workbook has more than %d sheets, which is more than a VirtLens workbook has.", MaxSheets))
}

// number writes n with a space between thousands, as the pages of VirtLens do.
func number(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + " " + s[i:]
	}
	return s
}

// countParts counts the entries of the zip's central directory itself, before the zip
// library lists them: the library holds an object for each, and trusts a 16-bit count
// in the end record that a file can understate.
func countParts(data []byte) error {
	const eocd, header = 0x06054b50, 0x02014b50
	tail := data[max(0, len(data)-(65535+22)):]
	for i := len(tail) - 22; i >= 0; i-- {
		if binary.LittleEndian.Uint32(tail[i:]) != eocd {
			continue
		}
		total := binary.LittleEndian.Uint16(tail[i+10:])
		offset := binary.LittleEndian.Uint32(tail[i+16:])
		if total == 0xFFFF || offset == 0xFFFFFFFF {
			return tooManyParts()
		}
		n, pos := 0, int64(offset)
		for pos+46 <= int64(len(data)) && binary.LittleEndian.Uint32(data[pos:]) == header {
			if n++; n > MaxParts {
				return tooManyParts()
			}
			pos += 46 + int64(binary.LittleEndian.Uint16(data[pos+28:])) + int64(binary.LittleEndian.Uint16(data[pos+30:])) + int64(binary.LittleEndian.Uint16(data[pos+32:]))
		}
		return nil
	}
	return ErrNotWorkbook
}

// part reads one part of the zip: a sheet, the shared strings or another XML part as
// XML, counting what it holds, and every other part only for its size. extra, when it is
// set, is given every start element as well.
func (c *checker) part(f *zip.File, k kind, extra func(xml.StartElement) error) error {
	c.read[f.Name] = true
	rc, err := f.Open()
	if err != nil {
		return damaged(k, f.Name, err)
	}
	defer func() { _ = rc.Close() }()
	remaining := MaxExpanded - c.expanded
	cr := &countingReader{r: io.LimitReader(rc, remaining+1), maxRun: maxTextRun}
	var scanErr error
	switch k {
	case sheetPart:
		scanErr = c.scan(cr, MaxSheetElements, f.Name, true, sheetCounter(c, f.Name))
	case stringsPart:
		scanErr = c.scan(cr, MaxStringsElements, f.Name, true, c.sharedStrings)
	case xmlPart, looseXMLPart:
		count := otherCounter(f.Name)
		if extra != nil {
			inner := count
			count = func(s xml.StartElement) error {
				if err := inner(s); err != nil {
					return err
				}
				return extra(s)
			}
		}
		scanErr = c.scan(cr, MaxOtherElements, f.Name, false, count)
	}
	if refusal := (Refusal("")); errors.As(scanErr, &refusal) && scanErr != errMalformed {
		return scanErr
	}
	// Bytes the scan did not read are read here, so that the real size is counted.
	cr.maxRun = 0
	_, copyErr := io.Copy(io.Discard, cr)
	if c.expanded += cr.n; cr.n > remaining {
		return ErrExpanded
	}
	if c.estimate() > MaxEstimate {
		return c.tooLarge()
	}
	if copyErr == nil && k != looseXMLPart {
		copyErr = scanErr
	}
	return damaged(k, f.Name, copyErr)
}

// damaged is the refusal for a part that could not be read: a zip header that states
// a size the part does not have, a bad checksum, or a part that is not well-formed UTF-8
// XML (or has a run of text or an attribute over 1 MiB). A part nothing reads, such as
// the document properties, is let through when it is not well formed.
func damaged(k kind, name string, err error) error {
	switch {
	case err == nil:
		return nil
	case k == sheetPart || k == stringsPart:
		return ErrDamaged
	}
	return Refusal("The workbook is damaged: its part " + name + " cannot be read. Export the workbook again.")
}

// errMalformed is what a scan of a part that is not well-formed UTF-8 XML returns.
var errMalformed = Refusal("malformed")

// scan gives each start element of the part to count, which returns a refusal when a
// limit is passed, and refuses a part nested deeper than MaxDepth or with more than
// maxElements elements. When cellText is set it also refuses a cell, or a shared string, whose runs of
// text come to more than maxTextRun in all. It keeps nothing.
func (c *checker) scan(r *countingReader, maxElements int, name string, cellText bool, count func(xml.StartElement) error) error {
	dec := xml.NewDecoder(r)
	dec.Strict = false
	dec.CharsetReader = charsetReader
	depth, elements := 0, 0
	declared := []int{}   // namespace declarations of each open element
	open := 0             // and in all
	var tooMuchText error // set by the text that took a cell over its limit, and given on the next token: a single run over the
	// limit makes the reader fail first, and that is the part being damaged
	for {
		tok, err := dec.RawToken()
		if err == io.EOF {
			return tooMuchText
		}
		if err != nil {
			return errMalformed
		}
		if tooMuchText != nil {
			return tooMuchText
		}
		if c.tokens++; c.tokens%1024 == 0 && time.Now().After(c.deadline) {
			return Refusal("Checking the workbook took too long, so VirtLens did not read it." + shrink)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if depth++; depth > MaxDepth {
				return Refusal(fmt.Sprintf("The part %s of the workbook has elements nested more than %d deep, which a real workbook never has.", name, MaxDepth))
			}
			if elements++; elements > maxElements {
				return Refusal(fmt.Sprintf("The part %s of the workbook has more than %s elements, which a real workbook never has.", name, number(maxElements)))
			}
			if len(t.Attr) > MaxAttributes {
				return Refusal(fmt.Sprintf("The part %s of the workbook has an element with more than %d attributes, which a real workbook never has.", name, MaxAttributes))
			}
			n := 0
			for _, a := range t.Attr {
				if a.Name.Space == "xmlns" || a.Name.Space == "" && a.Name.Local == "xmlns" {
					n++
				}
			}
			declared, open = append(declared, n), open+n
			if open > MaxNamespaces {
				return Refusal(fmt.Sprintf("The part %s of the workbook has more than %s namespace declarations open at once, which a real workbook never has.", name, number(MaxNamespaces)))
			}
			if err := count(t); err != nil {
				return err
			}
		case xml.CharData:
			if c.cellText += len(t); cellText && c.cellText > maxTextRun {
				tooMuchText = Refusal(fmt.Sprintf("The part %s of the workbook has a cell with more than 1 MiB of text, which a real workbook never has.", name))
			}
		case xml.EndElement:
			depth--
			if len(declared) > 0 {
				open -= declared[len(declared)-1]
				declared = declared[:len(declared)-1]
			}
		}
	}
}

func (c *checker) addString() error {
	if c.strings++; c.strings > MaxStrings {
		return Refusal(fmt.Sprintf("The workbook has more than %s shared strings (text values), which is more than VirtLens reads.%s", number(MaxStrings), shrink))
	}
	if c.estimate() > MaxEstimate {
		return c.tooLarge()
	}
	return nil
}

// sharedStrings counts the strings of the shared strings part: each entry, and each
// rich-text or phonetic run in it, is an object in the library.
func (c *checker) sharedStrings(s xml.StartElement) error {
	switch s.Name.Local {
	case "si", "r", "rPh":
		if s.Name.Local == "si" {
			c.cellText = 0
		}
		return c.addString()
	}
	return nil
}

// sheetCounter counts the rows, cells and the text runs of an inline string in one cell
// of one sheet. An inline string is not an object the library keeps: the sheet is read a
// row at a time, so it costs what its cell costs, and the cell limit bounds it.
// The counts of each sheet start from nothing.
func sheetCounter(c *checker, name string) func(xml.StartElement) error {
	rows, cells, runs := 0, 0, 0
	return func(s xml.StartElement) error {
		switch s.Name.Local {
		case "row":
			if rows++; rows > MaxRows {
				return Refusal(fmt.Sprintf("The sheet %s has more than %s rows, which is more than VirtLens reads.%s", sheetLabel(name), number(MaxRows), shrink))
			}
		case "c":
			runs, c.cellText = 0, 0
			if cells++; cells > MaxCells {
				return Refusal(fmt.Sprintf("The sheet %s has more than %s cells, which is more than VirtLens reads.%s", sheetLabel(name), number(MaxCells), shrink))
			}
		case "r":
			if runs++; runs > MaxRunsPerCell {
				return Refusal(fmt.Sprintf("The sheet %s has a cell of more than %s text runs, which a real workbook never has.", sheetLabel(name), number(MaxRunsPerCell)))
			}
		}
		return nil
	}
}

// sheetLabel names a sheet part as the person would not know it: by its number, or by
// its name in the file.
func sheetLabel(part string) string {
	if n := strings.TrimSuffix(strings.TrimPrefix(part, "xl/worksheets/sheet"), ".xml"); n != part {
		return "number " + n
	}
	return part
}

// otherCounter counts the elements of a part that is neither a sheet nor the shared
// strings, the sheets listed in the workbook part and its defined names.
func otherCounter(name string) func(xml.StartElement) error {
	elements, sheets, names := 0, 0, 0
	return func(s xml.StartElement) error {
		if elements++; elements > MaxOtherElements {
			return Refusal(fmt.Sprintf("The part %s of the workbook has more than %s elements, which a real workbook never has.", name, number(MaxOtherElements)))
		}
		if name != "xl/workbook.xml" {
			return nil
		}
		switch s.Name.Local {
		case "sheet":
			if sheets++; sheets > MaxSheets {
				return tooManySheets()
			}
		case "definedName":
			if names++; names > MaxDefinedNames {
				return Refusal(fmt.Sprintf("The workbook has more than %s defined names, which a real workbook never has.", number(MaxDefinedNames)))
			}
		}
		return nil
	}
}

// countingReader counts the bytes read. While maxRun is set it also follows the XML as it
// goes by, byte by byte, and fails the read when something the decoder would hold whole
// in memory is too long, or is not allowed: a run of text over maxTextRun, a CDATA section
// over maxTextRun, a tag (its attributes included) over maxTag, and any
// comment, document type declaration or processing instruction other than the XML
// declaration at the start. The decoder reads a whole token before it gives it out, so
// the check cannot wait for it. A ">" inside an attribute value ends the tag for this
// count, and the rest of the value counts as text; a "<" in a value the decoder refuses.
type countingReader struct {
	r      io.Reader
	n      int64
	maxRun int

	state scanState
	run   int    // bytes of the text, tag or CDATA section so far
	bang  []byte // the bytes after "<!" until it is known what they open
	prev  [2]byte
	ltPos int64 // where the last "<" was
}

type scanState int

const (
	inText scanState = iota
	afterLt
	inTag
	inBang
	inCDATA
	inDeclaration
)

var errConstruct = errors.New("construct not allowed or too long")

// maxTag is the most bytes one tag may have: an element with 64 attributes of 4 KiB.
const maxTag = 256 << 10

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	base := c.n
	c.n += int64(n)
	if c.maxRun > 0 {
		for i, b := range p[:n] {
			if c.step(b, base+int64(i)) {
				return i, errConstruct
			}
		}
	}
	return n, err
}

// step follows one byte; it reports true when the byte is not allowed.
func (c *countingReader) step(b byte, pos int64) (bad bool) {
	switch c.state {
	case inText:
		if b == '<' {
			c.state, c.ltPos, c.run = afterLt, pos, 0
		} else if c.run++; c.run > c.maxRun {
			return true
		}
	case afterLt:
		switch b {
		case '?':
			if c.ltPos > 4 { // only the declaration, at the start (after a byte order mark)
				return true
			}
			c.state, c.run, c.prev = inDeclaration, 0, [2]byte{}
		case '!':
			c.state, c.bang = inBang, c.bang[:0]
		default:
			c.state, c.run = inTag, 2
			return c.inTag(b)
		}
	case inDeclaration:
		if c.run++; c.run > 1024 {
			return true
		}
		if c.prev[0] == '?' && b == '>' {
			c.state, c.run = inText, 0
		}
		c.prev[0] = b
	case inBang:
		c.bang = append(c.bang, b)
		const cdata = "[CDATA["
		if len(c.bang) == len(cdata) && string(c.bang) == cdata {
			c.state, c.run, c.prev = inCDATA, 0, [2]byte{}
		} else if b != cdata[len(c.bang)-1] || len(c.bang) > len(cdata) {
			return true // a comment (<!--) or a declaration (<!DOCTYPE): never allowed
		}
	case inCDATA:
		if c.run++; c.run > c.maxRun {
			return true
		}
		if c.prev[0] == ']' && c.prev[1] == ']' && b == '>' {
			c.state, c.run = inText, 0
		}
		c.prev[0], c.prev[1] = c.prev[1], b
	case inTag:
		return c.inTag(b)
	}
	return false
}

func (c *countingReader) inTag(b byte) bool {
	if c.run++; c.run > maxTag {
		return true
	}
	if b == '>' {
		c.state, c.run = inText, 0
	}
	return false
}

// latin1 reads text in a single-byte encoding as UTF-8, one character for each byte; the
// check counts elements and bytes, so the few characters that Windows-1252 puts apart
// from ISO-8859-1 do not matter.
type latin1 struct{ r io.Reader }

func (l latin1) Read(p []byte) (int, error) {
	if len(p) < 2 {
		return 0, io.ErrShortBuffer
	}
	buf := make([]byte, len(p)/2)
	n, err := l.r.Read(buf)
	out := 0
	for _, b := range buf[:n] {
		out += utf8.EncodeRune(p[out:], rune(b))
	}
	return out, err
}

// charsetReader gives the decoder a reader for the encodings that a workbook may declare.
// UTF-16 and the rest are refused.
func charsetReader(label string, in io.Reader) (io.Reader, error) {
	switch strings.ToLower(label) {
	case "iso-8859-1", "latin1", "latin-1", "us-ascii", "ascii", "windows-1252", "cp1252":
		return latin1{in}, nil
	}
	return nil, errMalformed
}
