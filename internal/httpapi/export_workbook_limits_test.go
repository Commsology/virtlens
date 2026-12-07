package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/httpapi"
)

const workbookPath = "/api/v1/export.xlsx"

func workbookGet(h http.Handler, query string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, workbookPath+query, nil))
	return rec
}

// hold starts a request that stays in progress, and so holds its place, until release is closed.
func hold(h http.Handler, target string) (release chan struct{}, done chan struct{}) {
	slow := &blockedWriter{ResponseRecorder: httptest.NewRecorder(), reached: make(chan struct{}, 1), release: make(chan struct{})}
	done = make(chan struct{})
	go func() {
		h.ServeHTTP(slow, httptest.NewRequest(http.MethodGet, target, nil))
		close(done)
	}()
	<-slow.reached
	return slow.release, done
}

func TestOnlyAFewWorkbooksAreBuiltAtOnceAndTheOthersAreToldToWait(t *testing.T) {
	h := exportServer(func(c *httpapi.Config) { c.ExportConcurrency = 1 })
	release, done := hold(h, workbookPath)
	for _, q := range []string{"", "?layout=rvtools"} {
		rec := workbookGet(h, q)
		if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" || !strings.Contains(rec.Body.String(), "Try again") {
			t.Fatalf("a second workbook%s while one runs: %d, Retry-After %q, %.120s", q, rec.Code, rec.Header().Get("Retry-After"), rec.Body)
		}
	}
	close(release)
	<-done
	if rec := workbookGet(h, ""); rec.Code != 200 {
		t.Errorf("after the first finished: %d", rec.Code)
	}
}

func TestAWorkbookAndAReportExportShareTheSamePlaces(t *testing.T) {
	h := exportServer(func(c *httpapi.Config) { c.ExportConcurrency = 1 })
	release, done := hold(h, exportPath+"?format=json")
	if rec := workbookGet(h, ""); rec.Code != http.StatusTooManyRequests {
		t.Errorf("a workbook while a report export runs: %d", rec.Code)
	}
	close(release)
	<-done
	release, done = hold(h, workbookPath)
	if rec := exportGet(h, "format=json"); rec.Code != http.StatusTooManyRequests {
		t.Errorf("a report export while a workbook runs: %d", rec.Code)
	}
	close(release)
	<-done
}

func TestAWorkbookLargerThanTheCapIsRefusedWithASentenceAndNoFile(t *testing.T) {
	h := exportServer(func(c *httpapi.Config) { c.ExportMaxBytes = 2048 })
	for _, q := range []string{"", "?layout=rvtools"} {
		rec := workbookGet(h, q)
		var body struct{ Error string }
		if rec.Code != 413 || json.Unmarshal(rec.Body.Bytes(), &body) != nil || !strings.Contains(body.Error, "larger than 2 KiB") || !strings.Contains(body.Error, "scheduled export") {
			t.Errorf("workbook%s over the cap: %d %.120s", q, rec.Code, rec.Body)
		}
		if rec.Header().Get("Content-Disposition") != "" {
			t.Errorf("a refused workbook has a file name: %q", rec.Header().Get("Content-Disposition"))
		}
	}
	if rec := workbookGet(exportServer(nil), ""); rec.Code != 200 {
		t.Errorf("under the default cap: %d", rec.Code)
	}
}
