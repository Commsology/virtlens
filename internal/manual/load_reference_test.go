package manual_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/neil1taylor/virtlens/internal/manual"
)

// The generated reference pages live in reference/, listed in reference/contents.txt, apart from the
// hand-written pages and their contents.txt, so a hand edit and a generated page never share a file.

func withReference(manifest string, pages map[string]string) fstest.MapFS {
	src := goodSource()
	for name, body := range pages {
		src[name] = &fstest.MapFile{Data: []byte(body + "\n")}
	}
	src["reference/contents.txt"] = &fstest.MapFile{Data: []byte(manifest)}
	return src
}

func TestReferencePagesLoadAfterTheHandWrittenOnesAndLinkBothWays(t *testing.T) {
	src := withReference("# Reference\ntable-vms\n", map[string]string{
		"reference/table-vms.md": "# Virtual machines\n\nBack to [the start](index.md) and the [sign in](getting-started.md#sign-in).\n\n## Columns\n\ntext",
	})
	src["index.md"] = &fstest.MapFile{Data: []byte(goodIndex + "\nSee [the table](table-vms.md#columns).\n")}
	m, err := manual.Load(src, manual.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range m.Pages() {
		got = append(got, p.Slug+"/"+p.Section)
	}
	if want := "index/Start here getting-started/Start here table-vms/Reference"; strings.Join(got, " ") != want {
		t.Fatalf("pages %v, want %s", got, want)
	}
	h := m.Handler()
	if rec, body := get(t, h, "GET", "/docs/table-vms"); rec.Code != 200 || !strings.Contains(body, "Virtual machines") {
		t.Fatalf("the reference page is not served: %d", rec.Code)
	}
}

func TestLoadRefusesAReferenceFolderThatBreaksARule(t *testing.T) {
	cases := []struct {
		name string
		src  fstest.MapFS
		want string
	}{
		{"a reference page is not listed", withReference("# R\na\n", map[string]string{"reference/a.md": "# A\n", "reference/b.md": "# B\n"}), "reference/b.md is not listed"},
		{"a listed reference page has no file", withReference("# R\na\nghost\n", map[string]string{"reference/a.md": "# A\n"}), "reference/ghost.md"},
		{"a slug is both a hand-written and a reference page", withReference("# R\ngetting-started\n", map[string]string{"reference/getting-started.md": "# A\n"}), "getting-started"},
		{"a slug is listed twice in the reference", withReference("# R\na\na\n", map[string]string{"reference/a.md": "# A\n"}), "twice"},
		{"a reference page comes before any section", withReference("a\n", map[string]string{"reference/a.md": "# A\n"}), "section"},
		{"a reference page holds raw HTML", withReference("# R\na\n", map[string]string{"reference/a.md": "# A\n\n<b>x</b>\n"}), "reference/a.md holds raw HTML"},
		{"a reference page links a page that does not exist", withReference("# R\na\n", map[string]string{"reference/a.md": "# A\n\n[x](nope.md)\n"}), "reference/a.md"},
		{"a reference page holds a real-looking address", withReference("# R\na\n", map[string]string{"reference/a.md": "# A\n\nThe node is 10.240.64.7.\n"}), "reference/a.md"},
		{"a reference page has no title", withReference("# R\na\n", map[string]string{"reference/a.md": "Text.\n"}), "reference/a.md has no title"},
		{"a hand-written page sits in the reference folder only", withReference("# R\nindex\n", map[string]string{"reference/index.md": "# A\n"}), "index"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := manual.Load(c.src, manual.Options{})
			if err == nil {
				t.Fatal("Load accepted it")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error %q does not mention %q", err, c.want)
			}
		})
	}
}

func TestAManualWithNoReferenceFolderStillLoads(t *testing.T) {
	if _, err := manual.Load(goodSource(), manual.Options{}); err != nil {
		t.Fatal(err)
	}
}
