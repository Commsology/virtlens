package manual_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/neil1taylor/virtlens/internal/manual"
)

const plainSVG = `<?xml version="1.0" encoding="UTF-8"?>
<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="10" height="10" content="&lt;mxfile/&gt;"><a xlink:href="https://www.drawio.com/doc/faq/svg-export-text-problems"><text x="1" y="1">Viewer does not support this</text></a><image width="4" height="4" xlink:href="data:image/png;base64,iVBORw0KGgo="/><rect width="10" height="10"/></svg>`

// withDiagram is a one-page manual with the given body and diagram files.
func withDiagram(body string, svgs map[string]string) fstest.MapFS {
	fsys := source("# S\nindex\n", map[string]string{"index.md": "# Title\n\n" + body})
	for name, b := range svgs {
		fsys["images/"+name] = &fstest.MapFile{Data: []byte(b)}
	}
	return fsys
}

func oneDiagram(body string) fstest.MapFS {
	return withDiagram(body, map[string]string{"x.drawio.svg": plainSVG})
}

func TestADrawioSVGWithAltTextLoadsAndIsShownAsAnImageNotAsMarkup(t *testing.T) {
	m, err := manual.Load(oneDiagram("![A user sends a token to the API server](images/x.drawio.svg)\n\n[Download the diagram](images/x.drawio.svg) to open it in draw.io."), manual.Options{})
	if err != nil {
		t.Fatal(err)
	}
	body := string(m.Pages()[0].Body)
	if !strings.Contains(body, `<img src="/docs/images/x.drawio.svg" alt="A user sends a token to the API server"`) {
		t.Fatalf("the diagram is not an <img> at the manual's address: %s", body)
	}
	if !strings.Contains(body, `href="/docs/images/x.drawio.svg"`) {
		t.Fatalf("the download link was not rewritten: %s", body)
	}
	if strings.Contains(body, "<svg") {
		t.Error("the diagram was put into the page as markup, where its scripts could run")
	}
	if !strings.Contains(m.Pages()[0].Text, "token to the API server") {
		t.Error("the alt text is not searchable")
	}
}

func TestADiagramIsServedSoThatNoScriptCanRun(t *testing.T) {
	m, err := manual.Load(oneDiagram("![Diagram of a read](images/x.drawio.svg)"), manual.Options{})
	if err != nil {
		t.Fatal(err)
	}
	h := m.Handler()
	rec, body := get(t, h, "GET", "/docs/images/x.drawio.svg")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/svg+xml" || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
	csp := rec.Header().Get("Content-Security-Policy")
	for _, want := range []string{"sandbox", "default-src 'none'", "img-src data:"} {
		if !strings.Contains(csp, want) {
			t.Errorf("Content-Security-Policy %q lacks %q", csp, want)
		}
	}
	if strings.Contains(csp, "script-src") && !strings.Contains(csp, "script-src 'none'") {
		t.Errorf("Content-Security-Policy allows scripts: %q", csp)
	}
	if got := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(got, "attachment") {
		t.Errorf("a diagram opened on its own should download, not render: Content-Disposition %q", got)
	}
	if body != plainSVG {
		t.Error("the served bytes are not the embedded file")
	}
	for _, other := range []string{"/docs/images/y.drawio.svg", "/docs/images/X.drawio.svg", "/docs/images/x.drawio.svg/", "/docs/images/%2e%2e/x.drawio.svg"} {
		if rec, _ := get(t, h, "GET", other); rec.Code != 404 {
			t.Errorf("%s: %d, want 404", other, rec.Code)
		}
	}
}

func TestLoadRefusesADiagramThatCouldRunCodeOrBreaksARule(t *testing.T) {
	use := "![Diagram of a read](images/x.drawio.svg)"
	svg := func(inner string) map[string]string {
		return map[string]string{"x.drawio.svg": `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="1" height="1">` + inner + `</svg>`}
	}
	cases := []struct {
		name string
		src  fstest.MapFS
		want string
	}{
		{"it holds a script element", withDiagram(use, svg(`<script>alert(1)</script>`)), "script"},
		{"it holds a script element in another namespace prefix", withDiagram(use, svg(`<s:script xmlns:s="http://www.w3.org/2000/svg">alert(1)</s:script>`)), "script"},
		{"an element has an event handler", withDiagram(use, svg(`<rect onload="alert(1)" width="1" height="1"/>`)), "onload"},
		{"an element has a click handler", withDiagram(use, svg(`<rect onclick="alert(1)" width="1" height="1"/>`)), "onclick"},
		{"a link runs javascript", withDiagram(use, svg(`<a xlink:href="javascript:alert(1)"><rect width="1" height="1"/></a>`)), "javascript"},
		{"a link runs javascript in upper case", withDiagram(use, svg(`<a href=" JaVaScRiPt:alert(1)"><rect width="1" height="1"/></a>`)), "javascript"},
		{"a picture comes from the network", withDiagram(use, svg(`<image xlink:href="https://example.com/a.png" width="1" height="1"/>`)), "https://example.com/a.png"},
		{"a picture comes from a data address that is not a picture", withDiagram(use, svg(`<image xlink:href="data:text/html;base64,PHNjcmlwdD4=" width="1" height="1"/>`)), "data:text/html"},
		{"it embeds another document", withDiagram(use, svg(`<iframe src="https://example.com"/>`)), "iframe"},
		{"it embeds an object", withDiagram(use, svg(`<object data="a"/>`)), "object"},
		{"it uses an external stylesheet or entity", withDiagram(use, map[string]string{"x.drawio.svg": `<?xml version="1.0"?><!DOCTYPE svg [<!ENTITY x SYSTEM "file:///etc/passwd">]><svg xmlns="http://www.w3.org/2000/svg">&x;</svg>`}), "entity"},
		{"it is not XML", withDiagram(use, map[string]string{"x.drawio.svg": "not svg"}), "SVG"},
		{"its root is not svg", withDiagram(use, map[string]string{"x.drawio.svg": `<html xmlns="http://www.w3.org/1999/xhtml"/>`}), "SVG"},
		{"it is a PNG named as a diagram", withDiagram(use, map[string]string{"x.drawio.svg": "\x89PNG\r\n\x1a\n"}), "SVG"},
		{"alt text is empty", oneDiagram("![](images/x.drawio.svg)"), "alt"},
		{"the file is missing", oneDiagram("![Shot](images/missing.drawio.svg)"), "missing.drawio.svg"},
		{"a diagram is shown by no page", oneDiagram("No picture here."), "x.drawio.svg is used by no page"},
		{"the name has capitals", withDiagram("![Shot](images/X.drawio.svg)", map[string]string{"X.drawio.svg": plainSVG}), "X.drawio.svg"},
		{"the name is a plain svg", withDiagram("![Shot](images/x.svg)", map[string]string{"x.svg": plainSVG}), "x.svg"},
		{"the download link goes to a missing diagram", oneDiagram("![Shot](images/x.drawio.svg)\n\n[Download](images/gone.drawio.svg)"), "gone.drawio.svg"},
		{"the download link has an absolute path", oneDiagram("![Shot](images/x.drawio.svg)\n\n[Download](/docs/images/x.drawio.svg)"), "link"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := manual.Load(c.src, manual.Options{})
			if err == nil {
				t.Fatal("Load accepted it")
			}
			if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(c.want)) {
				t.Fatalf("error %q does not mention %q", err, c.want)
			}
		})
	}
}

func TestLoadHoldsTheDiagramsToTheSizeBudget(t *testing.T) {
	pad := func(n int) string {
		return strings.Replace(plainSVG, "<rect", "<!--"+strings.Repeat("a", n)+"--><rect", 1)
	}
	two := func(a, b string) fstest.MapFS {
		return withDiagram("![A](images/a.drawio.svg)\n\n![B](images/b.drawio.svg)", map[string]string{"a.drawio.svg": a, "b.drawio.svg": b})
	}
	big, small := pad(2000), pad(10)
	if _, err := manual.Load(two(small, small), manual.Options{MaxDiagramBytes: len(big) - 1, MaxDiagramsBytes: 10 * len(big)}); err != nil {
		t.Fatalf("two small diagrams within budget were refused: %v", err)
	}
	if _, err := manual.Load(two(big, small), manual.Options{MaxDiagramBytes: len(big) - 1, MaxDiagramsBytes: 10 * len(big)}); err == nil || !strings.Contains(err.Error(), "a.drawio.svg") || !strings.Contains(err.Error(), "at most") {
		t.Errorf("one diagram over its budget: %v", err)
	}
	if _, err := manual.Load(two(big, big), manual.Options{MaxDiagramBytes: len(big), MaxDiagramsBytes: 2*len(big) - 1}); err == nil || !strings.Contains(err.Error(), "together") {
		t.Errorf("diagrams over the total budget: %v", err)
	}
	if _, err := manual.Load(two(big, big), manual.Options{MaxDiagramBytes: len(big), MaxDiagramsBytes: 2 * len(big)}); err != nil {
		t.Errorf("diagrams exactly at the budget were refused: %v", err)
	}
}

func TestADiagramAndAScreenshotCanShareAPage(t *testing.T) {
	fsys := withImages(t, "![Shot](images/x.png)\n\n![Diagram](images/y.drawio.svg)", map[string][]byte{"x.png": pngOf(t, 8, false)},
		sidecar(t, map[string]manual.ImageSource{"x.png": okSource()}))
	fsys["images/y.drawio.svg"] = &fstest.MapFile{Data: []byte(plainSVG)}
	if _, err := manual.Load(fsys, manual.Options{}); err != nil {
		t.Fatal(err)
	}
}
