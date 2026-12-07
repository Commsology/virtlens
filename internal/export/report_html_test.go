package export_test

import (
	"bytes"
	"html"
	"regexp"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/export"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func htmlOf(t *testing.T, r *export.Report) string {
	t.Helper()
	var buf bytes.Buffer
	if err := r.WriteHTML(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

var rowAttr = regexp.MustCompile(`<tr data-row="([^"]*)"`)

// htmlRows is the data-row of each table row of one section, unescaped.
func htmlRows(t *testing.T, doc, tableID string) []string {
	t.Helper()
	start := strings.Index(doc, `<section id="t-`+tableID+`"`)
	if start < 0 {
		t.Fatalf("no section %q in the HTML", tableID)
	}
	end := strings.Index(doc[start:], "</section>")
	var out []string
	for _, m := range rowAttr.FindAllStringSubmatch(doc[start:start+end], -1) {
		out = append(out, html.UnescapeString(m[1]))
	}
	return out
}

func TestTheHTMLHoldsOneRowPerSelectedRowOfEverySection(t *testing.T) {
	r := report(t, demo.Snapshot(), "namespace=prod")
	doc := htmlOf(t, r)
	for _, s := range r.Sections {
		got := htmlRows(t, doc, s.Table.ID)
		if strings.Join(got, "\n") != strings.Join(ids(s.Rows), "\n") {
			t.Errorf("%s: %d rows in the HTML, %d in the report", s.Table.ID, len(got), len(s.Rows))
		}
	}
}

// The file must open with the network cut: nothing it contains may be fetched.
func TestTheHTMLIsOneFileThatFetchesNothing(t *testing.T) {
	doc := htmlOf(t, report(t, demo.Snapshot(), ""))
	for _, banned := range []string{"<script", "<link", "<img", "<iframe", "<object", "<embed", "<form", "<base", "<audio", "<video", "<source", "@import", "url(", " src=", "srcset", "xlink:href"} {
		if strings.Contains(strings.ToLower(doc), banned) {
			t.Errorf("the HTML contains %q", banned)
		}
	}
	for _, m := range regexp.MustCompile(`href="([^"]*)"`).FindAllStringSubmatch(doc, -1) {
		if !strings.HasPrefix(m[1], "#") {
			t.Errorf("a link leaves the page: %q", m[1])
		}
	}
	if !strings.Contains(doc, `http-equiv="Content-Security-Policy"`) || !strings.Contains(doc, "default-src 'none'") {
		t.Error("the file does not forbid every fetch itself")
	}
	if !strings.HasPrefix(doc, "<!doctype html>") || !strings.Contains(doc, `<html lang="en"`) || !strings.Contains(doc, "<title>") {
		t.Error("the file needs a doctype, a language and a title")
	}
}

func TestEveryValueIsEscapedSoAHostileNameRunsNothing(t *testing.T) {
	snap := demo.Snapshot()
	vm := snap.VMs()[0]
	meta := vm["metadata"].(map[string]any)
	meta["name"] = `<script>alert(1)</script><img src=x onerror=alert(2)>`
	meta["annotations"] = map[string]any{`"><svg onload=alert(3)>`: `'"><b>x</b>`}
	meta["labels"] = map[string]any{"a": `</td><td>"injected`}
	doc := htmlOf(t, report(t, snap, ""))
	for _, banned := range []string{"<script>", "<img src=x", "<svg onload", "<b>x</b>", "</td><td>\"injected"} {
		if strings.Contains(doc, banned) {
			t.Errorf("unescaped text reached the page: %q", banned)
		}
	}
	if !strings.Contains(doc, html.EscapeString(`<script>alert(1)</script>`)) {
		t.Error("the hostile name is not shown, escaped")
	}
}

func TestAValueThatIsNotKnownIsADashWithTheWordsNotKnownAndTheReasonNeverZero(t *testing.T) {
	r := report(t, demo.Snapshot(), "section=vms")
	doc := htmlOf(t, r)
	if !strings.Contains(doc, `class="nk"`) || !strings.Contains(doc, "not known") {
		t.Fatal("an unknown cell is not marked")
	}
	var col tables.Column
	for _, c := range r.Sections[0].Columns {
		for _, row := range r.Sections[0].Rows {
			if row.Cells[c.Key] == nil && c.Help != "" {
				col = c
			}
		}
		if col.Key != "" {
			break
		}
	}
	if col.Key == "" {
		t.Fatal("the demo has no unknown cell in a column with help")
	}
	reason := html.EscapeString(strings.TrimSpace(strings.Split(col.Help, ".")[0]))
	if !strings.Contains(doc, html.EscapeString(tables.HeaderOf(col))+": ") || !strings.Contains(doc, reason) {
		t.Errorf("the reason column %q has unknown cells is not given", col.Key)
	}
	if regexp.MustCompile(`<td class="nk">\s*0\s*</td>`).MatchString(doc) {
		t.Error("an unknown cell reads 0")
	}
}

func TestEveryRowEndsWithTheClusterNameAndUID(t *testing.T) {
	r := report(t, demo.Snapshot(), "section=vms")
	doc := htmlOf(t, r)
	if !strings.Contains(doc, "<th scope=\"col\">Cluster</th>") || !strings.Contains(doc, "<th scope=\"col\">Cluster UID</th>") {
		t.Fatal("the cluster columns are missing")
	}
	if n := strings.Count(doc, `data-cluster="`); n != len(r.VMs) {
		t.Fatalf("%d rows carry the cluster, want %d", n, len(r.VMs))
	}
}

func TestTheIssuesSectionNamesWhatCouldNotBeReadAndSaysWhenNothingWas(t *testing.T) {
	snap := demo.Snapshot()
	snap.Scope = snapshot.Scope{Namespaces: []string{"prod"}, Refusals: []snapshot.Refusal{{Resource: "nodes", Verb: "list", Role: "cluster-reader"}}}
	doc := htmlOf(t, report(t, snap, ""))
	i := strings.Index(doc, `<section id="issues"`)
	if i < 0 || !strings.Contains(doc[i:], "nodes") || !strings.Contains(doc[i:], "Refused") {
		t.Fatalf("the Issues section does not name the refused read")
	}
	if !strings.Contains(doc, "Limited") || !strings.Contains(doc, "prod") {
		t.Error("a limited user's report does not say it is limited")
	}
	clean := htmlOf(t, report(t, demo.Snapshot(), "section=vms"))
	if j := strings.Index(clean, `<section id="issues"`); j < 0 {
		t.Fatal("a report with no issues still has an Issues section")
	}
}

func TestASectionThatCouldNotBeReadSaysWhyInsteadOfShowingNoRows(t *testing.T) {
	snap := demo.Snapshot()
	tb, _ := tables.Get("storageClasses")
	snap.Missing = []string{tb.Needs}
	doc := htmlOf(t, report(t, snap, "section=storageClasses"))
	i := strings.Index(doc, `<section id="t-storageClasses"`)
	if i < 0 || !strings.Contains(doc[i:], "is not installed on this cluster") || strings.Contains(doc[i:i+strings.Index(doc[i:], "</section>")], "<table") {
		t.Fatal("the section shows a table instead of saying why it has no rows")
	}
}
