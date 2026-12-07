package topology

import (
	"fmt"
	"sort"
	"strings"
)

// A unit is one object under a hub, with the object that hangs below it when
// there is one (a claim and its VM). nodes[0] hangs from the hub, nodes[1] from nodes[0].
type unit struct {
	group string
	nodes []Node
}

// A hub is a box with units under it.
type hub struct {
	node  Node
	key   string // the focus value that opens the view of this hub alone
	units []unit
}

// A tree is a view of hubs and what hangs under them.
type tree struct {
	view     string
	noun     string // what a unit is, in the plural: "VMs", "claims"
	hubNoun  string // what a hub is, in the plural: "nodes"
	hubTable string // the table that lists the hubs
	hubs     []*hub
	// groupLink and allLink say which table rows a group, or all the units of a hub, stand for.
	groupLink func(h *hub, group string) *Link
	allLink   func(h *hub, group string) *Link
	// groupLabel names a group of units; it defaults to the group key.
	groupLabel func(group string) string
}

// item is what is drawn under a hub: one unit, or a group of them.
type item struct {
	nodes  []Node
	weight int
}

func (it item) cost() int { return len(it.nodes) }

func (t *tree) distinct() int {
	seen := map[string]bool{}
	for _, h := range t.hubs {
		seen[h.node.ID] = true
		for _, u := range h.units {
			for _, n := range u.nodes {
				seen[n.ID] = true
			}
		}
	}
	return len(seen)
}

func (t *tree) cost(items map[*hub][]item) int {
	c := len(t.hubs)
	for _, h := range t.hubs {
		for _, it := range items[h] {
			c += it.cost()
		}
	}
	return c
}

// emit draws the tree in at most MaxNodes nodes. The units are drawn one by one
// while they fit. When they do not and no group was asked for, those of one
// group under one hub become one node, so a hub of three hundred VMs in four
// namespaces is four nodes. When even that is too many, each hub gets an equal
// share of the boxes, the largest groups first, and the rest is one "+N more"
// node. A hub that is one of too many is itself replaced by "+N more".
func (t *tree) emit(g *Graph, group string) {
	g.TotalObjects = t.distinct()
	items := map[*hub][]item{}
	for _, h := range t.hubs {
		for _, u := range h.units {
			items[h] = append(items[h], item{nodes: u.nodes, weight: 1})
		}
	}
	hubs := t.hubs
	if t.cost(items) > MaxNodes {
		g.Grouped = true
		if group == "" {
			for _, h := range hubs {
				items[h] = t.grouped(h)
			}
		}
	}
	over := t.cost(items) > MaxNodes
	hiddenHubs := 0
	if over && len(hubs) > MaxNodes/2 {
		sorted := append([]*hub(nil), hubs...)
		sort.SliceStable(sorted, func(i, j int) bool { return len(sorted[i].units) > len(sorted[j].units) })
		hiddenHubs = len(sorted) - (MaxNodes/2 - 1)
		hubs = sorted[:MaxNodes/2-1]
	}
	budget := MaxNodes - len(hubs)
	if hiddenHubs > 0 {
		budget--
	}
	order := append([]*hub(nil), hubs...)
	sort.SliceStable(order, func(i, j int) bool { return cost(items[order[i]]) < cost(items[order[j]]) })
	share := map[*hub]int{}
	left := budget
	for i, h := range order {
		s := left / (len(order) - i)
		if c := cost(items[h]); c < s {
			s = c
		}
		share[h] = s
		left -= s
	}
	seen, edges := map[string]bool{}, map[string]bool{}
	add := func(n Node) {
		if !seen[n.ID] {
			seen[n.ID] = true
			g.Nodes = append(g.Nodes, n)
		}
	}
	join := func(from, to string, label string) {
		id := from + ">" + to
		if !edges[id] {
			edges[id] = true
			g.Edges = append(g.Edges, Edge{ID: id, Source: from, Target: to, Label: label})
		}
	}
	for _, h := range hubs {
		add(h.node)
		list, room := items[h], share[h]
		trim := over && cost(list) > room
		if trim {
			sort.SliceStable(list, func(i, j int) bool { return list[i].weight > list[j].weight })
		}
		used, hidden := 0, 0
		for _, it := range list {
			if trim && used+it.cost() > room-1 {
				hidden += it.weight
				continue
			}
			used += it.cost()
			add(it.nodes[0])
			join(h.node.ID, it.nodes[0].ID, "")
			for k := 1; k < len(it.nodes); k++ {
				add(it.nodes[k])
				join(it.nodes[k-1].ID, it.nodes[k].ID, "")
			}
		}
		if hidden > 0 {
			g.Grouped = true
			more := Node{ID: "more:" + h.node.ID, Kind: "more", Label: fmt.Sprintf("+%d more %s", hidden, t.noun),
				Detail: "not drawn here", Status: StatusUnknown, Count: hidden, Link: t.allLink(h, group)}
			if group == "" {
				more.Drill = &Drill{View: t.view, Focus: h.key}
			}
			add(more)
			join(h.node.ID, more.ID, "")
		}
	}
	if hiddenHubs > 0 {
		add(Node{ID: "more:hubs", Kind: "more", Label: fmt.Sprintf("+%d more %s", hiddenHubs, t.hubNoun), Detail: "not drawn here",
			Status: StatusUnknown, Count: hiddenHubs, Link: &Link{Table: t.hubTable, Filters: []string{}}})
		g.Grouped = true
	}
}

func cost(items []item) int {
	c := 0
	for _, it := range items {
		c += it.cost()
	}
	return c
}

// grouped turns the units of a hub into one node per group that holds more than
// one unit, keeping a lone unit as it is.
func (t *tree) grouped(h *hub) []item {
	by := map[string][]unit{}
	var keys []string
	for _, u := range h.units {
		if _, ok := by[u.group]; !ok {
			keys = append(keys, u.group)
		}
		by[u.group] = append(by[u.group], u)
	}
	sort.Strings(keys)
	var out []item
	for _, k := range keys {
		us := by[k]
		if len(us) == 1 {
			out = append(out, item{nodes: us[0].nodes, weight: 1})
			continue
		}
		status, unknown := StatusOff, 0
		for _, u := range us {
			status = worse(status, u.nodes[0].Status)
			if known(u.nodes[0].Status) == StatusUnknown {
				unknown++
			}
		}
		detail := fmt.Sprintf("%d %s", len(us), t.noun)
		if unknown > 0 {
			detail += fmt.Sprintf(", %d not known", unknown)
		}
		label := k
		if t.groupLabel != nil {
			label = t.groupLabel(k)
		}
		out = append(out, item{weight: len(us), nodes: []Node{{
			ID: "group:" + h.node.ID + "/" + k, Kind: "group", Label: label,
			Detail: detail, Status: status, Count: len(us),
			Link: t.groupLink(h, k), Drill: &Drill{View: t.view, Focus: h.key, Group: k},
		}}})
	}
	return out
}

// filter writes one filter; a comma or backslash in the value is escaped as the table API reads it.
func filter(column, value string) string {
	return column + ":eq:" + strings.NewReplacer(`\`, `\\`, `,`, `\,`).Replace(value)
}
