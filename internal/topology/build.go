package topology

import (
	"fmt"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/objectgraph"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

type builder struct {
	s *snapshot.Snapshot
	g *Graph
	// graph is what reading the cluster's object graph of the focus VM ended in; nil when it was not asked for.
	graph *objectgraph.Result
	// emptyClasses says the overview draws storage classes that have no claims.
	emptyClasses bool
}

// Option changes what Build is given beyond the snapshot.
type Option func(*builder)

// WithEmptyStorageClasses makes the overview draw the storage classes that have no
// claims, which it leaves out otherwise.
func WithEmptyStorageClasses() Option { return func(b *builder) { b.emptyClasses = true } }

// WithObjectGraph gives the VM view the outcome of reading the focus VM's object
// graph from the cluster. Without it the view says the graph was not read.
func WithObjectGraph(r *objectgraph.Result) Option { return func(b *builder) { b.graph = r } }

// Build is the graph of one view, from the rows of the caller's own snapshot.
// focus names one hub (a node, storage class, namespace or network) or, for the
// VM view, the VM as namespace/name; group opens one group inside a focus.
func Build(s *snapshot.Snapshot, view, focus, group string, opts ...Option) (*Graph, error) {
	g := &Graph{View: view, Focus: focus, Group: group, State: "ok", Notes: []string{}, Nodes: []Node{}, Edges: []Edge{}}
	b := &builder{s: s, g: g}
	for _, o := range opts {
		o(b)
	}
	if group != "" && focus == "" {
		return nil, ErrGroupNeedsFocus
	}
	var err error
	switch view {
	case Overview:
		b.overview()
	case ByNode:
		err = b.byNode(focus, group)
	case ByStorage:
		err = b.byStorage(focus, group)
	case ByNS:
		err = b.byNamespace(focus, group)
	case ByNetwork:
		err = b.byNetwork(focus, group)
	case ForVM:
		err = b.forVM(focus)
	default:
		return nil, ErrUnknownView
	}
	if err != nil {
		return nil, err
	}
	return g, nil
}

func (b *builder) note(format string, a ...any) {
	b.g.Notes = append(b.g.Notes, fmt.Sprintf(format, a...))
}

// require reads the rows of tables the view cannot do without. When one cannot
// be read the graph is empty and says why, never a graph with the object left out.
func (b *builder) require(ids ...string) (map[string][]tables.Row, bool) {
	out := map[string][]tables.Row{}
	for _, id := range ids {
		t, _ := tables.Get(id)
		st := t.State(b.s)
		if st.Kind == tables.StateRefused || st.Kind == tables.StateNotInstalled {
			b.g.State, b.g.Message = st.Kind, fmt.Sprintf("The %s table cannot be read, so this view cannot be drawn. %s", t.Title, st.Message)
			return nil, false
		}
		if st.Kind == tables.StatePartial {
			b.note("%s", st.Message)
		}
		out[id] = t.Rows(b.s)
	}
	return out, true
}

// optional reads a table the view is better for; when it cannot be read, a note says so.
func (b *builder) optional(id, instead string) ([]tables.Row, bool) {
	t, _ := tables.Get(id)
	st := t.State(b.s)
	if st.Kind == tables.StateRefused || st.Kind == tables.StateNotInstalled {
		b.note("The %s table cannot be read, so %s. %s", t.Title, instead, st.Message)
		return nil, false
	}
	return t.Rows(b.s), true
}

func str(c tables.Cell) string {
	s, _ := c.(string)
	return s
}

func vmStatuses(rows []tables.Row) map[string]string {
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.ID] = str(r.Cells["status"])
	}
	return out
}

func vmNode(id string, statuses map[string]string) Node {
	ns, name, _ := strings.Cut(id, "/")
	status, known := statuses[id]
	detail := status
	if !known || status == "" {
		detail = "not known"
	}
	return Node{ID: "vm:" + id, Kind: "vm", Label: id, Detail: detail, Status: vmStatus(status), Drill: &Drill{View: ForVM, Focus: id},
		Link: &Link{Table: "vms", Filters: []string{filter("namespace", ns), filter("name", name)}}}
}

func (t *tree) pick(focus, group string) error {
	if focus == "" {
		return nil
	}
	for _, h := range t.hubs {
		if h.key == focus {
			t.hubs = []*hub{h}
			if group != "" {
				var keep []unit
				for _, u := range h.units {
					if u.group == group {
						keep = append(keep, u)
					}
				}
				h.units = keep
			}
			return nil
		}
	}
	return ErrNotFound
}

// detail sets each hub's count line from the units it holds before any are filtered away.
func (t *tree) detail(h *hub, n int) { h.node.Detail = fmt.Sprintf("%d %s", n, t.noun) }

func (b *builder) byNode(focus, group string) error {
	r, ok := b.require("nodes", "vms")
	if !ok {
		return nil
	}
	statuses := vmStatuses(r["vms"])
	t := &tree{view: ByNode, noun: "VMs", hubNoun: "nodes", hubTable: "nodes"}
	by := map[string]*hub{}
	for _, row := range r["nodes"] {
		name := str(row.Cells["name"])
		h := &hub{key: name, node: Node{ID: "node:" + name, Kind: "node", Label: name, Status: nodeStatus(str(row.Cells["status"])),
			Link: &Link{Table: "nodes", Filters: []string{filter("name", name)}}, Drill: &Drill{View: ByNode, Focus: name}}}
		by[name] = h
		t.hubs = append(t.hubs, h)
	}
	unplaced := 0
	for _, row := range r["vms"] {
		name := str(row.Cells["node"])
		if name == "" {
			unplaced++
			continue
		}
		h := by[name]
		if h == nil {
			h = &hub{key: name, node: Node{ID: "node:" + name, Kind: "node", Label: name, Status: StatusUnknown,
				Link: &Link{Table: "nodes", Filters: []string{filter("name", name)}}, Drill: &Drill{View: ByNode, Focus: name}}}
			by[name] = h
			t.hubs = append(t.hubs, h)
		}
		h.units = append(h.units, unit{group: str(row.Cells["namespace"]), nodes: []Node{vmNode(row.ID, statuses)}})
	}
	for _, h := range t.hubs {
		t.detail(h, len(h.units))
	}
	if unplaced > 0 {
		b.note("%d VMs are not on a node (stopped, or not placed yet), so this view does not draw them.", unplaced)
	}
	t.groupLink = func(h *hub, g string) *Link {
		return &Link{Table: "vms", Filters: []string{filter("node", h.key), filter("namespace", g)}}
	}
	t.allLink = func(h *hub, g string) *Link {
		f := []string{filter("node", h.key)}
		if g != "" {
			f = append(f, filter("namespace", g))
		}
		return &Link{Table: "vms", Filters: f}
	}
	return b.draw(t, "Nodes and the VMs on them", "Node %s and the VMs on it", focus, group)
}

func (b *builder) draw(t *tree, title, focusTitle, focus, group string) error {
	sort.SliceStable(t.hubs, func(i, j int) bool { return t.hubs[i].key < t.hubs[j].key })
	if err := t.pick(focus, group); err != nil {
		return err
	}
	b.g.Title = title
	if focus != "" {
		b.g.Title = fmt.Sprintf(focusTitle, focus)
	}
	t.emit(b.g, group)
	return nil
}

func (b *builder) byStorage(focus, group string) error {
	r, ok := b.require("storageClasses", "pvcs", "vms")
	if !ok {
		return nil
	}
	statuses := vmStatuses(r["vms"])
	t := &tree{view: ByStorage, noun: "claims", hubNoun: "storage classes", hubTable: "storageClasses"}
	by := map[string]*hub{}
	newHub := func(name string) *hub {
		h := &hub{key: name, node: Node{ID: "sc:" + name, Kind: "storageClass", Label: name, Status: StatusNeutral,
			Link: &Link{Table: "storageClasses", Filters: []string{filter("name", name)}}, Drill: &Drill{View: ByStorage, Focus: name}}}
		by[name] = h
		t.hubs = append(t.hubs, h)
		return h
	}
	for _, row := range r["storageClasses"] {
		newHub(str(row.Cells["name"]))
	}
	noClass := 0
	for _, row := range r["pvcs"] {
		class := str(row.Cells["storageClass"])
		if class == "" {
			noClass++
			continue
		}
		h := by[class]
		if h == nil {
			h = newHub(class)
		}
		ns := str(row.Cells["namespace"])
		nodes := []Node{{ID: "pvc:" + row.ID, Kind: "pvc", Label: row.ID, Detail: orNotKnown(str(row.Cells["status"])), Status: pvcStatus(str(row.Cells["status"])),
			Link: &Link{Table: "pvcs", Filters: []string{filter("namespace", ns), filter("name", str(row.Cells["name"]))}}}}
		if vm := str(row.Cells["vm"]); vm != "" {
			nodes = append(nodes, vmNode(ns+"/"+vm, statuses))
		}
		h.units = append(h.units, unit{group: ns, nodes: nodes})
	}
	for _, h := range t.hubs {
		t.detail(h, len(h.units))
	}
	if noClass > 0 {
		b.note("%d claims name no storage class, so this view does not draw them.", noClass)
	}
	t.groupLink = func(h *hub, g string) *Link {
		return &Link{Table: "pvcs", Filters: []string{filter("storageClass", h.key), filter("namespace", g)}}
	}
	t.allLink = func(h *hub, g string) *Link {
		f := []string{filter("storageClass", h.key)}
		if g != "" {
			f = append(f, filter("namespace", g))
		}
		return &Link{Table: "pvcs", Filters: f}
	}
	return b.draw(t, "Storage classes, their claims and the VMs that use them", "Storage class %s, its claims and their VMs", focus, group)
}

func orNotKnown(s string) string {
	if s == "" {
		return "not known"
	}
	return s
}

const statusNotKnown = "Status not known"

func (b *builder) byNamespace(focus, group string) error {
	r, ok := b.require("vms")
	if !ok {
		return nil
	}
	statuses := vmStatuses(r["vms"])
	t := &tree{view: ByNS, noun: "VMs", hubNoun: "namespaces", hubTable: "vms"}
	by := map[string]*hub{}
	for _, row := range r["vms"] {
		ns := str(row.Cells["namespace"])
		h := by[ns]
		if h == nil {
			h = &hub{key: ns, node: Node{ID: "ns:" + ns, Kind: "namespace", Label: ns, Status: StatusNeutral,
				Link: &Link{Table: "vms", Filters: []string{filter("namespace", ns)}}, Drill: &Drill{View: ByNS, Focus: ns}}}
			by[ns] = h
			t.hubs = append(t.hubs, h)
		}
		g := orDefault(str(row.Cells["status"]), statusNotKnown)
		h.units = append(h.units, unit{group: g, nodes: []Node{vmNode(row.ID, statuses)}})
	}
	for _, h := range t.hubs {
		t.detail(h, len(h.units))
	}
	t.groupLink = func(h *hub, g string) *Link {
		if g == statusNotKnown {
			return nil
		}
		return &Link{Table: "vms", Filters: []string{filter("namespace", h.key), filter("status", g)}}
	}
	t.allLink = func(h *hub, g string) *Link {
		f := []string{filter("namespace", h.key)}
		if g != "" && g != statusNotKnown {
			f = append(f, filter("status", g))
		}
		return &Link{Table: "vms", Filters: f}
	}
	return b.draw(t, "Namespaces and their VMs", "Namespace %s and its VMs", focus, group)
}

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

// networkKey names the network a NIC is on: its attachment, else the kind of network it says.
func networkKey(c map[string]tables.Cell) string {
	if nad := str(c["nad"]); nad != "" {
		return nad
	}
	return orDefault(str(c["network"]), "Network not known")
}

func networkLink(key string, c map[string]tables.Cell, extra ...string) *Link {
	var f []string
	switch {
	case str(c["nad"]) != "":
		f = []string{filter("nad", key)}
	case str(c["network"]) != "":
		f = []string{filter("network", key)}
	}
	return &Link{Table: "nics", Filters: append(f, extra...)}
}

func (b *builder) byNetwork(focus, group string) error {
	r, ok := b.require("nics", "vms")
	if !ok {
		return nil
	}
	statuses := vmStatuses(r["vms"])
	t := &tree{view: ByNetwork, noun: "VMs", hubNoun: "networks", hubTable: "networks"}
	by := map[string]*hub{}
	cells := map[string]map[string]tables.Cell{}
	seen := map[string]bool{}
	for _, row := range r["nics"] {
		key := networkKey(row.Cells)
		ns, vm := str(row.Cells["namespace"]), str(row.Cells["vm"])
		h := by[key]
		if h == nil {
			h = &hub{key: key, node: Node{ID: "net:" + key, Kind: "network", Label: key, Status: StatusNeutral,
				Link: networkLink(key, row.Cells), Drill: &Drill{View: ByNetwork, Focus: key}}}
			by[key] = h
			cells[key] = row.Cells
			t.hubs = append(t.hubs, h)
		}
		if seen[key+"|"+ns+"/"+vm] {
			continue
		}
		seen[key+"|"+ns+"/"+vm] = true
		h.units = append(h.units, unit{group: ns, nodes: []Node{vmNode(ns+"/"+vm, statuses)}})
	}
	for _, h := range t.hubs {
		t.detail(h, len(h.units))
	}
	t.groupLink = func(h *hub, g string) *Link { return networkLink(h.key, cells[h.key], filter("namespace", g)) }
	t.allLink = func(h *hub, g string) *Link {
		if g == "" {
			return networkLink(h.key, cells[h.key])
		}
		return networkLink(h.key, cells[h.key], filter("namespace", g))
	}
	b.note("A link from this view opens the Network interfaces table, which lists one row for each interface, so a VM with two interfaces on one network is two rows.")
	return b.draw(t, "Networks and the VMs on them", "Network %s and its VMs", focus, group)
}
