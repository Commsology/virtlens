package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/legacy"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
)

const exportPath = "/api/v1/export"

func exportServer(tune func(*httpapi.Config)) http.Handler {
	cfg := httpapi.Config{Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: demo.Snapshot(), Version: "v1.2.3"}
	if tune != nil {
		tune(&cfg)
	}
	return httpapi.New(cfg)
}

func exportGet(h http.Handler, query string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, exportPath+"?"+query, nil))
	return rec
}

func TestEachFormatIsAFileWithItsTypeAndNameAndIsNeverCached(t *testing.T) {
	h := exportServer(nil)
	for format, c := range map[string]struct{ typ, name string }{
		"html":    {"text/html; charset=utf-8", `^attachment; filename="virtlens-demo-cluster-\d{8}-\d{4}\.html"$`},
		"json":    {"application/json", `\.json"$`},
		"ansible": {"application/yaml; charset=utf-8", `-inventory\.yml"$`},
		"pdf":     {"application/pdf", `-summary\.pdf"$`},
	} {
		rec := exportGet(h, "format="+format)
		if rec.Code != 200 {
			t.Fatalf("%s: %d %s", format, rec.Code, rec.Body)
		}
		if got := rec.Header().Get("Content-Type"); got != c.typ {
			t.Errorf("%s: Content-Type %q, want %q", format, got, c.typ)
		}
		if !regexp.MustCompile(c.name).MatchString(rec.Header().Get("Content-Disposition")) {
			t.Errorf("%s: Content-Disposition %q", format, rec.Header().Get("Content-Disposition"))
		}
		if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: headers %v", format, rec.Header())
		}
		if rec.Body.Len() == 0 {
			t.Errorf("%s: empty", format)
		}
	}
	if rec := exportGet(h, ""); rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
		t.Errorf("no format should mean the HTML report: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
}

func TestTheHTMLDownloadCarriesItsOwnPolicyThatForbidsEveryFetch(t *testing.T) {
	rec := exportGet(exportServer(nil), "format=html")
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.HasPrefix(csp, "default-src 'none'") {
		t.Errorf("Content-Security-Policy %q", csp)
	}
}

func TestARequestThatNamesSomethingInvalidIsRefusedWithAJSONSentence(t *testing.T) {
	h := exportServer(nil)
	for _, q := range []string{
		"format=docx", "format=json&section=nope", "format=json&namespace=Bad_Name", "format=json&node=a%20b", "format=json&label=a%20b",
		"format=json&namespace=" + strings.Repeat("a,", 101) + "a", "format=json&" + strings.Repeat("section=vms&", 60),
	} {
		rec := exportGet(h, q)
		var body struct{ Error string }
		if rec.Code != 400 || json.Unmarshal(rec.Body.Bytes(), &body) != nil || body.Error == "" {
			t.Errorf("%.60s: %d %.100s", q, rec.Code, rec.Body)
		}
	}
	if rec := exportGet(h, "format=json&section=vms&"+strings.Repeat("x=y&", 5000)); rec.Code != 400 {
		t.Errorf("an oversized query: %d", rec.Code)
	}
}

func TestAnExportOverTheSizeLimitIsRefusedWithASentenceNotCut(t *testing.T) {
	h := exportServer(func(c *httpapi.Config) { c.ExportMaxBytes = 2048 })
	for _, f := range []string{"html", "json", "ansible"} {
		rec := exportGet(h, "format="+f)
		var body struct{ Error string }
		if rec.Code != 413 || json.Unmarshal(rec.Body.Bytes(), &body) != nil || !strings.Contains(body.Error, "narrow") {
			t.Errorf("%s: %d %.200s", f, rec.Code, rec.Body)
		}
	}
	if rec := exportGet(h, "format=json&section=nodes&namespace=nothing"); rec.Code != 200 && rec.Code != 413 {
		t.Errorf("%d", rec.Code)
	}
}

func TestAnExportIsReadOnlyAndTakesNoBody(t *testing.T) {
	rec := httptest.NewRecorder()
	exportServer(nil).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, exportPath+"?format=json", strings.NewReader("{}")))
	if rec.Code != 405 {
		t.Errorf("POST: %d", rec.Code)
	}
}

type exportedJSON struct {
	Tables []struct {
		ID   string `json:"id"`
		Rows []struct {
			ID string `json:"id"`
		} `json:"rows"`
	} `json:"tables"`
}

func TestTheSameSelectionGivesTheSameVMsInEveryFormat(t *testing.T) {
	h := exportServer(nil)
	const sel = "namespace=prod,dev&label=app"
	var doc exportedJSON
	if err := json.Unmarshal(exportGet(h, "format=json&"+sel).Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	var vms []string
	for _, tb := range doc.Tables {
		if tb.ID == "vms" {
			for _, r := range tb.Rows {
				vms = append(vms, r.ID)
			}
		}
	}
	if len(vms) == 0 {
		t.Fatal("no VMs selected")
	}
	page := exportGet(h, "format=html&"+sel).Body.String()
	yml := exportGet(h, "format=ansible&"+sel).Body.String()
	pdf := exportGet(h, "format=pdf&"+sel).Body.String()
	for _, id := range vms {
		if !strings.Contains(page, `data-row="`+id+`"`) {
			t.Errorf("%s is not in the HTML", id)
		}
		if !strings.Contains(yml, `virtlens_id: !unsafe "`+id+`"`) {
			t.Errorf("%s is not in the inventory", id)
		}
	}
	if got := strings.Count(yml, "virtlens_id: "); got != len(vms) {
		t.Errorf("%d hosts, want %d", got, len(vms))
	}
	if !strings.Contains(pdf, "VMs: "+itoa(len(vms))) {
		t.Errorf("the summary does not count %d VMs", len(vms))
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func TestAnExportNeedsASession(t *testing.T) {
	e := newInvEnv(t, nil)
	if r := e.do(t, "GET", exportPath+"?format=json", nil); r.StatusCode != 401 {
		t.Errorf("without a session: %d", r.StatusCode)
	}
}

// A limited user's export is built from that user's own snapshot: another
// team's names never appear, in any format, even when the request asks for them.
func TestALimitedUsersExportNeverHoldsAnotherTeamsData(t *testing.T) {
	e := newInvEnv(t, func(o *invOpts) { o.exportSlots = 8 })
	admin, _ := e.signIn(t, "tok-admin")
	if r := e.get(t, exportPath+"?format=json", admin); !strings.Contains(string(r.Body), "b-vm") {
		t.Fatal("the full-read user's export does not hold team-b's VM, so the test proves nothing")
	}
	alice, _ := e.signIn(t, "tok-alice")
	// A report says which selection it holds, so a name the request itself carries
	// (team-b, node-c) is in its answer; the rows and names of those teams are never.
	all := []string{"b-vm", "c-vm", "node-b", "node-c", "team-c", "team-b"}
	rows := []string{"b-vm", "c-vm"}
	for _, f := range []string{"html", "json", "ansible", "pdf"} {
		for _, q := range []string{"", "&namespace=team-b", "&node=node-c", "&section=vms,nodes"} {
			foreign := all
			if q == "&namespace=team-b" || q == "&node=node-c" {
				foreign = rows
			}
			r := e.get(t, exportPath+"?format="+f+q, alice)
			if r.StatusCode != 200 {
				t.Errorf("%s%s: %d %s", f, q, r.StatusCode, r.Body)
				continue
			}
			body := string(r.Body)
			for _, s := range foreign {
				if strings.Contains(body, s) {
					t.Errorf("%s%s: another team's name %q reached a limited user", f, q, s)
				}
			}
			if q == "" && f != "pdf" && !strings.Contains(body, "a-vm") {
				t.Errorf("%s: alice's own VM is missing", f)
			}
		}
	}
	var doc struct {
		Scope struct {
			Kind       string
			Namespaces []string
		}
		ExportedBy string `json:"exportedBy"`
	}
	if err := json.Unmarshal(e.get(t, exportPath+"?format=json", alice).Body, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Scope.Kind != "Limited" || len(doc.Scope.Namespaces) != 1 || doc.ExportedBy != "alice" {
		t.Errorf("scope %+v by %q", doc.Scope, doc.ExportedBy)
	}
	if v := e.cluster.Violations(); len(v) != 0 {
		t.Fatalf("writes: %v", v)
	}
}

func TestTheExportAnswersMatchTheOpenAPIContract(t *testing.T) {
	loader := openapi3.NewLoader()
	doc, err := loader.LoadFromFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	router, err := legacy.NewRouter(doc)
	if err != nil {
		t.Fatal(err)
	}
	openapi3filter.RegisterBodyDecoder("text/html", openapi3filter.FileBodyDecoder)
	openapi3filter.RegisterBodyDecoder("application/yaml", openapi3filter.FileBodyDecoder)
	openapi3filter.RegisterBodyDecoder("application/pdf", openapi3filter.FileBodyDecoder)
	h := exportServer(func(c *httpapi.Config) { c.ExportMaxBytes = 2 << 20 })
	for _, c := range []struct {
		q      string
		status int
	}{
		{"format=html", 200}, {"format=json&section=vms,disks&namespace=prod&node=node-1&label=app", 200},
		{"format=ansible", 200}, {"format=pdf", 200}, {"format=docx", 400}, {"format=json&section=nope", 400},
		{"format=json&label=a%20b", 400}, {"format=json&section=vms,nodes,disks,nics,networks,findings&namespace=prod,dev,data,edge&label=a&label=b", 200},
	} {
		req := httptest.NewRequest(http.MethodGet, exportPath+"?"+c.q, nil)
		route, params, err := router.FindRoute(req)
		if err != nil {
			t.Fatalf("%s: the contract has no such route: %v", c.q, err)
		}
		in := &openapi3filter.RequestValidationInput{Request: req, PathParams: params, Route: route}
		if err := openapi3filter.ValidateRequest(context.Background(), in); err != nil {
			t.Errorf("%s: request does not match the contract: %v", c.q, err)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.status {
			t.Errorf("%s: status %d, want %d", c.q, rec.Code, c.status)
		}
		out := &openapi3filter.ResponseValidationInput{RequestValidationInput: in, Status: rec.Code, Header: rec.Header(), Options: &openapi3filter.Options{IncludeResponseStatus: true}}
		out.SetBodyBytes(rec.Body.Bytes())
		if err := openapi3filter.ValidateResponse(context.Background(), out); err != nil {
			t.Errorf("%s: response does not match the contract: %v", c.q, err)
		}
	}
}
