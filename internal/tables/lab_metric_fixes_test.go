package tables_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
	"github.com/neil1taylor/virtlens/internal/tables"
)

const (
	reasonBlock      = "block volume: the driver cannot see what the guest wrote"
	reasonNotMounted = "claim not mounted on a node"
	reasonNoSeries   = "no series for this claim"
)

// Raw objects and prometheus/m16-pvc-used.json of the lab bundle (21 November
// 2026), counted by hand with a script over the raw files: 146 claims. 94 have
// volumeMode Block (91 have a kubelet series, 32 of those with used equal to
// capacity, 3 have none); 52 have Filesystem (11 have a series; 35 are mounted
// by no pod that has not finished; 6 are mounted and have no series).
func TestABlockClaimsUsedIsNotKnownWithTheReasonAndAFilesystemClaimKeepsItsFigure(t *testing.T) {
	s := labSnapshot(t)
	pvcs := storeRows(t, "pvcs", s)
	if len(pvcs) != 146 {
		t.Fatalf("%d claims", len(pvcs))
	}
	i := func(v int64) tables.Cell { return v }

	// ns-23/obj-1946: Block, raw series 20971520 of capacity 21474836480; the driver's figure is not shown.
	want(t, "ns-23/obj-1946", pvcs["ns-23/obj-1946"], map[string]tables.Cell{"used": nil, "usedReason": reasonBlock})
	// ns-24/obj-145: Block with a series of 2147483648; the driver's figure is not shown.
	want(t, "ns-24/obj-145", pvcs["ns-24/obj-145"], map[string]tables.Cell{"used": nil, "usedReason": reasonBlock})
	// ns-24/obj-800: Block, no series: the Block reason comes first.
	want(t, "ns-24/obj-800", pvcs["ns-24/obj-800"], map[string]tables.Cell{"used": nil, "usedReason": reasonBlock})
	// Filesystem claims with a series keep it and carry no reason.
	want(t, "openshift-storage/obj-1122", pvcs["openshift-storage/obj-1122"], map[string]tables.Cell{"used": i(7426699264), "usedReason": nil})
	want(t, "kasten-io/obj-147", pvcs["kasten-io/obj-147"], map[string]tables.Cell{"used": i(3313664), "usedReason": nil})

	counts := map[string]int{}
	for id, c := range pvcs {
		reason, _ := c["usedReason"].(string)
		counts[reason]++
		if c["used"] == nil && reason == "" {
			t.Errorf("%s: used is not known and has no reason", id)
		}
		if c["used"] != nil && reason != "" {
			t.Errorf("%s: used is known and also carries the reason %q", id, reason)
		}
		if c["volumeMode"] == "Block" && c["used"] != nil {
			t.Errorf("%s: a Block claim shows used %v", id, c["used"])
		}
	}
	if counts[reasonBlock] != 94 || counts[reasonNotMounted] != 35 || counts[reasonNoSeries] != 6 || counts[""] != 11 {
		t.Errorf("reasons %v, want 94 block, 35 not mounted, 6 no series, 11 known", counts)
	}
}

// With no sample at all nothing is known, and the cell still says why.
func TestAFilesystemClaimsUsedSaysWhyWhenNoMetricsWereRead(t *testing.T) {
	s := labSnapshot(t)
	s.Metrics = nil
	c := storeRows(t, "pvcs", s)["openshift-storage/obj-1122"]
	if c["used"] != nil || c["usedReason"] != "metrics not read: see the note above the table" {
		t.Errorf("used %v reason %v", c["used"], c["usedReason"])
	}
}

func TestTheUsedColumnHelpNamesTheBlockReasonAndTheReasonColumnFollowsIt(t *testing.T) {
	tbl := storTable(t, "pvcs")
	keys := columnKeys(tbl)
	for i, k := range keys {
		if k == "used" {
			if keys[i+1] != "usedReason" {
				t.Errorf("the column after used is %q", keys[i+1])
			}
			return
		}
	}
	t.Fatal("no used column")
}

// prometheus/m15-ceph-*.json of the lab bundle (21 November 2026): pool 4, a Filesystem pool of
// ceph_pool_metadata, stored 24141 and max_avail 25599764594688, so capacity is their sum 25599764618829.
// The class ocs-storagecluster-cephfs names a file system and no pool.
func TestTheCephFSClassOfTheLabShowsItsDataPoolsFigures(t *testing.T) {
	s := labSnapshot(t)
	c := storeRows(t, "storageClasses", s)["ocs-storagecluster-cephfs"]
	i := func(v int64) tables.Cell { return v }
	want(t, "cephfs", c, map[string]tables.Cell{"used": i(24141), "free": i(25599764594688), "capacity": i(25599764618829)})
}

// Rook names the first data pool of a file system whose pool has no name
// <file system>-data0; a class that names its pool uses that pool; a class
// whose derived pool Prometheus does not hold shows nothing, never another
// pool's figures.
func TestACephFSClassWithNoPoolUsesTheFileSystemsFirstDataPoolAndOnlyIfPrometheusHoldsIt(t *testing.T) {
	const cluster = `"clusterID":"openshift-storage"`
	s := storeSnap{objs: map[string][]string{resSC: {
		sc("fs-default", cfs, "", cluster+`,"fsName":"alpha"`),
		sc("fs-named", cfs, "", cluster+`,"fsName":"alpha","pool":"alpha-ssd"`),
		sc("fs-absent", cfs, "", cluster+`,"fsName":"beta"`),
	}}}.snap(t)
	v := fakeprom.Vector
	raw := connected()
	raw["m15-ceph-stored"] = v([]string{"pool_id", "1", "100"}, []string{"pool_id", "2", "40"})
	raw["m15-ceph-max-avail"] = v([]string{"pool_id", "1", "900"}, []string{"pool_id", "2", "60"})
	raw["m15-ceph-metadata"] = v([]string{"pool_id", "1", "name", "alpha-data0", "1"}, []string{"pool_id", "2", "name", "alpha-ssd", "1"})
	s.Metrics = sampleOf(raw)
	rows := storeRows(t, "storageClasses", s)
	i := func(v int64) tables.Cell { return v }
	want(t, "fs-default", rows["fs-default"], map[string]tables.Cell{"capacity": i(1000), "used": i(100), "free": i(900)})
	want(t, "fs-named", rows["fs-named"], map[string]tables.Cell{"capacity": i(100), "used": i(40), "free": i(60)})
	want(t, "fs-absent", rows["fs-absent"], map[string]tables.Cell{"capacity": nil, "used": nil, "free": nil})
}

// The lab's DataProtectionApplication (raw object, 21 November 2026) has one
// condition: Reconciled False, reason Error, message "the server could not find
// the requested resource (post host-061.example.test)". OADP's operator sets
// Reconciled True (reason Complete) or False (reason Error) and nothing else.
func TestTheLabsDataProtectionApplicationShowsDegradedWithItsMessage(t *testing.T) {
	s := labSnapshot(t)
	c := cellsOf(t, "operators", s)["Operator/DataProtectionApplication/openshift-adp/obj-1627"]
	if c["status"] != "Degraded" {
		t.Errorf("status %v, want Degraded", c["status"])
	}
	if m, _ := c["message"].(string); !strings.HasPrefix(m, "the server could not find the requested resource") {
		t.Errorf("message %v", c["message"])
	}
}

func TestADataProtectionApplicationIsAvailableWhenReconciledAndHasNoStatusWithoutTheCondition(t *testing.T) {
	const dpa = "dataprotectionapplications.oadp.openshift.io"
	rows := catSnap{of: map[string][]string{dpa: {
		`{"metadata":{"name":"ok","namespace":"openshift-adp"},"status":{"conditions":[{"type":"Reconciled","status":"True","reason":"Complete","message":"Reconcile complete"}]}}`,
		`{"metadata":{"name":"bad","namespace":"openshift-adp"},"status":{"conditions":[{"type":"Reconciled","status":"False","reason":"Error","message":"cannot reach 10.1.2.3:6443"}]}}`,
		`{"metadata":{"name":"none","namespace":"openshift-adp"},"status":{}}`,
	}}}.rows(t, "operators")
	catWant(t, "operators", rows, map[string]map[string]tables.Cell{
		"Operator/DataProtectionApplication/openshift-adp/ok":   {"status": "Available", "message": nil},
		"Operator/DataProtectionApplication/openshift-adp/bad":  {"status": "Degraded", "message": "cannot reach [address]"},
		"Operator/DataProtectionApplication/openshift-adp/none": {"status": nil},
	})
}

// prometheus/m3-mem-used.json and m3-mem-resident.json of the lab bundle, vm-036
// (ns-23), which is configured with 4294967296 bytes: the guest's own figure is
// 557838336, the host process's resident size 1180045312, which includes the
// hypervisor's own overhead.
func TestTheHostProcessSizeIsItsOwnColumnAndNeverTheGuestsMemoryUsed(t *testing.T) {
	s := labSnapshot(t)
	i := func(v int64) tables.Cell { return v }
	c := cellsOf(t, "memory", s)["ns-23/vm-036"]
	want(t, "vm-036", c, map[string]tables.Cell{"used": i(557838336), "hostResident": i(1180045312), "usedReason": nil})
	col, ok := tableOf(t, "memory").Column("hostResident")
	if !ok || !strings.Contains(col.Label, "includes hypervisor overhead") || !strings.Contains(col.Help, "QEMU") {
		t.Errorf("host size column %+v", col)
	}
}

func TestWithoutTheGuestsOwnFigureMemoryUsedIsNotKnownAndSaysWhy(t *testing.T) {
	snap := demoSnapshot(t)
	first := firstRunning(t, "vms", snap, "name")
	ns, name := first.Cells["namespace"].(string), first.Cells["name"].(string)
	raw := connected()
	raw["m3-mem-resident"] = fakeprom.Vector([]string{"namespace", ns, "name", name, "5000"})
	snap.Metrics = sampleOf(raw)
	vm := rowCells(t, "vms", snap, func(r tables.Row) bool { return r.ID == first.ID })
	if vm["memUsage"] != nil {
		t.Errorf("the VMs table shows %v as memory used from the host's resident size", vm["memUsage"])
	}
	mem := rowCells(t, "memory", snap, func(r tables.Row) bool { return r.ID == first.ID })
	want(t, "memory", mem, map[string]tables.Cell{"used": nil, "hostResident": int64(5000),
		"usedReason": "the guest reports no memory statistics; the host process size is in the Host process size column"})
}

// Worker 001 shows 13.42 % on the lab: MemAvailable counts reclaimable page cache
// as available, which is the standard reading, so the column says so.
func TestTheNodeMemoryHelpSaysThatReclaimableCacheCountsAsAvailable(t *testing.T) {
	col, _ := tableOf(t, "nodes").Column("memUsage")
	for _, w := range []string{"MemAvailable", "MemTotal", "page cache", "reclaimable"} {
		if !strings.Contains(col.Help, w) {
			t.Errorf("the help %q does not say %q", col.Help, w)
		}
	}
}
