package tables

import (
	"fmt"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// storageClassesTable is "storageClasses" in data-model.md: one row per
// StorageClass, what RVTools calls a datastore. Capacity, used and free come
// from Ceph pool metrics, which arrive with the metrics ticket, so they are not
// known here; which classes share a pool is known from the class's parameters,
// so the note that explains usage over 100 % is ready when they do.
func storageClassesTable() Table {
	const notRead = "Ceph classes only: the pool's figures from Prometheus, which need the right to read cluster-wide metrics. Capacity is what the pool stores plus what it can still take. A CephFS class that names no data pool shows its file system's first data pool, named <file system>-data0 as Rook names it. Empty for any other storage and when Prometheus has no figure."
	return Table{
		ID:      "storageClasses",
		Title:   "Storage classes",
		About:   "One row is a StorageClass, the same idea as a datastore in RVTools. Use the table to compare classes, see how many claims and how much requested space each holds, and, for Ceph, how full the pool is.",
		RVSheet: "vDatastore",
		Columns: []Column{
			{Key: "name", Search: SearchText, Label: "Storage class", RVToolsName: "Name", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The name of the StorageClass.",
				Source:  "metadata.name of the StorageClass.",
				Unknown: "Never. Every class has a name."},
			{Key: "provisioner", Label: "Provisioner", RVToolsName: "Type", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The CSI driver that creates the volumes.",
				Source:  "provisioner of the StorageClass.",
				Unknown: "Never. The field is required on a StorageClass."},
			{Key: "default", Label: "Default", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Whether a claim that names no class gets this one.",
				Source:  "Yes when the StorageClass annotation storageclass.kubernetes.io/is-default-class (or the older beta one) is true, otherwise No.",
				Unknown: "Never. A class without the annotation shows No."},
			{Key: "virtDefault", Label: "Virtualization default", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Whether this is the class a VM disk gets when no class is named (storageclass.kubevirt.io/is-default-virt-class).",
				Source:  "Yes when the StorageClass annotation storageclass.kubevirt.io/is-default-virt-class is true, otherwise No.",
				Unknown: "Never. A class without the annotation shows No."},
			{Key: "reclaimPolicy", Label: "Reclaim policy", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "Delete removes the volume when its claim is deleted; Retain keeps it.",
				Source:  "reclaimPolicy of the StorageClass.",
				Unknown: "A dash when the StorageClass object has no reclaimPolicy field."},
			{Key: "volumeBindingMode", Label: "Binding mode", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "Immediate creates the volume at once; WaitForFirstConsumer waits until a VM or pod uses the claim.",
				Source:  "volumeBindingMode of the StorageClass.",
				Unknown: "A dash when the StorageClass object has no volumeBindingMode field."},
			{Key: "allowExpansion", Label: "Expansion allowed", Type: TypeBadge, Filter: FilterEnum, Sort: true,
				Help:    "Whether a claim of this class can be made larger.",
				Source:  "allowVolumeExpansion of the StorageClass: Yes for true, No for false.",
				Unknown: "A dash when the field is not set on the StorageClass."},
			{Key: "pvcCount", Label: "PVCs", Type: TypeInt, Default: true, Filter: FilterRange, Sort: true,
				Help:    "Claims that name this class. Not known unless you may read the claims of every namespace.",
				Source:  "Counted by VirtLens: the PersistentVolumeClaims whose spec.storageClassName is this class. It is 0 when no claim names it.",
				Unknown: "Empty unless your user read the claims of every namespace."},
			{Key: "requested", Label: "Requested", RVToolsName: "Provisioned MiB", Type: TypeBytes, Unit: "bytes", Default: true, Filter: FilterRange, Sort: true,
				Help:    "The sum of the sizes the claims of this class ask for. Not known unless you may read the claims of every namespace.",
				Source:  "Summed by VirtLens: spec.resources.requests.storage of every claim that names this class. It is 0 when no claim names it.",
				Unknown: "Empty unless your user read the claims of every namespace, and also when one claim of the class has no readable storage request, because the sum would be too low."},
			{Key: "capacity", Label: "Capacity", RVToolsName: "Capacity MiB", Type: TypeBytes, Unit: "bytes", Filter: FilterRange, Sort: true, Help: notRead,
				Source:  "Metrics, Ceph classes only: the sum of ceph_pool_stored and ceph_pool_max_avail (templates m15-ceph-stored and m15-ceph-max-avail) for the pool the Ceph pool column names.",
				Unknown: "A dash for a class that is not Ceph or names no pool, when Prometheus has no figure for the pool, and when metrics were not read."},
			{Key: "used", Label: "Used", RVToolsName: "In Use MiB", Type: TypeBytes, Unit: "bytes", Filter: FilterRange, Sort: true, Help: notRead,
				Source:  "Metrics, Ceph classes only: ceph_pool_stored (template m15-ceph-stored) for the pool the Ceph pool column names.",
				Unknown: "A dash for a class that is not Ceph or names no pool, when Prometheus has no figure for the pool, and when metrics were not read."},
			{Key: "free", Label: "Free", RVToolsName: "Free MiB", Type: TypeBytes, Unit: "bytes", Filter: FilterRange, Sort: true, Help: notRead,
				Source:  "Metrics, Ceph classes only: ceph_pool_max_avail (template m15-ceph-max-avail) for the pool the Ceph pool column names.",
				Unknown: "A dash for a class that is not Ceph or names no pool, when Prometheus has no figure for the pool, and when metrics were not read."},
			{Key: "pool", Label: "Ceph pool", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "For a Ceph class, the cluster and pool (or file system) its parameters name. Not known for any other kind of storage, or when the class does not name one.",
				Source:  "The parameters of the StorageClass. RBD class (provisioner ending rbd.csi.ceph.com): clusterID and pool. CephFS class (provisioner ending cephfs.csi.ceph.com): clusterID and fsName, and the pool parameter when there is one.",
				Unknown: "A dash for a class that is not RBD or CephFS, or whose parameters lack the cluster ID or the pool or file system name."},
			{Key: "sharedPoolWith", Label: "Shares pool with", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "Other classes on the same Ceph pool. They draw on one capacity, so the usage of the pool counts every class's data and the classes' percentages can add up to more than 100 %. none means no other class; not known means the class is not Ceph or names no pool.",
				Source:  "Worked out by VirtLens: the other classes whose driver kind, Ceph cluster and pool (or file system and data pool) are the same as this class's. It reads none when there is no other.",
				Unknown: "A dash when the Ceph pool column is empty: the class is not Ceph or names no pool."},
			{Key: "poolNote", Label: "Pool note", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "Why usage over 100 % is not an error, when the class shares a pool.",
				Source:  "Written by VirtLens when the class shares its Ceph pool with another class.",
				Unknown: "A dash when the class does not share a pool, including when it is not Ceph or names no pool."},
			{Key: "accessModes", Label: "Access modes", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "The access modes the class's storage profile allows, with the volume mode each goes with. Not known if the profile cannot be read.",
				Source:  "The StorageProfile that has the same name as the class: the accessModes of status.claimPropertySets, else of spec.claimPropertySets, each with its volumeMode.",
				Unknown: "A dash when there is no StorageProfile of that name, when StorageProfiles could not be read or the cluster has none, or when the profile lists no access mode."},
			{Key: "volumeMode", Label: "Volume mode", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "Block or Filesystem, from the class's storage profile.",
				Source:  "The StorageProfile that has the same name as the class: the distinct volumeMode values of status.claimPropertySets, else of spec.claimPropertySets.",
				Unknown: "A dash when there is no StorageProfile of that name, when StorageProfiles could not be read or the cluster has none, or when the profile names no volume mode."},
			{Key: "cloneStrategy", Label: "Clone strategy", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "How CDI copies a disk on this class: csi-clone, snapshot or copy. The profile's own setting, else the one CDI found.",
				Source:  "The StorageProfile that has the same name as the class: spec.cloneStrategy, else status.cloneStrategy.",
				Unknown: "A dash when there is no StorageProfile of that name, when StorageProfiles could not be read or the cluster has none, or when neither field is set."},
		},
		Needs: snapshot.ResStorageClasses,
		Rows:  storageClassRows,
	}
}

type claimTotals struct {
	count, requested int64
	requestedKnown   bool
}

func storageClassRows(s *snapshot.Snapshot) []Row {
	if s == nil {
		return nil
	}
	totals, known := claimTotalsByClass(s)
	classes := s.Of(snapshot.ResStorageClasses)
	pools := poolOf(classes)
	profiles := map[string]snapshot.Object{}
	if readInScope(s, snapshot.ResStorageProfiles) && !s.IsMissing(snapshot.ResStorageProfiles) {
		for _, p := range s.Of(snapshot.ResStorageProfiles) {
			profiles[p.Str("metadata", "name")] = p
		}
	}
	rows := make([]Row, 0, len(classes))
	for _, c := range classes {
		name := c.Str("metadata", "name")
		ann := c.Map("metadata", "annotations")
		cells := map[string]Cell{
			"name":              name,
			"provisioner":       nilIfEmpty(c.Str("provisioner")),
			"default":           classFlag(ann, "storageclass.kubernetes.io/is-default-class", "storageclass.beta.kubernetes.io/is-default-class"),
			"virtDefault":       classFlag(ann, "storageclass.kubevirt.io/is-default-virt-class"),
			"reclaimPolicy":     nilIfEmpty(c.Str("reclaimPolicy")),
			"volumeBindingMode": nilIfEmpty(c.Str("volumeBindingMode")),
			"allowExpansion":    boolCell(c["allowVolumeExpansion"]),
			"capacity":          nil, // the pool's figures are filled from the metrics sample
			"used":              nil,
			"free":              nil,
		}
		if known {
			t := totals[name]
			if t == nil {
				t = &claimTotals{requestedKnown: true}
			}
			cells["pvcCount"] = t.count
			if t.requestedKnown {
				cells["requested"] = t.requested
			}
		}
		if p, ok := pools[name]; ok {
			cells["pool"] = p.display
			if len(p.others) == 0 {
				cells["sharedPoolWith"] = "none"
			} else {
				cells["sharedPoolWith"] = strings.Join(p.others, ", ")
				cells["poolNote"] = fmt.Sprintf("Shares Ceph pool %s with %s. Usage is the pool's, so it counts every class's data, and the classes' percentages add up to more than 100 %%.", p.display, strings.Join(p.others, ", "))
			}
		}
		if prof, ok := profiles[name]; ok {
			cells["accessModes"], cells["volumeMode"], cells["cloneStrategy"] = profileCells(prof)
		}
		rows = append(rows, Row{ID: name, Cells: cells})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}

func classFlag(ann snapshot.Object, keys ...string) Cell {
	for _, k := range keys {
		if v, _ := ann[k].(string); v == "true" {
			return "Yes"
		}
	}
	return "No"
}

// claimTotalsByClass counts the claims of each class and sums what they ask
// for. ok is false when the claims of every namespace were not read: a partial
// count would read as the whole.
func claimTotalsByClass(s *snapshot.Snapshot) (map[string]*claimTotals, bool) {
	if !readEverywhere(s, snapshot.ResPVCs) {
		return nil, false
	}
	out := map[string]*claimTotals{}
	for _, p := range s.Of(snapshot.ResPVCs) {
		class := p.Str("spec", "storageClassName")
		if class == "" {
			continue
		}
		t := out[class]
		if t == nil {
			t = &claimTotals{requestedKnown: true}
			out[class] = t
		}
		t.count++
		if n, ok := parseBytes(p.Str("spec", "resources", "requests", "storage")); ok {
			t.requested += n
		} else {
			t.requestedKnown = false
		}
	}
	return out, true
}

// pool is where a Ceph class puts its volumes, and the other classes that put
// theirs in the same place.
type pool struct {
	display string
	others  []string
}

// poolOf finds the Ceph pool (RBD) or file system (CephFS) of each class from its
// parameters and the classes that share each. The key is the driver kind, the
// Ceph cluster and the pool, or the file system and the data pool when one is
// named: two classes with the same key write to the same place. A class that is
// not Ceph, or whose parameters name no pool, has no entry, so it is not known
// to share and is never reported as sharing nothing.
func poolOf(classes []snapshot.Object) map[string]pool {
	type entry struct{ name, key, display string }
	var entries []entry
	for _, c := range classes {
		prov, params := c.Str("provisioner"), c.Map("parameters")
		cluster := params.Str("clusterID")
		var key, display string
		switch {
		case strings.HasSuffix(prov, "rbd.csi.ceph.com") && cluster != "" && params.Str("pool") != "":
			key, display = "rbd/"+cluster+"/"+params.Str("pool"), cluster+"/"+params.Str("pool")
		case strings.HasSuffix(prov, "cephfs.csi.ceph.com") && cluster != "" && params.Str("fsName") != "":
			display = cluster + "/" + params.Str("fsName")
			if dp := params.Str("pool"); dp != "" {
				display += "/" + dp
			}
			key = "cephfs/" + display
		default:
			continue
		}
		entries = append(entries, entry{c.Str("metadata", "name"), key, display})
	}
	out := map[string]pool{}
	for _, e := range entries {
		p := pool{display: e.display}
		for _, o := range entries {
			if o.key == e.key && o.name != e.name {
				p.others = append(p.others, o.name)
			}
		}
		sort.Strings(p.others)
		out[e.name] = p
	}
	return out
}

// profileCells reads a StorageProfile: the access modes with their volume modes
// (from status, which is what CDI works out, else the spec's override), the
// distinct volume modes, and the clone strategy (the spec's override first).
func profileCells(p snapshot.Object) (accessModes, volumeMode, cloneStrategy Cell) {
	sets := p.List("status", "claimPropertySets")
	if len(sets) == 0 {
		sets = p.List("spec", "claimPropertySets")
	}
	var modes, vols []string
	for _, set := range sets {
		vm := set.Str("volumeMode")
		for _, m := range strList(set["accessModes"]) {
			if vm != "" {
				modes = append(modes, m+" ("+vm+")")
			} else {
				modes = append(modes, m)
			}
		}
		if vm != "" && !contains(vols, vm) {
			vols = append(vols, vm)
		}
	}
	clone := p.Str("spec", "cloneStrategy")
	if clone == "" {
		clone = p.Str("status", "cloneStrategy")
	}
	return joinOrNil(modes), joinOrNil(vols), nilIfEmpty(clone)
}
