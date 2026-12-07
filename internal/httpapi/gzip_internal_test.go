package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// A handler of our own can answer 304 or 206 without net/http's file server
// cleaning the headers first, so the compression layer has to get it right.
func TestGzippedLeavesBodylessAndRangeStatusesAlone(t *testing.T) {
	for _, code := range []int{http.StatusNotModified, http.StatusPartialContent} {
		h := gzipped(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(code)
			if code == http.StatusPartialContent {
				_, _ = w.Write([]byte("0123456789"))
			}
		}))
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != code {
			t.Fatalf("%d: status %d", code, rec.Code)
		}
		if enc := rec.Header().Get("Content-Encoding"); enc != "" {
			t.Errorf("%d: Content-Encoding %q", code, enc)
		}
		if code == http.StatusPartialContent && rec.Body.String() != "0123456789" {
			t.Errorf("%d: body was altered: %q", code, rec.Body.Bytes())
		}
	}
}
