package demo

import "fmt"

// Two edge cases for the storage tables. Their objects are in the shape the
// collector stores (each kind reduced to what the tables read).
func init() {
	edgeCases["storage-shared-pool"] = sharedPoolCase()
	edgeCases["mtv-orphan"] = mtvOrphanCase()
}

func storageClassObj(name, provisioner, annotations, params string) string {
	return fmt.Sprintf(`{"metadata":{"name":%q%s},"provisioner":%q,"reclaimPolicy":"Delete","volumeBindingMode":"Immediate","allowVolumeExpansion":true,"parameters":{%s}}`,
		name, annotations, provisioner, params)
}

func boundPVC(ns, name, class, size, extraMeta string) string {
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":%q,"creationTimestamp":"2026-10-01T08:00:00Z"%s},"spec":{"storageClassName":%q,"volumeMode":"Block","accessModes":["ReadWriteMany"],"resources":{"requests":{"storage":%q}},"volumeName":"pv-%s"},"status":{"phase":"Bound","capacity":{"storage":%q}}}`,
		name, ns, extraMeta, class, size, name, size)
}

func profileObj(class string) string {
	return fmt.Sprintf(`{"metadata":{"name":%q},"status":{"cloneStrategy":"csi-clone","claimPropertySets":[{"accessModes":["ReadWriteMany"],"volumeMode":"Block"}]}}`, class)
}

// Hand calculation: the two RBD classes share one pool, so a pool that is 60 %
// full is 60 % full for each class, and the classes' percentages add to 120 %.
// virt: 100 GiB + 200 GiB over 2 claims; plain: 20 GiB + 30 GiB over 2 claims.
func sharedPoolCase() edge {
	const virt, plain, fs, block = "ocs-storagecluster-ceph-rbd-virtualization", "ocs-storagecluster-ceph-rbd", "ocs-storagecluster-cephfs", "ibmc-vpc-block-10iops-tier"
	const pool = `"clusterID":"openshift-storage","pool":"ocs-storagecluster-cephblockpool"`
	return edge{kinds: map[string][]string{
		"storage.k8s.io/v1/storageclasses": {
			storageClassObj(virt, "openshift-storage.rbd.csi.ceph.com", `,"annotations":{"storageclass.kubevirt.io/is-default-virt-class":"true"}`, pool),
			storageClassObj(plain, "openshift-storage.rbd.csi.ceph.com", `,"annotations":{"storageclass.kubernetes.io/is-default-class":"true"}`, pool),
			storageClassObj(fs, "openshift-storage.cephfs.csi.ceph.com", "", `"clusterID":"openshift-storage","fsName":"ocs-storagecluster-cephfilesystem"`),
			storageClassObj(block, "vpc.block.csi.ibm.io", "", ""),
		},
		"cdi.kubevirt.io/v1beta1/storageprofiles": {profileObj(virt), profileObj(plain), profileObj(fs), profileObj(block)},
		"/v1/persistentvolumeclaims": {
			boundPVC("pools", "disk-a", virt, "100Gi", ""), boundPVC("pools", "disk-b", virt, "200Gi", ""),
			boundPVC("pools", "data-a", plain, "20Gi", ""), boundPVC("pools", "data-b", plain, "30Gi", ""),
			boundPVC("pools", "share", fs, "10Gi", ""), boundPVC("pools", "blk", block, "50Gi", ""),
		},
	}}
}

// The plan and migration UIDs the claims' labels carry.
const (
	planRun, planDone, planFail, planGone = "11111111-0000-4000-8000-000000000001", "11111111-0000-4000-8000-000000000002", "11111111-0000-4000-8000-000000000003", "11111111-0000-4000-8000-0000000000ff"
	migRun, migDone                       = "22222222-0000-4000-8000-000000000001", "22222222-0000-4000-8000-000000000002"
)

func mtvLabels(plan, migration, vm, planName string) string {
	return fmt.Sprintf(`,"labels":{"plan":%q,"migration":%q,"vmID":%q,"plan-name":%q,"plan-namespace":"openshift-mtv"},"annotations":{"cdi.kubevirt.io/storage.contentType":"kubevirt"}`, plan, migration, vm, planName)
}

func planObj(name, uid, conds string) string {
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":"openshift-mtv","uid":%q},"spec":{"archived":false},"status":{"conditions":[%s]}}`, name, uid, conds)
}

func migrationObj(name, uid, planName, planUID, conds string) string {
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":"openshift-mtv","uid":%q},"spec":{"plan":{"name":%q,"namespace":"openshift-mtv","uid":%q}},"status":{"conditions":[%s]}}`, name, uid, planName, planUID, conds)
}

// Hand reading: claims in namespace migrated. inflight-disk-0 belongs to a plan
// that is Executing with a migration Running (its data volume was deleted when the
// copy finished, and no VM exists yet): Review. failed-disk-0's plan Failed and
// can be resumed: Review. done-disk-0's plan and migration Succeeded and no VM
// uses the claim: Yes. gone-disk-0's plan was deleted: Yes. scratch-leftover was
// made by CDI and nothing uses it: Yes. app-data has no sign of origin and no pod
// mounts it: Review (a workload scaled to zero may mount it). in-use-disk is used by VM vm-ok: No.
func mtvOrphanCase() edge {
	const class = "ocs-storagecluster-ceph-rbd-virtualization"
	cond := func(t string) string { return fmt.Sprintf(`{"type":%q,"status":"True"}`, t) }
	return edge{
		vms: []string{`{"metadata":{"name":"vm-ok","namespace":"migrated"},"spec":{"runStrategy":"Always","template":{"spec":{"volumes":[{"name":"root","persistentVolumeClaim":{"claimName":"in-use-disk"}}]}}},"status":{"printableStatus":"Running"}}`},
		kinds: map[string][]string{
			"storage.k8s.io/v1/storageclasses": {storageClassObj(class, "openshift-storage.rbd.csi.ceph.com", "", `"clusterID":"openshift-storage","pool":"ocs-storagecluster-cephblockpool"`)},
			"/v1/persistentvolumeclaims": {
				boundPVC("migrated", "inflight-disk-0", class, "80Gi", mtvLabels(planRun, migRun, "vm-101", "move-run")),
				boundPVC("migrated", "failed-disk-0", class, "60Gi", mtvLabels(planFail, "22222222-0000-4000-8000-000000000003", "vm-102", "move-fail")),
				boundPVC("migrated", "done-disk-0", class, "40Gi", mtvLabels(planDone, migDone, "vm-103", "move-done")),
				boundPVC("migrated", "gone-disk-0", class, "20Gi", mtvLabels(planGone, "22222222-0000-4000-8000-0000000000fe", "vm-104", "move-gone")),
				boundPVC("migrated", "scratch-leftover", class, "10Gi", `,"annotations":{"cdi.kubevirt.io/storage.contentType":"kubevirt"}`),
				boundPVC("migrated", "app-data", class, "5Gi", ""),
				boundPVC("migrated", "in-use-disk", class, "30Gi", `,"annotations":{"cdi.kubevirt.io/storage.contentType":"kubevirt"}`),
			},
			"/v1/persistentvolumes": {
				`{"metadata":{"name":"pv-inflight-disk-0"},"spec":{"persistentVolumeReclaimPolicy":"Delete","storageClassName":"` + class + `","claimRef":{"namespace":"migrated","name":"inflight-disk-0"}}}`,
				`{"metadata":{"name":"pv-done-disk-0"},"spec":{"persistentVolumeReclaimPolicy":"Retain","storageClassName":"` + class + `","claimRef":{"namespace":"migrated","name":"done-disk-0"}}}`,
			},
			"forklift.konveyor.io/v1beta1/plans": {
				planObj("move-run", planRun, cond("Executing")), planObj("move-done", planDone, cond("Succeeded")), planObj("move-fail", planFail, cond("Failed")),
			},
			"forklift.konveyor.io/v1beta1/migrations": {
				migrationObj("move-run-1", migRun, "move-run", planRun, cond("Running")),
				migrationObj("move-done-1", migDone, "move-done", planDone, cond("Succeeded")),
			},
		},
	}
}
