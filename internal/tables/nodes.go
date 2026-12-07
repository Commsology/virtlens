package tables

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// nodesTable is "nodes" in data-model.md without the columns that need metrics
// (CPU and memory used, contention, boot time, uptime), which arrive with the
// metrics ticket. One row per Node, named by the node.
func nodesTable() Table {
	const loadHelp = " A VM that is migrating counts on both nodes until the migration ends. Not known unless you may read the VMs of every namespace."
	return Table{
		ID:      "nodes",
		Title:   "Nodes",
		About:   "One row per node of the cluster. It shows each node's role, health and size, how many VMs run on it, and how heavily it is loaded.",
		RVSheet: "vHost",
		Columns: []Column{
			{Key: "name", Search: SearchText, Label: "Node", RVToolsName: "Host", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The node's name.",
				Source:  "Node metadata.name.",
				Unknown: "Never. Every node has a name."},
			{Key: "roles", Label: "Roles", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "From the node-role labels. None when the node has no role label.",
				Source:  "Node labels that start with node-role.kubernetes.io/. The text after the slash is the role. Several roles are sorted and joined with commas.",
				Unknown: "Never. A node with no role label shows the word none."},
			{Key: "status", Label: "Status", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The node's Ready condition. Cordoned means no new VMs are placed here.",
				Source:  "Node status.conditions, the condition of type Ready: True is Ready, False is Not ready, any other value is Unknown. The words cordoned are added when Node spec.unschedulable is true.",
				Unknown: "When the node reports no Ready condition."},
			{Key: "cpuCapacity", Label: "CPU capacity", Type: TypeCores, Unit: "cores", Default: true, Filter: FilterRange, Sort: true,
				Help:    "Logical processors the node reports.",
				Source:  "Node status.capacity.cpu.",
				Unknown: "When the node reports no capacity.cpu, or reports it as zero."},
			{Key: "cpuAllocatable", Label: "CPU allocatable", Type: TypeCores, Unit: "cores", Filter: FilterRange, Sort: true,
				Help:    "What is left for workloads after the node's own reservations. Overcommit is measured against this.",
				Source:  "Node status.allocatable.cpu.",
				Unknown: "A dash when the node reports no `status.allocatable.cpu`, a value that cannot be read, or zero. Zero is not shown, so a missing figure and a zero figure look alike here."},
			{Key: "sockets", Label: "Sockets", Type: TypeInt, Filter: FilterRange, Sort: true,
				Help:    "Physical CPU sockets. No source VirtLens may use gives this number, so it is not known.",
				Source:  "No source. No object that VirtLens may read gives the number of physical CPU sockets, so the code never fills this column.",
				Unknown: "Always. The cell is never filled, so it always shows a dash."},
			{Key: "cores", Label: "Cores", Type: TypeInt, Default: true, Filter: FilterRange, Sort: true,
				Help:    "Physical cores on the whole node. Worked out only for a bare metal profile whose name gives its logical processors, when the node says whether hyper-threading is on. Otherwise not known.",
				Source:  "Worked out from three facts the node states. First, the label `node.kubernetes.io/instance-type`: a bare metal name such as `bx2d-metal-96x384` ends in the number of logical processors (96) and the memory in GiB (384). Second, the label `feature.node.kubernetes.io/cpu-hardware_multithreading`: true means 2 threads per core and false means 1. Third, `status.capacity.cpu` of the Node, which must equal the number of logical processors in the name. Cores are the logical processors divided by the threads per core.",
				Unknown: "A dash when the instance type is not a bare metal name of that form, when the hyper-threading label is missing or is not true or false, when the logical processors do not divide evenly by the threads, or when `status.capacity.cpu` differs from the number in the name. VirtLens then does not guess."},
			{Key: "memCapacity", Label: "Memory capacity", RVToolsName: "# Memory", Type: TypeBytes, Unit: "bytes", Default: true, Filter: FilterRange, Sort: true,
				Help:    "The memory the node reports.",
				Source:  "Node status.capacity.memory.",
				Unknown: "When the node reports no capacity.memory, or reports it as zero."},
			{Key: "memAllocatable", Label: "Memory allocatable", Type: TypeBytes, Unit: "bytes", Filter: FilterRange, Sort: true,
				Help:    "What is left for workloads after the node's own reservations.",
				Source:  "Node status.allocatable.memory.",
				Unknown: "A dash when the node reports no `status.allocatable.memory`, or a value that cannot be read as a size. A reported value of zero is shown as 0."},
			{Key: "vmCount", Label: "VMs", RVToolsName: "# VMs", Type: TypeInt, Default: true, Filter: FilterRange, Sort: true,
				Help:    "Running instances on the node, counting any that are starting." + loadHelp,
				Source:  "Worked out from the VirtualMachineInstances (running VMs) whose status.nodeName is this node, not from VirtualMachines. Instances in phase Succeeded or Failed are left out. A count of those instances. An instance that is migrating (VirtualMachineInstance status.migrationState has a targetNode and is neither completed nor failed) counts on both nodes.",
				Unknown: "When you may not read the VirtualMachineInstances of every namespace (a limited user, or the list was refused), because a partial total would be wrong. When KubeVirt is not installed there are no instances and the count is 0."},
			{Key: "vcpuAllocated", Label: "vCPUs allocated", Type: TypeInt, Default: true, Filter: FilterRange, Sort: true,
				Help:    "The vCPUs the instances on this node run with now, not the configured ones." + loadHelp,
				Source:  "Worked out from the VirtualMachineInstances (running VMs) whose status.nodeName is this node, not from VirtualMachines. Instances in phase Succeeded or Failed are left out. The total of each instance's vCPUs. For one instance the vCPUs are sockets times cores times threads from status.currentCPUTopology; if that is missing, the same product from spec.domain.cpu; if that is missing, spec.domain.resources.requests.cpu. The instance is used, not the VirtualMachine.",
				Unknown: "When you may not read the VirtualMachineInstances of every namespace (a limited user, or the list was refused), because a partial total would be wrong. Also when any instance on the node gives a vCPU figure in none of those three places."},
			{Key: "cpuOvercommit", Label: "CPU overcommit", Type: TypeRatio, Unit: "ratio", Default: true, Filter: FilterRange, Sort: true,
				Help:    "vCPUs allocated divided by allocatable cores. A value greater than 1 means more vCPUs than cores." + loadHelp,
				Source:  "Rule: vCPUs allocated divided by CPU allocatable (in cores), as a ratio in hundredths.",
				Unknown: "When vCPUs allocated is not known, or the node reports no allocatable CPU."},
			{Key: "memAllocated", Label: "Memory allocated", Type: TypeBytes, Unit: "bytes", Filter: FilterRange, Sort: true,
				Help:    "The memory the guests on this node have now." + loadHelp,
				Source:  "Worked out from the VirtualMachineInstances (running VMs) whose status.nodeName is this node, not from VirtualMachines. Instances in phase Succeeded or Failed are left out. The total of each instance's memory. For one instance it is the first of these that is a positive size: status.memory.guestCurrent, spec.domain.memory.guest, spec.domain.resources.requests.memory. The instance is used, not the VirtualMachine.",
				Unknown: "When you may not read the VirtualMachineInstances of every namespace (a limited user, or the list was refused), because a partial total would be wrong. Also when any instance on the node gives a memory size in none of those three places."},
			{Key: "memOvercommit", Label: "Memory overcommit", Type: TypeRatio, Unit: "ratio", Default: true, Filter: FilterRange, Sort: true,
				Help:    "Memory allocated divided by allocatable memory." + loadHelp,
				Source:  "Rule: Memory allocated divided by Memory allocatable, as a ratio in hundredths.",
				Unknown: "When Memory allocated is not known, or the node reports no allocatable memory."},
			{Key: "cpuUsage", Label: "CPU used %", Type: TypeRatio, Default: true, Filter: FilterRange, Sort: true,
				Help:    "The share of the node's CPU time that was not idle over the last five minutes, from the node's own exporter. Empty unless you may read cluster-wide metrics, and when Prometheus has no figure for the node.",
				Source:  "Prometheus, query template m11-node-cpu: one minus the average idle rate of node_cpu_seconds_total (mode idle) over five minutes, taken from the node's own exporter. The series is matched to the node by its name or its internal address.",
				Unknown: "When metrics were not read (you may not read cluster-wide metrics, or Prometheus could not be reached), or when Prometheus has no series for the node."},
			{Key: "memUsage", Label: "Memory used %", Type: TypeRatio, Default: true, Filter: FilterRange, Sort: true,
				Help:    "One minus the node's MemAvailable divided by its MemTotal, from the node's own exporter. MemAvailable is the kernel's estimate of the memory that can be given to new applications without swapping; it counts reclaimable page cache and reclaimable kernel memory as available, so a node with a large file cache shows a low figure. Empty unless you may read cluster-wide metrics, and when Prometheus has no figure for the node.",
				Source:  "Prometheus, query template m12-node-mem: one minus node_memory_MemAvailable_bytes divided by node_memory_MemTotal_bytes, taken from the node's own exporter. The series is matched to the node by its name or its internal address.",
				Unknown: "When metrics were not read (you may not read cluster-wide metrics, or Prometheus could not be reached), or when Prometheus has no series for the node."},
			{Key: "schedulableForVMs", Label: "Schedulable for VMs", Type: TypeBadge, Filter: FilterEnum, Sort: true,
				Help:    "The kubevirt.io/schedulable label: whether virt-handler says VMs may start here.",
				Source:  "Node label kubevirt.io/schedulable: true shows Yes and false shows No.",
				Unknown: "When the node has no such label, or the label has another value."},
			{Key: "taints", Label: "Taints", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "The taints on the node, as key=value:Effect (key:Effect when the taint has no value).",
				Source:  "Node spec.taints, sorted.",
				Unknown: "Never. A node with no taints shows the word none."},
			{Key: "kubeletVersion", Label: "Kubelet version", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "The kubelet version the node reports.",
				Source:  "Node status.nodeInfo.kubeletVersion.",
				Unknown: "When the node reports none."},
			{Key: "osImage", Label: "OS image", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "The operating system image the node reports.",
				Source:  "Node status.nodeInfo.osImage.",
				Unknown: "When the node reports none."},
			{Key: "kernel", Label: "Kernel", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "The kernel version the node reports.",
				Source:  "Node status.nodeInfo.kernelVersion.",
				Unknown: "When the node reports none."},
			{Key: "zone", Label: "Zone", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "The topology.kubernetes.io/zone label.",
				Source:  "Node label topology.kubernetes.io/zone.",
				Unknown: "When the node has no such label."},
			{Key: "instanceType", Label: "Instance type", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "The node.kubernetes.io/instance-type label; on ROVS the bare metal profile.",
				Source:  "Node label node.kubernetes.io/instance-type.",
				Unknown: "When the node has no such label."},
			{Key: "cpuModel", Label: "CPU model", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "The host CPU model KubeVirt found, from the host-model-cpu label.",
				Source:  "Node labels that start with host-model-cpu.node.kubevirt.io/ and have the value true. The text after the slash is the model; if there are several, the first in alphabetical order.",
				Unknown: "When the node has no such label with the value true (KubeVirt has not labelled it)."},
			{Key: "virtHandler", Label: "virt-handler", Type: TypeBadge, Filter: FilterEnum, Sort: true,
				Help:    "Whether virt-handler, the pod that starts and migrates VMs on a node, is running and ready here. Not known if you may not read pods in openshift-cnv.",
				Source:  "Pods in the namespace openshift-cnv with the label kubevirt.io=virt-handler, matched to the node by Pod spec.nodeName. Ready when such a pod is in phase Running with a Ready condition of True. Not ready when such a pod exists but none is ready. Missing when none exists.",
				Unknown: "When the pods were not read: the pod list is missing, refused, or you may not read the pods of every namespace."},
			{Key: "findings", Label: "Findings", Type: TypeInt, Default: true, Filter: FilterRange, Sort: true, LowerBoundColumn: "findingsPartial",
				Help:    "How many health findings are about this node. 0 only when every check that concerns nodes could run. With some that could not, a count is shown as N+ (there may be more) and a node with none found is not known: nothing found is not the same as nothing wrong. The Health view says which checks could not run.",
				Source:  "Rule: the number of health findings whose object is this Node, taken from the same results as the Health view. When some check that concerns nodes could not run, a count of 1 or more means at least that many: there may be more.",
				Unknown: "A dash when some check that concerns nodes could not run and none of the checks that did run found anything about this node. Zero would then read as healthy, and VirtLens cannot say that."},
			{Key: "findingsPartial", Label: "Findings may be more", Type: TypeBadge, Filter: FilterEnum, Sort: true,
				Help:    "Yes when some check that concerns nodes could not run, so the node's Findings count is a lower bound.",
				Source:  "Rule: Yes when the node has at least one finding and some check that concerns nodes could not run. The Findings column then shows the count with a plus sign.",
				Unknown: "A dash when the Findings count is exact, or the node has no finding. A dash here is none, not unknown."},
			{Key: "conditions", Label: "Conditions", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "Memory, disk or PID pressure, or network unavailable, when the node reports it.",
				Source:  "Node status.conditions of type MemoryPressure, DiskPressure, PIDPressure and NetworkUnavailable. Those whose status is True are listed. One whose status is neither True nor False is listed with the words (unknown).",
				Unknown: "When the node reports none of those four conditions. A node that reports them and has no problem shows the word none."},
		},
		Needs: snapshot.ResNodes,
		Rows:  func(s *snapshot.Snapshot) []Row { return withNodeFindings(s, nodeRows(s)) },
		// The health checks read this table, so they get its rows before the
		// findings are counted, or the findings would wait for themselves.
		HealthRows: nodeRows,
	}
}

// withNodeFindings adds each node's count of findings. The count is exact only
// when every check that concerns nodes could run: with findings and one that
// could not, it is a lower bound (findingsPartial says so); with none and one
// that could not, it is not known, not 0. Checks about other things (a VM-only
// metric check) do not count against a node.
func withNodeFindings(s *snapshot.Snapshot, rows []Row) []Row {
	res := HealthOf(s)
	for _, r := range rows {
		n := int64(len(res.About("Node", "", str(r.Cells["name"]))))
		partial := len(res.NodeNotices) > 0
		r.Cells["findingsPartial"] = nil
		switch {
		case n > 0:
			r.Cells["findings"] = n
			if partial {
				r.Cells["findingsPartial"] = "Yes"
			}
		case partial:
			r.Cells["findings"] = nil
		default:
			r.Cells["findings"] = int64(0)
		}
	}
	return rows
}

// load is what the instances on one node add up to. A sum is known only when
// every instance on the node gave its size: a partial sum would understate it.
type load struct {
	count       int64
	vcpus, mem  int64
	vcpuUnknown bool
	memUnknown  bool
}

func nodeRows(s *snapshot.Snapshot) []Row {
	if s == nil {
		return nil
	}
	loads, loadKnown := nodeLoads(s)
	handlers, handlersKnown := virtHandlers(s)
	rows := make([]Row, 0, len(s.Nodes()))
	for _, n := range s.Nodes() {
		name := n.Str("metadata", "name")
		labels := n.Map("metadata", "labels")
		cpuAlloc, hasCPUAlloc := parseMilliCores(n.Str("status", "allocatable", "cpu"))
		memAlloc, hasMemAlloc := parseBytes(n.Str("status", "allocatable", "memory"))
		cells := map[string]Cell{
			"name":              name,
			"roles":             nodeRoles(labels),
			"status":            nodeStatus(n),
			"cpuCapacity":       positive(n.Str("status", "capacity", "cpu"), parseMilliCores),
			"cpuAllocatable":    nilUnless(hasCPUAlloc, cpuAlloc),
			"sockets":           nil, // no source VirtLens may use gives a socket count (decision ledger, T08)
			"cores":             nodeCores(n),
			"memCapacity":       positive(n.Str("status", "capacity", "memory"), parseBytes),
			"memAllocatable":    nilUnless(hasMemAlloc, memAlloc),
			"schedulableForVMs": yesNo(labels.Str("kubevirt.io/schedulable")),
			"taints":            nodeTaints(n),
			"kubeletVersion":    nilIfEmpty(n.Str("status", "nodeInfo", "kubeletVersion")),
			"osImage":           nilIfEmpty(n.Str("status", "nodeInfo", "osImage")),
			"kernel":            nilIfEmpty(n.Str("status", "nodeInfo", "kernelVersion")),
			"zone":              nilIfEmpty(labels.Str("topology.kubernetes.io/zone")),
			"instanceType":      nilIfEmpty(labels.Str("node.kubernetes.io/instance-type")),
			"cpuModel":          nodeCPUModel(labels),
			"conditions":        nodeConditions(n),
		}
		if handlersKnown {
			cells["virtHandler"] = handlers(name)
		}
		if loadKnown {
			l := loads[name]
			if l == nil {
				l = &load{} // read, and none on this node
			}
			cells["vmCount"] = l.count
			if !l.vcpuUnknown {
				cells["vcpuAllocated"] = l.vcpus
				if hasCPUAlloc {
					cells["cpuOvercommit"] = ratio(l.vcpus*1000, cpuAlloc)
				}
			}
			if !l.memUnknown {
				cells["memAllocated"] = l.mem
				if hasMemAlloc {
					cells["memOvercommit"] = ratio(l.mem, memAlloc)
				}
			}
		}
		rows = append(rows, Row{ID: name, Cells: cells})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}

// positive reads a quantity, giving nil when it is absent or not a positive number.
func positive(q string, parse func(string) (int64, bool)) Cell {
	if n, ok := parse(q); ok && n > 0 {
		return n
	}
	return nil
}

func nilUnless(ok bool, n int64) Cell {
	if !ok {
		return nil
	}
	return n
}

// ratio is num/den in whole hundredths, rounded to the nearest. den is not zero.
func ratio(num, den int64) int64 {
	return (num*200 + den) / (den * 2)
}

// nodeLoads adds up, for each node, the instances placed on it that have not
// finished. The sums are of what runs now (the instance's own topology and
// memory), falling back to its spec, never to the VM's. ok is false when the
// instances were not all read: a limited user sees only some namespaces, and a
// refused list is not an empty one.
func nodeLoads(s *snapshot.Snapshot) (map[string]*load, bool) {
	out := map[string]*load{}
	if !s.IsMissing(snapshot.ResVMIs) && (!s.Scope.FullRead || s.Refused(snapshot.ResVMIs)) {
		return nil, false
	}
	for _, vmi := range s.VMIs() {
		node := vmi.Str("status", "nodeName")
		if node == "" || vmi.Str("status", "phase") == "Succeeded" || vmi.Str("status", "phase") == "Failed" {
			continue
		}
		vcpus, hasVCPUs := vmiVCPUs(vmi)
		mem, hasMem := vmiMemory(vmi)
		// A running migration holds the instance's resources on both nodes.
		for _, at := range placements(vmi, node) {
			l := out[at]
			if l == nil {
				l = &load{}
				out[at] = l
			}
			l.count++
			if hasVCPUs {
				l.vcpus += vcpus
			} else {
				l.vcpuUnknown = true
			}
			if hasMem {
				l.mem += mem
			} else {
				l.memUnknown = true
			}
		}
	}
	return out, true
}

// placements are the nodes an instance holds resources on: the one it runs on
// and, while a migration is under way (not completed, not failed), its target.
func placements(vmi snapshot.Object, node string) []string {
	ms := vmi.Map("status", "migrationState")
	target := ms.Str("targetNode")
	completed, _ := ms["completed"].(bool)
	failed, _ := ms["failed"].(bool)
	if target == "" || target == node || completed || failed {
		return []string{node}
	}
	return []string{node, target}
}

// InstanceSize is what a running instance holds on its node: its vCPUs and its
// guest memory in bytes, each with whether it is known. It is the figure the
// Nodes table adds up, so a report that places an instance and the table that sums
// the node's load agree.
func InstanceSize(vmi snapshot.Object) (vcpus, memory int64, vcpusKnown, memoryKnown bool) {
	vcpus, vcpusKnown = vmiVCPUs(vmi)
	memory, memoryKnown = vmiMemory(vmi)
	return vcpus, memory, vcpusKnown, memoryKnown
}

func vmiVCPUs(vmi snapshot.Object) (int64, bool) {
	if n, ok := topologyProduct(vmi.Map("status", "currentCPUTopology")); ok {
		return n, true
	}
	if n, ok := topologyProduct(vmi.Map("spec", "domain", "cpu")); ok {
		return n, true
	}
	return parseCPUCores(vmi.Str("spec", "domain", "resources", "requests", "cpu"))
}

func vmiMemory(vmi snapshot.Object) (int64, bool) {
	for _, q := range []string{
		vmi.Str("status", "memory", "guestCurrent"),
		vmi.Str("spec", "domain", "memory", "guest"),
		vmi.Str("spec", "domain", "resources", "requests", "memory"),
	} {
		if n, ok := parseBytes(q); ok && n > 0 {
			return n, true
		}
	}
	return 0, false
}

// virtHandlers answers, per node name, whether virt-handler runs and is ready
// there. ok is false when the pods were not read, so that a node is never said
// to lack virt-handler for want of looking.
func virtHandlers(s *snapshot.Snapshot) (func(node string) Cell, bool) {
	// virt-handler lives in openshift-cnv, so it is known only if every namespace was read.
	if s.IsMissing(snapshot.ResPods) || !readEverywhere(s, snapshot.ResPods) {
		return nil, false
	}
	ready := map[string]bool{}
	present := map[string]bool{}
	for _, p := range s.Pods() {
		node := p.Str("spec", "nodeName")
		if node == "" || p.Str("metadata", "namespace") != "openshift-cnv" || p.Str("metadata", "labels", "kubevirt.io") != "virt-handler" {
			continue
		}
		present[node] = true
		for _, c := range p.List("status", "conditions") {
			if p.Str("status", "phase") == "Running" && c.Str("type") == "Ready" && c.Str("status") == "True" {
				ready[node] = true
			}
		}
	}
	return func(node string) Cell {
		switch {
		case ready[node]:
			return "Ready"
		case present[node]:
			return "Not ready"
		}
		return "Missing"
	}, true
}

const roleLabelPrefix = "node-role.kubernetes.io/"

func nodeRoles(labels snapshot.Object) Cell {
	var roles []string
	for k := range labels {
		if r, ok := strings.CutPrefix(k, roleLabelPrefix); ok && r != "" {
			roles = append(roles, r)
		}
	}
	if len(roles) == 0 {
		return "none"
	}
	sort.Strings(roles)
	return strings.Join(roles, ", ")
}

// nodeStatus is the Ready condition, then ", cordoned" when the node is
// marked unschedulable. A node that reports no Ready condition is not known.
func nodeStatus(n snapshot.Object) Cell {
	var status string
	for _, c := range n.List("status", "conditions") {
		if c.Str("type") != "Ready" {
			continue
		}
		switch c.Str("status") {
		case "True":
			status = "Ready"
		case "False":
			status = "Not ready"
		default:
			status = "Unknown"
		}
	}
	if status == "" {
		return nil
	}
	if cordoned, _ := n.Map("spec")["unschedulable"].(bool); cordoned {
		status += ", cordoned"
	}
	return status
}

// nodeTaints writes each taint as key=value:Effect, or key:Effect when the value
// is empty, sorted, so an empty value never leaves a stray "=".
func nodeTaints(n snapshot.Object) Cell {
	var out []string
	for _, t := range n.List("spec", "taints") {
		s := t.Str("key")
		if v := t.Str("value"); v != "" {
			s += "=" + v
		}
		out = append(out, s+":"+t.Str("effect"))
	}
	if len(out) == 0 {
		return "none"
	}
	sort.Strings(out)
	return strings.Join(out, ", ")
}

var problemConditions = []string{"MemoryPressure", "DiskPressure", "PIDPressure", "NetworkUnavailable"}

// nodeConditions lists the problem conditions that are true, and those whose
// status is unknown (said so). None when the node reports some and none is a
// problem; not known when it reports none of them.
func nodeConditions(n snapshot.Object) Cell {
	status := map[string]string{}
	for _, c := range n.List("status", "conditions") {
		status[c.Str("type")] = c.Str("status")
	}
	var out []string
	reported := false
	for _, t := range problemConditions {
		switch st, ok := status[t]; {
		case !ok:
		case st == "True":
			reported = true
			out = append(out, t)
		case st == "False":
			reported = true
		default:
			reported = true
			out = append(out, t+" (unknown)")
		}
	}
	switch {
	case !reported:
		return nil
	case len(out) == 0:
		return "none"
	}
	return strings.Join(out, ", ")
}

func yesNo(label string) Cell {
	switch label {
	case "true":
		return "Yes"
	case "false":
		return "No"
	}
	return nil
}

// nodeCPUModel is the host model KubeVirt found. The cpu-model labels list every
// model the node can offer, so none of those is the node's model.
func nodeCPUModel(labels snapshot.Object) Cell {
	const prefix = "host-model-cpu.node.kubevirt.io/"
	var models []string
	for k, v := range labels {
		if m, ok := strings.CutPrefix(k, prefix); ok && m != "" && v == "true" {
			models = append(models, m)
		}
	}
	if len(models) == 0 {
		return nil
	}
	sort.Strings(models)
	return models[0]
}

var metalProfile = regexp.MustCompile(`^[a-z0-9]+[-.]metal[-.]([0-9]+)x[0-9]+$`)

// nodeCores is the number of physical cores on the node. It is worked out only
// from two facts the node states itself: a bare metal profile name, which gives
// the logical processors (bx2d-metal-96x384 and mx3d.metal.64x512 have 96 and 64), and the hyper-threading
// label, which gives threads per core. Without both, or when the division does
// not come out whole, it is not known.
func nodeCores(n snapshot.Object) Cell {
	labels := n.Map("metadata", "labels")
	m := metalProfile.FindStringSubmatch(labels.Str("node.kubernetes.io/instance-type"))
	if m == nil {
		return nil
	}
	logical, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil || logical <= 0 {
		return nil
	}
	var threads int64
	switch labels.Str("feature.node.kubernetes.io/cpu-hardware_multithreading") {
	case "true":
		threads = 2
	case "false":
		threads = 1
	default:
		return nil
	}
	if logical%threads != 0 {
		return nil
	}
	// The profile name and the label are claims about the node; its own capacity
	// is what it reports. Without agreement the cores are not known.
	if capacity, ok := parseMilliCores(n.Str("status", "capacity", "cpu")); !ok || capacity != logical*1000 {
		return nil
	}
	return logical / threads
}
