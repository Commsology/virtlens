package tables_test

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

const pageVM = `{"metadata":{"name":"web","namespace":"prod","creationTimestamp":"2026-10-01T00:00:00Z"},
 "spec":{"runStrategy":"Always","template":{"spec":{"domain":{"cpu":{"sockets":2,"cores":4,"threads":2},"memory":{"guest":"8Gi"},
 "devices":{"disks":[{"name":"root","disk":{"bus":"virtio"}},{"name":"data","disk":{"bus":"virtio"}}],"interfaces":[{"name":"default","masquerade":{}}]}},
 "volumes":[{"name":"root","persistentVolumeClaim":{"claimName":"web-root"}},{"name":"data","persistentVolumeClaim":{"claimName":"web-data"}}],"networks":[{"name":"default","pod":{}}]}}}}`

const pageVMI = `{"metadata":{"name":"web","namespace":"prod"},
 "spec":{"domain":{"cpu":{"sockets":2,"cores":4,"threads":2},"memory":{"guest":"8Gi"},"devices":{"disks":[{"name":"root"},{"name":"data"}],"interfaces":[{"name":"default"}]}}},
 "status":{"phase":"Running","nodeName":"node-1","currentCPUTopology":{"sockets":2,"cores":4,"threads":2},"memory":{"guestCurrent":"8Gi"},
 "volumeStatus":[{"name":"root","persistentVolumeClaimInfo":{"capacity":{"storage":"20Gi"}}},{"name":"data","persistentVolumeClaimInfo":{"capacity":{"storage":"20Gi"}}}],
 "phaseTransitionTimestamps":[{"phase":"Running","phaseTransitionTimestamp":"2026-11-19T00:00:00Z"}]}}`

func pvc(name, mode string) string {
	return `{"metadata":{"name":"` + name + `","namespace":"prod"},"spec":{"volumeMode":"` + mode + `","resources":{"requests":{"storage":"20Gi"}}},"status":{"phase":"Bound","capacity":{"storage":"20Gi"}}}`
}

func pageSample(rows map[string]json.RawMessage) *metrics.Sample {
	v := fakeprom.Vector
	base := map[string]json.RawMessage{
		"vmi-info": v([]string{"namespace", "prod", "1"}), "node-cpu-present": v([]string{"1"}),
	}
	for k, x := range rows {
		base[k] = x
	}
	return metrics.FromRecorded(base, time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC))
}

func pageSnap(t *testing.T, vmi string, sample *metrics.Sample, extra map[string][]string) *snapshot.Snapshot {
	t.Helper()
	of := map[string][]string{snapshot.ResVMs: {pageVM}, snapshot.ResPVCs: {pvc("web-root", "Filesystem"), pvc("web-data", "Filesystem")}}
	if vmi != "" {
		of[snapshot.ResVMIs] = []string{vmi}
	}
	for k, x := range extra {
		of[k] = x
	}
	s := catSnap{of: of, takenAt: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)}.snapshot(t)
	s.Metrics = sample
	return s
}

func TestTheDetailGivesTheSocketsCoresAndThreadsTheCPUTableShows(t *testing.T) {
	s := pageSnap(t, pageVMI, nil, nil)
	d, ok := tables.VMDetailOf(s, "prod", "web")
	if !ok || d.Topology == nil || *d.Topology != (tables.Topology{Sockets: 2, Cores: 4, Threads: 2}) {
		t.Fatalf("%+v", d.Topology)
	}
	if d.Cells["vcpus"] != int64(16) {
		t.Errorf("vcpus %v", d.Cells["vcpus"])
	}
	cpu := cellsOf(t, "cpu", s)["prod/web"]
	if cpu["sockets"] != d.Topology.Sockets || cpu["cores"] != d.Topology.Cores || cpu["threads"] != d.Topology.Threads {
		t.Errorf("the detail and the CPU table disagree: %v", cpu)
	}
	none, _ := tables.VMDetailOf(pageSnap(t, "", nil, nil), "prod", "web")
	if none.Topology == nil {
		t.Error("a stopped VM still has the topology its spec sets")
	}
}

func TestTheDetailHasTheLatestMigrationOfThisVMWithItsDuration(t *testing.T) {
	mig := func(name, vmi, start, end string) string {
		return vmimJSON("prod", name, vmi, "", `{"phase":"Succeeded","migrationState":{"sourceNode":"node-1","targetNode":"node-2","startTimestamp":"`+start+`","endTimestamp":"`+end+`","completed":true}}`)
	}
	s := pageSnap(t, pageVMI, nil, map[string][]string{cVMIMs: {
		mig("old", "web", "2026-11-18T08:00:00Z", "2026-11-18T08:00:10Z"),
		mig("new", "web", "2026-11-19T08:00:00Z", "2026-11-19T08:00:40Z"),
		mig("other", "db", "2026-11-19T08:30:00Z", "2026-11-19T08:30:05Z"),
	}})
	d, _ := tables.VMDetailOf(s, "prod", "web")
	m := d.LastMigration
	if m == nil || m["name"] != "new" || m["duration"] != int64(40) || m["sourceNode"] != "node-1" || m["targetNode"] != "node-2" {
		t.Fatalf("%v", m)
	}
	rows := cellsOf(t, "migrations", s)
	if rows["prod/new"]["duration"] != m["duration"] {
		t.Error("the detail's duration is not the migrations table's")
	}
	if d, _ := tables.VMDetailOf(pageSnap(t, pageVMI, nil, nil), "prod", "web"); d.LastMigration != nil {
		t.Errorf("a VM never migrated has no last migration: %v", d.LastMigration)
	}
}

func TestTheDetailListsOnlyThisVMsSnapshotsWithTheSnapshotsTablesCells(t *testing.T) {
	snap := func(name, vm string) string {
		return `{"metadata":{"name":"` + name + `","namespace":"prod","creationTimestamp":"2026-11-10T00:00:00Z"},"spec":{"source":{"apiGroup":"kubevirt.io","kind":"VirtualMachine","name":"` + vm + `"}},"status":{"phase":"Succeeded","readyToUse":true}}`
	}
	s := pageSnap(t, pageVMI, nil, map[string][]string{snapshot.ResVMSnapshots: {snap("s1", "web"), snap("s2", "db")}})
	d, _ := tables.VMDetailOf(s, "prod", "web")
	if len(d.Snapshots) != 1 || d.Snapshots[0]["name"] != "s1" || d.Snapshots[0]["phase"] != "Succeeded" {
		t.Fatalf("%v", d.Snapshots)
	}
	if want := cellsOf(t, "snapshots", s)["VMSnapshot/prod/s1"]; d.Snapshots[0]["age"] != want["age"] || d.Snapshots[0]["ready"] != want["ready"] {
		t.Errorf("detail %v, table %v", d.Snapshots[0], want)
	}
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestDialsAreTheTableFiguresInTheirUnitsWithTheCapacityTheyAreAgainst(t *testing.T) {
	v := fakeprom.Vector
	sample := pageSample(map[string]json.RawMessage{
		"m1-cpu-used":     v([]string{"namespace", "prod", "name", "web", "1.5"}),
		"m2-cpu-ready":    v([]string{"namespace", "prod", "name", "web", "0.25"}),
		"m3-mem-used":     v([]string{"namespace", "prod", "name", "web", "4294967296"}),
		"m4-net-rx":       v([]string{"namespace", "prod", "name", "web", "interface", "default", "1000"}),
		"m5-net-tx":       v([]string{"namespace", "prod", "name", "web", "interface", "default", "500"}),
		"m6-iops-read":    v([]string{"namespace", "prod", "name", "web", "drive", "root", "30"}, []string{"namespace", "prod", "name", "web", "drive", "data", "10"}),
		"m6-iops-write":   v([]string{"namespace", "prod", "name", "web", "drive", "root", "2"}, []string{"namespace", "prod", "name", "web", "drive", "data", "0.5"}),
		"m7-latency-read": v([]string{"namespace", "prod", "name", "web", "drive", "root", "2"}, []string{"namespace", "prod", "name", "web", "drive", "data", "10"}),
		// Write: root has 2 IOPS at 5 ms; data has 0.5 IOPS (under one, so left out).
		"m7-latency-write": v([]string{"namespace", "prod", "name", "web", "drive", "root", "5"}, []string{"namespace", "prod", "name", "web", "drive", "data", "99"}),
		"m16-pvc-used": v([]string{"namespace", "prod", "persistentvolumeclaim", "web-root", "10737418240"},
			[]string{"namespace", "prod", "persistentvolumeclaim", "web-data", "5368709120"}),
	})
	d, ok := tables.VMDialsOf(pageSnap(t, pageVMI, sample, nil), "prod", "web")
	if !ok {
		t.Fatal("no dials")
	}
	chk := func(name string, got tables.Dial, value float64, max *float64) {
		t.Helper()
		if got.Value == nil || !near(*got.Value, value) {
			t.Errorf("%s: %+v, want %v", name, got, value)
			return
		}
		if (max == nil) != (got.Max == nil) || max != nil && !near(*got.Max, *max) {
			t.Errorf("%s: max %v, want %v", name, got.Max, max)
		}
	}
	f := func(x float64) *float64 { return &x }
	chk("cpu", d.CPU, 1.5, f(16))
	chk("cpu ready", d.CPUReady, 0.25, nil)
	chk("memory", d.Memory, 4294967296, f(8*1024*1024*1024))
	// 10 + 5 GiB used of the VM's 40 GiB provisioned (two 20 GiB claims).
	chk("storage", d.Storage, 15*1024*1024*1024, f(40*1024*1024*1024))
	chk("net rx", d.NetRx, 1000, nil)
	chk("net tx", d.NetTx, 500, nil)
	chk("iops read", d.IOPSRead, 40, nil)
	chk("iops write", d.IOPSWrite, 2.5, nil)
	// Read latency is weighted by IOPS: (2*30 + 10*10) / 40 = 4 ms.
	chk("latency read", d.LatencyRead, 4, nil)
	chk("latency write", d.LatencyWrite, 5, nil)
	if d.CPU.Unit != "cores" || d.Memory.Unit != "bytes" || d.CPUReady.Unit != "percent" || d.LatencyRead.Unit != "ms" {
		t.Errorf("units %q %q %q %q", d.CPU.Unit, d.Memory.Unit, d.CPUReady.Unit, d.LatencyRead.Unit)
	}
}

func TestADialWithNoFigureSaysWhyAndIsNeverZero(t *testing.T) {
	v := fakeprom.Vector
	partial := pageSample(map[string]json.RawMessage{
		"m1-cpu-used": v([]string{"namespace", "prod", "name", "web", "1"}),
		// Only one of the two claims has a figure: a partial sum would read as the whole.
		"m16-pvc-used": v([]string{"namespace", "prod", "persistentvolumeclaim", "web-root", "1"}),
	})
	d, _ := tables.VMDialsOf(pageSnap(t, pageVMI, partial, nil), "prod", "web")
	for name, dial := range map[string]tables.Dial{"memory": d.Memory, "storage": d.Storage, "net rx": d.NetRx, "iops read": d.IOPSRead, "latency read": d.LatencyRead, "cpu ready": d.CPUReady} {
		if dial.Value != nil || dial.Reason == "" {
			t.Errorf("%s: %+v", name, dial)
		}
	}
	if !strings.Contains(d.Storage.Reason, "every claim") {
		t.Errorf("storage: %q", d.Storage.Reason)
	}
	if d.CPU.Value == nil {
		t.Error("the one figure there is is missing")
	}

	stopped, _ := tables.VMDialsOf(pageSnap(t, "", partial, nil), "prod", "web")
	if stopped.Running || stopped.CPU.Value != nil || !strings.Contains(stopped.CPU.Reason, "not running") {
		t.Errorf("a stopped VM: %+v", stopped.CPU)
	}

	loading, _ := tables.VMDialsOf(pageSnap(t, pageVMI, metrics.NewLoading(), nil), "prod", "web")
	if loading.CPU.Value != nil || !strings.Contains(loading.CPU.Reason, "loading") {
		t.Errorf("loading: %+v", loading.CPU)
	}
	down, _ := tables.VMDialsOf(pageSnap(t, pageVMI, metrics.NewUnreachable("Prometheus did not answer in time."), nil), "prod", "web")
	if down.CPU.Value != nil || !strings.Contains(down.CPU.Reason, "did not answer") {
		t.Errorf("unreachable: %+v", down.CPU)
	}
	none, _ := tables.VMDialsOf(pageSnap(t, pageVMI, nil, nil), "prod", "web")
	if none.CPU.Value != nil || none.CPU.Reason == "" {
		t.Errorf("no sample: %+v", none.CPU)
	}
	if _, ok := tables.VMDialsOf(pageSnap(t, pageVMI, partial, nil), "prod", "nope"); ok {
		t.Error("dials for a VM that is not there")
	}
}

func TestABlockClaimGivesNoStorageUsedFigureNotAFullDisk(t *testing.T) {
	v := fakeprom.Vector
	sample := pageSample(map[string]json.RawMessage{
		"m16-pvc-used": v([]string{"namespace", "prod", "persistentvolumeclaim", "web-root", "20"}, []string{"namespace", "prod", "persistentvolumeclaim", "web-data", "5"}),
	})
	s := pageSnap(t, pageVMI, sample, map[string][]string{snapshot.ResPVCs: {pvc("web-root", "Block"), pvc("web-data", "Filesystem")}})
	d, _ := tables.VMDialsOf(s, "prod", "web")
	if d.Storage.Value != nil || !strings.Contains(d.Storage.Reason, "block") {
		t.Errorf("%+v", d.Storage)
	}
}

func TestStorageDialUsedAndMaximumCoverTheSameDisks(t *testing.T) {
	// The VMs table's Provisioned storage adds every disk: two 20 GiB claims and a 5 GiB empty disk
	// make 45 GiB. The kubelet reports used space for claims only, so the dial's maximum is the claims'
	// 40 GiB and a note says what it leaves out.
	vm := strings.Replace(pageVM, `{"name":"data","persistentVolumeClaim":{"claimName":"web-data"}}]`, `{"name":"data","persistentVolumeClaim":{"claimName":"web-data"}},{"name":"scratch","emptyDisk":{"capacity":"5Gi"}},{"name":"os","containerDisk":{"image":"quay.io/x/y"}}]`, 1)
	v := fakeprom.Vector
	sample := pageSample(map[string]json.RawMessage{
		"m16-pvc-used": v([]string{"namespace", "prod", "persistentvolumeclaim", "web-root", "10737418240"}, []string{"namespace", "prod", "persistentvolumeclaim", "web-data", "5368709120"}),
	})
	s := pageSnap(t, pageVMI, sample, map[string][]string{snapshot.ResVMs: {vm}})
	d, _ := tables.VMDialsOf(s, "prod", "web")
	const gib = 1024 * 1024 * 1024
	if d.Storage.Value == nil || *d.Storage.Value != 15*gib || d.Storage.Max == nil || *d.Storage.Max != 40*gib {
		t.Fatalf("%+v", d.Storage)
	}
	if !strings.Contains(d.Storage.Note, "emptyDisk") || !strings.Contains(d.Storage.Note, "container image") {
		t.Errorf("note %q", d.Storage.Note)
	}
	if det, _ := tables.VMDetailOf(s, "prod", "web"); det.Cells["storage"] == nil || *d.Storage.Max == float64(det.Cells["storage"].(int64)) {
		t.Errorf("the table's total %v should be larger than the claims' %v here", det.Cells["storage"], *d.Storage.Max)
	}

	// With claims only, the maximum is the table's own figure and there is no note.
	plain := pageSnap(t, pageVMI, sample, nil)
	pd, _ := tables.VMDialsOf(plain, "prod", "web")
	cell := cellsOf(t, "vms", plain)["prod/web"]["storage"]
	if pd.Storage.Max == nil || int64(*pd.Storage.Max) != cell || pd.Storage.Note != "" {
		t.Errorf("%+v vs table %v", pd.Storage, cell)
	}
}

func TestAClaimNamedInTwoVolumesCountsOnceInTheStorageDial(t *testing.T) {
	vm := strings.Replace(pageVM, `{"name":"data","persistentVolumeClaim":{"claimName":"web-data"}}]`, `{"name":"data","persistentVolumeClaim":{"claimName":"web-root"}}]`, 1)
	v := fakeprom.Vector
	sample := pageSample(map[string]json.RawMessage{
		"m16-pvc-used": v([]string{"namespace", "prod", "persistentvolumeclaim", "web-root", "10737418240"}),
	})
	s := pageSnap(t, pageVMI, sample, map[string][]string{snapshot.ResVMs: {vm}})
	d, _ := tables.VMDialsOf(s, "prod", "web")
	const gib = 1024 * 1024 * 1024
	if d.Storage.Value == nil || *d.Storage.Value != 10*gib || d.Storage.Max == nil || *d.Storage.Max != 20*gib {
		t.Fatalf("one claim of 20 GiB with 10 GiB used: %+v", d.Storage)
	}
}
