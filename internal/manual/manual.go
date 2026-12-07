// Package manual is the user manual that is built into the binary and served at /docs.
//
// The pages are Markdown files in docs/manual, listed in order in docs/manual/contents.txt. Load reads and
// checks them all when the server starts: a page that is listed but missing, a link that goes nowhere, raw
// HTML, an image that is not an embedded PNG or diagram with a description, or a string that looks like it came from a
// real environment makes Load fail, so none of those can reach a release. The pages are rendered to HTML in memory and served with a stylesheet from this
// package. Nothing is fetched from the network, by the server or by the page.
package manual

import (
	"bufio"
	"bytes"
	"fmt"
	"html/template"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// Options are what Load needs besides the files.
type Options struct {
	// Version is the VirtLens version, shown in the footer of every page.
	Version string
	// Forbidden are further strings no page may hold, for example the names of a customer or of the lab
	// cluster. The match ignores case. Load always refuses the lab cluster's own name.
	Forbidden []string
	// MaxImageBytes is the largest an image file may be, and MaxImagesBytes the most all of them may add up to.
	// Zero means DefaultMaxImageBytes and DefaultMaxImagesBytes.
	MaxImageBytes, MaxImagesBytes int
	// MaxDiagramBytes is the largest a diagram (a .drawio.svg file) may be, and MaxDiagramsBytes the most all of
	// them may add up to. Zero means DefaultMaxDiagramBytes and DefaultMaxDiagramsBytes.
	MaxDiagramBytes, MaxDiagramsBytes int
}

// Heading is a second-level heading, for the "On this page" list.
type Heading struct{ ID, Text string }

// Page is one page of the manual.
type Page struct {
	Slug    string
	Title   string
	Section string
	// Headings are the page's second-level headings.
	Headings []Heading
	// Body is the page rendered to HTML. It is safe: Load refuses raw HTML in a source.
	Body template.HTML
	// Text is the page's words without markup, for search.
	Text string
}

// Manual is the loaded, checked manual.
type Manual struct {
	pages   []*Page
	bySlug  map[string]*Page
	version string
	// images are the files of the folder images/, by file name, served at /docs/images/<name>.
	images map[string][]byte
	// diagrams are the .drawio.svg files of the same folder, served at /docs/images/<name>.
	diagrams map[string][]byte
}

// Pages returns the pages in the order of contents.txt.
func (m *Manual) Pages() []*Page { return m.pages }

const (
	contentsFile = "contents.txt"
	// referenceDir holds the pages generated from the registries, with their own contents file. A page there is
	// never edited by hand, so it never shares a file or a manifest with a hand-written page.
	referenceDir          = "reference"
	referenceContentsFile = referenceDir + "/" + contentsFile
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

type entry struct {
	slug, section string
	// file is the source file in the manual's file system.
	file string
}

// readContents reads a contents file: "# Name" starts a section of the table of contents, every other
// non-blank line is the slug of a page, which is the file name without ".md". The pages are in dir.
func readContents(src fs.FS, contents, dir string) ([]entry, error) {
	f, err := src.Open(contents)
	if err != nil {
		return nil, fmt.Errorf("the manual has no %s: %w", contents, err)
	}
	defer func() { _ = f.Close() }()
	var out []entry
	seen := map[string]bool{}
	section := ""
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		switch {
		case line == "":
		case strings.HasPrefix(line, "# "):
			section = strings.TrimSpace(line[2:])
		case !slugPattern.MatchString(line):
			return nil, fmt.Errorf("%s line %d: %q is not a page name; use lower-case words joined by hyphens, without .md", contents, n, line)
		case section == "":
			return nil, fmt.Errorf("%s line %d: page %q comes before any section; start the file with a line like \"# Start here\"", contents, n, line)
		case seen[line]:
			return nil, fmt.Errorf("%s line %d: page %q is listed twice", contents, n, line)
		default:
			seen[line] = true
			out = append(out, entry{slug: line, section: section, file: path.Join(dir, line+".md")})
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// readAllContents reads the hand-written contents file and, when the manual has one, the reference folder's,
// whose pages follow. A page name may be listed once in all.
func readAllContents(src fs.FS) ([]entry, error) {
	entries, err := readContents(src, contentsFile, ".")
	if err != nil {
		return nil, err
	}
	index := false
	listed := map[string]bool{}
	for _, e := range entries {
		index = index || e.slug == "index"
		listed[e.slug] = true
	}
	if !index {
		return nil, fmt.Errorf("%s does not list the page \"index\", which is what /docs/ shows", contentsFile)
	}
	if _, err := fs.Stat(src, referenceContentsFile); err != nil {
		return entries, nil
	}
	ref, err := readContents(src, referenceContentsFile, referenceDir)
	if err != nil {
		return nil, err
	}
	for _, e := range ref {
		if listed[e.slug] {
			return nil, fmt.Errorf("%s lists %q, which %s lists too; a page name belongs to one page", referenceContentsFile, e.slug, contentsFile)
		}
	}
	return append(entries, ref...), nil
}

type parsed struct {
	page *Page
	src  []byte
	doc  ast.Node
	ids  map[string]bool
	// imgs are the images of the manual, which an image of this page must be one of.
	imgs *imageSet
}

// noticesPage is the generated page of third-party notices. Its licence texts hold the e-mail addresses and
// web sites of the modules' authors, so the pattern scan for a real environment's strings skips it; the scan
// for forbidden names does not.
const noticesPage = "notices.md"

// Load reads, checks and renders the manual in src. It returns an error that names the page and the problem.
func Load(src fs.FS, opts Options) (*Manual, error) {
	entries, err := readAllContents(src)
	if err != nil {
		return nil, err
	}
	listed := map[string]bool{}
	for _, e := range entries {
		listed[e.file] = true
	}
	for _, dir := range []struct{ glob, contents string }{{"*.md", contentsFile}, {referenceDir + "/*.md", referenceContentsFile}} {
		files, err := fs.Glob(src, dir.glob)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			if !listed[f] {
				return nil, fmt.Errorf("%s is not listed in %s, so nobody could reach it; list it or delete it", f, dir.contents)
			}
		}
	}
	imgs, err := loadImages(src, opts)
	if err != nil {
		return nil, err
	}
	md := goldmark.New(goldmark.WithExtensions(extension.Table), goldmark.WithParserOptions(parser.WithAutoHeadingID()))
	forbidden := newForbidden(opts.Forbidden)
	all := map[string]*parsed{}
	m := &Manual{bySlug: map[string]*Page{}, version: opts.Version, images: imgs.files, diagrams: imgs.diagrams}
	for _, e := range entries {
		name := e.file
		b, err := fs.ReadFile(src, name)
		if err != nil {
			return nil, fmt.Errorf("%s is listed in a contents file but has no source file: %w", name, err)
		}
		scan := forbidden.find
		if name == noticesPage {
			scan = forbidden.findName
		}
		if leak := scan(string(b)); leak != "" {
			return nil, fmt.Errorf("%s holds %s; a manual page may hold no string from a real environment", name, leak)
		}
		p, err := parse(md, e, name, b)
		if err != nil {
			return nil, err
		}
		p.imgs = imgs
		all[e.slug] = p
		m.pages = append(m.pages, p.page)
		m.bySlug[e.slug] = p.page
	}
	for _, e := range entries {
		p := all[e.slug]
		if err := rewriteLinks(p, e.file, all); err != nil {
			return nil, err
		}
		var buf bytes.Buffer
		if err := md.Renderer().Render(&buf, p.src, p.doc); err != nil {
			return nil, fmt.Errorf("%s: %w", e.file, err)
		}
		p.page.Body = template.HTML(buf.String()) //nolint:gosec // raw HTML was refused in parse; goldmark escapes the rest
	}
	if err := imgs.unused(); err != nil {
		return nil, err
	}
	if err := imgs.unusedDiagram(); err != nil {
		return nil, err
	}
	return m, nil
}

// parse reads one page and checks what can be checked without the other pages.
func parse(md goldmark.Markdown, e entry, name string, b []byte) (*parsed, error) {
	doc := md.Parser().Parse(text.NewReader(b))
	p := &parsed{page: &Page{Slug: e.slug, Section: e.section}, src: b, doc: doc, ids: map[string]bool{}}
	var words []string
	titles := 0
	var problem error
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch v := n.(type) {
		case *ast.HTMLBlock, *ast.RawHTML:
			problem = fmt.Errorf("%s holds raw HTML; write it in Markdown, the manual serves no HTML of its own", name)
			return ast.WalkStop, nil
		case *ast.Heading:
			id, _ := v.AttributeString("id")
			if s, ok := id.([]byte); ok {
				p.ids[string(s)] = true
				if v.Level == 2 {
					p.page.Headings = append(p.page.Headings, Heading{string(s), plain(v, b)})
				}
				if v.Level == 1 {
					titles++
					p.page.Title = plain(v, b)
				}
			}
		case *ast.Text:
			words = append(words, string(v.Segment.Value(b)))
		case *ast.CodeSpan:
			words = append(words, plain(v, b))
		case *ast.FencedCodeBlock, *ast.CodeBlock:
			for i := 0; i < v.Lines().Len(); i++ {
				l := v.Lines().At(i)
				words = append(words, string(l.Value(b)))
			}
		}
		return ast.WalkContinue, nil
	})
	switch {
	case problem != nil:
		return nil, problem
	case titles == 0:
		return nil, fmt.Errorf("%s has no title; start the page with a line like \"# What VirtLens is\"", name)
	case titles > 1:
		return nil, fmt.Errorf("%s has more than one title (a level 1 heading); use level 2 headings for the sections", name)
	}
	p.page.Text = strings.Join(words, " ")
	return p, nil
}

// plain is the text inside a node, without markup.
func plain(n ast.Node, b []byte) string {
	var sb strings.Builder
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		switch v := c.(type) {
		case *ast.Text:
			if entering {
				sb.Write(v.Segment.Value(b))
			}
		case *ast.String:
			if entering {
				sb.Write(v.Value)
			}
		}
		return ast.WalkContinue, nil
	})
	return strings.TrimSpace(sb.String())
}

var pageFile = regexp.MustCompile(`^([a-z0-9]+(?:-[a-z0-9]+)*)\.md$`)

// rewriteLinks checks every link of a page and points it at the address the page is served on.
func rewriteLinks(p *parsed, name string, all map[string]*parsed) error {
	var problem error
	fail := func(f string, a ...any) (ast.WalkStatus, error) {
		problem = fmt.Errorf(name+": "+f, a...)
		return ast.WalkStop, nil
	}
	_ = ast.Walk(p.doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch v := n.(type) {
		case *ast.Image:
			to, err := p.imgs.use(string(v.Destination), plain(v, p.src), p.page.Slug)
			if err != nil {
				return fail("image %q: %v", v.Destination, err)
			}
			v.Destination = []byte(to)
		case *ast.Link:
			if strings.HasPrefix(string(v.Destination), imagesDir+"/") {
				to, err := p.imgs.download(string(v.Destination))
				if err != nil {
					return fail("link %q: %v", v.Destination, err)
				}
				v.Destination = []byte(to)
				return ast.WalkContinue, nil
			}
			to, err := resolve(string(v.Destination), p, all)
			if err != nil {
				return fail("link %q: %v", v.Destination, err)
			}
			v.Destination = []byte(to)
		case *ast.AutoLink:
			if u := string(v.URL(p.src)); !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
				return fail("link %q is not an address of a page of the manual or an https address", u)
			}
		}
		return ast.WalkContinue, nil
	})
	return problem
}

// resolve says where a link goes, or why it cannot.
func resolve(dest string, from *parsed, all map[string]*parsed) (string, error) {
	if strings.HasPrefix(dest, "#") {
		if !from.ids[dest[1:]] {
			return "", fmt.Errorf("this page has no heading that makes the anchor %s", dest)
		}
		return dest, nil
	}
	if u, err := url.Parse(dest); err != nil {
		return "", err
	} else if u.Scheme == "https" || u.Scheme == "http" {
		return dest, nil
	} else if u.Scheme != "" {
		return "", fmt.Errorf("the address starts with %s:, which the manual does not allow; use a page name or an https address", u.Scheme)
	}
	file, frag, _ := strings.Cut(dest, "#")
	if path.IsAbs(file) {
		return "", fmt.Errorf("an absolute path; link to another page by its file name, for example getting-started.md")
	}
	match := pageFile.FindStringSubmatch(file)
	if match == nil {
		return "", fmt.Errorf("it is not the file name of a page (a name like getting-started.md in this folder)")
	}
	target, ok := all[match[1]]
	if !ok {
		return "", fmt.Errorf("%s is not a page in %s", file, contentsFile)
	}
	to := pageURL(match[1])
	if frag != "" {
		if !target.ids[frag] {
			return "", fmt.Errorf("%s has no heading that makes the anchor #%s", file, frag)
		}
		to += "#" + frag
	}
	return to, nil
}
