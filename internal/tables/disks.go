package tables

import (
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// disksTable is "disks" in data-model.md without the columns that need metrics
// (IOPS, latency, used), which arrive with the metrics ticket. One row per
// volume of a VM, in the order of the VM's spec.
func disksTable() Table {
	return Table{
		ID:      "disks",
		Title:   "Disks",
		About:   "One row per volume of a VM, including a volume that only the running instance has. It shows how each disk is attached, where it is stored, how big it is and how busy it is.",
		RVSheet: "vDisk",
		Columns: []Column{
			{Key: "vm", Label: "VM", RVToolsName: "VM", Type: TypeLink, Default: true, Filter: FilterText, Sort: true,
				LinkTable: "vms", LinkColumn: "name", Help: "Opens the VM's page.",
				Source:  "VirtualMachine metadata.name.",
				Unknown: "Never. Every VM has a name."},
			{Key: "namespace", Label: "Namespace", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The namespace the VM is in.",
				Source:  "VirtualMachine metadata.namespace.",
				Unknown: "Never. Every VM is in a namespace."},
			{Key: "disk", Label: "Disk", RVToolsName: "Disk", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The name of the volume in the VM's spec.",
				Source:  "The volume name in VirtualMachine spec.template.spec.volumes; a volume that only the running instance has is read from VirtualMachineInstance spec.volumes.",
				Unknown: "Never. Every volume has a name."},
			{Key: "device", Label: "Device", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "How the guest sees the volume: a disk, a CD-ROM or a LUN. Empty for a volume with no disk entry, such as a config map.",
				Source:  "The entry in domain.devices.disks with the same name as the volume (the running instance's entry first, else the VM's): which of the keys disk, cdrom or lun it has.",
				Unknown: "When the volume has no disk entry, such as a config map, or the entry has none of those keys."},
			{Key: "bus", Label: "Bus", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "virtio, sata or scsi. Empty for a VM that is not running and leaves it to its preference.",
				Source:  "The bus of the disk, cdrom or lun key in the volume's entry in domain.devices.disks (the running instance's entry first, else the VM's).",
				Unknown: "When the volume has no disk entry, or the entry sets no bus."},
			{Key: "cache", Label: "Cache", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "The cache mode the VM asks for. Empty when it asks for none, and the hypervisor picks.",
				Source:  "The cache field of the volume's entry in domain.devices.disks (the running instance's entry first, else the VM's).",
				Unknown: "When the volume has no disk entry, or the entry asks for no cache mode."},
			{Key: "io", Label: "I/O mode", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "native or threads. Empty when the VM asks for none, and the hypervisor picks.",
				Source:  "The io field of the volume's entry in domain.devices.disks (the running instance's entry first, else the VM's).",
				Unknown: "When the volume has no disk entry, or the entry asks for no I/O mode."},
			{Key: "bootOrder", Label: "Boot order", Type: TypeInt, Filter: FilterRange, Sort: true,
				Help:    "Where the volume comes in the boot order. Empty when the VM sets none.",
				Source:  "The bootOrder field of the volume's entry in domain.devices.disks (the running instance's entry first, else the VM's), when it is greater than 0.",
				Unknown: "When the volume has no disk entry, or the entry sets no boot order."},
			{Key: "volumeType", Label: "Volume type", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "What backs the volume, as the VM's spec names it: dataVolume, persistentVolumeClaim, containerDisk, cloudInitNoCloud, emptyDisk and so on.",
				Source:  "The names of the keys of the volume in the VM's spec other than name, in alphabetical order, joined with commas.",
				Unknown: "When the volume has no key other than its name."},
			{Key: "pvc", Search: SearchText, Label: "PVC", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The persistent volume claim behind the volume. A data volume's claim has the data volume's name.",
				Source:  "The volume's persistentVolumeClaim.claimName; else its dataVolume.name; else VirtualMachineInstance status.volumeStatus persistentVolumeClaimInfo.claimName.",
				Unknown: "When the volume is not backed by a claim or a data volume, such as a container disk, a cloud-init disk or an empty disk."},
			{Key: "storageClass", Label: "Storage class", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "From the claim; from the data volume or the VM's data volume template while the claim does not exist. Not known when none of them is readable or names one.",
				Source:  "The claim's spec.storageClassName; else storageClassName in spec.storage or spec.pvc of the data volume that has the claim's name; else the same fields of the VM's dataVolumeTemplates entry of that name.",
				Unknown: "When the volume has no claim, or none of those places names a storage class."},
			{Key: "capacity", Label: "Capacity", RVToolsName: "Capacity MiB", Type: TypeBytes, Unit: "bytes", Default: true, Filter: FilterRange, Sort: true,
				Help:    "The claim's size. While a claim is still binding, the size that was asked for. When claims cannot be read, the running instance's size, else the size requested. Empty when no source gives a size.",
				Source:  "The first positive size of: the claim's status.capacity.storage; the running instance's status.volumeStatus claim capacity; the claim's spec.resources.requests.storage; the instance's requested size; the size in the data volume or the VM's data volume template. A volume with no claim uses the emptyDisk capacity, else the size the instance reports in status.volumeStatus.",
				Unknown: "When no source gives a positive size."},
			{Key: "iopsRead", Label: "Read IOPS", Type: TypeRatio, Default: true, Filter: FilterRange, Sort: true,
				Help:    "Read operations each second over the last five minutes. Empty when the VM is not running or Prometheus has no figure for the drive." + diskMatch,
				Source:  "Prometheus, template m6-iops-read: the rate over five minutes of kubevirt_vmi_storage_iops_read_total for the drive whose name is the disk name.",
				Unknown: "When the VM has no running instance, Prometheus was not read, or it has no series for the drive."},
			{Key: "iopsWrite", Label: "Write IOPS", Type: TypeRatio, Default: true, Filter: FilterRange, Sort: true,
				Help:    "Write operations each second over the last five minutes. Empty when the VM is not running or Prometheus has no figure for the drive." + diskMatch,
				Source:  "Prometheus, template m6-iops-write: the rate over five minutes of kubevirt_vmi_storage_iops_write_total for the drive whose name is the disk name.",
				Unknown: "When the VM has no running instance, Prometheus was not read, or it has no series for the drive."},
			{Key: "latencyRead", Label: "Read latency (ms)", Type: TypeRatio, Filter: FilterRange, Sort: true,
				Help:    "Average time a read took over the last five minutes, in milliseconds. Empty when the drive did fewer than one read a second, because the average of almost nothing says nothing." + diskMatch,
				Source:  "Prometheus, template m7-latency-read: 1000 times the rate of kubevirt_vmi_storage_read_times_seconds_total divided by the rate of kubevirt_vmi_storage_iops_read_total, over five minutes, for the drive whose name is the disk name.",
				Unknown: "When the VM has no running instance, Prometheus has no series for the drive, or the drive did fewer than one read a second."},
			{Key: "latencyWrite", Label: "Write latency (ms)", Type: TypeRatio, Filter: FilterRange, Sort: true,
				Help:    "Average time a write took over the last five minutes, in milliseconds. Empty when the drive did fewer than one write a second." + diskMatch,
				Source:  "Prometheus, template m7-latency-write: 1000 times the rate of kubevirt_vmi_storage_write_times_seconds_total divided by the rate of kubevirt_vmi_storage_iops_write_total, over five minutes, for the drive whose name is the disk name.",
				Unknown: "When the VM has no running instance, Prometheus has no series for the drive, or the drive did fewer than one write a second."},
			{Key: "throughputRead", Label: "Read throughput (per second)", Type: TypeBytes, Unit: "bytes", Filter: FilterRange, Sort: true,
				Help:    "Bytes read each second over the last five minutes." + metricsEmpty + diskMatch,
				Source:  "Prometheus, template m8-throughput-read: the rate over five minutes of kubevirt_vmi_storage_read_traffic_bytes_total for the drive whose name is the disk name.",
				Unknown: "When the VM has no running instance, Prometheus was not read, or it has no series for the drive."},
			{Key: "throughputWrite", Label: "Write throughput (per second)", Type: TypeBytes, Unit: "bytes", Filter: FilterRange, Sort: true,
				Help:    "Bytes written each second over the last five minutes." + metricsEmpty + diskMatch,
				Source:  "Prometheus, template m8-throughput-write: the rate over five minutes of kubevirt_vmi_storage_write_traffic_bytes_total for the drive whose name is the disk name.",
				Unknown: "When the VM has no running instance, Prometheus was not read, or it has no series for the drive."},
			{Key: "volumeMode", Label: "Volume mode", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "Filesystem or Block.",
				Source:  "The claim's spec.volumeMode; else the running instance's status.volumeStatus persistentVolumeClaimInfo.volumeMode; else volumeMode in spec.storage or spec.pvc of the data volume or the VM's data volume template.",
				Unknown: "When the volume has no claim, or none of those places sets a mode."},
			{Key: "accessModes", Label: "Access modes", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "The claim's access modes. ReadWriteMany is what live migration needs.",
				Source:  "The claim's spec.accessModes; else the running instance's status.volumeStatus persistentVolumeClaimInfo.accessModes; else accessModes in spec.storage or spec.pvc of the data volume or the VM's data volume template.",
				Unknown: "When the volume has no claim, or none of those places lists a mode."},
			{Key: "hotplug", Label: "Hot-plug", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Yes for a volume added to a VM that was already running: the instance reports it as hot-plugged, or the VM marks it hot-pluggable. A volume added without --persist is only in the instance and is listed all the same.",
				Source:  "Yes when the running instance's status.volumeStatus has a hotplugVolume entry for the volume, or the volume's persistentVolumeClaim or dataVolume has hotpluggable true; otherwise No.",
				Unknown: "Never. The volume's own spec is always read."},
			{Key: "dedicatedIOThread", Label: "Dedicated I/O thread", Type: TypeBadge, Filter: FilterEnum, Sort: true,
				Help:    "Whether the disk has an I/O thread of its own. Empty for a volume with no disk entry.",
				Source:  "The dedicatedIOThread field of the volume's entry in domain.devices.disks: Yes when true, otherwise No.",
				Unknown: "When the volume has no disk entry."},
			{Key: "node", Label: "Node", RVToolsName: "Host", Type: TypeLink, Filter: FilterEnum, Sort: true,
				LinkTable: "nodes", LinkColumn: "name",
				Help:    "The node the VM runs on. Empty when the VM is not running. Opens the node in the Nodes table.",
				Source:  "VirtualMachineInstance status.nodeName.",
				Unknown: "When the VM has no running instance, or the instance has no node name yet. A stopped VM has no node."},
		},
		Needs: snapshot.ResVMs,
		Optional: []Optional{
			{snapshot.ResPVCs, "capacity is the running instance's size or the size requested, and the storage class, volume mode and access modes come from the data volume or the VM's template or are not known"},
			{snapshot.ResDataVolumes, "a volume whose claim does not exist yet shows the size requested in the VM's template, or none"},
		},
		Rows: diskRows,
	}
}

// claims are the persistent volume claims, data volumes and data volume
// templates a disk's size and storage class may come from, by namespace and name.
type claims struct {
	pvc, dv map[string]snapshot.Object
}

func newClaims(s *snapshot.Snapshot) claims {
	c := claims{pvc: map[string]snapshot.Object{}, dv: map[string]snapshot.Object{}}
	for _, o := range s.Of(snapshot.ResPVCs) {
		c.pvc[o.Str("metadata", "namespace")+"/"+o.Str("metadata", "name")] = o
	}
	for _, o := range s.Of(snapshot.ResDataVolumes) {
		c.dv[o.Str("metadata", "namespace")+"/"+o.Str("metadata", "name")] = o
	}
	return c
}

func diskRows(s *snapshot.Snapshot) []Row {
	if s == nil {
		return nil
	}
	look := newLookup(s)
	cl := newClaims(s)
	var rows []Row
	for _, vm := range sortedVMs(s) {
		v := look.view(vm)
		for _, vol := range v.volumes() {
			rows = append(rows, Row{ID: v.ns + "/" + v.name + "/" + vol.Str("name"), Cells: v.diskCells(vol, cl)})
		}
	}
	return rows
}

// volumes are the VM's volumes in the order of its spec, then any the running
// instance has that the VM does not: a volume hot-plugged without --persist
// exists only on the instance.
func (v vmView) volumes() []snapshot.Object {
	out := v.tpl.List("volumes")
	have := map[string]bool{}
	for _, o := range out {
		have[o.Str("name")] = true
	}
	for _, o := range v.vmi.List("spec", "volumes") {
		if !have[o.Str("name")] {
			out = append(out, o)
		}
	}
	return out
}

// device is the disk entry for a volume: the running instance's when it has one
// (defaults filled in), else the VM's.
func (v vmView) device(name string) snapshot.Object {
	lists := [][]snapshot.Object{v.vmi.List("spec", "domain", "devices", "disks"), v.tpl.List("domain", "devices", "disks")}
	for _, l := range lists {
		for _, d := range l {
			if d.Str("name") == name {
				return d
			}
		}
	}
	return nil
}

// volumeStatus is what the running instance reports about a volume.
func (v vmView) volumeStatus(name string) snapshot.Object {
	for _, st := range v.vmi.List("status", "volumeStatus") {
		if st.Str("name") == name {
			return st
		}
	}
	return nil
}

var deviceKinds = []struct{ key, label string }{{"disk", "Disk"}, {"cdrom", "CD-ROM"}, {"lun", "LUN"}}

func (v vmView) diskCells(vol snapshot.Object, cl claims) map[string]Cell {
	name := vol.Str("name")
	dev := v.device(name)
	status := v.volumeStatus(name)
	info := status.Map("persistentVolumeClaimInfo")

	claim := firstString(vol.Str("persistentVolumeClaim", "claimName"), vol.Str("dataVolume", "name"), info.Str("claimName"))
	pvc := cl.pvc[v.ns+"/"+claim]
	// What was asked for before the claim existed or besides it: the data volume
	// of the claim's name, then the VM's template for one.
	var asked []snapshot.Object
	for _, o := range []snapshot.Object{cl.dv[v.ns+"/"+claim], v.template(claim)} {
		asked = append(asked, o.Map("spec", "storage"), o.Map("spec", "pvc"))
	}
	from := func(path ...string) []string {
		var out []string
		for _, o := range asked {
			out = append(out, o.Str(path...))
		}
		return out
	}

	cells := map[string]Cell{
		"vm":           v.name,
		"namespace":    v.ns,
		"disk":         name,
		"volumeType":   volumeType(vol),
		"pvc":          nilIfEmpty(claim),
		"storageClass": nilIfEmpty(firstString(append([]string{pvc.Str("spec", "storageClassName")}, from("storageClassName")...)...)),
		"volumeMode":   nilIfEmpty(firstString(append([]string{pvc.Str("spec", "volumeMode"), info.Str("volumeMode")}, from("volumeMode")...)...)),
		"accessModes":  v.accessModes(pvc, info, asked),
		"capacity":     v.capacity(vol, claim, pvc, status, info, from("resources", "requests", "storage")),
		"hotplug":      hotplug(vol, status),
		"node":         nilIfEmpty(v.vmi.Str("status", "nodeName")),
		"device":       nil, "bus": nil, "dedicatedIOThread": nil,
		"cache": nilIfEmpty(dev.Str("cache")),
		"io":    nilIfEmpty(dev.Str("io")),
	}
	for _, k := range deviceKinds {
		if dev.Has(k.key) {
			cells["device"] = k.label
			cells["bus"] = nilIfEmpty(dev.Str(k.key, "bus"))
			cells["dedicatedIOThread"] = flagCell(true, isTrue(dev, "dedicatedIOThread"))
			break
		}
	}
	cells["bootOrder"] = nil
	if n, ok := dev.Int("bootOrder"); ok && n > 0 {
		cells["bootOrder"] = n
	}
	return cells
}

// template is the VM's data volume template of the name, or nil.
func (v vmView) template(name string) snapshot.Object {
	if name == "" {
		return nil
	}
	for _, t := range v.vm.List("spec", "dataVolumeTemplates") {
		if t.Str("metadata", "name") == name {
			return t
		}
	}
	return nil
}

// capacity is the size of a volume, the best known first: the claim's own
// status, then what the running instance reports for it, then what was asked for
// (never a size of 0, which is what a claim that is still binding reports). A
// volume with no claim has the size the VM gives an empty disk, or the one the
// instance reports for it.
func (v vmView) capacity(vol snapshot.Object, claim string, pvc, status, info snapshot.Object, asked []string) Cell {
	qs := []string{pvc.Str("status", "capacity", "storage"), info.Str("capacity", "storage"), pvc.Str("spec", "resources", "requests", "storage"), info.Str("requests", "storage")}
	qs = append(qs, asked...)
	if n := firstBytes(qs...); n != nil {
		return n
	}
	if claim != "" {
		return nil
	}
	if n := firstBytes(vol.Str("emptyDisk", "capacity")); n != nil {
		return n
	}
	if n, ok := status.Int("size"); ok && n > 0 {
		return n
	}
	return nil
}

// accessModes are the claim's, else those the running instance reports for it,
// else those asked for, in the order given.
func (v vmView) accessModes(pvc, info snapshot.Object, asked []snapshot.Object) Cell {
	for _, o := range append([]snapshot.Object{pvc.Map("spec"), info}, asked...) {
		if list, _ := o["accessModes"].([]any); len(list) > 0 {
			var modes []string
			for _, m := range list {
				if s, ok := m.(string); ok && s != "" {
					modes = append(modes, s)
				}
			}
			if len(modes) > 0 {
				return strings.Join(modes, ", ")
			}
		}
	}
	return nil
}

// hotplug is Yes when the running instance reports the volume as hot-plugged or
// the VM's own spec marks it hot-pluggable, and No otherwise: a volume's spec is
// always read, so this is never not known.
func hotplug(vol, status snapshot.Object) Cell {
	return flagCell(true, status.Has("hotplugVolume") ||
		isTrue(vol.Map("persistentVolumeClaim"), "hotpluggable") || isTrue(vol.Map("dataVolume"), "hotpluggable"))
}

// volumeType is the one source key a volume has besides its name, as the spec
// spells it, so a source this code does not know is still shown.
func volumeType(vol snapshot.Object) Cell {
	var keys []string
	for k := range vol {
		if k != "name" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		return nil
	}
	return strings.Join(keys, ", ")
}
