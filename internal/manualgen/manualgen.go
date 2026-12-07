// Package manualgen writes the manual's reference pages from the registries: the table registry, the health
// check registry, the reports, the command-line flags and the API contract. Nothing here is a second list of
// anything: a page holds what its registry holds, and a registry entry with no text to print is an error.
//
// The pages are Markdown in docs/manual/reference. A test in cmd/virtlens makes them again and fails when the
// committed files differ; `make manual` rewrites them. Only tests and that make target import this package, so
// it is not in the binary.
package manualgen

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/neil1taylor/virtlens/internal/diagramtext"
	"github.com/neil1taylor/virtlens/internal/health"
	"github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// Group names of the hand-written intro files, one per generated group of pages.
const (
	GroupTables      = "tables"
	GroupReports     = "reports"
	GroupHealth      = "health-checks"
	GroupCommandLine = "command-line"
	GroupAPI         = "api"
)

// Groups lists every group an intro must exist for.
var Groups = []string{GroupTables, GroupReports, GroupHealth, GroupCommandLine, GroupAPI}

// The slugs of the group pages. Every other slug is made by TableSlug, ReportSlug or CommandSlug.
const (
	tablesPage  = "reference-tables"
	reportsPage = "reference-reports"
	healthPage  = "reference-health-checks"
	cmdPage     = "reference-command-line"
	apiPage     = "reference-api"
)

// Marker is the line every generated page carries under its title. A test fails on a page without it.
const Marker = "This page is made from VirtLens's own registries, so it always matches the version that you run."

// Input is everything the pages are made from.
type Input struct {
	Tables   []tables.Table
	Checks   []health.Check
	Reports  []Report
	Routes   []Route
	Commands []Command
	// Nav is the pages of the web interface, from web/src/nav.ts; WebOverrides says, for each page that is not a
	// table, report or the health view, which manual page explains it or why none does.
	Nav          []NavItem
	WebOverrides map[string]Override
	// PluginOverrides says, for each page of the console plugin, which manual page explains it or why none does.
	PluginOverrides map[string]Override
	// Intros is the hand-written text above each group's generated part, by group name. Each is Markdown with
	// no title.
	Intros map[string]string
	// Diagrams is the diagram of each group, by group name, which every page of the group shows.
	Diagrams map[string]Diagram
}

// Diagram is the draw.io diagram a page shows; DiagramFromLayout makes one from the layout file it was built from.
type Diagram = diagramtext.Diagram

// DiagramFromLayout reads a layout file and makes the text of the diagram built from it.
func DiagramFromLayout(slug string, layout []byte) (Diagram, error) {
	return diagramtext.FromLayout(slug, layout)
}

// Report is one report as the page shows it: what a built report holds, and what reports.DocOf says of it.
type Report struct {
	ID, Title, What string
	// Scope is the sentence a limited user sees.
	Thresholds   []reports.Threshold
	Cards, Lists []Item
	// Related are the ids of the report's other tables.
	Related []string
}

// Item is one card or list of a report.
type Item struct{ ID, Label, Unit, Means, Unknown string }

// Route is one operation of the API contract.
type Route struct {
	Method, Path, Summary, Description string
	// SignIn says the contract lists a 401 for it: it needs a signed-in user.
	SignIn bool
}

// Command is one subcommand of virtlens and its flags.
type Command struct {
	Name  string
	Flags []Flag
}

// Flag is one command-line flag as the flag package reports it.
type Flag struct{ Name, Type, Default, Usage string }

// Files holds the generated files by path under docs/manual/reference.
type Files map[string]string

// TableSlug is the page of a table.
func TableSlug(id string) string { return "table-" + kebab(id) }

// ReportSlug is the page of a report.
func ReportSlug(id string) string { return "report-" + kebab(id) }

// CommandSlug is the page of a command.
func CommandSlug(name string) string { return "command-" + kebab(name) }

// CheckAnchor is the heading id of a check on the health checks page.
func CheckAnchor(id string) string { return strings.ToLower(id) }

// kebab turns a camelCase id into lower-case words joined by hyphens: netPolicies is net-policies, drainVMs is
// drain-vms.
func kebab(id string) string {
	var b strings.Builder
	for i, r := range id {
		if r >= 'A' && r <= 'Z' && i > 0 && id[i-1] >= 'a' && id[i-1] <= 'z' {
			b.WriteByte('-')
		}
		b.WriteRune(r)
	}
	return strings.ToLower(b.String())
}

// Generate makes every reference file. It fails, naming the entry, when a registry entry has nothing to print or
// two pages would have one name.
func Generate(in Input) (Files, error) {
	for _, g := range Groups {
		if strings.TrimSpace(in.Intros[g]) == "" {
			return nil, fmt.Errorf("the intro for %q is missing or empty", g)
		}
	}
	for _, group := range Groups {
		if d := in.Diagrams[group]; d.Slug == "" || d.Alt == "" || len(d.Key) == 0 {
			return nil, fmt.Errorf("the diagram for %q is missing or has no alt text or key", group)
		}
	}
	g := &gen{in: in, files: Files{}, slugs: map[string]string{}}
	if err := g.run(); err != nil {
		return nil, err
	}
	return g.files, nil
}

type gen struct {
	in    Input
	files Files
	// slugs maps each slug to what made it, to refuse two pages of one name.
	slugs    map[string]string
	contents strings.Builder
}

// blankRuns is two or more empty lines in a row, which a section that ends with its own blank line and the next
// section's lead-in blank line make.
var blankRuns = regexp.MustCompile(`\n{3,}`)

func (g *gen) page(slug, owner, body string) error {
	if prev, dup := g.slugs[slug]; dup {
		return fmt.Errorf("the page name %q is made by both %s and %s", slug, prev, owner)
	}
	g.slugs[slug] = owner
	body = blankRuns.ReplaceAllString(body, "\n\n")
	body, err := splitLong(slug+".md", body)
	if err != nil {
		return err
	}
	g.files[slug+".md"] = body
	fmt.Fprintf(&g.contents, "%s\n", slug)
	return nil
}

func (g *gen) section(name string) { fmt.Fprintf(&g.contents, "\n# %s\n", name) }

func (g *gen) run() error {
	g.contents.WriteString("# Reference\n")
	steps := []func() error{g.tablePages, g.reportPages, g.healthPage, g.commandPages, g.apiPage}
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	g.files["contents.txt"] = g.contents.String()
	slugs, err := g.slugFile()
	if err != nil {
		return err
	}
	g.files["slugs.json"] = slugs
	return nil
}

// Slugs is what a page of the application reads to link its own help: the page of each table and report, of the
// health checks and their anchors, of each command and of the API. It is written to slugs.json.
type Slugs struct {
	Tables       map[string]string `json:"tables"`
	Reports      map[string]string `json:"reports"`
	HealthChecks HealthSlugs       `json:"healthChecks"`
	CommandLine  CommandSlugs      `json:"commandLine"`
	API          string            `json:"api"`
	// WebPages maps the id of each page of the web interface (the ids of its side navigation, and the pages
	// outside it) to its manual page, or to null and the reason there is none.
	WebPages map[string]WebPage `json:"webPages"`
	// PluginPages is the same for each page of the console plugin: its routes and its tabs on the console's own pages.
	PluginPages map[string]WebPage `json:"pluginPages"`
}

// HealthSlugs is the one page of every check and the heading of each on it.
type HealthSlugs struct {
	Page    string            `json:"page"`
	Anchors map[string]string `json:"anchors"`
}

// CommandSlugs is the page of the command line and the page of each command.
type CommandSlugs struct {
	Page     string            `json:"page"`
	Commands map[string]string `json:"commands"`
}

func (g *gen) slugFile() (string, error) {
	s := Slugs{Tables: map[string]string{}, Reports: map[string]string{}, HealthChecks: HealthSlugs{Page: healthPage, Anchors: map[string]string{}},
		CommandLine: CommandSlugs{Page: cmdPage, Commands: map[string]string{}}, API: apiPage}
	for _, t := range g.in.Tables {
		s.Tables[t.ID] = TableSlug(t.ID)
	}
	for _, r := range g.in.Reports {
		s.Reports[r.ID] = ReportSlug(r.ID)
	}
	for _, c := range g.in.Checks {
		s.HealthChecks.Anchors[c.ID] = CheckAnchor(c.ID)
	}
	for _, c := range g.in.Commands {
		s.CommandLine.Commands[c.Name] = CommandSlug(c.Name)
	}
	web, err := g.webPages()
	if err != nil {
		return "", err
	}
	s.WebPages = web
	if s.PluginPages, err = pluginPages(g.in.PluginOverrides); err != nil {
		return "", err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b) + "\n", nil
}
