package manual

import (
	"embed"
	"html/template"
	"net/http"
	"strings"
	"unicode/utf8"
)

// The stylesheet is built from web/src/manual.scss with Carbon's tokens (npm run build:manual-css in web/).
// A test in web compares this file with a fresh build, so it cannot go out of date.
//
//go:embed assets/manual.css
var stylesheet []byte

// The fonts the stylesheet names: the Latin subsets of IBM Plex Sans (regular, semibold) and IBM Plex Mono, the
// fonts of the web interface, so the manual reads the same offline. Only these names are served.
//
//go:embed assets/fonts/*.woff2
var fonts embed.FS

const (
	maxQueryBytes = 200
	maxQueryWords = 8
	maxResults    = 25
)

var shell = template.Must(template.New("shell").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} - VirtLens manual</title>
<link rel="stylesheet" href="manual.css">
</head>
<body>
<a class="skip" href="#main">Skip to the page</a>
<header class="bar">
<a class="bar-name" href="./">VirtLens manual</a>
<form class="search" role="search" action="search" method="get">
<label for="q">Search the manual</label>
<input id="q" name="q" type="search" value="{{.Query}}" maxlength="200" autocomplete="off">
<button type="submit">Search</button>
</form>
<a class="bar-app" href="/">Open VirtLens</a>
</header>
<div class="layout">
<nav class="contents" aria-label="Contents">
{{range .Sections}}<h2>{{.Name}}</h2>
<ul>{{range .Pages}}<li><a href="{{.URL}}"{{if .Current}} aria-current="page"{{end}}>{{.Title}}</a></li>{{end}}</ul>
{{end}}</nav>
<main id="main">
{{if .Headings}}<nav class="onpage" aria-label="On this page"><h2>On this page</h2><ul>{{range .Headings}}<li><a href="#{{.ID}}">{{.Text}}</a></li>{{end}}</ul></nav>{{end}}
<article>
{{.Body}}
</article>
</main>
</div>
<footer>VirtLens {{.Version}}. This manual is part of the program and works without a network.</footer>
</body>
</html>
`))

type navPage struct {
	URL, Title string
	Current    bool
}

type navSection struct {
	Name  string
	Pages []navPage
}

type view struct {
	Title, Query, Version string
	Sections              []navSection
	Headings              []Heading
	Body                  template.HTML
}

// pageURL is the address of a page relative to the manual's own folder: every page is served inside it, so an
// address like this works under any prefix a proxy puts before /docs (the console plugin's does).
func pageURL(slug string) string {
	if slug == "index" {
		return "./"
	}
	return slug
}

func (m *Manual) nav(current string) []navSection {
	var out []navSection
	for _, p := range m.pages {
		if len(out) == 0 || out[len(out)-1].Name != p.Section {
			out = append(out, navSection{Name: p.Section})
		}
		s := &out[len(out)-1]
		s.Pages = append(s.Pages, navPage{URL: pageURL(p.Slug), Title: p.Title, Current: p.Slug == current})
	}
	return out
}

func (m *Manual) render(w http.ResponseWriter, status int, v view) {
	v.Version = m.version
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(status)
	_ = shell.Execute(w, v)
}

// Handler serves the manual under /docs. It reads nothing but the pages loaded in memory: no cluster, no
// session, no network. Mount it at both "/docs" and "/docs/".
func (m *Manual) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/docs")
		switch rest {
		case "":
			http.Redirect(w, r, "/docs/", http.StatusMovedPermanently)
		case "/manual.css":
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			_, _ = w.Write(stylesheet)
		case "/search":
			m.search(w, r.URL.Query().Get("q"))
		case "/":
			m.page(w, m.bySlug["index"])
		default:
			if name, ok := strings.CutPrefix(rest, "/fonts/"); ok {
				m.font(w, name)
				return
			}
			if name, ok := strings.CutPrefix(rest, "/images/"); ok {
				m.image(w, name)
				return
			}
			if p, ok := m.bySlug[strings.TrimPrefix(rest, "/")]; ok && p.Slug != "index" {
				m.page(w, p)
				return
			}
			m.notFound(w)
		}
	})
}

// font serves one embedded font file. embed.FS refuses any name with a dot segment or a slash, so no path can
// reach another file.
func (m *Manual) font(w http.ResponseWriter, name string) {
	b, err := fonts.ReadFile("assets/fonts/" + name)
	if err != nil || strings.Contains(name, "/") {
		m.notFound(w)
		return
	}
	w.Header().Set("Content-Type", "font/woff2")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(b)
}

// image serves one embedded screenshot. Only a name Load accepted is found, so no path can reach another file.
func (m *Manual) image(w http.ResponseWriter, name string) {
	if b, ok := m.diagrams[name]; ok {
		m.diagram(w, b)
		return
	}
	b, ok := m.images[name]
	if !ok {
		m.notFound(w)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(b)
}

// diagram serves one embedded draw.io SVG. The page shows it in an <img>, where no script runs. The headers
// protect the file when someone opens its address on its own: the policy forbids script and every request
// (the pictures inside the file are data addresses) and puts the file in a sandbox, and the disposition makes the
// browser download it, which is what the download link is for. An <img> ignores the disposition.
func (m *Manual) diagram(w http.ResponseWriter, b []byte) {
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; script-src 'none'; style-src 'unsafe-inline'; img-src data:")
	w.Header().Set("Content-Disposition", "attachment")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(b)
}

func (m *Manual) page(w http.ResponseWriter, p *Page) {
	m.render(w, http.StatusOK, view{Title: p.Title, Sections: m.nav(p.Slug), Headings: p.Headings, Body: p.Body})
}

func (m *Manual) notFound(w http.ResponseWriter) {
	m.render(w, http.StatusNotFound, view{Title: "Page not found", Sections: m.nav(""),
		Body: `<h1>Page not found</h1><p>The manual has no page at this address. Choose a page from the contents, or search the manual.</p>`})
}

func (m *Manual) search(w http.ResponseWriter, q string) {
	v := view{Title: "Search", Query: q, Sections: m.nav("")}
	words := strings.Fields(strings.ToLower(q))
	var body strings.Builder
	body.WriteString("<h1>Search</h1>")
	switch {
	case len(q) > maxQueryBytes || len(words) > maxQueryWords:
		body.WriteString("<p>That search is too long. Use up to eight short words.</p>")
	case len(words) == 0:
		body.WriteString("<p>Type a word or two in the search box. Every word you type must be on the page.</p>")
	default:
		n := 0
		var list strings.Builder
		for _, p := range m.pages {
			low := strings.ToLower(p.Title + " " + p.Text)
			if !containsAll(low, words) {
				continue
			}
			if n++; n > maxResults {
				break
			}
			list.WriteString(`<li><a href="` + template.HTMLEscapeString(pageURL(p.Slug)) + `">` + template.HTMLEscapeString(p.Title) + `</a>` +
				`<p>` + template.HTMLEscapeString(snippet(p.Text, words[0])) + `</p></li>`)
		}
		if n == 0 {
			body.WriteString("<p>No page has all of these words: " + template.HTMLEscapeString(strings.Join(words, ", ")) + ". Try fewer words.</p>")
		} else {
			body.WriteString("<ul class=\"results\">" + list.String() + "</ul>")
		}
	}
	v.Body = template.HTML(body.String()) //nolint:gosec // every typed or page value above is escaped
	m.render(w, http.StatusOK, v)
}

func containsAll(s string, words []string) bool {
	for _, w := range words {
		if !strings.Contains(s, w) {
			return false
		}
	}
	return true
}

// snippet is about 160 characters of text around the first place the word appears.
func snippet(text, word string) string {
	text = strings.Join(strings.Fields(text), " ")
	i := strings.Index(strings.ToLower(text), word)
	if i < 0 {
		i = 0
	}
	i = min(i, len(text))
	start, end := max(i-60, 0), min(i+100, len(text))
	for start > 0 && !utf8.RuneStart(text[start]) {
		start--
	}
	for end < len(text) && !utf8.RuneStart(text[end]) {
		end++
	}
	s := text[start:end]
	if start > 0 {
		s = "..." + s
	}
	if end < len(text) {
		s += "..."
	}
	return s
}
