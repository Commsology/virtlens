package manualgen

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func (g *gen) tablePages() error {
	g.section("Tables")
	title, err := fitTitle("Find a VirtLens table and read its columns and sources")
	if err != nil {
		return err
	}
	desc, err := describe("Each VirtLens table has a page that says what one row is, where the rows come from, and where every column gets its value.")
	if err != nil {
		return err
	}
	idx, err := g.open(title, desc, GroupTables, g.in.Intros[GroupTables], tablesIndexTerms)
	if err != nil {
		return err
	}
	var idxb strings.Builder
	idxb.WriteString(idx)
	var rows []row
	for _, t := range g.in.Tables {
		rows = append(rows, row{t.Title, fmt.Sprintf("| %s | %s | %d |\n", link(t.Title, TableSlug(t.ID)), cell(t.About), len(t.Columns))})
	}
	writeRows(&idxb, "Tables", "", "| Table | What it lists | Columns |\n| --- | --- | --- |\n", rows)
	idxb.WriteString(nextSteps(nextDash, nextSearch, nextViews, link("Reports", reportsPage), link("Command line", cmdPage)))
	if err := g.page(tablesPage, "the tables index", idxb.String()); err != nil {
		return err
	}
	for _, t := range g.in.Tables {
		body, err := g.tablePage(t)
		if err != nil {
			return err
		}
		if err := g.page(TableSlug(t.ID), "table "+t.ID, body); err != nil {
			return err
		}
	}
	return nil
}

func (g *gen) titleOf(id string) string {
	for _, t := range g.in.Tables {
		if t.ID == id {
			return t.Title
		}
	}
	return id
}

func (g *gen) tablePage(t tables.Table) (string, error) {
	if strings.TrimSpace(t.Title) == "" || strings.TrimSpace(t.About) == "" {
		return "", fmt.Errorf("table %s has no Title or About", t.ID)
	}
	name := lowerFirst(t.Title)
	title, err := fitTitle(
		"Read the "+name+" table in VirtLens: columns and sources",
		"Read the "+name+" table in VirtLens: every column",
		"Read the "+name+" table in VirtLens")
	if err != nil {
		return "", fmt.Errorf("table %s: %v", t.ID, err)
	}
	var parts []string
	for _, s := range sentences(t.About) {
		parts = append(parts, text(s))
	}
	parts = append(parts, fmt.Sprintf("This page describes all %d columns.", len(t.Columns)), "Each column names its source.", "Each column says where its value comes from.", "It also says what the table shows when it cannot be read.")
	desc, err := describe(parts...)
	if err != nil { // About has no sentence of the right length to start with
		desc, err = describe("This page describes the " + text(t.Title) + " table of VirtLens: what a row is, where the rows come from, and where each column gets its value.")
	}
	if err != nil {
		return "", fmt.Errorf("table %s: %v", t.ID, err)
	}
	head, err := g.open(title, desc, GroupTables, "", tableTerms(t.Needs, tableHasRVTools(t)))
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(head)
	if !strings.HasPrefix(desc, text(t.About)) { // the description already says it
		fmt.Fprintf(&b, "%s\n\n", text(t.About))
	}
	for _, r := range g.in.Reports {
		if r.ID == t.ID {
			fmt.Fprintf(&b, "This is the table of the %s. The report summarises this table in numbers.\n\n", link(r.Title+" report", ReportSlug(r.ID)))
		} else if slices.Contains(r.Related, t.ID) {
			fmt.Fprintf(&b, "This is a second table of the %s.\n\n", link(r.Title+" report", ReportSlug(r.ID)))
		}
	}
	b.WriteString("## Where the rows come from\n\n")
	b.WriteString(rowSource(t))
	if t.RVSheet != "" {
		b.WriteString(bullet("RVTools layout:", fmt.Sprintf("the rows are written to the RVTools sheet %s.", code(t.RVSheet))))
	}
	if t.Totals != nil {
		b.WriteString(bullet("Totals:", totalsText(t)))
	}
	fmt.Fprintf(&b, "\n## When the table is not known\n\nA dash (%s) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:\n\n", code("–"))
	states, partial, err := stateTexts(t)
	if err != nil {
		return "", err
	}
	b.WriteString(states)
	fmt.Fprintf(&b, "\nWith several clusters, a table read across them has a first column, **%s**: %s\n\n", text(tables.ClusterColumn().Label), text(tables.ClusterColumn().Help))
	b.WriteString(partial)
	b.WriteString("## Columns\n\n")
	labels := columnLabels(t)
	for i, c := range t.Columns {
		if err := g.column(&b, t, c, labels[i]); err != nil {
			return "", err
		}
	}
	b.WriteString(g.tableNextSteps(t))
	return b.String(), nil
}

func rowSource(t tables.Table) string {
	var b strings.Builder
	switch {
	case t.Needs == "":
		b.WriteString(bullet("Rows:", "made from results over several kinds of object, not from one list. Each column gives its own source."))
	case len(t.Also) == 0:
		b.WriteString(bullet("Rows:", fmt.Sprintf("one per object listed from %s, read with your own token. You need the right to list it.", code(t.Needs))))
	default:
		b.WriteString(bullet("Rows:", fmt.Sprintf("listed from %s, and from %s, read with your own token. You need the right to list at least one of them.", code(t.Needs), listCode(t.Also))))
	}
	for _, o := range t.Optional {
		b.WriteString(bullet("Better with:", fmt.Sprintf("%s. Without the right to list it, the table is partly shown: %s.", code(o.Resource), text(o.Instead))))
	}
	return b.String()
}

func listCode(ids []string) string {
	q := make([]string, len(ids))
	for i, id := range ids {
		q[i] = code(id)
	}
	switch len(q) {
	case 1:
		return q[0]
	}
	return strings.Join(q[:len(q)-1], ", ") + " and " + q[len(q)-1]
}

func totalsText(t tables.Table) string {
	d := t.Totals
	label := func(key string) string {
		if c, ok := t.Column(key); ok {
			return text(c.Label)
		}
		return code(key)
	}
	var by []string
	for _, k := range d.By {
		by = append(by, label(k))
	}
	s := fmt.Sprintf("the table adds up the column %s, grouped by %s.", label(d.Sum), strings.Join(by, " or "))
	if d.OnlyColumn != "" {
		s += fmt.Sprintf(" Only rows whose %s is %s are added; the others are listed but not counted.", label(d.OnlyColumn), code(d.OnlyValue))
	}
	if d.FreesColumn != "" {
		s += fmt.Sprintf(" The total of what deleting would free counts the rows whose %s is %s.", label(d.FreesColumn), code(d.FreesValue))
	}
	return s
}

// stateTexts is what the table's own State says when its resources are not served, are refused, or an optional
// one is refused. It calls Table.State, so the sentences are the ones the application shows.
func stateTexts(t tables.Table) (string, string, error) {
	var b strings.Builder
	if t.Needs == "" {
		b.WriteString(bullet("Not built from one resource:", "the table has no single resource that can be missing. Its note, when it has one, says what could not be read."))
		return b.String(), "", nil
	}
	needs := append([]string{t.Needs}, t.Also...)
	missing := &snapshot.Snapshot{Missing: needs, Scope: snapshot.Scope{FullRead: true}}
	b.WriteString(bullet("The cluster does not serve it:", text(t.State(missing).Message)))
	var refusals []snapshot.Refusal
	for _, n := range needs {
		refusals = append(refusals, snapshot.Refusal{Resource: n, Verb: "list"})
	}
	refused := &snapshot.Snapshot{Scope: snapshot.Scope{FullRead: true, Refusals: refusals}}
	b.WriteString(bullet("Your rights do not allow listing it:", text(t.State(refused).Message)))
	var partial strings.Builder
	for _, o := range t.Optional {
		part := &snapshot.Snapshot{Scope: snapshot.Scope{FullRead: true, Refusals: []snapshot.Refusal{{Resource: o.Resource, Verb: "list"}}}}
		st := t.State(part)
		if st.Kind != tables.StatePartial {
			return "", "", fmt.Errorf("table %s: refusing %s did not make it partial (%s)", t.ID, o.Resource, st.Kind)
		}
		fmt.Fprintf(&partial, "### When your rights do not allow listing %s\n\n%s\n\n", code(o.Resource), text(st.Message))
	}
	return b.String(), partial.String(), nil
}

// columnLabels are the headings of the columns: the label, with the key added to every one of two columns that
// share a label, so no two headings of a page are alike.
func columnLabels(t tables.Table) []string {
	count := map[string]int{}
	for _, c := range t.Columns {
		count[c.Label]++
	}
	out := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		out[i] = c.Label
		if count[c.Label] > 1 {
			out[i] = c.Label + " (" + c.Key + ")"
		}
	}
	return out
}

func (g *gen) column(b *strings.Builder, t tables.Table, c tables.Column, heading string) error {
	for what, v := range map[string]string{"Label": c.Label, "Help": c.Help, "Source": c.Source, "Unknown": c.Unknown} {
		if strings.TrimSpace(v) == "" {
			return fmt.Errorf("table %s, column %s has no %s", t.ID, c.Key, what)
		}
	}
	fmt.Fprintf(b, "### %s\n\n%s\n\n", escapeText(heading), text(sentence(c.Help)))
	b.WriteString(bullet("Key:", code(c.Key)))
	b.WriteString(bullet("Where the value comes from:", text(sentence(c.Source))))
	b.WriteString(bullet("When the cell is a dash:", text(sentence(c.Unknown))))
	b.WriteString(bullet("Type:", typeText(c)))
	if c.LinkTable != "" {
		col := c.LinkColumn
		if lc, ok := lookupColumn(g.in.Tables, c.LinkTable, c.LinkColumn); ok {
			col = lc.Label
		}
		b.WriteString(bullet("Opens:", fmt.Sprintf("the %s table, filtered to rows whose %s equals the cell.", link(g.titleOf(c.LinkTable), TableSlug(c.LinkTable)), text(col))))
	}
	if c.LinkKindColumn != "" {
		b.WriteString(bullet("Opens:", fmt.Sprintf("the table that lists the kind of object named in the %s column, when a table lists that kind. %s", text(labelOf(t, c.LinkKindColumn)), kindsText(g))))
	}
	if c.LowerBoundColumn != "" {
		b.WriteString(bullet("Lower bound:", fmt.Sprintf("when the %s column has a value, this value is only a lower bound. It is shown as N+, and the help text of that column is the reason.", text(labelOf(t, c.LowerBoundColumn)))))
	}
	b.WriteString(bullet("Filter:", filterText(c.Filter)))
	b.WriteString(bullet("Sort:", yesNo(c.Sort)))
	b.WriteString(bullet("Shown by default:", yesNo(c.Default)))
	b.WriteString(bullet("Global search:", searchText(c.Search)))
	b.WriteString(bullet("Export:", exportText(c)))
	b.WriteString("\n")
	return nil
}

func labelOf(t tables.Table, key string) string {
	if c, ok := t.Column(key); ok {
		return c.Label
	}
	return key
}

func lookupColumn(all []tables.Table, table, key string) (tables.Column, bool) {
	for _, t := range all {
		if t.ID == table {
			return t.Column(key)
		}
	}
	return tables.Column{}, false
}

func kindsText(g *gen) string {
	kinds := tables.LinkKinds()
	names := make([]string, 0, len(kinds))
	for k := range kinds {
		names = append(names, k)
	}
	sort.Strings(names)
	var parts []string
	for _, k := range names {
		parts = append(parts, fmt.Sprintf("%s opens %s", code(k), link(g.titleOf(kinds[k].Table), TableSlug(kinds[k].Table))))
	}
	return "A kind no table lists opens nothing. " + strings.Join(parts, "; ") + "."
}

func yesNo(v bool) string {
	if v {
		return "yes."
	}
	return "no."
}

func typeText(c tables.Column) string {
	s := map[tables.ColType]string{
		tables.TypeString:   "text.",
		tables.TypeInt:      "whole number.",
		tables.TypeBytes:    "size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.",
		tables.TypeBadge:    "label with a fixed set of values, shown as a coloured tag.",
		tables.TypeCores:    "number of cores, kept as whole millicores, so 95500 is 95.5 cores. A CSV file holds the decimal.",
		tables.TypeRatio:    "decimal number, kept as whole hundredths, so 320 is 3.2. A CSV file holds the decimal.",
		tables.TypeLink:     "text that names an object of another table.",
		tables.TypeURL:      "web address.",
		tables.TypeTime:     "date and time.",
		tables.TypeDuration: "length of time in seconds.",
	}[c.Type]
	if s == "" {
		s = string(c.Type) + "."
	}
	return s
}

func filterText(k tables.FilterKind) string {
	switch k {
	case tables.FilterEnum:
		return "equals, or is one of. The filter panel shows a count for each value."
	case tables.FilterText:
		return "equals, is one of, or contains."
	case tables.FilterRange:
		return "equals, at least, or at most."
	}
	return "none."
}

func searchText(k tables.SearchKind) string {
	switch k {
	case tables.SearchText:
		return "searched as text, anywhere in the cell, ignoring case."
	case tables.SearchLabels:
		return "searched as labels: each key=value pair is matched on its own."
	case tables.SearchIP:
		return "searched as an IP address, from the start of each address."
	case tables.SearchMAC:
		return "searched as a MAC address, whatever separates the digits."
	}
	return "not searched."
}

func exportText(c tables.Column) string {
	s := fmt.Sprintf("a CSV file and a workbook sheet hold it under the heading %s.", code(tables.HeaderOf(c)))
	if c.RVToolsName != "" {
		s += fmt.Sprintf(" The RVTools layout writes it as %s.", code(c.RVToolsName))
	}
	return s
}

func tableHasRVTools(t tables.Table) bool {
	if t.RVSheet != "" {
		return true
	}
	for _, c := range t.Columns {
		if c.RVToolsName != "" {
			return true
		}
	}
	return false
}

// tableNextSteps closes a table page: the table list, the report the table belongs to, and the pages that say what
// to do with a table.
func (g *gen) tableNextSteps(t tables.Table) string {
	links := []string{link("Find a VirtLens table and read its columns and sources", tablesPage)}
	for _, r := range g.in.Reports {
		if r.ID == t.ID || slices.Contains(r.Related, t.ID) {
			links = append(links, link("Read the "+lowerFirst(r.Title)+" report in VirtLens", ReportSlug(r.ID)))
		}
	}
	return nextSteps(append(links, nextSearch, nextViews, nextDashCauses, nextExport)...)
}
