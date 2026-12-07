package snapshot

// Kind ids the snapshots tables read.
const (
	ResVolumeSnapshots        = "volumesnapshots.snapshot.storage.k8s.io"
	ResVolumeSnapshotContents = "volumesnapshotcontents.snapshot.storage.k8s.io"
	ResVolumeSnapshotClasses  = "volumesnapshotclasses.snapshot.storage.k8s.io"
)

// Like every registered kind, these are part of the full-read check. A content
// and a class have no namespace, and a content holds the storage's handle for a
// snapshot, so a user who may not list them reads a snapshot of their own, in
// which the columns that need them show "not known".
//
// The VM snapshot kinds are read by the storage tables and the snapshots table, so
// each is registered once, in kinds_storage.go (ResVMSnapshots and
// ResVMSnapshotContents are declared there), with the projections below, which keep
// what both read: the claims a snapshot names (so a claim a snapshot copies is not
// called an orphan) and the state, source and error the snapshots table shows.
func init() {
	Register(Kind{Group: "snapshot.storage.k8s.io", Version: "v1", Resource: "volumesnapshots", Namespaced: true, Project: projectVolumeSnapshot})
	Register(Kind{Group: "snapshot.storage.k8s.io", Version: "v1", Resource: "volumesnapshotcontents", Project: projectVolumeSnapshotContent})
	Register(Kind{Group: "snapshot.storage.k8s.io", Version: "v1", Resource: "volumesnapshotclasses", Project: projectVolumeSnapshotClass})
}

// keep copies the value at path from src into dst, making the maps between. A
// path that is absent is not copied, so absent stays absent and false stays false.
func keep(dst map[string]any, src Object, path ...string) {
	v, ok := src.get(path)
	if !ok {
		return
	}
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

func keepMeta(out map[string]any, o Object, keys ...string) {
	for _, k := range keys {
		keep(out, o, "metadata", k)
	}
}

func keepError(out map[string]any, o Object, path ...string) {
	for _, k := range []string{"time", "message"} {
		keep(out, o, append(append([]string{}, path...), "error", k)...)
	}
}

func projectVolumeSnapshot(o Object) Object {
	out := map[string]any{}
	keepMeta(out, o, "name", "namespace", "creationTimestamp", "deletionTimestamp")
	var owners []any
	for _, r := range o.List("metadata", "ownerReferences") {
		owners = append(owners, map[string]any{"kind": r.Str("kind"), "name": r.Str("name")})
	}
	if owners != nil {
		keep(out, Object{"metadata": map[string]any{"ownerReferences": owners}}, "metadata", "ownerReferences")
	}
	for _, k := range []string{"persistentVolumeClaimName", "volumeSnapshotContentName"} {
		keep(out, o, "spec", "source", k)
	}
	keep(out, o, "spec", "volumeSnapshotClassName")
	for _, k := range []string{"boundVolumeSnapshotContentName", "readyToUse", "restoreSize", "creationTime"} {
		keep(out, o, "status", k)
	}
	keepError(out, o, "status")
	return Object(out)
}

func projectVolumeSnapshotContent(o Object) Object {
	out := map[string]any{}
	keepMeta(out, o, "name", "creationTimestamp", "deletionTimestamp")
	for _, k := range []string{"deletionPolicy", "driver", "volumeSnapshotClassName"} {
		keep(out, o, "spec", k)
	}
	keep(out, o, "spec", "source", "snapshotHandle")
	keep(out, o, "spec", "volumeSnapshotRef", "name")
	keep(out, o, "spec", "volumeSnapshotRef", "namespace")
	for _, k := range []string{"snapshotHandle", "restoreSize", "readyToUse", "creationTime"} {
		keep(out, o, "status", k)
	}
	keepError(out, o, "status")
	return Object(out)
}

// projectVolumeSnapshotClass drops the parameters: they name the secret the
// driver reads and the storage's own settings, and no table reads them.
func projectVolumeSnapshotClass(o Object) Object {
	out := map[string]any{}
	keepMeta(out, o, "name")
	keep(out, o, "driver")
	keep(out, o, "deletionPolicy")
	return Object(out)
}

func projectVMSnapshotState(o Object) Object {
	out := map[string]any{}
	keepMeta(out, o, "name", "namespace", "creationTimestamp", "deletionTimestamp")
	for _, k := range []string{"apiGroup", "kind", "name"} {
		keep(out, o, "spec", "source", k)
	}
	keep(out, o, "spec", "deletionPolicy")
	for _, k := range []string{"phase", "readyToUse", "creationTime", "indications", "virtualMachineSnapshotContentName"} {
		keep(out, o, "status", k)
	}
	keepError(out, o, "status")
	return Object(out)
}

func projectVMSnapshotContentState(o Object) Object {
	out := map[string]any{}
	keepMeta(out, o, "name", "namespace")
	keep(out, o, "spec", "virtualMachineSnapshotName")
	keep(out, o, "spec", "source", "virtualMachine", "metadata", "name")
	var backups []any
	for _, b := range o.List("spec", "volumeBackups") {
		kept := map[string]any{}
		for _, k := range []string{"volumeName", "volumeSnapshotName"} {
			keep(kept, b, k)
		}
		keep(kept, b, "persistentVolumeClaim", "metadata", "name")
		backups = append(backups, kept)
	}
	if backups != nil {
		spec, _ := out["spec"].(map[string]any)
		if spec == nil {
			spec = map[string]any{}
			out["spec"] = spec
		}
		spec["volumeBackups"] = backups
	}
	keep(out, o, "status", "readyToUse")
	var statuses []any
	for _, s := range o.List("status", "volumeSnapshotStatus") {
		kept := map[string]any{}
		for _, k := range []string{"volumeSnapshotName", "readyToUse"} {
			keep(kept, s, k)
		}
		statuses = append(statuses, kept)
	}
	if statuses != nil {
		status, _ := out["status"].(map[string]any)
		if status == nil {
			status = map[string]any{}
			out["status"] = status
		}
		status["volumeSnapshotStatus"] = statuses
	}
	return Object(out)
}
