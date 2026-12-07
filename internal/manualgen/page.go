package manualgen

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// The writing rules for a page: a title of 45 to 60 characters, a short description of about 140 to 155 (the check
// accepts 120 to 160), and no section of more than 800 words. A generated page keeps to them here, at the source,
// and a test in cmd/virtlens holds every page to them.
const (
	titleMin, titleMax = 45, 60
	descMin, descMax   = 120, 160
	// descWant is where the description is built to end: it adds sentences while it is shorter than this and the
	// next one still fits under descMax.
	descWant        = 135
	maxSectionWords = 800
	// chunkWords is how many words one part of a long list or table may hold, which leaves room for its heading
	// and lead text under maxSectionWords.
	chunkWords = 600
)

// fitTitle returns the first title of the right length, or an error naming what was tried.
func fitTitle(candidates ...string) (string, error) {
	for _, c := range candidates {
		if n := utf8.RuneCountInString(c); n >= titleMin && n <= titleMax {
			return c, nil
		}
	}
	return "", fmt.Errorf("none of the titles %q is %d to %d characters", candidates, titleMin, titleMax)
}

// describe joins sentences into a short description: the first one, then more while the text is short and the
// next sentence fits. It fails when the result is outside the allowed length, so a page is never written with a
// description that does not meet the rule.
func describe(sentences ...string) (string, error) {
	var out []string
	n := 0
	for i, s := range sentences {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		add := utf8.RuneCountInString(s)
		if len(out) > 0 {
			add++
		}
		if i > 0 && len(out) > 0 && (n >= descWant || n+add > descMax) {
			continue
		}
		out = append(out, s)
		n += add
	}
	d := strings.Join(out, " ")
	if n < descMin || n > descMax {
		return "", fmt.Errorf("the short description %q is %d characters, not %d to %d", d, n, descMin, descMax)
	}
	return d, nil
}

// sentences splits registry text into its sentences, keeping each one's full stop.
var sentenceEnd = regexp.MustCompile(`([.!?])\s+`)

func sentences(s string) []string {
	s = strings.Join(strings.Fields(s), " ")
	var out []string
	for {
		loc := sentenceEnd.FindStringSubmatchIndex(s)
		if loc == nil {
			break
		}
		out = append(out, s[:loc[3]])
		s = s[loc[1]:]
	}
	if s != "" {
		out = append(out, s)
	}
	return out
}

// term is one entry of a page's "Terms used in this page" section.
type term struct{ name, meaning string }

// termsSection writes the section that defines the terms a page introduces, one bullet for each.
func termsSection(terms []term) string {
	var b strings.Builder
	b.WriteString("## Terms used in this page\n\n")
	for _, t := range terms {
		fmt.Fprintf(&b, "- **%s**: %s\n", t.name, t.meaning)
	}
	b.WriteString("\n")
	return b.String()
}

// nextSteps writes the closing section of a page: one bullet for each link, which is a Markdown link already.
func nextSteps(links ...string) string {
	var b strings.Builder
	b.WriteString("\n## Next steps\n\n")
	for _, l := range links {
		fmt.Fprintf(&b, "- %s\n", l)
	}
	return b.String()
}

// open writes the top of a generated page: the title, the short description straight after it, the diagram of the
// page's group, the line that says the page is generated, the terms the page introduces, and the group's own intro
// text if there is one.
func (g *gen) open(title, desc, group, intro string, terms []term) (string, error) {
	d, ok := g.in.Diagrams[group]
	if !ok {
		return "", fmt.Errorf("the group %q has no diagram", group)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n%s\n\n%s\n%s\n\n", escapeText(title), desc, d.Block("images/"+d.Slug+".drawio.svg"), Marker)
	b.WriteString(termsSection(terms))
	if strings.TrimSpace(intro) != "" {
		b.WriteString(strings.TrimSpace(intro))
		b.WriteString("\n\n")
	}
	return b.String(), nil
}

// row is one line of a long table: its label for a heading, and the line itself.
type row struct{ label, line string }

// writeRows writes a table under heading, in as many H2 sections as it takes to keep each under chunkWords. When
// it takes more than one, each heading names the first and last row, so a reader can tell where to look.
func writeRows(b *strings.Builder, heading, lead, header string, rows []row) {
	var chunks [][]row
	words := 0
	for _, r := range rows {
		w := len(strings.Fields(r.line))
		if len(chunks) == 0 || words+w > chunkWords {
			chunks = append(chunks, nil)
			words = 0
		}
		chunks[len(chunks)-1] = append(chunks[len(chunks)-1], r)
		words += w
	}
	for i, c := range chunks {
		h := heading
		if len(chunks) > 1 {
			h = fmt.Sprintf("%s: %s to %s", heading, escapeText(c[0].label), escapeText(c[len(c)-1].label))
		}
		fmt.Fprintf(b, "## %s\n\n", h)
		if i == 0 && lead != "" {
			fmt.Fprintf(b, "%s\n\n", lead)
		}
		b.WriteString(header)
		for _, r := range c {
			b.WriteString(r.line)
		}
		b.WriteString("\n")
	}
}

// splitLong splits an H2 section of more than maxSectionWords words at its H3 headings, into parts titled "(part 1
// of 3)". It fails for a section it cannot split, or for text before the first H2 that is itself too long.
func splitLong(name, body string) (string, error) {
	lines := strings.Split(body, "\n")
	var starts []int
	fence := false
	for i, l := range lines {
		if strings.HasPrefix(l, "```") {
			fence = !fence
		}
		if !fence && strings.HasPrefix(l, "## ") {
			starts = append(starts, i)
		}
	}
	words := func(ls []string) int {
		n := 0
		for _, l := range ls {
			if !strings.HasPrefix(l, "#") {
				n += len(strings.Fields(l))
			}
		}
		return n
	}
	first := len(lines)
	if len(starts) > 0 {
		first = starts[0]
	}
	if n := words(lines[:first]); n > maxSectionWords {
		return "", fmt.Errorf("%s: the text before its first section is %d words; the limit is %d", name, n, maxSectionWords)
	}
	var out []string
	out = append(out, lines[:first]...)
	for i, s := range starts {
		end := len(lines)
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		sec := lines[s:end]
		if words(sec) <= maxSectionWords {
			out = append(out, sec...)
			continue
		}
		parts, err := splitSection(name, sec, words)
		if err != nil {
			return "", err
		}
		out = append(out, parts...)
	}
	return strings.Join(out, "\n"), nil
}

func splitSection(name string, sec []string, words func([]string) int) ([]string, error) {
	title := strings.TrimPrefix(sec[0], "## ")
	var h3 []int
	for i, l := range sec {
		if strings.HasPrefix(l, "### ") {
			h3 = append(h3, i)
		}
	}
	if len(h3) == 0 {
		return nil, fmt.Errorf("%s: the section %q is %d words and has no sub-headings to split it at", name, title, words(sec))
	}
	blocks := [][]string{sec[1:h3[0]]}
	for i, s := range h3 {
		end := len(sec)
		if i+1 < len(h3) {
			end = h3[i+1]
		}
		blocks = append(blocks, sec[s:end])
	}
	var parts [][]string
	var cur []string
	for i, b := range blocks {
		if i > 0 && len(cur) > 0 && words(cur)+words(b) > chunkWords {
			parts = append(parts, cur)
			cur = nil
		}
		cur = append(cur, b...)
	}
	parts = append(parts, cur)
	var out []string
	for i, p := range parts {
		if words(p) > maxSectionWords {
			return nil, fmt.Errorf("%s: one part of the section %q is %d words and cannot be split further", name, title, words(p))
		}
		out = append(out, fmt.Sprintf("## %s (part %d of %d)", title, i+1, len(parts)), "")
		out = append(out, strings.TrimLeft(strings.Join(p, "\n"), "\n"), "")
	}
	return out, nil
}
