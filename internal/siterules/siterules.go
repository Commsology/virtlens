// Package siterules loads the health checks a site writes itself, as CEL
// expressions over the rows of a registry table, and turns them into health
// checks.
//
// A rule is sandboxed. CEL has no input or output, no clock and no way to call
// the cluster: the only value an expression sees is one row of one table, as the
// caller's own snapshot holds it. The rule's cost, its time, the size of the
// expression, the number of rules and the number of findings are all limited.
// A rule that cannot be used is reported in the health notices with its error; a
// row a rule could not judge is counted in a notice and never shown as healthy.
package siterules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/google/cel-go/cel"
	"sigs.k8s.io/yaml"

	"github.com/neil1taylor/virtlens/internal/health"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// Limits bound what a rules file may cost.
type Limits struct {
	// FileBytes is the most a rules file may hold.
	FileBytes int
	// Rules is the most rules a file may hold; the ones after it are reported.
	Rules int
	// ExprBytes is the most characters in one expression.
	ExprBytes int
	// CostPerRow is the CEL cost budget for judging one row.
	CostPerRow uint64
	// TimePerRule is the time one rule may take over all the rows of a table.
	TimePerRule time.Duration
	// FindingsPerRule is the most findings one rule lists.
	FindingsPerRule int
	// TotalTime is the time all the rules together may take in one evaluation.
	TotalTime time.Duration
}

// DefaultLimits are the limits VirtLens runs with.
func DefaultLimits() Limits {
	return Limits{FileBytes: 256 << 10, Rules: 100, ExprBytes: 1024, CostPerRow: 10_000, TimePerRule: 2 * time.Second, FindingsPerRule: 500, TotalTime: 10 * time.Second}
}

// recursionLimit is how deeply an expression may nest.
const recursionLimit = 32

// textLimit is the most characters of a message, impact or fix text.
const textLimit = 500

// docURLLimit is the most characters of a docUrl.
const docURLLimit = 2048

// valueLimit is the most characters of one table value put into a message.
const valueLimit = 120

// Problem is one rule that could not be used.
type Problem struct {
	// Rule is the rule's id, or its place in the file when it has none.
	Rule    string
	Message string
}

func (p Problem) notice() string {
	return fmt.Sprintf("Site rule %q was skipped: %s", p.Rule, p.Message)
}

// Set is a loaded rules file.
type Set struct {
	rules    []*rule
	problems []Problem
	limits   Limits
}

// rawRule is a rule as written in the file.
type rawRule struct {
	ID       string `json:"id"`
	Table    string `json:"table"`
	When     string `json:"when"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
	Impact   string `json:"impact"`
	Fix      string `json:"fix"`
	DocURL   string `json:"docUrl"`
}

// Parse reads a rules file. It fails only when no rule can be read at all: the
// file is too large or is not a YAML document with a rules list. A rule that is
// wrong is kept in Problems and the others are used.
func Parse(data []byte, l Limits) (*Set, error) {
	if len(data) > l.FileBytes {
		return nil, fmt.Errorf("the rules file is %d bytes; at most %d are read", len(data), l.FileBytes)
	}
	js, err := yaml.YAMLToJSONStrict(data)
	if err != nil {
		return nil, fmt.Errorf("the rules file is not valid YAML: %w", err)
	}
	var file struct {
		Rules *[]json.RawMessage `json:"rules"`
	}
	if err := strictJSON(js, &file); err != nil {
		return nil, fmt.Errorf("the rules file must hold a rules list: %w", err)
	}
	if file.Rules == nil {
		return nil, fmt.Errorf("the rules file has no rules list: it must start with 'rules:'")
	}
	env, err := newEnv(l)
	if err != nil {
		return nil, err
	}
	s := &Set{limits: l}
	seen := map[string]bool{}
	for i, raw := range *file.Rules {
		label := fmt.Sprintf("#%d", i+1)
		var named struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(raw, &named) == nil && named.ID != "" {
			label = named.ID
		}
		if i >= l.Rules {
			s.problems = append(s.problems, Problem{label, fmt.Sprintf("a rules file may hold at most %d rules, and this is rule %d", l.Rules, i+1)})
			continue
		}
		var rr rawRule
		if err := strictJSON(raw, &rr); err != nil {
			s.problems = append(s.problems, Problem{label, err.Error()})
			continue
		}
		if seen[rr.ID] {
			s.problems = append(s.problems, Problem{label, "the id is used twice; the first rule with it is the one used"})
			continue
		}
		r, err := build(env, rr, l)
		if err != nil {
			s.problems = append(s.problems, Problem{label, err.Error()})
			continue
		}
		seen[rr.ID] = true
		s.rules = append(s.rules, r)
	}
	return s, nil
}

func strictJSON(data []byte, into any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode(into)
}

// Load reads the rules file at path.
func Load(path string) (*Set, error) {
	l := DefaultLimits()
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("rules file: %w", err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, int64(l.FileBytes)+1))
	if err != nil {
		return nil, fmt.Errorf("rules file: %w", err)
	}
	return Parse(data, l)
}

// Problems are the rules that were skipped, with why.
func (s *Set) Problems() []Problem { return s.problems }

// Rules is how many rules can be used.
func (s *Set) Rules() int { return len(s.rules) }

// budget is the time all the rules of one evaluation may take together.
type budget struct {
	deadline time.Time
	skipped  int
}

// Begin starts one evaluation of the rules: it gives the health checks of the
// good rules, with one that reports the bad ones as notices, all sharing a fresh
// time budget, and a function that says how many rules the budget left unrun.
func (s *Set) Begin() ([]health.Check, func() []string) {
	b := &budget{deadline: now().Add(s.limits.TotalTime)}
	var out []health.Check
	for _, r := range s.rules {
		out = append(out, r.check(b))
	}
	if len(s.problems) > 0 {
		notices := make([]string, len(s.problems))
		for i, p := range s.problems {
			notices[i] = p.notice()
		}
		out = append(out, health.Check{ID: "SITE", Title: "Site rules that could not be used", Kind: health.KindPlatform,
			Run: func(health.Input) health.Output { return health.Output{Notices: notices} }})
	}
	return out, func() []string {
		if b.skipped == 0 {
			return nil
		}
		return []string{fmt.Sprintf("%s were not evaluated: time budget used (all site rules together may take %s), so their rows are not shown as healthy.", plural(b.skipped, "site rule"), s.limits.TotalTime)}
	}
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

var placeholder = regexp.MustCompile(`\{([A-Za-z][A-Za-z0-9]*)\}`)

type rule struct {
	id, table                 string
	prog                      cel.Program
	severity                  health.Severity
	message, impact, fix, doc string
	kind, objectKind          string
	needs                     []string
	limits                    Limits
}

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)

func build(env *cel.Env, rr rawRule, l Limits) (*rule, error) {
	if !idPattern.MatchString(rr.ID) {
		return nil, fmt.Errorf("the id %q is not allowed: use lower case letters, digits and hyphens, starting with a letter, at most 40 characters", rr.ID)
	}
	var sev health.Severity
	switch rr.Severity {
	case "error", "warning", "info":
		sev = health.Severity(rr.Severity)
	default:
		return nil, fmt.Errorf("the severity %q is not allowed: use error, warning or info", rr.Severity)
	}
	if rr.Table == "findings" {
		return nil, fmt.Errorf("a rule cannot read the findings table, because it holds the rules' own findings")
	}
	t, ok := tables.Get(rr.Table)
	if !ok {
		return nil, fmt.Errorf("the table %q does not exist", rr.Table)
	}
	columns := map[string]bool{}
	for _, c := range t.Columns {
		columns[c.Key] = true
	}
	if !columns["name"] {
		return nil, fmt.Errorf("the table %q has no name column, so a finding could not say which object it is about", rr.Table)
	}
	if rr.Message == "" {
		return nil, fmt.Errorf("the message is empty")
	}
	for _, text := range []struct{ field, v string }{{"message", rr.Message}, {"impact", rr.Impact}, {"fix", rr.Fix}} {
		if n := len([]rune(text.v)); n > textLimit {
			return nil, fmt.Errorf("the %s is %d characters; the limit is %d", text.field, n, textLimit)
		}
		for _, m := range placeholder.FindAllStringSubmatch(text.v, -1) {
			if !columns[m[1]] {
				return nil, fmt.Errorf("the %s uses {%s}, which is not a column of the table %q", text.field, m[1], rr.Table)
			}
		}
	}
	if rr.DocURL != "" {
		if err := checkDocURL(rr.DocURL); err != nil {
			return nil, err
		}
	}
	prog, err := compile(env, rr.When, columns, rr.Table, l)
	if err != nil {
		return nil, err
	}
	r := &rule{id: rr.ID, table: rr.Table, prog: prog, severity: sev, message: rr.Message, impact: rr.Impact, fix: rr.Fix, doc: rr.DocURL,
		kind: findingKind(rr.Table), objectKind: objectKind(rr.Table), limits: l}
	if t.Needs != "" {
		r.needs = []string{t.Needs}
	}
	return r, nil
}

// findingKind is the Health view's type for findings about the table's objects.
func findingKind(table string) string {
	switch table {
	case "vms":
		return health.KindVM
	case "nodes":
		return health.KindNode
	case "pvcs", "dataVolumes", "storageClasses":
		return health.KindStorage
	case "snapshots", "snapshotContents":
		return health.KindSnapshot
	}
	return health.KindPlatform
}

// objectKind is the Kubernetes kind of the table's rows when it has exactly one,
// else "".
func objectKind(table string) string {
	kind := ""
	for k, target := range tables.LinkKinds() {
		if target.Table != table {
			continue
		}
		if kind != "" {
			return ""
		}
		kind = k
	}
	return kind
}

func (r *rule) check(b *budget) health.Check {
	return health.Check{ID: "SITE-" + strings.ToUpper(r.id), Title: "Site rule " + r.id, Kind: r.kind, Needs: r.needs,
		Run: func(in health.Input) health.Output { return r.run(in, b) }}
}

// plain makes a table value safe to put in a message: control and format
// characters (which can hide or reorder text) become spaces, and a long value is
// cut. The message is shown as text, never as markup.
func plain(s string) string {
	var b strings.Builder
	n := 0
	for _, c := range s {
		if n == valueLimit {
			b.WriteString("…")
			break
		}
		if unicode.IsControl(c) || unicode.Is(unicode.Cf, c) {
			c = ' '
		}
		b.WriteRune(c)
		n++
	}
	return b.String()
}

func cellText(row map[string]any, key string) string {
	switch v := row[key].(type) {
	case nil:
		return "not known"
	case string:
		return plain(v)
	default:
		return plain(fmt.Sprint(v))
	}
}

// fill puts the row's values in place of the {column} words of a template, in one
// pass: a value that holds a {word} is not expanded again.
func fill(template string, row map[string]any) string {
	return placeholder.ReplaceAllStringFunc(template, func(m string) string {
		return cellText(row, m[1:len(m)-1])
	})
}

func checkDocURL(raw string) error {
	if len(raw) > docURLLimit {
		return fmt.Errorf("the docUrl is %d characters; the limit is %d", len(raw), docURLLimit)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("the docUrl must be an https address")
	}
	if u.User != nil {
		return fmt.Errorf("the docUrl must not hold a user name or password")
	}
	return nil
}

// now is the rules' clock; a test replaces it.
var now = time.Now
