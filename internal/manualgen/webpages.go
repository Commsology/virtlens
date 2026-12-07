package manualgen

import (
	"fmt"
	"regexp"
	"strings"
)

// NavItem is one page of the web interface's side navigation, as web/src/nav.ts lists it: its id, and the kind
// of page it opens (table, report, health, checkups, or other: the pages that need an override).
type NavItem struct{ ID, Kind string }

// Override says which manual page explains a web page that is not a table, a report or the health view, or why no
// page does. Exactly one of Page and Reason is set.
type Override struct {
	Page   string `json:"page,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// WebPage is what slugs.json says of one web page: its manual page, or null and the reason there is none.
type WebPage struct {
	Page   *string `json:"page"`
	Reason string  `json:"reason,omitempty"`
}

var navItem = regexp.MustCompile(`(?:\{ \.\.\.)?item\('([^']+)'(?:, '([^']+)')?\)(?:, (table|report|health|checkups): true)?`)

// ParseNav reads the pages of web/src/nav.ts. Every page there is made by a call of item(label[, id]), and the
// flag after it says which kind of page it opens. It fails when it finds no page or an item with no id.
func ParseNav(src string) ([]NavItem, error) {
	var out []NavItem
	for _, m := range navItem.FindAllStringSubmatch(src, -1) {
		id := m[2]
		if id == "" {
			id = strings.ReplaceAll(strings.ToLower(m[1]), " ", "-")
		}
		kind := m[3]
		if kind == "" {
			kind = "other"
		}
		out = append(out, NavItem{ID: id, Kind: kind})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no page found in the navigation source")
	}
	if n := strings.Count(src, "item("); n > len(out) {
		return nil, fmt.Errorf("the navigation source has %d calls of item and %d were read", n, len(out))
	}
	return out, nil
}

func (g *gen) webPages() (map[string]WebPage, error) {
	out := map[string]WebPage{}
	slug := func(s string) WebPage { return WebPage{Page: &s} }
	have := func(kind string, ok bool, id string) error {
		if !ok {
			return fmt.Errorf("the web page %s opens a %s that the registry does not hold", id, kind)
		}
		return nil
	}
	for _, n := range g.in.Nav {
		if _, dup := out[n.ID]; dup {
			return nil, fmt.Errorf("the web page %s is listed twice in the navigation", n.ID)
		}
		if _, over := g.in.WebOverrides[n.ID]; over && n.Kind != "other" {
			return nil, fmt.Errorf("the web page %s is a %s, whose manual page is derived; it may not have an override", n.ID, n.Kind)
		}
		switch n.Kind {
		case "table":
			if err := have("table", g.hasTable(n.ID), n.ID); err != nil {
				return nil, err
			}
			out[n.ID] = slug(TableSlug(n.ID))
		case "report":
			if err := have("report", g.hasReport(n.ID), n.ID); err != nil {
				return nil, err
			}
			out[n.ID] = slug(ReportSlug(n.ID))
		case "health":
			out[n.ID] = slug(healthPage)
		case "checkups":
			if err := have("table", g.hasTable("checkups"), n.ID); err != nil {
				return nil, err
			}
			out[n.ID] = slug(TableSlug("checkups"))
		default:
			if _, ok := g.in.WebOverrides[n.ID]; !ok {
				return nil, fmt.Errorf("the web page %s has no manual page and no reason for none: add it to the web pages file", n.ID)
			}
		}
	}
	for id, o := range g.in.WebOverrides {
		if _, done := out[id]; done {
			continue
		}
		if (o.Page == "") == (o.Reason == "") {
			return nil, fmt.Errorf("the web page %s must have a page or a reason, and not both", id)
		}
		if o.Page != "" {
			out[id] = slug(o.Page)
		} else {
			out[id] = WebPage{Reason: o.Reason}
		}
	}
	return out, nil
}

func (g *gen) hasTable(id string) bool {
	for _, t := range g.in.Tables {
		if t.ID == id {
			return true
		}
	}
	return false
}

func (g *gen) hasReport(id string) bool {
	for _, r := range g.in.Reports {
		if r.ID == id {
			return true
		}
	}
	return false
}

// pluginPages turns the overrides for the console plugin's pages into slugs.json entries. Each must have a
// manual page or a reason, and not both.
func pluginPages(over map[string]Override) (map[string]WebPage, error) {
	out := map[string]WebPage{}
	for id, o := range over {
		if (o.Page == "") == (o.Reason == "") {
			return nil, fmt.Errorf("the plugin page %s must have a page or a reason, and not both", id)
		}
		if o.Page != "" {
			p := o.Page
			out[id] = WebPage{Page: &p}
		} else {
			out[id] = WebPage{Reason: o.Reason}
		}
	}
	return out, nil
}
