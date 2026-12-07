package tables

import (
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

const (
	kindVMSnapshot     = "VMSnapshot"
	kindVolumeSnapshot = "VolumeSnapshot"
)

// snapshotsTable is "snapshots" in data-model.md: one row per VirtualMachine-
// Snapshot and per CSI VolumeSnapshot. The volume snapshots a VM snapshot made are
// rows too, with the VM snapshot that manages them.
func snapshotsTable() Table {
	return Table{
		ID:      "snapshots",
		Title:   "Snapshots",
		About:   "One row is a KubeVirt VirtualMachineSnapshot or a CSI VolumeSnapshot. The volume snapshots that a VM snapshot made have rows too. Use the table to see which snapshots exist, whether they are ready, how big they are and which VM they belong to.",
		RVSheet: "vSnapshot",
		Columns: []Column{
			{Key: "name", Search: SearchText, Label: "Name", RVToolsName: "Name", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The name of the snapshot.",
				Source:  "metadata.name of the VirtualMachineSnapshot or VolumeSnapshot.",
				Unknown: "Never. Every object has a name."},
			{Key: "namespace", Search: SearchText, Label: "Namespace", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The namespace of the snapshot.",
				Source:  "metadata.namespace of the VirtualMachineSnapshot or VolumeSnapshot.",
				Unknown: "Never. Every snapshot is in a namespace."},
			{Key: "kind", Label: "Kind", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "VMSnapshot is a KubeVirt snapshot of a whole VM. VolumeSnapshot is a CSI snapshot of one claim; a VM snapshot makes one for each of its volumes.",
				Source:  "Set by VirtLens from the kind of object the row is made from: VMSnapshot or VolumeSnapshot.",
				Unknown: "Never. Every row is made from one of the two kinds."},
			{Key: "vm", Label: "VM", RVToolsName: "VM", Type: TypeLink, Default: true, Filter: FilterText, Sort: true, LinkTable: "vms", LinkColumn: "name",
				Help:    "For a VM snapshot, the VM it was taken of. For a volume snapshot a VM snapshot manages, that VM. For one made by hand, the one VM that uses the claim it was taken of; empty when two VMs do, or when you cannot read every VM.",
				Source:  "VM snapshot: spec.source.name when spec.source.kind is VirtualMachine or empty. Volume snapshot made by a VM snapshot: the VM of that VM snapshot. Other volume snapshot: the one VM whose volumes use spec.source.persistentVolumeClaimName.",
				Unknown: "A dash when the VM snapshot's source is another kind or has no name. For a volume snapshot made by hand it is also empty when no VM or two or more VMs use the claim, or when you may not read the VMs of every namespace."},
			{Key: "ready", Label: "Ready", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Ready when the snapshot can be restored from. Empty when the cluster has not said yet.",
				Source:  "status.readyToUse of the snapshot: true shows Ready, false shows Not ready.",
				Unknown: "A dash when the cluster has not written status.readyToUse yet."},
			{Key: "phase", Label: "Phase", Type: TypeBadge, Filter: FilterEnum, Sort: true,
				Help:    "A VM snapshot's phase: InProgress, Succeeded, Failed or Deleting. A volume snapshot has none.",
				Source:  "status.phase of the VirtualMachineSnapshot.",
				Unknown: "Always empty for a volume snapshot, which has no phase. Empty for a VM snapshot that has no phase yet."},
			{Key: "created", Label: "Created", RVToolsName: "Date / time", Type: TypeTime, Filter: FilterNone, Sort: true,
				Help:    "When the snapshot was created.",
				Source:  "metadata.creationTimestamp of the snapshot.",
				Unknown: "A dash when the object carries no creationTimestamp."},
			{Key: "age", Label: "Age", Type: TypeDuration, Unit: "seconds", Default: true, Filter: FilterRange, Sort: true,
				Help:    "Time from the snapshot's creation to the moment the inventory was read.",
				Source:  "Worked out by VirtLens: the time the inventory was read minus metadata.creationTimestamp.",
				Unknown: "A dash when the creation time or the time the inventory was read is missing, or the read time is before the creation time."},
			{Key: "size", Label: "Size", Type: TypeBytes, Unit: "bytes", Default: true, Filter: FilterRange, Sort: true,
				Help:    "The size of the volume the snapshot restores to (restore size). For a VM snapshot, the sum over its volume snapshots; empty when one of them has no size. Not the space the snapshot uses on the storage.",
				Source:  "Volume snapshot: status.restoreSize, else the restoreSize of its bound VolumeSnapshotContent. VM snapshot: the sum over the volume snapshots it made.",
				Unknown: "A dash when the driver gave no size (a size of 0 counts as none). For a VM snapshot it is also empty when it made no volume snapshot yet, when any of them has no size, or when fewer were found than its content lists."},
			{Key: "sourcePVC", Label: "Source claim", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The claim the snapshot was taken of. A VM snapshot lists every claim it copied.",
				Source:  "Volume snapshot: spec.source.persistentVolumeClaimName. VM snapshot: every persistentVolumeClaim.metadata.name in spec.volumeBackups of its VirtualMachineSnapshotContent (named in status.virtualMachineSnapshotContentName).",
				Unknown: "A dash for a volume snapshot made from existing content, which names no claim. Empty for a VM snapshot whose content was not found."},
			{Key: "snapshotClass", Label: "Snapshot class", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The VolumeSnapshotClass. A volume snapshot made without one names the class its content was given.",
				Source:  "Volume snapshot: spec.volumeSnapshotClassName, else the one of its bound VolumeSnapshotContent. VM snapshot: the classes of the volume snapshots it made.",
				Unknown: "A dash when no class is named, and for a VM snapshot that made no volume snapshot yet."},
			{Key: "deletionPolicy", Label: "Deletion policy", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Delete removes the snapshot on the storage when the object is deleted; Retain leaves it there. For a volume snapshot, its content's policy, else its class's. For a VM snapshot, whether the content is kept when the VM snapshot is deleted.",
				Source:  "Volume snapshot: spec.deletionPolicy of its bound VolumeSnapshotContent, else the deletionPolicy of its VolumeSnapshotClass. VM snapshot: spec.deletionPolicy.",
				Unknown: "A dash when none of those holds Delete or Retain: for example the content or class could not be read."},
			{Key: "vmSnapshot", Label: "Managed by VM snapshot", Type: TypeLink, Default: true, Filter: FilterText, Sort: true, LinkTable: "snapshots", LinkColumn: "name",
				Help:    "For a volume snapshot a VM snapshot made, that VM snapshot. Empty for the others. Delete the VM snapshot, not its volume snapshots.",
				Source:  "Worked out by VirtLens: the VirtualMachineSnapshot that made the volume snapshot, found from an owner reference of kind VirtualMachineSnapshotContent, or from the volume backups of a VM snapshot content.",
				Unknown: "A dash for every VM snapshot row, and for a volume snapshot made by hand."},
			{Key: "indications", Label: "Indications", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "A VM snapshot's indications: Online (the VM ran), GuestAgent (the guest was quiesced) or NoGuestAgent (it ran with no agent, so the guest's disks may be inconsistent).",
				Source:  "status.indications of the VirtualMachineSnapshot, joined with commas.",
				Unknown: "A dash for every volume snapshot, and for a VM snapshot that lists none."},
			{Key: "content", Label: "Content", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "The VolumeSnapshotContent a volume snapshot is bound to.",
				Source:  "status.boundVolumeSnapshotContentName of the VolumeSnapshot.",
				Unknown: "A dash for every VM snapshot, and for a volume snapshot that is not bound yet."},
			{Key: "error", Label: "Error", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "What the snapshot controller said went wrong. Addresses in it are replaced.",
				Source:  "status.error.message of the snapshot, with addresses replaced.",
				Unknown: "A dash when the snapshot reports no error."},
		},
		Needs: snapshot.ResVolumeSnapshots,
		Also:  []string{snapshot.ResVMSnapshots},
		Rows:  snapshotRows,
	}
}

func snapshotRows(s *snapshot.Snapshot) []Row {
	if s == nil {
		return nil
	}
	x := newSnapIndex(s)
	var rows []Row
	for _, v := range s.Of(snapshot.ResVMSnapshots) {
		rows = append(rows, Row{ID: kindVMSnapshot + "/" + nsName(v), Cells: x.vmSnapshotCells(v)})
	}
	for _, v := range s.Of(snapshot.ResVolumeSnapshots) {
		rows = append(rows, Row{ID: kindVolumeSnapshot + "/" + nsName(v), Cells: x.volumeSnapshotCells(v)})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}

// class is the snapshot class of a volume snapshot: the one its spec names, else
// the one its content was given.
func (x *snapIndex) class(vs snapshot.Object) string {
	if c := vs.Str("spec", "volumeSnapshotClassName"); c != "" {
		return c
	}
	if c := x.boundContent(vs); c != nil {
		return c.Str("spec", "volumeSnapshotClassName")
	}
	return ""
}

// policy is the deletion policy of a volume snapshot: its content's, which is the
// one in force, else its class's.
func (x *snapIndex) policy(vs snapshot.Object) Cell {
	if c := x.boundContent(vs); c != nil {
		if p := policyName(c.Str("spec", "deletionPolicy")); p != nil {
			return p
		}
	}
	if cls := x.classes[x.class(vs)]; cls != nil {
		return policyName(cls.Str("deletionPolicy"))
	}
	return nil
}

func (x *snapIndex) volumeSize(vs snapshot.Object) (int64, bool) {
	if n, ok := quantityBytes(vs, "status", "restoreSize"); ok {
		return n, true
	}
	if c := x.boundContent(vs); c != nil {
		return quantityBytes(c, "status", "restoreSize")
	}
	return 0, false
}

func (x *snapIndex) volumeSnapshotCells(vs snapshot.Object) map[string]Cell {
	created := vs.Str("metadata", "creationTimestamp")
	size, sized := x.volumeSize(vs)
	c := map[string]Cell{
		"name": vs.Str("metadata", "name"), "namespace": vs.Str("metadata", "namespace"), "kind": kindVolumeSnapshot,
		"ready": readyCell(vs), "phase": nil, "created": nilIfEmpty(created), "age": ageCell(x.s, created), "size": bytesCell(size, sized),
		"sourcePVC":     nilIfEmpty(vs.Str("spec", "source", "persistentVolumeClaimName")),
		"snapshotClass": nilIfEmpty(x.class(vs)), "deletionPolicy": x.policy(vs),
		"vmSnapshot": nil, "indications": nil, "content": nilIfEmpty(vs.Str("status", "boundVolumeSnapshotContentName")), "error": errorMessage(vs),
		"vm": nil,
	}
	if key, ok := x.managedBy[nsName(vs)]; ok {
		_, name, _ := strings.Cut(key, "/")
		c["vmSnapshot"] = name
		if owner := x.vmSnaps[key]; owner != nil {
			c["vm"] = nilIfEmpty(vmSnapshotVM(owner))
		}
		return c
	}
	if x.vmsKnown {
		vms := x.vmsByClaim[vs.Str("metadata", "namespace")+"/"+vs.Str("spec", "source", "persistentVolumeClaimName")]
		if len(vms) == 1 {
			c["vm"] = vms[0]
		}
	}
	return c
}

func vmSnapshotVM(v snapshot.Object) string {
	if v.Str("spec", "source", "kind") == "VirtualMachine" || v.Str("spec", "source", "kind") == "" {
		return v.Str("spec", "source", "name")
	}
	return ""
}

func (x *snapIndex) vmSnapshotCells(v snapshot.Object) map[string]Cell {
	created := v.Str("metadata", "creationTimestamp")
	ns := v.Str("metadata", "namespace")
	c := map[string]Cell{
		"name": v.Str("metadata", "name"), "namespace": ns, "kind": kindVMSnapshot, "vm": nilIfEmpty(vmSnapshotVM(v)),
		"ready": readyCell(v), "phase": nilIfEmpty(v.Str("status", "phase")), "created": nilIfEmpty(created), "age": ageCell(x.s, created),
		"deletionPolicy": policyName(v.Str("spec", "deletionPolicy")), "vmSnapshot": nil, "content": nil, "error": errorMessage(v),
		"indications": nil, "sourcePVC": nil, "snapshotClass": nil, "size": nil,
	}
	var ind []string
	if l, ok := v.Map("status")["indications"].([]any); ok {
		for _, i := range l {
			if str, ok := i.(string); ok {
				ind = append(ind, str)
			}
		}
	}
	c["indications"] = joinCell(ind)
	contentName := v.Str("status", "virtualMachineSnapshotContentName")
	content := x.vmContent[ns+"/"+contentName]
	var claims []string
	if content != nil {
		for _, b := range content.List("spec", "volumeBackups") {
			claims = append(claims, b.Str("persistentVolumeClaim", "metadata", "name"))
		}
		c["sourcePVC"] = joinCell(uniqueNonEmpty(claims))
	}
	managed := x.managed[nsName(v)]
	var classes []string
	var total int64
	allSized := len(managed) > 0
	for _, vs := range managed {
		classes = append(classes, x.class(vs))
		if n, ok := x.volumeSize(vs); ok {
			total += n
		} else {
			allSized = false
		}
	}
	c["snapshotClass"] = joinCell(uniqueNonEmpty(classes))
	// A content that lists more volumes than were found is missing some, so the sum is not the whole.
	if content != nil && len(managed) < len(content.List("spec", "volumeBackups")) {
		allSized = false
	}
	c["size"] = bytesCell(total, allSized)
	return c
}
