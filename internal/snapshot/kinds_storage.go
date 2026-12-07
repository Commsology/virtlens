package snapshot

// Kind ids the storage tables read.
const (
	ResPVCs            = "persistentvolumeclaims"
	ResPVs             = "persistentvolumes"
	ResStorageClasses  = "storageclasses.storage.k8s.io"
	ResStorageProfiles = "storageprofiles.cdi.kubevirt.io"
	ResDataVolumes     = "datavolumes.cdi.kubevirt.io"
	ResDataSources     = "datasources.cdi.kubevirt.io"
	ResDataImportCrons = "dataimportcrons.cdi.kubevirt.io"
	// KubeVirt snapshot, restore and export objects.
	ResVMSnapshots        = "virtualmachinesnapshots.snapshot.kubevirt.io"
	ResVMSnapshotContents = "virtualmachinesnapshotcontents.snapshot.kubevirt.io"
	ResVMRestores         = "virtualmachinerestores.snapshot.kubevirt.io"
	ResVMExports          = "virtualmachineexports.export.kubevirt.io"
	// ResMTVPlans and ResMTVMigrations are Forklift's (MTV) Plan and Migration. A
	// claim a plan labelled is never called an orphan while its plan is not shown
	// finished or gone.
	ResMTVPlans      = "plans.forklift.konveyor.io"
	ResMTVMigrations = "migrations.forklift.konveyor.io"
)

// Every kind is reduced to what the tables read, so no volume handle, secret
// name or import address is stored or captured. No kind sets FullRead: every
// registered kind is part of the full-read check, so a user who may not list one
// does not share a snapshot another user read it into.
func init() {
	Register(Kind{Version: "v1", Resource: "persistentvolumeclaims", Namespaced: true, Project: projectStoragePVC})
	Register(Kind{Version: "v1", Resource: "persistentvolumes", Project: projectPV})
	Register(Kind{Group: "storage.k8s.io", Version: "v1", Resource: "storageclasses", Project: projectStorageClass})
	Register(Kind{Group: "cdi.kubevirt.io", Version: "v1beta1", Resource: "storageprofiles", Project: projectStorageProfile})
	Register(Kind{Group: "cdi.kubevirt.io", Version: "v1beta1", Resource: "datavolumes", Namespaced: true, Project: projectStorageDataVolume})
	Register(Kind{Group: "cdi.kubevirt.io", Version: "v1beta1", Resource: "datasources", Namespaced: true, Project: projectDataSource})
	Register(Kind{Group: "cdi.kubevirt.io", Version: "v1beta1", Resource: "dataimportcrons", Namespaced: true, Project: projectDataImportCron})
	// KubeVirt snapshots, restores and exports name the claims they copy, restore
	// into or serve; a claim any of them names is in use (staging/src/kubevirt.io/api/
	// snapshot/v1beta1/types.go: VolumeBackup, VolumeRestore; the export source).
	Register(Kind{Group: "snapshot.kubevirt.io", Version: "v1beta1", Resource: "virtualmachinesnapshots", Namespaced: true, Project: projectVMSnapshotState})
	Register(Kind{Group: "snapshot.kubevirt.io", Version: "v1beta1", Resource: "virtualmachinesnapshotcontents", Namespaced: true, Project: projectVMSnapshotContentState})
	Register(Kind{Group: "snapshot.kubevirt.io", Version: "v1beta1", Resource: "virtualmachinerestores", Namespaced: true, Project: projectVMRestore})
	Register(Kind{Group: "export.kubevirt.io", Version: "v1beta1", Resource: "virtualmachineexports", Namespaced: true, Project: projectVMExport})
	Register(Kind{Group: "forklift.konveyor.io", Version: "v1beta1", Resource: "plans", Namespaced: true, Project: projectPlan})
	Register(Kind{Group: "forklift.konveyor.io", Version: "v1beta1", Resource: "migrations", Namespaced: true, Project: projectPlanMigration})
}

// setPath puts v at path in dst, making the maps between.
func setPath(dst map[string]any, v any, path ...string) {
	cur := dst
	for _, p := range path[:len(path)-1] {
		next, _ := cur[p].(map[string]any)
		if next == nil {
			next = map[string]any{}
			cur[p] = next
		}
		cur = next
	}
	cur[path[len(path)-1]] = v
}

// copyPath copies the value at path in src to the same path in dst. An absent
// value is not copied, so absent stays absent.
func copyPath(dst map[string]any, src Object, path ...string) {
	if v, ok := src.get(path); ok {
		setPath(dst, v, path...)
	}
}

// copyKeys copies only the named keys of the map at path.
func copyKeys(dst map[string]any, src Object, path []string, keys ...string) {
	m := src.Map(path...)
	for _, k := range keys {
		if v, ok := m[k]; ok {
			setPath(dst, v, append(append([]string(nil), path...), k)...)
		}
	}
}

// copyPrefixed copies the keys of the map at path that start with prefix.
func copyPrefixed(dst map[string]any, src Object, path []string, prefix string) {
	for k, v := range src.Map(path...) {
		if len(k) >= len(prefix) && k[:len(prefix)] == prefix {
			setPath(dst, v, append(append([]string(nil), path...), k)...)
		}
	}
}

// copyList copies each element of the list at path reduced to the named fields.
func copyList(dst map[string]any, src Object, path []string, fields ...string) {
	var out []any
	for _, e := range src.List(path...) {
		kept := map[string]any{}
		for _, f := range fields {
			if v, ok := e[f]; ok {
				kept[f] = v
			}
		}
		out = append(out, kept)
	}
	if out != nil {
		setPath(dst, out, path...)
	}
}

func copyConditions(dst map[string]any, src Object, fields ...string) {
	copyList(dst, src, []string{"status", "conditions"}, fields...)
}

// copyOwners keeps who owns the object, not the owner's UID.
func copyOwners(dst map[string]any, src Object) {
	copyList(dst, src, []string{"metadata", "ownerReferences"}, "apiVersion", "kind", "name", "controller")
}

// The labels and annotations the storage tables read. Any other label or
// annotation (free text, addresses, node names) is not stored.
var (
	claimLabels = []string{"plan", "migration", "vmID", "plan-name", "plan-namespace", "persistent-state-for", "kubevirt.io/vmStateOwner", "cdi.kubevirt.io/dataImportCron"}
	// A claim CDI made carries these; their presence says it was made for a disk.
	claimAnnotations = []string{
		"cdi.kubevirt.io/storage.contentType", "cdi.kubevirt.io/storage.usePopulator", "cdi.kubevirt.io/storage.populator.kind",
		"cdi.kubevirt.io/storage.deleteAfterCompletion", "cdi.kubevirt.io/storage.pod.restarts", "cdi.kubevirt.io/storage.condition.bound",
		"cdi.kubevirt.io/storage.condition.running", "cdi.kubevirt.io/storage.pod.phase",
		// CDI sets this on the target of a clone to "<namespace>/<name>" of the source claim.
		"k8s.io/CloneRequest",
	}
)

func projectStoragePVC(o Object) Object {
	out := map[string]any{}
	for _, k := range []string{"name", "namespace", "creationTimestamp"} {
		copyPath(out, o, "metadata", k)
	}
	copyKeys(out, o, []string{"metadata", "labels"}, claimLabels...)
	copyKeys(out, o, []string{"metadata", "annotations"}, claimAnnotations...)
	// A claim a VM restore made carries restore.kubevirt.io/ marks (pkg/storage/snapshot/restore.go).
	copyPrefixed(out, o, []string{"metadata", "labels"}, "restore.kubevirt.io/")
	copyPrefixed(out, o, []string{"metadata", "annotations"}, "restore.kubevirt.io/")
	copyOwners(out, o)
	for _, k := range []string{"accessModes", "storageClassName", "volumeMode", "volumeName"} {
		copyPath(out, o, "spec", k)
	}
	copyPath(out, o, "spec", "resources", "requests", "storage")
	// A populator (CDI's or Forklift's) is named by the data source of a claim it is filling.
	for _, k := range []string{"apiGroup", "kind", "name"} {
		copyPath(out, o, "spec", "dataSourceRef", k)
	}
	copyPath(out, o, "status", "phase")
	copyPath(out, o, "status", "capacity", "storage")
	copyPath(out, o, "status", "accessModes")
	return Object(out)
}

func projectPV(o Object) Object {
	out := map[string]any{}
	for _, k := range []string{"name", "creationTimestamp"} {
		copyPath(out, o, "metadata", k)
	}
	for _, k := range []string{"storageClassName", "accessModes", "volumeMode", "persistentVolumeReclaimPolicy"} {
		copyPath(out, o, "spec", k)
	}
	copyPath(out, o, "spec", "capacity", "storage")
	copyPath(out, o, "spec", "claimRef", "namespace")
	copyPath(out, o, "spec", "claimRef", "name")
	copyPath(out, o, "spec", "csi", "driver")
	copyPath(out, o, "status", "phase")
	return Object(out)
}

// poolParameters are the StorageClass parameters that say which Ceph pool or
// file system a class draws on. No other parameter is stored: the rest hold
// secret names, resource groups, tags and encryption keys.
var poolParameters = []string{"clusterID", "pool", "fsName", "dataPool"}

func projectStorageClass(o Object) Object {
	out := map[string]any{}
	for _, k := range []string{"name", "creationTimestamp"} {
		copyPath(out, o, "metadata", k)
	}
	copyKeys(out, o, []string{"metadata", "annotations"}, "storageclass.kubernetes.io/is-default-class", "storageclass.beta.kubernetes.io/is-default-class", "storageclass.kubevirt.io/is-default-virt-class")
	for _, k := range []string{"provisioner", "reclaimPolicy", "volumeBindingMode", "allowVolumeExpansion"} {
		copyPath(out, o, k)
	}
	copyKeys(out, o, []string{"parameters"}, poolParameters...)
	return Object(out)
}

func projectStorageProfile(o Object) Object {
	out := map[string]any{}
	copyPath(out, o, "metadata", "name")
	for _, k := range []string{"cloneStrategy", "claimPropertySets"} {
		copyPath(out, o, "spec", k)
	}
	for _, k := range []string{"provisioner", "storageClass", "cloneStrategy", "claimPropertySets", "dataImportCronSourceFormat"} {
		copyPath(out, o, "status", k)
	}
	return Object(out)
}

// projectSource keeps which source a data volume or data source has, and the
// claim or snapshot a pvc or snapshot source names. An address, a secret name or
// a certificate map name is not kept.
func projectSource(dst map[string]any, o Object, path ...string) {
	src := o.Map(path...)
	if src == nil {
		return
	}
	kept := map[string]any{}
	for k := range src {
		entry := map[string]any{}
		if k == "pvc" || k == "snapshot" {
			for _, f := range []string{"namespace", "name"} {
				if v, ok := src.Map(k)[f]; ok {
					entry[f] = v
				}
			}
		}
		kept[k] = entry
	}
	setPath(dst, kept, path...)
}

func projectStorageDataVolume(o Object) Object {
	out := map[string]any{}
	for _, k := range []string{"name", "namespace", "creationTimestamp"} {
		copyPath(out, o, "metadata", k)
	}
	copyOwners(out, o)
	projectSource(out, o, "spec", "source")
	for _, k := range []string{"kind", "name", "namespace"} {
		copyPath(out, o, "spec", "sourceRef", k)
	}
	for _, sec := range []string{"storage", "pvc"} {
		for _, k := range []string{"storageClassName", "volumeMode", "accessModes"} {
			copyPath(out, o, "spec", sec, k)
		}
		copyPath(out, o, "spec", sec, "resources", "requests", "storage")
	}
	for _, k := range []string{"phase", "progress", "restartCount", "claimName"} {
		copyPath(out, o, "status", k)
	}
	copyConditions(out, o, "type", "status", "reason", "message")
	return Object(out)
}

func projectDataSource(o Object) Object {
	out := map[string]any{}
	for _, k := range []string{"name", "namespace", "creationTimestamp"} {
		copyPath(out, o, "metadata", k)
	}
	copyKeys(out, o, []string{"metadata", "labels"}, "cdi.kubevirt.io/dataImportCron")
	projectSource(out, o, "spec", "source")
	projectSource(out, o, "status", "source")
	copyConditions(out, o, "type", "status", "reason")
	return Object(out)
}

func projectDataImportCron(o Object) Object {
	out := map[string]any{}
	for _, k := range []string{"name", "namespace"} {
		copyPath(out, o, "metadata", k)
	}
	for _, k := range []string{"schedule", "importsToKeep", "managedDataSource", "garbageCollect"} {
		copyPath(out, o, "spec", k)
	}
	for _, k := range []string{"url", "pullMethod", "imageStream"} {
		copyPath(out, o, "spec", "template", "spec", "source", "registry", k)
	}
	for _, k := range []string{"lastImportTimestamp", "lastExecutionTimestamp"} {
		copyPath(out, o, "status", k)
	}
	copyPath(out, o, "status", "lastImportedPVC", "namespace")
	copyPath(out, o, "status", "lastImportedPVC", "name")
	copyConditions(out, o, "type", "status", "reason")
	return Object(out)
}

func objectMeta(o Object) map[string]any {
	out := map[string]any{}
	for _, k := range []string{"name", "namespace"} {
		if v, ok := o.get([]string{"metadata", k}); ok {
			out[k] = v
		}
	}
	return out
}

// projectVMRestore keeps the claims and data volumes a restore made
// (status.restores[]), and what the activity of its VM reads: when the restore
// was made, the VM it restored and the snapshot it restored from, whether it is
// complete and when, and the type, status and reason of its conditions (their
// message is free text).
func projectVMRestore(o Object) Object {
	out := map[string]any{"metadata": objectMeta(o)}
	keepMeta(out, o, "creationTimestamp")
	keep(out, o, "spec", "virtualMachineSnapshotName")
	for _, k := range []string{"apiGroup", "kind", "name"} {
		keep(out, o, "spec", "target", k)
	}
	for _, k := range []string{"complete", "restoreTime"} {
		keep(out, o, "status", k)
	}
	copyList(out, o, []string{"status", "restores"}, "volumeName", "persistentVolumeClaim", "dataVolumeName")
	if c := conditionList(o.List("status", "conditions"), "type", "status", "reason", "lastTransitionTime"); c != nil {
		setPath(out, c, "status", "conditions")
	}
	return Object(out)
}

func projectVMExport(o Object) Object {
	out := map[string]any{"metadata": objectMeta(o)}
	for _, k := range []string{"apiGroup", "kind", "name"} {
		copyPath(out, o, "spec", "source", k)
	}
	return Object(out)
}
