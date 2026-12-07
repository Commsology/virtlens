package topology

import (
	"fmt"
	"strings"

	"github.com/neil1taylor/virtlens/internal/tables"
)

// forVM draws what one VM depends on: the node it runs on, its disks (a data
// volume, the claim under it and the storage class of the claim), the networks
// its interfaces are on, its instance type and preference, and the secrets, config
// maps and service accounts it mounts. It is built from the VM's own spec and the
// rows of the tables; when the cluster's object graph was read, what it names that
// the spec does not is added (objectGraph).
func (b *builder) forVM(focus string) error {
	if focus == "" {
		return ErrFocusRequired
	}
	ns, name, ok := strings.Cut(focus, "/")
	vm := b.s.VM(ns, name)
	if !ok || ns == "" || name == "" || vm == nil {
		return ErrNotFound
	}
	r, ok := b.require("vms")
	if !ok {
		return nil
	}
	var row *tables.Row
	for i := range r["vms"] {
		if r["vms"][i].ID == focus {
			row = &r["vms"][i]
		}
	}
	if row == nil {
		return ErrNotFound
	}
	statuses := vmStatuses(r["vms"])
	g := b.g
	g.Title = fmt.Sprintf("What %s depends on", focus)
	self := vmNode(focus, statuses)
	self.Drill = nil
	g.Nodes = append(g.Nodes, self)
	seen := map[string]bool{self.ID: true}
	add := func(from string, n Node, label string) {
		if !seen[n.ID] {
			seen[n.ID] = true
			g.Nodes = append(g.Nodes, n)
		}
		id := from + ">" + n.ID
		for _, e := range g.Edges {
			if e.ID == id {
				return
			}
		}
		g.Edges = append(g.Edges, Edge{ID: id, Source: from, Target: n.ID, Label: label})
	}

	if node := str(row.Cells["node"]); node != "" {
		add(self.ID, Node{ID: "node:" + node, Kind: "node", Label: node, Status: StatusUnknown,
			Link: &Link{Table: "nodes", Filters: []string{filter("name", node)}}}, "runs on")
		b.nodeStatus(node)
	} else {
		b.note("This VM is not running, so it is on no node.")
	}

	pvcs, havePVCs := b.optional("pvcs", "the claims are drawn without their state and storage class")
	dvs, haveDVs := b.optional("dataVolumes", "the data volumes are drawn without their state")
	claims := map[string]tables.Row{}
	for _, c := range pvcs {
		claims[c.ID] = c
	}
	volumes := map[string]tables.Row{}
	for _, d := range dvs {
		volumes[d.ID] = d
	}
	claimNode := func(claimName string) (Node, tables.Row, bool) {
		id := ns + "/" + claimName
		n := Node{ID: "pvc:" + id, Kind: "pvc", Label: id, Status: StatusUnknown, Detail: "not known",
			Link: &Link{Table: "pvcs", Filters: []string{filter("namespace", ns), filter("name", claimName)}}}
		c, found := claims[id]
		if found {
			n.Detail, n.Status = orNotKnown(str(c.Cells["status"])), pvcStatus(str(c.Cells["status"]))
		}
		return n, c, found
	}
	dataVolumeNode := func(dvName string) Node {
		dn := Node{ID: "dv:" + ns + "/" + dvName, Kind: "dataVolume", Label: ns + "/" + dvName, Status: StatusUnknown, Detail: "not known",
			Link: &Link{Table: "dataVolumes", Filters: []string{filter("namespace", ns), filter("name", dvName)}}}
		if d, found := volumes[ns+"/"+dvName]; found {
			dn.Detail, dn.Status = orNotKnown(str(d.Cells["phase"])), dataVolumeStatus(str(d.Cells["phase"]))
		}
		return dn
	}
	claim := func(from, claimName, label string) {
		n, c, found := claimNode(claimName)
		add(from, n, label)
		if class := str(c.Cells["storageClass"]); found && class != "" {
			add(n.ID, Node{ID: "sc:" + class, Kind: "storageClass", Label: class, Status: StatusNeutral,
				Link: &Link{Table: "storageClasses", Filters: []string{filter("name", class)}}}, "class")
		}
	}
	joined := false
	for _, v := range vm.Map("spec", "template", "spec").List("volumes") {
		vol := v.Str("name")
		switch {
		case v.Has("dataVolume"):
			dvName := v.Str("dataVolume", "name")
			dn := dataVolumeNode(dvName)
			add(self.ID, dn, "disk "+vol)
			claim(dn.ID, dvName, "creates (same name)")
			joined = true
		case v.Has("persistentVolumeClaim"):
			claim(self.ID, v.Str("persistentVolumeClaim", "claimName"), "disk "+vol)
		case v.Has("secret"):
			add(self.ID, plain("secret", ns, v.Str("secret", "secretName")), "mounts")
		case v.Has("configMap"):
			add(self.ID, plain("configMap", ns, v.Str("configMap", "name")), "mounts")
		case v.Has("serviceAccount"):
			add(self.ID, plain("serviceAccount", ns, v.Str("serviceAccount", "serviceAccountName")), "uses")
		case v.Has("containerDisk"):
			add(self.ID, Node{ID: "image:" + v.Str("containerDisk", "image"), Kind: "containerDisk", Label: v.Str("containerDisk", "image"),
				Status: StatusNeutral, Detail: "container disk"}, "disk "+vol)
		}
	}
	if joined {
		b.note("A data volume is joined to the claim of the same name: the cluster names the claim after its data volume, and this is inferred from the name, not read from a reference.")
	}
	if !havePVCs || !haveDVs {
		b.note("Claims or data volumes that could not be read are drawn as not known.")
	}

	nics, haveNICs := b.optional("nics", "the networks are not drawn")
	if haveNICs {
		for _, c := range nics {
			if str(c.Cells["namespace"]) != ns || str(c.Cells["vm"]) != name {
				continue
			}
			key := networkKey(c.Cells)
			add(self.ID, Node{ID: "net:" + key, Kind: "network", Label: key, Status: StatusNeutral,
				Link: networkLink(key, c.Cells)}, "interface "+str(c.Cells["name"]))
		}
	}

	if it := str(row.Cells["instancetype"]); it != "" {
		add(self.ID, Node{ID: "instancetype:" + it, Kind: "instanceType", Label: it, Status: StatusNeutral, Detail: "instance type",
			Link: &Link{Table: "templates", Filters: []string{filter("name", it)}}}, "sized by")
	}
	if p := str(row.Cells["preference"]); p != "" {
		add(self.ID, Node{ID: "preference:" + p, Kind: "instanceType", Label: p, Status: StatusNeutral, Detail: "preference",
			Link: &Link{Table: "templates", Filters: []string{filter("name", p)}}}, "preference")
	}
	g.TotalObjects = len(g.Nodes)
	b.objectGraph(ns, name, self.ID, seen, add, func(claimName string) Node { n, _, _ := claimNode(claimName); return n }, dataVolumeNode)
	return nil
}

// nodeStatus colours the node the VM runs on from the Nodes table, when it can be read.
func (b *builder) nodeStatus(name string) {
	rows, ok := b.optional("nodes", "the node is drawn without its state")
	if !ok {
		return
	}
	for _, row := range rows {
		if str(row.Cells["name"]) == name {
			for i := range b.g.Nodes {
				if b.g.Nodes[i].ID == "node:"+name {
					b.g.Nodes[i].Status = nodeStatus(str(row.Cells["status"]))
					b.g.Nodes[i].Detail = str(row.Cells["status"])
				}
			}
		}
	}
}

func plain(kind, ns, name string) Node {
	return Node{ID: kind + ":" + ns + "/" + name, Kind: kind, Label: ns + "/" + name, Status: StatusNeutral, Detail: kind}
}
