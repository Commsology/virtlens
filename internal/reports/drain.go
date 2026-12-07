package reports

import (
	"fmt"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/notknown"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// What a drain does to one instance.
const (
	outMigrates = "Migrates"
	outShuts    = "Shuts down"
	outBlocks   = "Blocks the drain"
	outUnknown  = "Not known"
)

// A node's verdict, worst first.
const (
	verdictBlocked = "Blocked"
	verdictNoRoom  = "No room"
	verdictUnknown = "Not known"
	verdictShuts   = "Shuts VMs down"
	verdictReady   = "Ready"
)

const (
	roomYes       = "Yes"
	roomNo        = "No"
	roomNotNeeded = "Not needed"
)

// outcome is what a drain does to one instance, and why.
type outcome struct{ what, reason, strategy, migratable string }

// evictionOf is the instance's eviction strategy: its own (the cluster default is
// already in it when the VM set none), else its VM's, else the KubeVirt object's.
func evictionOf(s *snapshot.Snapshot, vmi snapshot.Object) string {
	if e := vmi.Str("spec", "evictionStrategy"); e != "" {
		return e
	}
	if vm := s.VM(vmi.Str("metadata", "namespace"), vmi.Str("metadata", "name")); vm != nil {
		if e := vm.Str("spec", "template", "spec", "evictionStrategy"); e != "" {
			return e
		}
	}
	for _, kv := range s.Of(snapshot.ResKubeVirt) {
		if e := kv.Str("spec", "configuration", "evictionStrategy"); e != "" {
			return e
		}
	}
	return ""
}

// migratableOf is the instance's LiveMigratable condition: "Yes", "No" or "" when it
// reports none, with the cluster's own words for why not.
func migratableOf(vmi snapshot.Object) (state, why string) {
	for _, c := range vmi.List("status", "conditions") {
		if c.Str("type") != "LiveMigratable" {
			continue
		}
		why = strings.TrimSpace(c.Str("message"))
		if why == "" {
			why = c.Str("reason")
		}
		switch c.Str("status") {
		case "True":
			return "Yes", ""
		case "False":
			return "No", why
		}
	}
	return "", ""
}

// outcomeOf says what a drain does to the instance. The rules are KubeVirt's
// eviction strategies as its documentation gives them, not seen on a cluster:
// LiveMigrate moves it, and when it cannot move the drain waits for it; LiveMigrateIfPossible
// moves it when it can and shuts it down when it cannot; None shuts it down; External
// leaves the move to another controller and the drain waits.
func outcomeOf(s *snapshot.Snapshot, vmi snapshot.Object) outcome {
	strategy := evictionOf(s, vmi)
	state, why := migratableOf(vmi)
	o := outcome{strategy: strategy, migratable: state}
	cannot := "it cannot be live-migrated"
	if why != "" {
		cannot += ": " + why
	}
	switch strategy {
	case "LiveMigrate", "LiveMigrateIfPossible":
		switch {
		case state == "":
			o.what, o.reason = outUnknown, "Eviction strategy "+strategy+", but the instance reports no LiveMigratable condition, so whether it can move is not known."
		case state == "Yes":
			o.what, o.reason = outMigrates, "Eviction strategy "+strategy+" and it can be live-migrated."
		case strategy == "LiveMigrate":
			o.what, o.reason = outBlocks, "Eviction strategy LiveMigrate, but "+cannot+"."
		default:
			o.what, o.reason = outShuts, "Eviction strategy LiveMigrateIfPossible, but "+cannot+", so it is shut down."
		}
	case "None":
		o.what, o.reason = outShuts, "Eviction strategy None: it is shut down, not moved."
	case "External":
		o.what, o.reason = outBlocks, "Eviction strategy External: the drain waits for another controller to move it."
	case "":
		o.what, o.reason = outUnknown, "The instance sets no eviction strategy and the cluster's default (the KubeVirt object) could not be read."
	default:
		o.what, o.reason = outUnknown, "Eviction strategy "+strategy+" is not one VirtLens knows."
	}
	return o
}

// notChecked is what a drain verdict leaves out, said wherever a verdict is shown.
const notChecked = "PodDisruptionBudgets of other workloads, node selectors and affinity, and draining one node at a time (a second drain later finds less room)"

func drainTable() tables.Table {
	const counted = " Counts the instances on the node that you can read."
	return tables.Table{
		ID:    Drain,
		Title: "Node drain readiness",
		About: "One row is one node. For each node the table works out what a drain would do to the VMs that run on it, whether the other nodes have room for the VMs that would move, and gives a verdict. It is a check made before maintenance, not a drain.",
		Columns: []tables.Column{
			{Key: "node", Label: "Node", Type: tables.TypeLink, Default: true, Filter: tables.FilterText, Sort: true,
				LinkTable: "nodes", LinkColumn: "name", Help: "Opens the node in the Nodes table.",
				Source: "The name column of the Nodes table (metadata.name of the Node).", Unknown: "Never. Every node has a name."},
			{Key: "status", Label: "Status", Type: tables.TypeBadge, Default: true, Filter: tables.FilterEnum, Sort: true,
				Help:   "The node's Ready condition, and whether it is cordoned.",
				Source: "The status column of the Nodes table: the Node's Ready condition and whether it is cordoned.", Unknown: "A dash when the Nodes table has no status for the node."},
			{Key: "vms", Label: "VMs", Type: tables.TypeInt, Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "Instances placed on the node, not finished." + counted + " Not known when the instances were not all read.",
				Source: "Count of the VirtualMachineInstances whose status.nodeName is this node and whose phase is not Succeeded or Failed.", Unknown: "A dash when the running instances (VirtualMachineInstances) could not be read: the user's rights do not allow listing all of them, or the list was refused. A count of 0 then would read as no VMs."},
			{Key: "migrate", Label: "Would migrate", Type: tables.TypeInt, Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "Instances a drain live-migrates: eviction strategy LiveMigrate or LiveMigrateIfPossible, and the cluster says the instance can be live-migrated.",
				Source: "Count of those instances whose outcome is Migrates: eviction strategy LiveMigrate or LiveMigrateIfPossible and a LiveMigratable condition of True on the instance.", Unknown: "A dash when the running instances (VirtualMachineInstances) could not be read: the user's rights do not allow listing all of them, or the list was refused. A count of 0 then would read as no VMs."},
			{Key: "shutdown", Label: "Would shut down", Type: tables.TypeInt, Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "Instances a drain shuts down: eviction strategy None, or LiveMigrateIfPossible on an instance that cannot be live-migrated.",
				Source: "Count of those instances whose outcome is Shuts down: eviction strategy None, or LiveMigrateIfPossible with a LiveMigratable condition of False.", Unknown: "A dash when the running instances (VirtualMachineInstances) could not be read: the user's rights do not allow listing all of them, or the list was refused. A count of 0 then would read as no VMs."},
			{Key: "block", Label: "Would block", Type: tables.TypeInt, Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "Instances the drain waits for and cannot finish with: eviction strategy LiveMigrate on an instance that cannot be live-migrated, or External.",
				Source: "Count of those instances whose outcome is Blocks the drain: eviction strategy LiveMigrate with a LiveMigratable condition of False, or eviction strategy External.", Unknown: "A dash when the running instances (VirtualMachineInstances) could not be read: the user's rights do not allow listing all of them, or the list was refused. A count of 0 then would read as no VMs."},
			{Key: "unknown", Label: "Not known", Type: tables.TypeInt, Filter: tables.FilterRange, Sort: true,
				Help:   "Instances whose eviction strategy or LiveMigratable condition could not be read. A node with any is never called ready.",
				Source: "Count of those instances whose outcome is Not known: no LiveMigratable condition when the strategy needs one, no eviction strategy anywhere, or a strategy VirtLens does not know.", Unknown: "A dash when the running instances (VirtualMachineInstances) could not be read: the user's rights do not allow listing all of them, or the list was refused. A count of 0 then would read as no VMs."},
			{Key: "blockedBy", Label: "Blocked by", Type: tables.TypeString, Default: true, Filter: tables.FilterText, Sort: true,
				Help:   "Each blocking VM, with the reason the cluster gives. Empty when none blocks.",
				Source: "The blocking instances of the node, each as namespace/name and the reason the instance gives, joined with semicolons.", Unknown: "A dash when no instance blocks, and also when the instances could not be read."},
			{Key: "room", Label: "Room elsewhere", Type: tables.TypeBadge, Default: true, Filter: tables.FilterEnum, Sort: true,
				Help:   "Whether the other nodes that take new VMs have the cores and memory for the instances that would migrate, placed one by one, largest memory first, each on the first node with room. A different order can fit where this says No. Not needed when nothing migrates. Not checked: " + notChecked + ". Placement is first-fit and can be pessimistic.",
				Source: "Worked out from the other nodes: those that take new VMs are given the migrating instances one by one, largest memory first, each on the first node with room. Room is the node's allocatable times the CPU ratio setting (memory times the cluster's memory overcommit) less what its instances hold. Not needed when nothing migrates.", Unknown: "A dash when it is not known: the instances could not be read, a migrating instance has no known size, or another node's room is not known and the instances did not fit on the nodes whose room is known."},
			{Key: "verdict", Label: "Verdict", Type: tables.TypeBadge, Default: true, Filter: tables.FilterEnum, Sort: true,
				Help:   "Blocked, else No room, else Not known, else Shuts VMs down, else Ready. Ready is said only when every instance is known and the ones that migrate have room. Not checked: " + notChecked + ".",
				Source: "Rule: Blocked when any instance blocks; else No room; else Not known; else Shuts VMs down; else Ready.", Unknown: "Never. When the answer cannot be reached the verdict is the word Not known, not an empty cell."},
		},
		Needs:    snapshot.ResNodes,
		Optional: []tables.Optional{{Resource: snapshot.ResVMIs, Instead: "the VM counts and the verdict are not known"}, {Resource: snapshot.ResHyperConverged, Instead: "memory is counted at 100 % of allocatable"}},
		Rows:     drainRows,
		Note:     func(s *snapshot.Snapshot) string { return scopeOf(s) },
	}
}

func drainVMsTable() tables.Table {
	return tables.Table{
		ID:    DrainVMs,
		Title: "What a drain does to each VM",
		About: "One row is one running VM instance (a VirtualMachineInstance on a node that has not finished). The table says what a drain of its node would do to it and why, and it lists the facts the answer rests on.",
		Columns: []tables.Column{
			{Key: "vm", Label: "VM", Type: tables.TypeLink, Default: true, Filter: tables.FilterText, Sort: true,
				LinkTable: "vms", LinkColumn: "name", Help: "Opens the VM in the VMs table.",
				Source: "metadata.name of the VirtualMachineInstance.", Unknown: "Never. Every instance has a name."},
			{Key: "namespace", Label: "Namespace", Type: tables.TypeString, Default: true, Filter: tables.FilterEnum, Sort: true, Help: "The namespace the VM is in.",
				Source: "metadata.namespace of the VirtualMachineInstance.", Unknown: "Never. Every instance has a namespace."},
			{Key: "node", Label: "Node", Type: tables.TypeLink, Default: true, Filter: tables.FilterEnum, Sort: true,
				LinkTable: "nodes", LinkColumn: "name", Help: "Opens the node in the Nodes table.",
				Source: "status.nodeName of the VirtualMachineInstance. Instances with no node are not listed.", Unknown: "Never. A row is made only for an instance that has a node."},
			{Key: "outcome", Label: "On drain", Type: tables.TypeBadge, Default: true, Filter: tables.FilterEnum, Sort: true,
				Help:   "Migrates, Shuts down, Blocks the drain, or Not known.",
				Source: "Rule: the instance's eviction strategy and LiveMigratable condition give Migrates, Shuts down, Blocks the drain or Not known.", Unknown: "Never. When the answer cannot be reached the word is Not known, not an empty cell."},
			{Key: "reason", Label: "Reason", Type: tables.TypeString, Default: true, Filter: tables.FilterText, Sort: true,
				Help:   "Why, in the cluster's own words where it gave a reason the instance cannot be live-migrated.",
				Source: "A sentence the report writes from the eviction strategy and, when the instance cannot be live-migrated, the message or reason of its LiveMigratable condition.", Unknown: "Never. Every outcome has a sentence."},
			{Key: "eviction", Label: "Eviction strategy", Type: tables.TypeString, Filter: tables.FilterEnum, Sort: true,
				Help:   "The instance's eviction strategy; when the VM set none, the cluster default already in the instance.",
				Source: "spec.evictionStrategy of the VirtualMachineInstance; else spec.template.spec.evictionStrategy of its VirtualMachine; else spec.configuration.evictionStrategy of the KubeVirt object.", Unknown: "A dash when none of the three sets one."},
			{Key: "liveMigratable", Label: "Live-migratable", Type: tables.TypeBadge, Filter: tables.FilterEnum, Sort: true,
				Help:   "The instance's LiveMigratable condition.",
				Source: "The status of the LiveMigratable condition in status.conditions of the VirtualMachineInstance: Yes for True, No for False.", Unknown: "A dash when the instance reports no such condition, or the condition has any other status."},
			{Key: "vcpus", Label: "vCPUs", Type: tables.TypeInt, Filter: tables.FilterRange, Sort: true, Help: "The vCPUs the instance has.",
				Source: "status.currentCPUTopology of the VirtualMachineInstance, else its spec.domain.cpu, else its CPU request.", Unknown: "A dash when the instance's vCPUs or its memory cannot be worked out; both are then empty."},
			{Key: "memory", Label: "Memory", Type: tables.TypeBytes, Unit: "bytes", Filter: tables.FilterRange, Sort: true, Help: "The memory the instance has.",
				Source: "status.memory.guestCurrent of the VirtualMachineInstance, else its spec.domain.memory.guest, else its memory request.", Unknown: "A dash when the instance's vCPUs or its memory cannot be worked out; both are then empty."},
		},
		Needs: snapshot.ResVMIs,
		Rows:  drainVMRows,
		Note:  func(s *snapshot.Snapshot) string { return scopeOf(s) },
	}
}

func drainVMRows(s *snapshot.Snapshot) []tables.Row {
	if s == nil || !instancesReadable(s) {
		return nil
	}
	var rows []tables.Row
	for _, v := range s.VMIs() {
		node := v.Str("status", "nodeName")
		if ph := v.Str("status", "phase"); node == "" || ph == "Succeeded" || ph == "Failed" {
			continue
		}
		o := outcomeOf(s, v)
		c := map[string]tables.Cell{
			"vm": v.Str("metadata", "name"), "namespace": v.Str("metadata", "namespace"), "node": node,
			"outcome": o.what, "reason": o.reason, "eviction": nilIfEmpty(o.strategy), "liveMigratable": nilIfEmpty(o.migratable),
			"vcpus": nil, "memory": nil,
		}
		if sz, ok := sizeOf(v); ok {
			c["vcpus"], c["memory"] = sz.milli/1000, sz.mem
		}
		rows = append(rows, tables.Row{ID: instanceName(v), Cells: c})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}

// drainFacts is what the drain of one node comes to.
type drainFacts struct {
	node                              string
	known                             bool
	vms, migrate, shutdown, block, na int64
	blockers                          []string
	room, verdict                     string
}

// notKnownWhy says why a drain verdict of Not known could not be reached.
func (f drainFacts) notKnownWhy() string {
	switch {
	case !f.known:
		return "The running instances (virtualmachineinstances) could not be read, so what a drain would do to the VMs is not known."
	case f.na > 0:
		return "An instance on it has an eviction strategy or a size that is not known; the per-VM table says which."
	}
	return "Whether the other nodes have room for the instances that move is not known."
}

func drainOf(s *snapshot.Snapshot, p *plan, n *nodeInfo) drainFacts {
	f := drainFacts{node: n.name, verdict: verdictUnknown}
	if !instancesReadable(s) {
		return f
	}
	f.known = true
	var moving []sized
	unsized := false
	for _, v := range running(s, n.name) {
		o := outcomeOf(s, v)
		f.vms++
		switch o.what {
		case outMigrates:
			f.migrate++
			if sz, ok := sizeOf(v); ok {
				moving = append(moving, sized{instanceName(v), sz})
			} else {
				unsized = true
			}
		case outShuts:
			f.shutdown++
		case outBlocks:
			f.block++
			f.blockers = append(f.blockers, instanceName(v)+": "+o.reason)
		default:
			f.na++
		}
	}
	sort.Strings(f.blockers)
	f.room = roomFor(p, n, moving, unsized, f.migrate)
	switch {
	case f.block > 0:
		f.verdict = verdictBlocked
	case f.room == roomNo:
		f.verdict = verdictNoRoom
	case f.na > 0 || f.room == "":
		f.verdict = verdictUnknown
	case f.shutdown > 0:
		f.verdict = verdictShuts
	default:
		f.verdict = verdictReady
	}
	return f
}

// roomFor says whether the other nodes have room for the instances that migrate. It
// is "" when that is not known: Yes is said when the instances of known size were
// placed and none has an unknown size; No when they could not be placed and every
// other node's room is known; otherwise not known.
func roomFor(p *plan, from *nodeInfo, moving []sized, unsized bool, migrating int64) string {
	if migrating == 0 {
		return roomNotNeeded
	}
	free := p.freeRoom()
	var to []*nodeInfo
	unknownNode := false
	for _, n := range p.nodes {
		switch {
		case n == from:
		case n.accepts == "":
			unknownNode = true
		case !n.takes():
		case !n.freeKnown():
			unknownNode = true
		default:
			to = append(to, n)
		}
	}
	left := place(moving, to, free)
	switch {
	case len(left) > 0 && unknownNode:
		return ""
	case len(left) > 0:
		return roomNo
	case unsized:
		return ""
	}
	return roomYes
}

func drainRows(s *snapshot.Snapshot) []tables.Row {
	if s == nil {
		return nil
	}
	p := newPlan(s, Current())
	status := map[string]tables.Cell{}
	for _, r := range nodeTableRows(s) {
		status[r.ID] = r.Cells["status"]
	}
	var rows []tables.Row
	for _, n := range p.nodes {
		f := drainOf(s, p, n)
		c := map[string]tables.Cell{"node": n.name, "status": status[n.name], "vms": nil, "migrate": nil, "shutdown": nil, "block": nil,
			"unknown": nil, "blockedBy": nil, "room": nilIfEmpty(f.room), "verdict": f.verdict}
		if f.known {
			c["vms"], c["migrate"], c["shutdown"], c["block"], c["unknown"] = f.vms, f.migrate, f.shutdown, f.block, f.na
			if len(f.blockers) > 0 {
				c["blockedBy"] = strings.Join(f.blockers, "; ")
			}
		}
		rows = append(rows, tables.Row{ID: n.name, Cells: c})
	}
	return rows
}

var nodeNoun = notknown.Noun{One: "node", Many: "nodes"}

func readyToDrain(verb string) string {
	return verb + " ready to drain: every VM on them is known, none blocks, none shuts down, and the ones that move have room elsewhere"
}

func countCard(id, label string, n int) Card { return Card{ID: id, Label: label, Value: known(n)} }

// withNote adds a note to a card, after any it already has.
func withNote(c Card, note string) Card {
	if c.Note != "" {
		note = c.Note + " " + note
	}
	c.Note = note
	return c
}

func buildDrain(s *snapshot.Snapshot) Report {
	p := newPlan(s, Current())
	r := Report{Notes: append([]string{}, p.notes...)}
	r.Notes = append(r.Notes, "Not checked: "+notChecked+". Room is a first-fit placement and can be pessimistic.")
	r.Related = []Related{{ID: DrainVMs, Title: "What a drain does to each VM"}}
	counts := map[string]int{}
	var blocked []drainFacts
	var unknownWhy []string
	for _, n := range p.nodes {
		f := drainOf(s, p, n)
		counts[f.verdict]++
		if f.verdict == verdictUnknown {
			unknownWhy = append(unknownWhy, f.notKnownWhy())
		}
		if f.verdict == verdictBlocked {
			blocked = append(blocked, f)
		}
	}
	why := notknown.Reasons(unknownWhy...)
	r.Summary.Cards = []Card{
		withNote(foundCard("ready", "Nodes ready to drain", counts[verdictReady], len(p.nodes), counts[verdictUnknown], nodeNoun, why), "Not checked: "+notChecked+"."),
		foundCard("shuts", "Nodes that would shut VMs down", counts[verdictShuts], len(p.nodes), counts[verdictUnknown], nodeNoun, why),
		foundCard("blocked", "Nodes a VM would block", counts[verdictBlocked], len(p.nodes), counts[verdictUnknown], nodeNoun, why),
		foundCard("noroom", "Nodes with no room elsewhere", counts[verdictNoRoom], len(p.nodes), counts[verdictUnknown], nodeNoun, why),
		countCard("notknown", "Nodes not known", counts[verdictUnknown]),
	}
	r.Sentences = []string{notknown.Headline{
		Found: counts[verdictReady], Total: len(p.nodes), Unknown: counts[verdictUnknown], Thing: nodeNoun,
		Have:    notknown.Noun{One: readyToDrain("is"), Many: readyToDrain("are")},
		Checked: "for a drain", Reason: why,
	}.Sentence()}
	for i, f := range blocked {
		if i == 3 {
			r.Sentences = append(r.Sentences, fmt.Sprintf("%s more blocked.", plural(len(blocked)-3, "node is", "nodes are")))
			break
		}
		r.Sentences = append(r.Sentences, fmt.Sprintf("%s is blocked by %s.", f.node, strings.TrimRight(strings.Join(f.blockers, "; "), ".")))
	}
	if counts[verdictShuts] > 0 {
		r.Sentences = append(r.Sentences, fmt.Sprintf("%s would shut VMs down: they have eviction strategy None, or cannot be live-migrated.", plural(counts[verdictShuts], "node", "nodes")))
	}
	return r
}
