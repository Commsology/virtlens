package tables

import (
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// memoryTable is "memory" in data-model.md without the columns that need
// metrics (memory used, balloon, swap, launcher overhead), which arrive with the
// metrics ticket. One row per VM.
func memoryTable() Table {
	return Table{
		ID:      "memory",
		Title:   "Memory",
		About:   "One row per virtual machine. It shows the memory the VM has, the memory it is set to have, the memory it asks for and how much of it the guest uses.",
		RVSheet: "vMemory",
		Columns: []Column{
			{Key: "vm", Label: "VM", RVToolsName: "VM", Type: TypeLink, Default: true, Filter: FilterText, Sort: true,
				LinkTable: "vms", LinkColumn: "name", Help: "Opens the VM's page.",
				Source:  "VirtualMachine metadata.name.",
				Unknown: "Never. Every VM has a name."},
			{Key: "namespace", Label: "Namespace", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The namespace the VM is in.",
				Source:  "VirtualMachine metadata.namespace.",
				Unknown: "Never. Every VM is in a namespace."},
			{Key: "guest", Label: "Memory", RVToolsName: "Size MiB", Type: TypeBytes, Unit: "bytes", Default: true, Filter: FilterRange, Sort: true,
				Help:    "Memory the guest has now when the VM runs; configured memory otherwise.",
				Source:  "VirtualMachineInstance status.memory.guestCurrent when it is greater than 0; otherwise the configured memory, see Memory configured. The running instance wins when both exist.",
				Unknown: "When the instance reports no current memory and no configured memory can be found."},
			{Key: "used", Label: "Memory used", Type: TypeBytes, Unit: "bytes", Default: true, Filter: FilterRange, Sort: true,
				Help:    memUsedHelp,
				Source:  "Prometheus, template m3-mem-used: kubevirt_vmi_memory_available_bytes minus kubevirt_vmi_memory_usable_bytes, summed for the VM.",
				Unknown: "When the VM has no running instance, Prometheus was not read, or the guest reports no memory counters (no figure is shown then, never the host process size)."},
			{Key: "usedReason", Label: "Memory used: why not known", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "Why Memory used is empty although the VM runs and Prometheus answered: the guest reports no memory statistics (balloon). Empty when Memory used has a figure.",
				Source:  "A fixed sentence that VirtLens sets; it is not read from the cluster. It is set when the VM runs, Prometheus answered and Memory used has no figure.",
				Unknown: "When Memory used has a figure, the VM has no running instance, or Prometheus was not reached."},
			{Key: "hostResident", Label: "Host process size (includes hypervisor overhead)", Type: TypeBytes, Unit: "bytes", Filter: FilterRange, Sort: true,
				Help:    "The resident size of the VM's process on the host (the virt-launcher pod's QEMU). It includes the hypervisor's own overhead and the guest's caches, so it can be larger than the memory the guest has, and it is not the guest's memory in use. Empty when the VM is not running or Prometheus has no figure for it.",
				Source:  "Prometheus, template m3-mem-resident: kubevirt_vmi_memory_resident_bytes, summed for the VM.",
				Unknown: "When the VM has no running instance, Prometheus was not read, or it has no series for the VM."},
			{Key: "guestConfigured", Label: "Memory configured", Type: TypeBytes, Unit: "bytes", Filter: FilterRange, Sort: true,
				Help:    "Memory the VM is set to have. Differs from Memory while a change waits for the guest.",
				Source:  "The first of these that gives a size: VirtualMachine spec.template.spec.domain.memory.guest; the instance type spec.memory.guest; spec.template.spec.domain.resources.requests.memory; then the memory.guest and requests.memory of the running VirtualMachineInstance spec.domain. The instance type is read from the controller revision the VM names when it can be read, else from the live instance type.",
				Unknown: "When none of those places gives a size."},
			{Key: "guestRequested", Label: "Memory requested", Type: TypeBytes, Unit: "bytes", Filter: FilterRange, Sort: true,
				Help:    "The memory the running instance was asked to give the guest. Empty when the VM is not running.",
				Source:  "VirtualMachineInstance status.memory.guestRequested, when it is a positive size.",
				Unknown: "When the VM has no running instance, or the instance reports none."},
			{Key: "maxGuest", Label: "Max memory", Type: TypeBytes, Unit: "bytes", Filter: FilterRange, Sort: true,
				Help:    "The most memory hot-plug may give the guest. Empty when nothing sets it.",
				Source:  "spec.domain.memory.maxGuest of the running VirtualMachineInstance when the running instance has a domain spec, else of the VirtualMachine template; then the instance type spec.memory.maxGuest. The first positive size wins.",
				Unknown: "When none of them sets it."},
			{Key: "requests", Label: "Memory request", Type: TypeBytes, Unit: "bytes", Filter: FilterRange, Sort: true,
				Help:    "The memory the VM asks the scheduler for. Empty when the VM sets none.",
				Source:  "resources.requests.memory in spec.domain of the running VirtualMachineInstance when the running instance has a domain spec, else of the VirtualMachine template.",
				Unknown: "When the VM sets no memory request, or the value is not a positive size."},
			{Key: "limits", Label: "Memory limit", Type: TypeBytes, Unit: "bytes", Filter: FilterRange, Sort: true,
				Help:    "The most memory the VM's pod may use. Empty when the VM sets none.",
				Source:  "resources.limits.memory in spec.domain of the running VirtualMachineInstance when the running instance has a domain spec, else of the VirtualMachine template.",
				Unknown: "When the VM sets no memory limit, or the value is not a positive size."},
			{Key: "hugepages", Label: "Huge pages", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "The huge page size the guest memory is backed with, or none. Empty when the VM's instance type cannot be read.",
				Source:  "spec.domain.memory.hugepages.pageSize of the running VirtualMachineInstance when the running instance has a domain spec, else of the VirtualMachine template; then the instance type spec.memory.hugepages.pageSize. Shows none when nothing sets it and every place is known.",
				Unknown: "When nothing sets it and the VM names an instance type that cannot be read, with no running instance."},
			{Key: "overcommitPercent", Label: "Memory overcommit %", Type: TypeInt, Filter: FilterRange, Sort: true,
				Help:    "The cluster-wide setting from the HyperConverged object: how much of a VM's memory the scheduler counts, in percent. The same for every VM. Empty when the object cannot be read or does not set it.",
				Source:  "HyperConverged spec.higherWorkloadDensity.memoryOvercommitPercentage. The same figure is in every row.",
				Unknown: "When the HyperConverged object cannot be read or does not set a positive figure."},
		},
		Needs: snapshot.ResVMs,
		Rows:  memoryRows,
	}
}

func memoryRows(s *snapshot.Snapshot) []Row {
	if s == nil {
		return nil
	}
	look := newLookup(s)
	overcommit := overcommitPercent(s)
	rows := make([]Row, 0, len(s.VMs()))
	for _, vm := range sortedVMs(s) {
		v := look.view(vm)
		rows = append(rows, Row{ID: v.ns + "/" + v.name, Cells: v.memoryCells(overcommit)})
	}
	return rows
}

// overcommitPercent is the HyperConverged object's memory overcommit
// percentage, not known when the object was not read or does not set one.
func overcommitPercent(s *snapshot.Snapshot) Cell {
	for _, h := range s.Of(snapshot.ResHyperConverged) {
		if n, ok := h.Int("spec", "higherWorkloadDensity", "memoryOvercommitPercentage"); ok && n > 0 {
			return n
		}
	}
	return nil
}

func (v vmView) memoryCells(overcommit Cell) map[string]Cell {
	own, fromType := v.domainPart("memory")
	res, _ := v.domainPart("resources")
	hugepages := nilIfEmpty(firstString(own.Str("hugepages", "pageSize"), fromType.Str("hugepages", "pageSize")))
	if hugepages == nil && v.settled() {
		hugepages = "none"
	}
	return map[string]Cell{
		"vm":                v.name,
		"namespace":         v.ns,
		"guest":             v.memory(),
		"guestConfigured":   cellOf(v.configuredMemory()),
		"guestRequested":    firstBytes(v.vmi.Str("status", "memory", "guestRequested")),
		"maxGuest":          firstBytes(own.Str("maxGuest"), fromType.Str("maxGuest")),
		"requests":          firstBytes(res.Str("requests", "memory")),
		"limits":            firstBytes(res.Str("limits", "memory")),
		"hugepages":         hugepages,
		"overcommitPercent": overcommit,
	}
}
