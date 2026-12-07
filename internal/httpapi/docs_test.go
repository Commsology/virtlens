package httpapi_test

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"

	docs "github.com/neil1taylor/virtlens/docs/manual"
	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/manual"
	"github.com/neil1taylor/virtlens/internal/session"
)

func realManual(t *testing.T) *manual.Manual {
	t.Helper()
	m, err := manual.Load(docs.Files(), manual.Options{Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func docsServer(t *testing.T, signIn bool) (*httptest.Server, []string, *manual.Manual) {
	t.Helper()
	m := realManual(t)
	cfg := httpapi.Config{Static: fstest.MapFS{"index.html": {Data: []byte("<!doctype html><title>VirtLens</title>")}}, Cluster: demo.Cluster(), Manual: m.Handler()}
	if signIn {
		cfg.Auth = &httpapi.Auth{Sessions: session.NewStore(nil)}
	}
	h, routes := httpapi.NewWithRoutes(cfg)
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv, routes, m
}

func fetch(t *testing.T, url string) (*http.Response, string) {
	t.Helper()
	c := &http.Client{Transport: &http.Transport{DisableCompression: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := c.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return res, string(b)
}

func TestTheManualIsServedToSomeoneWhoHasNotSignedInAndSetsNoCookie(t *testing.T) {
	for _, signIn := range []bool{false, true} {
		t.Run(fmt.Sprintf("with a sign-in page: %v", signIn), func(t *testing.T) {
			srv, _, m := docsServer(t, signIn)
			if signIn {
				if res, _ := fetch(t, srv.URL+"/api/v1/session"); res.StatusCode != 401 {
					t.Fatalf("the API must still refuse a visitor who has not signed in: %d", res.StatusCode)
				}
			}
			for _, p := range m.Pages() {
				target := "/docs/" + p.Slug
				if p.Slug == "index" {
					target = "/docs/"
				}
				res, body := fetch(t, srv.URL+target)
				if res.StatusCode != 200 || !strings.Contains(body, "<h1") {
					t.Errorf("%s: %d", target, res.StatusCode)
				}
				if len(res.Header.Values("Set-Cookie")) > 0 {
					t.Errorf("%s sets a cookie", target)
				}
			}
		})
	}
}

func TestTheManualIsServedUnderTheSecurityHeadersAndFromThisServerOnly(t *testing.T) {
	srv, _, _ := docsServer(t, false)
	for _, p := range []string{"/docs/", "/docs/manual.css", "/docs/search?q=cluster", "/docs/no-such-page"} {
		res, _ := fetch(t, srv.URL+p)
		csp := res.Header.Get("Content-Security-Policy")
		for _, want := range []string{"default-src 'self'", "script-src 'self'", "style-src 'self'", "frame-ancestors 'none'"} {
			if !strings.Contains(csp, want) {
				t.Errorf("%s: CSP lacks %q: %q", p, want, csp)
			}
		}
		if regexp.MustCompile(`https?:|\*`).MatchString(csp) {
			t.Errorf("%s: the CSP allows another origin: %q", p, csp)
		}
		if res.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: no nosniff", p)
		}
	}
	if res, _ := fetch(t, srv.URL+"/docs/no-such-page"); res.StatusCode != 404 {
		t.Errorf("an unknown page is %d, not the app", res.StatusCode)
	}
}

// The screenshots are served from the program, as PNG files that the browser may not take for anything else, under a
// policy that lets a page load nothing from another origin. A diagram is an SVG file, which can hold script, so it is
// served under a policy that forbids script and every request, in a sandbox.
func TestTheManualsScreenshotsAreServedAsPNGUnderTheSameOriginPolicy(t *testing.T) {
	srv, _, m := docsServer(t, false)
	img := regexp.MustCompile(`<img src="(/docs/images/[^"]+)"`)
	seen := map[string]bool{}
	for _, p := range m.Pages() {
		target := "/docs/" + p.Slug
		if p.Slug == "index" {
			target = "/docs/"
		}
		_, body := fetch(t, srv.URL+target)
		for _, hit := range img.FindAllStringSubmatch(body, -1) {
			seen[hit[1]] = true
		}
	}
	if len(seen) < 8 {
		t.Fatalf("the pages show %d images", len(seen))
	}
	diagrams := 0
	for path := range seen {
		res, body := fetch(t, srv.URL+path)
		if strings.HasSuffix(path, ".drawio.svg") {
			diagrams++
			csp := res.Header.Get("Content-Security-Policy")
			if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/svg+xml" || res.Header.Get("X-Content-Type-Options") != "nosniff" ||
				!strings.Contains(csp, "sandbox") || !strings.Contains(csp, "script-src 'none'") || !strings.Contains(csp, "default-src 'none'") ||
				regexp.MustCompile(`https?:|\*`).MatchString(csp) {
				t.Errorf("%s: %d %q %q, CSP %q", path, res.StatusCode, res.Header.Get("Content-Type"), res.Header.Get("X-Content-Type-Options"), csp)
			}
			if !strings.Contains(body, "<svg") {
				t.Errorf("%s is not an SVG", path)
			}
			continue
		}
		if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/png" || res.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: %d %q %q", path, res.StatusCode, res.Header.Get("Content-Type"), res.Header.Get("X-Content-Type-Options"))
		}
		if !strings.HasPrefix(body, "\x89PNG\r\n\x1a\n") {
			t.Errorf("%s is not a PNG", path)
		}
		csp := res.Header.Get("Content-Security-Policy")
		if !strings.Contains(csp, "default-src 'self'") || regexp.MustCompile(`https?:|\*`).MatchString(csp) {
			t.Errorf("%s: the CSP allows another origin: %q", path, csp)
		}
	}
	if diagrams < 31 {
		t.Errorf("the pages show %d diagrams", diagrams)
	}
	if res, _ := fetch(t, srv.URL+"/docs/images/no-such-image.png"); res.StatusCode != 404 {
		t.Errorf("an unknown image is %d", res.StatusCode)
	}
	if res, _ := fetch(t, srv.URL+"/docs/images/sources.json"); res.StatusCode != 404 {
		t.Errorf("the record of sources is served: %d", res.StatusCode)
	}
}

// What a manual page asks the browser to load, and what the server asks the network for, is nothing.
func TestServingTheWholeManualAsksTheNetworkForNothing(t *testing.T) {
	var outbound atomic.Int32
	failing := roundTripper(func(r *http.Request) (*http.Response, error) {
		outbound.Add(1)
		return nil, fmt.Errorf("the manual asked the network for %s", r.URL)
	})
	oldT, oldC := http.DefaultTransport, http.DefaultClient
	http.DefaultTransport, http.DefaultClient = failing, &http.Client{Transport: failing}
	t.Cleanup(func() { http.DefaultTransport, http.DefaultClient = oldT, oldC })

	srv, _, m := docsServer(t, false)
	resource := regexp.MustCompile(`(?i)<(?:script|link|img|iframe|source|video|audio|object|embed)\b[^>]*\b(?:src|href)\s*=\s*["']?([^"'\s>]+)`)
	pages := []string{"/docs/", "/docs/search?q=cluster"}
	for _, p := range m.Pages() {
		pages = append(pages, "/docs/"+p.Slug)
	}
	for _, p := range pages {
		_, body := fetch(t, srv.URL+p)
		for _, hit := range resource.FindAllStringSubmatch(body, -1) {
			ref := hit[1]
			if to, err := url.Parse(srv.URL + p); err != nil {
				t.Fatal(err)
			} else if to, err = to.Parse(ref); err != nil || to.Host != strings.TrimPrefix(srv.URL, "http://") || !strings.HasPrefix(to.Path, "/docs/") {
				t.Errorf("%s loads %q, which is not served by this program", p, ref)
			}
		}
	}
	_, css := fetch(t, srv.URL+"/docs/manual.css")
	if strings.Contains(css, "@import") {
		t.Error("the stylesheet imports something")
	}
	// The only things the stylesheet loads are the program's own fonts, by a relative name, and each is served.
	for _, hit := range regexp.MustCompile(`url\(([^)]*)\)`).FindAllStringSubmatch(css, -1) {
		ref := strings.Trim(hit[1], `"'`)
		if !regexp.MustCompile(`^fonts/[A-Za-z0-9-]+\.woff2$`).MatchString(ref) {
			t.Errorf("the stylesheet loads %q", ref)
			continue
		}
		if resp, _ := fetch(t, srv.URL+"/docs/"+ref); resp.StatusCode != 200 {
			t.Errorf("the stylesheet's font %q is not served", ref)
		}
	}
	if n := outbound.Load(); n != 0 {
		t.Errorf("%d requests left the program", n)
	}
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestTheManualRoutesAreRegisteredAndOnlyAnswerReads(t *testing.T) {
	srv, routes, _ := docsServer(t, false)
	for _, want := range []string{"/docs", "/docs/"} {
		if !slices.Contains(routes, want) {
			t.Errorf("route %q is not registered: %v", want, routes)
		}
	}
	res, err := http.Post(srv.URL+"/docs/", "text/plain", strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST /docs/: %d", res.StatusCode)
	}
}

func TestWithoutAManualDocsFallsThroughToTheApp(t *testing.T) {
	srv := httptest.NewServer(httpapi.New(httpapi.Config{Static: fstest.MapFS{"index.html": {Data: []byte("<title>VirtLens</title>")}}, Cluster: demo.Cluster()}))
	t.Cleanup(srv.Close)
	if _, body := fetch(t, srv.URL+"/docs/"); !strings.Contains(body, "<title>VirtLens</title>") {
		t.Errorf("got %q", body)
	}
}

func realHelp(t *testing.T, m *manual.Manual) *manual.Help {
	t.Helper()
	slugs, err := fs.ReadFile(docs.Files(), "reference/slugs.json")
	if err != nil {
		t.Fatal(err)
	}
	help, err := m.Help(slugs)
	if err != nil {
		t.Fatal(err)
	}
	return help
}

func helpServer(t *testing.T, signIn bool) *httptest.Server {
	t.Helper()
	m := realManual(t)
	help := realHelp(t, m)
	cfg := httpapi.Config{Static: fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}}, Cluster: demo.Cluster(), Manual: m.Handler(), Help: help.Handler()}
	if signIn {
		cfg.Auth = &httpapi.Auth{Sessions: session.NewStore(nil)}
	}
	srv := httptest.NewServer(httpapi.New(cfg))
	t.Cleanup(srv.Close)
	return srv
}

// The sign-in page has a Help link, so the map it reads must be readable by someone who has not signed in.
func TestTheHelpMapIsReadWithoutASignInAndThePagesItNamesAreServed(t *testing.T) {
	for _, signIn := range []bool{false, true} {
		srv := helpServer(t, signIn)
		res, body := fetch(t, srv.URL+"/api/v1/help")
		if res.StatusCode != 200 || !strings.Contains(body, `"/docs/table-vms"`) || res.Header.Get("Set-Cookie") != "" {
			t.Fatalf("sign-in page %v: %d %s", signIn, res.StatusCode, body)
		}
		var out struct {
			Pages map[string]struct{ Path string } `json:"pages"`
		}
		if err := json.Unmarshal([]byte(body), &out); err != nil || len(out.Pages) == 0 {
			t.Fatalf("%v: %s", err, body)
		}
		for id, p := range out.Pages {
			if res, _ := fetch(t, srv.URL+p.Path); res.StatusCode != 200 {
				t.Errorf("the help link of %s goes to %s: %d", id, p.Path, res.StatusCode)
			}
		}
	}
}

func TestWithNoHelpMapTheHelpRouteIsNotFoundRatherThanEmpty(t *testing.T) {
	srv, _, _ := docsServer(t, false)
	if res, _ := fetch(t, srv.URL+"/api/v1/help"); res.StatusCode != 404 {
		t.Errorf("%d", res.StatusCode)
	}
}
