package export_test

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/export"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func query(t *testing.T, raw string) url.Values {
	t.Helper()
	v, err := url.ParseQuery(raw)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestNoSelectorMeansEveryTableAndEveryVM(t *testing.T) {
	sel, err := export.ParseSelection(query(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	if len(sel.Sections) != 0 || len(sel.Namespaces) != 0 || len(sel.Nodes) != 0 || len(sel.Labels) != 0 {
		t.Fatalf("an empty request selected %+v", sel)
	}
}

func TestSelectorsAreReadFromRepeatedAndCommaSeparatedValues(t *testing.T) {
	sel, err := export.ParseSelection(query(t, "section=vms,disks&section=nics&namespace=prod&namespace=dev,data&node=node-1&label=app=web&label=tier"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"sections": {"vms", "disks", "nics"}, "namespaces": {"prod", "dev", "data"}, "nodes": {"node-1"}, "labels": {"app=web", "tier"},
	}
	got := map[string][]string{"sections": sel.Sections, "namespaces": sel.Namespaces, "nodes": sel.Nodes, "labels": sel.Labels}
	for k, w := range want {
		if strings.Join(got[k], "|") != strings.Join(w, "|") {
			t.Errorf("%s: got %v, want %v", k, got[k], w)
		}
	}
}

func TestEveryRegistryTableIsAValidSection(t *testing.T) {
	for _, tb := range tables.All() {
		if _, err := export.ParseSelection(query(t, "section="+tb.ID)); err != nil {
			t.Errorf("table %q is refused as a section: %v", tb.ID, err)
		}
	}
}

func TestARequestThatNamesSomethingInvalidIsRefusedWithASentenceNamingIt(t *testing.T) {
	many := func(prefix string, n int) string {
		var parts []string
		for i := 0; i < n; i++ {
			parts = append(parts, prefix+"="+strings.Repeat("a", 1+i%5)+strings.Repeat("b", i/5+1))
		}
		return strings.Join(parts, "&")
	}
	for _, c := range []struct{ name, query, mentions string }{
		{"unknown section", "section=vms,nope", "nope"},
		{"empty section", "section=", "section"},
		{"section with markup", "section=%3Cb%3E", "section"},
		{"namespace upper case", "namespace=Prod", "Prod"},
		{"namespace with a slash", "namespace=a/b", "a/b"},
		{"namespace too long", "namespace=" + strings.Repeat("a", 64), "namespace"},
		{"node with a space", "node=a%20b", "node"},
		{"node too long", "node=" + strings.Repeat("a", 254), "node"},
		{"label with a space", "label=a%20b", "label"},
		{"label with no key", "label==x", "label"},
		{"label value with a newline", "label=a=b%0Ac", "label"},
		{"label key too long", "label=" + strings.Repeat("a", 64) + "=x", "label"},
		{"label value too long", "label=a=" + strings.Repeat("x", 64), "label"},
		{"too many namespaces", many("namespace", export.MaxSelectorValues+1), "namespace"},
		{"too many labels", many("label", export.MaxSelectorValues+1), "label"},
		{"too many sections", strings.Repeat("section=vms&", len(tables.All())+1), "section"},
	} {
		_, err := export.ParseSelection(query(t, c.query))
		var re *export.RequestError
		if !errors.As(err, &re) {
			t.Errorf("%s: want a *RequestError, got %v", c.name, err)
			continue
		}
		if !strings.Contains(re.Error(), c.mentions) {
			t.Errorf("%s: %q does not mention %q", c.name, re.Error(), c.mentions)
		}
	}
}

func TestFormatsAreNamedAndUnknownOnesRefused(t *testing.T) {
	for in, want := range map[string]export.Format{"": export.FormatHTML, "html": export.FormatHTML, "json": export.FormatJSON, "ansible": export.FormatAnsible, "pdf": export.FormatPDF} {
		got, err := export.ParseFormat(in)
		if err != nil || got != want {
			t.Errorf("format %q: got %v, %v", in, got, err)
		}
	}
	var re *export.RequestError
	if _, err := export.ParseFormat("docx"); !errors.As(err, &re) || !strings.Contains(re.Error(), "docx") {
		t.Errorf("an unknown format: %v", err)
	}
}

func TestFileNamesCarryTheClusterTheMinuteAndTheFormatAndAreNotWorkbookNames(t *testing.T) {
	for f, want := range map[export.Format]string{
		export.FormatHTML:    "virtlens-lab-1-20261120-1405.html",
		export.FormatJSON:    "virtlens-lab-1-20261120-1405.json",
		export.FormatAnsible: "virtlens-lab-1-20261120-1405-inventory.yml",
		export.FormatPDF:     "virtlens-lab-1-20261120-1405-summary.pdf",
	} {
		got := export.ReportFileName("Lab 1", at, f)
		if got != want {
			t.Errorf("%s: %q, want %q", f, got, want)
		}
		if _, ok := export.ParseFileName(got); ok {
			t.Errorf("%q would be taken for a scheduled workbook", got)
		}
	}
}
