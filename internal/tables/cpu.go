package tables

import (
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// cpuTable is "cpu" in data-model.md without the columns that need metrics
// (CPU used, CPU ready), which arrive with the metrics ticket. One row per VM.
func cpuTable() Table {
	return Table{
		ID:      "cpu",
		Title:   "CPU",
		About:   "One row per virtual machine. It shows how the VM's vCPUs are arranged and set up (sockets, cores, threads, pinning, requests and limits) next to the CPU the VM uses.",
		RVSheet: "vCPU",
		Columns: []Column{
			{Key: "vm", Label: "VM", RVToolsName: "VM", Type: TypeLink, Default: true, Filter: FilterText, Sort: true,
				LinkTable: "vms", LinkColumn: "name", Help: "Opens the VM's page.",
				Source:  "VirtualMachine metadata.name.",
				Unknown: "Never. Every VM has a name."},
			{Key: "namespace", Label: "Namespace", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The namespace the VM is in.",
				Source:  "VirtualMachine metadata.namespace.",
				Unknown: "Never. Every VM is in a namespace."},
			{Key: "sockets", Label: "Sockets", RVToolsName: "Sockets", Type: TypeInt, Default: true, Filter: FilterRange, Sort: true,
				Help:    "Virtual sockets the guest runs with, or the VM's setting when it is not running. A part the cluster leaves out counts as 1. Empty when only a vCPU count is set, because that does not say how they are arranged.",
				Source:  "The first of these that sets sockets, cores or threads: VirtualMachineInstance status.currentCPUTopology; VirtualMachine spec.template.spec.domain.cpu; VirtualMachineInstance spec.domain.cpu. A part that it leaves out counts as 1.",
				Unknown: "When none of them sets a topology, for example when only a vCPU count comes from an instance type or a CPU request."},
			{Key: "cores", Label: "Cores", RVToolsName: "Cores p/s", Type: TypeInt, Default: true, Filter: FilterRange, Sort: true,
				Help:    "Cores in each virtual socket. Empty when only a vCPU count is set.",
				Source:  "The first of these that sets sockets, cores or threads: VirtualMachineInstance status.currentCPUTopology; VirtualMachine spec.template.spec.domain.cpu; VirtualMachineInstance spec.domain.cpu. A part that it leaves out counts as 1.",
				Unknown: "When none of them sets a topology, for example when only a vCPU count comes from an instance type or a CPU request."},
			{Key: "threads", Label: "Threads", Type: TypeInt, Default: true, Filter: FilterRange, Sort: true,
				Help:    "Threads in each core. Empty when only a vCPU count is set.",
				Source:  "The first of these that sets sockets, cores or threads: VirtualMachineInstance status.currentCPUTopology; VirtualMachine spec.template.spec.domain.cpu; VirtualMachineInstance spec.domain.cpu. A part that it leaves out counts as 1.",
				Unknown: "When none of them sets a topology, for example when only a vCPU count comes from an instance type or a CPU request."},
			{Key: "vcpus", Label: "vCPUs", RVToolsName: "CPUs", Type: TypeInt, Default: true, Filter: FilterRange, Sort: true,
				Help:    "Running vCPUs when the VM runs; configured vCPUs otherwise. Sockets times cores times threads when those are known.",
				Source:  "VirtualMachineInstance status.currentCPUTopology (sockets times cores times threads) when the VM runs; otherwise the configured vCPUs, see vCPUs configured. The running instance wins when both exist.",
				Unknown: "When the instance reports no current topology and no configured vCPU count can be found."},
			{Key: "vcpusConfigured", Label: "vCPUs configured", Type: TypeInt, Filter: FilterRange, Sort: true,
				Help:    "vCPUs the VM is set to have. Differs from vCPUs while a change waits for the guest or cannot be applied.",
				Source:  "The first of these that gives a number: VirtualMachine spec.template.spec.domain.cpu (sockets times cores times threads); the instance type spec.cpu.guest; spec.template.spec.domain.resources.requests.cpu rounded up; then the same cpu and request fields of the running VirtualMachineInstance spec.domain. The instance type is read from the controller revision the VM names when it can be read, else from the live instance type.",
				Unknown: "When none of those places gives a vCPU count."},
			{Key: "maxSockets", Label: "Max sockets", Type: TypeInt, Filter: FilterRange, Sort: true,
				Help:    "The most sockets CPU hot-plug may add. Empty when nothing sets it.",
				Source:  "spec.domain.cpu.maxSockets of the running VirtualMachineInstance when the running instance has a domain spec, else of the VirtualMachine template; then the instance type spec.cpu.maxSockets. The first one greater than 0 wins.",
				Unknown: "When none of them sets it."},
			{Key: "model", Label: "CPU model", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The CPU model of the VM or its running instance. For a VM that is not running and sets none, the cluster default (the KubeVirt object's cpuModel, else host-model), marked as such. Empty when that object cannot be read.",
				Source:  "spec.domain.cpu.model of the running VirtualMachineInstance when the running instance has a domain spec, else of the VirtualMachine template, then the instance type spec.cpu.model. For a VM that is not running and sets none, the cluster default: KubeVirt spec.configuration.cpuModel, else host-model, shown with (cluster default) after it.",
				Unknown: "When a running instance reports no model; or the VM is not running, sets none and the KubeVirt object cannot be read; or the VM names an instance type that cannot be read."},
			{Key: "dedicatedCPUs", Label: "Dedicated CPUs", Type: TypeBadge, Filter: FilterEnum, Sort: true,
				Help:    "Whether each vCPU is pinned to a host CPU for this VM alone. Empty when the VM's instance type cannot be read.",
				Source:  "dedicatedCpuPlacement in spec.domain.cpu of the running VirtualMachineInstance when the running instance has a domain spec, else of the VirtualMachine template; or dedicatedCPUPlacement in the instance type spec.cpu. Yes when either is true; No when every place is known and none is true.",
				Unknown: "When the VM names an instance type that cannot be read and has no running instance, because the type may turn it on."},
			{Key: "isolateEmulatorThread", Label: "Isolated emulator thread", Type: TypeBadge, Filter: FilterEnum, Sort: true,
				Help:    "Whether QEMU's own thread gets a host CPU of its own. Empty when the VM's instance type cannot be read.",
				Source:  "isolateEmulatorThread in spec.domain.cpu of the running VirtualMachineInstance when the running instance has a domain spec, else of the VirtualMachine template; or in the instance type spec.cpu. Yes when either is true; No when every place is known and none is true.",
				Unknown: "When the VM names an instance type that cannot be read and has no running instance, because the type may turn it on."},
			{Key: "numa", Label: "NUMA", Type: TypeBadge, Filter: FilterEnum, Sort: true,
				Help:    "Whether the guest's NUMA layout follows the host's. Empty when the VM's instance type cannot be read.",
				Source:  "numa.guestMappingPassthrough in spec.domain.cpu of the running VirtualMachineInstance when the running instance has a domain spec, else of the VirtualMachine template; or in the instance type spec.cpu. When present it shows Guest mapping passthrough; otherwise No when every place is known.",
				Unknown: "When the VM names an instance type that cannot be read and has no running instance, because the type may set it."},
			{Key: "requests", Label: "CPU request", Type: TypeCores, Unit: "cores", Filter: FilterRange, Sort: true,
				Help:    "The CPU the VM asks the scheduler for. Empty when the VM sets none.",
				Source:  "resources.requests.cpu in spec.domain of the running VirtualMachineInstance when the running instance has a domain spec, else of the VirtualMachine template.",
				Unknown: "When the VM sets no CPU request, or the value is not a positive quantity."},
			{Key: "limits", Label: "CPU limit", Type: TypeCores, Unit: "cores", Filter: FilterRange, Sort: true,
				Help:    "The most CPU the VM may use. Empty when the VM sets none.",
				Source:  "resources.limits.cpu in spec.domain of the running VirtualMachineInstance when the running instance has a domain spec, else of the VirtualMachine template.",
				Unknown: "When the VM sets no CPU limit, or the value is not a positive quantity."},
			{Key: "usage", Label: "CPU used", Type: TypeCores, Unit: "cores", Default: true, Filter: FilterRange, Sort: true,
				Help:    "CPU the VM used over the last five minutes, in cores, from Prometheus. Empty when the VM is not running or Prometheus has no figure for it.",
				Source:  "Prometheus, template m1-cpu-used: the rate over five minutes of kubevirt_vmi_cpu_usage_seconds_total, summed for the VM.",
				Unknown: "When the VM has no running instance, Prometheus was not read, or Prometheus has no series for it."},
			{Key: "ready", Label: "CPU ready %", Type: TypeRatio, Default: true, Filter: FilterRange, Sort: true,
				Help:    "How long the VM's vCPUs waited in the host's run queue for a CPU, as a percent of one vCPU's time, over the last five minutes. Linux guests show the same wait as steal time; VMware calls it ready time." + metricsEmpty,
				Source:  "Prometheus, template m2-cpu-ready: 100 times the rate over five minutes of kubevirt_vmi_vcpu_delay_seconds_total, summed for the VM, divided by the number of vCPUs.",
				Unknown: "When the VM has no running instance, Prometheus was not read, or Prometheus has no series for it."},
			{Key: "node", Label: "Node", RVToolsName: "Host", Type: TypeLink, Filter: FilterEnum, Sort: true,
				LinkTable: "nodes", LinkColumn: "name",
				Help:    "The node the VM runs on. Empty when the VM is not running. Opens the node in the Nodes table.",
				Source:  "VirtualMachineInstance status.nodeName.",
				Unknown: "When the VM has no running instance, or the instance has no node name yet. A stopped VM has no node."},
		},
		Needs: snapshot.ResVMs,
		Rows:  cpuRows,
	}
}

func cpuRows(s *snapshot.Snapshot) []Row {
	if s == nil {
		return nil
	}
	look := newLookup(s)
	look.cpuModel = defaultCPUModel(s)
	rows := make([]Row, 0, len(s.VMs()))
	for _, vm := range sortedVMs(s) {
		v := look.view(vm)
		rows = append(rows, Row{ID: v.ns + "/" + v.name, Cells: v.cpuCells()})
	}
	return rows
}

func (v vmView) cpuCells() map[string]Cell {
	own, fromType := v.domainPart("cpu")
	res, _ := v.domainPart("resources")
	known := v.settled()
	cells := map[string]Cell{
		"vm":              v.name,
		"namespace":       v.ns,
		"vcpus":           v.vcpus(),
		"vcpusConfigured": cellOf(v.configuredVCPUs()),
		"model":           v.cpuModel(own, fromType),
		// The instance type spells its pinning key differently from a domain spec.
		"dedicatedCPUs":         flagCell(known, isTrue(own, "dedicatedCpuPlacement") || isTrue(fromType, "dedicatedCPUPlacement")),
		"isolateEmulatorThread": flagCell(known, isTrue(own, "isolateEmulatorThread") || isTrue(fromType, "isolateEmulatorThread")),
		"numa":                  v.numa(own, fromType, known),
		"requests":              positive(res.Str("requests", "cpu"), parseMilliCores),
		"limits":                positive(res.Str("limits", "cpu"), parseMilliCores),
		"node":                  nilIfEmpty(v.vmi.Str("status", "nodeName")),
		"sockets":               nil, "cores": nil, "threads": nil, "maxSockets": nil,
	}
	if s, c, t, ok := v.topology(); ok {
		cells["sockets"], cells["cores"], cells["threads"] = s, c, t
	}
	for _, o := range []snapshot.Object{own, fromType} {
		if n, ok := o.Int("maxSockets"); ok && n > 0 {
			cells["maxSockets"] = n
			break
		}
	}
	return cells
}

// defaultCPUModel is the cluster's default CPU model: the KubeVirt object's
// cpuModel, else host-model, which KubeVirt uses when none is set. "" when the
// object was not read, so the default is never a guess.
func defaultCPUModel(s *snapshot.Snapshot) string {
	kvs := s.Of(snapshot.ResKubeVirt)
	if len(kvs) == 0 {
		return ""
	}
	if m := kvs[0].Str("spec", "configuration", "cpuModel"); m != "" {
		return m
	}
	return "host-model"
}

// cpuModel is the VM's or its instance's model. KubeVirt writes the model into
// every instance, so a running VM takes it from there and an instance with none
// is not known. A VM with no instance and no model of its own shows the cluster
// default marked as such; not known when the default cannot be read, or an
// unread instance type may set the model.
func (v vmView) cpuModel(own, fromType snapshot.Object) Cell {
	if m := firstString(own.Str("model"), fromType.Str("model")); m != "" {
		return m
	}
	if v.vmi == nil && v.settled() && v.l.cpuModel != "" {
		return v.l.cpuModel + " (cluster default)"
	}
	return nil
}

func firstString(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

func (v vmView) numa(own, fromType snapshot.Object, known bool) Cell {
	if own.Has("numa", "guestMappingPassthrough") || fromType.Has("numa", "guestMappingPassthrough") {
		return "Guest mapping passthrough"
	}
	return flagCell(known, false)
}

// topology is the sockets, cores and threads the VM runs with, else those it is
// set to: the instance's current topology, the VM's own, the instance's spec. A
// part left out is 1. A VM that only gives a vCPU count (a request or an
// instance type) has no topology to show.
func (v vmView) topology() (sockets, cores, threads int64, ok bool) {
	for _, o := range []snapshot.Object{v.vmi.Map("status", "currentCPUTopology"), v.tpl.Map("domain", "cpu"), v.vmi.Map("spec", "domain", "cpu")} {
		if _, set := topologyProduct(o); !set {
			continue
		}
		part := func(k string) int64 {
			if n, ok := o.Int(k); ok {
				return n
			}
			return 1
		}
		return part("sockets"), part("cores"), part("threads"), true
	}
	return 0, 0, 0, false
}
