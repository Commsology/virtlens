package manualgen

import (
	"bufio"
	"fmt"
	"sort"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/health"
	"github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// FromRegistries reads the table registry, the health check registry and the reports. A report is built on
// the demo cluster with the default settings, which gives its cards, lists and thresholds as the page shows
// them; reports.DocOf says what each means. The reports' settings are put back afterwards.
func FromRegistries() (Input, error) {
	prev := reports.Current()
	defer func() { _ = reports.Configure(prev) }()
	if err := reports.Configure(reports.DefaultSettings()); err != nil {
		return Input{}, err
	}
	in := Input{Tables: tables.All(), Checks: health.Checks()}
	snap := demo.Snapshot()
	for _, e := range reports.Index() {
		doc, ok := reports.DocOf(e.ID)
		if !ok {
			return Input{}, fmt.Errorf("report %s has no Doc", e.ID)
		}
		built, ok := reports.Build(snap, e.ID, reports.Rates{})
		if !ok {
			return Input{}, fmt.Errorf("report %s cannot be built", e.ID)
		}
		r := Report{ID: e.ID, Title: e.Title, What: doc.What, Thresholds: built.Thresholds}
		for _, rel := range built.Related {
			r.Related = append(r.Related, rel.ID)
		}
		for _, c := range built.Summary.Cards {
			d, ok := find(doc.Cards, c.ID)
			if !ok {
				return Input{}, fmt.Errorf("report %s: the card %s has no entry in its Doc", e.ID, c.ID)
			}
			r.Cards = append(r.Cards, Item{ID: c.ID, Label: c.Label, Unit: c.Unit, Means: d.Means, Unknown: d.Unknown})
		}
		for _, l := range built.Summary.Lists {
			d, ok := find(doc.Lists, l.ID)
			if !ok {
				return Input{}, fmt.Errorf("report %s: the list %s has no entry in its Doc", e.ID, l.ID)
			}
			r.Lists = append(r.Lists, Item{ID: l.ID, Label: l.Title, Means: d.Means, Unknown: d.Unknown})
		}
		if err := allShown(e.ID, "card", doc.Cards, r.Cards); err != nil {
			return Input{}, err
		}
		if err := allShown(e.ID, "list", doc.Lists, r.Lists); err != nil {
			return Input{}, err
		}
		in.Reports = append(in.Reports, r)
	}
	return in, nil
}

func find(items []reports.ItemDoc, id string) (reports.ItemDoc, bool) {
	for _, i := range items {
		if i.ID == id {
			return i, true
		}
	}
	return reports.ItemDoc{}, false
}

// allShown fails when the Doc has an item the demo report does not show: the page could not give it a label.
func allShown(report, kind string, docs []reports.ItemDoc, shown []Item) error {
	have := map[string]bool{}
	for _, s := range shown {
		have[s.ID] = true
	}
	for _, d := range docs {
		if !have[d.ID] {
			return fmt.Errorf("report %s documents the %s %s, which the report on the demo cluster does not show", report, kind, d.ID)
		}
	}
	return nil
}

// RoutesFromContract reads the operations of the API contract (api/openapi.yaml), in path order.
func RoutesFromContract(path string) ([]Route, error) {
	doc, err := openapi3.NewLoader().LoadFromFile(path)
	if err != nil {
		return nil, err
	}
	var routes []Route
	for p, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			_, signIn := op.Responses.Map()["401"]
			routes = append(routes, Route{Method: method, Path: p, Summary: op.Summary, Description: op.Description, SignIn: signIn})
		}
	}
	sort.Slice(routes, func(i, j int) bool {
		if routes[i].Path != routes[j].Path {
			return routes[i].Path < routes[j].Path
		}
		return routes[i].Method < routes[j].Method
	})
	return routes, nil
}

// ParseFlagHelp reads the text the flag package prints for -h (PrintDefaults) into a command's flags, in the
// order printed, which is alphabetical. It fails on a line it does not understand.
func ParseFlagHelp(command, help string) (Command, error) {
	c := Command{Name: command}
	sc := bufio.NewScanner(strings.NewReader(help))
	var cur *Flag
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "Usage of "):
		case strings.HasPrefix(line, "  -"):
			head, usage, sameLine := strings.Cut(line[3:], "\t")
			name, typ, _ := strings.Cut(head, " ")
			c.Flags = append(c.Flags, Flag{Name: name, Type: typ})
			cur = &c.Flags[len(c.Flags)-1]
			if sameLine {
				setUsage(cur, usage)
				cur = nil
			}
		case strings.HasPrefix(line, "    \t") && cur != nil:
			setUsage(cur, line[5:])
			cur = nil
		case strings.TrimSpace(line) == "":
		default:
			return Command{}, fmt.Errorf("virtlens %s -h: cannot read the line %q", command, line)
		}
	}
	for _, f := range c.Flags {
		if f.Usage == "" {
			return Command{}, fmt.Errorf("virtlens %s: the flag --%s has no usage text", command, f.Name)
		}
	}
	return c, sc.Err()
}

// setUsage splits "usage (default x)": the flag package adds the default in that form at the end.
func setUsage(f *Flag, s string) {
	if i := strings.LastIndex(s, " (default "); i >= 0 && strings.HasSuffix(s, ")") {
		f.Default = strings.Trim(s[i+len(" (default "):len(s)-1], `"`)
		s = s[:i]
	}
	f.Usage = s
}
