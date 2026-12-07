package manual_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/neil1taylor/virtlens/internal/manual"
)

func serving(t *testing.T) http.Handler {
	t.Helper()
	src := source("# Start here\nindex\ngetting-started\n# Reference\nreports\n", map[string]string{
		"index.md":           goodIndex,
		"getting-started.md": goodStart,
		"reports.md":         "# Reports\n\nThe capacity report lists headroom.\n\n## Capacity\n\nHeadroom is what still fits. The tag `<b>` is shown as text.\n",
	})
	m, err := manual.Load(src, manual.Options{Version: "v9.9.9"})
	if err != nil {
		t.Fatal(err)
	}
	return m.Handler()
}

func get(t *testing.T, h http.Handler, method, target string) (*httptest.ResponseRecorder, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	b, _ := io.ReadAll(rec.Body)
	return rec, string(b)
}

func TestTheLandingPageListsEveryPageUnderItsSectionAndSaysTheVersion(t *testing.T) {
	rec, body := get(t, serving(t), "GET", "/docs/")
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("%d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	for _, want := range []string{"<title>What VirtLens is", "Start here", "Reference", `href="getting-started"`, `href="reports"`,
		"v9.9.9", `aria-label="Contents"`, `role="search"`, `href="manual.css"`, "Where to start"} {
		if !strings.Contains(body, want) {
			t.Errorf("the landing page lacks %q", want)
		}
	}
}

func TestAPageLinksToAnotherPageByTheAddressItIsServedOn(t *testing.T) {
	_, body := get(t, serving(t), "GET", "/docs/")
	if !strings.Contains(body, `href="getting-started#sign-in"`) {
		t.Fatalf("the link in the page body was not rewritten:\n%s", body)
	}
	_, other := get(t, serving(t), "GET", "/docs/getting-started")
	if !strings.Contains(other, `href="./"`) {
		t.Fatalf("a link to the index must go to the folder of the manual:\n%s", other)
	}
}

func TestPageAddressesThatAreNotPagesAreNotFoundAndNeverTheApp(t *testing.T) {
	h := serving(t)
	for _, p := range []string{"/docs/missing", "/docs/index", "/docs/getting-started/", "/docs/../api/v1/session", "/docs/getting-started.md", "/docs/contents.txt", "/docs/reports.md"} {
		if rec, _ := get(t, h, "GET", p); rec.Code != 404 {
			t.Errorf("%s: %d, want 404", p, rec.Code)
		}
	}
	rec, _ := get(t, h, "GET", "/docs")
	if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/docs/" {
		t.Errorf("/docs: %d %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestSearchFindsPagesByEveryWordAndEscapesWhatWasTyped(t *testing.T) {
	h := serving(t)
	_, page := get(t, h, "GET", "/docs/search?q=capacity+headroom")
	body := page[strings.Index(page, "<article>"):] // the contents list beside it links every page
	if !strings.Contains(body, `href="reports"`) || strings.Contains(body, `href="getting-started"`) {
		t.Errorf("search results wrong:\n%s", body)
	}
	_, none := get(t, h, "GET", "/docs/search?q=zebra")
	if !strings.Contains(none, "No page") {
		t.Errorf("a search with no match must say so:\n%s", none)
	}
	_, empty := get(t, h, "GET", "/docs/search")
	if rec, _ := get(t, h, "GET", "/docs/search"); rec.Code != 200 || !strings.Contains(empty, "Type a word") {
		t.Errorf("an empty search should ask for a word: %d", rec.Code)
	}
	_, hostile := get(t, h, "GET", "/docs/search?q=%3Cscript%3Ealert(1)%3C/script%3E")
	if strings.Contains(hostile, "<script>") || !strings.Contains(hostile, "&lt;script&gt;") {
		t.Errorf("the query was not escaped:\n%s", hostile)
	}
	_, long := get(t, h, "GET", "/docs/search?q="+strings.Repeat("a", 5000))
	if !strings.Contains(long, "too long") {
		t.Errorf("a very long query must be refused")
	}
}

func TestAPageShowsCodeAndAngleBracketsAsText(t *testing.T) {
	_, body := get(t, serving(t), "GET", "/docs/reports")
	if strings.Contains(body, "<b>") || !strings.Contains(body, "&lt;b&gt;") {
		t.Errorf("markup in the source reached the page:\n%s", body)
	}
}

func TestNothingOnAnyPageIsFetchedFromAnotherPlaceAndNoScriptRuns(t *testing.T) {
	h := serving(t)
	external := regexp.MustCompile(`(?i)<(?:script|link|img|iframe|source|video|audio|object|embed|form)\b[^>]*\b(?:src|href|action)\s*=\s*["']?(?:https?:)?//`)
	for _, p := range []string{"/docs/", "/docs/getting-started", "/docs/reports", "/docs/search?q=capacity"} {
		_, body := get(t, h, "GET", p)
		if external.MatchString(body) || strings.Contains(strings.ToLower(body), "<script") {
			t.Errorf("%s fetches from outside or runs a script:\n%s", p, body)
		}
		if strings.Contains(body, "style=") {
			t.Errorf("%s has an inline style, which the page's CSP does not allow", p)
		}
	}
	_, css := get(t, h, "GET", "/docs/manual.css")
	for _, bad := range []string{"@import", "url(http", "url(//", "url(\"http", "url('http"} {
		if strings.Contains(css, bad) {
			t.Errorf("the stylesheet holds %q", bad)
		}
	}
}

func TestTheStylesheetIsServedAndTunedForPrint(t *testing.T) {
	rec, css := get(t, serving(t), "GET", "/docs/manual.css")
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/css") {
		t.Fatalf("%d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	if !strings.Contains(css, "@media print") || !strings.Contains(css, "prefers-color-scheme") {
		t.Errorf("the stylesheet needs print rules and a dark theme")
	}
	if len(css) < 500 {
		t.Errorf("the stylesheet is %d bytes: was it built? (cd web && npm run build:manual-css)", len(css))
	}
}

func TestHeadRequestsAreAnsweredAndTheManualIsNotCachedAcrossReleases(t *testing.T) {
	rec, _ := get(t, serving(t), "HEAD", "/docs/")
	if rec.Code != 200 {
		t.Errorf("HEAD: %d", rec.Code)
	}
	if rec.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
}

func TestEmptyManualRootIsServedWithoutPages(t *testing.T) {
	src := fstest.MapFS{"contents.txt": {Data: []byte("# S\nindex\n")}, "index.md": {Data: []byte("# I\n")}}
	m, err := manual.Load(src, manual.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if rec, _ := get(t, m.Handler(), "GET", "/docs/"); rec.Code != 200 {
		t.Fatal(rec.Code)
	}
}

func TestSearchShowsAtMostTwentyFiveResultsAndEscapesTheTextAroundTheMatch(t *testing.T) {
	manifest, pages := "# S\nindex\n", map[string]string{"index.md": "# Home\n\nHome page.\n"}
	for i := 0; i < 30; i++ {
		slug := "page-" + strings.Repeat("a", i+1)
		manifest += slug + "\n"
		pages[slug+".md"] = "# Page " + slug + "\n\nThe quantity `<b>` word appears here.\n"
	}
	m, err := manual.Load(source(manifest, pages), manual.Options{})
	if err != nil {
		t.Fatal(err)
	}
	_, body := get(t, m.Handler(), "GET", "/docs/search?q=quantity")
	results := body[strings.Index(body, `<ul class="results">`):]
	if n := strings.Count(results, "<li>"); n != 25 {
		t.Errorf("%d results, want 25", n)
	}
	if strings.Contains(results, "<b>") || !strings.Contains(results, "&lt;b&gt;") {
		t.Errorf("the text around a match was not escaped:\n%.600s", results)
	}
}

// Behind the console plugin's proxy the manual is reached at a longer address, such as
// /api/proxy/plugin/virtlens/backend/docs/reports, and the program cannot know the prefix. Every address in a page
// must therefore be relative to the page, so that it still lands inside the manual's folder under any prefix.
func TestEveryAddressInAPageStaysInsideTheManualWhateverPrefixItIsReachedUnder(t *testing.T) {
	h := serving(t)
	const prefix = "/api/proxy/plugin/virtlens/backend"
	attr := regexp.MustCompile(`(?i)\b(?:href|src|action)="([^"]*)"`)
	for _, p := range []string{"/docs/", "/docs/getting-started", "/docs/reports", "/docs/search?q=capacity", "/docs/no-such-page"} {
		_, body := get(t, h, "GET", p)
		base, err := url.Parse("https://console.example" + prefix + p)
		if err != nil {
			t.Fatal(err)
		}
		hits := attr.FindAllStringSubmatch(body, -1)
		if len(hits) < 5 {
			t.Fatalf("%s: read only %d addresses", p, len(hits))
		}
		for _, hit := range hits {
			ref := hit[1]
			if strings.HasPrefix(ref, "#") || ref == "/" {
				continue // the same page, and the link out to the program's own start page
			}
			to, err := base.Parse(ref)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(to.Path, prefix+"/docs/") {
				t.Errorf("%s holds %q, which leaves the manual when the prefix is %s (it goes to %s)", p, ref, prefix, to.Path)
			}
		}
	}
}

func TestTheManualServesItsOwnFontsAndOnlyThose(t *testing.T) {
	h := serving(t)
	for _, name := range []string{"IBMPlexSans-Regular-Latin1.woff2", "IBMPlexSans-SemiBold-Latin1.woff2", "IBMPlexMono-Regular-Latin1.woff2"} {
		rec, body := get(t, h, "GET", "/docs/fonts/"+name)
		if rec.Code != 200 || rec.Header().Get("Content-Type") != "font/woff2" || len(body) < 1000 {
			t.Errorf("%s: %d %q, %d bytes", name, rec.Code, rec.Header().Get("Content-Type"), len(body))
		}
	}
	for _, bad := range []string{"/docs/fonts/", "/docs/fonts/missing.woff2", "/docs/fonts/../manual.css", "/docs/fonts/%2e%2e/manual.css"} {
		if rec, _ := get(t, h, "GET", bad); rec.Code != 404 {
			t.Errorf("%s answered %d, want 404", bad, rec.Code)
		}
	}
	_, css := get(t, h, "GET", "/docs/manual.css")
	for _, want := range []string{"@font-face", "IBM Plex Sans", "IBM Plex Mono", "fonts/IBMPlexSans-Regular-Latin1.woff2"} {
		if !strings.Contains(css, want) {
			t.Errorf("the stylesheet does not hold %q", want)
		}
	}
}
