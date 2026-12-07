package tables

import (
	"sort"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// imagesTable is "images" in data-model.md: the golden images, one row per
// DataSource (the name a VM's data volume template refers to), joined with the
// DataImportCron that keeps it up to date. A cron whose data source does not
// exist yet or any more has a row of its own.
func imagesTable() Table {
	return Table{
		ID:    "images",
		Title: "Golden images",
		About: "One row is a golden image: a DataSource, joined with the DataImportCron that keeps it up to date. A cron whose DataSource does not exist has a row of its own. Use the table to see which images are ready, where they come from and which VMs use them.",
		Columns: []Column{
			{Key: "namespace", Search: SearchText, Label: "Namespace", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Golden images are usually in openshift-virtualization-os-images.",
				Source:  "metadata.namespace of the DataSource, or of the DataImportCron when the row is made from a cron alone.",
				Unknown: "Never. Every object is in a namespace."},
			{Key: "name", Search: SearchText, Label: "Image", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The data source's name, which a VM's data volume template refers to.",
				Source:  "metadata.name of the DataSource, or spec.managedDataSource of the DataImportCron when the row is made from a cron alone.",
				Unknown: "Never. A cron without a managed data source has no row."},
			{Key: "ready", Label: "Ready", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Whether CDI says the data source can be cloned from. Empty for an import cron whose data source does not exist.",
				Source:  "The Ready condition of the DataSource (status.conditions): True shows Ready, False shows Not ready.",
				Unknown: "A dash when the DataSource has no Ready condition or its status is Unknown, and for a row made from a cron alone."},
			{Key: "sourceKind", Label: "Source kind", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "pvc or snapshot: what a new VM's disk is copied from.",
				Source:  "Whether spec.source of the DataSource names a pvc or a snapshot, else the same in status.source.",
				Unknown: "A dash when neither names a claim or snapshot, and for a row made from a cron alone."},
			{Key: "source", Label: "Source", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The claim or snapshot a new disk is copied from.",
				Source:  "The name of that claim or snapshot, from spec.source of the DataSource, else from status.source.",
				Unknown: "A dash when neither names a claim or snapshot, and for a row made from a cron alone."},
			{Key: "size", Label: "Size", Type: TypeBytes, Unit: "bytes", Default: true, Filter: FilterRange, Sort: true,
				Help:    "The capacity of the source claim. Empty for a snapshot, or when the claim cannot be read.",
				Source:  "For a pvc source: status.capacity.storage of that PersistentVolumeClaim, read as bytes. The claim's namespace is the one in the source, else the DataSource's.",
				Unknown: "A dash for a snapshot source, when there is no source, when the claim was not found or not read, and when it has no capacity."},
			{Key: "schedule", Label: "Import schedule", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The cron schedule on which the image is imported again. Empty when no cron keeps this image up to date.",
				Source:  "spec.schedule of the DataImportCron whose spec.managedDataSource is this DataSource, in the same namespace.",
				Unknown: "A dash when no cron manages the image, or the cron has no schedule."},
			{Key: "importsToKeep", Label: "Imports kept", Type: TypeInt, Filter: FilterRange, Sort: true,
				Help:    "How many past imports the cron keeps.",
				Source:  "spec.importsToKeep of the DataImportCron that manages the image.",
				Unknown: "A dash when no cron manages the image, or the cron does not set it."},
			{Key: "lastImport", Label: "Last import", Type: TypeTime, Default: true, Filter: FilterNone, Sort: true,
				Help:    "When the cron last imported the image.",
				Source:  "status.lastImportTimestamp of the DataImportCron that manages the image.",
				Unknown: "A dash when no cron manages the image, or the cron has not imported yet."},
			{Key: "usedBy", Label: "VMs using it", Type: TypeInt, Default: true, Filter: FilterRange, Sort: true,
				Help:    "VMs whose data volume template names this data source. Not known unless you may read the VMs of every namespace.",
				Source:  "Counted by VirtLens: the VMs that have an entry in spec.dataVolumeTemplates whose spec.sourceRef names this DataSource (kind DataSource or none). The namespace is the sourceRef's, else the VM's. It is 0 when no VM does.",
				Unknown: "Empty unless your user read the VMs of every namespace."},
			{Key: "importSource", Label: "Imported from", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "The registry address the cron imports from.",
				Source:  "spec.template.spec.source.registry.url of the DataImportCron that manages the image.",
				Unknown: "A dash when no cron manages the image, or the cron does not import from a registry."},
			{Key: "cron", Label: "Import cron", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "The name of the DataImportCron that keeps the image up to date.",
				Source:  "metadata.name of the DataImportCron whose spec.managedDataSource is this DataSource.",
				Unknown: "A dash when no cron manages the image."},
			{Key: "created", Label: "Created", Type: TypeTime, Filter: FilterNone, Sort: true,
				Help:    "When the data source was created.",
				Source:  "metadata.creationTimestamp of the DataSource.",
				Unknown: "A dash for a row made from a cron alone, because it has no DataSource."},
		},
		Needs: snapshot.ResDataSources,
		Rows:  imageRows,
	}
}

func imageRows(s *snapshot.Snapshot) []Row {
	if s == nil {
		return nil
	}
	crons := map[string]snapshot.Object{} // ns/data source -> its cron
	for _, c := range s.Of(snapshot.ResDataImportCrons) {
		if m := c.Str("spec", "managedDataSource"); m != "" {
			crons[c.Str("metadata", "namespace")+"/"+m] = c
		}
	}
	claims := map[string]snapshot.Object{}
	for _, p := range s.Of(snapshot.ResPVCs) {
		claims[objKey(p)] = p
	}
	used, usedKnown := dataSourceUsers(s)
	var rows []Row
	have := map[string]bool{}
	for _, d := range s.Of(snapshot.ResDataSources) {
		ns, name := d.Str("metadata", "namespace"), d.Str("metadata", "name")
		key := ns + "/" + name
		have[key] = true
		cells := cronCells(crons[key])
		cells["namespace"], cells["name"] = ns, name
		cells["created"] = nilIfEmpty(d.Str("metadata", "creationTimestamp"))
		switch condStatus(d, "Ready") {
		case "True":
			cells["ready"] = "Ready"
		case "False":
			cells["ready"] = "Not ready"
		}
		kind, srcName, srcNS := dataSourceSource(d, ns)
		cells["sourceKind"], cells["source"] = nilIfEmpty(kind), nilIfEmpty(srcName)
		if kind == "pvc" {
			if p, ok := claims[srcNS+"/"+srcName]; ok {
				cells["size"] = positive(p.Str("status", "capacity", "storage"), parseBytes)
			}
		}
		if usedKnown {
			cells["usedBy"] = int64(len(used[key]))
		}
		if _, ok := cells["cron"]; !ok {
			cells["cron"] = nil
		}
		rows = append(rows, Row{ID: key, Cells: cells})
	}
	for key, c := range crons {
		if have[key] {
			continue
		}
		cells := cronCells(c)
		cells["namespace"], cells["name"] = c.Str("metadata", "namespace"), c.Str("spec", "managedDataSource")
		if usedKnown {
			cells["usedBy"] = int64(len(used[key]))
		}
		rows = append(rows, Row{ID: key, Cells: cells})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}

// cronCells is what an import cron says about the image it keeps; nil for no cron.
func cronCells(c snapshot.Object) map[string]Cell {
	cells := map[string]Cell{}
	if c == nil {
		return cells
	}
	cells["cron"] = c.Str("metadata", "name")
	cells["schedule"] = nilIfEmpty(c.Str("spec", "schedule"))
	if n, ok := c.Int("spec", "importsToKeep"); ok {
		cells["importsToKeep"] = n
	}
	cells["lastImport"] = nilIfEmpty(c.Str("status", "lastImportTimestamp"))
	cells["importSource"] = nilIfEmpty(c.Str("spec", "template", "spec", "source", "registry", "url"))
	return cells
}

// dataSourceSource is what a data source copies from: its spec's source, else
// the status's. The namespace of a claim that names none is the data source's.
func dataSourceSource(d snapshot.Object, ns string) (kind, name, srcNS string) {
	for _, path := range [][]string{{"spec", "source"}, {"status", "source"}} {
		for _, k := range []string{"pvc", "snapshot"} {
			if m := d.Map(append(append([]string(nil), path...), k)...); m != nil && m.Str("name") != "" {
				return k, m.Str("name"), orDefault(m.Str("namespace"), ns)
			}
		}
	}
	return "", "", ""
}

// dataSourceUsers maps each data source to the VMs whose data volume templates
// name it. ok is false unless the VMs of every namespace were read: a count of
// users from some namespaces would understate.
func dataSourceUsers(s *snapshot.Snapshot) (map[string]map[string]bool, bool) {
	if !readEverywhere(s, snapshot.ResVMs) {
		return nil, false
	}
	out := map[string]map[string]bool{}
	for _, vm := range s.VMs() {
		ns := vm.Str("metadata", "namespace")
		for _, t := range vm.List("spec", "dataVolumeTemplates") {
			ref := t.Map("spec", "sourceRef")
			if ref == nil || (ref.Str("kind") != "" && ref.Str("kind") != "DataSource") {
				continue
			}
			key := orDefault(ref.Str("namespace"), ns) + "/" + ref.Str("name")
			if out[key] == nil {
				out[key] = map[string]bool{}
			}
			out[key][objKey(vm)] = true
		}
	}
	return out, true
}
