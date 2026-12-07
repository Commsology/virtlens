package siterules

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/health"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	_ "github.com/neil1taylor/virtlens/internal/tables"
)

// withVMs makes the fake table source give these rows for the vms table.
func withVMs(t *testing.T, state string, rows ...map[string]any) {
	t.Helper()
	old := health.TableSource
	health.TableSource = func(s *snapshot.Snapshot, id string) health.Table {
		if id != "vms" {
			return health.Table{}
		}
		return health.Table{State: state, Rows: rows, Message: "Not readable: your rights do not allow listing virtualmachines."}
	}
	t.Cleanup(func() { health.TableSource = old })
}

func vm(name string, kv ...any) map[string]any {
	r := map[string]any{"name": name, "namespace": "prod", "status": "Running"}
	for i := 0; i < len(kv); i += 2 {
		r[kv[i].(string)] = kv[i+1]
	}
	return r
}

const ownerRule = `
rules:
- id: owner
  table: vms
  when: "!has(row.labels) || !row.labels.contains('owner=')"
  severity: warning
  message: "VM {name} in {namespace} has no owner label"
  impact: Nobody can be asked about it.
  fix: Add the label owner=<team>.
  docUrl: https://wiki.example.com/owner-label
`

func parse(t *testing.T, y string, l Limits) *Set {
	t.Helper()
	s, err := Parse([]byte(y), l)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return s
}

func runAll(t *testing.T, s *Set) health.Output {
	t.Helper()
	var out health.Output
	checks, end := s.Begin()
	for _, c := range checks {
		o := c.Run(health.Input{Snap: &snapshot.Snapshot{}})
		out.Findings = append(out.Findings, o.Findings...)
		out.Notices = append(out.Notices, o.Notices...)
	}
	out.Notices = append(out.Notices, end()...)
	return out
}

func notices(o health.Output) string { return strings.Join(o.Notices, "\n") }

func TestARuleGivesOneFindingPerMatchingRow(t *testing.T) {
	withVMs(t, health.TableOK, vm("a"), vm("b", "labels", "owner=net"), vm("c", "labels", "app=x"))
	out := runAll(t, parse(t, ownerRule, DefaultLimits()))
	if len(out.Findings) != 2 {
		t.Fatalf("%d findings, want 2: %+v", len(out.Findings), out.Findings)
	}
	f := out.Findings[0]
	if f.CheckID != "SITE-OWNER" || f.Severity != health.SevWarning || f.Kind != health.KindVM {
		t.Errorf("finding = %+v", f)
	}
	if f.Object != (health.ObjectRef{Kind: "VirtualMachine", Namespace: "prod", Name: "a"}) {
		t.Errorf("object = %+v", f.Object)
	}
	if f.Message != "VM a in prod has no owner label" || f.Impact != "Nobody can be asked about it." || f.Fix != "Add the label owner=<team>." || f.DocURL != "https://wiki.example.com/owner-label" {
		t.Errorf("text = %q %q %q %q", f.Message, f.Impact, f.Fix, f.DocURL)
	}
	if out.Findings[1].Object.Name != "c" {
		t.Errorf("second finding is about %s, want c", out.Findings[1].Object.Name)
	}
}

func TestEachSeverityIsKept(t *testing.T) {
	for _, sev := range []health.Severity{health.SevError, health.SevWarning, health.SevInfo} {
		withVMs(t, health.TableOK, vm("a"))
		y := strings.Replace(ownerRule, "severity: warning", "severity: "+string(sev), 1)
		out := runAll(t, parse(t, y, DefaultLimits()))
		if len(out.Findings) != 1 || out.Findings[0].Severity != sev {
			t.Errorf("severity %s: %+v", sev, out.Findings)
		}
	}
}

func TestABadRuleIsReportedWithItsErrorAndTheOthersStillRun(t *testing.T) {
	withVMs(t, health.TableOK, vm("a"))
	y := ownerRule + `
- id: broken
  table: vms
  when: "row.name ==="
  severity: info
  message: x
`
	s := parse(t, y, DefaultLimits())
	if p := s.Problems(); len(p) != 1 || p[0].Rule != "broken" || !strings.Contains(p[0].Message, "Syntax error") {
		t.Fatalf("problems = %+v", p)
	}
	out := runAll(t, s)
	if len(out.Findings) != 1 {
		t.Errorf("%d findings, want the good rule's 1", len(out.Findings))
	}
	n := notices(out)
	if !strings.Contains(n, `"broken"`) || !strings.Contains(n, "Syntax error") || !strings.Contains(n, "skipped") {
		t.Errorf("notices do not name the rule and its error: %q", n)
	}
}

func TestRulesThatCannotBeUsedAreEachReported(t *testing.T) {
	cases := []struct{ name, rule, want string }{
		{"unknown column", `{id: r, table: vms, when: "row.nmae == 'a'", severity: info, message: m}`, "nmae"},
		{"unknown column through has", `{id: r, table: vms, when: "has(row.nmae)", severity: info, message: m}`, "nmae"},
		{"unknown column through index", `{id: r, table: vms, when: "row['nmae'] == 'a'", severity: info, message: m}`, "nmae"},
		{"not a bool", `{id: r, table: vms, when: "row.name", severity: info, message: m}`, "true or false"},
		{"unknown table", `{id: r, table: nosuch, when: "true", severity: info, message: m}`, "nosuch"},
		{"the findings table", `{id: r, table: findings, when: "true", severity: info, message: m}`, "findings"},
		{"bad severity", `{id: r, table: vms, when: "true", severity: fatal, message: m}`, "severity"},
		{"no severity", `{id: r, table: vms, when: "true", message: m}`, "severity"},
		{"no message", `{id: r, table: vms, when: "true", severity: info}`, "message"},
		{"no expression", `{id: r, table: vms, severity: info, message: m}`, "when"},
		{"bad id", `{id: "R 1", table: vms, when: "true", severity: info, message: m}`, "id"},
		{"no id", `{table: vms, when: "true", severity: info, message: m}`, "id"},
		{"unknown field", `{id: r, table: vms, when: "true", severity: info, message: m, sevrity: info}`, "sevrity"},
		{"wrong type", `{id: r, table: vms, when: 5, severity: info, message: m}`, "when"},
		{"unknown placeholder", `{id: r, table: vms, when: "true", severity: info, message: "{nope}"}`, "nope"},
		{"javascript link", `{id: r, table: vms, when: "true", severity: info, message: m, docUrl: "javascript:alert(1)"}`, "https"},
		{"http link", `{id: r, table: vms, when: "true", severity: info, message: m, docUrl: "http://x.example.com/"}`, "https"},
		{"clock", `{id: r, table: vms, when: "now() > 0", severity: info, message: m}`, "now"},
		{"function that does not exist", `{id: r, table: vms, when: "http.get('http://x') == ''", severity: info, message: m}`, "http"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			withVMs(t, health.TableOK, vm("a"))
			s := parse(t, "rules:\n- "+c.rule+"\n", DefaultLimits())
			p := s.Problems()
			if len(p) != 1 || !strings.Contains(p[0].Message, c.want) {
				t.Fatalf("problems = %+v, want one that says %q", p, c.want)
			}
			out := runAll(t, s)
			if len(out.Findings) != 0 || !strings.Contains(notices(out), c.want) {
				t.Errorf("findings %d, notices %q", len(out.Findings), notices(out))
			}
		})
	}
}

func TestADuplicateIDIsReported(t *testing.T) {
	s := parse(t, ownerRule+strings.TrimPrefix(ownerRule, "\nrules:"), DefaultLimits())
	if p := s.Problems(); len(p) != 1 || !strings.Contains(p[0].Message, "twice") {
		t.Fatalf("problems = %+v", p)
	}
}

func TestMoreRulesThanTheLimitAreReportedNotSilentlyDropped(t *testing.T) {
	var b strings.Builder
	b.WriteString("rules:\n")
	for i := 0; i < 5; i++ {
		fmt.Fprintf(&b, "- {id: r%d, table: vms, when: 'true', severity: info, message: m}\n", i)
	}
	l := DefaultLimits()
	l.Rules = 3
	s := parse(t, b.String(), l)
	if got := len(s.Problems()); got != 2 {
		t.Fatalf("%d problems, want 2: %+v", got, s.Problems())
	}
	if !strings.Contains(s.Problems()[0].Message, "at most 3") {
		t.Errorf("problem = %q", s.Problems()[0].Message)
	}
	withVMs(t, health.TableOK, vm("a"))
	if got := len(runAll(t, s).Findings); got != 3 {
		t.Errorf("%d findings, want the first 3 rules' 3", got)
	}
}

func TestATooLongExpressionIsReported(t *testing.T) {
	l := DefaultLimits()
	l.ExprBytes = 20
	y := "rules:\n- {id: r, table: vms, when: \"row.name == 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaa'\", severity: info, message: m}\n"
	s := parse(t, y, l)
	if p := s.Problems(); len(p) != 1 || !strings.Contains(p[0].Message, "20") {
		t.Fatalf("problems = %+v", p)
	}
}

func TestAFileThatIsTooLargeOrNotYAMLIsRefused(t *testing.T) {
	l := DefaultLimits()
	l.FileBytes = 10
	if _, err := Parse([]byte(ownerRule), l); err == nil || !strings.Contains(err.Error(), "10") {
		t.Errorf("large file: err = %v", err)
	}
	if _, err := Parse([]byte("rules: [unclosed"), DefaultLimits()); err == nil {
		t.Errorf("bad YAML was accepted")
	}
	if _, err := Parse([]byte("rulez: []"), DefaultLimits()); err == nil {
		t.Errorf("a file with no rules key was accepted")
	}
	if _, err := Load("/nonexistent/rules.yaml"); err == nil {
		t.Errorf("a missing file was accepted")
	}
}

const costly = `
rules:
- id: costly
  table: vms
  when: "[1,2,3,4,5,6,7,8,9,10].exists(a, [1,2,3,4,5,6,7,8,9,10].exists(b, [1,2,3,4,5,6,7,8,9,10].exists(c, [1,2,3,4,5,6,7,8,9,10].exists(d, a+b+c+d < 0))))"
  severity: error
  message: m
`

func TestAnExpressionOverTheCostLimitMakesTheObjectNotKnown(t *testing.T) {
	withVMs(t, health.TableOK, vm("a"), vm("b"))
	out := runAll(t, parse(t, costly, DefaultLimits()))
	if len(out.Findings) != 0 {
		t.Errorf("findings %+v: an expression that could not finish must give none", out.Findings)
	}
	n := notices(out)
	if !strings.Contains(n, "SITE-COSTLY") || !strings.Contains(n, "2 of 2") || !strings.Contains(n, "cost") || !strings.Contains(n, "not shown as healthy") {
		t.Errorf("notice = %q", n)
	}
	// With a budget big enough the same expression runs and judges every row.
	l := DefaultLimits()
	l.CostPerRow = 10_000_000
	l.TimePerRule, l.TotalTime = time.Minute, time.Minute // a slow or loaded machine must not end it early
	out = runAll(t, parse(t, costly, l))
	if len(out.Findings) != 0 || len(out.Notices) != 0 {
		t.Errorf("with a large budget: findings %d, notices %q", len(out.Findings), notices(out))
	}
}

func TestARuleThatRunsOutOfTimeLeavesTheRestNotKnown(t *testing.T) {
	withVMs(t, health.TableOK, vm("a"), vm("b"), vm("c"))
	l := DefaultLimits()
	l.TimePerRule = time.Nanosecond
	out := runAll(t, parse(t, ownerRule, l))
	if len(out.Findings) != 0 {
		t.Errorf("findings %+v", out.Findings)
	}
	if n := notices(out); !strings.Contains(n, "3 of 3") || !strings.Contains(n, "time") {
		t.Errorf("notice = %q", n)
	}
}

func TestARuntimeErrorOnOneRowMakesOnlyThatRowNotKnown(t *testing.T) {
	// No has(): the row with no labels has no such key, so it is not known.
	y := `
rules:
- id: owner
  table: vms
  when: "!row.labels.contains('owner=')"
  severity: warning
  message: "{name} has no owner"
`
	withVMs(t, health.TableOK, vm("nolabels"), vm("owned", "labels", "owner=a"), vm("other", "labels", "app=b"))
	out := runAll(t, parse(t, y, DefaultLimits()))
	if len(out.Findings) != 1 || out.Findings[0].Object.Name != "other" {
		t.Fatalf("findings = %+v", out.Findings)
	}
	n := notices(out)
	if !strings.Contains(n, "1 of 3") || !strings.Contains(n, "labels") || !strings.Contains(n, "not shown as healthy") {
		t.Errorf("notice = %q", n)
	}
}

func TestACellThatIsNotKnownIsAnAbsentKeyThatHasCanTest(t *testing.T) {
	withVMs(t, health.TableOK, vm("a", "labels", nil))
	out := runAll(t, parse(t, ownerRule, DefaultLimits()))
	if len(out.Findings) != 1 || len(out.Notices) != 0 {
		t.Errorf("findings %+v notices %q", out.Findings, notices(out))
	}
}

func TestARowWithNoNameIsNotKnown(t *testing.T) {
	withVMs(t, health.TableOK, map[string]any{"namespace": "prod"})
	y := strings.Replace(ownerRule, "!has(row.labels) || ", "", 1)
	y = strings.Replace(y, "!row.labels", "true || !row.labels", 1)
	out := runAll(t, parse(t, y, DefaultLimits()))
	if len(out.Findings) != 0 || !strings.Contains(notices(out), "1 of 1") {
		t.Errorf("findings %+v notices %q", out.Findings, notices(out))
	}
}

func TestATableTheUserCannotReadIsANoticeNeverNoProblem(t *testing.T) {
	withVMs(t, health.TableRefused)
	out := runAll(t, parse(t, ownerRule, DefaultLimits()))
	if len(out.Findings) != 0 {
		t.Errorf("findings %+v", out.Findings)
	}
	if n := notices(out); !strings.Contains(n, "SITE-OWNER") || !strings.Contains(n, "your rights do not allow") {
		t.Errorf("notice = %q", n)
	}
}

func TestATableNoSourceGivesIsLeftOut(t *testing.T) {
	old := health.TableSource
	health.TableSource = nil
	t.Cleanup(func() { health.TableSource = old })
	out := runAll(t, parse(t, ownerRule, DefaultLimits()))
	if len(out.Findings) != 0 {
		t.Errorf("findings %+v", out.Findings)
	}
}

func TestOnlyTheMostFindingsPerRuleAreListedAndTheRestAreSaid(t *testing.T) {
	var rows []map[string]any
	for i := 0; i < 10; i++ {
		rows = append(rows, vm(fmt.Sprintf("vm%d", i)))
	}
	withVMs(t, health.TableOK, rows...)
	l := DefaultLimits()
	l.FindingsPerRule = 3
	out := runAll(t, parse(t, ownerRule, l))
	if len(out.Findings) != 3 {
		t.Fatalf("%d findings, want 3", len(out.Findings))
	}
	if n := notices(out); !strings.Contains(n, "7 more") {
		t.Errorf("notice = %q", n)
	}
}

func TestAMessageIsPlainTextNotAMarkupOrTemplateInjectionPath(t *testing.T) {
	evil := "<img src=x onerror=alert(1)>{impact}\x1b[31m\nnext\u202etxt.exe"
	withVMs(t, health.TableOK, vm(evil), vm(strings.Repeat("n", 500)))
	out := runAll(t, parse(t, ownerRule, DefaultLimits()))
	if len(out.Findings) != 2 {
		t.Fatalf("%d findings", len(out.Findings))
	}
	m := out.Findings[0].Message
	if !strings.Contains(m, "<img src=x onerror=alert(1)>{impact}") {
		t.Errorf("a cell is shown as it is, as text: %q", m)
	}
	if strings.ContainsAny(m, "\x1b\n\u202e") {
		t.Errorf("control characters kept: %q", m)
	}
	if strings.Contains(m, "Nobody can be asked") {
		t.Errorf("a placeholder in a cell was expanded: %q", m)
	}
	if got := len([]rune(out.Findings[1].Message)); got > 300 {
		t.Errorf("a long value was not shortened: %d runes", got)
	}
}

func TestACheckNeedsTheResourceOfItsTable(t *testing.T) {
	cs, _ := parse(t, ownerRule, DefaultLimits()).Begin()
	if len(cs) != 1 || cs[0].ID != "SITE-OWNER" || len(cs[0].Needs) != 1 || cs[0].Needs[0] != "virtualmachines.kubevirt.io" {
		t.Errorf("checks = %+v", cs)
	}
}

func TestTheFindingsJoinTheBuiltInOnesInTheHealthResult(t *testing.T) {
	withVMs(t, health.TableOK, vm("a"))
	health.SetSite(parse(t, ownerRule, DefaultLimits()))
	t.Cleanup(func() { health.SetSite(nil) })
	res := health.Run(&snapshot.Snapshot{})
	found := false
	for _, f := range res.Findings {
		found = found || f.CheckID == "SITE-OWNER"
	}
	if !found {
		t.Errorf("no SITE-OWNER finding in %+v", res.Findings)
	}
}

func TestAnExpressionIsStoppedWhenTheTimeRunsOutNotOnlyBetweenRows(t *testing.T) {
	withVMs(t, health.TableOK, vm("a"))
	l := DefaultLimits()
	l.CostPerRow = 1 << 40
	l.TimePerRule = 20 * time.Millisecond
	loop := `[1,2,3,4,5,6,7,8,9,10]`
	y := "rules:\n- id: slow\n  table: vms\n  severity: info\n  message: m\n  when: \"" +
		loop + ".exists(a," + loop + ".exists(b," + loop + ".exists(c," + loop + ".exists(d," + loop + ".exists(e," + loop + ".exists(f, a+b+c+d+e+f < 0))))))\"\n"
	start := time.Now()
	out := runAll(t, parse(t, y, l))
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("the rule ran for %s with a 20ms limit", took)
	}
	if n := notices(out); !strings.Contains(n, "1 of 1") || !strings.Contains(n, "time") {
		t.Errorf("notice = %q", n)
	}
}

func TestTheDefaultLimitsAreTheDocumentedOnes(t *testing.T) {
	l := DefaultLimits()
	want := Limits{FileBytes: 256 << 10, Rules: 100, ExprBytes: 1024, CostPerRow: 10_000, TimePerRule: 2 * time.Second, FindingsPerRule: 500, TotalTime: 10 * time.Second}
	if l != want {
		t.Errorf("DefaultLimits = %+v, want %+v", l, want)
	}
}

// slowClock makes every read of the vms table take four seconds of the rules' clock.
func slowClock(t *testing.T, rows ...map[string]any) {
	t.Helper()
	at := time.Unix(1000, 0)
	oldNow := now
	now = func() time.Time { return at }
	t.Cleanup(func() { now = oldNow })
	oldSource := health.TableSource
	health.TableSource = func(s *snapshot.Snapshot, id string) health.Table {
		at = at.Add(4 * time.Second)
		return health.Table{State: health.TableOK, Rows: rows}
	}
	t.Cleanup(func() { health.TableSource = oldSource })
}

func TestAllTheRulesTogetherHaveATimeBudgetAndTheRestAreSaid(t *testing.T) {
	slowClock(t, vm("a"))
	var b strings.Builder
	b.WriteString("rules:\n")
	for i := 0; i < 4; i++ {
		fmt.Fprintf(&b, "- {id: r%d, table: vms, when: 'true', severity: info, message: m}\n", i)
	}
	l := DefaultLimits()
	l.TotalTime = 5 * time.Second
	checks, end := parse(t, b.String(), l).Begin()
	findings := 0
	for _, c := range checks {
		findings += len(c.Run(health.Input{Snap: &snapshot.Snapshot{}}).Findings)
	}
	if findings != 2 {
		t.Errorf("%d findings, want those of the 2 rules that ran before the budget was used", findings)
	}
	n := strings.Join(end(), "\n")
	if !strings.Contains(n, "2 site rules were not evaluated: time budget used") || !strings.Contains(n, "not shown as healthy") {
		t.Errorf("end notice = %q", n)
	}
}

func TestEachEvaluationGetsAFreshBudget(t *testing.T) {
	slowClock(t, vm("a"))
	l := DefaultLimits()
	l.TotalTime = 5 * time.Second
	s := parse(t, "rules:\n- {id: r0, table: vms, when: 'true', severity: info, message: m}\n- {id: r1, table: vms, when: 'true', severity: info, message: m}\n- {id: r2, table: vms, when: 'true', severity: info, message: m}\n", l)
	for i := 0; i < 2; i++ {
		checks, end := s.Begin()
		n := 0
		for _, c := range checks {
			n += len(c.Run(health.Input{Snap: &snapshot.Snapshot{}}).Findings)
		}
		if n != 2 || len(end()) != 1 {
			t.Errorf("evaluation %d: %d findings, want 2 and one end notice", i, n)
		}
	}
}

func TestADocURLIsShortAndHasNoPassword(t *testing.T) {
	for _, c := range []struct{ name, url, want string }{
		{"userinfo", "https://user:pw@host.example.com/", "password"},
		{"user only", "https://user@host.example.com/", "password"},
		{"too long", "https://x.example.com/" + strings.Repeat("a", 2100), "2048"},
	} {
		t.Run(c.name, func(t *testing.T) {
			y := fmt.Sprintf("rules:\n- {id: r, table: vms, when: 'true', severity: info, message: m, docUrl: %q}\n", c.url)
			p := parse(t, y, DefaultLimits()).Problems()
			if len(p) != 1 || !strings.Contains(p[0].Message, c.want) {
				t.Errorf("problems = %+v, want one that says %q", p, c.want)
			}
		})
	}
	withVMs(t, health.TableOK, vm("a"))
	y := "rules:\n- {id: r, table: vms, when: 'true', severity: info, message: m, docUrl: 'https://x.example.com/" + strings.Repeat("a", 1900) + "'}\n"
	if p := parse(t, y, DefaultLimits()).Problems(); len(p) != 0 {
		t.Errorf("a link under the limit was refused: %+v", p)
	}
}

func TestAComprehensionVariableNamedRowIsNotTheTableRow(t *testing.T) {
	withVMs(t, health.TableOK, vm("a"))
	s := parse(t, "rules:\n- id: r\n  table: vms\n  severity: info\n  message: m\n  when: \"[{'zzz': 1}].exists(row, row.zzz == 1)\"\n", DefaultLimits())
	if p := s.Problems(); len(p) != 0 {
		t.Fatalf("problems = %+v", p)
	}
	if got := len(runAll(t, s).Findings); got != 1 {
		t.Errorf("%d findings, want 1", got)
	}
	// The table's own row is still checked outside the comprehension.
	y := "rules:\n- id: r\n  table: vms\n  severity: info\n  message: m\n  when: \"[1].exists(row, true) && row.nmae == 'a'\"\n"
	if p := parse(t, y, DefaultLimits()).Problems(); len(p) != 1 || !strings.Contains(p[0].Message, "nmae") {
		t.Errorf("problems = %+v", p)
	}
	// The range of a comprehension is read in the outer scope.
	y = "rules:\n- id: r\n  table: vms\n  severity: info\n  message: m\n  when: \"[row.nmae].exists(row, true)\"\n"
	if p := parse(t, y, DefaultLimits()).Problems(); len(p) != 1 || !strings.Contains(p[0].Message, "nmae") {
		t.Errorf("problems = %+v", p)
	}
}

func TestARuleCannotRunPastWhatIsLeftOfTheTotalBudget(t *testing.T) {
	withVMs(t, health.TableOK, vm("a"))
	l := DefaultLimits()
	l.CostPerRow = 1 << 40
	l.TotalTime = 20 * time.Millisecond
	loop := `[1,2,3,4,5,6,7,8,9,10]`
	y := "rules:\n- id: slow\n  table: vms\n  severity: info\n  message: m\n  when: \"" +
		loop + ".exists(a," + loop + ".exists(b," + loop + ".exists(c," + loop + ".exists(d," + loop + ".exists(e," + loop + ".exists(f, a+b+c+d+e+f < 0))))))\"\n"
	start := time.Now()
	out := runAll(t, parse(t, y, l))
	if took := time.Since(start); took > time.Second {
		t.Errorf("the rule ran for %s with 20ms of budget (its own limit is 2s)", took)
	}
	if n := notices(out); !strings.Contains(n, "1 of 1") {
		t.Errorf("notice = %q", n)
	}
}
