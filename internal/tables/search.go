package tables

import (
	"net/netip"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// SearchKind says how a column takes part in the global search. A column that
// is not flagged is not searched: the flag on the registry's column is the only
// list of what search reads.
type SearchKind string

// Search kinds. Text matches anywhere in the cell, case-insensitively. Labels
// is text in a cell of "key=value, key=value": each label is matched alone. IP
// matches each address of the cell from its start (or as the same address
// written another way). MAC matches the hex digits whatever separates them.
const (
	SearchNone   SearchKind = ""
	SearchText   SearchKind = "text"
	SearchLabels SearchKind = "labels"
	SearchIP     SearchKind = "ip"
	SearchMAC    SearchKind = "mac"
)

// Search limits.
const (
	// MinSearchLength is the fewest characters a query may have. A query of one
	// character matches most of the estate and says nothing.
	MinSearchLength = 2
	MaxSearchLength = 128
	// SearchPerTable and SearchTotal bound the hits sent back.
	SearchPerTable = 5
	SearchTotal    = 40
	// minMACDigits is the fewest hex digits a query needs to be read as a MAC address.
	// With no separator it needs six (macPlain), because a word such as "cafe" is far
	// more likely to be a name than part of an address.
	minMACDigits = 4
)

// SearchHit is one place a query matched. Rows counts the rows of the table
// that share this hit, so a node name that 12 VMs run on is one hit of 12 rows.
// Href is the table filtered to those rows. VM, when set, is the "namespace/name"
// of the one VM the hit is about, for a link to its page.
type SearchHit struct {
	Column, Label, Value string
	Rows                 int
	Href, VM             string
}

// SearchGroup is the hits in one table. Total counts all of them before the
// per-table limit cuts the list.
type SearchGroup struct {
	Table, Title string
	Total        int
	Hits         []SearchHit
}

// SearchResult is the hits in every table, best matches first. Total counts
// every distinct hit found; Truncated says some were not sent.
type SearchResult struct {
	Groups    []SearchGroup
	Total     int
	Truncated bool
}

var (
	ipLike   = regexp.MustCompile(`^[0-9a-f.:]+$`)
	macColon = regexp.MustCompile(`^[0-9a-f]{2}([:-][0-9a-f]{1,2})*[:-]?$`)
	macPlain = regexp.MustCompile(`^[0-9a-f]{6,12}$`)
	macDots  = regexp.MustCompile(`^([0-9a-f]{4}\.){1,2}[0-9a-f]{1,4}$`)
	macSep   = strings.NewReplacer(":", "", "-", "", ".", "")
)

// matcher is a query read once for each way a column may take it.
type matcher struct {
	q      string // lower case
	addr   netip.Addr
	isAddr bool
	ipLike bool
	mac    string // the query's hex digits, "" if it is not read as a MAC address
}

func newMatcher(query string) matcher {
	q := strings.ToLower(strings.TrimSpace(query))
	m := matcher{q: q, ipLike: ipLike.MatchString(q)}
	if a, err := netip.ParseAddr(q); err == nil {
		m.addr, m.isAddr = a.Unmap(), true
	}
	if macColon.MatchString(q) || macPlain.MatchString(q) || macDots.MatchString(q) {
		if hex := macSep.Replace(q); len(hex) >= minMACDigits {
			m.mac = hex
		}
	}
	return m
}

// rank says how well one value matches: 0 exact, 1 from its start, 2 inside it,
// and -1 for no match.
func rank(value, q string) int {
	v := strings.ToLower(value)
	switch {
	case v == q:
		return 0
	case strings.HasPrefix(v, q):
		return 1
	case strings.Contains(v, q):
		return 2
	}
	return -1
}

func (m matcher) ip(value string) int {
	if !m.ipLike {
		return -1
	}
	if m.isAddr {
		if a, err := netip.ParseAddr(value); err == nil && a.Unmap() == m.addr {
			return 0
		}
	}
	if r := rank(value, m.q); r >= 0 && r <= 1 {
		return r
	}
	if a, err := netip.ParseAddr(value); err == nil && a.Is6() && strings.HasPrefix(a.StringExpanded(), m.q) {
		return 1
	}
	return -1
}

func (m matcher) macAddress(value string) int {
	if m.mac == "" {
		return -1
	}
	return rank(macSep.Replace(strings.ToLower(value)), m.mac)
}

// elements are the parts of a cell that are matched on their own.
func elements(kind SearchKind, cell string) []string {
	if kind == SearchText || kind == SearchMAC {
		return []string{cell}
	}
	return strings.Split(cell, ", ")
}

func (m matcher) match(kind SearchKind, value string) int {
	switch kind {
	case SearchText, SearchLabels:
		return rank(value, m.q)
	case SearchIP:
		return m.ip(value)
	case SearchMAC:
		return m.macAddress(value)
	}
	return -1
}

// escapeFilterValue is the rule of splitFilterValue: \, is a comma and \\ a backslash.
func escapeFilterValue(v string) string {
	return strings.NewReplacer(`\`, `\\`, ",", `\,`).Replace(v)
}

// queryValue percent-encodes a value for a table address and keeps the
// characters the address uses readable, as the web client does.
func queryValue(v string) string {
	e := strings.ReplaceAll(url.QueryEscape(v), "+", "%20")
	return strings.NewReplacer("%3A", ":", "%2C", ",", "%3D", "=", "%2F", "/").Replace(e)
}

func filterParam(column, op, value string) string {
	return "filter=" + queryValue(column+":"+op+":"+escapeFilterValue(value))
}

// hrefFor is the table filtered to the rows that share this hit.
func hrefFor(t Table, col Column, row Row, element, whole string) string {
	base := "/" + t.ID + "?"
	// On a column that holds a list, eq keeps the rows that hold this one element,
	// which is the rows the hit counted.
	if col.Filter != FilterText && (element != whole || col.Filter == FilterNone || col.Filter == FilterRange) {
		return base + "q=" + queryValue(element)
	}
	params := []string{filterParam(col.Key, "eq", element)}
	// A name is not unique across namespaces; the row's namespace makes the link select it.
	if col.Search == SearchText && col.Filter == FilterText {
		if nc, ok := t.Column("namespace"); ok && nc.Filter != FilterNone && col.Key != "namespace" {
			if ns, ok := row.Cells["namespace"].(string); ok && ns != "" {
				params = append(params, filterParam("namespace", "eq", ns))
			}
		}
	}
	return base + strings.Join(params, "&")
}

type hitKey struct{ column, href string }

// dominates is true when hit a, for the same text as b in another column, opens
// more rows than b, or as many in an earlier column.
func dominates(a, b *SearchHit, order map[string]int) bool {
	if a.Rows != b.Rows {
		return a.Rows > b.Rows
	}
	return order[a.Column] < order[b.Column]
}

// searchTable finds the query in one table: its hits, best first.
func searchTable(t Table, s *snapshot.Snapshot, m matcher) (hits []SearchHit, best int) {
	var cols []Column
	for _, c := range t.Columns {
		if c.Search != SearchNone {
			cols = append(cols, c)
		}
	}
	if len(cols) == 0 {
		return nil, 0
	}
	found := map[hitKey]*SearchHit{}
	ranks := map[hitKey]int{}
	order := map[string]int{}
	for i, c := range cols {
		order[c.Key] = i
	}
	for _, row := range t.Rows(s) {
		for _, c := range cols {
			cell, ok := row.Cells[c.Key].(string)
			if !ok || cell == "" {
				continue
			}
			for _, el := range elements(c.Search, cell) {
				r := m.match(c.Search, el)
				if r < 0 {
					continue
				}
				href := hrefFor(t, c, row, el, cell)
				k := hitKey{c.Key, href}
				h := found[k]
				if h == nil {
					h = &SearchHit{Column: c.Key, Label: c.Label, Value: el, Href: href}
					found[k] = h
					ranks[k] = r
				}
				h.Rows++
				ranks[k] = min(ranks[k], r)
				if t.ID == "vms" && c.Filter != FilterEnum && c.Search != SearchLabels {
					h.VM = row.ID
				}
			}
		}
	}
	// A VM's name and its host name, or its primary address and all its addresses, are
	// often the same text. Each hit counts exactly the rows its link opens, so the same
	// text found in two columns is shown once: as the hit that opens the most rows, and
	// as the earlier column when they open as many.
	for k, h := range found {
		for o, g := range found {
			if o.column != k.column && g.Value == h.Value && dominates(g, h, order) {
				delete(found, k)
				break
			}
		}
	}
	keys := make([]hitKey, 0, len(found))
	for k, h := range found {
		if h.Rows != 1 {
			h.VM = ""
		}
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if ranks[a] != ranks[b] {
			return ranks[a] < ranks[b]
		}
		if found[a].Value != found[b].Value {
			return found[a].Value < found[b].Value
		}
		return a.href < b.href
	})
	hits = make([]SearchHit, len(keys))
	for i, k := range keys {
		hits[i] = *found[k]
	}
	if len(keys) > 0 {
		best = ranks[keys[0]]
	}
	return hits, best
}

// Search finds the query in the searchable columns of every table the snapshot
// can supply. It reads only the snapshot it is given, so a user's results come
// from what that user may read.
func Search(s *snapshot.Snapshot, query string) SearchResult {
	m := newMatcher(query)
	type found struct {
		g    SearchGroup
		best int
	}
	var groups []found
	var res SearchResult
	for _, t := range registry {
		if st := t.State(s); st.Kind == StateNotInstalled || st.Kind == StateRefused {
			continue
		}
		hits, best := searchTable(t, s, m)
		if len(hits) == 0 {
			continue
		}
		res.Total += len(hits)
		g := SearchGroup{Table: t.ID, Title: t.Title, Total: len(hits), Hits: hits}
		if len(g.Hits) > SearchPerTable {
			g.Hits = g.Hits[:SearchPerTable]
			res.Truncated = true
		}
		groups = append(groups, found{g, best})
	}
	sort.SliceStable(groups, func(i, j int) bool { return groups[i].best < groups[j].best })
	left := SearchTotal
	for _, f := range groups {
		if left == 0 {
			res.Truncated = true
			continue
		}
		if len(f.g.Hits) > left {
			f.g.Hits = f.g.Hits[:left]
			res.Truncated = true
		}
		left -= len(f.g.Hits)
		res.Groups = append(res.Groups, f.g)
	}
	return res
}
