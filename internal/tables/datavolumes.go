package tables

import (
	"fmt"
	"sort"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// dataVolumesTable is "dataVolumes" in data-model.md: one row per CDI DataVolume.
func dataVolumesTable() Table {
	return Table{
		ID:    "dataVolumes",
		Title: "DataVolumes",
		About: "One row is a CDI DataVolume, an import, clone or upload that fills a claim with data. Use the table to follow the progress of a copy and find the VM it belongs to.",
		Columns: []Column{
			{Key: "namespace", Search: SearchText, Label: "Namespace", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The namespace of the DataVolume.",
				Source:  "metadata.namespace of the DataVolume.",
				Unknown: "Never. Every DataVolume is in a namespace."},
			{Key: "name", Search: SearchText, Label: "DataVolume", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The name of the DataVolume.",
				Source:  "metadata.name of the DataVolume.",
				Unknown: "Never. Every DataVolume has a name."},
			{Key: "phase", Label: "Phase", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Where the import or clone is: Pending, WaitForFirstConsumer, ImportInProgress, CloneInProgress, Succeeded, Failed and others.",
				Source:  "status.phase of the DataVolume.",
				Unknown: "A dash when CDI has not written status.phase yet."},
			{Key: "progress", Label: "Progress", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "How much of the copy is done, as CDI reports it.",
				Source:  "status.progress of the DataVolume.",
				Unknown: "A dash when CDI has not written status.progress."},
			{Key: "source", Label: "Source", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Where the data comes from: http, registry, pvc, snapshot, upload, blank, vddk (VMware), imageio (oVirt), or dataSource when the volume names a golden image.",
				Source:  "The one key under spec.source of the DataVolume. When spec.source is empty and spec.sourceRef is set, it is dataSource.",
				Unknown: "A dash when the DataVolume has no spec.source and no spec.sourceRef, or has more than one spec.source key (VirtLens does not guess)."},
			{Key: "storageClass", Label: "Storage class", Type: TypeLink, Default: true, Filter: FilterEnum, Sort: true,
				LinkTable: "storageClasses", LinkColumn: "name",
				Help:    "Opens the class in the Storage table. When the data volume names no class, this is the class of its bound claim: CDI picks the cluster's default virtualization class when none is given.",
				Source:  "spec.storage.storageClassName of the DataVolume, else spec.pvc.storageClassName, else the spec.storageClassName of its claim (the claim in status.claimName, or the one with the same name as the DataVolume).",
				Unknown: "A dash when the DataVolume names no class and its claim does not exist or names none."},
			{Key: "size", Label: "Size", Type: TypeBytes, Unit: "bytes", Default: true, Filter: FilterRange, Sort: true,
				Help:    "The size the data volume asks for.",
				Source:  "spec.storage.resources.requests.storage of the DataVolume, else spec.pvc.resources.requests.storage, read as bytes.",
				Unknown: "A dash when neither field is set or the quantity is not greater than zero."},
			{Key: "ownerVM", Label: "VM", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The VM that owns the data volume, or lists it. Not known if you may not read the VMs.",
				Source:  "The VirtualMachine named in an owner reference of the DataVolume. Failing that, the first VM that lists the DataVolume in spec.dataVolumeTemplates or uses it in a template volume (templates first).",
				Unknown: "A dash when no VM owns or lists the DataVolume, or when the VMs could not be read and no owner reference names one."},
			{Key: "conditions", Label: "Conditions", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "Each condition CDI reports, with the reason and message of one that is not True.",
				Source:  "Each entry of status.conditions as Type=Status. A condition that is not True also shows its reason and message.",
				Unknown: "A dash when the DataVolume has no conditions."},
			{Key: "restarts", Label: "Restarts", Type: TypeInt, Default: true, Filter: FilterRange, Sort: true,
				Help:    "How many times the import or clone pod restarted, as CDI reports it. Empty if CDI does not report it.",
				Source:  "status.restartCount of the DataVolume.",
				Unknown: "A dash when CDI does not report status.restartCount."},
			{Key: "created", Label: "Created", Type: TypeTime, Filter: FilterNone, Sort: true,
				Help:    "When the DataVolume was created.",
				Source:  "metadata.creationTimestamp of the DataVolume.",
				Unknown: "A dash when the object carries no creationTimestamp."},
		},
		Needs: snapshot.ResDataVolumes,
		Rows:  dataVolumeRows,
	}
}

func dataVolumeRows(s *snapshot.Snapshot) []Row {
	if s == nil {
		return nil
	}
	owners, ownersKnown := dataVolumeOwners(s)
	dvs := s.Of(snapshot.ResDataVolumes)
	claims := map[string]snapshot.Object{}
	for _, c := range s.Of(snapshot.ResPVCs) {
		claims[objKey(c)] = c
	}
	rows := make([]Row, 0, len(dvs))
	for _, d := range dvs {
		ns, name := d.Str("metadata", "namespace"), d.Str("metadata", "name")
		size, class := d.Str("spec", "storage", "resources", "requests", "storage"), d.Str("spec", "storage", "storageClassName")
		if size == "" {
			size = d.Str("spec", "pvc", "resources", "requests", "storage")
		}
		if class == "" {
			class = d.Str("spec", "pvc", "storageClassName")
		}
		if class == "" {
			claim := d.Str("status", "claimName")
			if claim == "" {
				claim = name
			}
			class = claims[ns+"/"+claim].Str("spec", "storageClassName")
		}
		restarts, hasRestarts := d.Int("status", "restartCount")
		owner := ownerNamed(d, "VirtualMachine")
		if owner == "" && ownersKnown {
			owner = owners[ns+"/"+name]
		}
		rows = append(rows, Row{ID: ns + "/" + name, Cells: map[string]Cell{
			"namespace":    ns,
			"name":         name,
			"phase":        nilIfEmpty(d.Str("status", "phase")),
			"progress":     nilIfEmpty(d.Str("status", "progress")),
			"source":       dataVolumeSource(d),
			"storageClass": nilIfEmpty(class),
			"size":         positive(size, parseBytes),
			"ownerVM":      nilIfEmpty(owner),
			"conditions":   dataVolumeConditions(d),
			"restarts":     nilUnless(hasRestarts, restarts),
			"created":      nilIfEmpty(d.Str("metadata", "creationTimestamp")),
		}})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}

// dataVolumeSource is the one source a data volume has. A volume with two
// sources is not valid and its source is not guessed.
func dataVolumeSource(d snapshot.Object) Cell {
	src := d.Map("spec", "source")
	if len(src) == 1 {
		for k := range src {
			return k
		}
	}
	if len(src) == 0 && d.Has("spec", "sourceRef") {
		return "dataSource"
	}
	return nil
}

// dataVolumeConditions lists "Type=Status", and for a condition that is not True
// its reason and message.
func dataVolumeConditions(d snapshot.Object) Cell {
	var out []string
	for _, c := range d.List("status", "conditions") {
		item := fmt.Sprintf("%s=%s", c.Str("type"), c.Str("status"))
		if c.Str("status") != "True" {
			reason, msg := c.Str("reason"), c.Str("message")
			switch {
			case reason != "" && msg != "":
				item += " (" + reason + ": " + msg + ")"
			case reason != "" || msg != "":
				item += " (" + reason + msg + ")"
			}
		}
		out = append(out, item)
	}
	return joinOrNil(out)
}

// dataVolumeOwners maps each data volume to the VM that lists it as a template or
// uses it as a volume. ok is false when the VMs were not read: a VM that was not
// listed cannot be said not to exist.
func dataVolumeOwners(s *snapshot.Snapshot) (map[string]string, bool) {
	if !readInScope(s, snapshot.ResVMs) {
		return nil, false
	}
	out := map[string]string{}
	for _, vm := range s.VMs() {
		ns, name := vm.Str("metadata", "namespace"), vm.Str("metadata", "name")
		for _, t := range vm.List("spec", "dataVolumeTemplates") {
			out[ns+"/"+t.Str("metadata", "name")] = name
		}
		for _, v := range vm.Map("spec", "template", "spec").List("volumes") {
			if d := v.Str("dataVolume", "name"); d != "" && out[ns+"/"+d] == "" {
				out[ns+"/"+d] = name
			}
		}
	}
	return out, true
}
