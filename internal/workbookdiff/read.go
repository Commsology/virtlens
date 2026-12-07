package workbookdiff

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"io"
	"os"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/neil1taylor/virtlens/internal/export"
	"github.com/neil1taylor/virtlens/internal/tables"
	"github.com/neil1taylor/virtlens/internal/xlsxguard"
)

// problem is an error whose text is written for the person who gave the file, so
// it is a sentence, with a capital letter and a full stop.
type problem string

func (p problem) Error() string { return string(p) }

const (
	// maxUnzipped bounds what a workbook may expand to in all and in any one part. It
	// is also the per-part limit: excelize writes any larger part to a temporary file,
	// and nothing here may reach the disk.
	maxUnzipped = xlsxguard.MaxExpanded
	// maxSheetRows is the most rows read from any one sheet; maxSheets the most sheets
	// a workbook may have (a VirtLens workbook has about forty).
	maxSheetRows = 100000
	maxSheets    = 200
	// MaxColumns is the most cells in one row of the Virtual machines or Issues sheet (a VirtLens
	// workbook has about a hundred columns), and MaxBookCells the most cells the VM sheet may
	// hold in all: 10 000 VMs of 120 columns. A book is sent between processes and decoded
	// again, and many small strings are several times larger decoded than sent.
	MaxColumns   = 2000
	MaxBookCells = 1_200_000
	// maxIssuesKept is how many rows of the Issues sheet a book keeps; it counts them all.
	maxIssuesKept = 20
)

// Book is the Virtual machines sheet of one workbook, and its Issues sheet.
type Book struct {
	Cluster, ClusterUID string // "" when the workbook does not say
	Headings            []string
	NoUID               int // rows with no UID: not compared
	Issues              []Issue
	IssueCount          int

	cells                  int // cells of the rows kept
	rows                   [][]string
	col                    map[string]int
	uidCol, nameCol, nsCol int
}

// bookJSON is a Book as it is sent between processes: the unexported parts, too.
type bookJSON struct {
	Cluster, ClusterUID string
	Headings            []string
	NoUID               int
	Issues              []Issue
	IssueCount          int
	Rows                [][]string
	Col                 map[string]int
	UIDCol, NameCol     int
	NSCol               int
}

// MarshalJSON sends the whole book, so that another process can compare it. "<", ">" and "&" are written
// as themselves: as escapes they are six bytes each, and the reply of a child is limited in bytes.
func (b *Book) MarshalJSON() ([]byte, error) {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(bookJSON{b.Cluster, b.ClusterUID, b.Headings, b.NoUID, b.Issues, b.IssueCount, b.rows, b.col, b.uidCol, b.nameCol, b.nsCol}); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil
}

// UnmarshalJSON reads a book that MarshalJSON sent.
func (b *Book) UnmarshalJSON(data []byte) error {
	var j bookJSON
	if err := json.Unmarshal(data, &j); err != nil {
		return err
	}
	*b = Book{Cluster: j.Cluster, ClusterUID: j.ClusterUID, Headings: j.Headings, NoUID: j.NoUID, Issues: j.Issues, IssueCount: j.IssueCount, rows: j.Rows, col: j.Col, uidCol: j.UIDCol, nameCol: j.NameCol, nsCol: j.NSCol}
	return nil
}

func uidHeading() string { return heading("uid") }
func heading(key string) string {
	vms, _ := tables.Get("vms")
	for _, c := range vms.Columns {
		if c.Key == key {
			return tables.HeaderOf(c)
		}
	}
	return ""
}

func (b *Book) headingSet() map[string]bool {
	out := make(map[string]bool, len(b.Headings))
	for _, h := range b.Headings {
		out[h] = true
	}
	return out
}

func (b *Book) cell(row int, h string) string {
	i, ok := b.col[h]
	if !ok || i >= len(b.rows[row]) {
		return ""
	}
	return b.rows[row][i]
}

func (b *Book) at(row, col int) string {
	if col < 0 || col >= len(b.rows[row]) {
		return ""
	}
	return b.rows[row][col]
}

func (b *Book) vm(row int) VM {
	return VM{UID: shown(b.at(row, b.uidCol)), Name: shown(b.at(row, b.nameCol)), Namespace: shown(b.at(row, b.nsCol))}
}

// uidIndex finds a row by UID and counts the rows each UID has.
type uidIndex struct {
	first map[string]int
	count map[string]int
}

func (b *Book) index() uidIndex {
	x := uidIndex{first: map[string]int{}, count: map[string]int{}}
	for i := range b.rows {
		uid := b.at(i, b.uidCol)
		if x.count[uid]++; x.count[uid] == 1 {
			x.first[uid] = i
		}
	}
	return x
}

func (x uidIndex) ambiguous(side string) []Ambiguous {
	var out []Ambiguous
	for uid, n := range x.count {
		if n > 1 {
			out = append(out, Ambiguous{UID: shown(uid), Side: side, Count: n})
		}
	}
	return out
}

// Read parses the Virtual machines sheet of a native workbook held in memory, and
// its Issues sheet if it has one. Nothing is written to disk and no formula is
// calculated: a formula cell is read as the result stored with it.
func Read(data []byte) (*Book, error) {
	// The check comes first: the library holds an object for each string of the file
	// and reads every part whole, so it is never given a file the check refuses.
	if err := xlsxguard.Check(data); err != nil {
		return nil, problem(err.Error())
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, problem("The file is not an Excel workbook (.xlsx).")
	}
	seen := map[string]bool{}
	for _, f := range zr.File {
		if seen[f.Name] {
			return nil, problem("The workbook has two parts with the same name, which a real workbook never has, so VirtLens cannot tell which to read.")
		}
		seen[f.Name] = true
	}
	wb, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{UnzipSizeLimit: maxUnzipped, UnzipXMLSizeLimit: maxUnzipped})
	if err != nil {
		if strings.Contains(err.Error(), "unzip size") {
			return nil, problem("The workbook is larger than 256 MiB once expanded, which is more than VirtLens reads.")
		}
		return nil, problem("The file is not an Excel workbook (.xlsx).")
	}
	defer func() { _ = wb.Close() }()
	if err := wholeSheets(zr); err != nil {
		return nil, err
	}
	list := wb.GetSheetList()
	if len(list) > maxSheets {
		return nil, problem("The workbook has more than 200 sheets, which is more than a VirtLens workbook has.")
	}
	byName := map[string]string{}
	for _, n := range list {
		byName[strings.ToLower(n)] = n
	}
	sheet, ok := byName[strings.ToLower(export.SheetName("vms"))]
	if !ok {
		return nil, problem("This is not a VirtLens workbook: it has no Virtual machines sheet. Export one from VirtLens (the native layout); an RVTools layout file cannot be compared.")
	}
	b := &Book{col: map[string]int{}, uidCol: -1, nameCol: -1, nsCol: -1}
	if err := b.readVMs(wb, sheet); err != nil {
		return nil, err
	}
	if issues, ok := byName[strings.ToLower(export.IssuesSheet)]; ok {
		if err := b.readIssues(wb, issues); err != nil {
			return nil, err
		}
	}
	return b, nil
}

func (b *Book) readVMs(wb *excelize.File, sheet string) error {
	rows, err := wb.Rows(sheet)
	if err != nil {
		return problem("The Virtual machines sheet could not be read.")
	}
	defer func() { _ = rows.Close() }()
	clusterCol, clusterUIDCol := -1, -1
	names, uids := map[string]bool{}, map[string]bool{}
	n := 0
	for rows.Next() {
		if n++; n > maxSheetRows {
			return problem("The Virtual machines sheet has more than 100 000 rows, which is more than VirtLens reads.")
		}
		cells, err := rows.Columns()
		if err != nil {
			return problem("The Virtual machines sheet could not be read.")
		}
		if len(cells) > MaxColumns {
			return problem("The Virtual machines sheet has more than 2 000 columns, which is more than VirtLens reads.")
		}
		if n == 1 {
			for i, h := range cells {
				h = strings.TrimSpace(h)
				switch h {
				case "":
				case tables.ClusterColumnLabel:
					clusterCol = i
				case tables.ClusterUIDColumnLabel:
					clusterUIDCol = i
				default:
					if _, dup := b.col[h]; !dup {
						b.col[h] = i
						b.Headings = append(b.Headings, h)
					}
				}
			}
			var found bool
			if b.uidCol, found = b.col[uidHeading()]; !found {
				return problem("The Virtual machines sheet has no " + uidHeading() + " column, so its VMs cannot be matched to the other workbook's.")
			}
			b.nameCol = colOr(b.col, heading("name"))
			b.nsCol = colOr(b.col, heading("namespace"))
			continue
		}
		if blank(cells) {
			continue
		}
		if len(b.rows) >= MaxVMs {
			return problem("The workbook lists more than 10 000 VMs. VirtLens compares at most 10 000 VMs in one workbook.")
		}
		row := append([]string(nil), cells...)
		for len(row) <= b.uidCol {
			row = append(row, "")
		}
		if strings.TrimSpace(row[b.uidCol]) == "" {
			b.NoUID++
			continue
		}
		if b.cells += len(row); b.cells > MaxBookCells {
			return problem("The Virtual machines sheet has more than 1 200 000 cells in all, which is more than VirtLens compares. Compare workbooks of fewer VMs.")
		}
		b.rows = append(b.rows, row)
		if clusterCol >= 0 && clusterCol < len(cells) && cells[clusterCol] != "" {
			names[cells[clusterCol]] = true
			b.Cluster = cells[clusterCol]
		}
		if clusterUIDCol >= 0 && clusterUIDCol < len(cells) && cells[clusterUIDCol] != "" {
			uids[cells[clusterUIDCol]] = true
			b.ClusterUID = cells[clusterUIDCol]
		}
	}
	if err := rows.Error(); err != nil {
		return problem("The Virtual machines sheet could not be read.")
	}
	if len(names) > 1 || len(uids) > 1 {
		return problem("The workbook holds VMs of more than one cluster (it looks like several exports merged). Compare one cluster's workbook at a time.")
	}
	return nil
}

func colOr(m map[string]int, h string) int {
	if i, ok := m[h]; ok {
		return i
	}
	return -1
}

func blank(cells []string) bool {
	for _, c := range cells {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

func (b *Book) readIssues(wb *excelize.File, sheet string) error {
	rows, err := wb.Rows(sheet)
	if err != nil {
		return problem("The Issues sheet could not be read.")
	}
	defer func() { _ = rows.Close() }()
	n := 0
	for rows.Next() {
		if n++; n > maxSheetRows {
			return problem("The Issues sheet has more than 100 000 rows, which is more than VirtLens reads.")
		}
		cells, err := rows.Columns()
		if err != nil {
			return problem("The Issues sheet could not be read.")
		}
		if len(cells) > MaxColumns {
			return problem("The Issues sheet has more than 2 000 columns, which is more than VirtLens reads.")
		}
		if n == 1 || blank(cells) {
			continue
		}
		b.IssueCount++
		if len(b.Issues) < maxIssuesKept {
			get := func(i int) string {
				if i < len(cells) {
					return shown(cells[i])
				}
				return ""
			}
			b.Issues = append(b.Issues, Issue{Where: get(0), Problem: get(1), Detail: get(2)})
		}
	}
	if err := rows.Error(); err != nil {
		return problem("The Issues sheet could not be read.")
	}
	return nil
}

// MaxFileBytes is the largest workbook accepted, from a file or an upload.
const MaxFileBytes = 50 << 20

// ReadFile reads a workbook from a file, refusing one over MaxFileBytes before reading it.
func ReadFile(path string) (*Book, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.Size() > MaxFileBytes {
		return nil, problem("The file is larger than 50 MB, which is more than VirtLens reads.")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Read(data)
}

// wholeSheets checks that every worksheet part is well-formed XML to its end. The
// streaming reader does not say when a sheet stops early, and a workbook cut short
// would read as fewer VMs, which a comparison would report as VMs removed.
func wholeSheets(zr *zip.Reader) error {
	damaged := problem("A sheet of the workbook is cut short or damaged, so VirtLens cannot tell which VMs it lists. Export the workbook again.")
	var total int64
	for _, f := range zr.File {
		if !strings.HasPrefix(f.Name, "xl/worksheets/") || !strings.HasSuffix(f.Name, ".xml") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return damaged
		}
		cr := &countingReader{r: io.LimitReader(rc, maxUnzipped+1)}
		dec := xml.NewDecoder(cr)
		for {
			if _, err = dec.Token(); err != nil {
				break
			}
		}
		_ = rc.Close()
		if total += cr.n; total > maxUnzipped {
			return problem("The workbook is larger than 256 MiB once expanded, which is more than VirtLens reads.")
		}
		if err != io.EOF {
			return damaged
		}
	}
	return nil
}

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}
