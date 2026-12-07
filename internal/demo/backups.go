package demo

import (
	"fmt"
	"math/rand/v2"
	"time"
)

// veleroObjects adds what OADP keeps on the demo cluster, which has a DataProtectionApplication: three
// schedules and the backups they made, and two VM snapshots made that day, so every group the backup
// coverage report names is there except "not known" (a real cluster that can be read shows none).
// It draws from a generator of its own. It runs before snapshotObjects, so the two VM snapshots it adds get
// a content and a volume snapshot like the others.
//
//	prod: the nightly schedule made a backup 8 h and 32 h before the snapshot was taken (Completed) and one 56 h before
//	      (PartiallyFailed); web-02 also has a snapshot from 5 h before: Snapshot and backup; the other prod VMs: Backup
//	data: the weekly schedule's last backup was 100 h before, and one 4 h before Failed: No recent backup VirtLens can see
//	dev:  the schedule is paused and made nothing; build-01 has a snapshot from 3 h before: Snapshot; the others: none
//	edge: nothing selects it: none
func (g *gen) veleroObjects(seed int64) {
	r := rand.New(rand.NewPCG(uint64(seed), 0x76656c65))
	uid := func() string {
		return fmt.Sprintf("%08x-%04x-4%03x-8%03x-%012x", r.Uint32(), r.Uint32()&0xffff, r.Uint32()&0xfff, r.Uint32()&0xfff, r.Uint64()&0xffffffffffff)
	}
	ago := func(h int) time.Time { return base.Add(-time.Duration(h) * time.Hour) }
	const location = "ibm-cos-eu-de"
	selecting := func(ns string) map[string]any {
		return map[string]any{"includedNamespaces": []any{ns}, "storageLocation": location, "ttl": "720h0m0s", "snapshotMoveData": true}
	}
	schedule := func(name, cron, ns string, paused bool) {
		status := map[string]any{"phase": "Enabled"}
		g.add("velero.io", "v1", "schedules", map[string]any{
			"metadata": map[string]any{"name": name, "namespace": "openshift-adp", "uid": uid(), "creationTimestamp": ago(24 * 40).Format(time.RFC3339)},
			"spec":     map[string]any{"schedule": cron, "paused": paused, "template": selecting(ns)},
			"status":   status,
		})
	}
	backup := func(schedule, ns, phase string, hours int) {
		start := ago(hours)
		meta := map[string]any{"name": schedule + "-" + start.Format("20060102150405"), "namespace": "openshift-adp", "uid": uid(), "creationTimestamp": start.Format(time.RFC3339),
			"labels": map[string]any{"velero.io/schedule-name": schedule, "velero.io/storage-location": location}}
		status := map[string]any{"phase": phase, "startTimestamp": start.Format(time.RFC3339)}
		if phase != "InProgress" {
			status["completionTimestamp"] = start.Add(14 * time.Minute).Format(time.RFC3339)
		}
		g.add("velero.io", "v1", "backups", map[string]any{"metadata": meta, "spec": selecting(ns), "status": status})
	}
	schedule("nightly-prod", "0 1 * * *", "prod", false)
	schedule("weekly-data", "0 3 * * 0", "data", false)
	schedule("dev-adhoc", "0 2 * * 6", "dev", true)
	backup("nightly-prod", "prod", "Completed", 8)
	backup("nightly-prod", "prod", "Completed", 32)
	backup("nightly-prod", "prod", "PartiallyFailed", 56)
	backup("weekly-data", "data", "Completed", 100)
	backup("weekly-data", "data", "Failed", 4)

	snap := func(ns, vm string, hours int) {
		when := ago(hours).Format(time.RFC3339)
		g.add("snapshot.kubevirt.io", "v1beta1", "virtualmachinesnapshots", map[string]any{
			"metadata": map[string]any{"name": vm + "-snap-nightly", "namespace": ns, "uid": uid(), "creationTimestamp": when},
			"spec":     map[string]any{"source": map[string]any{"apiGroup": "kubevirt.io", "kind": "VirtualMachine", "name": vm}},
			"status":   map[string]any{"phase": "Succeeded", "readyToUse": true, "creationTime": when},
		})
	}
	snap("prod", "web-02", 5)
	snap("dev", "build-01", 3)
}
