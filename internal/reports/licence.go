package reports

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

const hyperThreadingLabel = "feature.node.kubernetes.io/cpu-hardware_multithreading"

func licenceTable() tables.Table {
	const counted = " Counts the VMs placed on the node that you can read."
	return tables.Table{
		ID:    Licence,
		Title: "Licence counts",
		About: "One row is one node. The table counts the physical cores of the node and the VMs placed on it, with the Windows and Red Hat Enterprise Linux guests, as the numbers a licence count starts from. It is a count only and makes no statement about licences needed.",
		Columns: []tables.Column{
			{Key: "node", Label: "Node", Type: tables.TypeLink, Default: true, Filter: tables.FilterText, Sort: true,
				LinkTable: "nodes", LinkColumn: "name", Help: "Opens the node in the Nodes table.",
				Source: "The name of the node (the Nodes table).", Unknown: "Never. Every node has a name."},
			{Key: "sockets", Label: "Sockets", Type: tables.TypeInt, Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "Physical CPU sockets. No source VirtLens may use gives this number, so it is not known on any node.",
				Source: "The sockets column of the Nodes table. No source VirtLens may use gives a socket count, so the Nodes table leaves it empty.", Unknown: "Always empty (shown as a dash): the socket count is not known on any node."},
			{Key: "cores", Label: "Physical cores", Type: tables.TypeInt, Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "Physical cores on the whole node, as the Nodes table works them out: only for a bare metal profile whose name gives its logical processors, when the node says whether hyper-threading is on. Otherwise not known.",
				Source: "The cores column of the Nodes table: for a bare metal profile whose name gives its logical processors, with the node's hyper-threading label (feature.node.kubernetes.io/cpu-hardware_multithreading) saying whether hyper-threading is on.", Unknown: "A dash when the node is not a bare metal profile that gives its logical processors, or when the node carries no hyper-threading label."},
			{Key: "hyperthreading", Label: "Hyper-threading", Type: tables.TypeBadge, Default: true, Filter: tables.FilterEnum, Sort: true,
				Help:   "The node's own hyper-threading label. Empty when the node carries none.",
				Source: "The label feature.node.kubernetes.io/cpu-hardware_multithreading of the Node: Yes for true, No for false.", Unknown: "A dash when the node carries no such label, or a value other than true or false."},
			{Key: "vms", Label: "VMs", Type: tables.TypeInt, Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "VMs with a running instance on the node." + counted,
				Source: "Count of the rows of the VMs table whose node column is this node (VMs with a running instance on it).", Unknown: "A dash when the VMs could not be read: the user's rights do not allow listing them, or the cluster does not serve them. A count of 0 then would read as no VMs."},
			{Key: "vcpus", Label: "vCPUs", Type: tables.TypeInt, Filter: tables.FilterRange, Sort: true,
				Help:   "Their vCPUs." + counted + " Not known when any of them has no known vCPUs: a total that left one out would read as the whole.",
				Source: "Sum of the vCPUs column of the VMs table over those VMs.", Unknown: "A dash when the VMs could not be read, or when one of those VMs has no known vCPUs."},
			{Key: "windowsVMs", Label: "Windows VMs", Type: tables.TypeInt, Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "VMs whose guest OS is Windows, from the guest agent or else the VM's OS annotation." + counted,
				Source: "Count of those VMs whose guest OS in the VMs table is Windows: the guest agent's prettyName contains windows, or the VM's OS annotation or preference name starts with win or windows followed by a digit or 2k.", Unknown: "A dash when the VMs could not be read: the user's rights do not allow listing them, or the cluster does not serve them. A count of 0 then would read as no VMs."},
			{Key: "windowsVCPUs", Label: "Windows vCPUs", Type: tables.TypeInt, Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "The vCPUs of those VMs." + counted + " Not known when any of them has no known vCPUs.",
				Source: "Sum of the vCPUs column of the VMs table over those Windows VMs.", Unknown: "A dash when the VMs could not be read, or when one of the Windows VMs has no known vCPUs."},
			{Key: "rhelVMs", Label: "RHEL guests", Type: tables.TypeInt, Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "VMs whose guest OS is Red Hat Enterprise Linux." + counted,
				Source: "Count of those VMs whose guest OS in the VMs table is Red Hat Enterprise Linux: the name contains red hat enterprise linux or starts with rhel.", Unknown: "A dash when the VMs could not be read: the user's rights do not allow listing them, or the cluster does not serve them. A count of 0 then would read as no VMs."},
			{Key: "vcpusUnknownVMs", Label: "VMs with no vCPU figure", Type: tables.TypeInt, Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "How many of the VMs on the node have no known vCPUs, which is why the vCPU columns may be empty." + counted,
				Source: "Count of those VMs with no value in the vCPUs column of the VMs table.", Unknown: "A dash when the VMs could not be read: the user's rights do not allow listing them, or the cluster does not serve them. A count of 0 then would read as no VMs."},
			{Key: "osUnknownVMs", Label: "VMs with no guest OS", Type: tables.TypeInt, Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "How many of the VMs on the node have no known guest OS. They are in neither the Windows nor the RHEL count, and may be either." + counted,
				Source: "Count of those VMs with no value in the guest OS column of the VMs table (no guest agent name, no annotation, no preference).", Unknown: "A dash when the VMs could not be read: the user's rights do not allow listing them, or the cluster does not serve them. A count of 0 then would read as no VMs."},
		},
		Needs:    snapshot.ResNodes,
		Optional: []tables.Optional{{Resource: snapshot.ResVMs, Instead: "the VM counts show –"}},
		Rows:     licenceRows,
		Note:     func(s *snapshot.Snapshot) string { return scopeOf(s) },
	}
}

var (
	windowsAnnotation = regexp.MustCompile(`^win(dows)?([0-9]|2k)`)
)

// isWindows says the OS string is Windows: the guest's own name, or the
// annotation's (windows2k22, win10).
func isWindows(os string) bool {
	l := strings.ToLower(os)
	return strings.Contains(l, "windows") || windowsAnnotation.MatchString(l)
}

// isRHEL says the OS string is Red Hat Enterprise Linux: the guest's own name or
// the annotation's (rhel9, rhel.9).
func isRHEL(os string) bool {
	l := strings.ToLower(os)
	return strings.Contains(l, "red hat enterprise linux") || strings.HasPrefix(l, "rhel")
}

func licenceRows(s *snapshot.Snapshot) []tables.Row {
	if s == nil {
		return nil
	}
	nodesTbl, ok := tables.Get("nodes")
	if !ok {
		return nil
	}
	vmsReadable := !s.Refused(snapshot.ResVMs) && !s.IsMissing(snapshot.ResVMs)
	type tally struct {
		vms, vcpus, win, winVCPUs, rhel, noVCPUs, noWinVCPUs, noOS int64
	}
	by := map[string]*tally{}
	for _, r := range vmRows(s) {
		node := str(r.Cells["node"])
		if node == "" {
			continue
		}
		t := by[node]
		if t == nil {
			t = &tally{}
			by[node] = t
		}
		vcpus, haveVCPUs := num(r.Cells["vcpus"])
		os := str(r.Cells["os"])
		t.vms++
		if haveVCPUs {
			t.vcpus += vcpus
		} else {
			t.noVCPUs++
		}
		if os == "" {
			t.noOS++
		}
		if isWindows(os) {
			t.win++
			if haveVCPUs {
				t.winVCPUs += vcpus
			} else {
				t.noWinVCPUs++
			}
		}
		if isRHEL(os) {
			t.rhel++
		}
	}
	labels := map[string]snapshot.Object{}
	for _, n := range s.Nodes() {
		labels[n.Str("metadata", "name")] = n
	}
	var rows []tables.Row
	for _, nr := range nodesTbl.Rows(s) {
		name := nr.ID
		c := map[string]tables.Cell{
			"node": name, "sockets": nr.Cells["sockets"], "cores": nr.Cells["cores"], "hyperthreading": nil,
			"vms": nil, "vcpus": nil, "windowsVMs": nil, "windowsVCPUs": nil, "rhelVMs": nil, "vcpusUnknownVMs": nil, "osUnknownVMs": nil,
		}
		switch labels[name].Str("metadata", "labels", hyperThreadingLabel) {
		case "true":
			c["hyperthreading"] = "Yes"
		case "false":
			c["hyperthreading"] = "No"
		}
		if vmsReadable {
			t := by[name]
			if t == nil {
				t = &tally{}
			}
			c["vms"], c["windowsVMs"], c["rhelVMs"], c["vcpusUnknownVMs"], c["osUnknownVMs"] = t.vms, t.win, t.rhel, t.noVCPUs, t.noOS
			if t.noVCPUs == 0 {
				c["vcpus"] = t.vcpus
			}
			if t.noWinVCPUs == 0 {
				c["windowsVCPUs"] = t.winVCPUs
			}
		}
		rows = append(rows, tables.Row{ID: name, Cells: c})
	}
	return rows
}

func buildLicence(s *snapshot.Snapshot) Report {
	rows := licenceRows(s)
	r := Report{}
	scope := ""
	if n := scopeOf(s); n != "" {
		scope = n
	}
	// Cores and sockets: a total only when every node's is known.
	sumKnown := func(key, id, label, why string) Card {
		var total int64
		missing := 0
		for _, row := range rows {
			if v, ok := num(row.Cells[key]); ok {
				total += v
			} else {
				missing++
			}
		}
		switch {
		case len(rows) == 0:
			return unknownCard(id, label, "There are no nodes to count.")
		case missing > 0:
			return unknownCard(id, label, fmt.Sprintf("%s for %d of %d nodes, so no total is given.", why, missing, len(rows)))
		}
		return Card{ID: id, Label: label, Value: i64(total)}
	}
	cores := sumKnown("cores", "cores", "Physical cores", "Not known")
	if cores.Value == nil && len(rows) > 0 {
		cores.Reason = strings.TrimSpace(cores.Reason) + " The Nodes table says when a node's cores can be worked out."
	}
	sockets := Card{ID: "sockets", Label: "Physical sockets", Reason: "There is no source VirtLens may use for a socket count, on any node."}
	var winAll, winVCPUs, rhelAll, noWinVCPUs, noOS, allVMs int64
	counts := map[string]int64{}
	for _, v := range vmRows(s) {
		allVMs++
		os := str(v.Cells["os"])
		label := os
		if os == "" {
			label = "Not known"
		}
		counts[label]++
		if os == "" {
			noOS++
		}
		if isWindows(os) {
			winAll++
			if str(v.Cells["node"]) != "" {
				if vc, ok := num(v.Cells["vcpus"]); ok {
					winVCPUs += vc
				} else {
					noWinVCPUs++
				}
			}
		}
		if isRHEL(os) {
			rhelAll++
		}
	}
	vmsWhy := vmsUnreadable(s)
	card := func(id, label string, v int64, note string) Card {
		if vmsWhy != "" {
			return unknownCard(id, label, vmsWhy)
		}
		n := note
		if scope != "" {
			n = strings.TrimSpace(n + " In the namespaces you can read.")
		}
		return Card{ID: id, Label: label, Value: i64(v), Note: n}
	}
	noOSNote := ""
	if noOS > 0 {
		noOSNote = plural(int(noOS), "VM has", "VMs have") + " no known guest OS and " + plural(int(noOS), "is", "are") + " in neither count."
	}
	// guest counts rest on the guest OS, which some VMs do not give: the rule of foundCard says how many are left out.
	guest := func(id, label string, v int64, note string) Card {
		c := card(id, label, v, note)
		if c.Value == nil || noOS == 0 {
			return c
		}
		f := foundCard(id, label, int(v), int(allVMs), int(noOS), vmNoun, noOSNote)
		if f.Value == nil {
			return f
		}
		f.Note = strings.TrimSpace(f.Note + " " + strings.TrimSpace(strings.Replace(c.Note, noOSNote, "", 1)))
		return f
	}
	winVCPUsCard := card("windows-vcpus", "vCPUs of Windows VMs placed on nodes", winVCPUs, "Only VMs with a running instance.")
	if vmsWhy == "" && noWinVCPUs > 0 {
		winVCPUsCard = unknownCard("windows-vcpus", "vCPUs of Windows VMs placed on nodes",
			plural(int(noWinVCPUs), "Windows VM has", "Windows VMs have")+" no known vCPUs, so no total is given.")
	}
	r.Summary.Cards = []Card{
		{ID: "nodes", Label: "Nodes", Value: known(len(rows))},
		cores, sockets,
		guest("windows-vms", "Windows VMs", winAll, strings.TrimSpace("Every state, including stopped ones that are on no node. "+noOSNote)),
		winVCPUsCard,
		guest("rhel-vms", "RHEL guests", rhelAll, noOSNote),
	}
	var list []ListRow
	for label, n := range counts {
		list = append(list, ListRow{Label: label, Value: n})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Value != list[j].Value {
			return list[i].Value > list[j].Value
		}
		return list[i].Label < list[j].Label
	})
	if list == nil {
		list = []ListRow{}
	}
	guestOS := List{ID: "guest-os", Title: "Guest operating systems", Rows: list}
	if vmsWhy != "" {
		guestOS.Reason = vmsWhy
	}
	r.Summary.Lists = []List{guestOS}
	r.Notes = []string{"This is a count. It makes no statement about how many licences are needed: that depends on the terms of your agreement."}
	return r
}
