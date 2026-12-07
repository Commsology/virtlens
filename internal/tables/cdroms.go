package tables

import (
	"sort"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// cdromsTable is "cdroms" in data-model.md: one row per disk of a VM that is a
// CD-ROM, with the volume behind it and, for a data volume, where its image
// came from.
func cdromsTable() Table {
	return Table{
		ID:      "cdroms",
		Title:   "CD-ROMs",
		About:   "One row per drive of a VM that is a CD-ROM. It shows the volume behind the drive and, where known, where the disc image came from.",
		RVSheet: "vCD",
		Columns: []Column{
			{Key: "vm", Label: "VM", RVToolsName: "VM", Type: TypeLink, Default: true, Filter: FilterText, Sort: true, LinkTable: "vms", LinkColumn: "name",
				Help:    "The VM the drive belongs to. Opens the VM's page.",
				Source:  "VirtualMachine metadata.name.",
				Unknown: "Never. Every VM has a name."},
			{Key: "namespace", Label: "Namespace", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The namespace the VM is in.",
				Source:  "VirtualMachine metadata.namespace.",
				Unknown: "Never. Every VM is in a namespace."},
			{Key: "disk", Label: "Drive", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The name of the drive in the VM's spec.",
				Source:  "The name of an entry in domain.devices.disks that has a cdrom key, in VirtualMachine spec.template.spec or, for a drive only the running instance has, VirtualMachineInstance spec.",
				Unknown: "Never. Every drive has a name."},
			{Key: "bus", Label: "Bus", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "sata or scsi (virtio does not work for a CD-ROM). Empty when the VM leaves it to the default.",
				Source:  "The cdrom.bus field of the drive's entry in domain.devices.disks (the running instance's entry first, else the VM's).",
				Unknown: "When the entry sets no bus."},
			{Key: "volumeType", Label: "Volume type", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "What backs the drive: dataVolume, persistentVolumeClaim, containerDisk and so on. Empty for a drive with no disc in it.",
				Source:  "The names of the keys of the volume with the drive's name, other than name, in alphabetical order, joined with commas.",
				Unknown: "When the drive has no volume with its name (no disc), or the volume has no key other than its name."},
			{Key: "volume", Label: "Volume", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The data volume or persistent volume claim behind the drive. Empty for a container disk and for a drive with no disc.",
				Source:  "The persistentVolumeClaim.claimName of the drive's volume; else its dataVolume.name.",
				Unknown: "When the drive's volume is a container disk or has no claim or data volume, or the drive has no volume."},
			{Key: "image", Label: "Image", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "Where the disc's image came from: for a container disk its image; for a data volume its source as the VM's own data volume template gives it (an address, a registry image, a claim, an upload or a data source), with any user name, password and query left out. That is what the template says now, and can differ from the import if the template was edited after it. Without a template, only the kind of source (such as http) is known. Empty when the source is not known, including for a claim that was not made from a data volume.",
				Source:  "For a container disk, containerDisk.image of the volume. For a data volume, its source in the VM's own dataVolumeTemplates entry (spec.source, with user name, password and query removed from an address), else in the DataVolume object of that name; the kind alone when only the kind is known.",
				Unknown: "When the drive has no container disk or data volume, or no object gives a source. A claim that was not made from a data volume has none."},
			{Key: "tray", Label: "Tray", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "open or closed, as the running instance says, else the VM. Closed unless one of them says open: that is KubeVirt's default.",
				Source:  "The cdrom.tray field of the drive's entry in domain.devices.disks (the running instance's entry first, else the VM's); closed when neither sets one.",
				Unknown: "Never. A drive that sets no tray shows closed."},
			{Key: "hotplug", Label: "Hot-plug", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Yes for a disc added to a VM that was already running: the instance reports it as hot-plugged, or the VM marks it hot-pluggable.",
				Source:  "Yes when the running instance's status.volumeStatus has a hotplugVolume entry for the drive, or the volume's persistentVolumeClaim or dataVolume has hotpluggable true; otherwise No.",
				Unknown: "Never. The volume's own spec is always read."},
			{Key: "node", Label: "Node", Type: TypeLink, Filter: FilterEnum, Sort: true, LinkTable: "nodes", LinkColumn: "name",
				Help:    "The node the VM runs on. Empty when the VM is not running.",
				Source:  "VirtualMachineInstance status.nodeName.",
				Unknown: "When the VM has no running instance, or the instance has no node name yet. A stopped VM has no node."},
		},
		Needs: snapshot.ResVMs,
		Optional: []Optional{
			{snapshot.ResDataVolumes, "the image of a drive made from a data volume is the one in the VM's template, or not known"},
		},
		Rows: cdromRows,
	}
}

func cdromRows(s *snapshot.Snapshot) []Row {
	if s == nil {
		return nil
	}
	look := newLookup(s)
	dvs := map[string]snapshot.Object{}
	for _, o := range s.Of(snapshot.ResDataVolumes) {
		dvs[o.Str("metadata", "namespace")+"/"+o.Str("metadata", "name")] = o
	}
	var rows []Row
	for _, vm := range sortedVMs(s) {
		v := look.view(vm)
		vols := map[string]snapshot.Object{}
		for _, vol := range v.volumes() {
			vols[vol.Str("name")] = vol
		}
		for _, name := range v.diskNames() {
			dev := v.device(name)
			if !dev.Has("cdrom") {
				continue
			}
			vol := vols[name]
			tray := firstString(dev.Str("cdrom", "tray"), "closed")
			rows = append(rows, Row{ID: v.ns + "/" + v.name + "/" + name, Cells: map[string]Cell{
				"vm": v.name, "namespace": v.ns, "disk": name,
				"bus":        nilIfEmpty(dev.Str("cdrom", "bus")),
				"volumeType": volumeType(vol),
				"volume":     nilIfEmpty(firstString(vol.Str("persistentVolumeClaim", "claimName"), vol.Str("dataVolume", "name"))),
				"image":      nilIfEmpty(v.cdromImage(vol, dvs)),
				"tray":       tray,
				"hotplug":    hotplug(vol, v.volumeStatus(name)),
				"node":       nilIfEmpty(v.vmi.Str("status", "nodeName")),
			}})
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}

// diskNames are the names of the VM's disks in the order of its spec, then any
// the running instance has that the VM does not.
func (v vmView) diskNames() []string {
	var out []string
	have := map[string]bool{}
	for _, l := range [][]snapshot.Object{v.tpl.List("domain", "devices", "disks"), v.vmi.List("spec", "domain", "devices", "disks")} {
		for _, d := range l {
			if n := d.Str("name"); n != "" && !have[n] {
				have[n] = true
				out = append(out, n)
			}
		}
	}
	return out
}

// cdromImage is where the disc came from: a container disk's image, or the source
// of the data volume behind it. The data volume as the collector keeps it names
// only the kind of source (an address is not stored), so the address is read from
// the VM's own data volume template when it has one; the kind alone is shown when
// no object has the address.
func (v vmView) cdromImage(vol snapshot.Object, dvs map[string]snapshot.Object) string {
	if img := vol.Str("containerDisk", "image"); img != "" {
		return img
	}
	name := vol.Str("dataVolume", "name")
	if name == "" {
		return ""
	}
	var weaker string
	for _, o := range []snapshot.Object{v.template(name), dvs[v.ns+"/"+name]} {
		text, complete := cdromSource(o)
		if complete {
			return text
		}
		if weaker == "" {
			weaker = text
		}
	}
	return weaker
}

// cdromSource says where a data volume's image comes from, in a few words, and
// whether that is the whole answer: an address with the credentials of the URL
// left out, a claim, an upload, a blank disk or a data source are; the bare kind
// of a source whose address is not kept or cannot be shown safely is not.
func cdromSource(dv snapshot.Object) (text string, complete bool) {
	src := dv.Map("spec", "source")
	for _, kind := range []string{"http", "registry", "s3", "gcs", "imageio", "vddk"} {
		if src.Has(kind) {
			if pub := snapshot.PublicURL(src.Str(kind, "url")); pub != "" {
				return pub, true
			}
			return kind, false
		}
	}
	switch {
	case src.Has("pvc"):
		if ns := src.Str("pvc", "namespace"); ns != "" {
			return "pvc " + ns + "/" + src.Str("pvc", "name"), true
		}
		return "pvc " + src.Str("pvc", "name"), true
	case src.Has("upload"):
		return "upload", true
	case src.Has("blank"):
		return "blank", true
	}
	if ref := dv.Map("spec", "sourceRef"); ref != nil && ref.Str("name") != "" {
		if ns := ref.Str("namespace"); ns != "" {
			return "data source " + ns + "/" + ref.Str("name"), true
		}
		return "data source " + ref.Str("name"), true
	}
	return "", false
}
