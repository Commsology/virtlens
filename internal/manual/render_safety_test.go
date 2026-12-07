package manual

import (
	"bytes"
	"strings"
	"testing"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
)

// GO-2026-5320: goldmark before v1.7.17 checked a link destination for a dangerous scheme before it decoded
// HTML5 named character references, so "javascript&colon;" reached the page as "javascript:". The manual's own
// link check already refuses such a destination (see TestRewriteLinksRefusesAScriptSchemeWrittenAsAnEntity below); this test pins
// the renderer, the second line of defence, with the options Load uses.
func TestRendererNeverEmitsAScriptSchemeWrittenAsAnEntity(t *testing.T) {
	md := goldmark.New(goldmark.WithExtensions(extension.Table), goldmark.WithParserOptions(parser.WithAutoHeadingID()))
	for _, dest := range []string{"javascript&colon;alert(1)", "java&Tab;script&colon;alert(1)", "JavaScript&colon;alert(1)"} {
		var buf bytes.Buffer
		if err := md.Convert([]byte("[x]("+dest+")"), &buf); err != nil {
			t.Fatal(err)
		}
		out := strings.ToLower(buf.String())
		if strings.Contains(out, `href="javascript:`) || strings.Contains(out, "href=\"java\tscript:") {
			t.Errorf("destination %q rendered as a live script link: %s", dest, buf.String())
		}
	}
}

func TestRewriteLinksRefusesAScriptSchemeWrittenAsAnEntity(t *testing.T) {
	md := goldmark.New(goldmark.WithExtensions(extension.Table), goldmark.WithParserOptions(parser.WithAutoHeadingID()))
	p, err := parse(md, entry{slug: "index", section: "Start", file: "index.md"}, "index.md", []byte("# T\n\n[x](javascript&colon;alert(1))\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := rewriteLinks(p, "index.md", map[string]*parsed{"index": p}); err == nil {
		t.Fatal("rewriteLinks accepted a destination that decodes to a script scheme")
	}
}
