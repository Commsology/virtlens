package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/health"
	"github.com/neil1taylor/virtlens/internal/manualgen"
	"github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// These tests read the committed pages the way a person would, and compare what they list with the registries
// in both directions: every registry entry has its place on a page, and no page lists what no registry holds.
// They do not use the generator's own code to read the pages, so a generator that drops or invents an entry
// is caught here.

func page(t *testing.T, slug string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(referenceDir, slug+".md"))
	if err != nil {
		t.Fatalf("the page %s is not committed: %v", slug, err)
	}
	return string(b)
}

func found(body, pattern string) []string {
	var out []string
	for _, m := range regexp.MustCompile(pattern).FindAllStringSubmatch(body, -1) {
		out = append(out, m[1])
	}
	sort.Strings(out)
	return out
}

func sameSet(t *testing.T, what string, onPage, inRegistry []string) {
	t.Helper()
	sort.Strings(onPage)
	sort.Strings(inRegistry)
	if strings.Join(onPage, "\x00") == strings.Join(inRegistry, "\x00") {
		return
	}
	have := map[string]bool{}
	for _, k := range inRegistry {
		have[k] = true
	}
	for _, k := range onPage {
		if !have[k] {
			t.Errorf("%s: the page lists %q, which the registry does not hold", what, k)
		}
		delete(have, k)
	}
	for k := range have {
		t.Errorf("%s: the registry holds %q, which the page does not list", what, k)
	}
}

// pagesWithPrefix lists the slugs of committed pages whose name starts with prefix.
func pagesWithPrefix(t *testing.T, prefix string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(referenceDir, prefix+"*.md"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range files {
		out = append(out, strings.TrimSuffix(filepath.Base(f), ".md"))
	}
	return out
}

func TestEveryTableAndColumnHasAPlaceOnAPageAndNoPageListsMore(t *testing.T) {
	var want []string
	for _, tb := range referenceInput(t).Tables {
		want = append(want, manualgen.TableSlug(tb.ID))
		var keys []string
		for _, c := range tb.Columns {
			keys = append(keys, c.Key)
		}
		sameSet(t, "table "+tb.ID, found(page(t, manualgen.TableSlug(tb.ID)), "(?m)^- \\*\\*Key:\\*\\* `([^`]+)`$"), keys)
	}
	sameSet(t, "table pages", pagesWithPrefix(t, "table-"), want)
	if len(want) < 30 {
		t.Fatalf("only %d tables", len(want))
	}
}

func TestEveryCheckHasAPlaceOnThePageAndNoPageListsMore(t *testing.T) {
	var ids []string
	for _, c := range health.Checks() {
		ids = append(ids, c.ID)
	}
	body := page(t, "reference-health-checks")
	sameSet(t, "health check headings", found(body, "(?m)^## ([A-Z]{2}[0-9]{3})$"), ids)
	sameSet(t, "health check table rows", found(body, `(?m)^\| \[([A-Z]{2}[0-9]{3})\]\(`), ids)
}

func TestEveryReportItsCardsAndListsHaveAPlaceOnAPageAndNoPageListsMore(t *testing.T) {
	prev := reports.Current()
	defer func() { _ = reports.Configure(prev) }()
	if err := reports.Configure(reports.DefaultSettings()); err != nil {
		t.Fatal(err)
	}
	var slugs []string
	snap := demo.Snapshot()
	for _, e := range reports.Index() {
		slugs = append(slugs, manualgen.ReportSlug(e.ID))
		built, _ := reports.Build(snap, e.ID, reports.Rates{})
		var cards, lists []string
		for _, c := range built.Summary.Cards {
			cards = append(cards, c.ID)
		}
		for _, l := range built.Summary.Lists {
			lists = append(lists, l.ID)
		}
		body := page(t, manualgen.ReportSlug(e.ID))
		cardPart, listPart, _ := strings.Cut(body, "\n## Lists\n")
		sameSet(t, "cards of "+e.ID, found(cardPart, "(?m)^- \\*\\*Id:\\*\\* `([^`]+)`$"), cards)
		sameSet(t, "lists of "+e.ID, found(listPart, "(?m)^- \\*\\*Id:\\*\\* `([^`]+)`$"), lists)
		var flags []string
		for _, th := range built.Thresholds {
			if strings.HasPrefix(th.Flag, "--") && !strings.Contains(th.Flag, " ") {
				flags = append(flags, th.Flag)
			}
		}
		sameSet(t, "threshold flags of "+e.ID, found(body, "(?m)^\\| .* \\| `(--[a-z-]+)` \\|$"), flags)
	}
	sameSet(t, "report pages", pagesWithPrefix(t, "report-"), slugs)
}

func TestEveryCommandAndFlagHasAPlaceOnAPageAndNoPageListsMore(t *testing.T) {
	var slugs []string
	for _, name := range commandNames(t) {
		slugs = append(slugs, manualgen.CommandSlug(name))
		var flags []string
		if !flagless[name] {
			c, err := manualgen.ParseFlagHelp(name, helpOf(t, name))
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range c.Flags {
				flags = append(flags, f.Name)
			}
		}
		onPage := found(page(t, manualgen.CommandSlug(name)), "(?m)^\\| `--?([a-z0-9-]+)` \\|")
		sameSet(t, "flags of virtlens "+name, onPage, flags)
	}
	sameSet(t, "command pages", pagesWithPrefix(t, "command-"), slugs)
}

func TestEveryRouteOfTheContractHasAPlaceOnThePageAndNoPageListsMore(t *testing.T) {
	doc, err := openapi3.NewLoader().LoadFromFile(contractFile)
	if err != nil {
		t.Fatal(err)
	}
	var routes []string
	for path, item := range doc.Paths.Map() {
		for method := range item.Operations() {
			routes = append(routes, method+" "+path)
		}
	}
	body := page(t, "reference-api")
	sameSet(t, "API headings", found(body, "(?m)^## ((?:GET|POST|PUT|PATCH|DELETE|HEAD) /\\S+)$"), routes)
	// Markdown escapes the braces of a path parameter in neither the heading nor the table, so the two agree.
	sameSet(t, "API table rows", found(body, "(?m)^\\| `((?:GET|POST|PUT|PATCH|DELETE|HEAD) /[^`]+)` \\|"), routes)
}

func TestEveryGeneratedPageSaysItIsGeneratedAndIsListedAndTheSlugsPointAtPages(t *testing.T) {
	pages := pagesWithPrefix(t, "")
	contents, err := os.ReadFile(filepath.Join(referenceDir, "contents.txt"))
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, l := range strings.Split(string(contents), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "# ") {
			listed = append(listed, l)
		}
	}
	sameSet(t, "contents.txt", listed, pages)
	for _, slug := range pages {
		if !strings.Contains(page(t, slug), manualgen.Marker) {
			t.Errorf("%s does not say it is generated", slug)
		}
	}
	raw, err := os.ReadFile(filepath.Join(referenceDir, "slugs.json"))
	if err != nil {
		t.Fatal(err)
	}
	var s manualgen.Slugs
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, p := range pages {
		have[p] = true
	}
	var named []string
	for id, slug := range s.Tables {
		if _, ok := tables.Get(id); !ok {
			t.Errorf("slugs.json names the table %s, which is not registered", id)
		}
		named = append(named, slug)
	}
	for _, slug := range s.Reports {
		named = append(named, slug)
	}
	for _, slug := range s.CommandLine.Commands {
		named = append(named, slug)
	}
	named = append(named, s.HealthChecks.Page, s.CommandLine.Page, s.API)
	for _, slug := range named {
		if !have[slug] {
			t.Errorf("slugs.json names %s, which is not a page", slug)
		}
	}
	for id, anchor := range s.HealthChecks.Anchors {
		if !strings.Contains(page(t, s.HealthChecks.Page), "\n## "+id+"\n") || anchor != strings.ToLower(id) {
			t.Errorf("slugs.json: the check %s has no heading %s", id, anchor)
		}
	}
	if len(s.Tables) != len(tables.All()) {
		t.Errorf("slugs.json has %d tables, the registry %d", len(s.Tables), len(tables.All()))
	}
}

// slugs.json says which manual page explains each page of the web interface, for the Help links. A page of the
// interface that has neither a page nor a reason for none must fail here, so the list cannot fall behind.
func TestEveryPageOfTheWebInterfaceIsInSlugsJsonWithAPageOrAReason(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(referenceDir, "slugs.json"))
	if err != nil {
		t.Fatal(err)
	}
	var s manualgen.Slugs
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	nav, err := os.ReadFile(navFile)
	if err != nil {
		t.Fatal(err)
	}
	items, err := manualgen.ParseNav(string(nav))
	if err != nil {
		t.Fatal(err)
	}
	listed := listedPages(t)
	web := readWebPages(t)
	var want []string
	for _, n := range items {
		want = append(want, n.ID)
	}
	for id := range web.Pages {
		if !slicesContains(want, id) {
			want = append(want, id)
		}
	}
	var got []string
	for id, p := range s.WebPages {
		got = append(got, id)
		switch {
		case p.Page == nil && p.Reason == "":
			t.Errorf("the web page %s has neither a manual page nor a reason", id)
		case p.Page != nil && !listed[*p.Page]:
			t.Errorf("the web page %s names the manual page %s, which the manual does not list", id, *p.Page)
		}
	}
	sameSet(t, "web pages in slugs.json", got, want)

	// Every view file is one of the pages the list knows, so a new view with no entry fails.
	files, err := filepath.Glob(filepath.Join(viewsDir, "*.tsx"))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".tsx")
		if strings.Contains(name, ".test") {
			continue
		}
		target, ok := web.ViewFiles[name]
		if !ok {
			t.Errorf("the view %s is not in viewFiles of web-pages.json: say which web page it draws", name)
			continue
		}
		seen[name] = true
		if _, known := s.WebPages[target]; !known && target != "reports" {
			t.Errorf("the view %s draws %q, which is not a web page in slugs.json", name, target)
		}
	}
	for name := range web.ViewFiles {
		if !seen[name] {
			t.Errorf("viewFiles names %s, which is not a file of web/src/views", name)
		}
	}
}

func slicesContains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// pluginPageIDs are the pages of the console plugin, read from its extensions file: the id of a route is its path
// without the slash, and a tab on a page of the console is the lower-case kind of the object and "-tab". A route or
// tab added to the plugin with no entry in slugs.json must fail the next test.
func pluginPageIDs(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(extensionsFile)
	if err != nil {
		t.Fatal(err)
	}
	var ext []struct {
		Type       string `json:"type"`
		Properties struct {
			Path  string `json:"path"`
			Model struct {
				Kind string `json:"kind"`
			} `json:"model"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &ext); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, e := range ext {
		switch e.Type {
		case "console.page/route":
			ids = append(ids, strings.TrimPrefix(e.Properties.Path, "/"))
		case "console.tab/horizontalNav":
			ids = append(ids, strings.ToLower(e.Properties.Model.Kind)+"-tab")
		}
	}
	if len(ids) == 0 {
		t.Fatal("the extensions file has no page and no tab")
	}
	return ids
}

func TestEveryPageOfTheConsolePluginIsInSlugsJsonWithAPageOrAReason(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(referenceDir, "slugs.json"))
	if err != nil {
		t.Fatal(err)
	}
	var s manualgen.Slugs
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	listed := listedPages(t)
	var got []string
	for id, p := range s.PluginPages {
		got = append(got, id)
		switch {
		case p.Page == nil && p.Reason == "":
			t.Errorf("the plugin page %s has neither a manual page nor a reason", id)
		case p.Page != nil && !listed[*p.Page]:
			t.Errorf("the plugin page %s names the manual page %s, which the manual does not list", id, *p.Page)
		}
	}
	sameSet(t, "plugin pages in slugs.json", got, pluginPageIDs(t))
}

// listedPages are the slugs of every page the manual's two contents files list.
func listedPages(t *testing.T) map[string]bool {
	t.Helper()
	listed := map[string]bool{}
	for _, f := range []string{"../../docs/manual/contents.txt", filepath.Join(referenceDir, "contents.txt")} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range strings.Split(string(b), "\n") {
			if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "# ") {
				listed[l] = true
			}
		}
	}
	return listed
}
