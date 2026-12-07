package manualgen

import (
	"fmt"
	"strings"
)

func (g *gen) reportPages() error {
	g.section("Reports")
	title, err := fitTitle("Find a VirtLens report and read its cards and lists")
	if err != nil {
		return err
	}
	desc, err := describe("Each VirtLens report has a page that lists its cards, lists and thresholds, and says when a number is not known and why.")
	if err != nil {
		return err
	}
	head, err := g.open(title, desc, GroupReports, g.in.Intros[GroupReports], reportsIndexTerms)
	if err != nil {
		return err
	}
	var idx strings.Builder
	idx.WriteString(head)
	var rows []row
	for _, r := range g.in.Reports {
		rows = append(rows, row{r.Title, fmt.Sprintf("| %s | %s |\n", link(r.Title, ReportSlug(r.ID)), cell(r.What))})
	}
	writeRows(&idx, "Reports", "", "| Report | What it is for |\n| --- | --- |\n", rows)
	idx.WriteString(nextSteps(nextReports, link("Find a VirtLens table and read its columns and sources", tablesPage), nextDash, link("Find a VirtLens command and the flags it takes", cmdPage)))
	if err := g.page(reportsPage, "the reports index", idx.String()); err != nil {
		return err
	}
	for _, r := range g.in.Reports {
		body, err := g.reportPage(r)
		if err != nil {
			return err
		}
		if err := g.page(ReportSlug(r.ID), "report "+r.ID, body); err != nil {
			return err
		}
	}
	return nil
}

func (g *gen) reportPage(r Report) (string, error) {
	if strings.TrimSpace(r.Title) == "" || strings.TrimSpace(r.What) == "" {
		return "", fmt.Errorf("report %s has no title or What", r.ID)
	}
	name := lowerFirst(r.Title)
	title, err := fitTitle(
		"Read the "+name+" report in VirtLens: cards and lists",
		"Read the "+name+" report in VirtLens and its cards",
		"Read the "+name+" report in VirtLens")
	if err != nil {
		return "", fmt.Errorf("report %s: %v", r.ID, err)
	}
	var parts []string
	for _, s := range sentences(r.What) {
		parts = append(parts, text(s))
	}
	parts = append(parts, "This page lists its cards and lists.", "Each one names what it counts.", "Each one says what it counts and when it is not known.", "The rows are in a table with its own page.")
	desc, err := describe(parts...)
	if err != nil { // What has no sentence of the right length to start with
		desc, err = describe("This page describes the " + text(r.Title) + " report of VirtLens: its cards and lists, its thresholds, and when each number is not known.")
	}
	if err != nil {
		return "", fmt.Errorf("report %s: %v", r.ID, err)
	}
	head, err := g.open(title, desc, GroupReports, "", reportTerms(len(r.Thresholds) > 0))
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(head)
	if !strings.HasPrefix(desc, text(r.What)) { // the description already says it
		fmt.Fprintf(&b, "%s\n\n", text(r.What))
	}
	fmt.Fprintf(&b, "The rows of the report are in the table %s, which has its own columns, filters and exports.", link(g.titleOf(r.ID), TableSlug(r.ID)))
	for _, id := range r.Related {
		fmt.Fprintf(&b, " The report also shows the table %s.", link(g.titleOf(id), TableSlug(id)))
	}
	b.WriteString("\n\nA number that rests on things that could not be checked never leads as a count: when none could be checked it is not known and says why, and when some could not, the card says how many are left out. See [what a dash means](not-known.md).\n\n")
	if len(r.Thresholds) > 0 {
		b.WriteString("## Thresholds\n\nThe lines the report draws. The value here is the default of a flag; the page shows the value in force. A line set by the cluster has no default here.\n\n| Line | Default | Set by |\n| --- | --- | --- |\n")
		for _, t := range r.Thresholds {
			val := "read from the cluster"
			if isFlag(t.Flag) {
				val = t.Value
				if t.Unit != "" {
					val += " " + t.Unit
				}
			}
			fmt.Fprintf(&b, "| %s | %s | %s |\n", cell(t.Label), cell(val), flagOrText(t.Flag))
		}
		b.WriteString("\n")
	}
	writeItems(&b, "Cards", "Each card is one number of the report's summary. Where a label names a size or a threshold, it is the label the default settings give.", r.Cards)
	writeItems(&b, "Lists", "Each list is a short list of counts in the report's summary.", r.Lists)
	b.WriteString(nextSteps(link("Find a VirtLens report and read its cards and lists", reportsPage), link("Read the "+lowerFirst(g.titleOf(r.ID))+" table in VirtLens", TableSlug(r.ID)), nextReports, nextExport))
	return b.String(), nil
}

func isFlag(s string) bool { return strings.HasPrefix(s, "--") && !strings.Contains(s, " ") }

// flagOrText is a flag in code, or the text the report gives where the line is not set by a flag.
func flagOrText(s string) string {
	if isFlag(s) {
		return cellCode(s)
	}
	return cell(s)
}

func writeItems(b *strings.Builder, heading, lead string, items []Item) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(b, "## %s\n\n%s\n\n", heading, lead)
	for _, it := range items {
		fmt.Fprintf(b, "### %s\n\n", escapeText(it.Label))
		b.WriteString(bullet("Id:", code(it.ID)))
		b.WriteString(bullet("What it counts:", text(sentence(it.Means))))
		b.WriteString(bullet("When it is not known:", text(sentence(it.Unknown))))
		if it.Unit != "" {
			b.WriteString(bullet("Unit:", text(it.Unit)+"."))
		}
		b.WriteString("\n")
	}
}
