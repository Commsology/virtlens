package tables

import (
	"net/netip"
	"slices"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// vmsTable is "vms" in data-model.md: one row per VirtualMachine. Running
// facts come from the VirtualMachineInstance, configured facts from the VM.
func vmsTable() Table {
	return Table{
		ID:      "vms",
		Title:   "Virtual machines",
		About:   "One row per virtual machine (VirtualMachine object). It is the main inventory: each row sums up one VM's size, state, network address, storage and set-up.",
		RVSheet: "vInfo",
		Columns: []Column{
			{Key: "name", Search: SearchText, Label: "VM", RVToolsName: "VM", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The name of the VM.",
				Source:  "VirtualMachine metadata.name.",
				Unknown: "Never. Every VM has a name."},
			{Key: "namespace", Search: SearchText, Label: "Namespace", RVToolsName: "Resource pool", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The namespace the VM is in.",
				Source:  "VirtualMachine metadata.namespace.",
				Unknown: "Never. Every VM is in a namespace."},
			{Key: "status", Label: "Status", RVToolsName: "Powerstate", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The VM's printable status as OpenShift reports it.",
				Source:  "VirtualMachine status.printableStatus.",
				Unknown: "When the VM object has no printable status."},
			{Key: "vcpus", Label: "vCPUs", RVToolsName: "CPUs", Type: TypeInt, Default: true, Filter: FilterRange, Sort: true,
				Help:    "Running vCPUs when the VM runs; configured vCPUs otherwise.",
				Source:  "VirtualMachineInstance status.currentCPUTopology (sockets times cores times threads) when the VM runs; otherwise the configured vCPUs, see vCPUs configured. The running instance wins when both exist.",
				Unknown: "When the instance reports no current topology and no configured vCPU count can be found."},
			{Key: "memory", Label: "Memory", RVToolsName: "Memory", Type: TypeBytes, Unit: "bytes", Default: true, Filter: FilterRange, Sort: true,
				Help:    "Memory the guest has now when the VM runs; configured memory otherwise.",
				Source:  "VirtualMachineInstance status.memory.guestCurrent when it is greater than 0; otherwise the configured memory, see Memory configured. The running instance wins when both exist.",
				Unknown: "When the instance reports no current memory and no configured memory can be found."},
			{Key: "node", Search: SearchText, Label: "Node", RVToolsName: "Host", Type: TypeLink, Default: true, Filter: FilterEnum, Sort: true,
				LinkTable: "nodes", LinkColumn: "name",
				Help:    "The node the VM runs on. Empty when the VM is not running. Opens the node in the Nodes table.",
				Source:  "VirtualMachineInstance status.nodeName.",
				Unknown: "When the VM has no running instance, or the instance has no node name yet. A stopped VM has no node."},
			{Key: "ip", Search: SearchIP, Label: "Primary IP", RVToolsName: "Primary IP Address", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The first address that is not link-local, on the primary network when there is one. Needs a running VM.",
				Source:  "VirtualMachineInstance status.interfaces: the ipAddress, then the ipAddresses, of the primary interface. The primary interface is the one on the multus default network, else the pod network, else the first interface; if it has no usable address, the first interface that has one. Link-local and loopback addresses are skipped, and so are loopback interfaces.",
				Unknown: "When the VM has no running instance, or the instance reports no usable address on any interface."},
			{Key: "os", Label: "Guest OS", RVToolsName: "OS according to the VMware Tools", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "From the guest agent when it is connected; otherwise from the VM's template or preference.",
				Source:  "VirtualMachineInstance status.guestOSInfo.prettyName; else the VirtualMachine annotation vm.kubevirt.io/os in spec.template.metadata.annotations; else VirtualMachine spec.preference.name. The first one found wins, so the guest's own report wins.",
				Unknown: "When none of the three is set."},
			{Key: "agent", Label: "Guest agent", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Whether the QEMU guest agent is connected. Empty when the VM is not running.",
				Source:  "VirtualMachineInstance status.conditions, the condition of type AgentConnected: Connected when its status is True, else Not connected.",
				Unknown: "When the VM has no running instance."},
			{Key: "cpuUsage", Label: "CPU used", Type: TypeCores, Unit: "cores", Default: true, Filter: FilterRange, Sort: true,
				Help:    "CPU the VM used over the last five minutes, in cores, from Prometheus. Empty when the VM is not running or Prometheus has no figure for it." + metricsEmpty,
				Source:  "Prometheus, template m1-cpu-used: the rate over five minutes of kubevirt_vmi_cpu_usage_seconds_total, summed for the VM.",
				Unknown: "When the VM has no running instance, Prometheus was not read, or Prometheus has no series for it."},
			{Key: "cpuReady", Label: "CPU ready %", Type: TypeRatio, Filter: FilterRange, Sort: true,
				Help:    "How long the VM's vCPUs waited in the host's run queue for a CPU, as a percent of one vCPU's time, over the last five minutes. Linux guests show the same wait as steal time; VMware calls it ready time." + metricsEmpty,
				Source:  "Prometheus, template m2-cpu-ready: 100 times the rate over five minutes of kubevirt_vmi_vcpu_delay_seconds_total, summed for the VM, divided by the number of vCPUs.",
				Unknown: "When the VM has no running instance, Prometheus was not read, or Prometheus has no series for it."},
			{Key: "memUsage", Label: "Memory used", Type: TypeBytes, Unit: "bytes", Default: true, Filter: FilterRange, Sort: true,
				Help:    memUsedHelp,
				Source:  "Prometheus, template m3-mem-used: kubevirt_vmi_memory_available_bytes minus kubevirt_vmi_memory_usable_bytes, summed for the VM.",
				Unknown: "When the VM has no running instance, Prometheus was not read, or the guest reports no memory counters (no figure is shown then, never the host process size)."},
			{Key: "netRx", Label: "Network in (per second)", Type: TypeBytes, Unit: "bytes", Filter: FilterRange, Sort: true,
				Help:    "Bytes the VM's network interfaces received each second, over the last five minutes, added up." + metricsEmpty,
				Source:  "Prometheus, template m4-net-rx: the rate over five minutes of kubevirt_vmi_network_receive_bytes_total for each interface of the VM, added up. The interfaces are the instance's list, else the VM's, else the default pod network.",
				Unknown: "When the VM has no running instance, Prometheus was not read, or any one interface has no series (a partial total is never shown)."},
			{Key: "netTx", Label: "Network out (per second)", Type: TypeBytes, Unit: "bytes", Filter: FilterRange, Sort: true,
				Help:    "Bytes the VM's network interfaces sent each second, over the last five minutes, added up." + metricsEmpty,
				Source:  "Prometheus, template m5-net-tx: the rate over five minutes of kubevirt_vmi_network_transmit_bytes_total for each interface of the VM, added up. The interfaces are the instance's list, else the VM's, else the default pod network.",
				Unknown: "When the VM has no running instance, Prometheus was not read, or any one interface has no series (a partial total is never shown)."},
			{Key: "iopsRead", Label: "Read IOPS", Type: TypeRatio, Filter: FilterRange, Sort: true,
				Help:    "Read operations each second over the last five minutes, added up over the VM's drives." + metricsEmpty,
				Source:  "Prometheus, template m6-iops-read: the rate over five minutes of kubevirt_vmi_storage_iops_read_total for each drive of the VM, added up. The drives are the instance's disk list, else the VM's.",
				Unknown: "When the VM has no running instance, Prometheus was not read, any one drive has no series, or the VM lists no disk."},
			{Key: "iopsWrite", Label: "Write IOPS", Type: TypeRatio, Filter: FilterRange, Sort: true,
				Help:    "Write operations each second over the last five minutes, added up over the VM's drives." + metricsEmpty,
				Source:  "Prometheus, template m6-iops-write: the rate over five minutes of kubevirt_vmi_storage_iops_write_total for each drive of the VM, added up. The drives are the instance's disk list, else the VM's.",
				Unknown: "When the VM has no running instance, Prometheus was not read, any one drive has no series, or the VM lists no disk."},
			// Hidden by default except Provisioned storage and Disks, which docs/data-model.md marks bold.
			{Key: "vcpusConfigured", Label: "vCPUs configured", Type: TypeInt, Filter: FilterRange, Sort: true,
				Help:    "vCPUs the VM is set to have: its own setting, else its instance type's, taken from the revision the VM names when it can be read, else from the live instance type, which may have changed since. Differs from vCPUs while a change waits for the guest or cannot be applied.",
				Source:  "The first of these that gives a number: VirtualMachine spec.template.spec.domain.cpu (sockets times cores times threads); the instance type spec.cpu.guest; spec.template.spec.domain.resources.requests.cpu rounded up; then the same cpu and request fields of the running VirtualMachineInstance spec.domain. The instance type is read from the controller revision the VM names when it can be read, else from the live instance type.",
				Unknown: "When none of those places gives a vCPU count."},
			{Key: "memoryConfigured", Label: "Memory configured", Type: TypeBytes, Unit: "bytes", Filter: FilterRange, Sort: true,
				Help:    "Memory the VM is set to have, from its own setting or its instance type (the revision the VM names when it can be read, else the live instance type). Differs from Memory while a change waits for the guest.",
				Source:  "The first of these that gives a size: VirtualMachine spec.template.spec.domain.memory.guest; the instance type spec.memory.guest; spec.template.spec.domain.resources.requests.memory; then the memory.guest and requests.memory of the running VirtualMachineInstance spec.domain. The instance type is read from the controller revision the VM names when it can be read, else from the live instance type.",
				Unknown: "When none of those places gives a size."},
			{Key: "storage", Label: "Provisioned storage", RVToolsName: "Provisioned MiB", Default: true, Type: TypeBytes, Unit: "bytes", Filter: FilterRange, Sort: true, LowerBoundColumn: "storageUncounted",
				Help:    "Size of the VM's disks that hold data: data volumes, claims and empty disks. From the running instance when there is one, else from the requested size. Cloud-init, config map, secret and similar volumes are not storage and add nothing, so a VM with only those has 0, as has a VM with no volumes. Not known when one of those disks has no readable size, and when the only storage the VM has is of a kind with no readable size (container disk, host disk). When a VM has such a disk beside sized ones the total is shown as N+ (at least that much): that disk is not counted.",
				Source:  "The sum of the sizes of the VM's volumes in VirtualMachine spec.template.spec.volumes that are a dataVolume, a persistentVolumeClaim or an emptyDisk. A claim size is the capacity the running instance reports in status.volumeStatus; else the size requested in the VM's dataVolumeTemplates. An emptyDisk size is its capacity. Volumes that are cloud-init, config map, secret, service account, downward API, sysprep or downward metrics are not storage and add nothing. A volume hot-plugged to the running instance only, not in the VM's spec, is not counted.",
				Unknown: "A dash when the size of any dataVolume, persistentVolumeClaim or emptyDisk volume is not known, or when the only storage the VM has is a containerDisk, hostDisk, ephemeral, memoryDump or a kind this version does not know. Shown as N+ (at least that much) when the VM also has one of those beside sized volumes. 0 for a VM with no volumes, or only volumes that are not storage."},
			{Key: "storageUncounted", Label: "Storage may be more", Type: TypeBadge, Filter: FilterEnum, Sort: true,
				Help:    "Yes when the VM has a disk of a kind with no readable size (container disk, host disk), so its Provisioned storage leaves that disk out. A VM whose only storage is of that kind has no Provisioned storage figure at all and is Yes too, so filtering on Yes also returns VMs whose storage is not known.",
				Source:  "VirtualMachine spec.template.spec.volumes: Yes when a volume is a containerDisk, hostDisk, ephemeral, memoryDump or a kind this version does not know.",
				Unknown: "Never: the cell is empty when no such volume is listed, and a VM whose spec cannot be read has none."},
			{Key: "disks", Label: "Disks", RVToolsName: "Disks", Default: true, Type: TypeInt, Filter: FilterRange, Sort: true,
				Help:    "Number of disks in the VM's spec.",
				Source:  "The number of entries in VirtualMachine spec.template.spec.domain.devices.disks; if the VM lists none, the number in the running instance's spec.domain.devices.disks.",
				Unknown: "When neither the VM nor the instance lists a disk."},
			{Key: "nics", Label: "NICs", RVToolsName: "NICs", Type: TypeInt, Filter: FilterRange, Sort: true,
				Help:    "Number of network interfaces. A VM that lists none gets the default pod network unless it turns that off.",
				Source:  "The number of entries in VirtualMachine spec.template.spec.domain.devices.interfaces; if the VM lists none, the number in the running instance's spec. If neither lists any, 1 for the default pod network, or 0 when autoattachPodInterface is false.",
				Unknown: "When the VM has no template spec and no instance lists an interface."},
			{Key: "ips", Search: SearchIP, Label: "All IPs", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "Every address the guest reports, link-local ones left out. Needs a running VM with the guest agent.",
				Source:  "VirtualMachineInstance status.interfaces: every ipAddress and ipAddresses value, each shown once. Link-local and loopback addresses are skipped, and so are loopback interfaces.",
				Unknown: "When the VM has no running instance, or the instance reports no usable address."},
			{Key: "osConfigured", Label: "OS from template", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "The OS the VM's template, preference or instance says it is for, whatever the guest reports.",
				Source:  "The first of these that is set: the VirtualMachine annotation vm.kubevirt.io/os in spec.template.metadata.annotations; VirtualMachine spec.preference.name; the same annotation on the VirtualMachineInstance.",
				Unknown: "When none of the three is set."},
			{Key: "hostname", Search: SearchText, Label: "Hostname", RVToolsName: "DNS Name", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "The hostname in the VM's spec, else the VM's name. The name the guest itself reports needs the guest agent read, which is not done yet.",
				Source:  "VirtualMachine spec.template.spec.hostname; else the VM's name (metadata.name). The name the guest reports about itself is not read.",
				Unknown: "Never. The VM's name is the fallback."},
			{Key: "runStrategy", Label: "Run strategy", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "The run strategy that says when the VM runs: Always, RerunOnFailure, Manual, Halted or Once. Older VMs say running true or false, shown as Always or Halted.",
				Source:  "VirtualMachine spec.runStrategy; else spec.running, where true shows Always and false shows Halted.",
				Unknown: "When the VM sets neither spec.runStrategy nor spec.running."},
			{Key: "evictionStrategy", Label: "Eviction strategy", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "What happens to the VM when its node is drained. When the VM does not set it, the running instance's value is shown, marked as the cluster default.",
				Source:  "VirtualMachine spec.template.spec.evictionStrategy; else the running VirtualMachineInstance spec.evictionStrategy, shown with (cluster default) after it. The VM's own value wins.",
				Unknown: "When the VM does not set it and the VM has no running instance, or the instance has none."},
			{Key: "liveMigratable", Label: "Live-migratable", Type: TypeBadge, Filter: FilterEnum, Sort: true,
				Help:    "Whether the running VM can move to another node while it runs. The reason when not is in the VM's drawer.",
				Source:  "VirtualMachineInstance status.conditions, the condition of type LiveMigratable: Yes when its status is True, No when it is False.",
				Unknown: "When the VM has no running instance, or the instance has no such condition, or the condition is neither True nor False."},
			{Key: "storageLiveMigratable", Label: "Storage migratable", Type: TypeBadge, Filter: FilterEnum, Sort: true,
				Help:    "Whether the running VM's storage can move to another storage class while it runs.",
				Source:  "VirtualMachineInstance status.conditions, the condition of type StorageLiveMigratable: Yes when its status is True, No when it is False.",
				Unknown: "When the VM has no running instance, or the instance has no such condition, or the condition is neither True nor False."},
			{Key: "instancetype", Label: "Instance type", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "The instance type the VM is sized by, if any.",
				Source:  "VirtualMachine spec.instancetype.name.",
				Unknown: "When the VM names no instance type. The VM is then sized by its own settings."},
			{Key: "preference", Label: "Preference", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "The preference the VM takes its defaults from, if any.",
				Source:  "VirtualMachine spec.preference.name.",
				Unknown: "When the VM names no preference."},
			{Key: "machineType", Label: "Machine type", RVToolsName: "HW version", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "The virtual machine type. The running instance's, else the one in the VM's spec.",
				Source:  "VirtualMachineInstance status.machine.type when the VM runs; else VirtualMachine spec.template.spec.domain.machine.type. The running instance wins when both exist.",
				Unknown: "When the VM sets none and the running instance, if any, reports none."},
			{Key: "firmware", Label: "Firmware", RVToolsName: "Firmware", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "bios, efi or efi with secure boot. Empty when a preference may decide it and the VM is not running.",
				Source:  "The bootloader in VirtualMachine spec.template.spec.domain.firmware.bootloader; if the VM has none, the one in the VirtualMachineInstance spec.domain.firmware.bootloader. An efi bootloader shows efi, or efi (secure boot) when secureBoot is true; a bios bootloader shows bios. With no bootloader anywhere the value is bios.",
				Unknown: "When no bootloader is set, the VM is not running and it names a preference, because the preference may decide this. A VM with no preference and no setting shows the default."},
			{Key: "tpm", Label: "vTPM", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "Whether the VM has a virtual TPM, and whether its state persists.",
				Source:  "The tpm entry in VirtualMachine spec.template.spec.domain.devices; if the VM has none, the one in the VirtualMachineInstance spec.domain.devices. enabled false shows No; persistent true shows Yes (persistent); any other entry shows Yes. With no entry anywhere the value is No.",
				Unknown: "A dash when the VM has no tpm entry in its template, no running instance exists and the VM names a preference, because the preference may add a vTPM. A VM with no tpm entry and no preference, or with a running instance that has none, shows No."},
			{Key: "source", Label: "Source", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "Where the VM came from: a template, an MTV migration, a clone of a disk or snapshot, or created directly.",
				Source:  "A rule that VirtLens applies to the VirtualMachine. The first of these that matches wins. One: the labels `plan` and `vmID` are both present, which means an MTV migration. Two: the label `vm.kubevirt.io/template` is present, which shows Template. Three: a `spec.dataVolumeTemplates` entry whose source is a pvc or a snapshot, which shows Cloned from. Four: a data volume template whose `sourceRef` is of kind DataSource, which shows Created: from. Five: the root disk's data volume has a pvc source, or its claim carries the annotation `k8s.io/CloneRequest`, which shows Cloned from. If none matches, the value is Created. For example, a VM made from the template `rhel9-server-small` shows `Template: rhel9-server-small`.",
				Unknown: "Never. A VM that matches no rule shows Created."},
			{Key: "created", Filter: FilterNone, Label: "Created", RVToolsName: "Creation date", Type: TypeTime, Sort: true,
				Help:    "When the VM object was created.",
				Source:  "VirtualMachine metadata.creationTimestamp.",
				Unknown: "When the object has no creation timestamp."},
			{Key: "started", Filter: FilterNone, Label: "Started", Type: TypeTime, Sort: true,
				Help:    "When the running instance reached Running. Empty when the VM is not running.",
				Source:  "VirtualMachineInstance status.phaseTransitionTimestamps: the time of the last entry whose phase is Running.",
				Unknown: "When the VM has no running instance, or the instance has no Running entry."},
			{Key: "uptime", Label: "Uptime", Type: TypeDuration, Unit: "seconds", Filter: FilterRange, Sort: true,
				Help:    "Time from Started to when the cluster was read. Empty when the VM is not running.",
				Source:  "Worked out: the time the cluster was read, minus Started, in seconds.",
				Unknown: "When Started is not known, or the read time is not known or is earlier than Started."},
			{Key: "labels", Search: SearchLabels, Label: "Labels", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "The VM's own labels. Labels the platform sets (kubevirt.io/, vm.kubevirt.io/, kubemacpool.io/, app.kubernetes.io/managed-by) are left out.",
				Source:  "VirtualMachine metadata.labels, written as key=value in key order. Labels the platform sets are left out.",
				Unknown: "When the VM has no labels, or only platform labels."},
			{Key: "annotations", Label: "Annotations", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "The VM's annotations.",
				Source:  "VirtualMachine metadata.annotations, written as key=value in key order.",
				Unknown: "When the VM has no annotations."},
			{Key: "restartRequired", Label: "Restart needed", Type: TypeBadge, Filter: FilterEnum, Sort: true,
				Help:    "Whether a change to the VM waits for a restart.",
				Source:  "VirtualMachine status.conditions, the condition of type RestartRequired: Yes when its status is True, otherwise No.",
				Unknown: "When the VM object has no status."},
			{Key: "uid", Label: "UID", RVToolsName: "VM UUID", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "The firmware UUID when the VM sets one, else the object's UID.",
				Source:  "VirtualMachine spec.template.spec.domain.firmware.uuid; else metadata.uid. The firmware UUID wins when both exist.",
				Unknown: "When the VM sets no firmware UUID and the object has no UID."},
		},
		Needs: snapshot.ResVMs,
		Rows:  vmRows,
	}
}

func vmRows(s *snapshot.Snapshot) []Row {
	if s == nil {
		return nil
	}
	look := newLookup(s)
	hidden := vmSearchOnly(s)
	rows := make([]Row, 0, len(s.VMs()))
	for _, vm := range s.VMs() {
		v := look.view(vm)
		id := v.ns + "/" + v.name
		rows = append(rows, Row{ID: id, Cells: v.cells(), SearchOnly: hidden[id]})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}

// vmSearchOnly gathers, for each VM ("<namespace>/<name>"), the MAC addresses of
// its NICs and the storage classes of its disks, so the VMs table's search finds
// them without a column for either. Both are read from the NICs and Disks tables'
// rows, so the two never disagree.
func vmSearchOnly(s *snapshot.Snapshot) map[string][]string {
	out := map[string][]string{}
	add := func(rows []Row, column string) {
		for _, r := range rows {
			vm, _ := r.Cells["vm"].(string)
			ns, _ := r.Cells["namespace"].(string)
			val, _ := r.Cells[column].(string)
			if vm == "" || val == "" {
				continue
			}
			id := ns + "/" + vm
			if !slices.Contains(out[id], val) {
				out[id] = append(out[id], val)
			}
		}
	}
	add(nicRows(s), "mac")
	add(diskRows(s), "storageClass")
	return out
}

func nilIfEmpty(s string) Cell {
	if s == "" {
		return nil
	}
	return s
}

func templateSpec(vm snapshot.Object) snapshot.Object { return vm.Map("spec", "template", "spec") }

// topologyProduct multiplies sockets, cores and threads, a missing part being 1.
// A topology object with none of the three set is not a topology.
func topologyProduct(o snapshot.Object) (int64, bool) {
	if o == nil {
		return 0, false
	}
	n, set := int64(1), false
	for _, k := range []string{"sockets", "cores", "threads"} {
		if v, ok := o.Int(k); ok {
			n *= v
			set = true
		}
	}
	return n, set && n > 0
}

// routable is an address that belongs to the VM: not link-local, and not a
// loopback address (127.0.0.0/8, ::1), which the guest keeps to itself.
func routable(addr string) bool {
	a, err := netip.ParseAddr(addr)
	return err == nil && !a.IsLinkLocalUnicast() && !a.IsLoopback()
}

// loopbackInterface says the guest calls the interface a loopback one: "lo",
// or a name with "loopback" in it ("Loopback Pseudo-Interface 1" on Windows).
func loopbackInterface(iface snapshot.Object) bool {
	n := strings.ToLower(iface.Str("interfaceName"))
	return n == "lo" || strings.Contains(n, "loopback")
}

// routableAddresses are the addresses an interface reports that belong to the
// VM, each once, in the order reported: the interface's own address first. A
// loopback interface has none.
func routableAddresses(iface snapshot.Object) []string {
	if loopbackInterface(iface) {
		return nil
	}
	var out []string
	for _, a := range append([]string{iface.Str("ipAddress")}, anyStrings(iface["ipAddresses"])...) {
		if routable(a) && !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	return out
}

// firstRoutable returns the interface's own address, else the first of its
// address list, that is not link-local or loopback.
func firstRoutable(iface snapshot.Object) string {
	if all := routableAddresses(iface); len(all) > 0 {
		return all[0]
	}
	return ""
}

// primaryNetworkName is the name of a VM's main network: the multus network
// marked default, which replaces the pod network, else the pod network. "" when
// the VM has neither: every network is then a secondary one.
func primaryNetworkName(networks []snapshot.Object) string {
	for _, n := range networks {
		if d, _ := n.Map("multus")["default"].(bool); d {
			return n.Str("name")
		}
	}
	for _, n := range networks {
		if n.Has("pod") {
			return n.Str("name")
		}
	}
	return ""
}

// vmIP is the address of the VM's primary interface (see primaryInterface), else
// the first usable address of any interface the instance reports.
func vmIP(vm, vmi snapshot.Object) Cell {
	v := vmView{vm: vm, vmi: vmi, tpl: templateSpec(vm)}
	name := v.primaryInterface(v.nicRecords())
	ifaces := vmi.List("status", "interfaces")
	for _, i := range ifaces {
		if i.Str("name") == name {
			if a := firstRoutable(i); a != "" {
				return a
			}
		}
	}
	for _, i := range ifaces {
		if a := firstRoutable(i); a != "" {
			return a
		}
	}
	return nil
}

func vmOS(vm, vmi snapshot.Object) Cell {
	for _, s := range []string{
		vmi.Str("status", "guestOSInfo", "prettyName"),
		vm.Str("spec", "template", "metadata", "annotations", "vm.kubevirt.io/os"),
		vm.Str("spec", "preference", "name"),
	} {
		if s != "" {
			return s
		}
	}
	return nil
}

func vmAgent(vmi snapshot.Object) Cell {
	if vmi == nil {
		return nil
	}
	for _, c := range vmi.List("status", "conditions") {
		if c.Str("type") == "AgentConnected" && c.Str("status") == "True" {
			return "Connected"
		}
	}
	return "Not connected"
}
