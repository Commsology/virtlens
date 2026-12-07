package reports

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// sizeKey names a VM size the report counts, as the cards and columns do.
type sizeKey struct {
	key, label string
	size       size
}

// capacitySizes are the three presets of the data model and the user's own size.
func preset(key, label string, vcpus, gib int64) sizeKey {
	return sizeKey{key, label, size{vcpus * 1000, gib << 30}}
}

func capacitySizes(cfg Settings) []sizeKey {
	return []sizeKey{
		preset("small", "Small", 2, 4), preset("medium", "Medium", 4, 16), preset("large", "Large", 8, 32),
		preset("custom", "Custom", int64(cfg.CapacityVCPUs), int64(cfg.CapacityMemoryGiB)),
	}
}

func (k sizeKey) describe() string {
	return fmt.Sprintf("%d vCPUs, %s", k.size.milli/1000, gibText(k.size.mem))
}

func capacityTable() tables.Table {
	const free = " Not known when the node's allocatable or the load on it is not known; never 0 for want of data."
	return tables.Table{
		ID:    Capacity,
		Title: "Capacity headroom",
		About: "One row is one node. The table counts the cores and memory the node still has for new VMs, and how many VMs of four sizes would fit, so that growth and the loss of the largest node can be planned.",
		Columns: []tables.Column{
			{Key: "node", Label: "Node", Type: tables.TypeLink, Default: true, Filter: tables.FilterText, Sort: true,
				LinkTable: "nodes", LinkColumn: "name", Help: "Opens the node in the Nodes table.",
				Source: "The name of the node (the Nodes table).", Unknown: "Never. Every node has a name."},
			{Key: "accepts", Label: "Takes new VMs", Type: tables.TypeBadge, Default: true, Filter: tables.FilterEnum, Sort: true,
				Help:   "Yes, or why not: the node is not ready or not reporting, is cordoned, virt-handler says VMs may not start there, or it has a NoSchedule or NoExecute taint (a VM may tolerate a taint, which VirtLens does not check). A node that takes none counts for no room.",
				Source: "Worked out from the Nodes table's cells for the node: its Ready status, whether it is cordoned, whether virt-handler allows VMs there, and its taints.", Unknown: "A dash when the Nodes table has no status for the node."},
			{Key: "cpuLimit", Label: "CPU counted", Type: tables.TypeCores, Unit: "cores", Filter: tables.FilterRange, Sort: true,
				Help:   "The node's allocatable cores times the CPU ratio of the report (--capacity-cpu-ratio).",
				Source: "The node's allocatable CPU from the Nodes table times the report's CPU ratio (--capacity-cpu-ratio).", Unknown: "A dash when the node's allocatable CPU or memory is not known, or when the cluster's memory overcommit setting is greater than 1000 %, which VirtLens does not trust."},
			{Key: "cpuAllocated", Label: "CPU allocated", Type: tables.TypeCores, Unit: "cores", Filter: tables.FilterRange, Sort: true,
				Help:   "The vCPUs of the instances on the node, as the Nodes table counts them: a VM that is migrating counts on both nodes until it ends.",
				Source: "The vCPUs allocated column of the Nodes table: the vCPUs of the instances on the node.", Unknown: "A dash when the instances could not all be read, or one of them has no known size."},
			{Key: "cpuFree", Label: "CPU free", Type: tables.TypeCores, Unit: "cores", Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "CPU counted less CPU allocated, never less than 0." + free,
				Source: "CPU counted less CPU allocated, never less than 0.", Unknown: "A dash when CPU counted or CPU allocated is not known."},
			{Key: "memLimit", Label: "Memory counted", Type: tables.TypeBytes, Unit: "bytes", Filter: tables.FilterRange, Sort: true,
				Help:   "The node's allocatable memory times the cluster's memory overcommit (the HyperConverged setting, 100 % when it sets none).",
				Source: "The node's allocatable memory from the Nodes table times the memory overcommit percentage of the HyperConverged object (spec.higherWorkloadDensity.memoryOvercommitPercentage; 100 % when it sets none).", Unknown: "A dash when the node's allocatable CPU or memory is not known, or when the cluster's memory overcommit setting is greater than 1000 %, which VirtLens does not trust."},
			{Key: "memAllocated", Label: "Memory allocated", Type: tables.TypeBytes, Unit: "bytes", Filter: tables.FilterRange, Sort: true,
				Help:   "The guest memory of the instances on the node.",
				Source: "The memory allocated column of the Nodes table: the guest memory of the instances on the node.", Unknown: "A dash when the instances could not all be read, or one of them has no known size."},
			{Key: "memFree", Label: "Memory free", Type: tables.TypeBytes, Unit: "bytes", Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "Memory counted less memory allocated, never less than 0." + free,
				Source: "Memory counted less memory allocated, never less than 0.", Unknown: "A dash when memory counted or memory allocated is not known."},
			{Key: "fitSmall", Label: "Small VMs that fit", Type: tables.TypeInt, Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "How many more VMs of 2 vCPUs and 4 GiB fit on this node: the smaller of what its free cores and its free memory allow. 0 on a node that takes none.",
				Source: "The smaller of the free cores divided by 2 and the free memory divided by 4 GiB, rounded down.", Unknown: "A dash when it is not known whether the node takes new VMs, or when the node takes them and its free room is not known. A node that takes no VMs shows 0."},
			{Key: "fitMedium", Label: "Medium VMs that fit", Type: tables.TypeInt, Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "The same for 4 vCPUs and 16 GiB.",
				Source: "The smaller of the free cores divided by 4 and the free memory divided by 16 GiB, rounded down.", Unknown: "A dash when it is not known whether the node takes new VMs, or when the node takes them and its free room is not known. A node that takes no VMs shows 0."},
			{Key: "fitLarge", Label: "Large VMs that fit", Type: tables.TypeInt, Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "The same for 8 vCPUs and 32 GiB.",
				Source: "The smaller of the free cores divided by 8 and the free memory divided by 32 GiB, rounded down.", Unknown: "A dash when it is not known whether the node takes new VMs, or when the node takes them and its free room is not known. A node that takes no VMs shows 0."},
			{Key: "fitCustom", Label: "Custom VMs that fit", Type: tables.TypeInt, Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "The same for your own size, set with --capacity-vcpus and --capacity-memory-gib.",
				Source: "The smaller of the free cores and free memory divided by the custom size (--capacity-vcpus, --capacity-memory-gib), rounded down.", Unknown: "A dash when it is not known whether the node takes new VMs, or when the node takes them and its free room is not known. A node that takes no VMs shows 0."},
			{Key: "largest", Label: "Removed in N+1", Type: tables.TypeBadge, Filter: tables.FilterEnum, Sort: true,
				Help:   "Yes for the node the N+1 figures take away: the node with the most allocatable memory (then the most cores, then the first name) among those that take new VMs. Between near-identical nodes this choice is arbitrary. Not known when a node's allocatable is not.",
				Source: "Rule: among nodes that take new VMs, the node with the most allocatable memory, then the most allocatable cores, then the first name.", Unknown: "A dash when it is not known whether a node takes VMs, or a node that takes them has no known allocatable. When no node takes VMs every node shows No."},
		},
		Needs:    snapshot.ResNodes,
		Optional: []tables.Optional{{Resource: snapshot.ResVMIs, Instead: "the load, free room and VM counts show –"}},
		Rows:     capacityRows,
		Note:     func(s *snapshot.Snapshot) string { return scopeOf(s) },
	}
}

// noneTake is the reason the largest node is none: no node takes new VMs, so no more VMs fit with or without one.
const noneTake = "no node takes new VMs"

// largestNode is the node the N+1 figures remove. reason says why it cannot be
// told, "" when it can: a node's acceptance or size is not known, or no node takes VMs.
func (p *plan) largestNode() (best *nodeInfo, reason string) {
	for _, n := range p.nodes {
		if n.accepts == "" {
			return nil, n.name + ": whether it takes VMs is not known, so the largest node is not known"
		}
		if !n.takes() {
			continue
		}
		if !n.limitKnown {
			return nil, n.name + ": its allocatable is not known, so the largest node is not known"
		}
		if best == nil || n.allocMem > best.allocMem || (n.allocMem == best.allocMem && n.allocMilli > best.allocMilli) {
			best = n
		}
	}
	if best == nil {
		return nil, noneTake
	}
	return best, ""
}

func capacityRows(s *snapshot.Snapshot) []tables.Row {
	if s == nil {
		return nil
	}
	cfg := Current()
	p := newPlan(s, cfg)
	sizes := capacitySizes(cfg)
	largest, largestWhy := p.largestNode()
	largestKnown := largestWhy == ""
	var rows []tables.Row
	for _, n := range p.nodes {
		c := map[string]tables.Cell{"node": n.name, "accepts": nilIfEmpty(n.accepts),
			"cpuLimit": nil, "cpuAllocated": nil, "cpuFree": nil, "memLimit": nil, "memAllocated": nil, "memFree": nil,
			"fitSmall": nil, "fitMedium": nil, "fitLarge": nil, "fitCustom": nil, "largest": nil}
		if n.limitKnown {
			c["cpuLimit"], c["memLimit"] = n.limit.milli, n.limit.mem
		}
		if n.loadKnown {
			c["cpuAllocated"], c["memAllocated"] = n.load.milli, n.load.mem
		}
		if n.freeKnown() {
			c["cpuFree"], c["memFree"] = n.free.milli, n.free.mem
		}
		for _, k := range sizes {
			switch {
			case n.accepts == "":
			case !n.takes():
				c["fit"+title(k.key)] = int64(0)
			case n.freeKnown():
				c["fit"+title(k.key)] = fits(n.free, k.size)
			}
		}
		if largestKnown {
			c["largest"] = no
			if n == largest {
				c["largest"] = yes
			}
		}
		rows = append(rows, tables.Row{ID: n.name, Cells: c})
	}
	return rows
}

func nilIfEmpty(s string) tables.Cell {
	if s == "" {
		return nil
	}
	return s
}

func title(k string) string { return strings.ToUpper(k[:1]) + k[1:] }

// clusterFit is how many VMs of the size fit on the nodes, free being each node's room.
// reason is "" when the figure is known.
func (p *plan) clusterFit(vm size, free map[string]size, skip *nodeInfo) (total int64, reason string) {
	for _, n := range p.nodes {
		if n == skip || (n.accepts != "" && !n.takes()) {
			continue
		}
		if n.accepts == "" {
			return 0, n.name + ": whether it takes VMs is not known"
		}
		f, ok := free[n.name]
		if !ok {
			return 0, n.why()
		}
		total += fits(f, vm)
	}
	return total, ""
}

// nPlusOne is the room left with the node failed: its instances are placed on the
// others first. failedFit is false when they do not all fit; reason is "" when the
// figures are known.
type nPlusOne struct {
	free  map[string]size
	left  []sized
	moved int
	// reason is "" when the figures are known. unknown names an other node whose room is
	// not known: while there is one, instances that do not fit the rest might fit there.
	reason, unknown string
}

func (p *plan) afterLosing(s *snapshot.Snapshot, failed *nodeInfo) nPlusOne {
	out := nPlusOne{free: p.freeRoom()}
	if !instancesReadable(s) {
		out.reason = "the instances could not all be read"
		return out
	}
	var vms []sized
	for _, v := range running(s, failed.name) {
		sz, ok := sizeOf(v)
		if !ok {
			out.reason = "the size of " + instanceName(v) + " on " + failed.name + " is not known"
			return out
		}
		vms = append(vms, sized{instanceName(v), sz})
	}
	var to []*nodeInfo
	for _, n := range p.nodes {
		if n == failed {
			continue
		}
		switch {
		case n.accepts == "":
			if out.unknown == "" {
				out.unknown = n.name + ": whether it takes VMs is not known"
			}
		case !n.takes():
		case !n.freeKnown():
			if out.unknown == "" {
				out.unknown = n.why()
			}
		default:
			to = append(to, n)
		}
	}
	out.moved = len(vms)
	out.left = place(vms, to, out.free)
	return out
}

func buildCapacity(s *snapshot.Snapshot) Report {
	cfg := Current()
	p := newPlan(s, cfg)
	r := Report{Notes: append([]string{}, p.notes...)}
	r.Thresholds = []Threshold{
		{Key: "cpuRatio", Label: "vCPUs counted per allocatable core", Value: strconv.FormatFloat(cfg.CapacityCPURatio, 'f', -1, 64), Unit: "vCPUs", Flag: "--capacity-cpu-ratio"},
		{Key: "memory", Label: "Memory counted, of allocatable (the cluster's setting)", Value: strconv.FormatInt(p.memoryPercent, 10), Unit: "%", Flag: "HyperConverged higherWorkloadDensity.memoryOvercommitPercentage"},
		{Key: "customVCPUs", Label: "Custom size, vCPUs", Value: strconv.Itoa(cfg.CapacityVCPUs), Unit: "vCPUs", Flag: "--capacity-vcpus"},
		{Key: "customMemory", Label: "Custom size, memory", Value: strconv.Itoa(cfg.CapacityMemoryGiB), Unit: "GiB", Flag: "--capacity-memory-gib"},
	}
	r.ThresholdsNote = "The room is arithmetic on cores and memory only: it does not check node selectors, affinity, passed-through devices, storage or the CPU model, so a VM may not land where the count says. Only the guest memory and vCPUs of VMs are counted: the overhead the launcher pod and QEMU add, and pods that are not VMs (ODF OSDs and monitors, for one), are not subtracted, so the room is overstated. VirtLens sets the CPU ratio and the custom size; the memory figure is the cluster's own."

	largest, largestWhy := p.largestNode()
	largestKnown := largestWhy == ""
	var n1 nPlusOne
	if largestKnown {
		n1 = p.afterLosing(s, largest)
	}
	free := p.freeRoom()
	var sentences []string
	sentences = append(sentences, fmt.Sprintf("Room is counted against each node's allocatable cores (CPU ratio %s) and allocatable memory (%d %% of it), less the VMs already on the node.",
		strconv.FormatFloat(cfg.CapacityCPURatio, 'f', -1, 64), p.memoryPercent))
	for _, k := range capacitySizes(cfg) {
		total, why := p.clusterFit(k.size, free, nil)
		lbl := fmt.Sprintf("%s VMs (%s) that fit", k.label, k.describe())
		card := Card{ID: "fit-" + k.key, Label: lbl}
		nCard := Card{ID: "fit-" + k.key + "-n1", Label: lbl + ", largest node failed"}
		if why == "" {
			card.Value = i64(total)
		} else {
			card.Reason = "Not known for every node: " + why + "."
		}
		var nTotal int64
		nWhy := ""
		switch {
		case largestWhy == noneTake:
		case !largestKnown:
			nWhy = largestWhy
		case n1.reason != "":
			nWhy = n1.reason
		case len(n1.left) > 0 && n1.unknown != "":
			nWhy = n1.unknown + ", so whether the instances of " + largest.name + " fit is not known"
		case len(n1.left) > 0:
			nTotal = 0
		default:
			nTotal, nWhy = p.clusterFit(k.size, n1.free, largest)
		}
		if nWhy == "" {
			nCard.Value = i64(nTotal)
		} else {
			nCard.Reason = "Not known: " + nWhy + "."
		}
		r.Summary.Cards = append(r.Summary.Cards, card, nCard)
		sentences = append(sentences, capacitySentence(k, card, nCard, largest))
	}
	if largestKnown {
		switch {
		case n1.reason != "" || n1.unknown != "" && len(n1.left) > 0:
		case len(n1.left) > 0:
			names := make([]string, 0, len(n1.left))
			for _, v := range n1.left {
				names = append(names, v.name)
			}
			sort.Strings(names)
			sentences = append(sentences, fmt.Sprintf("If %s failed, not all of its %s would fit on the other nodes (not placed: %s), so no more VMs fit.",
				largest.name, plural(n1.moved, "instance", "instances"), strings.Join(names, ", ")))
		default:
			sentences = append(sentences, fmt.Sprintf("The N+1 figures take away %s, the largest node that takes new VMs, and first place its %s on the other nodes.",
				largest.name, plural(n1.moved, "instance", "instances")))
		}
	}
	if largestKnown {
		sentences = append(sentences, "The largest node is the one with the most allocatable memory (then the most cores); between near-identical nodes the choice is arbitrary.")
	}
	r.Sentences = sentences
	return r
}

func capacitySentence(k sizeKey, all, n1 Card, largest *nodeInfo) string {
	head := fmt.Sprintf("%s VMs (%s): ", k.label, k.describe())
	if all.Value == nil {
		return head + "room is not known. " + all.Reason
	}
	s := fmt.Sprintf("%sroom for %d more", head, *all.Value)
	switch {
	case n1.Value == nil:
		return s + "; with the largest node failed it is not known. " + n1.Reason
	case largest == nil:
		return s + "."
	}
	return fmt.Sprintf("%s, %d if %s failed.", s, *n1.Value, largest.name)
}
