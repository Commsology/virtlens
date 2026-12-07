package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"sigs.k8s.io/yaml"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/health"
	"github.com/neil1taylor/virtlens/internal/siterules"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// rulesFlag adds --rules-file to a command that builds health findings.
func rulesFlag(fs *flag.FlagSet, into *string) {
	fs.StringVar(into, "rules-file", "", "a file of site-written health checks (CEL expressions over table rows); read once at start. In a pod, mount a ConfigMap as a file")
}

// applyRules reads the rules file, if any, and makes its rules part of every
// health result. A file that cannot be read at all stops the start: a mistyped
// path must not quietly turn the site's checks off. A rule that is wrong is
// skipped and said in the health notices, and in the log here.
func applyRules(path string, stderr io.Writer) error {
	if path == "" {
		return nil
	}
	s, err := siterules.Load(path)
	if err != nil {
		return err
	}
	health.SetSite(s)
	bad := s.Problems()
	_, _ = fmt.Fprintf(stderr, "site rules: %d rule(s) read from %s, %d skipped\n", s.Rules(), filepath.Base(path), len(bad))
	for _, p := range bad {
		_, _ = fmt.Fprintf(stderr, "site rules: skipped %q: %s\n", p.Rule, p.Message)
	}
	return nil
}

// checkCEL tests site rules without a cluster: a rules file, or one expression
// over one table, against the demo cluster or a fixture bundle. It prints what
// each rule finds, and exits non-zero when a rule cannot be used.
func checkCEL(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("check-cel", flag.ContinueOnError)
	fs.SetOutput(stderr)
	rules := fs.String("rules", "", "a rules file to test")
	expr := fs.String("expr", "", "one expression to test, over --table")
	table := fs.String("table", "vms", "with --expr: the table whose rows the expression reads")
	fixture := fs.String("fixture", "", "read this fixture bundle instead of the demo cluster")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if (*rules == "") == (*expr == "") {
		return errors.New("check-cel needs --rules <file> or --expr <expression>, and not both")
	}
	snap := demo.Snapshot()
	if *fixture != "" {
		b, err := fixtures.ReadFile(*fixture)
		if err != nil {
			return fmt.Errorf("--fixture: %w", err)
		}
		snap = b.Snapshot()
	}
	var set *siterules.Set
	var err error
	if *expr != "" {
		file, merr := yaml.Marshal(map[string]any{"rules": []map[string]string{{
			"id": "expr", "table": *table, "when": *expr, "severity": "info", "message": "{name}",
		}}})
		if merr != nil {
			return merr
		}
		set, err = siterules.Parse(file, siterules.DefaultLimits())
	} else {
		set, err = siterules.Load(*rules)
	}
	if err != nil {
		return err
	}
	return report(set, snap, stdout)
}

// maxShown is how many findings of one rule check-cel lists.
const maxShown = 20

func report(set *siterules.Set, snap *snapshot.Snapshot, w io.Writer) error {
	checks, end := set.Begin()
	for _, c := range checks {
		if c.ID == "SITE" {
			continue
		}
		out := c.Run(health.Input{Snap: snap, Sample: snap.Metrics})
		_, _ = fmt.Fprintf(w, "%s: %d findings\n", c.ID, len(out.Findings))
		for i, f := range out.Findings {
			if i == maxShown {
				_, _ = fmt.Fprintf(w, "  ... and %d more\n", len(out.Findings)-maxShown)
				break
			}
			_, _ = fmt.Fprintf(w, "  %s %s: %s\n", f.Severity, refText(f.Object), f.Message)
		}
		for _, n := range out.Notices {
			_, _ = fmt.Fprintf(w, "  notice: %s\n", n)
		}
	}
	for _, n := range end() {
		_, _ = fmt.Fprintf(w, "notice: %s\n", n)
	}
	for _, p := range set.Problems() {
		_, _ = fmt.Fprintf(w, "SKIPPED %q: %s\n", p.Rule, p.Message)
	}
	if n := len(set.Problems()); n > 0 {
		if n == 1 {
			return fmt.Errorf("%s", set.Problems()[0].Message)
		}
		return fmt.Errorf("%d rules could not be used", n)
	}
	return nil
}

func refText(o health.ObjectRef) string {
	if o.Namespace == "" {
		return o.Name
	}
	return o.Namespace + "/" + o.Name
}
