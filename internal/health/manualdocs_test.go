package health

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The manual's reference page for the checks is generated from the registry, so each check carries the
// sentences it prints. These tests fail on a check that lacks one, and on a declared severity that no
// finding of the check can have (or a finding whose severity the check does not declare).

func TestEveryCheckSaysWhatTheManualPrints(t *testing.T) {
	for _, c := range Checks() {
		switch {
		case strings.TrimSpace(c.What) == "":
			t.Errorf("%s has no What: say what it looks at and when it raises a finding", c.ID)
		case strings.TrimSpace(c.Unknown) == "":
			t.Errorf("%s has no Unknown: say how it can fail to tell and what it does then", c.ID)
		case strings.TrimSpace(c.Fix) == "":
			t.Errorf("%s has no Fix: say what a person does about a finding", c.ID)
		case len(c.Severities) == 0:
			t.Errorf("%s declares no severities", c.ID)
		}
		for _, s := range c.Severities {
			if !slices.Contains([]Severity{SevError, SevWarning, SevInfo}, s) {
				t.Errorf("%s declares the severity %q, which is not one of error, warning and info", c.ID, s)
			}
		}
	}
}

// every case list of the package, each run the way runT22 runs it: with the table source the cases fill.
func allCaseLists() [][]tcase {
	return [][]tcase{cases, moreCases, ac001Cases, bk001Cases, ct001Cases, dr001Cases, dr002Cases, nrCases, nw001Cases, pl005Cases, t22Cases}
}

func TestEveryFindingHasASeverityItsCheckDeclaresAndEveryDeclaredSeverityIsSeen(t *testing.T) {
	declared := map[string][]Severity{}
	for _, c := range Checks() {
		declared[c.ID] = c.Severities
	}
	seen := map[string]map[Severity]bool{}
	note := func(where string, f Finding) {
		if !slices.Contains(declared[f.CheckID], f.Severity) {
			t.Errorf("%s: %s gave a %s finding, but the check declares %v", where, f.CheckID, f.Severity, declared[f.CheckID])
		}
		if seen[f.CheckID] == nil {
			seen[f.CheckID] = map[Severity]bool{}
		}
		seen[f.CheckID][f.Severity] = true
	}
	old := TableSource
	defer func() { TableSource = old }()
	for _, list := range allCaseLists() {
		for _, c := range list {
			fakeTables = map[string]Table{}
			TableSource = func(_ *snapshot.Snapshot, id string) Table { return fakeTables[id] }
			w := healthy()
			c.edit(w)
			findings, _ := w.run(t, c.id)
			for _, f := range findings {
				note("case "+c.id+" "+c.name, f)
			}
		}
	}
	paths, err := filepath.Glob("../../fixtures/edge/*.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	paths = append(paths, "../../fixtures/lab-2026-11-21.tar.gz", "../../fixtures/demo/demo.tar.gz")
	for _, p := range paths {
		b, err := fixtures.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range Run(b.Snapshot()).Findings {
			note(filepath.Base(p), f)
		}
	}
	for id, sevs := range declared {
		for _, s := range sevs {
			if !seen[id][s] {
				t.Errorf("%s declares %s, but no test case or bundle gives a finding of that severity", id, s)
			}
		}
	}
}

// The manual says a check with no Needs always runs, and that one with Needs does not run when one is missing.
// Run is given a cluster that serves none of the resources any check names: a check with Needs must be skipped
// with a notice that names it, and one without must not be skipped.
func TestACheckWithNoNeedsIsNeverSkippedAndOneWithNeedsIsSkippedWhenAResourceIsMissing(t *testing.T) {
	var all []string
	for _, c := range Checks() {
		all = append(all, c.Needs...)
	}
	res := Run(&snapshot.Snapshot{Missing: all, Scope: snapshot.Scope{FullRead: true}})
	skipped := ""
	for _, n := range res.Notices {
		if strings.HasPrefix(n, "Not checked, because") {
			skipped += n + "\n"
		}
	}
	if skipped == "" {
		t.Fatal("no check was skipped")
	}
	for _, c := range Checks() {
		named := strings.Contains(skipped, c.ID)
		switch {
		case len(c.Needs) == 0 && named:
			t.Errorf("%s names no resource, but was skipped", c.ID)
		case len(c.Needs) > 0 && !named:
			t.Errorf("%s names %v, which the cluster did not serve, but it was not skipped", c.ID, c.Needs)
		}
	}
}
