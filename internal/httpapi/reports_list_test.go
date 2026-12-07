package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/reports"
)

type reportList struct {
	Reports []struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	} `json:"reports"`
}

func decodeReportList(t *testing.T, body []byte) reportList {
	t.Helper()
	var l reportList
	if err := json.Unmarshal(body, &l); err != nil || len(l.Reports) == 0 {
		t.Fatalf("not a list of reports: %.200s", body)
	}
	return l
}

func TestTheListOfReportsIsServedAndEveryEntryOpens(t *testing.T) {
	h := httpapi.New(httpapi.Config{Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: demo.Snapshot()})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/reports", nil))
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d, cache-control %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
	list := decodeReportList(t, rec.Body.Bytes())
	if len(list.Reports) != len(reports.Index()) {
		t.Fatalf("%d reports served, %d listed", len(list.Reports), len(reports.Index()))
	}
	for _, r := range list.Reports {
		one := httptest.NewRecorder()
		h.ServeHTTP(one, httptest.NewRequest(http.MethodGet, "/api/v1/reports/"+r.ID, nil))
		var rep struct{ ID, Title string }
		if err := json.Unmarshal(one.Body.Bytes(), &rep); one.Code != 200 || err != nil || rep.ID != r.ID || rep.Title != r.Title {
			t.Errorf("%s: %d %.200s (listed as %q)", r.ID, one.Code, one.Body, r.Title)
		}
	}
	post := httptest.NewRecorder()
	h.ServeHTTP(post, httptest.NewRequest(http.MethodPost, "/api/v1/reports", nil))
	if post.Code != 405 {
		t.Errorf("POST: %d", post.Code)
	}
}

func TestTheListOfReportsNeedsASessionAndIsTheSameForEveryUser(t *testing.T) {
	e := newInvEnv(t, nil)
	if r := e.do(t, "GET", "/api/v1/reports", nil); r.StatusCode != 401 {
		t.Fatalf("without a session: %d", r.StatusCode)
	}
	admin, _ := e.signIn(t, "tok-admin")
	alice, _ := e.signIn(t, "tok-alice")
	a := e.get(t, "/api/v1/reports", admin)
	b := e.get(t, "/api/v1/reports", alice)
	if a.StatusCode != 200 || b.StatusCode != 200 || string(a.Body) != string(b.Body) {
		t.Fatalf("admin %d, alice %d; the list must be the same for both:\n%s\n%s", a.StatusCode, b.StatusCode, a.Body, b.Body)
	}
	decodeReportList(t, a.Body)
	if strings.Contains(string(b.Body), "team-") {
		t.Errorf("the list holds cluster data: %s", b.Body)
	}
}
