package demo

import (
	"fmt"
	"math/rand/v2"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Snapshot classes of the demo cluster: the driver of each storage class, and one
// class that keeps the snapshot on the storage when its object is deleted.
var snapClasses = []struct{ name, driver, policy string }{
	{"ocs-storagecluster-rbdplugin-snapclass", "openshift-storage.rbd.csi.ceph.com", "Delete"},
	{"ocs-storagecluster-rbdplugin-snapclass-retain", "openshift-storage.rbd.csi.ceph.com", "Retain"},
	{"ocs-storagecluster-cephfsplugin-snapclass", "openshift-storage.cephfs.csi.ceph.com", "Delete"},
	{"ibmc-vpc-block-snapclass", "vpc.block.csi.ibm.io", "Retain"},
}

var snapClassOf = map[string]int{
	"ocs-storagecluster-ceph-rbd-virtualization": 0, "ocs-storagecluster-cephfs": 2, "ibmc-vpc-block-10iops-tier": 3,
}

// snapshotObjects adds what the VM snapshots leave in the cluster: the content of
// each, the volume snapshots KubeVirt made for the volumes, and the CSI contents
// under them; some volume snapshots made by hand; and the contents whose volume
// snapshot has gone. It draws from a generator of its own, so adding or changing
// it never moves a number the other parts of the bundle drew.
func (g *gen) snapshotObjects(seed int64) {
	r := rand.New(rand.NewPCG(uint64(seed), 0x736e6170))
	uid := func() string {
		return fmt.Sprintf("%08x-%04x-4%03x-8%03x-%012x", r.Uint32(), r.Uint32()&0xffff, r.Uint32()&0xfff, r.Uint32()&0xfff, r.Uint64()&0xffffffffffff)
	}
	ago := func(minHours, maxHours int) time.Time {
		return base.Add(-time.Duration(minHours+r.IntN(maxHours-minHours+1)) * time.Hour)
	}
	for _, c := range snapClasses {
		g.add("snapshot.storage.k8s.io", "v1", "volumesnapshotclasses", map[string]any{
			"metadata": map[string]any{"name": c.name, "uid": uid(), "creationTimestamp": ago(24*300, 24*400).Format(time.RFC3339)},
			"driver":   c.driver, "deletionPolicy": c.policy,
		})
	}
	pvcs := g.byName("", "v1", "persistentvolumeclaims")
	vmSnaps := g.byName("snapshot.kubevirt.io", "v1beta1", "virtualmachinesnapshots")

	// content makes a volume snapshot's CSI content and returns the volume snapshot's UID.
	content := func(vsName, ns string, class int, when time.Time, size int64) (contentName string) {
		vsUID := uid()
		contentName = "snapcontent-" + vsUID
		c := snapClasses[class]
		handle := "0001-0011-openshift-storage-0000000000000001-" + uid()
		if strings.HasPrefix(c.driver, "vpc.") {
			handle = "r010-" + uid()
		}
		status := map[string]any{"snapshotHandle": handle, "restoreSize": size, "readyToUse": true, "creationTime": when.UnixNano()}
		g.add("snapshot.storage.k8s.io", "v1", "volumesnapshotcontents", map[string]any{
			"metadata": map[string]any{"name": contentName, "uid": uid(), "creationTimestamp": when.Format(time.RFC3339)},
			"spec": map[string]any{"deletionPolicy": c.policy, "driver": c.driver, "volumeSnapshotClassName": c.name,
				"volumeSnapshotRef": map[string]any{"kind": "VolumeSnapshot", "name": vsName, "namespace": ns, "uid": vsUID}},
			"status": status,
		})
		return contentName
	}
	volumeSnapshot := func(name, ns, claim string, class int, when time.Time, owner string, size int64) {
		contentName := content(name, ns, class, when, size)
		meta := map[string]any{"name": name, "namespace": ns, "uid": uid(), "creationTimestamp": when.Format(time.RFC3339)}
		if owner != "" {
			meta["ownerReferences"] = []any{map[string]any{"apiVersion": "snapshot.kubevirt.io/v1beta1", "kind": "VirtualMachineSnapshotContent", "name": owner, "uid": uid(), "controller": true}}
		}
		g.add("snapshot.storage.k8s.io", "v1", "volumesnapshots", map[string]any{
			"metadata": meta,
			"spec":     map[string]any{"source": map[string]any{"persistentVolumeClaimName": claim}, "volumeSnapshotClassName": snapClasses[class].name},
			"status": map[string]any{"boundVolumeSnapshotContentName": contentName, "readyToUse": true, "restoreSize": strconv.FormatInt(size>>30, 10) + "Gi",
				"creationTime": when.Format(time.RFC3339)},
		})
	}

	names := make([]string, 0, len(vmSnaps))
	for k := range vmSnaps {
		names = append(names, k)
	}
	sort.Strings(names)
	for i, key := range names {
		vs := vmSnaps[key]
		ns, vm := vs.Str("metadata", "namespace"), vs.Str("spec", "source", "name")
		status := vs.Map("status")
		vs.Map("spec")["deletionPolicy"] = map[bool]string{true: "retain", false: "delete"}[i == 2]
		if status.Str("phase") == "Failed" {
			status["error"] = map[string]any{"time": base.Add(-26 * time.Hour).Format(time.RFC3339), "message": "failed to take snapshot: volume snapshot class not found"}
			continue
		}
		claim := vm + "-rootdisk"
		pvc := pvcs[ns+"/"+claim]
		if pvc == nil {
			continue
		}
		size := gibibytes(pvc.Str("spec", "resources", "requests", "storage"))
		class := snapClassOf[pvc.Str("spec", "storageClassName")]
		when := ago(2, 24*45)
		id := uid()
		contentName, volume := "vmsnapshot-content-"+id, "vmsnapshot-"+id+"-volume-rootdisk"
		g.add("snapshot.kubevirt.io", "v1beta1", "virtualmachinesnapshotcontents", map[string]any{
			"metadata": map[string]any{"name": contentName, "namespace": ns, "uid": uid(), "creationTimestamp": when.Format(time.RFC3339),
				"ownerReferences": []any{map[string]any{"apiVersion": "snapshot.kubevirt.io/v1beta1", "kind": "VirtualMachineSnapshot", "name": vs.Str("metadata", "name"), "uid": vs.Str("metadata", "uid"), "controller": true}}},
			"spec": map[string]any{"virtualMachineSnapshotName": vs.Str("metadata", "name"),
				"source":        map[string]any{"virtualMachine": map[string]any{"metadata": map[string]any{"name": vm, "namespace": ns}}},
				"volumeBackups": []any{map[string]any{"volumeName": "rootdisk", "persistentVolumeClaim": map[string]any{"metadata": map[string]any{"name": claim}}, "volumeSnapshotName": volume}}},
			"status": map[string]any{"readyToUse": true, "volumeSnapshotStatus": []any{map[string]any{"volumeSnapshotName": volume, "readyToUse": true}}},
		})
		status["virtualMachineSnapshotContentName"] = contentName
		status["indications"] = []any{[]any{"Online", "GuestAgent"}, []any{"Online", "NoGuestAgent"}}[i%2]
		volumeSnapshot(volume, ns, claim, class, when, contentName, size)
	}

	// Volume snapshots made by hand, from the claims of other VMs: one kept on the
	// storage when deleted, one that has not become ready.
	claims := make([]string, 0, len(pvcs))
	for k := range pvcs {
		claims = append(claims, k)
	}
	sort.Strings(claims)
	r.Shuffle(len(claims), func(i, j int) { claims[i], claims[j] = claims[j], claims[i] })
	byHand := 0
	for _, key := range claims {
		ns, claim, _ := strings.Cut(key, "/")
		pvc := pvcs[key]
		if pvc.Str("status", "phase") != "Bound" || hasVMSnapshotOf(vmSnaps, ns, strings.TrimSuffix(claim, "-rootdisk")) {
			continue
		}
		size := gibibytes(pvc.Str("spec", "resources", "requests", "storage"))
		name := strings.TrimSuffix(claim, "-rootdisk") + "-before-upgrade"
		switch byHand {
		case 0:
			volumeSnapshot(name, ns, claim, 3, ago(24*3, 24*10), "", size)
		case 1:
			volumeSnapshot(name, ns, claim, snapClassOf[pvc.Str("spec", "storageClassName")], ago(24*20, 24*80), "", size)
		case 2:
			when := ago(1, 3)
			g.add("snapshot.storage.k8s.io", "v1", "volumesnapshots", map[string]any{
				"metadata": map[string]any{"name": name, "namespace": ns, "uid": uid(), "creationTimestamp": when.Format(time.RFC3339)},
				"spec":     map[string]any{"source": map[string]any{"persistentVolumeClaimName": claim}, "volumeSnapshotClassName": snapClasses[3].name},
				"status": map[string]any{"readyToUse": false,
					"error": map[string]any{"time": when.Add(time.Minute).Format(time.RFC3339), "message": "rpc error: code = DeadlineExceeded desc = context deadline exceeded"}},
			})
		}
		if byHand++; byHand == 3 {
			break
		}
	}

	// Contents whose volume snapshot is gone. Retain leaves them on purpose; the
	// one with Delete is stuck, and the one with no size was made by a driver that
	// does not report it.
	for _, o := range []struct {
		ns, snap string
		class    int
		policy   string
		gib      int64
		hours    [2]int
	}{
		{"prod", "db-01-nightly-7", 1, "", 100, [2]int{24 * 30, 24 * 60}},
		{"data", "warehouse-pre-load", 3, "", 200, [2]int{24 * 90, 24 * 150}},
		{"dev", "build-01-snap", 0, "", 50, [2]int{24 * 10, 24 * 20}},
		{"ml-sandbox", "gpu-01-before-resize", 1, "", 0, [2]int{24 * 120, 24 * 200}},
		{"edge", "kiosk-12-golden", 2, "Delete", 20, [2]int{24 * 40, 24 * 70}},
		{"prod", "app-03-old", 1, "", 30, [2]int{24 * 5, 24 * 9}},
	} {
		name := "snapcontent-" + uid()
		c := snapClasses[o.class]
		policy := c.policy
		if o.policy != "" {
			policy = o.policy
		}
		when := ago(o.hours[0], o.hours[1])
		handle := "0001-0011-openshift-storage-0000000000000001-" + uid()
		if strings.HasPrefix(c.driver, "vpc.") {
			handle = "r010-" + uid()
		}
		status := map[string]any{"snapshotHandle": handle, "readyToUse": true, "creationTime": when.UnixNano()}
		if o.gib > 0 {
			status["restoreSize"] = o.gib << 30
		}
		g.add("snapshot.storage.k8s.io", "v1", "volumesnapshotcontents", map[string]any{
			"metadata": map[string]any{"name": name, "uid": uid(), "creationTimestamp": when.Format(time.RFC3339)},
			"spec": map[string]any{"deletionPolicy": policy, "driver": c.driver, "volumeSnapshotClassName": c.name,
				"volumeSnapshotRef": map[string]any{"kind": "VolumeSnapshot", "name": o.snap, "namespace": o.ns, "uid": uid()}},
			"status": status,
		})
	}
	g.otherContents(uid, ago)
}

// otherContents adds the contents nothing is bound to that are not orphans: one that
// waits for its VolumeSnapshot to be made, one being deleted, one a VM snapshot is
// making a volume snapshot for, and the member of a group snapshot, in both groups.
func (g *gen) otherContents(uid func() string, ago func(int, int) time.Time) {
	content := func(ns, snap string, class int, extraMeta map[string]any, source map[string]any, handle string) {
		c := snapClasses[class]
		meta := map[string]any{"name": "snapcontent-" + uid(), "uid": uid(), "creationTimestamp": ago(24*3, 24*9).Format(time.RFC3339)}
		for k, v := range extraMeta {
			meta[k] = v
		}
		spec := map[string]any{"deletionPolicy": c.policy, "driver": c.driver, "volumeSnapshotClassName": c.name,
			"volumeSnapshotRef": map[string]any{"kind": "VolumeSnapshot", "name": snap, "namespace": ns, "uid": uid()}}
		if source != nil {
			spec["source"] = source
		}
		g.add("snapshot.storage.k8s.io", "v1", "volumesnapshotcontents", map[string]any{
			"metadata": meta, "spec": spec,
			"status": map[string]any{"snapshotHandle": handle, "restoreSize": int64(40) << 30, "readyToUse": true},
		})
	}
	preHandle := "0001-0011-openshift-storage-0000000000000001-" + uid()
	content("data", "restore-source", 0, nil, map[string]any{"snapshotHandle": preHandle}, preHandle)
	content("dev", "scratch-snap", 0, map[string]any{"deletionTimestamp": ago(1, 2).Format(time.RFC3339), "finalizers": []any{"snapshot.storage.kubernetes.io/volumesnapshotcontent-bound-protection"}}, nil, "0001-0011-openshift-storage-0000000000000001-"+uid())
	content("prod", "vmsnapshot-recreating-volume-rootdisk", 0, nil, nil, "0001-0011-openshift-storage-0000000000000001-"+uid())
	g.add("snapshot.kubevirt.io", "v1beta1", "virtualmachinesnapshotcontents", map[string]any{
		"metadata": map[string]any{"name": "vmsnapshot-content-recreating", "namespace": "prod"},
		"spec": map[string]any{"volumeBackups": []any{map[string]any{"volumeName": "rootdisk", "volumeSnapshotName": "vmsnapshot-recreating-volume-rootdisk",
			"persistentVolumeClaim": map[string]any{"metadata": map[string]any{"name": "db-01-rootdisk"}}}}},
	})
	for i, group := range []string{"groupsnapshot.storage.k8s.io", "groupsnapshot.storage.openshift.io"} {
		member := "0001-0011-openshift-storage-0000000000000001-" + uid()
		content("data", fmt.Sprintf("etl-group-member-%d", i+1), 0, nil, nil, member)
		gname := fmt.Sprintf("etl-group-%d", i+1)
		contentName := "groupsnapcontent-" + uid()
		g.add(group, "v1beta1", "volumegroupsnapshotcontents", map[string]any{
			"metadata": map[string]any{"name": contentName, "uid": uid(), "creationTimestamp": ago(24*3, 24*9).Format(time.RFC3339)},
			"spec": map[string]any{"deletionPolicy": "Delete", "driver": snapClasses[0].driver,
				"volumeGroupSnapshotRef": map[string]any{"name": gname, "namespace": "data"}},
			"status": map[string]any{"readyToUse": true, "volumeSnapshotHandlePairList": []any{map[string]any{"volumeHandle": "0001-0011-openshift-storage-0000000000000001-" + uid(), "snapshotHandle": member}}},
		})
		g.add(group, "v1beta1", "volumegroupsnapshots", map[string]any{
			"metadata": map[string]any{"name": gname, "namespace": "data", "uid": uid(), "creationTimestamp": ago(24*3, 24*9).Format(time.RFC3339)},
			"spec":     map[string]any{"source": map[string]any{"selector": map[string]any{"matchLabels": map[string]any{"app": "etl"}}}},
			"status":   map[string]any{"boundVolumeGroupSnapshotContentName": contentName, "readyToUse": true},
		})
	}
}

func hasVMSnapshotOf(vmSnaps map[string]snapshot.Object, ns, vm string) bool {
	for _, v := range vmSnaps {
		if v.Str("metadata", "namespace") == ns && v.Str("spec", "source", "name") == vm {
			return true
		}
	}
	return false
}

// gibibytes reads "50Gi" as bytes.
func gibibytes(q string) int64 {
	n, err := strconv.ParseInt(strings.TrimSuffix(q, "Gi"), 10, 64)
	if err != nil {
		panic("demo: a claim size that is not whole gibibytes: " + q)
	}
	return n << 30
}
