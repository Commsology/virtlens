package manualgen

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// escapes are the characters that would turn registry text into Markdown, or into raw HTML, which the manual
// refuses. A registry sentence is plain text; only text between a pair of backticks is kept as code.
const escapes = "\\*_[]<>|#!~&"

func escapeText(s string) string {
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune(escapes, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// text makes registry text safe to put in a paragraph or a list item. Text between backticks is a code span when
// the backticks pair up; otherwise every backtick is plain text. A line break becomes a space.
func text(s string) string { return render(s, false) }

// cell is text for a table cell, where a pipe inside a code span has to be written as \| as well.
func cell(s string) string { return render(s, true) }

func render(s string, inCell bool) string {
	s = strings.Join(strings.Fields(s), " ")
	parts := strings.Split(s, "`")
	if len(parts)%2 == 0 { // an odd number of backticks: none opens a span
		return strings.ReplaceAll(escapeText(s), "`", "\\`")
	}
	var b strings.Builder
	for i, p := range parts {
		if i%2 == 1 {
			b.WriteString(codeIn(p, inCell))
			continue
		}
		b.WriteString(plain(p, inCell))
	}
	return b.String()
}

// pathLike matches a field path, a metric name or a label key inside plain text: letters and digits joined by
// dots or underscores, optionally followed by a slash and more of the same (spec.template.spec.volumes,
// kubevirt_vmi_phase_count, node.kubernetes.io/instance-type). A word, a number or e.g. does not match.
var pathLike = regexp.MustCompile(`[A-Za-z][A-Za-z0-9-]*(?:[._][A-Za-z0-9-]+)+(?:/[A-Za-z0-9._-]+)*`)

// plain escapes plain text, and writes each field path or metric name in it as code.
func plain(s string, inCell bool) string {
	var b strings.Builder
	last := 0
	for _, m := range pathLike.FindAllStringIndex(s, -1) {
		tok := s[m[0]:m[1]]
		if len(tok) < 5 || (m[0] >= 2 && s[m[0]-2:m[0]] == "//") || strings.HasSuffix(tok, ".") {
			continue
		}
		b.WriteString(escapeText(s[last:m[0]]))
		b.WriteString(codeIn(tok, inCell))
		last = m[1]
	}
	b.WriteString(escapeText(s[last:]))
	return b.String()
}

// code writes s as a code span for a paragraph or a list item; cellCode is for a table cell, where a pipe is
// written as \|, which the table parser reads back as a pipe inside a code span.
func code(s string) string { return codeIn(s, false) }

func cellCode(s string) string { return codeIn(s, true) }

func codeIn(s string, inCell bool) string {
	if inCell {
		s = strings.ReplaceAll(s, "|", "\\|")
	}
	if strings.Contains(s, "`") {
		return "`` " + s + " ``"
	}
	return "`" + s + "`"
}

// sentence makes sure registry text ends in a full stop, for text that is put in a list after a label.
func sentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || strings.HasSuffix(s, ".") || strings.HasSuffix(s, "?") || strings.HasSuffix(s, "!") || strings.HasSuffix(s, ":") {
		return s
	}
	return s + "."
}

func bullet(label, body string) string { return fmt.Sprintf("- **%s** %s\n", label, body) }

func link(label, slug string) string { return fmt.Sprintf("[%s](%s.md)", escapeText(label), slug) }

func linkAt(label, slug, anchor string) string {
	return fmt.Sprintf("[%s](%s.md#%s)", escapeText(label), slug, anchor)
}

// lowerFirst makes the first word of a name begin with a small letter when it is an ordinary word, so a title reads
// "Read the virtual machines table"; a word with another capital in it (DataVolumes, MTV, CD-ROMs) is kept.
func lowerFirst(s string) string {
	word, _, _ := strings.Cut(s, " ")
	for _, r := range word[1:] {
		if unicode.IsUpper(r) {
			return s
		}
	}
	r := []rune(s)
	r[0] = unicode.ToLower(r[0])
	return string(r)
}
