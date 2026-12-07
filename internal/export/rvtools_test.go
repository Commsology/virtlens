package export_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/diagramtext"
	"github.com/neil1taylor/virtlens/internal/export"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// headingSource is the heading row of every sheet of a genuine RVTools export,
// read once from the owner's vcf_migration examples (names only).
type headingSource struct {
	Sheets map[string][]string `json:"sheets"`
}

// rvSheetOrder is the order of the sheets in that export, which is RVTools' order.
var rvSheetOrder = []string{"vInfo", "vCPU", "vMemory", "vDisk", "vPartition", "vNetwork", "vCD", "vUSB", "vSnapshot", "vTools", "vSource", "vRP", "vCluster", "vHost", "vHBA", "vNIC", "vSwitch", "vPort", "dvSwitch", "dvPort", "vSC_VMK", "vDatastore", "vMultiPath", "vLicense", "vFileInfo", "vHealth"}

func loadHeadings(t *testing.T) headingSource {
	t.Helper()
	raw, err := os.ReadFile("testdata/rvtools-headings.json")
	if err != nil {
		t.Fatal(err)
	}
	var h headingSource
	if err := json.Unmarshal(raw, &h); err != nil {
		t.Fatal(err)
	}
	return h
}

func buildRV(t *testing.T, snap *snapshot.Snapshot) *excelize.File {
	t.Helper()
	var buf bytes.Buffer
	if err := export.RVToolsWorkbook(&buf, snap, export.Info{User: "kube:admin", Version: "v9.9.9", At: at, ClusterFallback: "fallback"}); err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(&buf)
	if err != nil {
		t.Fatalf("the workbook does not open: %v", err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func TestEveryRVToolsSheetIsWrittenOrLeftOutWithAReason(t *testing.T) {
	src := loadHeadings(t)
	written := map[string]bool{}
	for _, s := range export.RVToolsMapping() {
		written[s.Name] = true
	}
	left := map[string]string{}
	for _, l := range export.RVToolsLeftOut() {
		if l.Reason == "" {
			t.Errorf("sheet %s is left out with no reason", l.Sheet)
		}
		if written[l.Sheet] || left[l.Sheet] != "" {
			t.Errorf("sheet %s is both written and left out, or left out twice", l.Sheet)
		}
		left[l.Sheet] = l.Reason
	}
	if len(written) == 0 {
		t.Fatal("no RVTools sheet is written")
	}
	for _, name := range rvSheetOrder {
		if _, ok := src.Sheets[name]; !ok {
			t.Fatalf("the heading source has no sheet %q", name)
		}
		if !written[name] && left[name] == "" {
			t.Errorf("sheet %s is neither written nor left out", name)
		}
	}
	for name := range written {
		if _, ok := src.Sheets[name]; !ok {
			t.Errorf("sheet %q is not an RVTools sheet", name)
		}
	}
	for name := range left {
		if _, ok := src.Sheets[name]; !ok {
			t.Errorf("left-out sheet %q is not an RVTools sheet", name)
		}
	}
}

func TestEveryMappedHeadingIsAnRVToolsHeadingInRVToolsOrder(t *testing.T) {
	src := loadHeadings(t)
	for _, s := range export.RVToolsMapping() {
		real, ok := src.Sheets[s.Name]
		if !ok {
			t.Errorf("sheet %q is not in the heading source", s.Name)
			continue
		}
		at := -1
		seen := map[string]bool{}
		for _, c := range s.Columns {
			i := -1
			for j, h := range real {
				if h == c.Heading {
					i = j
					break
				}
			}
			if i < 0 {
				t.Errorf("%s: heading %q is not an RVTools heading", s.Name, c.Heading)
				continue
			}
			if seen[c.Heading] {
				t.Errorf("%s: heading %q is written twice", s.Name, c.Heading)
			}
			seen[c.Heading] = true
			if i < at {
				t.Errorf("%s: heading %q is out of RVTools order", s.Name, c.Heading)
			}
			at = i
		}
	}
}

func TestEveryMappedColumnReadsAColumnOfTheRegistry(t *testing.T) {
	for _, s := range export.RVToolsMapping() {
		if _, ok := tableByID(s.Table); !ok {
			t.Errorf("%s reads table %q, which does not exist", s.Name, s.Table)
		}
		for _, c := range s.Columns {
			if c.SourceTable == "" {
				continue
			}
			tb, ok := tableByID(c.SourceTable)
			if !ok {
				t.Errorf("%s.%s reads table %q, which does not exist", s.Name, c.Heading, c.SourceTable)
				continue
			}
			if _, ok := tb.Column(c.SourceColumn); !ok {
				t.Errorf("%s.%s reads %s.%s, which is not a registry column", s.Name, c.Heading, c.SourceTable, c.SourceColumn)
			}
		}
	}
}

// The RVToolsName a registry column carries must be a hint that the layout
// follows, never a different name for the same thing.
func TestRegistryRVToolsNamesAgreeWithTheMapping(t *testing.T) {
	src := loadHeadings(t)
	for _, tb := range append(tables.All(), tables.ClusterTable()) {
		if tb.RVSheet != "" {
			if _, ok := src.Sheets[tb.RVSheet]; !ok && tb.ID != "templates" && tb.ID != "migrations" {
				t.Errorf("table %s names sheet %q, which RVTools does not have", tb.ID, tb.RVSheet)
			}
		}
		for _, c := range tb.Columns {
			if c.RVToolsName == "" {
				continue
			}
			real := src.Sheets[tb.RVSheet]
			found := false
			for _, h := range real {
				found = found || h == c.RVToolsName
			}
			if !found {
				t.Errorf("%s.%s names RVTools column %q, which sheet %q does not have", tb.ID, c.Key, c.RVToolsName, tb.RVSheet)
			}
			ok := false
			for _, s := range export.RVToolsMapping() {
				if s.Name != tb.RVSheet {
					continue
				}
				for _, m := range s.Columns {
					ok = ok || (m.Heading == c.RVToolsName && m.SourceTable == tb.ID && m.SourceColumn == c.Key)
				}
			}
			if !ok {
				t.Errorf("%s.%s says it is RVTools %s %q but the mapping does not read it", tb.ID, c.Key, tb.RVSheet, c.RVToolsName)
			}
		}
	}
}

func tableByID(id string) (tables.Table, bool) {
	if id == "cluster" {
		return tables.ClusterTable(), true
	}
	return tables.Get(id)
}

func TestRVToolsWorkbookHasTheMappedSheetsInRVToolsOrderThenTheNotes(t *testing.T) {
	f := build2(t)
	var want []string
	for _, s := range export.RVToolsMapping() {
		want = append(want, s.Name)
	}
	want = append(want, "README")
	if got := f.GetSheetList(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("sheets\n got %q\nwant %q", got, want)
	}
	if want[0] != "vInfo" {
		t.Errorf("the first sheet is %q; parsers need vInfo", want[0])
	}
}

func build2(t *testing.T) *excelize.File { return buildRV(t, demo.Snapshot()) }

func TestEverySheetHeaderIsExactlyTheMappedHeadings(t *testing.T) {
	f := build2(t)
	for _, s := range export.RVToolsMapping() {
		var want []string
		for _, c := range s.Columns {
			want = append(want, c.Heading)
		}
		got := rows(t, f, s.Name)
		if len(got) == 0 || strings.Join(got[0], "|") != strings.Join(want, "|") {
			t.Errorf("%s header\n got %q\nwant %q", s.Name, got[0], want)
		}
	}
}

func TestVInfoSpeaksRVToolsUnitsAndWords(t *testing.T) {
	snap := demo.Snapshot()
	f := buildRV(t, snap)
	vms, _ := tables.Get("vms")
	rs := rows(t, f, "vInfo")
	head := rs[0]
	col := func(h string) int {
		for i, x := range head {
			if x == h {
				return i
			}
		}
		t.Fatalf("vInfo has no %q", h)
		return -1
	}
	vmCol, power, mem, prov := col("VM"), col("Powerstate"), col("Memory"), col("Provisioned MiB")
	want := vms.Select(snap, tables.Query{})
	if len(rs)-1 != len(want) {
		t.Fatalf("vInfo has %d rows, the VMs table %d", len(rs)-1, len(want))
	}
	words := map[string]string{"Running": "poweredOn", "Migrating": "poweredOn", "Stopped": "poweredOff", "Paused": "suspended"}
	byName := map[string][]string{}
	for _, r := range rs[1:] {
		byName[cell(r, vmCol)] = r
	}
	checked := 0
	spread := map[string]int{}
	for _, w := range want {
		n, _ := w.Cells["name"].(string)
		spread[n]++
	}
	dups := 0
	for _, w := range want {
		name, _ := w.Cells["name"].(string)
		if spread[name] > 1 {
			ns, _ := w.Cells["namespace"].(string)
			name += " (" + ns + ")"
			dups++
		}
		r := byName[name]
		if r == nil {
			t.Fatalf("VM %q is missing from vInfo", name)
		}
		status, _ := w.Cells["status"].(string)
		if got := cell(r, power); got != words[status] {
			t.Errorf("%s: status %q is Powerstate %q, want %q", name, status, got, words[status])
		}
		if b, ok := w.Cells["memory"].(int64); ok {
			if got := cell(r, mem); got != fmt.Sprint((b+(1<<19))>>20) {
				t.Errorf("%s: memory %d bytes is %q MiB", name, b, got)
			}
			checked++
		} else if cell(r, mem) != "" {
			t.Errorf("%s: memory is not known but vInfo says %q", name, cell(r, mem))
		}
		if b, ok := w.Cells["storage"].(int64); ok {
			if got := cell(r, prov); got != fmt.Sprint((b+(1<<19))>>20) {
				t.Errorf("%s: storage %d bytes is %q MiB", name, b, got)
			}
		} else if cell(r, prov) != "" {
			t.Errorf("%s: storage is not known but vInfo says %q", name, cell(r, prov))
		}
	}
	if checked == 0 {
		t.Fatal("no VM had a known memory size")
	}
	if dups == 0 {
		t.Fatal("the demo has no VM name used in two namespaces, so the naming rule is untested")
	}
}

func TestEveryRowOfEveryRVToolsSheetNamesTheClusterItCameFrom(t *testing.T) {
	snap := demo.Snapshot()
	c := tables.ClusterOf(snap)
	f := buildRV(t, snap)
	n := 0
	for _, s := range export.RVToolsMapping() {
		rs := rows(t, f, s.Name)
		var server, uid = -1, -1
		for i, h := range rs[0] {
			if h == "VI SDK Server" {
				server = i
			}
			if h == "VI SDK UUID" {
				uid = i
			}
		}
		if server < 0 || uid < 0 {
			t.Errorf("%s has no VI SDK Server and VI SDK UUID columns to tell clusters apart", s.Name)
			continue
		}
		for _, r := range rs[1:] {
			n++
			if cell(r, server) != c.Name || cell(r, uid) != c.UID {
				t.Fatalf("%s row %q is not tagged with cluster %q and UID %q", s.Name, r, c.Name, c.UID)
			}
		}
	}
	if n == 0 {
		t.Fatal("no rows")
	}
}

func TestReadmeListsEveryLeftOutSheetWithItsReason(t *testing.T) {
	f := build2(t)
	text := ""
	for _, r := range rows(t, f, "README") {
		text += strings.Join(r, " | ") + "\n"
	}
	for _, l := range export.RVToolsLeftOut() {
		if !strings.Contains(text, l.Sheet) || !strings.Contains(text, l.Reason) {
			t.Errorf("README does not say why %s is left out", l.Sheet)
		}
	}
}

func TestRVToolsWorkbookOfTheDemoMatchesTheGoldenCellDump(t *testing.T) {
	f := build2(t)
	var b strings.Builder
	for _, name := range f.GetSheetList() {
		fmt.Fprintf(&b, "## %s\n", name)
		for _, r := range rows(t, f, name) {
			b.WriteString(strings.Join(r, " | "))
			b.WriteByte('\n')
		}
	}
	golden(t, "testdata/rvtools-demo.golden.txt", b.String())
}

func mappingDoc(t *testing.T) string {
	t.Helper()
	layout, err := os.ReadFile("../../docs/diagrams/layouts/rvtools-mapping.json")
	if err != nil {
		t.Fatal(err)
	}
	d, err := diagramtext.FromLayout("rvtools-mapping", layout)
	if err != nil {
		t.Fatal(err)
	}
	return export.RVToolsMappingMarkdown(d.Block("diagrams/rvtools-mapping.drawio.svg"))
}

func TestTheMappingDocumentIsTheOneTheCodeWrites(t *testing.T) {
	golden(t, "../../docs/rvtools-mapping.md", mappingDoc(t))
}

// The mapping page meets the writing limits: a title of 45 to 60 characters, a short description of 120 to 160, its
// diagram, and no section of more than 800 words.
func TestTheMappingDocumentMeetsTheWritingLimits(t *testing.T) {
	doc := mappingDoc(t)
	lines := strings.Split(doc, "\n")
	if n := len([]rune(lines[0])) - 2; n < 45 || n > 60 {
		t.Errorf("the title %q is %d characters", lines[0], n)
	}
	if n := len([]rune(lines[2])); lines[1] != "" || n < 120 || n > 160 {
		t.Errorf("the short description is %d characters: %q", n, lines[2])
	}
	if !strings.Contains(doc, "](diagrams/rvtools-mapping.drawio.svg)") || !strings.Contains(doc, "[Download the diagram](diagrams/rvtools-mapping.drawio.svg)") {
		t.Error("the page shows no diagram with a download link")
	}
	for _, sec := range regexp.MustCompile(`(?m)^#{1,2} `).Split(doc, -1) {
		words := 0
		for _, l := range strings.Split(sec, "\n") {
			if !strings.HasPrefix(l, "#") {
				words += len(strings.Fields(l))
			}
		}
		if words > 800 {
			t.Errorf("a section of %d words starts %.60q", words, sec)
		}
	}
}

func golden(t *testing.T, path, got string) {
	t.Helper()
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run UPDATE_GOLDEN=1 go test ./internal/export to create it)", err)
	}
	if string(want) != got {
		t.Errorf("%s differs from what the code writes (run UPDATE_GOLDEN=1 go test ./internal/export to rewrite it after checking the change)", path)
	}
}

// Tools that read an RVTools file refuse or warn when a sheet or column is absent. These are the
// names the owner's two parsers (vcf_migration and classic_analyser) look for, taken from their
// source: vInfo is required by both; the columns are the ones whose absence changes their result.
// Template is left out on purpose: no cluster field says a VM is a template, so it is not written.
var readerRequirements = map[string][]string{
	"vInfo":      {"VM", "CPUs", "Memory", "Provisioned MiB", "Host", "Powerstate", "OS according to the VMware Tools", "OS according to the configuration file"},
	"vHost":      {"Host"},
	"vDisk":      {"Capacity MiB"},
	"vDatastore": {"Name"},
}

func TestTheRVToolsWorkbookHasTheSheetsAndColumnsRVToolsReadersRequire(t *testing.T) {
	f := build2(t)
	for sheet, columns := range readerRequirements {
		got := rows(t, f, sheet)
		if len(got) == 0 {
			t.Errorf("no sheet %s", sheet)
			continue
		}
		have := map[string]bool{}
		for _, h := range got[0] {
			have[h] = true
		}
		for _, c := range columns {
			if !have[c] {
				t.Errorf("%s has no column %q; it has %q", sheet, c, got[0])
			}
		}
	}
}
