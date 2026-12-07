package export_test

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/export"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func pdfOf(t *testing.T, r *export.Report) string {
	t.Helper()
	var buf bytes.Buffer
	if err := r.WritePDF(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// checkPDF verifies the structure: header, trailer, a cross-reference table
// whose offsets point at their objects, and exactly one page.
func checkPDF(t *testing.T, doc string) {
	t.Helper()
	if !strings.HasPrefix(doc, "%PDF-1.4\n") || !strings.HasSuffix(doc, "%%EOF\n") {
		t.Fatalf("not a PDF: %.20q ... %.20q", doc, doc[max(0, len(doc)-20):])
	}
	m := regexp.MustCompile(`startxref\n(\d+)\n%%EOF\n$`).FindStringSubmatch(doc)
	if m == nil {
		t.Fatal("no startxref")
	}
	start, _ := strconv.Atoi(m[1])
	if !strings.HasPrefix(doc[start:], "xref\n0 ") {
		t.Fatalf("startxref %d does not point at the table", start)
	}
	lines := strings.Split(doc[start:], "\n")
	var count int
	if _, err := fmt.Sscanf(lines[1], "0 %d", &count); err != nil {
		t.Fatal(err)
	}
	for i := 1; i < count; i++ {
		off, _ := strconv.Atoi(strings.Fields(lines[2+i])[0])
		if !strings.HasPrefix(doc[off:], fmt.Sprintf("%d 0 obj\n", i)) {
			t.Errorf("object %d: offset %d does not point at it", i, off)
		}
	}
	if n := strings.Count(doc, "/Type /Page\n") + strings.Count(doc, "/Type /Page "); n != 1 {
		t.Errorf("%d pages", n)
	}
	if !strings.Contains(doc, "/Count 1") {
		t.Error("the page tree does not count one page")
	}
}

func TestThePDFIsOnePageWithTheSummaryOfTheSelection(t *testing.T) {
	r := report(t, demo.Snapshot(), "namespace=prod")
	doc := pdfOf(t, r)
	checkPDF(t, doc)
	for _, want := range []string{r.Cluster.Name, "VMs: 16", "Exported by: kube:admin", "Scope: Full", "Issues"} {
		if !strings.Contains(doc, want) {
			t.Errorf("the page does not say %q", want)
		}
	}
	for _, s := range r.Sections {
		if !strings.Contains(doc, s.Table.Title) {
			t.Errorf("the page does not list the section %q", s.Table.Title)
		}
	}
}

func TestThePDFCountsVMsByStatusAndSaysHowManyHaveNoKnownSize(t *testing.T) {
	doc := pdfOf(t, report(t, demo.Snapshot(), ""))
	if !strings.Contains(doc, "VMs: 50") || !strings.Contains(doc, "Running: ") || !strings.Contains(doc, "have no known value") {
		t.Errorf("summary lines missing")
	}
}

func TestTextThatIsNotWinAnsiIsShownAsAQuestionMarkAndPDFSyntaxIsEscaped(t *testing.T) {
	snap := demo.Snapshot()
	info := export.Info{User: `a)(\b → é`, Version: "v1", At: at, ClusterFallback: "fallback"}
	doc := pdfOf2(t, snap, info)
	checkPDF(t, doc)
	if !strings.Contains(doc, `Exported by: a\)\(\\b ? \351`) {
		t.Errorf("the user name is not escaped and encoded:\n%s", doc[strings.Index(doc, "Exported by"):][:60])
	}
}

func pdfOf2(t *testing.T, snap *snapshot.Snapshot, in export.Info) string {
	t.Helper()
	var buf bytes.Buffer
	if err := export.BuildReport(snap, in, export.Selection{}).WritePDF(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestThePDFStaysOnOnePageWhateverTheNumberOfIssuesAndSaysHowManyWereLeftOut(t *testing.T) {
	snap := demo.Snapshot()
	var refusals []snapshot.Refusal
	for i := 0; i < 400; i++ {
		refusals = append(refusals, snapshot.Refusal{Resource: fmt.Sprintf("thing%d.example.com", i), Verb: "list", Role: "admin"})
	}
	snap.Scope = snapshot.Scope{Namespaces: []string{"prod"}, Refusals: refusals}
	doc := pdfOf(t, report(t, snap, ""))
	checkPDF(t, doc)
	if !strings.Contains(doc, "more issues are in the HTML and JSON exports") {
		t.Error("the page does not say that issues were left out")
	}
	if n := strings.Count(doc, ") Tj"); n > 62 {
		t.Errorf("%d lines of text on the page", n)
	}
}
