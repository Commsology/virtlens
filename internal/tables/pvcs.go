package tables

import (
	"fmt"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// pvcsTable is "pvcs" in data-model.md. The used column needs kubelet metrics,
// which arrive with the metrics ticket, so it is not built here.
func pvcsTable() Table {
	return Table{
		ID:    "pvcs",
		Title: "PVCs",
		About: "One row is a PersistentVolumeClaim (PVC), a request for storage. Use the table to see what each claim is for, which VM uses it, how full it is and whether it is left over and could be reviewed for deletion.",
		Columns: []Column{
			{Key: "namespace", Search: SearchText, Label: "Namespace", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The namespace of the claim.",
				Source:  "metadata.namespace of the PersistentVolumeClaim.",
				Unknown: "Never. Every claim is in a namespace."},
			{Key: "name", Search: SearchText, Label: "PVC", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The name of the claim.",
				Source:  "metadata.name of the PersistentVolumeClaim.",
				Unknown: "Never. Every claim has a name."},
			{Key: "status", Label: "Status", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Bound, Pending (no volume yet) or Lost.",
				Source:  "status.phase of the PersistentVolumeClaim.",
				Unknown: "A dash when the claim has no status.phase yet."},
			{Key: "capacity", Label: "Capacity", Type: TypeBytes, Unit: "bytes", Default: true, Filter: FilterRange, Sort: true,
				Help:    "The size of the volume. Empty while the claim is Pending.",
				Source:  "status.capacity.storage of the PersistentVolumeClaim, read as bytes.",
				Unknown: "Empty while the claim is Pending, or when the quantity is missing or not greater than zero."},
			{Key: "requested", Label: "Requested", Type: TypeBytes, Unit: "bytes", Filter: FilterRange, Sort: true,
				Help:    "The size the claim asks for. A claim still waiting for a volume shows this, never 0.",
				Source:  "spec.resources.requests.storage of the PersistentVolumeClaim, read as bytes.",
				Unknown: "A dash when the claim has no storage request, or the quantity is not greater than zero."},
			{Key: "used", Label: "Used", Type: TypeBytes, Unit: "bytes", Filter: FilterRange, Sort: true,
				Help:    "Bytes in use on the volume, as the kubelet counts them on the node that mounts it. Not known for a block-mode claim: the kubelet asks the storage driver, and for a raw block device the driver reports the device's size, not what the guest wrote (the CSI specification lets a driver omit used and available for block volumes; the kubelet itself reads only the size). Not known either when no pod mounts the claim. The next column says which.",
				Source:  "Metrics: the series kubelet_volume_stats_used_bytes (template m16-pvc-used) for this namespace and claim, highest value when several nodes report it. Never read for a claim whose spec.volumeMode is Block.",
				Unknown: "A dash for a Block claim, when no pod mounts the claim, when Prometheus has no series for it, and when metrics were not read. The Used: why not known column says which."},
			{Key: "usedReason", Label: "Used: why not known", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "Why Used is empty: block volume (the driver cannot see what the guest wrote), claim not mounted on a node (the kubelet measures only volumes a pod has mounted), no series for this claim (Prometheus has no kubelet figure for it), or metrics not read. Empty when Used has a figure.",
				Source:  "Set by VirtLens when Used is empty: Block volume; metrics not read; claim not mounted on a node (only when the pods were read); or no series for this claim.",
				Unknown: "A dash when Used has a figure. Without metrics the cell always has the reason metrics not read, or the Block reason."},
			{Key: "storageClass", Label: "Storage class", Type: TypeLink, Default: true, Filter: FilterEnum, Sort: true,
				LinkTable: "storageClasses", LinkColumn: "name", Help: "Opens the class in the Storage table.",
				Source:  "spec.storageClassName of the PersistentVolumeClaim.",
				Unknown: "A dash when the claim names no storage class."},
			{Key: "volumeMode", Label: "Volume mode", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "Block or Filesystem: how the volume is given to the pod.",
				Source:  "spec.volumeMode of the PersistentVolumeClaim.",
				Unknown: "A dash when the object has no spec.volumeMode."},
			{Key: "accessModes", Label: "Access modes", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "How many nodes may use the volume at once, as the claim lists them (ReadWriteOnce, ReadWriteMany and so on).",
				Source:  "spec.accessModes of the PersistentVolumeClaim, else status.accessModes.",
				Unknown: "A dash when neither field lists a mode."},
			{Key: "category", Label: "Category", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "What the claim is for, by the first rule that fits: VM state (a vTPM or EFI claim KubeVirt keeps for a VM), Export (made for a VM export), Golden image (a data source or import cron uses it), Clone source (data volumes or VM templates copy from it and no VM uses it), Hotplug (a VM or instance attaches it as a hot-plugged volume), VM disk (a VM uses it, or CDI made it for a disk), App data (anything else).",
				Source:  "Worked out by VirtLens by the first rule that fits, from the claim's labels, owner references and annotations, and from which VMs, data volumes, data sources and import crons refer to it.",
				Unknown: "Never. The last rule, App data, fits any claim the other rules do not."},
			{Key: "vm", Label: "VM", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The VMs that use the claim or own it, or the VM whose state it holds.",
				Source:  "Worked out by VirtLens: the VMs whose volumes (in the VirtualMachine template or the VMI) or data volume templates use the claim, the VirtualMachine named in an owner reference, and the VM named in the persistent-state-for label.",
				Unknown: "A dash when no VM uses or owns the claim, or when the VMs could not be read."},
			{Key: "dataVolume", Label: "DataVolume", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "The data volume of the same name, or the one that owns the claim.",
				Source:  "Worked out by VirtLens: the DataVolume that has the same name as the claim, else the DataVolume named by an owner reference of the claim when that DataVolume exists.",
				Unknown: "A dash when neither exists, or when DataVolumes could not be read."},
			{Key: "orphan", Label: "Orphan", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Yes: made for a VM or data volume and nothing references it now: no VM, pod, data volume (including one that copies from it), golden image, snapshot, restore or export. Review: it may belong to a migration that is not finished, to a VM restore, or to a VM that may come back; or it looks like application data that no pod mounts now but a workload scaled to zero may use later. No: something uses it. Not known: a list needed to tell (VMs, pods, data volumes, snapshots, restores or exports) was not readable.",
				Source:  "Worked out by VirtLens by the rules in the Help text, from the VMs, VMIs, pods, DataVolumes, data sources, import crons, VM snapshots, restores, exports and migration plans that refer to the claim.",
				Unknown: "Not known when a list needed to decide could not be read: VMs and VMIs, DataVolumes, VM snapshots, restores and exports, data sources and import crons, or pods. A rule that already found a use or an owner is applied first, so this happens only for a claim nothing else claimed."},
			{Key: "orphanReason", Label: "Orphan reason", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "Why the Orphan column says what it says.",
				Source:  "Written by VirtLens together with the Orphan verdict.",
				Unknown: "Never. Every verdict has a reason, including Not known."},
			{Key: "freesSpaceOnDelete", Label: "Frees space on delete", Type: TypeBadge, Filter: FilterEnum, Sort: true,
				Help:    "Yes if the volume's reclaim policy is Delete, so deleting the claim frees its capacity; No if it is Retain, so the volume stays; empty claims that hold no volume free nothing.",
				Source:  "The persistentVolumeReclaimPolicy of the PersistentVolume named in spec.volumeName, else the reclaimPolicy of the claim's StorageClass. Delete gives Yes, Retain or Recycle gives No. A Pending claim with no volume gives No.",
				Unknown: "A dash when the claim has no volume and is not Pending, or when neither the PersistentVolume nor the StorageClass could be read or says a policy."},
			{Key: "pv", Search: SearchText, Label: "Volume", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "The PersistentVolume the claim is bound to.",
				Source:  "spec.volumeName of the PersistentVolumeClaim.",
				Unknown: "A dash when the claim is not bound to a volume yet."},
			{Key: "created", Label: "Created", Type: TypeTime, Default: true, Filter: FilterNone, Sort: true,
				Help:    "When the claim was created.",
				Source:  "metadata.creationTimestamp of the PersistentVolumeClaim.",
				Unknown: "A dash when the object carries no creationTimestamp."},
		},
		Needs: snapshot.ResPVCs,
		Rows:  pvcRows,
	}
}

// Categories, in the order the rules are tried.
const (
	catState   = "VM state"
	catExport  = "Export"
	catGolden  = "Golden image"
	catClone   = "Clone source"
	catHotplug = "Hotplug"
	catDisk    = "VM disk"
	catApp     = "App data"
)

// claimCtx is everything the rules look at besides the claim itself.
type claimCtx struct {
	s       *snapshot.Snapshot
	uses    map[string][]use
	podUses map[string][]string // ns/claim -> pods that mount it and have not finished
	// refs name why a claim is in use by something other than a VM or pod: a data
	// volume that copies from it or owns it, a KubeVirt snapshot, restore or export.
	refs     map[string]string
	snapRead bool
	vms      map[string]bool
	pvcs     map[string]bool
	dvs      map[string]bool
	golden   map[string]string          // ns/claim -> what makes it a golden image
	clones   map[string]map[string]bool // ns/claim -> the data volumes and VM templates (ns/name) that copy from it
	plans    map[string]snapshot.Object
	pvs      map[string]snapshot.Object
	classes  map[string]snapshot.Object
	vmsRead  bool
	podsRead bool
	dvsRead  bool
	goldRead bool
	planRead bool
	migRead  bool
}

func newClaimCtx(s *snapshot.Snapshot) *claimCtx {
	c := &claimCtx{s: s, uses: claimUses(s), vms: map[string]bool{}, pvcs: map[string]bool{}, dvs: map[string]bool{}, golden: map[string]string{}, clones: map[string]map[string]bool{},
		plans: map[string]snapshot.Object{}, pvs: map[string]snapshot.Object{}, classes: map[string]snapshot.Object{},
		podUses:  map[string][]string{},
		refs:     map[string]string{},
		snapRead: readInScope(s, snapshot.ResVMSnapshots) && readInScope(s, snapshot.ResVMSnapshotContents) && readInScope(s, snapshot.ResVMRestores) && readInScope(s, snapshot.ResVMExports),
		podsRead: readInScope(s, snapshot.ResPods),
		vmsRead:  readInScope(s, snapshot.ResVMs) && readInScope(s, snapshot.ResVMIs),
		dvsRead:  readInScope(s, snapshot.ResDataVolumes),
		goldRead: readInScope(s, snapshot.ResDataSources) && readInScope(s, snapshot.ResDataImportCrons),
		planRead: readInScope(s, snapshot.ResMTVPlans) && !s.IsMissing(snapshot.ResMTVPlans),
		migRead:  readInScope(s, snapshot.ResMTVMigrations) && !s.IsMissing(snapshot.ResMTVMigrations),
	}
	for _, vm := range s.VMs() {
		c.vms[objKey(vm)] = true
	}
	for _, p := range s.Of(snapshot.ResPVCs) {
		c.pvcs[objKey(p)] = true
	}
	c.podUses = claimPodUses(s)
	for _, d := range s.Of(snapshot.ResDataVolumes) {
		c.dvs[objKey(d)] = true
	}
	c.indexReferences()
	for _, ds := range s.Of(snapshot.ResDataSources) {
		ns := ds.Str("metadata", "namespace")
		for _, path := range [][]string{{"spec", "source", "pvc"}, {"status", "source", "pvc"}} {
			if p := ds.Map(path...); p != nil && p.Str("name") != "" {
				c.golden[orDefault(p.Str("namespace"), ns)+"/"+p.Str("name")] = "data source " + ds.Str("metadata", "name")
			}
		}
	}
	for _, cron := range s.Of(snapshot.ResDataImportCrons) {
		if p := cron.Map("status", "lastImportedPVC"); p != nil && p.Str("name") != "" {
			c.golden[orDefault(p.Str("namespace"), cron.Str("metadata", "namespace"))+"/"+p.Str("name")] = "import cron " + cron.Str("metadata", "name")
		}
	}
	for _, p := range s.Of(snapshot.ResMTVPlans) {
		c.plans[p.Str("metadata", "uid")] = p
	}
	for _, pv := range s.Of(snapshot.ResPVs) {
		c.pvs[pv.Str("metadata", "name")] = pv
	}
	for _, cl := range s.Of(snapshot.ResStorageClasses) {
		c.classes[cl.Str("metadata", "name")] = cl
	}
	return c
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func pvcRows(s *snapshot.Snapshot) []Row {
	if s == nil {
		return nil
	}
	ctx := newClaimCtx(s)
	rows := make([]Row, 0, len(s.Of(snapshot.ResPVCs)))
	for _, p := range s.Of(snapshot.ResPVCs) {
		rows = append(rows, Row{ID: objKey(p), Cells: ctx.cells(p)})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}

func ownerNamed(p snapshot.Object, kind string) string {
	for _, r := range p.List("metadata", "ownerReferences") {
		if r.Str("kind") == kind {
			return r.Str("name")
		}
	}
	return ""
}

// stateVM is the VM a vTPM or EFI state claim belongs to, from KubeVirt's label.
func stateVM(p snapshot.Object) string { return p.Str("metadata", "labels", "persistent-state-for") }

func isStateClaim(p snapshot.Object) bool {
	return stateVM(p) != "" || strings.HasPrefix(p.Str("metadata", "name"), "persistent-state-for-")
}

// madeForADisk reports whether the claim carries a sign CDI, Forklift or
// KubeVirt made it for a disk: a CDI annotation, a migration plan label, or an
// owner that is a data volume, a VM or a VM export.
func madeForADisk(p snapshot.Object) bool {
	for k := range p.Map("metadata", "annotations") {
		if strings.HasPrefix(k, "cdi.kubevirt.io/") {
			return true
		}
	}
	if p.Str("metadata", "labels", "plan") != "" {
		return true
	}
	return ownerNamed(p, "DataVolume") != "" || ownerNamed(p, "VirtualMachine") != "" || ownerNamed(p, "VirtualMachineExport") != ""
}

func (c *claimCtx) category(p snapshot.Object) string {
	key := objKey(p)
	us := c.uses[key]
	switch {
	case isStateClaim(p):
		return catState
	case ownerNamed(p, "VirtualMachineExport") != "":
		return catExport
	case c.golden[key] != "" || p.Str("metadata", "labels", "cdi.kubevirt.io/dataImportCron") != "":
		return catGolden
	case len(us) == 0 && len(c.clones[key]) > 0:
		return c.cloneSource(key)
	case anyHotplug(us):
		return catHotplug
	case len(us) > 0 || ownerNamed(p, "VirtualMachine") != "" || madeForADisk(p):
		return catDisk
	}
	return catApp
}

// cloneSource is the category of a claim that others copy from, with how many.
func (c *claimCtx) cloneSource(key string) string {
	if n := len(c.clones[key]); n != 1 {
		return fmt.Sprintf("%s (%d disks cloned from it)", catClone, n)
	}
	return catClone + " (1 disk cloned from it)"
}

func anyHotplug(us []use) bool {
	for _, u := range us {
		if u.hotplug {
			return true
		}
	}
	return false
}

func (c *claimCtx) cells(p snapshot.Object) map[string]Cell {
	ns, name := p.Str("metadata", "namespace"), p.Str("metadata", "name")
	key := ns + "/" + name
	modes := strList(p.Map("spec")["accessModes"])
	if len(modes) == 0 {
		modes = strList(p.Map("status")["accessModes"])
	}
	var vms []string
	vms = append(vms, usedBy(c.uses[key])...)
	if o := ownerNamed(p, "VirtualMachine"); o != "" {
		vms = append(vms, o)
	}
	if v := stateVM(p); v != "" {
		vms = append(vms, v)
	}
	dv := ""
	switch {
	case c.dvs[key]:
		dv = name
	case ownerNamed(p, "DataVolume") != "" && c.dvs[ns+"/"+ownerNamed(p, "DataVolume")]:
		dv = ownerNamed(p, "DataVolume")
	}
	orphan, reason := c.orphan(p)
	return map[string]Cell{
		"namespace":          ns,
		"name":               name,
		"status":             nilIfEmpty(p.Str("status", "phase")),
		"capacity":           positive(p.Str("status", "capacity", "storage"), parseBytes),
		"requested":          positive(p.Str("spec", "resources", "requests", "storage"), parseBytes),
		"storageClass":       nilIfEmpty(p.Str("spec", "storageClassName")),
		"volumeMode":         nilIfEmpty(p.Str("spec", "volumeMode")),
		"accessModes":        joinOrNil(modes),
		"category":           c.category(p),
		"vm":                 joinOrNil(sortedUnique(vms)),
		"dataVolume":         nilIfEmpty(dv),
		"orphan":             orphan,
		"orphanReason":       reason,
		"freesSpaceOnDelete": c.freesSpace(p),
		"pv":                 nilIfEmpty(p.Str("spec", "volumeName")),
		"created":            nilIfEmpty(p.Str("metadata", "creationTimestamp")),
	}
}

// freesSpace says whether deleting the claim frees its capacity: the volume's
// reclaim policy when the volume is read, else its class's. A claim with no
// volume yet holds nothing.
func (c *claimCtx) freesSpace(p snapshot.Object) Cell {
	vol := p.Str("spec", "volumeName")
	if vol == "" {
		if p.Str("status", "phase") == "Pending" {
			return "No"
		}
		return nil
	}
	policy := ""
	if pv, ok := c.pvs[vol]; ok {
		policy = pv.Str("spec", "persistentVolumeReclaimPolicy")
	}
	if policy == "" {
		policy = c.classes[p.Str("spec", "storageClassName")].Str("reclaimPolicy")
	}
	switch policy {
	case "Delete":
		return "Yes"
	case "Retain", "Recycle":
		return "No"
	}
	return nil
}

// Orphan verdicts.
const (
	orphanYes    = "Yes"
	orphanNo     = "No"
	orphanReview = "Review"
)

// orphan applies the rule in the order that keeps a disk of a migration that
// is not finished from ever being called an orphan:
//
//  1. Something that uses or owns the claim (a VM, an instance, a pod that has not finished,
//     a golden image, an owner), that VirtLens can see, says No.
//  2. A vTPM or EFI state claim with no VM is Review: it may hold keys.
//  3. A claim a migration plan labelled is Review unless its plan is shown to be
//     finished or gone; a plan or migration list that cannot be read is Review.
//  4. Only then, if the VMs, data volumes, data sources, crons and pods were read, does
//     a claim made for a disk and referenced by nothing say Yes.
//  5. A claim with no sign of a disk's origin is application data: if no
//     pod mounts it either it is Review, not Yes, because a workload
//     scaled to zero may mount it again; with the pods not read it is not known.
func (c *claimCtx) orphan(p snapshot.Object) (Cell, string) {
	ns, name := p.Str("metadata", "namespace"), p.Str("metadata", "name")
	key := ns + "/" + name
	if us := c.uses[key]; len(us) > 0 {
		names := usedBy(us)
		if len(names) == 1 {
			return orphanNo, "Used by VM " + names[0] + "."
		}
		return orphanNo, "Used by VMs " + strings.Join(names, ", ") + "."
	}
	if pods := sortedUnique(c.podUses[key]); len(pods) > 0 {
		if len(pods) == 1 {
			return orphanNo, "Used by pod " + pods[0] + "."
		}
		return orphanNo, "Used by pods " + strings.Join(pods, ", ") + "."
	}
	if g := c.golden[key]; g != "" {
		return orphanNo, "A golden image: the " + g + " uses it."
	}
	if p.Str("metadata", "labels", "cdi.kubevirt.io/dataImportCron") != "" {
		return orphanNo, "A golden image: an import cron made it."
	}
	if x := ownerNamed(p, "VirtualMachineExport"); x != "" {
		return orphanNo, "Owned by VM export " + x + ", which the cluster removes with the export."
	}
	if t := ownerNamed(p, "PersistentVolumeClaim"); t != "" {
		// CDI's prime claim is owned by the claim being filled (import, clone, upload, populator).
		if c.pvcs[ns+"/"+t] {
			return orphanNo, "Temporary claim for " + t + ", which still exists."
		}
		return orphanReview, "Temporary claim for " + t + ", which no longer exists. CDI removes a temporary claim when its work ends, so this one may be left over or may be being cleaned up: for review."
	}
	if r := c.refs[key]; r != "" {
		return orphanNo, r
	}
	if c.dvs[key] {
		return orphanNo, "Its data volume still exists."
	}
	if d := ownerNamed(p, "DataVolume"); d != "" && c.dvs[ns+"/"+d] {
		return orphanNo, "Owned by data volume " + d + ", which still exists."
	}
	if v := ownerNamed(p, "VirtualMachine"); v != "" && c.vms[ns+"/"+v] {
		return orphanNo, "Owned by VM " + v + "."
	}
	if restoreMarked(p) {
		return orphanReview, "Made by a VM restore (restore.kubevirt.io marks it). The restored VM may not exist yet or may need it again, so it is for review, not deletion."
	}
	if populatorPending(p) {
		return orphanReview, "A volume populator (" + p.Str("spec", "dataSourceRef", "kind") + ") is filling it and it is not bound yet, so it is for review, not deletion."
	}
	if isStateClaim(p) {
		return c.stateVerdict(p, ns)
	}
	planState := ""
	if plan := p.Str("metadata", "labels", "plan"); plan != "" {
		var cell Cell
		var reason string
		var decided bool
		if cell, reason, planState, decided = c.migrationVerdict(p, plan); decided {
			return cell, reason
		}
	}
	if !c.vmsRead {
		return nil, "Not known: VirtLens could not read the VMs, so it cannot tell whether one uses this claim."
	}
	if !c.dvsRead {
		return nil, "Not known: VirtLens could not read data volumes, so it cannot tell whether one owns this claim."
	}
	if !c.snapRead {
		return nil, "Not known: VirtLens could not read VM snapshots, restores or exports, so it cannot tell whether one names this claim."
	}
	if !c.goldRead {
		return nil, "Not known: VirtLens could not read data sources and import crons, so it cannot tell whether this is a golden image."
	}
	if !c.podsRead {
		return nil, "Not known: VirtLens could not read the pods, so it cannot tell whether a pod uses this claim."
	}
	if !madeForADisk(p) {
		return orphanReview, "No VM, data volume or pod uses it, but nothing says it was made for a disk. A workload scaled to zero, or a stateful set, may mount it again, so it is for review, not deletion."
	}
	if planState != "" {
		return orphanYes, "Left by migration plan " + c.planName(p, nil) + ", which " + planState + ", and nothing references it now: no VM, data volume or golden image."
	}
	return orphanYes, "Made for a VM disk by CDI, and nothing references it now: no VM, data volume or golden image."
}

func (c *claimCtx) stateVerdict(p snapshot.Object, ns string) (Cell, string) {
	if !c.vmsRead {
		return nil, "Not known: VirtLens could not read the VMs, so it cannot tell whether the VM this claim holds the state of still exists."
	}
	vm := stateVM(p)
	if vm != "" && c.vms[ns+"/"+vm] {
		return orphanNo, "Holds the state of VM " + vm + "."
	}
	who := "its VM"
	if vm != "" {
		who = "VM " + vm
	}
	return orphanReview, "Holds the state of " + who + ", which VirtLens cannot find. It may hold the vTPM keys or EFI variables of a VM that is stopped or being moved, so it is for review, not deletion."
}

// planName is the plan's name from the claim's own label, else the plan's.
func (c *claimCtx) planName(p snapshot.Object, plan snapshot.Object) string {
	if n := p.Str("metadata", "labels", "plan-name"); n != "" {
		return n
	}
	if n := plan.Str("metadata", "name"); n != "" {
		return n
	}
	return "(name not known)"
}

// migrationVerdict decides a claim a plan labelled. decided is false when the
// plan is shown finished or gone, and state then says which, for the reason the
// unreferenced rule gives.
func (c *claimCtx) migrationVerdict(p snapshot.Object, planUID string) (cell Cell, reason, state string, decided bool) {
	if !c.planRead {
		return orphanReview, "Carries a migration plan's label, but VirtLens cannot read the plans, so it cannot tell whether the migration is finished.", "", true
	}
	plan, found := c.plans[planUID]
	if !found {
		return nil, "", "no longer exists", false
	}
	name := c.planName(p, plan)
	finished := condStatus(plan, "Succeeded") == "True" || condStatus(plan, "Canceled") == "True"
	if !finished {
		notDone := "has not finished"
		for _, t := range []string{"Executing", "Failed"} {
			if condStatus(plan, t) == "True" {
				notDone += " (" + t + ")"
			}
		}
		return orphanReview, "Disk of migration plan " + name + ", which " + notDone + ". A migration in flight or a failed one that can be resumed still needs it.", "", true
	}
	if !c.migRead {
		return orphanReview, "Disk of migration plan " + name + ", which has finished, but VirtLens cannot read the migrations, so it cannot tell whether a newer one is running.", "", true
	}
	for _, m := range c.s.Of(snapshot.ResMTVMigrations) {
		ofPlan := m.Str("spec", "plan", "uid") == planUID ||
			m.Str("spec", "plan", "name") == plan.Str("metadata", "name") && m.Str("spec", "plan", "namespace") == plan.Str("metadata", "namespace")
		if !ofPlan {
			continue
		}
		if condStatus(m, "Succeeded") != "True" && condStatus(m, "Failed") != "True" && condStatus(m, "Canceled") != "True" {
			return orphanReview, "A migration of plan " + name + " is running.", "", true
		}
	}
	return nil, "", "has finished", false
}

// indexReferences records the claims that data volumes, snapshots, restores and
// exports name. A false orphan is the worst answer this table gives, so each of
// these counts as use.
func (c *claimCtx) indexReferences() {
	s := c.s
	ds := map[string]snapshot.Object{}
	for _, d := range s.Of(snapshot.ResDataSources) {
		ds[objKey(d)] = d
	}
	// noteCopy records that the data volume or VM template spec (in ns, called name)
	// copies from a claim, directly or through a data source.
	noteCopy := func(spec snapshot.Object, ns, name, who string) {
		if p := spec.Map("source", "pvc"); p != nil && p.Str("name") != "" {
			src := orDefault(p.Str("namespace"), ns) + "/" + p.Str("name")
			c.refs[src] = who + " copies from it."
			c.addClone(src, ns+"/"+name)
		}
		if ref := spec.Map("sourceRef"); ref != nil && (ref.Str("kind") == "" || ref.Str("kind") == "DataSource") {
			src := ds[orDefault(ref.Str("namespace"), ns)+"/"+ref.Str("name")]
			for _, path := range [][]string{{"spec", "source", "pvc"}, {"status", "source", "pvc"}} {
				if p := src.Map(path...); p != nil && p.Str("name") != "" {
					key := orDefault(p.Str("namespace"), src.Str("metadata", "namespace")) + "/" + p.Str("name")
					c.refs[key] = who + " copies from it through data source " + ref.Str("name") + "."
					c.addClone(key, ns+"/"+name)
				}
			}
		}
	}
	for _, vm := range s.VMs() {
		ns := vm.Str("metadata", "namespace")
		for _, t := range vm.List("spec", "dataVolumeTemplates") {
			noteCopy(t.Map("spec"), ns, t.Str("metadata", "name"), "A template of VM "+vm.Str("metadata", "name"))
		}
	}
	for _, dv := range s.Of(snapshot.ResDataVolumes) {
		ns, name := dv.Str("metadata", "namespace"), dv.Str("metadata", "name")
		noteCopy(dv.Map("spec"), ns, name, "A data volume ("+ns+"/"+name+")")
		if cl := dv.Str("status", "claimName"); cl != "" {
			c.refs[ns+"/"+cl] = "Its data volume " + name + " says it is its claim."
		}
	}
	for _, sc := range s.Of(snapshot.ResVMSnapshotContents) {
		ns := sc.Str("metadata", "namespace")
		for _, b := range sc.List("spec", "volumeBackups") {
			if n := b.Str("persistentVolumeClaim", "metadata", "name"); n != "" {
				c.refs[ns+"/"+n] = "A VM snapshot (" + sc.Str("metadata", "name") + ") was taken from it."
			}
		}
	}
	for _, r := range s.Of(snapshot.ResVMRestores) {
		ns := r.Str("metadata", "namespace")
		for _, v := range r.List("status", "restores") {
			if n := v.Str("persistentVolumeClaim"); n != "" {
				c.refs[ns+"/"+n] = "VM restore " + r.Str("metadata", "name") + " made or uses it."
			}
		}
	}
	for _, e := range s.Of(snapshot.ResVMExports) {
		if e.Str("spec", "source", "kind") == "PersistentVolumeClaim" && e.Str("spec", "source", "name") != "" {
			c.refs[e.Str("metadata", "namespace")+"/"+e.Str("spec", "source", "name")] = "VM export " + e.Str("metadata", "name") + " serves it."
		}
	}
}

func (c *claimCtx) addClone(src, target string) {
	if c.clones[src] == nil {
		c.clones[src] = map[string]bool{}
	}
	c.clones[src][target] = true
}

// restoreMarked reports whether a VM restore marked the claim.
func restoreMarked(p snapshot.Object) bool {
	for _, m := range []string{"labels", "annotations"} {
		for k := range p.Map("metadata", m) {
			if strings.HasPrefix(k, "restore.kubevirt.io/") {
				return true
			}
		}
	}
	return false
}

// populatorPending reports a claim that names a data source that is neither a
// claim nor a snapshot (a CDI or Forklift volume populator) and is not bound yet.
func populatorPending(p snapshot.Object) bool {
	kind := p.Str("spec", "dataSourceRef", "kind")
	if kind == "" || kind == "PersistentVolumeClaim" || kind == "VolumeSnapshot" {
		return false
	}
	return p.Str("spec", "volumeName") == "" || p.Str("status", "phase") == "Pending"
}

// claimPodUses maps ns/claim to the pods that mount it and have not finished.
func claimPodUses(s *snapshot.Snapshot) map[string][]string {
	uses := map[string][]string{}
	for _, pod := range s.Pods() {
		if ph := pod.Str("status", "phase"); ph == "Succeeded" || ph == "Failed" {
			continue
		}
		ns := pod.Str("metadata", "namespace")
		for _, v := range pod.List("spec", "volumes") {
			if cl := v.Str("persistentVolumeClaim", "claimName"); cl != "" {
				uses[ns+"/"+cl] = append(uses[ns+"/"+cl], pod.Str("metadata", "name"))
			}
		}
	}
	return uses
}
