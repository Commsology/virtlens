package demo

import "fmt"

func init() {
	edgeCases["snapshot-policies"] = edge{
		// Orphaned contents. retain and delete are the same size on the same driver,
		// and differ only in the policy, so deleting the object frees the one and not
		// the other. unknown-policy sets none. away's VolumeSnapshot is bound to
		// another content. no-size is a driver that reports none. bound and moved-to
		// have a VolumeSnapshot each and are not orphans.
		snapshotClasses: []string{
			`{"metadata":{"name":"rbd"},"driver":"rbd.csi","deletionPolicy":"Delete"}`,
			`{"metadata":{"name":"rbd-retain"},"driver":"rbd.csi","deletionPolicy":"Retain"}`,
		},
		volumeSnapshots: []string{
			`{"metadata":{"name":"alive","namespace":"team","creationTimestamp":"2026-11-18T01:00:00Z"},"spec":{"source":{"persistentVolumeClaimName":"data"},"volumeSnapshotClassName":"rbd"},
			  "status":{"boundVolumeSnapshotContentName":"bound","readyToUse":true,"restoreSize":"10Gi"}}`,
			`{"metadata":{"name":"moved","namespace":"team","creationTimestamp":"2026-11-18T01:00:00Z"},"spec":{"source":{"persistentVolumeClaimName":"data"},"volumeSnapshotClassName":"rbd-retain"},
			  "status":{"boundVolumeSnapshotContentName":"moved-to","readyToUse":true,"restoreSize":"10Gi"}}`,
		},
		snapshotContents: []string{
			edgeContent("retain", "Retain", "rbd.csi", "rbd-retain", "team", "gone-1", 100<<30),
			edgeContent("delete", "Delete", "rbd.csi", "rbd", "team", "gone-2", 100<<30),
			edgeContent("unknown-policy", "", "rbd.csi", "rbd", "dev", "gone-3", 50<<30),
			edgeContent("away", "Delete", "rbd.csi", "rbd", "team", "moved", 10<<30),
			edgeContent("no-size", "Retain", "vpc.csi", "", "dev", "gone-4", 0),
			edgeContent("bound", "Delete", "rbd.csi", "rbd", "team", "alive", 10<<30),
			edgeContent("moved-to", "Retain", "rbd.csi", "rbd-retain", "team", "moved", 10<<30),
		},
	}
	// Contents no VolumeSnapshot is bound to, and what each is: pre is pre-provisioned
	// and waits for its VolumeSnapshot, dying has a deletion time, orphan-delete and
	// orphan-retain are orphans, made is named by a VM snapshot content that is making
	// its volume snapshot, member is listed by a group snapshot content. live has a
	// VolumeSnapshot bound to it.
	edgeCases["snapshot-verdicts"] = edge{
		volumeSnapshots: []string{`{"metadata":{"name":"alive","namespace":"team","creationTimestamp":"2026-11-18T01:00:00Z"},"spec":{"source":{"persistentVolumeClaimName":"data"}},
		  "status":{"boundVolumeSnapshotContentName":"live","readyToUse":true,"restoreSize":"10Gi"}}`},
		vmSnapshotContents: []string{`{"metadata":{"name":"vmc","namespace":"team"},"spec":{"virtualMachineSnapshotName":"s","volumeBackups":[{"volumeName":"r","volumeSnapshotName":"vmsnap-vol"}]}}`},
		groupContents:      []string{`{"metadata":{"name":"g"},"status":{"volumeSnapshotHandlePairList":[{"volumeHandle":"v","snapshotHandle":"handle-member"}]}}`},
		snapshotContents: []string{
			edgeContent("live", "Delete", "rbd.csi", "rbd", "team", "alive", 10<<30),
			`{"metadata":{"name":"pre","creationTimestamp":"2026-11-10T01:00:00Z"},"spec":{"deletionPolicy":"Retain","driver":"rbd.csi","source":{"snapshotHandle":"handle-pre"},
			  "volumeSnapshotRef":{"kind":"VolumeSnapshot","name":"not-yet","namespace":"team"}},"status":{"snapshotHandle":"handle-pre","readyToUse":true,"restoreSize":40000000000}}`,
			`{"metadata":{"name":"dying","creationTimestamp":"2026-11-10T01:00:00Z","deletionTimestamp":"2026-11-18T00:00:00Z"},"spec":{"deletionPolicy":"Delete","driver":"rbd.csi",
			  "volumeSnapshotRef":{"kind":"VolumeSnapshot","name":"gone-a","namespace":"team"}},"status":{"snapshotHandle":"handle-dying","readyToUse":true,"restoreSize":10737418240}}`,
			edgeContent("orphan-delete", "Delete", "rbd.csi", "rbd", "team", "gone-b", 20<<30),
			edgeContent("orphan-retain", "Retain", "rbd.csi", "rbd", "team", "gone-c", 30<<30),
			edgeContent("made", "Delete", "rbd.csi", "rbd", "team", "vmsnap-vol", 5<<30),
			edgeContent("member", "Retain", "rbd.csi", "rbd", "team", "gone-d", 5<<30),
		},
	}
	// A VM snapshot of db-01 made two volume snapshots: one has the VM snapshot's
	// content as its owner, the other is known only from the content's volume
	// backups. by-hand was taken of a claim only db-01 uses. broken failed.
	edgeCases["vm-managed-snapshot"] = edge{
		vms: []string{`{"metadata":{"name":"db-01","namespace":"team"},"spec":{"runStrategy":"Always","template":{"spec":{"volumes":[
		  {"name":"rootdisk","persistentVolumeClaim":{"claimName":"db-root"}},{"name":"data","dataVolume":{"name":"db-data"}}]}}},"status":{"printableStatus":"Running"}}`},
		snapshotClasses: []string{`{"metadata":{"name":"rbd"},"driver":"rbd.csi","deletionPolicy":"Delete"}`},
		vmSnapshots: []string{
			`{"metadata":{"name":"nightly","namespace":"team","creationTimestamp":"2026-11-18T01:00:00Z"},
			  "spec":{"source":{"apiGroup":"kubevirt.io","kind":"VirtualMachine","name":"db-01"},"deletionPolicy":"retain"},
			  "status":{"phase":"Succeeded","readyToUse":true,"indications":["Online","NoGuestAgent"],"virtualMachineSnapshotContentName":"vmsnapshot-content-1"}}`,
			`{"metadata":{"name":"broken","namespace":"team","creationTimestamp":"2026-11-18T02:00:00Z"},
			  "spec":{"source":{"apiGroup":"kubevirt.io","kind":"VirtualMachine","name":"db-01"}},
			  "status":{"phase":"Failed","readyToUse":false,"error":{"time":"2026-11-18T02:01:00Z","message":"failed to take snapshot: volume snapshot class not found"}}}`,
		},
		vmSnapshotContents: []string{`{"metadata":{"name":"vmsnapshot-content-1","namespace":"team"},"spec":{"virtualMachineSnapshotName":"nightly",
		  "volumeBackups":[{"volumeName":"rootdisk","persistentVolumeClaim":{"metadata":{"name":"db-root"}},"volumeSnapshotName":"vmsnapshot-1-volume-rootdisk"},
		                   {"volumeName":"data","persistentVolumeClaim":{"metadata":{"name":"db-data"}},"volumeSnapshotName":"vmsnapshot-1-volume-data"}]}}`},
		volumeSnapshots: []string{
			`{"metadata":{"name":"vmsnapshot-1-volume-rootdisk","namespace":"team","creationTimestamp":"2026-11-18T01:00:05Z",
			   "ownerReferences":[{"kind":"VirtualMachineSnapshotContent","name":"vmsnapshot-content-1"}]},
			  "spec":{"source":{"persistentVolumeClaimName":"db-root"},"volumeSnapshotClassName":"rbd"},
			  "status":{"boundVolumeSnapshotContentName":"snapcontent-r","readyToUse":true,"restoreSize":"50Gi"}}`,
			`{"metadata":{"name":"vmsnapshot-1-volume-data","namespace":"team","creationTimestamp":"2026-11-18T01:00:05Z"},
			  "spec":{"source":{"persistentVolumeClaimName":"db-data"},"volumeSnapshotClassName":"rbd"},
			  "status":{"boundVolumeSnapshotContentName":"snapcontent-d","readyToUse":true,"restoreSize":"30Gi"}}`,
			`{"metadata":{"name":"by-hand","namespace":"team","creationTimestamp":"2026-11-18T03:00:00Z"},
			  "spec":{"source":{"persistentVolumeClaimName":"db-data"},"volumeSnapshotClassName":"rbd"},
			  "status":{"readyToUse":true,"restoreSize":"30Gi"}}`,
		},
		snapshotContents: []string{
			edgeContent("snapcontent-r", "Delete", "rbd.csi", "rbd", "team", "vmsnapshot-1-volume-rootdisk", 50<<30),
			edgeContent("snapcontent-d", "Delete", "rbd.csi", "rbd", "team", "vmsnapshot-1-volume-data", 30<<30),
		},
	}
}

// edgeContent is a VolumeSnapshotContent for the volume snapshot ns/snap. An empty
// policy leaves the field out and a size of 0 leaves the restore size out.
func edgeContent(name, policy, driver, class, ns, snap string, size int64) string {
	spec := fmt.Sprintf(`"driver":%q,"volumeSnapshotRef":{"kind":"VolumeSnapshot","name":%q,"namespace":%q}`, driver, snap, ns)
	if policy != "" {
		spec += fmt.Sprintf(`,"deletionPolicy":%q`, policy)
	}
	if class != "" {
		spec += fmt.Sprintf(`,"volumeSnapshotClassName":%q`, class)
	}
	status := fmt.Sprintf(`"snapshotHandle":"handle-%s","readyToUse":true`, name)
	if size > 0 {
		status += fmt.Sprintf(`,"restoreSize":%d`, size)
	}
	return fmt.Sprintf(`{"metadata":{"name":%q,"creationTimestamp":"2026-11-10T01:00:00Z"},"spec":{%s},"status":{%s}}`, name, spec, status)
}
