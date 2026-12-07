package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTheCapacityAndDrainReportsAndTheirTablesAreServedInDemoMode(t *testing.T) {
	for _, id := range []string{"capacity", "drain"} {
		rec, r := getReport(t, demoHandler(), "/api/v1/reports/"+id)
		if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" || r.ID != id || len(r.Summary.Cards) == 0 || len(r.Sentences) == 0 {
			t.Errorf("%s: %d, cache-control %q, %+v", id, rec.Code, rec.Header().Get("Cache-Control"), r)
		}
	}
	for _, path := range []string{"/api/v1/tables/capacity", "/api/v1/tables/capacity.csv", "/api/v1/tables/drain", "/api/v1/tables/drain.csv", "/api/v1/tables/drainVMs"} {
		rec := httptest.NewRecorder()
		demoHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "node") {
			t.Errorf("%s: %d %.120s", path, rec.Code, rec.Body.String())
		}
	}
}
