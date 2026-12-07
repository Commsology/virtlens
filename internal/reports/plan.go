package reports

import (
	"fmt"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// The words of a node's "accepts" column.
const (
	acceptsYes       = "Yes"
	acceptsCordoned  = "Cordoned"
	acceptsNotReady  = "Not ready"
	acceptsNotReport = "Not reporting"
	acceptsNotVirt   = "Not schedulable for VMs"
	acceptsTainted   = "Tainted"
	yes              = "Yes"
	no               = "No"
	defaultMemoryPct = 100
	// maxMemoryPercent is the most a memory overcommit setting may be for VirtLens to use it:
	// beyond it the setting is not trusted (and a product with it could overflow).
	maxMemoryPercent   = 1000
	memoryPctUnreadMsg = "The cluster's memory overcommit setting (the HyperConverged object) could not be read, so memory is counted at 100 % of allocatable."
)

// size is an amount of room: CPU in thousandths of a vCPU, memory in bytes.
type size struct{ milli, mem int64 }

// nodeInfo is what the capacity and drain reports know of one node.
type nodeInfo struct {
	name string
	// accepts says why the node can or cannot take a new VM; "" when that is not known.
	accepts string
	// limit is what the node may be loaded to: allocatable cores times the CPU
	// ratio, allocatable memory times the cluster's memory overcommit. limitKnown
	// is false when the node's allocatable is not.
	limit      size
	limitKnown bool
	allocMem   int64 // allocatable memory, for choosing the largest node
	allocMilli int64
	// load is what the instances on the node add up to; loadKnown is false when a
	// user could not read them or one has no known size.
	load      size
	loadKnown bool
	// free is limit less load, never below zero.
	free size
}

func (n *nodeInfo) freeKnown() bool { return n.limitKnown && n.loadKnown }

// why says in a sentence what keeps the node's headroom from being known.
func (n *nodeInfo) why() string {
	switch {
	case !n.limitKnown:
		return n.name + ": its allocatable CPU or memory is not known"
	case !n.loadKnown:
		return n.name + ": the load on it is not known (the instances were not all read, or one has no known size)"
	}
	return ""
}

// takes says the node accepts new VMs.
func (n *nodeInfo) takes() bool { return n.accepts == acceptsYes }

// plan is the arithmetic both reports share: each node's limit, load and free room.
type plan struct {
	nodes []*nodeInfo // by name
	// notes say what was assumed.
	notes []string
	// memoryPercent is the cluster's memory overcommit, as a percent of allocatable.
	memoryPercent int64
	// memoryBad says the cluster's setting is above maxMemoryPercent, so no node's memory limit is known.
	memoryBad bool
}

func newPlan(s *snapshot.Snapshot, cfg Settings) *plan {
	p := &plan{memoryPercent: defaultMemoryPct}
	if s == nil {
		return p
	}
	hco := s.Refused(snapshot.ResHyperConverged) || s.IsMissing(snapshot.ResHyperConverged)
	if hco {
		p.notes = append(p.notes, memoryPctUnreadMsg)
	}
	for _, o := range s.Of(snapshot.ResHyperConverged) {
		if v, ok := o.Int("spec", "higherWorkloadDensity", "memoryOvercommitPercentage"); ok && v > 0 {
			p.memoryPercent = v
			if v > maxMemoryPercent {
				p.memoryBad = true
				p.notes = append(p.notes, fmt.Sprintf("The cluster's memory overcommit setting (%d %%) is above %d %%, which VirtLens does not trust, so the memory room of every node is not known.", v, maxMemoryPercent))
			}
		}
	}
	ratio := int64(cfg.CapacityCPURatio*100 + 0.5)
	for _, r := range nodeTableRows(s) {
		n := &nodeInfo{name: r.ID, accepts: acceptsOf(r)}
		cpu, hasCPU := num(r.Cells["cpuAllocatable"])
		mem, hasMem := num(r.Cells["memAllocatable"])
		if hasCPU && hasMem && !p.memoryBad {
			n.limitKnown = true
			n.allocMilli, n.allocMem = cpu, mem
			n.limit = size{milli: cpu * ratio / 100, mem: mem * p.memoryPercent / 100}
		}
		if vc, ok := num(r.Cells["vcpuAllocated"]); ok {
			if m, ok := num(r.Cells["memAllocated"]); ok {
				n.loadKnown = true
				n.load = size{milli: vc * 1000, mem: m}
			}
		}
		if n.freeKnown() {
			n.free = size{milli: max(0, n.limit.milli-n.load.milli), mem: max(0, n.limit.mem-n.load.mem)}
		}
		p.nodes = append(p.nodes, n)
	}
	return p
}

// nodeTableRows are the Nodes table's rows without the findings count, which the
// reports do not read and which would run every health check.
func nodeTableRows(s *snapshot.Snapshot) []tables.Row {
	t, ok := tables.Get("nodes")
	if !ok {
		return nil
	}
	if t.HealthRows != nil {
		return t.HealthRows(s)
	}
	return t.Rows(s)
}

// acceptsOf says whether the node can take a new VM, from the Nodes table's own
// cells: a node that is not Ready, is cordoned, says virt-handler will not start
// VMs there, or carries a NoSchedule or NoExecute taint takes none. A taint can be
// tolerated by a VM, which VirtLens does not know, so a tainted node is counted out.
func acceptsOf(r tables.Row) string {
	status := str(r.Cells["status"])
	switch {
	case status == "":
		return ""
	case strings.HasPrefix(status, "Not ready"):
		return acceptsNotReady
	case strings.HasPrefix(status, "Unknown"):
		return acceptsNotReport
	case strings.HasSuffix(status, ", cordoned"):
		return acceptsCordoned
	case str(r.Cells["schedulableForVMs"]) == "No":
		return acceptsNotVirt
	}
	taints := str(r.Cells["taints"])
	if strings.Contains(taints, ":NoSchedule") || strings.Contains(taints, ":NoExecute") {
		return acceptsTainted
	}
	return acceptsYes
}

// fits is how many VMs of the size fit in the free room: the smaller of what the
// cores and the memory allow.
func fits(free, vm size) int64 {
	if vm.milli <= 0 || vm.mem <= 0 {
		return 0
	}
	return min(free.milli/vm.milli, free.mem/vm.mem)
}

// sized is an instance to place.
type sized struct {
	name string
	size size
}

// place puts the instances, largest memory first, then most CPU, then by name, each
// on the first node of the list that has the room, and takes their size off that
// node's room in free. It returns the instances it could not place.
func place(vms []sized, to []*nodeInfo, free map[string]size) (left []sized) {
	sort.Slice(vms, func(i, j int) bool {
		a, b := vms[i], vms[j]
		if a.size.mem != b.size.mem {
			return a.size.mem > b.size.mem
		}
		if a.size.milli != b.size.milli {
			return a.size.milli > b.size.milli
		}
		return a.name < b.name
	})
	for _, v := range vms {
		placed := false
		for _, n := range to {
			f := free[n.name]
			if f.milli >= v.size.milli && f.mem >= v.size.mem {
				free[n.name] = size{f.milli - v.size.milli, f.mem - v.size.mem}
				placed = true
				break
			}
		}
		if !placed {
			left = append(left, v)
		}
	}
	return left
}

// freeRoom is each node's free room, copied so a placement can use it up.
func (p *plan) freeRoom() map[string]size {
	out := map[string]size{}
	for _, n := range p.nodes {
		if n.freeKnown() {
			out[n.name] = n.free
		}
	}
	return out
}

// running are the instances placed on the node, as the Nodes table counts them: not
// finished.
func running(s *snapshot.Snapshot, node string) []snapshot.Object {
	var out []snapshot.Object
	for _, v := range s.VMIs() {
		if v.Str("status", "nodeName") != node {
			continue
		}
		if ph := v.Str("status", "phase"); ph == "Succeeded" || ph == "Failed" {
			continue
		}
		out = append(out, v)
	}
	return out
}

func instanceName(v snapshot.Object) string {
	return v.Str("metadata", "namespace") + "/" + v.Str("metadata", "name")
}

// sizeOf is the instance's size, false when either figure is not known.
func sizeOf(v snapshot.Object) (size, bool) {
	vc, mem, okc, okm := tables.InstanceSize(v)
	return size{vc * 1000, mem}, okc && okm
}

// instancesReadable says the instances were all read: a limited user sees only some
// and a refused list is not an empty one. A cluster that serves none has none.
func instancesReadable(s *snapshot.Snapshot) bool {
	return s.IsMissing(snapshot.ResVMIs) || (s.Scope.FullRead && !s.Refused(snapshot.ResVMIs))
}

func gibText(b int64) string {
	g := float64(b) / float64(1<<30)
	if g == float64(int64(g)) {
		return fmt.Sprintf("%d GiB", int64(g))
	}
	return fmt.Sprintf("%.1f GiB", g)
}
