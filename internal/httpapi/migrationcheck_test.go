package httpapi_test

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

const checkPath = "/api/v1/migration-check"

// rvtoolsFile is a minimal RVTools workbook: a vInfo sheet with the named VMs.
func rvtoolsFile(t testing.TB, names ...string) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	_ = f.SetSheetName("Sheet1", "vInfo")
	for i, h := range []string{"VM", "Powerstate", "Template", "CPUs", "Memory", "VM ID"} {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellStr("vInfo", cell, h)
	}
	for r, n := range names {
		for i, v := range []string{n, "poweredOn", "False", "2", "4096", "vm-" + n} {
			cell, _ := excelize.CoordinatesToCellName(i+1, r+2)
			_ = f.SetCellStr("vInfo", cell, v)
		}
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func multipartBody(t testing.TB, field, filename string, content []byte) (io.Reader, string) {
	t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	p, err := w.CreateFormFile(field, filename)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = p.Write(content)
	_ = w.Close()
	return &b, w.FormDataContentType()
}

func send(t testing.TB, method, url string, body io.Reader, contentType string, opts ...reqOpt) resp {
	t.Helper()
	req, _ := http.NewRequest(method, url, body)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for _, o := range opts {
		o(req)
	}
	c := &http.Client{Transport: &http.Transport{DisableCompression: true}}
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return resp{res, b}
}

func upload(t testing.TB, base string, content []byte, opts ...reqOpt) resp {
	t.Helper()
	body, ct := multipartBody(t, "file", "vcenter.xlsx", content)
	return send(t, "POST", base+checkPath, body, ct, opts...)
}

type checkBody struct {
	Loaded    bool   `json:"loaded"`
	CSRFToken string `json:"csrfToken"`
	FileName  string `json:"fileName"`
	Report    *struct {
		Summary struct {
			VMwareVMs, Matched, Unmatched, OpenShiftUnmatched int
		} `json:"summary"`
		Matched []struct {
			VMware, Method string
			OpenShift      struct{ Namespace, Name string }
		} `json:"matched"`
		Unmatched []struct{ VMware string } `json:"unmatched"`
	} `json:"report"`
}

func decodeCheck(t testing.TB, r resp) checkBody {
	t.Helper()
	var c checkBody
	if err := json.Unmarshal(r.Body, &c); err != nil {
		t.Fatalf("not JSON: %.300s", r.Body)
	}
	return c
}

func firstDemoVMName(t testing.TB, base string) string {
	t.Helper()
	r := send(t, "GET", base+"/api/v1/tables/vms?pageSize=1", nil, "")
	var out struct {
		Rows []struct{ ID string } `json:"rows"`
	}
	if err := json.Unmarshal(r.Body, &out); err != nil || len(out.Rows) == 0 {
		t.Fatalf("%v %.200s", err, r.Body)
	}
	_, name, _ := strings.Cut(out.Rows[0].ID, "/")
	return name
}

// ---- demo mode: no sign-in, one holder for the whole process ----

func TestBeforeAnUploadTheCheckIsEmptyAndHandsOutACSRFToken(t *testing.T) {
	srv := newDemoServer(t)
	c := decodeCheck(t, send(t, "GET", srv.URL+checkPath, nil, ""))
	if c.Loaded || c.CSRFToken == "" || c.Report != nil {
		t.Errorf("%+v", c)
	}
}

func TestAnUploadWithoutTheCSRFTokenIsRefusedAndNothingIsKept(t *testing.T) {
	srv := newDemoServer(t)
	for name, opt := range map[string]reqOpt{"none": func(*http.Request) {}, "wrong": withCSRF("not-the-token")} {
		if r := upload(t, srv.URL, rvtoolsFile(t, "a"), opt); r.StatusCode != 403 {
			t.Errorf("%s token: %d %s", name, r.StatusCode, r.Body)
		}
	}
	if decodeCheck(t, send(t, "GET", srv.URL+checkPath, nil, "")).Loaded {
		t.Error("a refused upload was kept")
	}
}

func TestAnUploadIsMatchedToTheDemoClusterAndKeptForLaterReads(t *testing.T) {
	srv := newDemoServer(t)
	token := decodeCheck(t, send(t, "GET", srv.URL+checkPath, nil, "")).CSRFToken
	name := firstDemoVMName(t, srv.URL)
	r := upload(t, srv.URL, rvtoolsFile(t, strings.ToUpper(name), "not-on-the-cluster"), withCSRF(token))
	if r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	c := decodeCheck(t, r)
	if !c.Loaded || c.FileName != "vcenter.xlsx" || c.Report == nil || c.Report.Summary.VMwareVMs != 2 ||
		len(c.Report.Matched) != 1 || c.Report.Matched[0].Method != "name" || len(c.Report.Unmatched) != 1 || c.Report.Unmatched[0].VMware != "not-on-the-cluster" {
		t.Fatalf("%s", r.Body)
	}
	if c.Report.Summary.OpenShiftUnmatched == 0 {
		t.Error("the other demo VMs should be listed as unmatched on the cluster side")
	}
	again := decodeCheck(t, send(t, "GET", srv.URL+checkPath, nil, ""))
	if !again.Loaded || again.Report == nil || len(again.Report.Matched) != 1 {
		t.Errorf("a later read: %+v", again)
	}
	if res := send(t, "POST", srv.URL+checkPath+"/clear", nil, "", withCSRF(token)); res.StatusCode != 204 {
		t.Fatalf("clear: %d %s", res.StatusCode, res.Body)
	}
	if decodeCheck(t, send(t, "GET", srv.URL+checkPath, nil, "")).Loaded {
		t.Error("the file is still held after clear")
	}
}

func TestClearNeedsTheCSRFTokenToo(t *testing.T) {
	srv := newDemoServer(t)
	if r := send(t, "POST", srv.URL+checkPath+"/clear", nil, ""); r.StatusCode != 403 {
		t.Errorf("clear without a token: %d", r.StatusCode)
	}
}

func TestAFileThatIsNotAnRVToolsExportIsRefusedWithAReason(t *testing.T) {
	srv := newDemoServer(t)
	token := decodeCheck(t, send(t, "GET", srv.URL+checkPath, nil, "")).CSRFToken
	r := upload(t, srv.URL, []byte("just text"), withCSRF(token))
	if r.StatusCode != 400 || !strings.Contains(string(r.Body), "Excel") {
		t.Errorf("%d %s", r.StatusCode, r.Body)
	}
	r = send(t, "POST", srv.URL+checkPath, strings.NewReader("{}"), "application/json", withCSRF(token))
	if r.StatusCode != 400 {
		t.Errorf("a body that is not a multipart form: %d %s", r.StatusCode, r.Body)
	}
	body, ct := multipartBody(t, "other", "x.xlsx", rvtoolsFile(t, "a"))
	r = send(t, "POST", srv.URL+checkPath, body, ct, withCSRF(token))
	if r.StatusCode != 400 || !strings.Contains(string(r.Body), "file") {
		t.Errorf("a form with no file part: %d %s", r.StatusCode, r.Body)
	}
}

// ---- nothing reaches the disk ----

func noFilesLeft(t *testing.T, dir string) {
	t.Helper()
	left, _ := os.ReadDir(dir)
	if len(left) != 0 {
		t.Fatalf("%d file(s) were created in the temporary directory, first %s", len(left), left[0].Name())
	}
}

func TestAnUploadCreatesNoFileOnDisk(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	cwd := t.TempDir()
	t.Chdir(cwd)
	srv := newDemoServer(t)
	token := decodeCheck(t, send(t, "GET", srv.URL+checkPath, nil, "")).CSRFToken
	if r := upload(t, srv.URL, rvtoolsFile(t, "a", "b"), withCSRF(token)); r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	noFilesLeft(t, tmp)
	noFilesLeft(t, cwd)
}

// net/http spools a multipart part larger than 32 MiB to a temporary file when the
// form is read with ParseMultipartForm. The handler reads the part itself.
func TestALargeUploadIsNotSpooledToDiskEvenWhenRefused(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	srv := newDemoServer(t)
	token := decodeCheck(t, send(t, "GET", srv.URL+checkPath, nil, "")).CSRFToken
	junk := make([]byte, 40<<20)
	_, _ = rand.Read(junk)
	if r := upload(t, srv.URL, junk, withCSRF(token)); r.StatusCode != 400 {
		t.Errorf("40 MiB of noise: %d %.200s", r.StatusCode, r.Body)
	}
	noFilesLeft(t, tmp)
}

func TestAFileOver50MiBIsRefused(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	srv := newDemoServer(t)
	token := decodeCheck(t, send(t, "GET", srv.URL+checkPath, nil, "")).CSRFToken
	junk := make([]byte, 51<<20)
	r := upload(t, srv.URL, junk, withCSRF(token))
	if r.StatusCode != 413 || !strings.Contains(string(r.Body), "50 MB") {
		t.Errorf("%d %.200s", r.StatusCode, r.Body)
	}
	noFilesLeft(t, tmp)
}

// ---- signed in: the file belongs to the session ----

func TestTheCheckNeedsASession(t *testing.T) {
	e := newInvEnv(t, nil)
	if r := e.do(t, "GET", checkPath, nil); r.StatusCode != 401 {
		t.Errorf("GET: %d", r.StatusCode)
	}
	if r := upload(t, e.srv.URL, rvtoolsFile(t, "a")); r.StatusCode != 401 {
		t.Errorf("POST: %d", r.StatusCode)
	}
}

func TestASignedInUploadNeedsTheSessionsCSRFToken(t *testing.T) {
	e := newInvEnv(t, nil)
	cookie, csrf := e.signIn(t, "tok-admin")
	if r := upload(t, e.srv.URL, rvtoolsFile(t, "a-vm"), withCookies(cookie)); r.StatusCode != 403 {
		t.Errorf("no token: %d", r.StatusCode)
	}
	if r := upload(t, e.srv.URL, rvtoolsFile(t, "a-vm"), withCookies(cookie), withCSRF("wrong")); r.StatusCode != 403 {
		t.Errorf("wrong token: %d", r.StatusCode)
	}
	r := upload(t, e.srv.URL, rvtoolsFile(t, "a-vm"), withCookies(cookie), withCSRF(csrf))
	if r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	if got := decodeCheck(t, e.get(t, checkPath, cookie)); got.CSRFToken != csrf {
		t.Errorf("the check hands back the session's own token: %q vs %q", got.CSRFToken, csrf)
	}
}

func TestALimitedUserOnlyMatchesAgainstVMsTheyCanRead(t *testing.T) {
	e := newInvEnv(t, nil)
	file := rvtoolsFile(t, "a-vm", "b-vm", "c-vm")

	admin, adminCSRF := e.signIn(t, "tok-admin")
	r := decodeCheck(t, upload(t, e.srv.URL, file, withCookies(admin), withCSRF(adminCSRF)))
	if r.Report.Summary.Matched != 3 {
		t.Fatalf("the full-read user: %+v", r.Report.Summary)
	}

	alice, csrf := e.signIn(t, "tok-alice")
	res := upload(t, e.srv.URL, file, withCookies(alice), withCSRF(csrf))
	if res.StatusCode != 200 {
		t.Fatalf("%d %s", res.StatusCode, res.Body)
	}
	c := decodeCheck(t, res)
	if c.Report.Summary.Matched != 1 || c.Report.Summary.Unmatched != 2 || len(c.Report.Matched) != 1 || c.Report.Matched[0].OpenShift.Namespace != "team-a" {
		t.Fatalf("alice: %s", res.Body)
	}
	if c.Report.Summary.OpenShiftUnmatched != 0 {
		t.Errorf("alice's cluster side: %+v", c.Report.Summary)
	}
	later := e.get(t, checkPath, alice)
	for _, secret := range append(otherTeams[:3:3], "node-b", "node-c") {
		if strings.Contains(string(res.Body), secret) || strings.Contains(string(later.Body), secret) {
			// b-vm is named in alice's own file, so only the cluster-side names are secret
			if secret == "b-vm" || secret == "c-vm" {
				continue
			}
			t.Errorf("another team's data (%q) reached a limited user: %.300s", secret, later.Body)
		}
	}
}

func TestEachSessionHoldsItsOwnFileAndLogoutDropsIt(t *testing.T) {
	e := newInvEnv(t, nil)
	admin, adminCSRF := e.signIn(t, "tok-admin")
	other, _ := e.signIn(t, "tok-admin2")
	upload(t, e.srv.URL, rvtoolsFile(t, "a-vm"), withCookies(admin), withCSRF(adminCSRF))
	if decodeCheck(t, e.get(t, checkPath, other)).Loaded {
		t.Fatal("one session saw another session's file")
	}
	if !decodeCheck(t, e.get(t, checkPath, admin)).Loaded {
		t.Fatal("the uploader's own file is gone")
	}
	if r := e.do(t, "POST", "/api/v1/logout", nil, withCookies(admin), withCSRF(adminCSRF)); r.StatusCode != 204 {
		t.Fatalf("logout %d", r.StatusCode)
	}
	again, _ := e.signIn(t, "tok-admin")
	if decodeCheck(t, e.get(t, checkPath, again)).Loaded {
		t.Fatal("the file survived sign-out")
	}
}

func TestTheCheckMakesNoWriteToTheCluster(t *testing.T) {
	e := newInvEnv(t, nil)
	admin, csrf := e.signIn(t, "tok-admin")
	upload(t, e.srv.URL, rvtoolsFile(t, "a-vm"), withCookies(admin), withCSRF(csrf))
	e.get(t, checkPath, admin)
	if v := e.cluster.Violations(); len(v) != 0 {
		t.Fatalf("writes: %v", v)
	}
}

func TestEachListOfTheReportIsSentOnePageAtATime(t *testing.T) {
	srv := newDemoServer(t)
	token := decodeCheck(t, send(t, "GET", srv.URL+checkPath, nil, "")).CSRFToken
	var names []string
	for i := range 60 {
		names = append(names, "ghost-"+string(rune('a'+i/26))+string(rune('a'+i%26)))
	}
	first := upload(t, srv.URL, rvtoolsFile(t, names...), withCSRF(token))
	var page struct {
		Page     map[string]int `json:"page"`
		PageSize int            `json:"pageSize"`
		Report   struct {
			Summary   struct{ Unmatched int }
			Unmatched []struct{ VMware string }
		}
	}
	if err := json.Unmarshal(first.Body, &page); err != nil {
		t.Fatal(err)
	}
	if page.PageSize != 50 || len(page.Report.Unmatched) != 50 || page.Report.Summary.Unmatched != 60 {
		t.Fatalf("first page: size %d, %d rows, %d in all", page.PageSize, len(page.Report.Unmatched), page.Report.Summary.Unmatched)
	}
	r := send(t, "GET", srv.URL+checkPath+"?unmatchedPage=2&pageSize=10", nil, "")
	page.Report.Unmatched = nil
	if err := json.Unmarshal(r.Body, &page); err != nil {
		t.Fatal(err)
	}
	if page.PageSize != 10 || len(page.Report.Unmatched) != 10 || page.Page["unmatched"] != 2 || page.Report.Summary.Unmatched != 60 {
		t.Fatalf("second page: %+v", page)
	}
	if r := send(t, "GET", srv.URL+checkPath+"?pageSize=100000", nil, ""); r.StatusCode != 400 {
		t.Errorf("an unreasonable page size: %d", r.StatusCode)
	}
}
