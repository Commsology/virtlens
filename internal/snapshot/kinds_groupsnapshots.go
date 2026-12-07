package snapshot

// Kind ids of the group snapshot kinds the orphaned contents table reads. A
// VolumeSnapshotContent that belongs to a group snapshot has no VolumeSnapshot of
// its own to be bound to, so it is not an orphan.
const (
	ResVolumeGroupSnapshots          = "volumegroupsnapshots.groupsnapshot.storage.k8s.io"
	ResVolumeGroupSnapshotContents   = "volumegroupsnapshotcontents.groupsnapshot.storage.k8s.io"
	ResOCPVolumeGroupSnapshots       = "volumegroupsnapshots.groupsnapshot.storage.openshift.io"
	ResOCPVolumeGroupSnapshotContent = "volumegroupsnapshotcontents.groupsnapshot.storage.openshift.io"
)

// Both API groups are read, each at v1beta1: the lab serves the openshift group
// there (research/2026-11-19-lab-cluster-facts.md), and v1beta1 is the upstream
// version with the handle list the projection reads. A cluster that serves
// neither has no group snapshots, and the kinds are then listed as missing, which
// is not a refusal.
func init() {
	for _, group := range []string{"groupsnapshot.storage.k8s.io", "groupsnapshot.storage.openshift.io"} {
		Register(Kind{Group: group, Version: "v1beta1", Resource: "volumegroupsnapshots", Namespaced: true, Project: projectVolumeGroupSnapshot})
		Register(Kind{Group: group, Version: "v1beta1", Resource: "volumegroupsnapshotcontents", Project: projectVolumeGroupSnapshotContent})
	}
}

func projectVolumeGroupSnapshot(o Object) Object {
	out := map[string]any{}
	keepMeta(out, o, "name", "namespace", "deletionTimestamp")
	keep(out, o, "status", "boundVolumeGroupSnapshotContentName")
	return Object(out)
}

// projectVolumeGroupSnapshotContent keeps the snapshot handle of every member,
// however the version writes them: the v1beta1 pair list, the v1beta2 info list, and
// the handles a pre-provisioned group names in its source.
func projectVolumeGroupSnapshotContent(o Object) Object {
	out := map[string]any{}
	keepMeta(out, o, "name", "deletionTimestamp")
	for _, list := range []string{"volumeSnapshotHandlePairList", "volumeSnapshotInfoList"} {
		var kept []any
		for _, m := range o.List("status", list) {
			if h := m.Str("snapshotHandle"); h != "" {
				kept = append(kept, map[string]any{"snapshotHandle": h})
			}
		}
		if kept != nil {
			setPath(out, kept, "status", list)
		}
	}
	keep(out, o, "spec", "source", "groupSnapshotHandles", "volumeSnapshotHandles")
	return Object(out)
}
