package tables_test

import (
	"encoding/json"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// Every figure below was summed by hand from the answers in the lab bundle's
// prometheus/ folder (the 21 November 2026 recapture), not read from the code.
// The raw value is in the comment; the cell is that value in the column's unit
// (millicores, percent, hundredths of an operation, bytes a second) rounded to a whole number.
func TestTheLabBundleMetricColumnsMatchTheRawPrometheusAnswers(t *testing.T) {
	s := labSnapshot(t)
	if s.Metrics == nil {
		t.Fatal("the lab bundle holds no metrics sample")
	}
	i := func(v int64) tables.Cell { return v }

	// vm-036 (ns-23): m1 0.0027407, m2 0.0027628, m3-used 557838336, m4 0.25926, m5 0, no IOPS.
	// vm-044 (ns-23): m1 0.024111, m2 0.0075353, m3-used 1175394304, m4 2.2741, m5 1.2407, root write IOPS 0.71481.
	// vm-001 (ns-24): m1 0.0012467, m2 0.0000036, m3-used 24330240, m4 0, m5 0.
	want(t, "vm-036", cellsOf(t, "vms", s)["ns-23/vm-036"], map[string]tables.Cell{"cpuUsage": i(3), "cpuReady": i(0), "memUsage": i(557838336), "netRx": i(0), "netTx": i(0), "iopsRead": i(0), "iopsWrite": i(0)})
	want(t, "vm-044", cellsOf(t, "vms", s)["ns-23/vm-044"], map[string]tables.Cell{"cpuUsage": i(24), "cpuReady": i(1), "memUsage": i(1175394304), "netRx": i(2), "netTx": i(1), "iopsRead": i(0), "iopsWrite": i(71)})
	want(t, "vm-001", cellsOf(t, "vms", s)["ns-24/vm-001"], map[string]tables.Cell{"cpuUsage": i(1), "cpuReady": i(0), "memUsage": i(24330240), "netRx": i(0), "netTx": i(0)})

	// The CPU and Memory tables repeat the VM's figures.
	want(t, "cpu vm-044", cellsOf(t, "cpu", s)["ns-23/vm-044"], map[string]tables.Cell{"usage": i(24), "ready": i(1)})
	want(t, "memory vm-044", cellsOf(t, "memory", s)["ns-23/vm-044"], map[string]tables.Cell{"used": i(1175394304)})

	// Drives, vm-044/root: read IOPS 0, write IOPS 0.71481 (71), write throughput 4784.36 B/s (4784),
	// write latency 1.4705 ms but under one IOPS, so not known. vm-036 has four drives
	// (cloudinit, data1, data2, root), all at 0 IOPS: IOPS 0, latency not known (NaN).
	disks := cellsOf(t, "disks", s)
	want(t, "vm-044/root", disks["ns-23/vm-044/root"], map[string]tables.Cell{"iopsRead": i(0), "iopsWrite": i(71), "throughputWrite": i(4784), "latencyWrite": nil})
	want(t, "vm-036/data1", disks["ns-23/vm-036/data1"], map[string]tables.Cell{"iopsRead": i(0), "iopsWrite": i(0), "latencyRead": nil, "latencyWrite": nil})
	want(t, "vm-001/root", disks["ns-24/vm-001/root"], map[string]tables.Cell{"iopsWrite": i(0)}) // no write

	// Interfaces: vm-036, vm-044 and vm-001 have the one default interface, vm-038 one called net0 (m4 and m5 1.6623, 2 when rounded).
	nics := cellsOf(t, "nics", s)
	want(t, "vm-044/default", nics["ns-23/vm-044/default"], map[string]tables.Cell{"rx": i(2), "tx": i(1)})
	want(t, "vm-001/default", nics["ns-24/vm-001/default"], map[string]tables.Cell{"rx": i(0), "tx": i(0)})
	want(t, "vm-038/net0", nics["ns-26/vm-038/net0"], map[string]tables.Cell{"rx": i(2), "tx": i(2)})

	// Nodes: m11 0.055676, 0.040613, 0.059346 and m12 0.134192, 0.068421, 0.082226 (workers 1, 2, 3), in
	// hundredths of a percent. The series' instance label is the node's name.
	nodes := cellsOf(t, "nodes", s)
	want(t, "worker-001", nodes["ibm-worker-001"], map[string]tables.Cell{"cpuUsage": i(557), "memUsage": i(1342)})
	want(t, "worker-002", nodes["ibm-worker-002"], map[string]tables.Cell{"cpuUsage": i(406), "memUsage": i(684)})
	want(t, "worker-003", nodes["ibm-worker-003"], map[string]tables.Cell{"cpuUsage": i(593), "memUsage": i(822)})

	// Claims: kubelet used bytes of openshift-storage/obj-1122 (a Filesystem claim, 7426699264).
	// ns-23/obj-1946 is a Block claim of vm-036 with a series of 20971520, which is the
	// driver's figure and is not shown. 102 of the 146 claims have a series, 11 of
	// them Filesystem claims, which are the only ones that show a figure.
	pvcs := storeRows(t, "pvcs", s)
	want(t, "obj-1946", pvcs["ns-23/obj-1946"], map[string]tables.Cell{"used": nil})
	want(t, "obj-1122", pvcs["openshift-storage/obj-1122"], map[string]tables.Cell{"used": i(7426699264)})
	withSeries := 0
	for _, c := range pvcs {
		if c["used"] != nil {
			withSeries++
		}
	}
	if len(pvcs) != 146 || withSeries != 11 {
		t.Errorf("%d claims, %d with a used figure; want 146 and 11", len(pvcs), withSeries)
	}

	// Ceph: pool 3 (the block pool) stored 381011767066, max_avail 25599764594688, so capacity is their sum
	// 25980776361754. The file system's class names no data pool, so it shows the figures of pool 4: stored 24141,
	// max_avail 25599764594688, capacity 25599764618829.
	classes := storeRows(t, "storageClasses", s)
	for _, id := range []string{"ocs-storagecluster-ceph-rbd", "ocs-storagecluster-ceph-rbd-virtualization"} {
		want(t, id, classes[id], map[string]tables.Cell{"used": i(381011767066), "free": i(25599764594688), "capacity": i(25980776361754)})
	}
	want(t, "cephfs", classes["ocs-storagecluster-cephfs"], map[string]tables.Cell{"used": i(24141), "free": i(25599764594688), "capacity": i(25599764618829)})
}

// The values that cannot be right, checked on every one of the 44 lab VMs:
// CPU used above the vCPUs, memory used above the guest's memory, CPU ready above
// 100 % (10000 hundredths) and IOPS in a column whose drive has no series.
func TestNoLabVMShowsAnImpossibleMetricValue(t *testing.T) {
	s := labSnapshot(t)
	rows := cellsOf(t, "vms", s)
	if len(rows) != 44 {
		t.Fatalf("%d VMs", len(rows))
	}
	for id, c := range rows {
		vcpus, _ := c["vcpus"].(int64)
		if used, _ := c["cpuUsage"].(int64); used > vcpus*1000 {
			t.Errorf("%s: cpu used %d millicores of %d vCPUs", id, used, vcpus)
		}
		if used, _ := c["memUsage"].(int64); used > c["memory"].(int64) {
			t.Errorf("%s: memory used %d of %d", id, used, c["memory"])
		}
		if r, _ := c["cpuReady"].(int64); r > 10000 {
			t.Errorf("%s: cpu ready %d", id, r)
		}
		if c["cpuUsage"] == nil || c["memUsage"] == nil || c["netRx"] == nil || c["iopsRead"] == nil {
			t.Errorf("%s: a running lab VM has series for every metric column, got %v", id, c)
		}
	}
	for id, c := range cellsOf(t, "disks", s) {
		if c["iopsRead"] == nil || c["iopsWrite"] == nil {
			t.Errorf("%s: all 89 drives have a series", id)
		}
	}
}

// The recorded answers of the lab bundle: the number of series each holds (counted
// in the raw prometheus/*.json files) and that every series carries the labels
// the query is keyed by, which is what promotes M1 to M8, M11, M12, M15 and M16
// to "seen" in docs/data-model.md.
func TestTheLabBundlesRecordedAnswersHaveTheSeriesAndLabelsTheQueriesAreKeyedBy(t *testing.T) {
	lab, err := fixtures.ReadFile("../../fixtures/lab-2026-11-21.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	if len(lab.Prometheus) != 32 {
		t.Fatalf("%d recorded answers, want 32", len(lab.Prometheus))
	}
	counts := map[string]int{"m1-cpu-used": 44, "m2-cpu-ready": 44, "m3-mem-used": 44, "m3-mem-resident": 44, "m4-net-rx": 44, "m5-net-tx": 44,
		"m6-iops-read": 89, "m6-iops-write": 89, "m7-latency-read": 89, "m7-latency-write": 89, "m8-throughput-read": 89, "m8-throughput-write": 89,
		"m16-pvc-used": 102, "m16-pvc-capacity": 102, "vmi-info": 5, "m11-node-cpu": 3, "m12-node-mem": 3,
		"m15-ceph-stored": 4, "m15-ceph-max-avail": 4, "m15-ceph-metadata": 4, "node-cpu-present": 1,
		"m10-fs-capacity": 25, "m10-fs-used": 25, "m15-ceph-health": 1, "m15-ceph-health-detail": 16, "m17-deprecated-machine-types": 30, "m18-hco-health": 1,
		"m20-kubelet-client-cert": 3, "m21-kubelet-serving-cert": 3, "m22-apiserver-client-cert": 1, "m23-retention": 1}
	// A query added to the templates after the lab was captured has no answer in the bundle: a recapture must
	// add its count above (research/2026-11-21-lab-recapture.md).
	for _, q := range metrics.Templates(metrics.Selector{}) {
		if _, held := lab.Prometheus[q.ID]; !held {
			t.Errorf("%s is not in the lab bundle: recapture the lab and add its series count to counts", q.ID)
			continue
		}
		var a struct {
			Data struct {
				Result []struct {
					Metric map[string]string `json:"metric"`
				} `json:"result"`
			} `json:"data"`
		}
		if err := json.Unmarshal(lab.Prometheus[q.ID], &a); err != nil {
			t.Errorf("%s: %v", q.ID, err)
			continue
		}
		if len(a.Data.Result) != counts[q.ID] {
			t.Errorf("%s: %d series, want %d", q.ID, len(a.Data.Result), counts[q.ID])
		}
		for _, r := range a.Data.Result {
			for _, label := range q.By {
				if _, ok := r.Metric[label]; !ok {
					t.Errorf("%s: a series has no %q label: %v", q.ID, label, r.Metric)
				}
			}
		}
	}
}
