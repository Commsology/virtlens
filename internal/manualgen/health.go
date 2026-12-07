package manualgen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/neil1taylor/virtlens/internal/health"
)

func (g *gen) healthPage() error {
	g.section("Health checks")
	title, err := fitTitle("Look up a VirtLens health check and how to fix it")
	if err != nil {
		return err
	}
	desc, err := describe("Each VirtLens health check has an entry that says what it looks at, how severe a finding is, when its result is not known and what to do.")
	if err != nil {
		return err
	}
	head, err := g.open(title, desc, GroupHealth, g.in.Intros[GroupHealth], healthTerms)
	if err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString(head)
	var rows []row
	for _, c := range g.in.Checks {
		rows = append(rows, row{c.ID, fmt.Sprintf("| %s | %s | %s | %s |\n", linkAt(c.ID, healthPage, CheckAnchor(c.ID)), cell(c.Title), cell(c.Kind), severities(c))})
	}
	writeRows(&b, "Checks", "", "| Check | What it finds | Kind | Severity |\n| --- | --- | --- | --- |\n", rows)
	ids := map[string]bool{}
	for _, c := range g.in.Checks {
		for what, v := range map[string]string{"What": c.What, "Unknown": c.Unknown, "Fix": c.Fix, "Title": c.Title} {
			if strings.TrimSpace(v) == "" {
				return fmt.Errorf("check %s has no %s", c.ID, what)
			}
		}
		if len(c.Severities) == 0 {
			return fmt.Errorf("check %s declares no severities", c.ID)
		}
		if ids[c.ID] {
			return fmt.Errorf("check %s is registered twice", c.ID)
		}
		ids[c.ID] = true
		fmt.Fprintf(&b, "## %s\n\n%s\n\n", c.ID, text(sentence(c.Title)))
		b.WriteString(bullet("What it checks:", text(sentence(c.What))))
		b.WriteString(bullet("Kind:", text(c.Kind)+"."))
		b.WriteString(bullet("Severity:", severities(c)+"."))
		if len(c.Needs) == 0 {
			b.WriteString(bullet("Needs:", "no resource is a condition for running. The check always runs; what it could not read is under When it is not known."))
		} else {
			b.WriteString(bullet("Needs:", fmt.Sprintf("%s. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.", listCode(c.Needs))))
		}
		b.WriteString(bullet("When it is not known:", text(sentence(c.Unknown))))
		b.WriteString(bullet("What to do:", text(sentence(c.Fix))))
		b.WriteString("\n")
	}
	next := []string{nextHealth, nextRules, nextDashCauses}
	if g.titleOf("findings") != "findings" { // the findings table is in the registry
		next = append(next, link("Read the "+lowerFirst(g.titleOf("findings"))+" table in VirtLens", TableSlug("findings")))
	}
	b.WriteString(nextSteps(next...))
	return g.page(healthPage, "the health checks page", b.String())
}

func severities(c health.Check) string {
	var out []string
	for _, s := range []health.Severity{health.SevError, health.SevWarning, health.SevInfo} {
		if slices.Contains(c.Severities, s) {
			out = append(out, string(s))
		}
	}
	return strings.Join(out, ", ")
}
