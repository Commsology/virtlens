package tables

import (
	"fmt"
	"maps"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

const (
	defaultPageSize = 25
	maxPageSize     = 500
	// A request is examined only so far: this many filters and columns are read,
	// and a check reports this many problems, however many more there are.
	examineFilters = 50
	examineColumns = 100
	maxProblems    = 50
	// MaxQueryString is the longest raw query string the table and view routes read.
	MaxQueryString = 8 << 10
)

// QueryError is a request the caller got wrong. The API answers it with 400.
type QueryError struct{ Msg string }

func (e *QueryError) Error() string { return e.Msg }

func queryErrorf(format string, a ...any) error { return &QueryError{Msg: fmt.Sprintf(format, a...)} }

// Filter keeps rows whose column satisfies Op against Values (any of them, for
// "in"). A row whose cell is not known never satisfies a filter.
type Filter struct {
	Column string
	Op     string
	Values []string
	// Not keeps the rows that fail the test; a cell that is not known still
	// satisfies nothing. Fold compares text without regard to case. Both are set
	// only by search tokens.
	Not, Fold bool
}

// Query is a validated request for part of a table.
type Query struct {
	Q        string
	Filters  []Filter
	SortKey  string // "" keeps the table's own order
	SortDesc bool
	Page     int // 1-based
	PageSize int
	Columns  []string // visible columns, in order; nil means all (CSV only)
	// Terms are the free-text parts of Q, lower case: every row must hold each in
	// some cell. NotTerms are the parts Q negated: no cell may hold one.
	Terms, NotTerms []string
	// Hints say which parts of Q could not be used. They are about the text and
	// the table's columns only, never about the data.
	Hints []string
}

// Result is one page of rows plus the counts a view needs.
type Result struct {
	Rows            []Row
	Total           int // rows matching the search and filters
	UnfilteredTotal int // rows in the table before either
	Page, PageSize  int
	Facets          map[string]map[string]int // enum column -> value -> rows
	Totals          []Total                   // for a table with a TotalsDef: every matching row, not the page
}

var validOps = map[FilterKind][]string{
	FilterEnum:  {"eq", "in"},
	FilterText:  {"eq", "in", "contains"},
	FilterRange: {"eq", "gte", "lte"},
}

func knownOp(op string) bool {
	switch op {
	case "eq", "in", "contains", "gte", "lte":
		return true
	}
	return false
}

func (t Table) columnKeys() string {
	keys := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		keys[i] = c.Key
	}
	return strings.Join(keys, ", ")
}

// ParseQuery validates the request's query string against the table's columns.
// Anything unknown is rejected with a *QueryError that names it.
func ParseQuery(t Table, v url.Values) (Query, error) {
	q, problems := parseQuery(t, v)
	if len(problems) > 0 {
		return q, &QueryError{Msg: problems[0].Message}
	}
	return q, nil
}

func parseQuery(t Table, v url.Values) (Query, []Problem) {
	q := Query{Q: v.Get("q"), Page: 1, PageSize: defaultPageSize}
	var problems []Problem
	bad := func(field, format string, a ...any) {
		problems = append(problems, Problem{Field: field, Message: fmt.Sprintf(format, a...)})
	}
	if raw := v.Get("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			bad("page", "page must be a whole number of 1 or more, got %q", raw)
		} else {
			q.Page = n
		}
	}
	if raw := v.Get("pageSize"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > maxPageSize {
			bad("pageSize", "pageSize must be a whole number from 1 to %d, got %q", maxPageSize, raw)
		} else {
			q.PageSize = n
		}
	}
	if len(v["filter"]) > maxFilters {
		bad("filter", "a view may have at most %d filters, got %d", maxFilters, len(v["filter"]))
	}
	for _, raw := range v["filter"][:min(len(v["filter"]), examineFilters)] {
		f, err := parseFilter(t, raw)
		if err != nil {
			bad("filter", "%s", err.Error())
			continue
		}
		q.Filters = append(q.Filters, f)
	}
	if raw := v.Get("sort"); raw != "" {
		if err := q.setSort(t, raw); err != nil {
			bad("sort", "%s", err.Error())
		}
	}
	if raw := v.Get("columns"); raw != "" {
		seen := map[string]bool{}
		keys := strings.Split(raw, ",")
		if len(keys) > examineColumns {
			bad("columns", "columns lists %d entries; at most %d are read", len(keys), examineColumns)
			keys = keys[:examineColumns]
		}
		for _, key := range keys {
			switch _, ok := t.Column(key); {
			case !ok:
				bad("columns", "unknown column %q; columns are %s", key, t.columnKeys())
			case seen[key]:
				bad("columns", "column %q is listed twice", key)
			default:
				seen[key] = true
				q.Columns = append(q.Columns, key)
			}
		}
	}
	s, err := parseSearch(t, q.Q)
	if err != nil {
		bad("q", "%s", err.Error())
	}
	q.Terms, q.NotTerms, q.Hints = s.terms, s.notTerms, s.hints
	q.Filters = append(q.Filters, s.filters...)
	return q, problems
}

func (q *Query) setSort(t Table, raw string) error {
	key, dir, _ := strings.Cut(raw, ":")
	col, ok := t.Column(key)
	if !ok {
		return queryErrorf("unknown sort column %q; columns are %s", key, t.columnKeys())
	}
	if !col.Sort {
		return queryErrorf("column %q cannot be sorted", key)
	}
	switch dir {
	case "", "asc":
	case "desc":
		q.SortDesc = true
	default:
		return queryErrorf("unknown sort direction %q; use asc or desc", dir)
	}
	q.SortKey = key
	return nil
}

func parseFilter(t Table, raw string) (Filter, error) {
	parts := strings.SplitN(raw, ":", 3)
	if len(parts) != 3 || parts[0] == "" || parts[2] == "" {
		return Filter{}, queryErrorf("malformed filter %q; want column:operator:value", raw)
	}
	key, op, val := parts[0], parts[1], parts[2]
	col, ok := t.Column(key)
	if !ok {
		return Filter{}, queryErrorf("unknown filter column %q; columns are %s", key, t.columnKeys())
	}
	if !knownOp(op) {
		return Filter{}, queryErrorf("unknown filter operator %q; use eq, in, contains, gte or lte", op)
	}
	ops := validOps[col.Filter]
	if len(ops) == 0 {
		return Filter{}, queryErrorf("column %q cannot be filtered", key)
	}
	if !contains(ops, op) {
		return Filter{}, queryErrorf("operator %q is not valid for column %q; use %s", op, key, strings.Join(ops, ", "))
	}
	if len(val) > maxFilterValueLen {
		return Filter{}, queryErrorf("the value of the filter on %q is longer than %d characters", key, maxFilterValueLen)
	}
	values, err := splitFilterValue(val, op == "in")
	if err != nil {
		return Filter{}, err
	}
	if col.Filter == FilterRange {
		if _, ok := rangeValue(col, values[0]); !ok {
			return Filter{}, queryErrorf("filter value %q is not a number for column %q", values[0], key)
		}
	}
	return Filter{Column: key, Op: op, Values: values}, nil
}

// splitFilterValue reads the value part of a filter. A backslash escapes the next
// character: \, is a comma and \\ is a backslash; any other escape is refused. With
// several set, an unescaped comma ends one value and starts the next. The web
// client (web/src/tableUrl.ts) writes the same rule.
func splitFilterValue(raw string, several bool) ([]string, error) {
	var values []string
	var cur strings.Builder
	for i := 0; i < len(raw); i++ {
		switch c := raw[i]; {
		case c == '\\':
			if i+1 == len(raw) || (raw[i+1] != ',' && raw[i+1] != '\\') {
				return nil, queryErrorf("filter value %q has an unknown escape; use \\, for a comma and \\\\ for a backslash", raw)
			}
			i++
			cur.WriteByte(raw[i])
		case c == ',' && several:
			values = append(values, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(c)
		}
	}
	return append(values, cur.String()), nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// rangeValue reads a filter value as a number. Byte columns also accept
// quantities such as 16Gi.
func rangeValue(col Column, s string) (int64, bool) {
	if col.Type == TypeBytes {
		return parseBytes(s)
	}
	if scale := scaleOf(col.Type); scale != 0 {
		return parseScaled(s, scale)
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil
}

func (f Filter) matches(col Column, cell Cell) bool {
	return cell != nil && f.test(col, cell) != f.Not
}

func (f Filter) test(col Column, cell Cell) bool {
	switch v := cell.(type) {
	case string:
		switch f.Op {
		case "eq", "in":
			// A column that holds a list ("a, b") is matched by any one whole element too.
			held := []string{v}
			if col.Search == SearchIP || col.Search == SearchLabels {
				held = append(held, strings.Split(v, ", ")...)
			}
			for _, want := range f.Values {
				for _, h := range held {
					if want == h || f.Fold && strings.EqualFold(want, h) {
						return true
					}
				}
			}
		case "contains":
			low := strings.ToLower(v)
			for _, want := range f.Values {
				if strings.Contains(low, strings.ToLower(want)) {
					return true
				}
			}
		}
	case int64:
		want, _ := rangeValue(col, f.Values[0])
		switch f.Op {
		case "eq":
			return v == want
		case "gte":
			return v >= want
		case "lte":
			return v <= want
		}
	}
	return false
}

func searchMatches(r Row, needle string) bool {
	for _, c := range r.Cells {
		var s string
		switch v := c.(type) {
		case string:
			s = v
		case int64:
			s = strconv.FormatInt(v, 10)
		default:
			continue
		}
		if strings.Contains(strings.ToLower(s), needle) {
			return true
		}
	}
	for _, s := range r.SearchOnly {
		if strings.Contains(strings.ToLower(s), needle) {
			return true
		}
	}
	return false
}

// filtered applies the search and every filter except those on skip.
func (t Table) filtered(rows []Row, q Query, skip string) []Row {
	out := make([]Row, 0, len(rows))
next:
	for _, r := range rows {
		for _, term := range q.Terms {
			if !searchMatches(r, term) {
				continue next
			}
		}
		for _, term := range q.NotTerms {
			if searchMatches(r, term) {
				continue next
			}
		}
		for _, f := range q.Filters {
			if f.Column == skip {
				continue
			}
			col, _ := t.Column(f.Column)
			if !f.matches(col, r.Cells[f.Column]) {
				continue next
			}
		}
		out = append(out, r)
	}
	return out
}

func less(a, b Cell) bool {
	switch x := a.(type) {
	case int64:
		return x < b.(int64)
	case string:
		xl, yl := strings.ToLower(x), strings.ToLower(b.(string))
		if xl != yl {
			return xl < yl
		}
		return x < b.(string)
	}
	return false
}

func sortRows(rows []Row, key string, desc bool) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i].Cells[key], rows[j].Cells[key]
		if a == nil || b == nil {
			if a == nil && b == nil {
				return rows[i].ID < rows[j].ID
			}
			return b == nil // a value comes before not known, in either direction
		}
		if less(a, b) != less(b, a) {
			return less(a, b) != desc
		}
		return rows[i].ID < rows[j].ID
	})
}

// Select returns every row that matches the query, sorted, ignoring paging.
// The CSV uses it: it is the same rows the screen pages through.
func (t Table) Select(s *snapshot.Snapshot, q Query) []Row {
	return t.selectFrom(t.Rows(s), q)
}

func (t Table) selectFrom(all []Row, q Query) []Row {
	rows := t.filtered(all, q, "")
	if q.SortKey != "" {
		sortRows(rows, q.SortKey, q.SortDesc)
	}
	return rows
}

// Run answers a query: one page of rows, the counts, and facet counts.
func (t Table) Run(s *snapshot.Snapshot, q Query) Result {
	return t.runOver(t.Rows(s), q)
}

func (t Table) runOver(all []Row, q Query) Result {
	matching := t.selectFrom(all, q)
	res := Result{
		Rows:            []Row{},
		Total:           len(matching),
		UnfilteredTotal: len(all),
		Page:            q.Page,
		PageSize:        q.PageSize,
		Facets:          map[string]map[string]int{},
	}
	if start := (q.Page - 1) * q.PageSize; start < len(matching) {
		res.Rows = matching[start:min(start+q.PageSize, len(matching))]
	}
	if t.Totals != nil {
		res.Totals = t.totals(matching)
	}
	for _, c := range t.Columns {
		if c.Filter != FilterEnum {
			continue
		}
		counts := map[string]int{}
		for _, r := range t.filtered(all, q, c.Key) {
			if v, ok := r.Cells[c.Key].(string); ok {
				counts[v]++
			}
		}
		res.Facets[c.Key] = counts
	}
	return res
}

// totals groups the rows by each of the table's TotalsDef columns, in the order it
// names them, and in each grouping by value, rows with no value last.
func (t Table) totals(rows []Row) []Total {
	def := t.Totals
	var out []Total
	for _, key := range def.By {
		col, _ := t.Column(key)
		byValue := map[string]*GroupTotal{}
		var unknown *GroupTotal
		for _, r := range rows {
			if def.OnlyColumn != "" && r.Cells[def.OnlyColumn] != def.OnlyValue {
				continue
			}
			v, ok := r.Cells[key].(string)
			switch {
			case !ok && unknown == nil:
				unknown = &GroupTotal{}
				fallthrough
			case !ok:
				unknown.add(def, r)
			default:
				if byValue[v] == nil {
					value := v
					byValue[v] = &GroupTotal{Value: &value}
				}
				byValue[v].add(def, r)
			}
		}
		total := Total{Key: key, Label: col.Label}
		for _, v := range sortedStrings(byValue) {
			total.Groups = append(total.Groups, byValue[v].settled(def))
		}
		if unknown != nil {
			total.Groups = append(total.Groups, unknown.settled(def))
		}
		out = append(out, total)
	}
	return out
}

func (g *GroupTotal) add(def *TotalsDef, r Row) {
	g.Rows++
	size, sized := r.Cells[def.Sum].(int64)
	if !sized {
		g.UnknownSize++
	} else {
		g.Bytes = addBytes(g.Bytes, size)
	}
	if def.FreesColumn == "" {
		return
	}
	switch v, _ := r.Cells[def.FreesColumn].(string); {
	case v == "":
		g.uncertain = true
	case v == def.FreesValue && !sized:
		g.uncertain = true
	case v == def.FreesValue:
		g.FreesBytes = addBytes(g.FreesBytes, size)
	}
}

// settled gives a group its final freed bytes: 0 when every row is known not to
// free anything.
func (g GroupTotal) settled(def *TotalsDef) GroupTotal {
	if def.FreesColumn != "" && g.FreesBytes == nil && !g.uncertain {
		g.FreesBytes = new(int64)
	}
	return g
}

func addBytes(sum *int64, n int64) *int64 {
	if sum == nil {
		sum = new(int64)
	}
	*sum += n
	return sum
}

func sortedStrings(m map[string]*GroupTotal) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := strings.ToLower(keys[i]), strings.ToLower(keys[j])
		if a != b {
			return a < b
		}
		return keys[i] < keys[j]
	})
	return keys
}

// Problem is one thing wrong with a view: the part of it, and what is wrong.
type Problem struct{ Field, Message string }

var problemOrder = map[string]int{"table": 0, "filter": 1, "sort": 2, "columns": 3, "pageSize": 4, "q": 5}

// CheckView reports every problem of a view of a table: the filters, sort, columns,
// page size and search text a saved view or a shared address names. It reads the
// table's definition only, never the cluster's data. A page is not part of a view.
// The search text's hints are problems here: a view that uses a key this version
// lacks must say so.
func CheckView(tableID string, v url.Values) []Problem {
	t, ok := Get(tableID)
	if !ok {
		var ids []string
		for _, t := range All() {
			ids = append(ids, t.ID)
		}
		return []Problem{{Field: "table", Message: fmt.Sprintf("unknown table %q; tables are %s", tableID, strings.Join(ids, ", "))}}
	}
	v = maps.Clone(v)
	delete(v, "page")
	q, problems := parseQuery(t, v)
	for _, h := range q.Hints {
		problems = append(problems, Problem{Field: "q", Message: h})
	}
	sort.SliceStable(problems, func(i, j int) bool { return problemOrder[problems[i].Field] < problemOrder[problems[j].Field] })
	if len(problems) > maxProblems {
		more := len(problems) - maxProblems
		problems = append(problems[:maxProblems:maxProblems], Problem{Field: problems[maxProblems].Field, Message: fmt.Sprintf("and %d more problems", more)})
	}
	return problems
}
