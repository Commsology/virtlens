package workbookdiff_test

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/export"
	"github.com/neil1taylor/virtlens/internal/tables"
	"github.com/neil1taylor/virtlens/internal/workbookdiff"
)

// header is the heading of a column of the VMs table, as the workbook writes it.
func header(t testing.TB, key string) string {
	t.Helper()
	vms, _ := tables.Get("vms")
	for _, c := range vms.Columns {
		if c.Key == key {
			return tables.HeaderOf(c)
		}
	}
	t.Fatalf("the VMs table has no column %q", key)
	return ""
}

// vmRow is one VM of a hand-made workbook, keyed by column key.
type vmRow map[string]string

func defaultRow(uid, name string) vmRow {
	return vmRow{"uid": uid, "name": name, "namespace": "prod", "status": "Running", "vcpus": "2", "memory": "4,294,967,296", "cpuUsage": "0.125", "node": "node-1"}
}

func with(r vmRow, kv ...string) vmRow {
	out := vmRow{}
	for k, v := range r {
		out[k] = v
	}
	for i := 0; i < len(kv); i += 2 {
		out[kv[i]] = kv[i+1]
	}
	return out
}

var defaultKeys = []string{"name", "namespace", "status", "vcpus", "memory", "cpuUsage", "node", "uid"}

// workbook writes a workbook with a Virtual machines sheet: the given column keys, then the
// Cluster and Cluster UID columns, one row per VM.
func workbook(t testing.TB, keys []string, cluster [2]string, rows ...vmRow) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	_ = f.SetSheetName("Sheet1", "Summary")
	if _, err := f.NewSheet("Virtual machines"); err != nil {
		t.Fatal(err)
	}
	head := []any{}
	for _, k := range keys {
		head = append(head, header(t, k))
	}
	head = append(head, tables.ClusterColumnLabel, tables.ClusterUIDColumnLabel)
	put := func(r int, vals []any) {
		ref, _ := excelize.CoordinatesToCellName(1, r)
		if err := f.SetSheetRow("Virtual machines", ref, &vals); err != nil {
			t.Fatal(err)
		}
	}
	put(1, head)
	for i, r := range rows {
		line := []any{}
		for _, k := range keys {
			line = append(line, r[k])
		}
		put(i+2, append(line, cluster[0], cluster[1]))
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

var lab = [2]string{"lab", "uid-lab"}

func read(t testing.TB, data []byte) *workbookdiff.Book {
	t.Helper()
	b, err := workbookdiff.Read(data)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	return b
}

func compare(t testing.TB, keysOld, keysNew []string, old, new []vmRow) *workbookdiff.Result {
	t.Helper()
	return workbookdiff.Compare(
		read(t, workbook(t, keysOld, lab, old...)),
		read(t, workbook(t, keysNew, lab, new...)))
}

func uids(vms []workbookdiff.VM) []string {
	out := []string{}
	for _, v := range vms {
		out = append(out, v.UID)
	}
	return out
}

func eq(t testing.TB, what string, got, want []string) {
	t.Helper()
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("%s: got %q, want %q", what, got, want)
	}
}

func TestTwoIdenticalWorkbooksHaveNoDifferences(t *testing.T) {
	rows := []vmRow{defaultRow("u1", "web-01"), defaultRow("u2", "db-01")}
	r := compare(t, defaultKeys, defaultKeys, rows, rows)
	if len(r.Added)+len(r.Removed)+len(r.Changed) != 0 || r.Unchanged != 2 {
		t.Fatalf("added %v removed %v changed %v unchanged %d", r.Added, r.Removed, r.Changed, r.Unchanged)
	}
	if r.Old.VMs != 2 || r.New.VMs != 2 || r.Old.Cluster != "lab" || r.New.ClusterUID != "uid-lab" {
		t.Errorf("sides: %+v %+v", r.Old, r.New)
	}
}

func TestVMsAreAddedAndRemovedByUIDAndListedByNamespaceThenName(t *testing.T) {
	old := []vmRow{defaultRow("u1", "web-01"), defaultRow("u2", "db-01"), defaultRow("u3", "gone-b"), defaultRow("u4", "gone-a")}
	now := []vmRow{defaultRow("u1", "web-01"), defaultRow("u2", "db-01"), defaultRow("u9", "new-b"), with(defaultRow("u8", "new-a"), "namespace", "dev")}
	r := compare(t, defaultKeys, defaultKeys, old, now)
	eq(t, "added", uids(r.Added), []string{"u8", "u9"}) // dev/new-a before prod/new-b
	eq(t, "removed", uids(r.Removed), []string{"u4", "u3"})
	if len(r.Added) == 0 || r.Added[0].Name != "new-a" || r.Added[0].Namespace != "dev" {
		t.Errorf("an added VM names its name and namespace: %+v", r.Added)
	}
	if r.Unchanged != 2 {
		t.Errorf("unchanged %d", r.Unchanged)
	}
}

func TestARenamedVMKeepsItsUIDSoItIsChangedNotAddedAndRemoved(t *testing.T) {
	r := compare(t, defaultKeys, defaultKeys, []vmRow{defaultRow("u1", "web-01")}, []vmRow{defaultRow("u1", "web-02")})
	if len(r.Added)+len(r.Removed) != 0 || len(r.Changed) != 1 {
		t.Fatalf("%+v", r)
	}
	if len(r.Changed) == 0 {
		t.Fatal("no change")
	}
	c := r.Changed[0]
	if c.UID != "u1" || c.Name != "web-02" || len(c.Changes) != 1 || c.Changes[0] != (workbookdiff.Change{Column: "VM", Old: "web-01", New: "web-02"}) {
		t.Errorf("%+v", c)
	}
}

func TestAChangedVMListsOnlyTheColumnsThatDiffer(t *testing.T) {
	old := []vmRow{defaultRow("u1", "web-01"), defaultRow("u2", "db-01")}
	now := []vmRow{with(defaultRow("u1", "web-01"), "status", "Stopped", "vcpus", "4"), defaultRow("u2", "db-01")}
	r := compare(t, defaultKeys, defaultKeys, old, now)
	if len(r.Changed) != 1 || r.Unchanged != 1 {
		t.Fatalf("%+v", r)
	}
	got := fmt.Sprint(r.Changed[0].Changes)
	if got != "[{Status Running Stopped} {vCPUs 2 4}]" { // in the workbook's column order
		t.Errorf("changes: %s", got)
	}
}

func TestAColumnInOnlyOneWorkbookIsNotInThatWorkbookAndNeverAChange(t *testing.T) {
	short := []string{"name", "namespace", "status", "uid"}
	r := compare(t, defaultKeys, short, []vmRow{defaultRow("u1", "web-01")}, []vmRow{defaultRow("u1", "web-01")})
	if len(r.Changed) != 0 || r.Unchanged != 1 {
		t.Fatalf("a missing column was read as a change: %+v", r.Changed)
	}
	want := map[string]bool{"vCPUs": true, "Memory (bytes)": true, "Node": true}
	for _, c := range r.OnlyOld {
		delete(want, c)
	}
	if len(want) != 0 || len(r.OnlyNew) != 0 {
		t.Errorf("only in the old: %v, only in the new: %v", r.OnlyOld, r.OnlyNew)
	}
	r = compare(t, short, defaultKeys, []vmRow{defaultRow("u1", "web-01")}, []vmRow{defaultRow("u1", "web-01")})
	if len(r.OnlyNew) != 3 || len(r.OnlyOld) != 0 || len(r.Changed) != 0 {
		t.Errorf("only in the new: %v %v", r.OnlyNew, r.Changed)
	}
}

func TestAnEmptyCellIsNotKnownAndIsNeverZero(t *testing.T) {
	old := []vmRow{defaultRow("u1", "web-01"), defaultRow("u2", "db-01"), with(defaultRow("u3", "x"), "node", "")}
	now := []vmRow{with(defaultRow("u1", "web-01"), "node", ""), defaultRow("u2", "db-01"), with(defaultRow("u3", "x"), "node", "")}
	r := compare(t, defaultKeys, defaultKeys, old, now)
	if len(r.Changed) != 1 || r.Unchanged != 2 {
		t.Fatalf("%+v", r)
	}
	if c := r.Changed[0].Changes; len(c) != 1 || c[0] != (workbookdiff.Change{Column: "Node", Old: "node-1", New: ""}) {
		t.Errorf("a value that is no longer known is an empty new value, not 0: %+v", c)
	}
}

func TestValuesAreComparedAsGivenWithNoTidyingUp(t *testing.T) {
	old := []vmRow{with(defaultRow("u1", "web-01"), "node", "cluster-3-worker"), with(defaultRow("u2", "b"), "node", "Node")}
	now := []vmRow{with(defaultRow("u1", "web-01"), "node", "cluster-4-worker"), with(defaultRow("u2", "b"), "node", "node")}
	r := compare(t, defaultKeys, defaultKeys, old, now)
	if len(r.Changed) != 2 {
		t.Fatalf("a sanitised name and a change of case are both differences: %+v", r.Changed)
	}
}

func TestLiveMeasurementsAreNotComparedAndAreNamed(t *testing.T) {
	old := []vmRow{defaultRow("u1", "web-01")}
	now := []vmRow{with(defaultRow("u1", "web-01"), "cpuUsage", "3.5")}
	r := compare(t, defaultKeys, defaultKeys, old, now)
	if len(r.Changed) != 0 || r.Unchanged != 1 {
		t.Fatalf("a reading that moves all the time was reported as a change: %+v", r.Changed)
	}
	found := false
	for _, n := range r.NotCompared {
		if n.Column == header(t, "cpuUsage") && n.Reason != "" {
			found = true
		}
	}
	if !found {
		t.Errorf("the measurement column is not named under not compared: %+v", r.NotCompared)
	}
	for _, c := range r.Compared {
		if c == header(t, "cpuUsage") {
			t.Errorf("a measurement is listed as compared")
		}
	}
}

func TestEveryMeasurementColumnTheDiffLeavesOutIsAColumnOfTheVMsTable(t *testing.T) {
	for _, k := range workbookdiff.MeasurementKeys {
		header(t, k)
	}
	if len(workbookdiff.MeasurementKeys) == 0 {
		t.Fatal("no measurement columns are named")
	}
}

func TestAUIDMoreThanOneRowHoldsIsAmbiguousAndIsNotCompared(t *testing.T) {
	old := []vmRow{defaultRow("u1", "web-01"), defaultRow("dup", "a"), defaultRow("dup", "b"), defaultRow("only-old", "o")}
	now := []vmRow{defaultRow("u1", "web-01"), defaultRow("dup", "a"), defaultRow("only-new", "n")}
	r := compare(t, defaultKeys, defaultKeys, old, now)
	eq(t, "added", uids(r.Added), []string{"only-new"})
	eq(t, "removed", uids(r.Removed), []string{"only-old"})
	if len(r.Changed) != 0 || r.Unchanged != 1 {
		t.Errorf("%+v unchanged %d", r.Changed, r.Unchanged)
	}
	if len(r.Ambiguous) != 1 || r.Ambiguous[0] != (workbookdiff.Ambiguous{UID: "dup", Side: "old", Count: 2}) {
		t.Errorf("%+v", r.Ambiguous)
	}
}

func TestARowWithNoUIDIsCountedAndNotCompared(t *testing.T) {
	old := []vmRow{defaultRow("u1", "web-01"), defaultRow("", "no-uid")}
	now := []vmRow{defaultRow("u1", "web-01"), defaultRow("", "other-no-uid"), defaultRow("", "third")}
	r := compare(t, defaultKeys, defaultKeys, old, now)
	if r.Old.NoUID != 1 || r.New.NoUID != 2 || len(r.Added)+len(r.Removed)+len(r.Changed) != 0 {
		t.Errorf("%+v %+v", r.Old, r.New)
	}
}

func TestWorkbooksOfDifferentClustersAreComparedWithAWarning(t *testing.T) {
	rows := []vmRow{defaultRow("u1", "web-01")}
	r := workbookdiff.Compare(read(t, workbook(t, defaultKeys, lab, rows...)), read(t, workbook(t, defaultKeys, [2]string{"prod", "uid-prod"}, rows...)))
	if len(r.Warnings) == 0 || !strings.Contains(r.Warnings[0], "lab") || !strings.Contains(r.Warnings[0], "prod") {
		t.Errorf("no warning that the clusters differ: %v", r.Warnings)
	}
	if len(r.Changed) != 0 {
		t.Errorf("the VMs are still compared: %+v", r.Changed)
	}
	r = compare(t, defaultKeys, defaultKeys, rows, rows)
	if len(r.Warnings) != 0 {
		t.Errorf("the same cluster warned: %v", r.Warnings)
	}
}

func TestAClusterNameOneWorkbookDoesNotHoldIsNotAMismatch(t *testing.T) {
	rows := []vmRow{defaultRow("u1", "web-01")}
	r := workbookdiff.Compare(read(t, workbook(t, defaultKeys, lab, rows...)), read(t, workbook(t, defaultKeys, [2]string{"", ""}, rows...)))
	if len(r.Warnings) != 0 {
		t.Errorf("an unknown cluster is not a different cluster: %v", r.Warnings)
	}
}

func TestAWorkbookOfMoreThanOneClusterIsRefused(t *testing.T) {
	data := workbook(t, defaultKeys, lab, defaultRow("u1", "a"), with(defaultRow("u2", "b")))
	f, _ := excelize.OpenReader(bytes.NewReader(data))
	_ = f.SetCellStr("Virtual machines", "J3", "uid-other") // the second row's Cluster UID
	var b bytes.Buffer
	_ = f.Write(&b)
	_, err := workbookdiff.Read(b.Bytes())
	if err == nil || !strings.Contains(err.Error(), "more than one cluster") {
		t.Fatalf("%v", err)
	}
}

func TestTheIssuesSheetIsCarriedSoAPartialWorkbookNeverLooksComplete(t *testing.T) {
	data := workbook(t, defaultKeys, lab, defaultRow("u1", "web-01"))
	f, _ := excelize.OpenReader(bytes.NewReader(data))
	_, _ = f.NewSheet("Issues")
	_ = f.SetSheetRow("Issues", "A1", &[]any{"Where", "Problem", "Detail"})
	_ = f.SetSheetRow("Issues", "A2", &[]any{"Virtual machines", "Refused", "The cluster refused list virtualmachines."})
	var b bytes.Buffer
	_ = f.Write(&b)
	book := read(t, b.Bytes())
	r := workbookdiff.Compare(book, read(t, workbook(t, defaultKeys, lab, defaultRow("u1", "web-01"))))
	if r.Old.IssueCount != 1 || len(r.Old.Issues) != 1 || r.Old.Issues[0] != (workbookdiff.Issue{Where: "Virtual machines", Problem: "Refused", Detail: "The cluster refused list virtualmachines."}) || r.New.IssueCount != 0 {
		t.Errorf("%+v %+v", r.Old, r.New)
	}
}

func TestLongValuesAreComparedWholeAndShownCut(t *testing.T) {
	long := strings.Repeat("x", 5000)
	r := compare(t, defaultKeys, defaultKeys,
		[]vmRow{with(defaultRow("u1", "a"), "node", long+"1")},
		[]vmRow{with(defaultRow("u1", "a"), "node", long+"2")})
	if len(r.Changed) != 1 {
		t.Fatalf("values that differ only after the cut are still different: %+v", r)
	}
	c := r.Changed[0].Changes[0]
	if len([]rune(c.Old)) > 1100 || !strings.Contains(c.Old, "5001 characters") {
		t.Errorf("the shown value is cut and says how long it was: %d %.60s", len(c.Old), c.Old[len(c.Old)-60:])
	}
}

// ---- reading untrusted files ----

func problemOf(t testing.TB, data []byte) string {
	t.Helper()
	_, err := workbookdiff.Read(data)
	if err == nil {
		t.Fatal("the file was accepted")
	}
	return err.Error()
}

func TestAFileThatIsNotAWorkbookIsRefusedInPlainWords(t *testing.T) {
	if got := problemOf(t, []byte("hello")); !strings.Contains(got, "not an Excel workbook") {
		t.Error(got)
	}
}

func TestAWorkbookWithNoVirtualMachinesSheetSaysSo(t *testing.T) {
	f := excelize.NewFile()
	_ = f.SetSheetName("Sheet1", "vInfo")
	var b bytes.Buffer
	_ = f.Write(&b)
	got := problemOf(t, b.Bytes())
	if !strings.Contains(got, "Virtual machines") || !strings.Contains(got, "VirtLens workbook") {
		t.Error(got)
	}
}

func TestAWorkbookWithNoUIDColumnCannotMatchVMs(t *testing.T) {
	got := problemOf(t, workbook(t, []string{"name", "namespace"}, lab, defaultRow("u1", "a")))
	if !strings.Contains(got, "UID") {
		t.Error(got)
	}
}

func TestMoreThanTenThousandVMsAreRefused(t *testing.T) {
	rows := make([]vmRow, workbookdiff.MaxVMs+1)
	for i := range rows {
		rows[i] = vmRow{"uid": fmt.Sprint("u", i)}
	}
	got := problemOf(t, workbook(t, []string{"uid"}, lab, rows...))
	if !strings.Contains(got, "10 000") {
		t.Error(got)
	}
}

// padded is a workbook with an extra part that expands to size bytes of zeros.
func padded(t testing.TB, valid []byte, name string, size int) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(valid), int64(len(valid)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		w, _ := zw.Create(f.Name)
		rc, _ := f.Open()
		_, _ = io.Copy(w, rc)
		_ = rc.Close()
	}
	w, _ := zw.Create(name)
	chunk := make([]byte, 1<<20)
	for n := 0; n < size; n += len(chunk) {
		_, _ = w.Write(chunk)
	}
	_ = zw.Close()
	return out.Bytes()
}

func TestAZipBombIsRefusedBeforeItIsExpanded(t *testing.T) {
	valid := workbook(t, defaultKeys, lab, defaultRow("u1", "a"))
	bomb := padded(t, valid, "xl/padding.bin", 300<<20)
	if len(bomb) > 1<<20 {
		t.Fatalf("the test file is not small (%d bytes), so it is not a bomb", len(bomb))
	}
	if got := problemOf(t, bomb); !strings.Contains(got, "256 MiB once expanded") {
		t.Error(got)
	}
}

func TestExternalEntitiesInTheXMLAreNeverReadOrExpanded(t *testing.T) {
	secret := t.TempDir() + "/secret.txt"
	if err := os.WriteFile(secret, []byte("TOP-SECRET-CONTENT"), 0o600); err != nil {
		t.Fatal(err)
	}
	valid := workbook(t, defaultKeys, lab, defaultRow("u1", "a"))
	zr, _ := zip.NewReader(bytes.NewReader(valid), int64(len(valid)))
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		w, _ := zw.Create(f.Name)
		rc, _ := f.Open()
		body, _ := io.ReadAll(rc)
		_ = rc.Close()
		if f.Name == "xl/sharedStrings.xml" {
			s := string(body)
			dtd := fmt.Sprintf(`<!DOCTYPE sst [<!ENTITY xxe SYSTEM "file://%s"><!ENTITY a "aaaaaaaaaa"><!ENTITY b "&a;&a;&a;&a;&a;&a;&a;&a;&a;&a;">]>`, secret)
			i := strings.Index(s, "?>") + 2
			s = s[:i] + dtd + s[i:]
			s = strings.Replace(s, ">web-01<", ">&xxe;&b;<", 1)
			body = []byte(s)
		}
		_, _ = w.Write(body)
	}
	_ = zw.Close()
	b, err := workbookdiff.Read(out.Bytes())
	if err == nil {
		r := workbookdiff.Compare(b, read(t, valid))
		if s := fmt.Sprintf("%+v", r); strings.Contains(s, "TOP-SECRET") || strings.Contains(s, "aaaaaaaaaa") {
			t.Fatalf("an entity was expanded: %.300s", s)
		}
	}
}

// editPart rewrites one part of a workbook.
func editPart(t testing.TB, valid []byte, name string, edit func(string) string) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(valid), int64(len(valid)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		w, _ := zw.Create(f.Name)
		rc, _ := f.Open()
		body, _ := io.ReadAll(rc)
		_ = rc.Close()
		if f.Name == name {
			body = []byte(edit(string(body)))
		}
		_, _ = w.Write(body)
	}
	_ = zw.Close()
	return out.Bytes()
}

func TestAFormulaIsReadAsItsStoredResultAndNeverCalculated(t *testing.T) {
	data := workbook(t, defaultKeys, lab, defaultRow("u1", "a"), defaultRow("u2", "b"))
	// A2 holds a formula and the result stored with it; A3 holds a formula and no result.
	edited := editPart(t, data, "xl/worksheets/sheet2.xml", func(s string) string {
		for _, c := range []struct{ ref, xml string }{
			{"A2", `<c r="A2" t="str"><f>1+1</f><v>stored</v></c>`},
			{"A3", `<c r="A3"><f>1+1</f></c>`},
		} {
			i := strings.Index(s, `<c r="`+c.ref+`"`)
			j := i + strings.Index(s[i:], "</c>") + len("</c>")
			s = s[:i] + c.xml + s[j:]
		}
		return s
	})
	r := workbookdiff.Compare(read(t, edited), read(t, data))
	got := map[string]string{}
	for _, c := range r.Changed {
		got[c.UID] = c.Changes[0].Old
	}
	if len(got) != 2 || got["u1"] != "stored" || got["u2"] != "" {
		t.Fatalf("a formula is read as its stored result, empty when none, and never calculated (2): %v", got)
	}
}

func TestReadingNeverWritesToTheDisk(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	long := strings.Repeat("y", 20<<20) // over excelize's own 16 MiB limit for one part
	data := workbook(t, defaultKeys, lab, with(defaultRow("u1", "a"), "node", long))
	if _, err := workbookdiff.Read(data); err != nil {
		t.Fatal(err)
	}
	left, _ := os.ReadDir(tmp)
	if len(left) != 0 {
		t.Errorf("files were written: %v", left)
	}
}

// ---- real workbooks ----

func TestSheetAndHeadingsOfTheRealWorkbookAreWhatTheDiffReads(t *testing.T) {
	var b bytes.Buffer
	if err := export.Workbook(&b, demo.Snapshot(), export.Info{Version: "t", ClusterFallback: "demo"}); err != nil {
		t.Fatal(err)
	}
	book := read(t, b.Bytes())
	again := read(t, b.Bytes())
	r := workbookdiff.Compare(book, again)
	if len(r.Changed)+len(r.Added)+len(r.Removed) != 0 || r.Unchanged < 40 || len(r.OnlyOld)+len(r.OnlyNew) != 0 {
		t.Fatalf("the demo workbook against itself: %d unchanged, %d added, %d removed, %d changed", r.Unchanged, len(r.Added), len(r.Removed), len(r.Changed))
	}
	if r.Old.Cluster == "" {
		t.Error("the cluster is not read")
	}
}

func TestAUIDMoreThanOneRowOfTheNewWorkbookHoldsIsNeitherAddedNorChanged(t *testing.T) {
	old := []vmRow{defaultRow("u1", "web-01")}
	now := []vmRow{defaultRow("u1", "web-01"), defaultRow("dup", "a"), defaultRow("dup", "b")}
	r := compare(t, defaultKeys, defaultKeys, old, now)
	if len(r.Added)+len(r.Removed)+len(r.Changed) != 0 || r.Unchanged != 1 {
		t.Errorf("added %v removed %v changed %v", r.Added, r.Removed, r.Changed)
	}
	if len(r.Ambiguous) != 1 || r.Ambiguous[0] != (workbookdiff.Ambiguous{UID: "dup", Side: "new", Count: 2}) {
		t.Errorf("%+v", r.Ambiguous)
	}
}

func TestAnUnmatchableRowIsNotCountedAmongTheVMsAndNeverMatchedToAnother(t *testing.T) {
	old := []vmRow{defaultRow("u1", "web-01"), defaultRow("", "one")}
	now := []vmRow{defaultRow("u1", "web-01"), defaultRow("", "two")}
	r := compare(t, defaultKeys, defaultKeys, old, now)
	if r.Old.VMs != 1 || r.New.VMs != 1 || r.Old.NoUID != 1 || len(r.Changed) != 0 || r.Unchanged != 1 {
		t.Errorf("%+v %+v changed %v unchanged %d", r.Old, r.New, r.Changed, r.Unchanged)
	}
}

func TestAnExtraSpaceIsADifference(t *testing.T) {
	r := compare(t, defaultKeys, defaultKeys, []vmRow{defaultRow("u1", "a")}, []vmRow{with(defaultRow("u1", "a"), "node", "node-1 ")})
	if len(r.Changed) != 1 {
		t.Errorf("values are compared as written: %+v", r)
	}
}

// ---- review: damaged and doubtful files ----

func TestASheetThatEndsBeforeItsClosingTagIsRefusedNotReadAsFewerVMs(t *testing.T) {
	rows := []vmRow{}
	for i := 0; i < 50; i++ {
		rows = append(rows, defaultRow(fmt.Sprint("u", i), fmt.Sprint("vm-", i)))
	}
	data := workbook(t, defaultKeys, lab, rows...)
	cut := editPart(t, data, "xl/worksheets/sheet2.xml", func(s string) string { return s[:len(s)/2] })
	if got := problemOf(t, cut); !strings.Contains(got, "cut short or damaged") {
		t.Error(got)
	}
	garbled := editPart(t, data, "xl/worksheets/sheet2.xml", func(s string) string { return strings.Replace(s, "</sheetData>", "</sheetDat", 1) })
	if got := problemOf(t, garbled); !strings.Contains(got, "cut short or damaged") {
		t.Error(got)
	}
}

func TestAWorkbookWithTwoPartsOfOneNameIsRefused(t *testing.T) {
	valid := workbook(t, defaultKeys, lab, defaultRow("u1", "a"))
	zr, _ := zip.NewReader(bytes.NewReader(valid), int64(len(valid)))
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		w, _ := zw.Create(f.Name)
		rc, _ := f.Open()
		_, _ = io.Copy(w, rc)
		_ = rc.Close()
	}
	w, _ := zw.Create("xl/worksheets/sheet2.xml") // the second part of that name; a reader may keep either
	_, _ = w.Write([]byte(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData></sheetData></worksheet>`))
	_ = zw.Close()
	if got := problemOf(t, out.Bytes()); !strings.Contains(got, "two parts with the same name") {
		t.Error(got)
	}
}

func TestWorkbooksThatDifferOnlyInTheClusterIDWarnAndNameTheIDs(t *testing.T) {
	rows := []vmRow{defaultRow("u1", "web-01")}
	r := workbookdiff.Compare(read(t, workbook(t, defaultKeys, [2]string{"lab", "uid-1"}, rows...)), read(t, workbook(t, defaultKeys, [2]string{"lab", "uid-2"}, rows...)))
	if len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "uid-1") || !strings.Contains(r.Warnings[0], "uid-2") {
		t.Errorf("%v", r.Warnings)
	}
}

func TestExactlyTenThousandVMsAreAccepted(t *testing.T) {
	rows := make([]vmRow, workbookdiff.MaxVMs)
	for i := range rows {
		rows[i] = vmRow{"uid": fmt.Sprint("u", i)}
	}
	b, err := workbookdiff.Read(workbook(t, []string{"uid"}, lab, rows...))
	if err != nil {
		t.Fatal(err)
	}
	if r := workbookdiff.Compare(b, b); r.Unchanged != workbookdiff.MaxVMs {
		t.Errorf("unchanged %d", r.Unchanged)
	}
}
