package manual_test

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	docs "github.com/neil1taylor/virtlens/docs/manual"
	"github.com/neil1taylor/virtlens/internal/manual"
)

func TestTheManualInTheBinaryLoadsAndServesEveryPageItLists(t *testing.T) {
	m, err := manual.Load(docs.Files(), manual.Options{Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Pages()) < 3 {
		t.Fatalf("the manual has %d pages", len(m.Pages()))
	}
	h := m.Handler()
	for _, p := range m.Pages() {
		target := "/docs/" + p.Slug
		if p.Slug == "index" {
			target = "/docs/"
		}
		if rec, body := get(t, h, "GET", target); rec.Code != 200 || !strings.Contains(body, "<h1") {
			t.Errorf("%s: %d", target, rec.Code)
		}
		if strings.TrimSpace(p.Text) == "" {
			t.Errorf("%s has no text", p.Slug)
		}
	}
}

// The screenshots in the binary are within the size budget, each has a record of the data it came from, and that data
// is the demo or the cleaned lab bundle: the pixels cannot be searched for a real name, so this is what can be checked.
func TestTheScreenshotsInTheBinaryAreWithinBudgetAndSaySourcesWhichAreNotRealClusters(t *testing.T) {
	entries, err := fs.ReadDir(docs.Files(), "images")
	if err != nil {
		t.Fatal(err)
	}
	total, pictures := 0, 0
	for _, e := range entries {
		if e.Name() == "sources.json" || strings.HasSuffix(e.Name(), ".drawio.svg") {
			continue
		}
		b, err := fs.ReadFile(docs.Files(), "images/"+e.Name())
		if err != nil {
			t.Fatal(err)
		}
		pictures++
		total += len(b)
		if len(b) > manual.DefaultMaxImageBytes {
			t.Errorf("%s is %d bytes", e.Name(), len(b))
		}
	}
	if pictures < 8 || total > manual.DefaultMaxImagesBytes {
		t.Errorf("%d images of %d bytes", pictures, total)
	}
	raw, err := fs.ReadFile(docs.Files(), "images/sources.json")
	if err != nil {
		t.Fatal(err)
	}
	var rec struct {
		Images map[string]manual.ImageSource `json:"images"`
	}
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatal(err)
	}
	if len(rec.Images) != pictures {
		t.Errorf("%d images and %d records", pictures, len(rec.Images))
	}
	for name, s := range rec.Images {
		if s.Source != manual.SourceDemo && s.Source != manual.SourceLab {
			t.Errorf("%s was made from %q", name, s.Source)
		}
	}
}

// Every page, written by hand or generated, shows a diagram, offers it for download, and puts it before its terms, as
// the writing rules for these pages say. A page may show a diagram that another page shows too, as the pages of one
// reference group do.
func TestEveryPageShowsADiagramWithADownloadLinkBeforeItsTerms(t *testing.T) {
	m, err := manual.Load(docs.Files(), manual.Options{Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range m.Pages() {
		body := string(p.Body)
		img := strings.Index(body, `.drawio.svg" alt="`)
		if img < 0 {
			t.Errorf("%s shows no diagram", p.Slug)
			continue
		}
		if !strings.Contains(body, `>Download the diagram</a>`) {
			t.Errorf("%s has no download link for its diagram", p.Slug)
		}
		if terms := strings.Index(body, `Terms used in this page</h2>`); terms >= 0 && terms < img {
			t.Errorf("%s puts its terms before its diagram", p.Slug)
		}
	}
	if len(m.Pages()) < 90 {
		t.Errorf("only %d pages were checked", len(m.Pages()))
	}
}

// The package serves the manual; it must never be able to ask the network for anything. This reads its
// source for the calls that would, so a later change that adds one fails here before it reaches a site with no network.
func TestThePackageHoldsNoCodeThatCouldCallTheNetwork(t *testing.T) {
	banned := []string{"http.Get(", "http.Post(", "http.Head(", "http.DefaultClient", "http.Client", "http.DefaultTransport", "http.NewRequest",
		"net.Dial", "net.Lookup", "net.Listen", "RoundTrip", "exec.Command"}
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		file, err := parser.ParseFile(token.NewFileSet(), f, b, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range file.Imports {
			path := strings.Trim(imp.Path.Value, `"`)
			first, _, _ := strings.Cut(path, "/")
			if strings.Contains(first, ".") && !strings.HasPrefix(path, "github.com/yuin/goldmark") {
				t.Errorf("%s imports %s: the package may import only the standard library and goldmark, so it cannot read a cluster", f, path)
			}
		}
		for _, bad := range banned {
			if strings.Contains(string(b), bad) {
				t.Errorf("%s uses %s", f, bad)
			}
		}
	}
}

// The Help links of both front ends come from slugs.json, which is embedded with the pages. This is the link check,
// both ways: every address in the help answer is served by the manual (a slug that points at a page that does not
// exist fails), and every table page and report page the manual has is some Help link's target (a page that no
// link reaches fails, so a table cannot be added with a page nobody can open from the application).
func TestEveryHelpLinkOfTheManualInTheBinaryGoesToAPageAndEveryTableAndReportPageHasALink(t *testing.T) {
	m, err := manual.Load(docs.Files(), manual.Options{Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	slugs, err := fs.ReadFile(docs.Files(), "reference/slugs.json")
	if err != nil {
		t.Fatalf("slugs.json is not embedded with the manual: %v", err)
	}
	h, err := m.Help(slugs)
	if err != nil {
		t.Fatal(err)
	}
	reached := map[string]bool{}
	all := []map[string]manual.HelpEntry{h.Tables, h.Reports, h.Pages, h.PluginPages, {"contents": h.Contents}}
	for _, group := range all {
		for id, e := range group {
			reached[e.Path] = true
			if rec, _ := get(t, m.Handler(), "GET", e.Path); rec.Code != 200 || e.Title == "" {
				t.Errorf("the help link of %s goes to %s: %d, title %q", id, e.Path, rec.Code, e.Title)
			}
		}
	}
	for _, p := range m.Pages() {
		if (strings.HasPrefix(p.Slug, "table-") || strings.HasPrefix(p.Slug, "report-")) && !reached["/docs/"+p.Slug] {
			t.Errorf("the page %s is the target of no Help link", p.Slug)
		}
	}
}

// The Fleet, Topology and Migration check screens each have a page of their own, not the contents.
func TestFleetTopologyAndMigrationCheckHaveTheirOwnHelpPage(t *testing.T) {
	m, err := manual.Load(docs.Files(), manual.Options{Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	slugs, err := fs.ReadFile(docs.Files(), "reference/slugs.json")
	if err != nil {
		t.Fatal(err)
	}
	h, err := m.Help(slugs)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"fleet": "/docs/browse-fleet", "topology": "/docs/topology-views", "migration-check": "/docs/migration-check"} {
		if got := h.Pages[id].Path; got != want {
			t.Errorf("the Help link of %s goes to %q, want %q", id, got, want)
		}
	}
}
