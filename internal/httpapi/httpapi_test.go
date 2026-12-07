package httpapi_test

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
)

func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	static := fstest.MapFS{
		"index.html":    {Data: []byte("<!doctype html><title>VirtLens</title>" + strings.Repeat("x", 4000))},
		"assets/app.js": {Data: []byte(strings.Repeat("console.log(1);", 400))},
	}
	srv := httptest.NewServer(httpapi.New(httpapi.Config{Static: static, Cluster: demo.Cluster()}))
	t.Cleanup(srv.Close)
	return srv
}

func get(t *testing.T, url string, header map[string]string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	// Disable the transport's own gzip handling so the test sees the raw encoding.
	c := &http.Client{Transport: &http.Transport{DisableCompression: true}}
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	return res
}

func TestSessionReturnsDemoClusterName(t *testing.T) {
	srv := newServer(t)
	res := get(t, srv.URL+"/api/v1/session", nil)
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	var body struct {
		Cluster struct{ Name string } `json:"cluster"`
		Demo    bool                  `json:"demo"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Cluster.Name != demo.Cluster().Name || !body.Demo {
		t.Fatalf("unexpected session: %+v", body)
	}
}

func TestProbes(t *testing.T) {
	srv := newServer(t)
	for _, p := range []string{"/healthz", "/readyz"} {
		if res := get(t, srv.URL+p, nil); res.StatusCode != 200 {
			t.Errorf("%s: status %d", p, res.StatusCode)
		}
	}
}

func TestSecurityHeadersOnEveryResponse(t *testing.T) {
	srv := newServer(t)
	for _, p := range []string{"/", "/healthz", "/api/v1/session", "/assets/app.js", "/nope"} {
		h := get(t, srv.URL+p, nil).Header
		csp := h.Get("Content-Security-Policy")
		if !strings.Contains(csp, "frame-ancestors 'none'") {
			t.Errorf("%s: CSP lacks frame-ancestors none: %q", p, csp)
		}
		for _, d := range strings.Split(csp, ";") {
			if strings.HasPrefix(strings.TrimSpace(d), "script-src") && strings.Contains(d, "unsafe-inline") {
				t.Errorf("%s: script-src allows unsafe-inline: %q", p, d)
			}
		}
		if h.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: X-Content-Type-Options = %q", p, h.Get("X-Content-Type-Options"))
		}
		if h.Get("Referrer-Policy") != "no-referrer" {
			t.Errorf("%s: Referrer-Policy = %q", p, h.Get("Referrer-Policy"))
		}
	}
}

func TestGzipWhenAccepted(t *testing.T) {
	srv := newServer(t)
	res := get(t, srv.URL+"/assets/app.js", map[string]string{"Accept-Encoding": "gzip"})
	if res.Header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("Content-Encoding = %q", res.Header.Get("Content-Encoding"))
	}
	zr, err := gzip.NewReader(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(zr)
	if !strings.HasPrefix(string(b), "console.log(1);") {
		t.Fatalf("bad body: %.40s", b)
	}
	plain := get(t, srv.URL+"/assets/app.js", nil)
	if plain.Header.Get("Content-Encoding") != "" {
		t.Fatal("gzip sent without Accept-Encoding")
	}
}

func TestSPAFallbackServesIndexButUnknownAPIIs404(t *testing.T) {
	srv := newServer(t)
	res := get(t, srv.URL+"/vms", nil)
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || !strings.Contains(string(b), "<title>VirtLens</title>") {
		t.Fatalf("SPA route: %d %.60s", res.StatusCode, b)
	}
	if res := get(t, srv.URL+"/api/v1/nope", nil); res.StatusCode != 404 {
		t.Fatalf("unknown API path: status %d", res.StatusCode)
	}
}

func TestOnlyGetAndHeadAreAllowed(t *testing.T) {
	srv := newServer(t)
	res, err := http.Post(srv.URL+"/api/v1/session", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST status %d", res.StatusCode)
	}
}

func TestMissingAssetIs404NotTheIndexPage(t *testing.T) {
	srv := newServer(t)
	res := get(t, srv.URL+"/assets/missing.woff2", nil)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("status %d", res.StatusCode)
	}
}

func TestPartialContentIsNotCompressed(t *testing.T) {
	srv := newServer(t)
	res := get(t, srv.URL+"/assets/app.js", map[string]string{"Accept-Encoding": "gzip", "Range": "bytes=0-9"})
	if res.StatusCode != http.StatusPartialContent {
		t.Fatalf("status %d", res.StatusCode)
	}
	if enc := res.Header.Get("Content-Encoding"); enc != "" {
		t.Fatalf("a 206 body is a byte range of the file and must not be gzipped, got Content-Encoding %q", enc)
	}
	b, _ := io.ReadAll(res.Body)
	if string(b) != "console.lo" {
		t.Fatalf("range body %q", b)
	}
	if res.Header.Get("Content-Range") == "" {
		t.Fatal("Content-Range missing")
	}
}

func TestNotModifiedIsNotCompressed(t *testing.T) {
	static := fstest.MapFS{
		"index.html": {Data: []byte("<title>VirtLens</title>"), ModTime: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)},
	}
	srv := httptest.NewServer(httpapi.New(httpapi.Config{Static: static, Cluster: demo.Cluster()}))
	t.Cleanup(srv.Close)
	res := get(t, srv.URL+"/index.html", map[string]string{
		"Accept-Encoding":   "gzip",
		"If-Modified-Since": "Mon, 02 Nov 2026 00:00:00 GMT",
	})
	if res.StatusCode != http.StatusNotModified {
		t.Fatalf("status %d", res.StatusCode)
	}
	if enc := res.Header.Get("Content-Encoding"); enc != "" {
		t.Fatalf("a 304 has no body and must not claim Content-Encoding, got %q", enc)
	}
}
