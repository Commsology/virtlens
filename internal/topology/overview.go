package topology

import (
	"fmt"
	"sort"
	"strconv"

	"github.com/neil1taylor/virtlens/internal/tables"
)

// perKind is how many hubs of one kind the overview draws: four kinds, each with
// one "+N more", fit in MaxNodes.
const perKind = MaxNodes/4 - 1

type ovHub struct {
	node  Node
	count int
}

type ovKind struct {
	name, table string
	hubs        map[string]*ovHub
}

func (k *ovKind) hub(key string, make func() Node) *ovHub {
	h := k.hubs[key]
	if h == nil {
		h = &ovHub{node: make()}
		k.hubs[key] = h
	}
	return h
}

// overview draws the namespaces, nodes, storage classes and networks as four
// columns of hubs, with a line from a namespace to each node, storage class and
// network its VMs and claims use, labelled with how many. Each column is
// trimmed to its largest hubs.
func (b *builder) overview() {
	r, ok := b.require("vms")
	if !ok {
		return
	}
	nodes := &ovKind{"nodes", "nodes", map[string]*ovHub{}}
	spaces := &ovKind{"namespaces", "vms", map[string]*ovHub{}}
	classes := &ovKind{"storage classes", "storageClasses", map[string]*ovHub{}}
	nets := &ovKind{"networks", "networks", map[string]*ovHub{}}
	type pair struct{ from, to string }
	weights := map[pair]int{}

	nodeRows, haveNodes := b.optional("nodes", "no node is drawn")
	classRows, haveClasses := b.optional("storageClasses", "no storage class is drawn")
	pvcRows, havePVCs := b.optional("pvcs", "the claims of each namespace are not drawn")
	nicRows, haveNICs := b.optional("nics", "no network is drawn")

	nodeHub := func(name string) *ovHub {
		return nodes.hub(name, func() Node {
			return Node{ID: "node:" + name, Kind: "node", Label: name, Status: StatusUnknown,
				Link: &Link{Table: "nodes", Filters: []string{filter("name", name)}}, Drill: &Drill{View: ByNode, Focus: name}}
		})
	}
	spaceHub := func(ns string) *ovHub {
		return spaces.hub(ns, func() Node {
			return Node{ID: "ns:" + ns, Kind: "namespace", Label: ns, Status: StatusNeutral,
				Link: &Link{Table: "vms", Filters: []string{filter("namespace", ns)}}, Drill: &Drill{View: ByNS, Focus: ns}}
		})
	}
	classHub := func(name string) *ovHub {
		return classes.hub(name, func() Node {
			return Node{ID: "sc:" + name, Kind: "storageClass", Label: name, Status: StatusNeutral,
				Link: &Link{Table: "storageClasses", Filters: []string{filter("name", name)}}, Drill: &Drill{View: ByStorage, Focus: name}}
		})
	}
	netHub := func(key string, c map[string]tables.Cell) *ovHub {
		return nets.hub(key, func() Node {
			return Node{ID: "net:" + key, Kind: "network", Label: key, Status: StatusNeutral,
				Link: networkLink(key, c), Drill: &Drill{View: ByNetwork, Focus: key}}
		})
	}

	if haveNodes {
		for _, row := range nodeRows {
			nodeHub(str(row.Cells["name"])).node.Status = nodeStatus(str(row.Cells["status"]))
		}
	}
	if haveClasses {
		for _, row := range classRows {
			classHub(str(row.Cells["name"]))
		}
	}
	for _, row := range r["vms"] {
		ns := str(row.Cells["namespace"])
		spaceHub(ns).count++
		if haveNodes {
			if n := str(row.Cells["node"]); n != "" {
				nodeHub(n).count++
				weights[pair{"ns:" + ns, "node:" + n}]++
			}
		}
	}
	if havePVCs && haveClasses {
		for _, row := range pvcRows {
			if class := str(row.Cells["storageClass"]); class != "" {
				classHub(class).count++
				weights[pair{"ns:" + str(row.Cells["namespace"]), "sc:" + class}]++
			}
		}
	}
	if haveNICs {
		seen := map[string]bool{}
		for _, row := range nicRows {
			key, ns := networkKey(row.Cells), str(row.Cells["namespace"])
			h := netHub(key, row.Cells)
			if id := key + "|" + ns + "/" + str(row.Cells["vm"]); !seen[id] {
				seen[id] = true
				h.count++
				weights[pair{"ns:" + ns, "net:" + key}]++
			}
		}
	}

	// A class is known to have no claims only when the claims could be read.
	if havePVCs && haveClasses && !b.emptyClasses {
		for key, h := range classes.hubs {
			if h.count == 0 {
				delete(classes.hubs, key)
				b.g.HiddenEmpty++
			}
		}
	}

	kept := map[string]bool{}
	for _, k := range []*ovKind{spaces, nodes, classes, nets} {
		if len(k.hubs) == 0 {
			continue
		}
		list := make([]*ovHub, 0, len(k.hubs))
		for _, h := range k.hubs {
			list = append(list, h)
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].count != list[j].count {
				return list[i].count > list[j].count
			}
			return list[i].node.Label < list[j].node.Label
		})
		b.g.TotalObjects += len(list)
		unit := "VMs"
		if k == classes {
			unit = "claims"
		}
		hidden := 0
		for i, h := range list {
			if i >= perKind {
				hidden++
				continue
			}
			h.node.Detail = fmt.Sprintf("%d %s", h.count, unit)
			kept[h.node.ID] = true
			b.g.Nodes = append(b.g.Nodes, h.node)
		}
		if hidden > 0 {
			b.g.Grouped = true
			b.g.TotalObjects++
			b.g.Nodes = append(b.g.Nodes, Node{ID: "more:" + k.name, Kind: "more", Label: fmt.Sprintf("+%d more %s", hidden, k.name),
				Detail: "not drawn here", Status: StatusUnknown, Count: hidden, Link: &Link{Table: k.table, Filters: []string{}}})
		}
	}
	var edges []Edge
	for p, w := range weights {
		if kept[p.from] && kept[p.to] {
			edges = append(edges, Edge{ID: p.from + ">" + p.to, Source: p.from, Target: p.to, Label: strconv.Itoa(w)})
		}
	}
	sort.Slice(edges, func(i, j int) bool {
		wi, wj := atoi(edges[i].Label), atoi(edges[j].Label)
		if wi != wj {
			return wi > wj
		}
		return edges[i].ID < edges[j].ID
	})
	if len(edges) > maxEdges {
		b.note("%d of the smaller links are not drawn; the %d with the most VMs or claims are.", len(edges)-maxEdges, maxEdges)
		edges = edges[:maxEdges]
	}
	b.g.Edges = append(b.g.Edges, edges...)
	if len(b.g.Edges) == 0 {
		b.g.Edges = []Edge{}
	}
	b.g.Title = "The cluster at a glance"
	b.note("A line joins a namespace to a node, storage class or network that its VMs or claims use, and says how many.")
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
