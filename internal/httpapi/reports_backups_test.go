package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTheBackupCoverageReportAndItsTableAreServedInDemoModeAndNeverCached(t *testing.T) {
	rec, r := getReport(t, demoHandler(), "/api/v1/reports/backups")
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" || r.ID != "backups" || len(r.Summary.Cards) == 0 || len(r.Sentences) == 0 || len(r.Notes) == 0 {
		t.Errorf("%d, cache-control %q, %+v", rec.Code, rec.Header().Get("Cache-Control"), r)
	}
	for _, path := range []string{"/api/v1/tables/backups", "/api/v1/tables/backups.csv"} {
		rec := httptest.NewRecorder()
		demoHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "No recent backup VirtLens can see") {
			t.Errorf("%s: %d %.200s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestTheBackupReportOfAnUnknownIdIsStill404(t *testing.T) {
	rec, _ := getReport(t, demoHandler(), "/api/v1/reports/backup")
	if rec.Code != 404 {
		t.Errorf("/reports/backup: %d, want 404 (the id is backups)", rec.Code)
	}
}
