package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTheDRStatusReportAndItsTableAreServedInDemoModeAndNeverCached(t *testing.T) {
	rec, r := getReport(t, demoHandler(), "/api/v1/reports/drStatus")
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" || r.ID != "drStatus" || len(r.Summary.Cards) == 0 || len(r.Sentences) == 0 || len(r.Notes) == 0 {
		t.Errorf("%d, cache-control %q, %+v", rec.Code, rec.Header().Get("Cache-Control"), r)
	}
	for _, path := range []string{"/api/v1/tables/drStatus", "/api/v1/tables/drStatus.csv"} {
		rec := httptest.NewRecorder()
		demoHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "No DR or backup VirtLens can see") {
			t.Errorf("%s: %d %.200s", path, rec.Code, rec.Body.String())
		}
	}
}
