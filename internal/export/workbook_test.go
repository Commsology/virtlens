package export_test

import (
	"bytes"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/export"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

var at = time.Date(2026, 11, 20, 14, 5, 9, 0, time.UTC)

func build(t *testing.T, snap *snapshot.Snapshot) *excelize.File {
	t.Helper()
	var buf bytes.Buffer
	if err := export.Workbook(&buf, snap, export.Info{User: "kube:admin", Version: "v9.9.9", At: at, ClusterFallback: "fallback"}); err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(&buf)
	if err != nil {
		t.Fatalf("the workbook does not open: %v", err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func rows(t *testing.T, f *excelize.File, sheet string) [][]string {
	t.Helper()
	r, err := f.GetRows(sheet, excelize.Options{RawCellValue: true})
	if err != nil {
		t.Fatalf("sheet %q: %v", sheet, err)
	}
	return r
}

func cell(r []string, i int) string {
	if i < len(r) {
		return r[i]
	}
	return ""
}

// summary reads the Summary sheet as item -> value.
func summary(t *testing.T, f *excelize.File) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, r := range rows(t, f, "Summary")[1:] {
		out[cell(r, 0)] = cell(r, 1)
	}
	return out
}

func TestWorkbookSheetsAreSummaryClusterThenEveryRegistryTableThenIssues(t *testing.T) {
	f := build(t, demo.Snapshot())
	got := f.GetSheetList()
	if len(got) != len(tables.All())+3 || got[0] != "Summary" || got[1] != "Cluster" || got[len(got)-1] != "Issues" {
		t.Fatalf("sheets %q", got)
	}
	seen := map[string]bool{}
	for i, tb := range tables.All() {
		name := got[i+2]
		if !strings.HasPrefix(tb.Title, name) && !strings.HasPrefix(name, tb.Title[:min(len(tb.Title), 20)]) {
			t.Errorf("sheet %d is %q, want the sheet of %q", i+2, name, tb.Title)
		}
		if len(name) > 31 || seen[strings.ToLower(name)] || strings.ContainsAny(name, `[]:*?/\`) {
			t.Errorf("sheet name %q is not a valid, unique Excel name", name)
		}
		seen[strings.ToLower(name)] = true
	}
}

func TestEverySheetHasVisibleColumnsThenHiddenOnesThenTheClusterColumns(t *testing.T) {
	f := build(t, demo.Snapshot())
	for i, tb := range tables.All() {
		sheet := f.GetSheetList()[i+2]
		var want []string
		for _, vis := range []bool{true, false} {
			for _, c := range tb.Columns {
				if c.Default == vis {
					h := c.Label
					if c.Unit != "" {
						h += " (" + c.Unit + ")"
					}
					want = append(want, h)
				}
			}
		}
		want = append(want, "Cluster", "Cluster UID")
		got := rows(t, f, sheet)[0]
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("%s header\n got %q\nwant %q", tb.ID, got, want)
		}
	}
}

func TestEveryRowOfEverySheetCarriesTheClusterNameAndUID(t *testing.T) {
	snap := demo.Snapshot()
	c := tables.ClusterOf(snap)
	if c.Name == "" || c.UID == "" || c.VirtualizationVersion == "" {
		t.Fatalf("the demo cluster is not described: %+v", c)
	}
	f := build(t, snap)
	n := 0
	for i, tb := range tables.All() {
		rs := rows(t, f, f.GetSheetList()[i+2])
		w := len(rs[0])
		for _, r := range rs[1:] {
			n++
			if cell(r, w-2) != c.Name || cell(r, w-1) != c.UID {
				t.Fatalf("%s row %q lacks the cluster name %q and UID %q", tb.ID, r, c.Name, c.UID)
			}
		}
	}
	if n < 100 {
		t.Fatalf("only %d rows were checked", n)
	}
}

func TestNumbersAreNumbersTimesAreDatesAndNotKnownIsEmptyNotZero(t *testing.T) {
	snap := demo.Snapshot()
	f := build(t, snap)
	tb, _ := tables.Get("vms")
	sheet := f.GetSheetList()[2]
	rs := rows(t, f, sheet)
	col := func(key string) int {
		var vis, hid []string
		for _, c := range tb.Columns {
			if c.Default {
				vis = append(vis, c.Key)
			} else {
				hid = append(hid, c.Key)
			}
		}
		for i, k := range append(vis, hid...) {
			if k == key {
				return i
			}
		}
		t.Fatalf("no column %s", key)
		return -1
	}
	all := tb.Select(snap, tables.Query{})
	unknownSeen, knownSeen, dateSeen := false, false, false
	for i, r := range all {
		for _, key := range []string{"memory", "vcpus", "created"} {
			ref, _ := excelize.CoordinatesToCellName(col(key)+1, i+2)
			typ, _ := f.GetCellType(sheet, ref)
			if r.Cells[key] == nil {
				unknownSeen = true
				if v := cell(rs[i+1], col(key)); v != "" {
					t.Errorf("%s of %s is not known but the cell holds %q", key, r.ID, v)
				}
				if typ != excelize.CellTypeUnset {
					t.Errorf("%s of %s: an unknown cell has type %v", key, r.ID, typ)
				}
				continue
			}
			knownSeen = true
			v := cell(rs[i+1], col(key))
			if _, err := strconv.ParseFloat(v, 64); err != nil {
				t.Errorf("%s of %s is %q, want a number (a date is a number too)", key, r.ID, v)
			}
			if key == "created" {
				shown, _ := f.GetCellValue(sheet, ref)
				if _, err := time.Parse("2006-01-02 15:04:05 UTC", shown); err != nil {
					t.Errorf("created of %s shows %q, want a UTC date and time", r.ID, shown)
				}
				dateSeen = true
			}
		}
	}
	if !unknownSeen || !knownSeen || !dateSeen {
		t.Fatalf("the demo must hold known and unknown cells (known %v unknown %v date %v)", knownSeen, unknownSeen, dateSeen)
	}
}

func TestTextThatWouldRunAsAFormulaIsNeutralisedLikeInTheCSV(t *testing.T) {
	snap := demo.Snapshot()
	vm := snap.VMs()[0]
	vm["metadata"].(map[string]any)["name"] = "=HYPERLINK(\"http://evil\")"
	f := build(t, snap)
	found := false
	for _, sheet := range f.GetSheetList() {
		for _, r := range rows(t, f, sheet) {
			for _, v := range r {
				if v == "'=HYPERLINK(\"http://evil\")" {
					found = true
				}
			}
		}
		for _, r := range rows(t, f, sheet) {
			for _, v := range r {
				if len(v) > 0 && strings.ContainsRune("=+-@", rune(v[0])) && sheet != "Summary" && !numeric(v) {
					t.Errorf("sheet %s holds %q, which starts like a formula", sheet, v)
				}
			}
		}
	}
	if !found {
		t.Fatal("the VM name never reached a sheet")
	}
	if formulas := countFormulas(t, f); formulas != 0 {
		t.Fatalf("%d cells are formulas", formulas)
	}
}

func numeric(s string) bool { _, err := strconv.ParseFloat(s, 64); return err == nil }

func countFormulas(t *testing.T, f *excelize.File) int {
	t.Helper()
	n := 0
	for _, sheet := range f.GetSheetList() {
		for ri, r := range rows(t, f, sheet) {
			for ci := range r {
				ref, _ := excelize.CoordinatesToCellName(ci+1, ri+1)
				if fx, _ := f.GetCellFormula(sheet, ref); fx != "" {
					n++
				}
			}
		}
	}
	return n
}

func TestSummaryNamesTheClusterTheTotalsAndWhoExportedWhen(t *testing.T) {
	snap := demo.Snapshot()
	f := build(t, snap)
	s := summary(t, f)
	c := tables.ClusterOf(snap)
	vms, _ := tables.Get("vms")
	all := vms.Select(snap, tables.Query{})
	byStatus := map[string]int{}
	var vcpus int64
	for _, r := range all {
		if st, ok := r.Cells["status"].(string); ok {
			byStatus[st]++
		}
		if n, ok := r.Cells["vcpus"].(int64); ok {
			vcpus += n
		}
	}
	for item, want := range map[string]string{
		"Cluster": c.Name, "Cluster UID": c.UID, "API URL": c.APIURL, "OpenShift version": c.OpenShiftVersion,
		"Virtualization version": c.VirtualizationVersion, "VMs": strconv.Itoa(len(all)), "vCPUs (all VMs)": strconv.FormatInt(vcpus, 10),
		"VirtLens version": "v9.9.9", "Exported by": "kube:admin", "Scope": "Full", "Issues": "3", // the findings table says which checks could not tell
	} {
		if s[item] != want {
			t.Errorf("Summary %q is %q, want %q", item, s[item], want)
		}
	}
	for st, n := range byStatus {
		if s["VMs: "+st] != strconv.Itoa(n) {
			t.Errorf("Summary %q is %q, want %d", "VMs: "+st, s["VMs: "+st], n)
		}
	}
	if s["Cluster"] == "cluster" || s["Cluster"] == "" {
		t.Errorf("cluster name %q", s["Cluster"])
	}
	serial, err := strconv.ParseFloat(s["Exported at (UTC)"], 64)
	if err != nil {
		t.Fatalf("export time %q is not a date", s["Exported at (UTC)"])
	}
	if got, _ := excelize.ExcelDateToTime(serial, false); !got.Equal(at) {
		t.Errorf("export time %v, want %v", got, at)
	}
	for _, item := range []string{"Memory (all VMs, bytes)", "Provisioned storage (all VMs, bytes)", "CPU overcommit (ratio)", "Memory overcommit (ratio)", "Nodes"} {
		if _, err := strconv.ParseFloat(s[item], 64); err != nil {
			t.Errorf("Summary %q is %q, want a number", item, s[item])
		}
	}
}

func TestAClusterNobodyNamedFallsBackAndNeverReadsClusterOrAnAddress(t *testing.T) {
	f := build(t, &snapshot.Snapshot{})
	if got := summary(t, f)["Cluster"]; got != "fallback" {
		t.Fatalf("cluster %q", got)
	}
	var buf bytes.Buffer
	for _, bad := range []string{"cluster", "10.1.2.3", ""} {
		buf.Reset()
		if err := export.Workbook(&buf, &snapshot.Snapshot{}, export.Info{ClusterFallback: bad, At: at}); err != nil {
			t.Fatal(err)
		}
		g, _ := excelize.OpenReader(&buf)
		got := summary(t, g)["Cluster"]
		if got == "cluster" || got == "10.1.2.3" || got == "" {
			t.Errorf("fallback %q gave cluster %q", bad, got)
		}
	}
}

func TestIssuesListsEveryRefusalMissingKindAndPartialTableSoAPartialExportNeverLooksComplete(t *testing.T) {
	snap := demo.Snapshot()
	snap.Scope = snapshot.Scope{Namespaces: []string{"prod"}, Refusals: []snapshot.Refusal{
		{Resource: "nodes", Verb: "list", Role: "oc adm policy add-cluster-role-to-user view alice"},
		{Resource: "persistentvolumeclaims", Namespace: "prod", Verb: "list", Role: "view in prod"},
	}}
	snap.Missing = []string{"nmstates.nmstate.io"}
	f := build(t, snap)
	s := summary(t, f)
	if s["Scope"] != "Limited" || !strings.Contains(s["Namespaces"], "prod") ||
		!strings.Contains(s["Refused kinds"], "nodes") || !strings.Contains(s["Refused kinds"], "persistentvolumeclaims") {
		t.Fatalf("summary %v", s)
	}
	is := rows(t, f, "Issues")
	if strings.Join(is[0], "|") != "Where|Problem|Detail" {
		t.Fatalf("header %q", is[0])
	}
	var all []string
	for _, r := range is[1:] {
		all = append(all, strings.Join(r, " | "))
	}
	text := strings.Join(all, "\n")
	for _, want := range []string{"nodes", "persistentvolumeclaims", "prod", "oc adm policy add-cluster-role-to-user view alice", "nmstates.nmstate.io", "Refused", "Not installed"} {
		if !strings.Contains(text, want) {
			t.Errorf("Issues does not mention %q:\n%s", want, text)
		}
	}
	if s["Issues"] != strconv.Itoa(len(is)-1) {
		t.Errorf("Summary counts %q issues, the sheet has %d", s["Issues"], len(is)-1)
	}
	tbl, _ := tables.Get("nodes")
	if tbl.State(snap).Kind != tables.StateRefused || !strings.Contains(text, tbl.Title) {
		t.Errorf("the refused Nodes table is not named on the Issues sheet:\n%s", text)
	}
}

func TestFileNameHasTheClusterAndTheUTCMinute(t *testing.T) {
	if got := export.FileName("lab-x7k2p", at.In(time.FixedZone("x", 3600))); got != "virtlens-lab-x7k2p-20261120-1405.xlsx" {
		t.Fatalf("%q", got)
	}
	if got := export.FileName("../We ird/name", at); got != "virtlens-we-ird-name-20261120-1405.xlsx" {
		t.Fatalf("%q", got)
	}
}

func TestACellOverExcelsLimitIsCutVisiblyAndNamedOnTheIssuesSheet(t *testing.T) {
	snap := demo.Snapshot()
	vm := snap.VMs()[0]
	vm["metadata"].(map[string]any)["labels"] = map[string]any{"big": strings.Repeat("x", 40000)}
	f := build(t, snap)
	sheet := f.GetSheetList()[2]
	rs := rows(t, f, sheet)
	var row, col int
	for ri, r := range rs {
		for ci, v := range r {
			if strings.Contains(v, "[cut:") {
				row, col = ri+1, ci
				if n := len([]rune(v)); n > 32767 || !strings.HasSuffix(v, "characters]") || !strings.HasPrefix(v, "big=x") && !strings.Contains(v, "xxxx") {
					t.Errorf("cut cell has %d characters and ends %q", n, v[len(v)-30:])
				}
			}
		}
	}
	if row == 0 {
		t.Fatal("no cell was cut")
	}
	var found bool
	for _, r := range rows(t, f, "Issues")[1:] {
		line := strings.Join(r, " | ")
		if strings.Contains(line, sheet) && strings.Contains(line, "row "+strconv.Itoa(row)) && strings.Contains(line, rs[0][col]) && strings.Contains(line, "had 4000") {
			found = true
		}
	}
	if !found {
		t.Errorf("the Issues sheet does not name sheet %q, row %d, column %q:\n%v", sheet, row, rs[0][col], rows(t, f, "Issues"))
	}
	if summary(t, f)["Issues"] == "0" {
		t.Error("the Summary does not count the cut cell")
	}
}

func TestMissingClusterObjectsAndRefusedNodesSayWhyInTheSummaryAndAreIssues(t *testing.T) {
	snap := demo.Snapshot()
	delete(snap.Objects, snapshot.ResInfrastructures)
	delete(snap.Objects, snapshot.ResClusterVersions)
	snap.Scope = snapshot.Scope{Namespaces: []string{"prod"}, Refusals: []snapshot.Refusal{
		{Resource: snapshot.ResClusterVersions, Verb: "list", Role: "r1"}, {Resource: "nodes", Verb: "list", Role: "r2"},
	}}
	f := build(t, snap)
	notes := map[string]string{}
	for _, r := range rows(t, f, "Summary")[1:] {
		notes[cell(r, 0)] = cell(r, 2)
	}
	for _, item := range []string{"API URL", "Platform", "OpenShift version", "Cluster UID", "Nodes", "CPU overcommit (ratio)", "Memory overcommit (ratio)"} {
		if !strings.Contains(notes[item], "Not known") {
			t.Errorf("Summary row %q has no reason: %q", item, notes[item])
		}
	}
	if !strings.Contains(notes["OpenShift version"], "rights") || !strings.Contains(notes["API URL"], "no such object") {
		t.Errorf("reasons: %q / %q", notes["OpenShift version"], notes["API URL"])
	}
	is := rows(t, f, "Issues")
	text := ""
	for _, r := range is[1:] {
		text += strings.Join(r, " | ") + "\n"
	}
	for _, want := range []string{snapshot.ResInfrastructures, snapshot.ResClusterVersions, "overcommit"} {
		if !strings.Contains(text, want) {
			t.Errorf("Issues lacks %q:\n%s", want, text)
		}
	}
	if summary(t, f)["Issues"] != strconv.Itoa(len(is)-1) {
		t.Errorf("Summary counts %q, sheet has %d", summary(t, f)["Issues"], len(is)-1)
	}
}

// Some VMs of the demo have a container disk beside their data volumes, whose size cannot be read. The
// storage total counts the known part, so the Summary sheet's note must say how many VMs it left volumes out for.
func TestTheSummaryNoteOfProvisionedStorageSaysHowManyVMsHaveVolumesLeftOut(t *testing.T) {
	f := build(t, demo.Snapshot())
	var note string
	for _, r := range rows(t, f, "Summary")[1:] {
		if cell(r, 0) == "Provisioned storage (all VMs, bytes)" {
			note = strings.Join(r[1:], " ")
		}
	}
	vms, _ := tables.Get("vms")
	want := 0
	for _, r := range vms.Select(demo.Snapshot(), tables.Query{}) {
		if _, ok := r.Cells["storage"].(int64); ok && r.Cells["storageUncounted"] == "Yes" {
			want++
		}
	}
	if want == 0 {
		t.Fatal("the demo has no VM with a volume left out; the test shows nothing")
	}
	if !strings.Contains(note, strconv.Itoa(want)+" VMs") || !strings.Contains(note, "not in this sum") {
		t.Errorf("note %q must say %d VMs have volumes that are not in this sum", note, want)
	}
}

func TestAKindOverTheObjectCapIsAnIssueSayingNotCompleteNotThatTheClusterRefused(t *testing.T) {
	snap := demo.Snapshot()
	snap.Scope = snapshot.Scope{FullRead: true, Refusals: []snapshot.Refusal{
		{Resource: "nodes", Verb: "list", Capped: 50000, Why: "not complete: more than 50000 objects", Role: "Raise --max-objects-per-kind."},
	}}
	var text []string
	for _, r := range rows(t, build(t, snap), "Issues")[1:] {
		text = append(text, strings.Join(r, " | "))
	}
	all := strings.Join(text, "\n")
	if !strings.Contains(all, "not complete: more than 50000 objects") || strings.Contains(all, "The cluster refused") {
		t.Errorf("Issues:\n%s", all)
	}
}
