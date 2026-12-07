package httpapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/legacy"

	"github.com/neil1taylor/virtlens/internal/httpapi"
)

// blockedWriter holds the answer at its first write, so the export is still in
// progress (and holds its place) until the test lets it go.
type blockedWriter struct {
	*httptest.ResponseRecorder
	reached chan struct{}
	release chan struct{}
}

func (b *blockedWriter) Write(p []byte) (int, error) {
	select {
	case b.reached <- struct{}{}:
	default:
	}
	<-b.release
	return b.ResponseRecorder.Write(p)
}

func TestOnlyAFewExportsAreBuiltAtOnceAndTheOthersAreToldToWait(t *testing.T) {
	h := exportServer(func(c *httpapi.Config) { c.ExportConcurrency = 1 })
	slow := &blockedWriter{ResponseRecorder: httptest.NewRecorder(), reached: make(chan struct{}, 1), release: make(chan struct{})}
	done := make(chan struct{})
	go func() {
		h.ServeHTTP(slow, httptest.NewRequest(http.MethodGet, exportPath+"?format=json", nil))
		close(done)
	}()
	<-slow.reached
	rec := exportGet(h, "format=json")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("a second export while one runs: %d, Retry-After %q, %s", rec.Code, rec.Header().Get("Retry-After"), rec.Body)
	}
	close(slow.release)
	<-done
	if rec := exportGet(h, "format=json"); rec.Code != 200 {
		t.Errorf("after the first finished: %d", rec.Code)
	}
}

func TestEveryAnswerOfTheExportMatchesTheContractIncludingNotSignedInTooLargeAndBusy(t *testing.T) {
	doc, err := openapi3.NewLoader().LoadFromFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	router, err := legacy.NewRouter(doc)
	if err != nil {
		t.Fatal(err)
	}
	check := func(name string, h http.Handler, w http.ResponseWriter, q string, status int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, exportPath+"?"+q, nil)
		route, params, err := router.FindRoute(req)
		if err != nil {
			t.Fatal(err)
		}
		rec, ok := w.(*httptest.ResponseRecorder)
		if !ok {
			rec = httptest.NewRecorder()
		}
		h.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Errorf("%s: status %d, want %d (%.100s)", name, rec.Code, status, rec.Body)
		}
		in := &openapi3filter.RequestValidationInput{Request: req, PathParams: params, Route: route,
			Options: &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc}}
		out := &openapi3filter.ResponseValidationInput{RequestValidationInput: in, Status: rec.Code, Header: rec.Header(), Options: &openapi3filter.Options{IncludeResponseStatus: true}}
		out.SetBodyBytes(rec.Body.Bytes())
		if err := openapi3filter.ValidateResponse(context.Background(), out); err != nil {
			t.Errorf("%s: response does not match the contract: %v", name, err)
		}
	}
	check("not signed in", newInvEnv(t, nil).handler, httptest.NewRecorder(), "format=json", 401)
	check("too large", exportServer(func(c *httpapi.Config) { c.ExportMaxBytes = 2048 }), httptest.NewRecorder(), "format=json", 413)
	busy := exportServer(func(c *httpapi.Config) { c.ExportConcurrency = 1 })
	slow := &blockedWriter{ResponseRecorder: httptest.NewRecorder(), reached: make(chan struct{}, 1), release: make(chan struct{})}
	done := make(chan struct{})
	go func() {
		busy.ServeHTTP(slow, httptest.NewRequest(http.MethodGet, exportPath+"?format=json", nil))
		close(done)
	}()
	<-slow.reached
	check("busy", busy, httptest.NewRecorder(), "format=json", 429)
	close(slow.release)
	<-done
}
