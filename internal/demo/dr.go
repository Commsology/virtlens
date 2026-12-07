package demo

import (
	"fmt"
	"math/rand/v2"
	"time"
)

// drObjects adds what Regional DR, Kasten and IBM Cloud Backup and Recovery leave on the demo cluster, so the DR
// status report shows every state a cluster that has them can show (a cluster that can be read shows neither
// "not installed" nor "not known" for a product that is there). It draws from a generator of its own and runs
// last, so no other object's name or id moves.
//
//	Regional DR, group prod-apps-drpc in prod (Primary, 5 minute schedule):
//	  web-01  listed, synced 3 minutes before, DataProtected True: In a replication group
//	  web-02  listed, last synced 27 minutes before: stale (DR001)
//	  web-03  listed, DataProtected False, its disk made from a snapshot on a class that does not force flattening (DR001, DR002)
//	  db-01   rootdisk and data listed through a group replication, scratch not listed: Some disks in a replication group (DR001)
//	  the other prod VMs: the group is in their namespace and lists none of their disks
//	Kasten: prod-daily selects the namespace prod (exports to cos-eu-de), data-warehouse the VM data/warehouse-01,
//	  dev-weekly (paused) the namespace dev, and edge-legacy the namespace edge but failed validation, so Kasten does not use it.
//	  A restore point of data/etl-01 outlives its policy: a restore point, and no policy selects it.
//	IBM Cloud Backup and Recovery: two connector pods.
func (g *gen) drObjects(seed int64) {
	r := rand.New(rand.NewPCG(uint64(seed), 0x64726f62))
	uid := func() string {
		return fmt.Sprintf("%08x-%04x-4%03x-8%03x-%012x", r.Uint32(), r.Uint32()&0xffff, r.Uint32()&0xfff, r.Uint32()&0xfff, r.Uint64()&0xffffffffffff)
	}
	ago := func(m int) string { return base.Add(-time.Duration(m) * time.Minute).Format(time.RFC3339) }
	const (
		ramen       = "ramendr.openshift.io"
		replication = "replication.storage.openshift.io"
		rbdClass    = "ocs-storagecluster-ceph-rbd-virtualization"
		vrClass     = "rbd-volumereplicationclass-5m"
		vgrClass    = "rbd-volumegroupreplicationclass-5m"
	)
	// The claims the group lists are on RBD, whatever class the generator drew for them. web-03's disk was made from a snapshot of a golden image.
	for _, c := range []string{"web-01-rootdisk", "web-02-rootdisk", "web-03-rootdisk", "db-01-rootdisk", "db-01-data", "db-01-scratch"} {
		pvc := g.find("", "persistentvolumeclaims", "prod", c)
		sub(pvc, "spec")["storageClassName"] = rbdClass
		if c == "web-03-rootdisk" {
			sub(pvc, "spec")["dataSourceRef"] = map[string]any{"apiGroup": "snapshot.storage.k8s.io", "kind": "VolumeSnapshot", "name": "web-03-rootdisk-clone-source"}
			sub(pvc, "spec")["dataSource"] = map[string]any{"apiGroup": "snapshot.storage.k8s.io", "kind": "VolumeSnapshot", "name": "web-03-rootdisk-clone-source"}
		}
	}
	dv := g.find("cdi.kubevirt.io", "datavolumes", "prod", "db-01-rootdisk")
	sub(dv, "spec", "storage")["storageClassName"] = rbdClass

	listed := func(name, protected, reason string, syncMinutes int) map[string]any {
		p := map[string]any{"namespace": "prod", "name": name, "storageClassName": rbdClass,
			"conditions": []any{map[string]any{"type": "DataProtected", "status": protected, "reason": reason}}}
		if syncMinutes > 0 {
			p["lastSyncTime"] = ago(syncMinutes)
		}
		return p
	}
	g.add(ramen, "v1alpha1", "volumereplicationgroups", map[string]any{
		"metadata": map[string]any{"name": "prod-apps-drpc", "namespace": "prod", "uid": uid(), "creationTimestamp": ago(60 * 24 * 12)},
		"spec":     map[string]any{"replicationState": "primary", "async": map[string]any{"schedulingInterval": "5m"}, "protectedNamespaces": []any{"prod"}},
		"status": map[string]any{"state": "Primary", // no lastGroupSyncTime: it is the time all the group's claims last synced, and web-03's has not
			"conditions": []any{map[string]any{"type": "DataReady", "status": "True", "reason": "Ready"}},
			"protectedPVCs": []any{listed("web-01-rootdisk", "True", "Replicated", 3), listed("web-02-rootdisk", "True", "Replicated", 27),
				listed("web-03-rootdisk", "False", "Progressing", 0), listed("db-01-rootdisk", "True", "Replicated", 2), listed("db-01-data", "True", "Replicated", 2)}},
	})
	replicationOf := func(claim string, syncMinutes int) {
		g.add(replication, "v1alpha1", "volumereplications", map[string]any{
			"metadata": map[string]any{"name": claim, "namespace": "prod", "uid": uid(), "creationTimestamp": ago(60 * 24 * 12)},
			"spec":     map[string]any{"volumeReplicationClass": vrClass, "replicationState": "primary", "dataSource": map[string]any{"apiGroup": "", "kind": "PersistentVolumeClaim", "name": claim}},
			"status": map[string]any{"state": "Primary", "lastSyncTime": ago(syncMinutes),
				"conditions": []any{map[string]any{"type": "Replicating", "status": "True", "reason": "Replicating"}}},
		})
	}
	replicationOf("web-01-rootdisk", 3)
	replicationOf("web-02-rootdisk", 27)
	// web-03's replication was made, and the class refuses to enable mirroring on a disk with a parent: there is no sync.
	g.add(replication, "v1alpha1", "volumereplications", map[string]any{
		"metadata": map[string]any{"name": "web-03-rootdisk", "namespace": "prod", "uid": uid(), "creationTimestamp": ago(60 * 24 * 12)},
		"spec":     map[string]any{"volumeReplicationClass": vrClass, "replicationState": "primary", "dataSource": map[string]any{"apiGroup": "", "kind": "PersistentVolumeClaim", "name": "web-03-rootdisk"}},
		"status":   map[string]any{"state": "Unknown", "conditions": []any{map[string]any{"type": "Validated", "status": "False", "reason": "PrerequisiteNotMet"}}},
	})
	params := func() map[string]any { return map[string]any{"mirroringMode": "snapshot", "schedulingInterval": "5m"} }
	g.add(replication, "v1alpha1", "volumereplicationclasses", map[string]any{
		"metadata": map[string]any{"name": vrClass, "creationTimestamp": ago(60 * 24 * 12)},
		"spec":     map[string]any{"provisioner": "openshift-storage.rbd.csi.ceph.com", "parameters": params()},
	})
	g.add(replication, "v1alpha1", "volumegroupreplicationclasses", map[string]any{
		"metadata": map[string]any{"name": vgrClass, "creationTimestamp": ago(60 * 24 * 12)},
		"spec":     map[string]any{"provisioner": "openshift-storage.rbd.csi.ceph.com", "parameters": params()},
	})
	g.add(replication, "v1alpha1", "volumegroupreplications", map[string]any{
		"metadata": map[string]any{"name": "db-01-group", "namespace": "prod", "uid": uid(), "creationTimestamp": ago(60 * 24 * 12)},
		"spec":     map[string]any{"volumeGroupReplicationClassName": vgrClass, "volumeReplicationClassName": vrClass, "replicationState": "primary"},
		"status": map[string]any{"state": "Primary", "lastSyncTime": ago(2),
			"persistentVolumeClaimsRefList": []any{map[string]any{"name": "db-01-rootdisk"}, map[string]any{"name": "db-01-data"}},
			"conditions":                    []any{map[string]any{"type": "Replicating", "status": "True", "reason": "Replicating"}}},
	})

	policy := func(name, frequency string, paused bool, selector map[string]any, actions []any, validation string) {
		spec := map[string]any{"frequency": frequency, "selector": selector, "actions": actions}
		if paused {
			spec["paused"] = true
		}
		g.add("config.kio.kasten.io", "v1alpha1", "policies", map[string]any{
			"metadata": map[string]any{"name": name, "namespace": "kasten-io", "uid": uid(), "creationTimestamp": ago(60 * 24 * 20)},
			"spec":     spec, "status": map[string]any{"validation": validation},
		})
	}
	backup := map[string]any{"action": "backup"}
	export := map[string]any{"action": "export", "exportParameters": map[string]any{"profile": map[string]any{"name": "cos-eu-de", "namespace": "kasten-io"}}}
	inNS := func(ns string) map[string]any {
		return map[string]any{"matchLabels": map[string]any{"k10.kasten.io/appNamespace": ns}}
	}
	policy("prod-daily", "@daily", false, inNS("prod"), []any{backup, export}, "Success")
	policy("data-warehouse", "@daily", false, map[string]any{"matchExpressions": []any{map[string]any{"key": "k10.kasten.io/virtualMachineRef", "operator": "In", "values": []any{"data/warehouse-01"}}}}, []any{backup}, "Success")
	policy("dev-weekly", "@weekly", true, inNS("dev"), []any{backup}, "Success")
	policy("edge-legacy", "@daily", false, inNS("edge"), []any{backup}, "Failed")
	restorePoint := func(name, ns, app, appType string, hours int, state string) {
		g.add("apps.kio.kasten.io", "v1alpha1", "restorepoints", map[string]any{
			"metadata": map[string]any{"name": name, "namespace": ns, "uid": uid(), "creationTimestamp": ago(hours * 60),
				"labels": map[string]any{"k10.kasten.io/appName": app, "k10.kasten.io/appNamespace": ns, "k10.kasten.io/appType": appType}},
			"status": map[string]any{"state": state, "actionTime": ago(hours*60 - 3), "scheduledTime": ago(hours * 60)},
		})
	}
	restorePoint("scheduled-prod-6h", "prod", "prod", "namespace", 6, "Bound")
	restorePoint("scheduled-warehouse-30h", "data", "warehouse-01", "virtualMachine", 30, "Bound")
	restorePoint("scheduled-etl-50h", "data", "etl-01", "virtualMachine", 50, "Bound")

	for i := 0; i < 2; i++ {
		g.add("", "v1", "pods", map[string]any{
			"metadata": map[string]any{"name": fmt.Sprintf("brs-ds-connector-%d", i), "namespace": "ibm-brs-data-source-connector", "uid": uid()},
			"spec":     map[string]any{"nodeName": fmt.Sprintf("node-%d", i+1)},
			"status":   map[string]any{"phase": "Running", "conditions": []any{map[string]any{"type": "Ready", "status": "True"}}},
		})
	}
}
