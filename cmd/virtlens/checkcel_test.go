package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/health"
)

func runCLI(t *testing.T, args ...string) (stdout string, err error) {
	t.Helper()
	var out, errOut bytes.Buffer
	err = run(args, &out, &errOut)
	return out.String(), err
}

func writeRules(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "rules.yaml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCheckCELRunsARulesFileAgainstTheDemo(t *testing.T) {
	out, err := runCLI(t, "check-cel", "--rules", "../../examples/site-rules.yaml")
	if err != nil {
		t.Fatalf("err = %v\n%s", err, out)
	}
	for _, want := range []string{"SITE-OWNER-LABEL", "50 findings", "SITE-GUEST-AGENT-REQUIRED", "2 findings", "VM legacy-app in prod"} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not say %q:\n%s", want, out)
		}
	}
}

func TestCheckCELFailsAndNamesABadRuleAndItsError(t *testing.T) {
	p := writeRules(t, "rules:\n- {id: broken, table: vms, when: 'row.name ===', severity: info, message: m}\n")
	out, err := runCLI(t, "check-cel", "--rules", p)
	if err == nil {
		t.Fatalf("a bad rule did not fail the command:\n%s", out)
	}
	if !strings.Contains(out, "broken") || !strings.Contains(out, "Syntax error") {
		t.Errorf("output = %s", out)
	}
}

func TestCheckCELTestsOneExpressionAgainstATable(t *testing.T) {
	out, err := runCLI(t, "check-cel", "--table", "vms", "--expr", "row.status == 'Stopped'")
	if err != nil {
		t.Fatalf("err = %v\n%s", err, out)
	}
	if !strings.Contains(out, "archive-01") || !strings.Contains(out, "findings") {
		t.Errorf("output = %s", out)
	}
	if _, err := runCLI(t, "check-cel", "--table", "vms", "--expr", "row.nmae == 'a'"); err == nil || !strings.Contains(err.Error(), "nmae") {
		t.Errorf("a column that does not exist: err = %v", err)
	}
}

func TestCheckCELReadsAFixtureBundle(t *testing.T) {
	out, err := runCLI(t, "check-cel", "--fixture", "../../fixtures/lab-2026-11-21.tar.gz", "--table", "vms", "--expr", "true")
	if err != nil {
		t.Fatalf("err = %v\n%s", err, out)
	}
	if !strings.Contains(out, "findings") {
		t.Errorf("output = %s", out)
	}
}

func TestCheckCELNeedsRulesOrAnExpressionAndNotBoth(t *testing.T) {
	for _, args := range [][]string{{"check-cel"}, {"check-cel", "--rules", "a", "--expr", "true"}} {
		if _, err := runCLI(t, args...); err == nil {
			t.Errorf("%v was accepted", args)
		}
	}
}

func TestApplyRulesPutsTheSiteChecksInTheHealthResult(t *testing.T) {
	t.Cleanup(func() { health.SetSite(nil) })
	if err := applyRules("", &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if err := applyRules(filepath.Join(t.TempDir(), "none.yaml"), &bytes.Buffer{}); err == nil {
		t.Errorf("a missing rules file was accepted")
	}
	var log bytes.Buffer
	p := writeRules(t, "rules:\n- {id: broken, table: vms, when: 'row.name ===', severity: info, message: m}\n- {id: all, table: vms, when: 'true', severity: info, message: m}\n")
	if err := applyRules(p, &log); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), "1 rule") || !strings.Contains(log.String(), "broken") {
		t.Errorf("log = %q", log.String())
	}
	n := 0
	for _, f := range health.Run(demo.Snapshot()).Findings {
		if f.CheckID == "SITE-ALL" {
			n++
		}
	}
	if n != 50 {
		t.Errorf("SITE-ALL findings = %d, want 50", n)
	}
}

func TestServeAndExportTakeARulesFile(t *testing.T) {
	var errOut bytes.Buffer
	err := run([]string{"serve", "--demo", "--rules-file", filepath.Join(t.TempDir(), "none.yaml")}, &bytes.Buffer{}, &errOut)
	if err == nil || !strings.Contains(err.Error(), "rules file") {
		t.Errorf("serve: err = %v", err)
	}
	o, err := parseExportFlags([]string{"--in-cluster", "--o", "x.xlsx", "--rules-file", "/x/rules.yaml"}, &errOut)
	if err != nil || o.rulesFile != "/x/rules.yaml" {
		t.Errorf("export: %+v, %v", o, err)
	}
}
