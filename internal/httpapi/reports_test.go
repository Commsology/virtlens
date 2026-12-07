package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
	"github.com/neil1taylor/virtlens/internal/reports"
)

func demoHandler() http.Handler {
	return httpapi.New(httpapi.Config{Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: demo.Snapshot()})
}

func getReport(t *testing.T, h http.Handler, url string) (*httptest.ResponseRecorder, reports.Report) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
	var r reports.Report
	if rec.Code == 200 {
		if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
			t.Fatalf("not a report: %.200s", rec.Body.String())
		}
	}
	return rec, r
}

func TestEachReportIsServedInDemoModeAndNeverCached(t *testing.T) {
	for _, id := range []string{"rightsize", "licence", "showback"} {
		rec, r := getReport(t, demoHandler(), "/api/v1/reports/"+id)
		if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" || r.ID != id || len(r.Summary.Cards) == 0 {
			t.Errorf("%s: %d, cache-control %q, %+v", id, rec.Code, rec.Header().Get("Cache-Control"), r)
		}
	}
}

func TestAReportThatDoesNotExistIsNotFound(t *testing.T) {
	if rec, _ := getReport(t, demoHandler(), "/api/v1/reports/nope"); rec.Code != 404 {
		t.Fatalf("%d", rec.Code)
	}
}

// getReportWithRates asks for a report with the showback rates in the header, as the page does, never in the address.
func getReportWithRates(t *testing.T, h http.Handler, rates string) (*httptest.ResponseRecorder, reports.Report) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/reports/showback", nil)
	req.Header.Set("X-VirtLens-Rates", rates)
	h.ServeHTTP(rec, req)
	var r reports.Report
	if rec.Code == 200 {
		if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
			t.Fatalf("not a report: %.200s", rec.Body.String())
		}
	}
	return rec, r
}

func TestShowbackRatesComeFromTheRequestHeaderAndBadOnesAreRefused(t *testing.T) {
	rec, r := getReportWithRates(t, demoHandler(), `{"currency":"USD","vcpu":"10","memory":"2.5","storage":"0.5"}`)
	if rec.Code != 200 || r.Amounts == nil || r.Amounts.Currency != "USD" || len(r.Amounts.Rows) == 0 {
		t.Fatalf("%d %+v", rec.Code, r.Amounts)
	}
	if r.Rates == nil || r.Rates.MemoryGiBMonth == nil || *r.Rates.MemoryGiBMonth != 2.5 {
		t.Errorf("rates %+v", r.Rates)
	}
	// The page sends the value escaped, so a currency symbol that is not ASCII fits in a header.
	if rec, r := getReportWithRates(t, demoHandler(), url.PathEscape(`{"currency":"£","vcpu":"10"}`)); rec.Code != 200 || r.Amounts == nil || r.Amounts.Currency != "£" {
		t.Errorf("escaped header: %d %+v", rec.Code, r.Amounts)
	}
	if _, r := getReport(t, demoHandler(), "/api/v1/reports/showback"); r.Amounts != nil {
		t.Errorf("amounts were worked out with no rate: %+v", r.Amounts)
	}
	for _, bad := range []string{
		`{"vcpu":"-1"}`, `{"vcpu":"abc"}`, `{"vcpu":"NaN"}`, `{"vcpu":"1e30"}`, `{"memory":"Inf"}`,
		`{"currency":"U\"SD"}`, `{"currency":"ABCDEFGHI"}`, `{"currency":"<script>"}`,
		`{"vcpu":"1","vcpu":"2"}`, `{"colour":"red"}`, `not json`, `{"vcpu":"` + strings.Repeat("1", 2000) + `"}`,
	} {
		rec, _ := getReportWithRates(t, demoHandler(), bad)
		if rec.Code != 400 {
			t.Errorf("%.40s: %d, want 400", bad, rec.Code)
		}
		if strings.Contains(rec.Body.String(), "script") {
			t.Errorf("%.40s: the answer echoes the input: %s", bad, rec.Body.String())
		}
	}
}

// A rate in the address would reach proxy and access logs and the browser's history,
// so the address is refused, and the answer says where the rates go.
func TestShowbackRatesInTheAddressAreRefused(t *testing.T) {
	for _, q := range []string{"currency=USD", "vcpu=10", "memory=2", "storage=0.5", "vcpu=-1"} {
		rec, _ := getReport(t, demoHandler(), "/api/v1/reports/showback?"+q)
		if rec.Code != 400 || !strings.Contains(rec.Body.String(), "X-VirtLens-Rates") {
			t.Errorf("?%s: %d %s", q, rec.Code, rec.Body.String())
		}
	}
}

func TestInDemoModeTheRightSizingShowsSampleUsageAndSaysItIsSample(t *testing.T) {
	_, r := getReport(t, demoHandler(), "/api/v1/reports/rightsize")
	if c := r.Summary.Cards[0]; c.Value == nil || c.Reason != "" {
		t.Errorf("%+v", c)
	}
	if !strings.Contains(strings.Join(r.Notes, " "), "made up by the demo") {
		t.Errorf("the report does not say its usage is sample data: %v", r.Notes)
	}
	if !strings.Contains(r.ThresholdsNote, "VirtLens's own thresholds") || len(r.Thresholds) == 0 {
		t.Errorf("%+v", r)
	}
}

func TestReportsNeedASessionAndCountOnlyALimitedUsersNamespaces(t *testing.T) {
	for _, id := range []string{"rightsize", "licence", "showback"} {
		e := newInvEnv(t, nil)
		if r := e.do(t, "GET", "/api/v1/reports/"+id, nil); r.StatusCode != 401 {
			t.Fatalf("%s without a session: %d", id, r.StatusCode)
		}
		if r := e.do(t, "GET", "/api/v1/tables/"+id, nil); r.StatusCode != 401 {
			t.Fatalf("the %s table without a session: %d", id, r.StatusCode)
		}
		alice, _ := e.signIn(t, "tok-alice")
		for _, p := range []string{"/api/v1/reports/" + id, "/api/v1/tables/" + id, "/api/v1/tables/" + id + ".csv"} {
			r := e.get(t, p, alice)
			if r.StatusCode != 200 {
				t.Fatalf("%s: %d %s", p, r.StatusCode, r.Body)
			}
			for _, secret := range otherTeams {
				if strings.Contains(string(r.Body), secret) {
					t.Errorf("%s: %q reached a limited user: %.300s", p, secret, r.Body)
				}
			}
		}
		var rep reports.Report
		_ = json.Unmarshal(e.get(t, "/api/v1/reports/"+id, alice).Body, &rep)
		if !strings.Contains(rep.Scope, "namespaces you can read") {
			t.Errorf("%s: scope %q", id, rep.Scope)
		}
	}
}

// usageAnswers: what Prometheus holds over days for the three teams' VMs, each figure naming its team.
func usageAnswers() map[string]json.RawMessage {
	v := fakeprom.Vector
	return map[string]json.RawMessage{
		"u1-cpu-p95": v(
			[]string{"namespace", "team-a", "name", "a-vm", "0.111"},
			[]string{"namespace", "team-b", "name", "b-vm", "7.777"},
			[]string{"namespace", "team-c", "name", "c-vm", "8.888"}),
		"u3-data-age": v(
			[]string{"namespace", "team-a", "name", "a-vm", "604800"},
			[]string{"namespace", "team-b", "name", "b-vm", "604800"},
			[]string{"namespace", "team-c", "name", "c-vm", "604800"}),
		"u5-coverage": v(
			[]string{"namespace", "team-a", "name", "a-vm", "1"},
			[]string{"namespace", "team-b", "name", "b-vm", "1"},
			[]string{"namespace", "team-c", "name", "c-vm", "1"}),
	}
}

func TestAReportRequestNeverWaitsForPrometheusAndTheUsageArrivesWithTheUsersOwnToken(t *testing.T) {
	web := fakeprom.New(usageAnswers(), fakeprom.Options{Delay: 1500 * time.Millisecond})
	tenancy := fakeprom.New(usageAnswers(), fakeprom.Options{Tenancy: true, Delay: 1500 * time.Millisecond})
	defer web.Close()
	defer tenancy.Close()
	e := newInvEnv(t, func(o *invOpts) { o.webProm, o.tenancyProm = web.URL, tenancy.URL })
	alice, _ := e.signIn(t, "tok-alice")
	start := time.Now()
	r := e.get(t, "/api/v1/reports/rightsize", alice)
	if time.Since(start) > time.Second {
		t.Fatal("the report waited for Prometheus")
	}
	if !strings.Contains(string(r.Body), "being read") {
		t.Errorf("the first answer should say usage is being read: %.300s", r.Body)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && !strings.Contains(string(e.get(t, "/api/v1/tables/rightsize", alice).Body), `"cpuP95":111`) {
		time.Sleep(50 * time.Millisecond)
	}
	if !strings.Contains(string(e.get(t, "/api/v1/tables/rightsize", alice).Body), `"cpuP95":111`) {
		t.Fatal("alice's usage never arrived")
	}
	if len(web.Requests()) != 0 {
		t.Errorf("a limited user's usage query reached the cluster-wide port: %v", web.Requests())
	}
	for _, q := range tenancy.Requests() {
		if q.Authorization != "Bearer tok-alice" || q.Namespace != "team-a" {
			t.Errorf("usage query %+v", q)
		}
	}
	for _, p := range []string{"/api/v1/reports/rightsize", "/api/v1/tables/rightsize", "/api/v1/tables/rightsize.csv"} {
		body := string(e.get(t, p, alice).Body)
		for _, leak := range []string{"7777", "8888", "7.777", "8.888", "team-b", "team-c"} {
			if strings.Contains(body, leak) {
				t.Errorf("%s: %q reached a limited user", p, leak)
			}
		}
	}
}

func TestTheWorkbookAndTheOrdinaryTablesNeverStartAUsageReadButAReportTableDoes(t *testing.T) {
	web := fakeprom.New(usageAnswers(), fakeprom.Options{})
	tenancy := fakeprom.New(usageAnswers(), fakeprom.Options{Tenancy: true})
	defer web.Close()
	defer tenancy.Close()
	e := newInvEnv(t, func(o *invOpts) { o.webProm, o.tenancyProm = web.URL, tenancy.URL })
	alice, _ := e.signIn(t, "tok-alice")
	e.get(t, "/api/v1/tables/vms", alice)
	e.get(t, "/api/v1/dashboard", alice)
	time.Sleep(300 * time.Millisecond)
	for _, q := range tenancy.Requests() {
		if strings.Contains(q.PromQL, "[7d:5m]") {
			t.Fatalf("an ordinary page started a usage read: %s", q.PromQL)
		}
	}
	e.get(t, "/api/v1/tables/rightsize", alice)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, q := range tenancy.Requests() {
			if strings.Contains(q.PromQL, "[7d:5m]") {
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the report table never started a usage read")
}

// Licence and showback are worked out from the snapshot alone, so reading them, or
// the workbook, must not cost Prometheus a seven-day query. Only right-sizing needs one.
func TestOnlyRightSizingStartsAUsageRead(t *testing.T) {
	usageAsked := func(tenancy *fakeprom.Server) bool {
		for _, q := range tenancy.Requests() {
			if strings.Contains(q.PromQL, "[7d:5m]") {
				return true
			}
		}
		return false
	}
	for _, p := range []string{
		"/api/v1/tables/licence", "/api/v1/tables/licence.csv", "/api/v1/reports/licence",
		"/api/v1/tables/showback", "/api/v1/tables/showback.csv", "/api/v1/reports/showback",
		"/api/v1/export.xlsx",
	} {
		web := fakeprom.New(usageAnswers(), fakeprom.Options{})
		tenancy := fakeprom.New(usageAnswers(), fakeprom.Options{Tenancy: true})
		e := newInvEnv(t, func(o *invOpts) { o.webProm, o.tenancyProm = web.URL, tenancy.URL })
		alice, _ := e.signIn(t, "tok-alice")
		if r := e.get(t, p, alice); r.StatusCode != 200 {
			t.Fatalf("%s: %d", p, r.StatusCode)
		}
		time.Sleep(300 * time.Millisecond)
		if usageAsked(tenancy) {
			t.Errorf("%s started a usage read", p)
		}
		web.Close()
		tenancy.Close()
	}
}
