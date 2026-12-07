package tables_test

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// metricColumns are the columns T14 fills, by table.
var metricColumns = map[string][]string{
	"vms":            {"cpuUsage", "cpuReady", "memUsage", "netRx", "netTx", "iopsRead", "iopsWrite"},
	"nodes":          {"cpuUsage", "memUsage"},
	"disks":          {"iopsRead", "iopsWrite", "latencyRead", "latencyWrite", "throughputRead", "throughputWrite"},
	"nics":           {"rx", "tx"},
	"cpu":            {"usage", "ready"},
	"memory":         {"used", "hostResident"},
	"pvcs":           {"used"},
	"storageClasses": {"capacity", "used", "free"},
}

func demoSnapshot(t *testing.T) *snapshot.Snapshot {
	t.Helper()
	b, err := fixtures.ReadFile("../../fixtures/demo/demo.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	return b.Snapshot()
}

func sampleOf(raw map[string]json.RawMessage) *metrics.Sample {
	return metrics.FromRecorded(raw, time.Unix(1700000000, 0))
}

// connected is a sample whose check series are present and which holds nothing else.
func connected() map[string]json.RawMessage {
	return map[string]json.RawMessage{
		"vmi-info":         fakeprom.Vector([]string{"namespace", "x", "1"}),
		"node-cpu-present": fakeprom.Vector([]string{"1"}),
	}
}

func TestEveryMetricColumnExistsAndIsNotKnownWhenThereIsNoSampleOrNoSeries(t *testing.T) {
	for id, cols := range metricColumns {
		tbl := tableOf(t, id)
		for _, key := range cols {
			if _, ok := tbl.Column(key); !ok {
				t.Errorf("%s has no column %s", id, key)
			}
		}
		for name, s := range map[string]*metrics.Sample{
			"no sample":            nil,
			"connected, no series": sampleOf(connected()),
			"unreachable":          metrics.NewUnreachable("down"),
		} {
			snap := demoSnapshot(t)
			snap.Metrics = s
			rows := tbl.Rows(snap)
			if len(rows) == 0 {
				t.Fatalf("%s has no demo rows", id)
			}
			for _, row := range rows {
				for _, key := range cols {
					if c, present := row.Cells[key]; !present || c != nil {
						t.Fatalf("%s/%s %s: %s = %#v, want not known (nil), never 0", name, id, row.ID, key, c)
					}
				}
			}
		}
	}
}

func TestMetricColumnsHaveTheTypesAndHelpTheDataModelGives(t *testing.T) {
	types := map[string]map[string]tables.ColType{
		"vms":            {"cpuUsage": tables.TypeCores, "cpuReady": tables.TypeRatio, "memUsage": tables.TypeBytes, "netRx": tables.TypeBytes, "netTx": tables.TypeBytes, "iopsRead": tables.TypeRatio, "iopsWrite": tables.TypeRatio},
		"nodes":          {"cpuUsage": tables.TypeRatio, "memUsage": tables.TypeRatio},
		"disks":          {"iopsRead": tables.TypeRatio, "latencyRead": tables.TypeRatio, "throughputRead": tables.TypeBytes},
		"nics":           {"rx": tables.TypeBytes, "tx": tables.TypeBytes},
		"cpu":            {"usage": tables.TypeCores, "ready": tables.TypeRatio},
		"memory":         {"used": tables.TypeBytes},
		"pvcs":           {"used": tables.TypeBytes},
		"storageClasses": {"capacity": tables.TypeBytes, "used": tables.TypeBytes, "free": tables.TypeBytes},
	}
	for id, m := range types {
		for key, typ := range m {
			c, _ := tableOf(t, id).Column(key)
			if c.Type != typ || c.Help == "" || c.Label == "" || c.Filter != tables.FilterRange || !c.Sort {
				t.Errorf("%s.%s: %+v", id, key, c)
			}
		}
	}
	for id, visible := range map[string][]string{
		"vms":   {"cpuUsage", "memUsage"},
		"cpu":   {"usage", "ready"},
		"disks": {"iopsRead", "iopsWrite"},
	} {
		got := visibleKeys(tableOf(t, id))
		for _, k := range visible {
			found := false
			for _, g := range got {
				found = found || g == k
			}
			if !found {
				t.Errorf("%s: %s is not visible by default", id, k)
			}
		}
	}
	if c, _ := tableOf(t, "vms").Column("cpuReady"); !strings.Contains(c.Help, "run queue") && !strings.Contains(c.Help, "run-queue") {
		t.Errorf("the CPU ready help must say what the figure is: %q", c.Help)
	}
}

// firstRunning is the first row of the table whose VM has a running instance:
// a stopped VM never shows a figure, whatever Prometheus still remembers.
func firstRunning(t *testing.T, tbl string, snap *snapshot.Snapshot, vmKey string) tables.Row {
	t.Helper()
	for _, r := range tableOf(t, tbl).Rows(snap) {
		if snap.VMI(r.Cells["namespace"].(string), r.Cells[vmKey].(string)) != nil {
			return r
		}
	}
	t.Fatalf("no row of %s has a running VM", tbl)
	return tables.Row{}
}

func rowCells(t *testing.T, tbl string, s *snapshot.Snapshot, key func(tables.Row) bool) map[string]tables.Cell {
	t.Helper()
	for _, r := range tableOf(t, tbl).Rows(s) {
		if key(r) {
			return r.Cells
		}
	}
	t.Fatalf("no matching row in %s", tbl)
	return nil
}

func TestTheVMsCPUAndMemoryTablesTakeTheirValuesFromTheSamplesSeries(t *testing.T) {
	snap := demoSnapshot(t)
	first := firstRunning(t, "vms", snap, "name")
	ns, name := first.Cells["namespace"].(string), first.Cells["name"].(string)
	v := fakeprom.Vector
	raw := connected()
	raw["m1-cpu-used"] = v([]string{"namespace", ns, "name", name, "0.25"})
	raw["m2-cpu-ready"] = v([]string{"namespace", ns, "name", name, "1.5"})
	raw["m3-mem-used"] = v([]string{"namespace", ns, "name", name, "1073741824"})
	ifaces, drives := devicesOf(snap, ns, name)
	var rx, tx, rd, wr [][]string
	for i, n := range ifaces {
		rx = append(rx, []string{"namespace", ns, "name", name, "interface", n, []string{"1000", "24.4", "0"}[i%3]})
		tx = append(tx, []string{"namespace", ns, "name", name, "interface", n, "7"})
	}
	for _, n := range drives {
		rd = append(rd, []string{"namespace", ns, "name", name, "drive", n, "50"})
		wr = append(wr, []string{"namespace", ns, "name", name, "drive", n, "0"})
	}
	raw["m4-net-rx"], raw["m5-net-tx"], raw["m6-iops-read"], raw["m6-iops-write"] = v(rx...), v(tx...), v(rd...), v(wr...)
	wantRx := 0.0
	for i := range ifaces {
		wantRx += []float64{1000, 24.4, 0}[i%3]
	}
	snap.Metrics = sampleOf(raw)
	same := func(r tables.Row) bool { return r.ID == first.ID }
	want(t, "vms", rowCells(t, "vms", snap, same), map[string]tables.Cell{
		"cpuUsage": int64(250), "cpuReady": int64(150), "memUsage": int64(1073741824),
		"netRx": int64(math.Round(wantRx)), "netTx": int64(7 * len(ifaces)), "iopsRead": int64(5000 * len(drives)), "iopsWrite": int64(0),
	})
	want(t, "cpu", rowCells(t, "cpu", snap, func(r tables.Row) bool { return r.ID == first.ID }), map[string]tables.Cell{"usage": int64(250), "ready": int64(150)})
	want(t, "memory", rowCells(t, "memory", snap, func(r tables.Row) bool { return r.ID == first.ID }), map[string]tables.Cell{"used": int64(1073741824)})
	// Every other VM has no series and stays not known.
	for _, r := range tableOf(t, "vms").Rows(snap) {
		if r.ID != first.ID && r.Cells["cpuUsage"] != nil {
			t.Fatalf("%s has a CPU value without a series", r.ID)
		}
	}
}

func TestDiskAndNICRowsTakeTheirValuesByDriveAndInterfaceName(t *testing.T) {
	snap := demoSnapshot(t)
	disk := firstRunning(t, "disks", snap, "vm")
	nic := firstRunning(t, "nics", snap, "vm")
	dns, dvm, dname := disk.Cells["namespace"].(string), disk.Cells["vm"].(string), disk.Cells["disk"].(string)
	nns, nvm, nname := nic.Cells["namespace"].(string), nic.Cells["vm"].(string), nic.Cells["name"].(string)
	v := fakeprom.Vector
	raw := connected()
	k := []string{"namespace", dns, "name", dvm, "drive", dname}
	with := func(val string) []string { return append(append([]string{}, k...), val) }
	raw["m6-iops-read"] = v(with("50"))
	raw["m6-iops-write"] = v(with("0.5"))
	raw["m7-latency-read"] = v(with("2.5"))
	raw["m7-latency-write"] = v(with("9"))
	raw["m8-throughput-read"] = v(with("4096"))
	raw["m8-throughput-write"] = v(with("0"))
	raw["m4-net-rx"] = v([]string{"namespace", nns, "name", nvm, "interface", nname, "300"})
	raw["m5-net-tx"] = v([]string{"namespace", nns, "name", nvm, "interface", "another", "5"})
	snap.Metrics = sampleOf(raw)
	want(t, "disk", rowCells(t, "disks", snap, func(r tables.Row) bool { return r.ID == disk.ID }), map[string]tables.Cell{
		"iopsRead": int64(5000), "iopsWrite": int64(50), "latencyRead": int64(250),
		"latencyWrite":   nil, // 0.5 IOPS is under 1, so the write latency is not known
		"throughputRead": int64(4096), "throughputWrite": int64(0),
	})
	want(t, "nic", rowCells(t, "nics", snap, func(r tables.Row) bool { return r.ID == nic.ID }), map[string]tables.Cell{"rx": int64(300), "tx": nil})
}

func TestNodeRowsTakeTheirPercentagesByNodeNameOrAddress(t *testing.T) {
	snap := demoSnapshot(t)
	rows := tableOf(t, "nodes").Rows(snap)
	n0, n1 := rows[0].Cells["name"].(string), rows[1].Cells["name"].(string)
	v := fakeprom.Vector
	raw := connected()
	raw["m11-node-cpu"] = v([]string{"instance", n0, "0.3725"}, []string{"instance", n1 + ":9100", "0.5"})
	raw["m12-node-mem"] = v([]string{"instance", n0, "0.6"})
	snap.Metrics = sampleOf(raw)
	want(t, "node0", rowCells(t, "nodes", snap, func(r tables.Row) bool { return r.Cells["name"] == n0 }), map[string]tables.Cell{"cpuUsage": int64(3725), "memUsage": int64(6000)})
	want(t, "node1", rowCells(t, "nodes", snap, func(r tables.Row) bool { return r.Cells["name"] == n1 }), map[string]tables.Cell{"cpuUsage": int64(5000), "memUsage": nil})
}

func TestAPVCsUsedBytesAreTheKubeletsFigureForThatClaim(t *testing.T) {
	snap := demoSnapshot(t)
	var p tables.Row
	for _, r := range tableOf(t, "pvcs").Rows(snap) {
		if r.Cells["volumeMode"] != "Block" { // a Block claim's used is never the kubelet's figure
			p = r
			break
		}
	}
	snap.Metrics = sampleOf(withSeries(connected(), "m16-pvc-used",
		fakeprom.Vector([]string{"namespace", p.Cells["namespace"].(string), "persistentvolumeclaim", p.Cells["name"].(string), "5000"})))
	want(t, "pvc", rowCells(t, "pvcs", snap, func(r tables.Row) bool { return r.ID == p.ID }), map[string]tables.Cell{"used": int64(5000)})
}

func withSeries(m map[string]json.RawMessage, id string, raw json.RawMessage) map[string]json.RawMessage {
	m[id] = raw
	return m
}

func TestACephClassGetsItsPoolsCapacityUsedAndFree(t *testing.T) {
	snap := demoSnapshot(t)
	var pool string
	var classes []string
	for _, r := range tableOf(t, "storageClasses").Rows(snap) {
		if p, ok := r.Cells["pool"].(string); ok && strings.HasSuffix(p, "/ocs-storagecluster-cephblockpool") {
			pool = p[strings.LastIndex(p, "/")+1:]
			classes = append(classes, r.ID)
		}
	}
	if len(classes) < 2 {
		t.Fatalf("the demo should hold two classes on one pool, found %v", classes)
	}
	v := fakeprom.Vector
	raw := connected()
	raw["m15-ceph-stored"] = v([]string{"pool_id", "1", "300"})
	raw["m15-ceph-max-avail"] = v([]string{"pool_id", "1", "700"})
	raw["m15-ceph-metadata"] = v([]string{"pool_id", "1", "name", pool, "1"})
	snap.Metrics = sampleOf(raw)
	for _, id := range classes {
		want(t, id, rowCells(t, "storageClasses", snap, func(r tables.Row) bool { return r.ID == id }),
			map[string]tables.Cell{"capacity": int64(1000), "used": int64(300), "free": int64(700)})
	}
	for _, r := range tableOf(t, "storageClasses").Rows(snap) {
		if p, _ := r.Cells["pool"].(string); !strings.HasSuffix(p, "/"+pool) && (r.Cells["capacity"] != nil || r.Cells["used"] != nil) {
			t.Errorf("%s got pool figures without being on the pool", r.ID)
		}
	}
}

func TestATableSaysWhyItsMetricColumnsAreEmptyWhenPrometheusIsDownOrEmpty(t *testing.T) {
	snap := demoSnapshot(t)
	for id := range metricColumns {
		tbl := tableOf(t, id)
		snap.Metrics = nil
		if m := tbl.State(snap).Message; strings.Contains(m, "Prometheus") {
			t.Errorf("%s: a snapshot with no sample says %q", id, m)
		}
		snap.Metrics = sampleOf(connected())
		if m := tbl.State(snap).Message; strings.Contains(m, "Prometheus") {
			t.Errorf("%s: a connected sample says %q", id, m)
		}
		snap.Metrics = metrics.NewUnreachable("The monitoring route was not found.")
		st := tbl.State(snap)
		if !strings.Contains(st.Message, "Prometheus") || !strings.Contains(st.Message, "The monitoring route was not found.") || st.Kind == tables.StateRefused {
			t.Errorf("%s unreachable: %q (%s)", id, st.Message, st.Kind)
		}
		snap.Metrics = sampleOf(map[string]json.RawMessage{"vmi-info": fakeprom.Vector(), "node-cpu-present": fakeprom.Vector([]string{"1"})})
		if m := tbl.State(snap).Message; !strings.Contains(m, "no data") {
			t.Errorf("%s no data: %q", id, m)
		}
	}
}

func TestTablesWithoutMetricColumnsSayNothingAboutPrometheus(t *testing.T) {
	snap := demoSnapshot(t)
	snap.Metrics = metrics.NewUnreachable("down")
	for _, tbl := range tables.All() {
		if _, has := metricColumns[tbl.ID]; has {
			continue
		}
		if tbl.ID == "findings" || tbl.ID == "partitions" || tbl.ID == "certificates" {
			continue // several health checks read the metrics, and its note says when they could not; the Guest file systems table falls back to them; the kubelets' and API server's certificate dates come from them
		}
		if strings.Contains(tbl.State(snap).Message, "Prometheus") {
			t.Errorf("%s mentions Prometheus", tbl.ID)
		}
	}
}

// A series with no node label can be matched by an address. Not what ROVS does
// (its instance label is the node name, see the next test) but what a plain
// node exporter scrape gives.
func TestANodeIsMatchedToItsSeriesByItsInternalIPFromTheInstanceLabel(t *testing.T) {
	node := func(name, ip string) snapshot.Object {
		return snapshot.Object{"metadata": map[string]any{"name": name},
			"status": map[string]any{"addresses": []any{map[string]any{"type": "InternalIP", "address": ip}}}}
	}
	snap := &snapshot.Snapshot{Objects: map[string][]snapshot.Object{snapshot.ResNodes: {node("wkr-a", "10.240.0.5"), node("wkr-b", "10.240.0.6")}}}
	raw := connected()
	raw["m11-node-cpu"] = fakeprom.Vector([]string{"instance", "10.240.0.5:9100", "namespace", "openshift-monitoring", "pod", "node-exporter-x", "0.4"})
	raw["m12-node-mem"] = fakeprom.Vector([]string{"instance", "10.240.0.6:9100", "0.25"})
	snap.Metrics = sampleOf(raw)
	rows := tableOf(t, "nodes").Rows(snap)
	byName := map[string]map[string]tables.Cell{}
	for _, r := range rows {
		byName[r.Cells["name"].(string)] = r.Cells
	}
	want(t, "wkr-a", byName["wkr-a"], map[string]tables.Cell{"cpuUsage": int64(4000), "memUsage": nil})
	want(t, "wkr-b", byName["wkr-b"], map[string]tables.Cell{"cpuUsage": nil, "memUsage": int64(2500)})
}

// ceph_pool_stored has pool_id and managedBy and no pool name: the name comes
// from ceph_pool_metadata on pool_id.
func TestACephPoolsNameComesFromTheMetadataSeriesNotFromTheStoredSeries(t *testing.T) {
	v := fakeprom.Vector
	s := sampleOf(map[string]json.RawMessage{
		"m15-ceph-stored":    v([]string{"pool_id", "1", "managedBy", "ocs", "300"}, []string{"pool_id", "2", "managedBy", "ocs", "40"}),
		"m15-ceph-max-avail": v([]string{"pool_id", "1", "managedBy", "ocs", "700"}, []string{"pool_id", "2", "managedBy", "ocs", "60"}),
		"m15-ceph-metadata":  v([]string{"pool_id", "2", "name", "other-pool", "1"}, []string{"pool_id", "1", "name", "my-pool", "1"}),
	})
	if st, av, ok := s.CephPool("my-pool"); !ok || st != 300 || av != 700 {
		t.Errorf("my-pool: %v %v %v", st, av, ok)
	}
	if _, _, ok := s.CephPool("1"); ok {
		t.Error("a pool id was taken for a pool name")
	}
}

// devicesOf are the interfaces and drives a running VM has, as its instance
// lists them: an instance that lists no interface has the default pod network.
func devicesOf(snap *snapshot.Snapshot, ns, name string) (ifaces, drives []string) {
	list := func(path ...string) (out []string) {
		for _, o := range snap.VMI(ns, name).List(append([]string{"spec", "domain", "devices"}, path...)...) {
			out = append(out, o.Str("name"))
		}
		if len(out) == 0 {
			for _, o := range snap.VM(ns, name).List(append([]string{"spec", "template", "spec", "domain", "devices"}, path...)...) {
				out = append(out, o.Str("name"))
			}
		}
		return out
	}
	ifaces, drives = list("interfaces"), list("disks")
	if len(ifaces) == 0 {
		ifaces = []string{"default"}
	}
	return ifaces, drives
}

func TestAVMTotalOfNetworkAndIOPSIsNotKnownWhenOneInterfaceOrDriveHasNoSeries(t *testing.T) {
	snap := demoSnapshot(t)
	var first tables.Row
	var ns, name string
	var ifaces, drives []string
	for _, r := range tableOf(t, "vms").Rows(snap) {
		n, m := r.Cells["namespace"].(string), r.Cells["name"].(string)
		if snap.VMI(n, m) == nil {
			continue
		}
		if i, d := devicesOf(snap, n, m); len(d) >= 2 {
			first, ns, name, ifaces, drives = r, n, m, i, d
			break
		}
	}
	if name == "" {
		t.Fatal("no running demo VM lists two drives")
	}
	v := fakeprom.Vector
	raw := connected()
	var rx, rd [][]string
	for _, n := range ifaces[1:] { // the first interface has no series
		rx = append(rx, []string{"namespace", ns, "name", name, "interface", n, "100"})
	}
	for _, n := range drives[1:] { // the first drive has no series
		rd = append(rd, []string{"namespace", ns, "name", name, "drive", n, "10"})
	}
	raw["m4-net-rx"], raw["m6-iops-read"] = v(rx...), v(rd...)
	snap.Metrics = sampleOf(raw)
	want(t, "vm", rowCells(t, "vms", snap, func(r tables.Row) bool { return r.ID == first.ID }), map[string]tables.Cell{"netRx": nil, "iopsRead": nil})
}

func TestTheMemoryUsedHelpNamesTheGuestsTotalAndWhatIsAvailable(t *testing.T) {
	for _, tbl := range []string{"vms", "memory"} {
		key := map[string]string{"vms": "memUsage", "memory": "used"}[tbl]
		c, _ := tableOf(t, tbl).Column(key)
		if strings.Contains(c.Help, "total minus available") || !strings.Contains(c.Help, "MemAvailable") {
			t.Errorf("%s: %q", tbl, c.Help)
		}
	}
}

func TestALoadingSampleSaysSoInEveryTableWithMetricColumns(t *testing.T) {
	snap := demoSnapshot(t)
	snap.Metrics = metrics.NewLoading()
	for id := range metricColumns {
		if m := tableOf(t, id).State(snap).Message; !strings.Contains(m, "loading") {
			t.Errorf("%s: %q", id, m)
		}
	}
}

// A custom Ceph pool's name is in the class's parameters and in the metadata
// series; sanitising must give both the same fake, or the join finds nothing.
func TestACustomCephPoolNameStillJoinsTheStorageClassToItsPoolAfterSanitising(t *testing.T) {
	class := snapshot.Object{"metadata": map[string]any{"name": "acme-fast"}, "provisioner": "openshift-storage.rbd.csi.ceph.com",
		"parameters": map[string]any{"clusterID": "openshift-storage", "pool": "acme-fast-pool"}}
	b := &fixtures.Bundle{
		Meta:  fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "acme", FullRead: true, CapturedAt: time.Unix(1700000000, 0)},
		Lists: []fixtures.List{{Group: "storage.k8s.io", Version: "v1", Resource: "storageclasses", Items: []snapshot.Object{class}}},
		Prometheus: map[string]json.RawMessage{
			"m15-ceph-stored":    fakeprom.Vector([]string{"pool_id", "7", "managedBy", "ocs", "300"}),
			"m15-ceph-max-avail": fakeprom.Vector([]string{"pool_id", "7", "managedBy", "ocs", "700"}),
			"m15-ceph-metadata":  fakeprom.Vector([]string{"pool_id", "7", "name", "acme-fast-pool", "1"}),
		},
	}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "acme"})
	if err != nil {
		t.Fatal(err)
	}
	snap := out.Snapshot()
	rows := tableOf(t, "storageClasses").Rows(snap)
	if len(rows) != 1 {
		t.Fatalf("%d rows", len(rows))
	}
	if strings.Contains(fmtCell(rows[0].Cells["pool"]), "acme") {
		t.Fatalf("the pool name survived sanitising: %v", rows[0].Cells["pool"])
	}
	want(t, "class", rows[0].Cells, map[string]tables.Cell{"capacity": int64(1000), "used": int64(300), "free": int64(700)})
}

func fmtCell(c tables.Cell) string { s, _ := c.(string); return s }

// Tested on example-cluster, 20 November 2026: on ROVS the node-exporter
// instance label is the node's name, with no port. A name with a port, the
// node's address with a port and an IPv4-mapped IPv6 address match as well, and
// the name wins over an address.
func TestANodeIsMatchedByItsNameFirstThenByItsAddress(t *testing.T) {
	node := func(name, ip string) snapshot.Object {
		return snapshot.Object{"metadata": map[string]any{"name": name},
			"status": map[string]any{"addresses": []any{map[string]any{"type": "InternalIP", "address": ip}}}}
	}
	snap := &snapshot.Snapshot{Objects: map[string][]snapshot.Object{snapshot.ResNodes: {
		node("ibm-worker-001", "10.240.0.5"), node("ibm-worker-002", "10.240.0.6"), node("Worker-3", "10.240.0.7"), node("worker-4", "10.240.0.8")}}}
	raw := connected()
	raw["m11-node-cpu"] = fakeprom.Vector(
		[]string{"instance", "ibm-worker-001", "0.1"},      // the name alone, as on ROVS
		[]string{"instance", "ibm-worker-002:9100", "0.2"}, // the name and a port
		[]string{"instance", "WORKER-3", "0.3"},            // the name in another case
		[]string{"instance", "[::ffff:10.240.0.8]:9100", "0.4"})
	snap.Metrics = sampleOf(raw)
	rows := cellsOfTable(t, "nodes", snap)
	for name, cpu := range map[string]int64{"ibm-worker-001": 1000, "ibm-worker-002": 2000, "Worker-3": 3000, "worker-4": 4000} {
		if got := rows[name]["cpuUsage"]; got != cpu {
			t.Errorf("%s: cpuUsage %v, want %d", name, got, cpu)
		}
	}

	// A node whose name is another node's address: the name is tried first.
	snap = &snapshot.Snapshot{Objects: map[string][]snapshot.Object{snapshot.ResNodes: {node("10.240.0.5", "10.240.0.6"), node("other", "10.240.0.5")}}}
	raw = connected()
	raw["m11-node-cpu"] = fakeprom.Vector([]string{"instance", "10.240.0.5", "0.5"}, []string{"instance", "10.240.0.6", "0.6"})
	snap.Metrics = sampleOf(raw)
	rows = cellsOfTable(t, "nodes", snap)
	if rows["10.240.0.5"]["cpuUsage"] != int64(5000) || rows["other"]["cpuUsage"] != int64(5000) {
		t.Errorf("by name then address: %v %v", rows["10.240.0.5"]["cpuUsage"], rows["other"]["cpuUsage"])
	}
}
