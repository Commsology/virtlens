package tables

import (
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// lookup holds what a row needs from outside its own VM: the instance types, the claims and
// the data volumes. It is built once per table build.
type lookup struct {
	s            *snapshot.Snapshot
	instancetype map[string]snapshot.Object // "<ns>/<name>", cluster-wide ones under "/<name>"
	revision     map[string]snapshot.Object // "<ns>/<name>" of the controller revisions of instance types
	cpuModel     string                     // the cluster's default CPU model, "" when not read
	dataVolumes  map[string]snapshot.Object // "<ns>/<name>"
	claims       map[string]snapshot.Object // "<ns>/<name>"
}

func newLookup(s *snapshot.Snapshot) *lookup {
	l := &lookup{s: s, instancetype: map[string]snapshot.Object{}, revision: map[string]snapshot.Object{},
		dataVolumes: map[string]snapshot.Object{}, claims: map[string]snapshot.Object{}}
	for _, o := range s.Of(snapshot.ResDataVolumes) {
		l.dataVolumes[objKey(o)] = o
	}
	for _, o := range s.Of(snapshot.ResPVCs) {
		l.claims[objKey(o)] = o
	}
	for _, o := range s.Of(snapshot.ResControllerRevisions) {
		l.revision[o.Str("metadata", "namespace")+"/"+o.Str("metadata", "name")] = o
	}
	for _, o := range s.Of(snapshot.ResInstancetypes) {
		l.instancetype[o.Str("metadata", "namespace")+"/"+o.Str("metadata", "name")] = o
	}
	for _, o := range s.Of(snapshot.ResClusterInstancetypes) {
		l.instancetype["/"+o.Str("metadata", "name")] = o
	}
	return l
}

// vmView is one VM with its running instance, its instance type and the
// pieces of its spec most columns read.
type vmView struct {
	l        *lookup
	vm, vmi  snapshot.Object
	tpl      snapshot.Object // vm.spec.template.spec
	it       snapshot.Object // the spec of the instance type the VM names (its revision, else the live object), when readable
	ns, name string
}

func (l *lookup) view(vm snapshot.Object) vmView {
	ns, name := vm.Str("metadata", "namespace"), vm.Str("metadata", "name")
	v := vmView{l: l, vm: vm, vmi: l.s.VMI(ns, name), tpl: templateSpec(vm), ns: ns, name: name}
	v.it = l.instancetypeSpec(vm, ns)
	return v
}

const objectNameLabel = "instancetype.kubevirt.io/object-name"

// instancetypeSpec finds the instance type spec a VM was given the way KubeVirt
// does (pkg/instancetype/find/spec.go and revision.go): the revision named in
// the VM's spec; else the revision in its status, when labelled for this
// instance type; else the live object, by kind without regard to case, singular
// or plural, no kind meaning the cluster-wide one. A kind KubeVirt does not know
// finds nothing. Where the revision cannot be read (the user may not list
// revisions, or none exists) the live object is used instead, which KubeVirt
// would refuse to do.
func (l *lookup) instancetypeSpec(vm snapshot.Object, ns string) snapshot.Object {
	ref := vm.Map("spec", "instancetype")
	if ref == nil {
		return nil
	}
	if name := ref.Str("revisionName"); name != "" {
		if rev := l.revision[ns+"/"+name]; rev != nil {
			return rev.Map("data", "spec")
		}
	} else if name := vm.Str("status", "instancetypeRef", "controllerRevisionRef", "name"); name != "" {
		if rev := l.revision[ns+"/"+name]; rev != nil && rev.Str("metadata", "labels", objectNameLabel) == ref.Str("name") {
			return rev.Map("data", "spec")
		}
	}
	var live snapshot.Object
	switch strings.ToLower(ref.Str("kind")) {
	case "virtualmachineinstancetype", "virtualmachineinstancetypes":
		live = l.instancetype[ns+"/"+ref.Str("name")]
	case "virtualmachineclusterinstancetype", "virtualmachineclusterinstancetypes", "":
		live = l.instancetype["/"+ref.Str("name")]
	}
	return live.Map("spec")
}

func (v vmView) cells() map[string]Cell {
	storage, uncounted := v.storage()
	var storageUncounted Cell
	if uncounted {
		storageUncounted = "Yes"
	}
	return map[string]Cell{
		"name":                  v.name,
		"namespace":             v.ns,
		"status":                nilIfEmpty(v.vm.Str("status", "printableStatus")),
		"vcpus":                 v.vcpus(),
		"memory":                v.memory(),
		"node":                  nilIfEmpty(v.vmi.Str("status", "nodeName")),
		"ip":                    vmIP(v.vm, v.vmi),
		"os":                    vmOS(v.vm, v.vmi),
		"agent":                 vmAgent(v.vmi),
		"vcpusConfigured":       cellOf(v.configuredVCPUs()),
		"memoryConfigured":      cellOf(v.configuredMemory()),
		"storage":               storage,
		"storageUncounted":      storageUncounted,
		"disks":                 v.disks(),
		"nics":                  v.nics(),
		"ips":                   v.ips(),
		"osConfigured":          v.osConfigured(),
		"hostname":              v.hostname(),
		"runStrategy":           v.runStrategy(),
		"evictionStrategy":      v.evictionStrategy(),
		"liveMigratable":        v.condition(v.vmi, "LiveMigratable"),
		"storageLiveMigratable": v.condition(v.vmi, "StorageLiveMigratable"),
		"instancetype":          nilIfEmpty(v.vm.Str("spec", "instancetype", "name")),
		"preference":            nilIfEmpty(v.vm.Str("spec", "preference", "name")),
		"machineType":           v.machineType(),
		"firmware":              v.firmware(),
		"tpm":                   v.tpm(),
		"source":                v.source(),
		"created":               nilIfEmpty(v.vm.Str("metadata", "creationTimestamp")),
		"started":               nilIfEmpty(v.started()),
		"uptime":                v.uptime(),
		"labels":                nilIfEmpty(formatMap(v.vm.Map("metadata", "labels"), hiddenLabel)),
		"annotations":           nilIfEmpty(formatMap(v.vm.Map("metadata", "annotations"), nil)),
		"restartRequired":       v.restartRequired(),
		"uid":                   v.uid(),
	}
}

func cellOf(n int64, ok bool) Cell {
	if !ok {
		return nil
	}
	return n
}

// vcpus: what runs now, else what is configured. Never 0.
func (v vmView) vcpus() Cell {
	if n, ok := topologyProduct(v.vmi.Map("status", "currentCPUTopology")); ok {
		return n
	}
	return cellOf(v.configuredVCPUs())
}

// configuredVCPUs is the VM's setting after its instance type is applied: its
// own CPU topology, else the instance type's, else its CPU request rounded up;
// failing those, what its running instance was started with (an instance type
// that is not in the snapshot has already been applied there).
func (v vmView) configuredVCPUs() (int64, bool) {
	if n, ok := topologyProduct(v.tpl.Map("domain", "cpu")); ok {
		return n, true
	}
	if n, ok := v.it.Int("cpu", "guest"); ok && n > 0 {
		return n, true
	}
	if n, ok := parseCPUCores(v.tpl.Str("domain", "resources", "requests", "cpu")); ok {
		return n, true
	}
	if n, ok := topologyProduct(v.vmi.Map("spec", "domain", "cpu")); ok {
		return n, true
	}
	return parseCPUCores(v.vmi.Str("spec", "domain", "resources", "requests", "cpu"))
}

// memory: what the guest has now, else what is configured.
func (v vmView) memory() Cell {
	if n, ok := parseBytes(v.vmi.Str("status", "memory", "guestCurrent")); ok && n > 0 {
		return n
	}
	return cellOf(v.configuredMemory())
}

func (v vmView) configuredMemory() (int64, bool) {
	for _, q := range []string{
		v.tpl.Str("domain", "memory", "guest"),
		v.it.Str("memory", "guest"),
		v.tpl.Str("domain", "resources", "requests", "memory"),
		v.vmi.Str("spec", "domain", "memory", "guest"),
		v.vmi.Str("spec", "domain", "resources", "requests", "memory"),
	} {
		if n, ok := parseBytes(q); ok && n > 0 {
			return n, true
		}
	}
	return 0, false
}

// volumeBytes is the size of one disk volume: the claim as the running
// instance reports it, else the size the VM's data volume template asks for.
func (v vmView) volumeBytes(vol snapshot.Object) (int64, bool) {
	name := vol.Str("name")
	for _, st := range v.vmi.List("status", "volumeStatus") {
		if st.Str("name") == name {
			if n, ok := parseBytes(st.Str("persistentVolumeClaimInfo", "capacity", "storage")); ok && n > 0 {
				return n, true
			}
		}
	}
	if dv := vol.Str("dataVolume", "name"); dv != "" {
		for _, t := range v.vm.List("spec", "dataVolumeTemplates") {
			if t.Str("metadata", "name") != dv {
				continue
			}
			for _, q := range []string{t.Str("spec", "storage", "resources", "requests", "storage"), t.Str("spec", "pvc", "resources", "requests", "storage")} {
				if n, ok := parseBytes(q); ok && n > 0 {
					return n, true
				}
			}
		}
	}
	return 0, false
}

// volumeClass says what a volume of one source kind means for Provisioned storage.
type volumeClass int

const (
	// volumeUnsized is storage whose size VirtLens cannot read. It is the class of every kind not in
	// volumeClasses, so a kind added to KubeVirt later is never taken for a config disk.
	volumeUnsized volumeClass = iota
	// volumeSized is storage with a size VirtLens reads.
	volumeSized
	// volumeNotStorage is not provisioned storage: a config or metadata disk the guest reads. It adds nothing
	// and never makes the total not known.
	volumeNotStorage
)

// volumeClasses is the one place that classes the volume sources of a VM. The names are the fields of
// VolumeSource in kubevirt.io/api core/v1 (schema.go, main branch, read 21 November 2026), all sixteen:
// hostDisk, persistentVolumeClaim, cloudInitNoCloud, cloudInitConfigDrive, sysprep, containerDisk, ephemeral,
// emptyDisk, dataVolume, configMap, secret, downwardAPI, serviceAccount, downwardMetrics, memoryDump and
// containerPath. hostDisk, ephemeral, memoryDump, containerDisk and containerPath are not listed, so they are
// volumeUnsized, as is anything new. A hostDisk does carry a capacity, but only when KubeVirt creates the file;
// an existing one has none, so it is not read.
var volumeClasses = map[string]volumeClass{
	"dataVolume": volumeSized, "persistentVolumeClaim": volumeSized, "emptyDisk": volumeSized,
	"cloudInitNoCloud": volumeNotStorage, "cloudInitConfigDrive": volumeNotStorage, "configMap": volumeNotStorage,
	"secret": volumeNotStorage, "serviceAccount": volumeNotStorage, "downwardAPI": volumeNotStorage,
	"sysprep": volumeNotStorage, "downwardMetrics": volumeNotStorage,
}

// classOf is the class of a volume: that of its source, the worst of them (unsized, then sized) if it names
// more than one, and unsized for a volume that names none.
func classOf(vol snapshot.Object) volumeClass {
	found := false
	class := volumeNotStorage
	for k := range vol {
		if k == "name" {
			continue
		}
		found = true
		c := volumeClasses[k]
		if c == volumeUnsized || (c == volumeSized && class == volumeNotStorage) {
			class = c
		}
	}
	if !found {
		return volumeUnsized
	}
	return class
}

// storage sums the VM's data volume, claim and empty-disk volumes. If the size of any one of those is not
// known the total is not known: a partial sum would read as the whole. Config disks (cloud-init, config map,
// secret and the rest, see volumeClasses) are not storage and change nothing. Storage of another kind (a
// container disk, a host disk) has no size VirtLens can read: it is left out and unsized says so, so the sum
// is a lower bound; a VM with such storage and none that is sized is not known. 0 is for a VM that has no
// storage at all, and a VM whose spec cannot be read is not known. Only the VM's own volumes are read: a
// volume hot-plugged to the instance and not in the VM's spec is left out, because this total is a configured
// fact from the VM. A claim that two volumes name is summed twice, once for each volume.
func (v vmView) storage() (cell Cell, unsized bool) {
	if v.tpl == nil {
		return nil, false
	}
	var total int64
	sized := 0
	for _, vol := range v.tpl.List("volumes") {
		switch classOf(vol) {
		case volumeSized:
			var n int64
			var ok bool
			if vol.Has("emptyDisk") {
				n, ok = parseBytes(vol.Str("emptyDisk", "capacity"))
			} else {
				n, ok = v.volumeBytes(vol)
			}
			if !ok {
				return nil, false
			}
			total += n
			sized++
		case volumeUnsized:
			unsized = true
		}
	}
	if sized == 0 && unsized {
		return nil, true
	}
	return total, unsized
}

func (v vmView) diskList() []snapshot.Object {
	if l := v.tpl.List("domain", "devices", "disks"); len(l) > 0 {
		return l
	}
	return v.vmi.List("spec", "domain", "devices", "disks")
}

func (v vmView) disks() Cell {
	if n := len(v.diskList()); n > 0 {
		return int64(n)
	}
	return nil
}

func (v vmView) nicList() []snapshot.Object {
	if l := v.tpl.List("domain", "devices", "interfaces"); len(l) > 0 {
		return l
	}
	return v.vmi.List("spec", "domain", "devices", "interfaces")
}

// defaultPodNIC says whether a VM that lists no interface still gets the pod
// network's: KubeVirt attaches it unless autoattachPodInterface is false.
func (v vmView) defaultPodNIC() bool {
	return v.tpl != nil && boolAt(v.tpl.Map("domain", "devices"), "autoattachPodInterface") != boolFalse
}

func (v vmView) nics() Cell {
	if n := len(v.nicList()); n > 0 {
		return int64(n)
	}
	switch {
	case v.tpl == nil:
		return nil
	case v.defaultPodNIC():
		return int64(1)
	}
	return int64(0)
}

type triState int

const (
	boolUnset triState = iota
	boolTrue
	boolFalse
)

func boolAt(o snapshot.Object, key string) triState {
	switch b := o[key].(type) {
	case bool:
		if b {
			return boolTrue
		}
		return boolFalse
	}
	return boolUnset
}

func (v vmView) ips() Cell {
	var out []string
	add := func(a string) {
		if !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	for _, i := range v.vmi.List("status", "interfaces") {
		for _, a := range routableAddresses(i) {
			add(a)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return strings.Join(out, ", ")
}

func (v vmView) osConfigured() Cell {
	for _, s := range []string{
		v.vm.Str("spec", "template", "metadata", "annotations", "vm.kubevirt.io/os"),
		v.vm.Str("spec", "preference", "name"),
		v.vmi.Str("metadata", "annotations", "vm.kubevirt.io/os"),
	} {
		if s != "" {
			return s
		}
	}
	return nil
}

func (v vmView) hostname() Cell {
	if h := v.tpl.Str("hostname"); h != "" {
		return h
	}
	return nilIfEmpty(v.name)
}

func (v vmView) runStrategy() Cell {
	if s := v.vm.Str("spec", "runStrategy"); s != "" {
		return s
	}
	switch boolAt(v.vm.Map("spec"), "running") {
	case boolTrue:
		return "Always"
	case boolFalse:
		return "Halted"
	}
	return nil
}

func (v vmView) evictionStrategy() Cell {
	if s := v.tpl.Str("evictionStrategy"); s != "" {
		return s
	}
	if s := v.vmi.Str("spec", "evictionStrategy"); s != "" {
		return s + " (cluster default)"
	}
	return nil
}

// condition is Yes or No for a condition of the instance, nil when there is no
// instance or it does not carry the condition.
func (v vmView) condition(vmi snapshot.Object, typ string) Cell {
	for _, c := range vmi.List("status", "conditions") {
		if c.Str("type") == typ {
			switch c.Str("status") {
			case "True":
				return "Yes"
			case "False":
				return "No"
			}
		}
	}
	return nil
}

func (v vmView) machineType() Cell {
	for _, s := range []string{v.vmi.Str("status", "machine", "type"), v.tpl.Str("domain", "machine", "type")} {
		if s != "" {
			return s
		}
	}
	return nil
}

// decidedByAPreference is true when a preference may choose firmware and vTPM
// and no running instance shows the outcome. An instance type sets neither.
func (v vmView) decidedByAPreference() bool {
	return v.vmi == nil && v.vm.Has("spec", "preference")
}

func (v vmView) firmware() Cell {
	bl := v.tpl.Map("domain", "firmware", "bootloader")
	if bl == nil {
		bl = v.vmi.Map("spec", "domain", "firmware", "bootloader")
	}
	switch {
	case bl.Has("efi"):
		if boolAt(bl.Map("efi"), "secureBoot") == boolTrue {
			return "efi (secure boot)"
		}
		return "efi"
	case bl.Has("bios"):
		return "bios"
	case v.decidedByAPreference():
		return nil
	}
	return "bios"
}

func (v vmView) tpm() Cell {
	tpm := v.tpl.Map("domain", "devices", "tpm")
	if tpm == nil {
		tpm = v.vmi.Map("spec", "domain", "devices", "tpm")
	}
	switch {
	case tpm != nil && boolAt(tpm, "enabled") == boolFalse:
		return "No"
	case tpm != nil && boolAt(tpm, "persistent") == boolTrue:
		return "Yes (persistent)"
	case tpm != nil:
		return "Yes"
	case v.decidedByAPreference():
		return nil
	}
	return "No"
}

// source: an MTV migration (Forklift labels the VMs it creates with plan and vmID, and
// migration; see kubev2v/forklift pkg/controller/plan/context/labeler.go), a template, a clone of a disk or snapshot, or
// created directly, in that order of preference.
func (v vmView) source() Cell {
	labels := v.vm.Map("metadata", "labels")
	_, hasPlan := labels["plan"]
	_, hasVMID := labels["vmID"]
	mtv := hasPlan && hasVMID
	if mtv {
		return "MTV migration"
	}
	if t := v.vm.Str("metadata", "labels", "vm.kubevirt.io/template"); t != "" {
		return "Template: " + t
	}
	templates := v.vm.List("spec", "dataVolumeTemplates")
	for _, t := range templates {
		for _, kind := range []string{"pvc", "snapshot"} {
			if src := t.Map("spec", "source", kind); src != nil {
				ns := src.Str("namespace")
				if ns == "" {
					ns = v.ns
				}
				return "Cloned from " + ns + "/" + src.Str("name")
			}
		}
	}
	for _, t := range templates {
		if t.Str("spec", "sourceRef", "kind") == "DataSource" {
			return "Created: from " + t.Str("spec", "sourceRef", "name")
		}
	}
	if src := v.clonedRootSource(); src != "" {
		return "Cloned from " + src
	}
	return "Created"
}

// clonedRootSource is the claim ("<namespace>/<name>") the VM's root disk was
// cloned from, when the VM does not list the copy in its dataVolumeTemplates (a
// data volume made for it, or one it was given): the data volume's
// spec.source.pvc, else the CDI clone annotation on the root claim. "" when the
// root disk is not a clone or the data volumes and claims were not read.
func (v vmView) clonedRootSource() string {
	if v.l == nil {
		return ""
	}
	vol := v.rootVolume()
	if vol == nil {
		return ""
	}
	claim := vol.Str("persistentVolumeClaim", "claimName")
	if dvName := vol.Str("dataVolume", "name"); dvName != "" {
		if p := v.l.dataVolumes[v.ns+"/"+dvName].Map("spec", "source", "pvc"); p != nil && p.Str("name") != "" {
			return orDefault(p.Str("namespace"), v.ns) + "/" + p.Str("name")
		}
		claim = dvName
	}
	return v.l.claims[v.ns+"/"+claim].Str("metadata", "annotations", "k8s.io/CloneRequest")
}

// rootVolume is the volume of the disk that boots first: the disk with boot
// order 1, else the first disk, else the first volume.
func (v vmView) rootVolume() snapshot.Object {
	vols := v.tpl.List("volumes")
	if len(vols) == 0 {
		return nil
	}
	disks := v.tpl.Map("domain", "devices").List("disks")
	pick := ""
	for _, d := range disks {
		if n, ok := d.Int("bootOrder"); ok && n == 1 {
			pick = d.Str("name")
			break
		}
	}
	if pick == "" && len(disks) > 0 {
		pick = disks[0].Str("name")
	}
	for _, vol := range vols {
		if pick == "" || vol.Str("name") == pick {
			return vol
		}
	}
	return vols[0]
}

func (v vmView) started() string {
	var at string
	for _, p := range v.vmi.List("status", "phaseTransitionTimestamps") {
		if p.Str("phase") == "Running" {
			at = p.Str("phaseTransitionTimestamp")
		}
	}
	return at
}

func (v vmView) uptime() Cell {
	start, err := time.Parse(time.RFC3339, v.started())
	if err != nil || v.l.s.TakenAt.IsZero() || v.l.s.TakenAt.Before(start) {
		return nil
	}
	return int64(v.l.s.TakenAt.Sub(start).Seconds())
}

func (v vmView) restartRequired() Cell {
	if !v.vm.Has("status") {
		return nil
	}
	for _, c := range v.vm.List("status", "conditions") {
		if c.Str("type") == "RestartRequired" && c.Str("status") == "True" {
			return "Yes"
		}
	}
	return "No"
}

func (v vmView) uid() Cell {
	if u := v.tpl.Str("domain", "firmware", "uuid"); u != "" {
		return u
	}
	return nilIfEmpty(v.vm.Str("metadata", "uid"))
}

var hiddenLabelPrefixes = []string{"kubevirt.io/", "vm.kubevirt.io/", "kubemacpool.io/"}

// hiddenLabel is true for the labels the platform sets.
func hiddenLabel(k string) bool {
	return k == "app.kubernetes.io/managed-by" || slices.ContainsFunc(hiddenLabelPrefixes, func(p string) bool { return strings.HasPrefix(k, p) })
}

// formatMap writes "key=value, key=value" in key order, leaving out the keys
// skip names.
func formatMap(m snapshot.Object, skip func(string) bool) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		if skip == nil || !skip(k) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		val, _ := m[k].(string)
		parts[i] = k + "=" + val
	}
	return strings.Join(parts, ", ")
}
