package demo

import (
	"fmt"
	"strings"
)

const (
	goldenNS = "openshift-virtualization-os-images"
	rbdVirt  = "ocs-storagecluster-ceph-rbd-virtualization"
	rbdPlain = "ocs-storagecluster-ceph-rbd"
	cephFS   = "ocs-storagecluster-cephfs"
)

// storage adds what the storage tables need beyond the claims and data volumes
// the VMs bring: pool parameters on the Ceph classes and a second RBD class on
// the same pool, volumes and storage profiles, golden images with their crons,
// and claims in the states the PVC categories and orphan verdicts tell apart.
// It runs last, so the objects drawn before it do not change.
func (g *gen) storage() {
	g.poolParameters()
	g.add("storage.k8s.io", "v1", "storageclasses", map[string]any{
		"metadata":    map[string]any{"name": rbdPlain, "creationTimestamp": g.age(300, 400)},
		"provisioner": "openshift-storage.rbd.csi.ceph.com", "volumeBindingMode": "Immediate", "allowVolumeExpansion": true, "reclaimPolicy": "Delete",
		"parameters": map[string]any{"clusterID": "openshift-storage", "pool": "ocs-storagecluster-cephblockpool"},
	})
	for _, ns := range []string{goldenNS, "openshift-mtv"} {
		g.add("", "v1", "namespaces", map[string]any{
			"metadata": map[string]any{"name": ns, "creationTimestamp": g.age(300, 400)},
			"status":   map[string]any{"phase": "Active"},
		})
	}
	g.goldenImages()
	g.specialClaims()
	g.migrationInFlight()
	g.snapshotsRestoresExports()
	g.volumesAndProfiles()
}

// poolParameters tells the Ceph classes which pool and file system they draw on:
// both RBD classes use one pool, as OpenShift Data Foundation sets them up.
func (g *gen) poolParameters() {
	for _, c := range g.list("storage.k8s.io", "v1", "storageclasses").Items {
		switch c.Str("metadata", "name") {
		case rbdVirt:
			c["parameters"] = map[string]any{"clusterID": "openshift-storage", "pool": "ocs-storagecluster-cephblockpool"}
			meta := c.Map("metadata")
			ann, _ := meta["annotations"].(map[string]any)
			if ann == nil {
				ann = map[string]any{}
				meta["annotations"] = ann
			}
			ann["storageclass.kubevirt.io/is-default-virt-class"] = "true"
		case cephFS:
			c["parameters"] = map[string]any{"clusterID": "openshift-storage", "fsName": "ocs-storagecluster-cephfilesystem"}
		}
	}
}

func (g *gen) storageClaim(ns, name, class, size string, meta, spec map[string]any) {
	m := map[string]any{"name": name, "namespace": ns, "uid": g.uid(), "creationTimestamp": g.age(5, 300)}
	for k, v := range meta {
		m[k] = v
	}
	sp := map[string]any{"storageClassName": class, "volumeMode": "Block", "accessModes": []any{"ReadWriteMany"},
		"resources": map[string]any{"requests": map[string]any{"storage": size}}, "volumeName": "pvc-" + g.uid()}
	for k, v := range spec {
		sp[k] = v
	}
	g.add("", "v1", "persistentvolumeclaims", map[string]any{
		"metadata": m, "spec": sp, "status": map[string]any{"phase": "Bound", "capacity": map[string]any{"storage": size}},
	})
}

// goldenImages adds the data sources and crons OpenShift Virtualization keeps for
// its common guest images, and the claim each last imported.
func (g *gen) goldenImages() {
	for _, img := range []struct{ name, registry string }{
		{"rhel9", "registry.redhat.io/rhel9/rhel-guest-image:latest"},
		{"fedora", "quay.io/containerdisks/fedora:latest"},
		{"centos-stream9", "quay.io/containerdisks/centos-stream:9"},
	} {
		pvc := fmt.Sprintf("%s-%08x", img.name, g.rnd.Uint32())
		g.storageClaim(goldenNS, pvc, rbdVirt, "30Gi", map[string]any{"labels": map[string]any{"cdi.kubevirt.io/dataImportCron": img.name + "-image-cron"},
			"annotations": map[string]any{"cdi.kubevirt.io/storage.contentType": "kubevirt"}}, nil)
		g.add("cdi.kubevirt.io", "v1beta1", "dataimportcrons", map[string]any{
			"metadata": map[string]any{"name": img.name + "-image-cron", "namespace": goldenNS},
			"spec": map[string]any{"schedule": fmt.Sprintf("%d */12 * * *", g.rnd.IntN(60)), "importsToKeep": 3, "managedDataSource": img.name, "garbageCollect": "Outdated",
				"template": map[string]any{"spec": map[string]any{"source": map[string]any{"registry": map[string]any{"url": "docker://" + img.registry, "pullMethod": "node"}}}}},
			"status": map[string]any{"lastImportTimestamp": g.age(0, 1), "lastExecutionTimestamp": g.age(0, 1),
				"lastImportedPVC": map[string]any{"name": pvc, "namespace": goldenNS},
				"conditions":      []any{map[string]any{"type": "UpToDate", "status": "True"}}},
		})
		g.add("cdi.kubevirt.io", "v1beta1", "datasources", map[string]any{
			"metadata": map[string]any{"name": img.name, "namespace": goldenNS, "creationTimestamp": g.age(100, 300), "labels": map[string]any{"cdi.kubevirt.io/dataImportCron": img.name + "-image-cron"}},
			"spec":     map[string]any{"source": map[string]any{"pvc": map[string]any{"name": pvc, "namespace": goldenNS}}},
			"status":   map[string]any{"source": map[string]any{"pvc": map[string]any{"name": pvc, "namespace": goldenNS}}, "conditions": []any{map[string]any{"type": "Ready", "status": "True"}}},
		})
	}
	// An image a person made by hand, copied from a snapshot, with no cron.
	g.add("cdi.kubevirt.io", "v1beta1", "datasources", map[string]any{
		"metadata": map[string]any{"name": "ubuntu-2404", "namespace": goldenNS, "creationTimestamp": g.age(30, 100)},
		"spec":     map[string]any{"source": map[string]any{"snapshot": map[string]any{"name": "ubuntu-2404-golden", "namespace": goldenNS}}},
		"status":   map[string]any{"conditions": []any{map[string]any{"type": "Ready", "status": "False", "reason": "NotReady"}}},
	})
}

// specialClaims adds the claims whose category or orphan verdict is not the
// plain "a VM uses it": state, export, hotplug, application data and a leftover.
func (g *gen) specialClaims() {
	g.storageClaim("dev", "persistent-state-for-test-win-01-q4m9z", rbdVirt, "10Mi", map[string]any{"labels": map[string]any{"persistent-state-for": "test-win-01"}}, map[string]any{"volumeMode": "Filesystem"})
	g.storageClaim("prod", "export-db-01-disk", rbdVirt, "64Gi", map[string]any{"ownerReferences": []any{map[string]any{
		"apiVersion": "export.kubevirt.io/v1beta1", "kind": "VirtualMachineExport", "name": "export-db-01", "controller": true}}}, nil)
	g.storageClaim("data", "warehouse-app-data", cephFS, "500Gi", nil, map[string]any{"volumeMode": "Filesystem"})
	g.storageClaim("data", "reports-archive", cephFS, "250Gi", nil, map[string]any{"volumeMode": "Filesystem"}) // no pod mounts it: Review
	g.storageClaim("prod", "queue-journal", "ibmc-vpc-block-10iops-tier", "20Gi", nil, map[string]any{"accessModes": []any{"ReadWriteOnce"}})
	g.storageClaim("data", "old-import-scratch", rbdVirt, "50Gi", map[string]any{"annotations": map[string]any{"cdi.kubevirt.io/storage.contentType": "kubevirt"}}, nil)
	for _, p := range []struct{ ns, name, claim string }{{"data", "warehouse-app-0", "warehouse-app-data"}, {"prod", "queue-broker-0", "queue-journal"}} {
		g.add("", "v1", "pods", map[string]any{
			"metadata": map[string]any{"name": p.name, "namespace": p.ns},
			"spec": map[string]any{"nodeName": fmt.Sprintf("node-%d", 1+g.rnd.IntN(nodeCount)),
				"volumes": []any{map[string]any{"persistentVolumeClaim": map[string]any{"claimName": p.claim}}}},
			"status": map[string]any{"phase": "Running", "conditions": []any{map[string]any{"type": "Ready", "status": "True"}}},
		})
	}
}

// migrationInFlight adds the disk of a VMware migration that is running: its plan
// is Executing with a migration Running, its data volume was deleted when the copy
// finished, and the VM does not exist yet, so nothing references the claim.
func (g *gen) migrationInFlight() {
	plan, mig := g.uid(), g.uid()
	g.storageClaim("data", "legacy-erp-disk-0", rbdVirt, "200Gi", map[string]any{
		"labels":      map[string]any{"plan": plan, "migration": mig, "vmID": "vm-2041", "plan-name": "move-erp", "plan-namespace": "openshift-mtv"},
		"annotations": map[string]any{"cdi.kubevirt.io/storage.contentType": "kubevirt"}}, nil)
	g.add("forklift.konveyor.io", "v1beta1", "plans", map[string]any{
		"metadata": map[string]any{"name": "move-erp", "namespace": "openshift-mtv", "uid": plan}, "spec": map[string]any{"archived": false},
		"status": map[string]any{"conditions": []any{map[string]any{"type": "Executing", "status": "True"}}},
	})
	g.add("forklift.konveyor.io", "v1beta1", "migrations", map[string]any{
		"metadata": map[string]any{"name": "move-erp-1", "namespace": "openshift-mtv", "uid": mig},
		"spec":     map[string]any{"plan": map[string]any{"name": "move-erp", "namespace": "openshift-mtv", "uid": plan}},
		"status":   map[string]any{"conditions": []any{map[string]any{"type": "Running", "status": "True"}}},
	})
}

// volumesAndProfiles adds a volume for every bound claim, and a storage profile
// for every class, once every claim and class exists.
func (g *gen) volumesAndProfiles() {
	driver := map[string]string{}
	for _, c := range g.list("storage.k8s.io", "v1", "storageclasses").Items {
		name := c.Str("metadata", "name")
		driver[name] = c.Str("provisioner")
		g.add("cdi.kubevirt.io", "v1beta1", "storageprofiles", map[string]any{
			"metadata": map[string]any{"name": name},
			"status": map[string]any{"provisioner": driver[name], "storageClass": name, "cloneStrategy": cloneStrategy(driver[name]),
				"claimPropertySets": claimProperties(driver[name])},
		})
	}
	for _, p := range g.list("", "v1", "persistentvolumeclaims").Items {
		vol := p.Str("spec", "volumeName")
		if vol == "" {
			continue
		}
		class := p.Str("spec", "storageClassName")
		size := p.Str("status", "capacity", "storage")
		policy := "Delete"
		if strings.HasPrefix(p.Str("metadata", "name"), "persistent-state-for-") {
			policy = "Retain"
		}
		g.add("", "v1", "persistentvolumes", map[string]any{
			"metadata": map[string]any{"name": vol, "creationTimestamp": p.Str("metadata", "creationTimestamp")},
			"spec": map[string]any{"capacity": map[string]any{"storage": size}, "accessModes": p.Map("spec")["accessModes"], "volumeMode": p.Str("spec", "volumeMode"),
				"persistentVolumeReclaimPolicy": policy, "storageClassName": class,
				"claimRef": map[string]any{"namespace": p.Str("metadata", "namespace"), "name": p.Str("metadata", "name")},
				"csi":      map[string]any{"driver": driver[class]}},
			"status": map[string]any{"phase": "Bound"},
		})
	}
}

func cloneStrategy(driver string) string {
	if strings.HasSuffix(driver, "rbd.csi.ceph.com") {
		return "csi-clone"
	}
	return "copy"
}

func claimProperties(driver string) []any {
	switch {
	case strings.HasSuffix(driver, "cephfs.csi.ceph.com"):
		return []any{map[string]any{"accessModes": []any{"ReadWriteMany"}, "volumeMode": "Filesystem"}}
	case strings.HasSuffix(driver, "rbd.csi.ceph.com"):
		return []any{map[string]any{"accessModes": []any{"ReadWriteMany"}, "volumeMode": "Block"}, map[string]any{"accessModes": []any{"ReadWriteOnce"}, "volumeMode": "Filesystem"}}
	}
	return []any{map[string]any{"accessModes": []any{"ReadWriteOnce"}, "volumeMode": "Block"}}
}

// snapshotsRestoresExports adds a snapshot content that names db-01's root disk, a
// restore that made a claim (marked as one, and so for review), and an export of db-01.
func (g *gen) snapshotsRestoresExports() {
	g.add("snapshot.kubevirt.io", "v1beta1", "virtualmachinesnapshotcontents", map[string]any{
		"metadata": map[string]any{"name": "vmsnapshot-content-db-01", "namespace": "prod"},
		"spec": map[string]any{"volumeBackups": []any{map[string]any{"volumeName": "rootdisk", "volumeSnapshotName": "vmsnapshot-db-01-volume-rootdisk",
			"persistentVolumeClaim": map[string]any{"metadata": map[string]any{"name": "db-01-rootdisk"}}}}},
	})
	g.storageClaim("prod", "db-01-restored-rootdisk", rbdVirt, "100Gi", map[string]any{
		"annotations": map[string]any{"cdi.kubevirt.io/storage.contentType": "kubevirt", "restore.kubevirt.io/name": "restore-db-01"}}, nil)
	g.add("snapshot.kubevirt.io", "v1beta1", "virtualmachinerestores", map[string]any{
		"metadata": map[string]any{"name": "restore-db-01", "namespace": "prod"},
		"status":   map[string]any{"restores": []any{map[string]any{"volumeName": "rootdisk", "persistentVolumeClaim": "db-01-restored-rootdisk", "volumeSnapshotName": "vmsnapshot-db-01-volume-rootdisk"}}},
	})
	g.add("export.kubevirt.io", "v1beta1", "virtualmachineexports", map[string]any{
		"metadata": map[string]any{"name": "export-db-01", "namespace": "prod"},
		"spec":     map[string]any{"source": map[string]any{"apiGroup": "kubevirt.io", "kind": "VirtualMachine", "name": "db-01"}},
	})
}
