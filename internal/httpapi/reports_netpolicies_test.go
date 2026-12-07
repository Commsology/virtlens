package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTheNetworkPolicyCoverageReportAndItsTableAreServedInDemoModeAndNeverCached(t *testing.T) {
	rec, r := getReport(t, demoHandler(), "/api/v1/reports/netPolicies")
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" || r.ID != "netPolicies" || len(r.Summary.Cards) == 0 || len(r.Sentences) == 0 || len(r.Notes) == 0 {
		t.Errorf("%d, cache-control %q, %+v", rec.Code, rec.Header().Get("Cache-Control"), r)
	}
	for _, path := range []string{"/api/v1/tables/netPolicies", "/api/v1/tables/netPolicies.csv"} {
		rec := httptest.NewRecorder()
		demoHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "No policy VirtLens can see") || strings.Contains(strings.ToLower(rec.Body.String()), "unprotected") {
			t.Errorf("%s: %d %.200s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestTheNetworkPolicyReportOfAWrongCaseIsStill404(t *testing.T) {
	rec, _ := getReport(t, demoHandler(), "/api/v1/reports/netpolicies")
	if rec.Code != 404 {
		t.Errorf("/reports/netpolicies: %d, want 404 (the id is netPolicies)", rec.Code)
	}
}
