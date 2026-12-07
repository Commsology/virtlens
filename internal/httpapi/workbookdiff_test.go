package httpapi_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/export"
	"github.com/neil1taylor/virtlens/internal/tables"
)

const diffPath = "/api/v1/workbook-diff"

func demoWorkbookBytes(t testing.TB) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := export.Workbook(&b, demo.Snapshot(), export.Info{Version: "t", ClusterFallback: "demo"}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// editedWorkbook is the workbook with the status of the VM on row 2 changed and the VM on row 3 removed.
func editedWorkbook(t testing.TB, data []byte) []byte {
	t.Helper()
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	_ = f.SetCellStr("Virtual machines", "C2", "Changed-by-test")
	if err := f.RemoveRow("Virtual machines", 3); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// vmsWorkbook is a workbook whose Virtual machines sheet lists n VMs, with only the VM and UID columns.
func vmsWorkbook(t testing.TB, n int) []byte {
	t.Helper()
	vms, _ := tables.Get("vms")
	head := map[string]string{}
	for _, c := range vms.Columns {
		head[c.Key] = tables.HeaderOf(c)
	}
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	_ = f.SetSheetName("Sheet1", "Virtual machines")
	_ = f.SetSheetRow("Virtual machines", "A1", &[]any{head["name"], head["uid"]})
	for i := 0; i < n; i++ {
		ref, _ := excelize.CoordinatesToCellName(1, i+2)
		_ = f.SetSheetRow("Virtual machines", ref, &[]any{fmt.Sprint("vm-", i), fmt.Sprint("uid-", i)})
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func twoFiles(t testing.TB, oldData, newData []byte) (io.Reader, string) {
	t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for _, p := range []struct {
		field string
		data  []byte
	}{{"old", oldData}, {"new", newData}} {
		if p.data == nil {
			continue
		}
		part, _ := w.CreateFormFile(p.field, p.field+".xlsx")
		_, _ = part.Write(p.data)
	}
	_ = w.Close()
	return &b, w.FormDataContentType()
}

func postDiff(t testing.TB, base string, oldData, newData []byte, opts ...reqOpt) resp {
	t.Helper()
	body, ct := twoFiles(t, oldData, newData)
	return send(t, "POST", base+diffPath, body, ct, opts...)
}

type diffBody struct {
	Old, New struct {
		FileName, Cluster string
		VMs               int
	}
	Summary struct{ Added, Removed, Changed, Unchanged int }
	Added   []struct{ UID, Name, Namespace string }
	Removed []struct{ UID, Name, Namespace string }
	Changed []struct {
		UID, Name string
		Changes   []struct{ Column, Old, New string }
	}
	ListLimit int
	Truncated struct{ Added, Removed, Changed bool }
	Warnings  []string
}

func decodeDiff(t testing.TB, r resp) diffBody {
	t.Helper()
	var d diffBody
	if err := json.Unmarshal(r.Body, &d); err != nil {
		t.Fatalf("not JSON: %.300s", r.Body)
	}
	return d
}

func diffToken(t testing.TB, base string) string {
	t.Helper()
	var out struct {
		CSRFToken string `json:"csrfToken"`
	}
	r := send(t, "GET", base+diffPath, nil, "")
	if err := json.Unmarshal(r.Body, &out); err != nil || out.CSRFToken == "" {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	return out.CSRFToken
}

func TestTheDiffPageGetsATokenBeforeItUploadsAnything(t *testing.T) {
	srv := newDemoServer(t)
	if diffToken(t, srv.URL) == "" {
		t.Fatal("no token")
	}
}

func TestADiffWithoutTheCSRFTokenIsRefused(t *testing.T) {
	srv := newDemoServer(t)
	base := demoWorkbookBytes(t)
	for name, opt := range map[string]reqOpt{"none": func(*http.Request) {}, "wrong": withCSRF("not-the-token")} {
		if r := postDiff(t, srv.URL, base, base, opt); r.StatusCode != 403 {
			t.Errorf("%s token: %d %s", name, r.StatusCode, r.Body)
		}
	}
}

func TestTwoWorkbooksAreComparedAndTheAnswerListsWhatChanged(t *testing.T) {
	srv := newDemoServer(t)
	token := diffToken(t, srv.URL)
	base := demoWorkbookBytes(t)
	r := postDiff(t, srv.URL, base, editedWorkbook(t, base), withCSRF(token))
	if r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	d := decodeDiff(t, r)
	if d.Old.FileName != "old.xlsx" || d.New.FileName != "new.xlsx" || d.Old.VMs != 50 || d.New.VMs != 49 || d.Old.Cluster == "" {
		t.Errorf("%+v %+v", d.Old, d.New)
	}
	if d.Summary.Added != 0 || d.Summary.Removed != 1 || d.Summary.Changed != 1 || d.Summary.Unchanged != 48 {
		t.Errorf("%+v", d.Summary)
	}
	if len(d.Removed) != 1 || len(d.Changed) != 1 || len(d.Changed[0].Changes) != 1 || d.Changed[0].Changes[0].Column != "Status" || d.Changed[0].Changes[0].New != "Changed-by-test" {
		t.Errorf("%s", r.Body)
	}
	if d.ListLimit != 500 || d.Truncated.Added || d.Truncated.Removed || d.Truncated.Changed {
		t.Errorf("%+v", d)
	}
}

func TestAListLongerThanTheLimitIsCutAndSaysSo(t *testing.T) {
	srv := newDemoServer(t)
	token := diffToken(t, srv.URL)
	r := postDiff(t, srv.URL, vmsWorkbook(t, 1), vmsWorkbook(t, 700), withCSRF(token))
	d := decodeDiff(t, r)
	if r.StatusCode != 200 || d.Summary.Added != 699 || len(d.Added) != 500 || !d.Truncated.Added || d.Truncated.Removed {
		t.Fatalf("%d added %d listed %d truncated %v", r.StatusCode, d.Summary.Added, len(d.Added), d.Truncated)
	}
}

func TestADiffThatCannotBeMadeSaysWhichFileAndWhy(t *testing.T) {
	srv := newDemoServer(t)
	token := diffToken(t, srv.URL)
	base := demoWorkbookBytes(t)
	for _, c := range []struct {
		name    string
		old, nw []byte
		status  int
		want    string
	}{
		{"old is text", []byte("just text"), base, 400, "old workbook"},
		{"new is text", base, []byte("just text"), 400, "new workbook"},
		{"rvtools as new", base, rvtoolsFile(t, "a"), 400, "Virtual machines"},
		{"no new part", base, nil, 400, "new"},
		{"no old part", nil, base, 400, "old"},
	} {
		r := postDiff(t, srv.URL, c.old, c.nw, withCSRF(token))
		if r.StatusCode != c.status || !strings.Contains(string(r.Body), c.want) {
			t.Errorf("%s: %d %s", c.name, r.StatusCode, r.Body)
		}
	}
	if r := send(t, "POST", srv.URL+diffPath, strings.NewReader("{}"), "application/json", withCSRF(token)); r.StatusCode != 400 {
		t.Errorf("not a multipart form: %d %s", r.StatusCode, r.Body)
	}
}

func TestAFileOver50MBIsRefused(t *testing.T) {
	srv := newDemoServer(t)
	token := diffToken(t, srv.URL)
	r := postDiff(t, srv.URL, make([]byte, 51<<20), demoWorkbookBytes(t), withCSRF(token))
	if r.StatusCode != 413 || !strings.Contains(string(r.Body), "50 MB") {
		t.Errorf("%d %.200s", r.StatusCode, r.Body)
	}
}

func TestADiffCreatesNoFileOnDiskAndKeepsNothing(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	cwd := t.TempDir()
	t.Chdir(cwd)
	srv := newDemoServer(t)
	token := diffToken(t, srv.URL)
	base := demoWorkbookBytes(t)
	if r := postDiff(t, srv.URL, base, editedWorkbook(t, base), withCSRF(token)); r.StatusCode != 200 {
		t.Fatalf("%d %.200s", r.StatusCode, r.Body)
	}
	noFilesLeft(t, tmp)
	noFilesLeft(t, cwd)
	if decodeCheck(t, send(t, "GET", srv.URL+checkPath, nil, "")).Loaded {
		t.Error("a file is held after the diff")
	}
}

func TestTheDiffNeedsASessionAndTheSessionsToken(t *testing.T) {
	e := newInvEnv(t, nil)
	base := vmsWorkbook(t, 2)
	if r := e.do(t, "GET", diffPath, nil); r.StatusCode != 401 {
		t.Errorf("GET: %d", r.StatusCode)
	}
	if r := postDiff(t, e.srv.URL, base, base); r.StatusCode != 401 {
		t.Errorf("POST without a session: %d", r.StatusCode)
	}
	cookie, csrf := e.signIn(t, "tok-alice")
	if r := postDiff(t, e.srv.URL, base, base, withCookies(cookie)); r.StatusCode != 403 {
		t.Errorf("no token: %d", r.StatusCode)
	}
	if r := postDiff(t, e.srv.URL, base, base, withCookies(cookie), withCSRF(csrf)); r.StatusCode != 200 {
		t.Errorf("%d %s", r.StatusCode, r.Body)
	}
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }

// twoFilesAndExtra is the two workbooks and a third part the comparison ignores.
func twoFilesAndExtra(t testing.TB, oldData, newData, extra []byte) (io.Reader, string) {
	t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for _, p := range []struct {
		field string
		data  []byte
	}{{"old", oldData}, {"new", newData}, {"extra", extra}} {
		part, _ := w.CreateFormFile(p.field, p.field+".xlsx")
		_, _ = part.Write(p.data)
	}
	_ = w.Close()
	return &b, w.FormDataContentType()
}
