package tables

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Limits on what a search box, a shared address or an imported view may carry.
const (
	maxSearchLen      = 512
	maxSearchTerms    = 20
	maxFilters        = 20
	maxFilterValueLen = 256
	maxHints          = 5
)

// keyAliases are short names people type for a column key.
var keyAliases = map[string]string{"ns": "namespace"}

// search is what the search box's text means: free-text terms every row must
// contain somewhere, terms no row may contain, filters made from key:value
// tokens, and a hint for each part that could not be used.
type search struct {
	terms, notTerms []string
	filters         []Filter
	hints           []string
}

type word struct {
	neg bool
	raw string // as typed, quotes and escapes kept, without the leading minus
}

// splitWords cuts the text at spaces outside double quotes. A minus in front of
// a word that has more after it negates it. open is true when a quote was never closed.
func splitWords(s string) (words []word, open bool) {
	space := func(i int) bool {
		r, _ := utf8.DecodeRuneInString(s[i:])
		return unicode.IsSpace(r)
	}
	for i := 0; i < len(s); {
		if space(i) {
			_, n := utf8.DecodeRuneInString(s[i:])
			i += n
			continue
		}
		w := word{}
		if s[i] == '-' && i+1 < len(s) && !space(i+1) {
			w.neg = true
			i++
		}
		start, inQuote := i, false
		for i < len(s) && (inQuote || !space(i)) {
			switch {
			case s[i] == '"':
				inQuote = !inQuote
			case s[i] == '\\' && inQuote && i+1 < len(s):
				i++
			}
			_, n := utf8.DecodeRuneInString(s[i:])
			i += n
		}
		w.raw = s[start:i]
		// A quote with nothing after it is a character of text, not the start of a phrase.
		open = open || inQuote && w.raw != `"`
		words = append(words, w)
	}
	return words, open
}

func isKey(s string) bool {
	for i, r := range s {
		letter := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
		later := r >= '0' && r <= '9' || r == '_' || r == '-'
		if !letter && (i == 0 || !later) {
			return false
		}
	}
	return s != ""
}

// asToken reads a word as key:value. A word with any other number of colons
// outside quotes is an address, a time or a URL, not a token.
func asToken(raw string) (key, value string, ok bool) {
	colon, inQuote := -1, false
	for i := 0; i < len(raw); i++ {
		switch {
		case raw[i] == '"':
			inQuote = !inQuote
		case raw[i] == '\\' && inQuote:
			i++
		case raw[i] == ':' && !inQuote:
			if colon >= 0 {
				return "", "", false
			}
			colon = i
		}
	}
	if colon < 0 {
		return "", "", false
	}
	key, value = raw[:colon], raw[colon+1:]
	if !isKey(key) || value == "" || strings.HasPrefix(value, "//") {
		return "", "", false
	}
	return key, value, true
}

// plain is the text of a word with its quotes taken off, and whether it had any.
func plain(raw string) (text string, quoted bool) {
	if raw == `"` {
		return raw, false
	}
	var b strings.Builder
	inQuote := false
	for i := 0; i < len(raw); i++ {
		switch {
		case raw[i] == '"':
			inQuote, quoted = !inQuote, true
		case raw[i] == '\\' && inQuote && i+1 < len(raw) && (raw[i+1] == '"' || raw[i+1] == '\\'):
			i++
			b.WriteByte(raw[i])
		default:
			b.WriteByte(raw[i])
		}
	}
	return b.String(), quoted
}

// filterValue turns a token's value into the escaped form splitFilterValue
// reads: inside quotes nothing splits, so a comma and a backslash are escaped.
func filterValue(raw string) string {
	var b strings.Builder
	inQuote := false
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch {
		case c == '"':
			inQuote = !inQuote
		case !inQuote:
			b.WriteByte(c)
		case c == '\\' && i+1 < len(raw) && raw[i+1] == '"':
			i++
			b.WriteByte('"')
		case c == '\\' || c == ',':
			b.WriteByte('\\')
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

func (t Table) searchKeys() string {
	var keys []string
	for _, c := range t.Columns {
		if c.Filter != FilterNone {
			keys = append(keys, c.Key)
		}
	}
	return strings.Join(keys, ", ")
}

func (t Table) columnFold(key string) (Column, bool) {
	if full, ok := keyAliases[strings.ToLower(key)]; ok {
		key = full
	}
	for _, c := range t.Columns {
		if strings.EqualFold(c.Key, key) {
			return c, true
		}
	}
	return Column{}, false
}

// parseSearch reads the search box's text against a table's columns. Only a
// text that is too long or has too many parts is an error; anything else that
// cannot be used becomes a hint and is left out or searched as plain text.
func parseSearch(t Table, text string) (search, error) {
	var s search
	if len(text) > maxSearchLen {
		return s, queryErrorf("q is longer than %d characters", maxSearchLen)
	}
	words, open := splitWords(text)
	if open {
		s.hints = append(s.hints, "A closing quote is missing, so everything after the opening quote was read as one quoted value.")
	}
	var plainWords []string
	parts := 0
	addText := func(w word, txt string) {
		if txt == "" {
			s.hints = append(s.hints, "An empty quoted phrase was ignored.")
			return
		}
		parts++
		if w.neg {
			s.notTerms = append(s.notTerms, strings.ToLower(txt))
		} else {
			s.terms = append(s.terms, strings.ToLower(txt))
		}
	}
	for _, w := range words {
		key, value, ok := asToken(w.raw)
		if !ok {
			txt, quoted := plain(w.raw)
			if quoted || w.neg {
				addText(w, txt)
			} else {
				plainWords = append(plainWords, txt)
			}
			continue
		}
		f, hint, found := t.token(key, value)
		switch {
		case !found:
			s.hints = append(s.hints, hint)
			txt, _ := plain(w.raw)
			addText(w, txt)
		case hint != "":
			parts++
			s.hints = append(s.hints, hint)
		default:
			parts++
			f.Not = w.neg
			s.filters = append(s.filters, f)
		}
	}
	if parts > maxSearchTerms {
		return s, queryErrorf("q has more than %d parts; use fewer tokens and quoted phrases", maxSearchTerms)
	}
	if len(plainWords) > 0 {
		s.terms = append([]string{strings.ToLower(strings.Join(plainWords, " "))}, s.terms...)
	}
	s.hints = dedupe(s.hints, maxHints)
	return s, nil
}

// token makes a filter from key:value. When it cannot, the hint says why; found
// is false when the key names no column, so the word is searched as text.
func (t Table) token(key, value string) (f Filter, hint string, found bool) {
	col, ok := t.columnFold(key)
	if !ok {
		return f, fmt.Sprintf("Unknown search key %q; it was searched as plain text. Keys are %s (ns for namespace).", key, t.searchKeys()), false
	}
	left := fmt.Sprintf("%s:%s", key, strings.ReplaceAll(value, `"`, ""))
	if col.Filter == FilterNone {
		return f, fmt.Sprintf("%q cannot be used as a search key, so %s was left out.", key, left), true
	}
	raw := filterValue(value)
	f = Filter{Column: col.Key, Fold: true}
	switch col.Filter {
	case FilterEnum:
		f.Op = "in"
	case FilterText:
		f.Op = "contains"
	case FilterRange:
		f.Op = "eq"
		switch {
		case strings.HasPrefix(raw, ">="):
			f.Op, raw = "gte", raw[2:]
		case strings.HasPrefix(raw, "<="):
			f.Op, raw = "lte", raw[2:]
		}
	}
	values, err := splitFilterValue(raw, col.Filter != FilterRange)
	if err != nil {
		return f, fmt.Sprintf("%s has an unknown escape (use \\, for a comma and \\\\ for a backslash), so it was left out.", left), true
	}
	for _, v := range values {
		if v == "" {
			return f, fmt.Sprintf("%s has an empty value, so it was left out.", left), true
		}
	}
	if col.Filter == FilterRange {
		if _, ok := rangeValue(col, values[0]); !ok {
			return f, fmt.Sprintf("%q is not a number for %s (use a number, >=number or <=number), so %s was left out.", values[0], col.Key, left), true
		}
	}
	f.Values = values
	return f, "", true
}

func dedupe(in []string, limit int) []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range in {
		if !seen[s] && len(out) < limit {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
