package tables

import (
	"math"
	"strings"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

const (
	metricsEmpty = " Empty when the VM is not running or Prometheus has no figure for it."
	memUsedHelp  = "Memory in use inside the guest, from its own counters (the guest's total memory minus its MemAvailable, which counts reclaimable cache as free). Not known when the guest reports no such counters: the size of the VM's process on the host is not the guest's memory, and is in the Memory table's Host process size column. Empty when the VM is not running or Prometheus has no figure for it."
	diskMatch    = " Matched to the drive of the same name."
)

// fillers add a table's metric cells to rows its own builder made. The builders
// know nothing of metrics: a column is defined in its table, and what fills it
// is here, in one place.
var fillers = map[string]func(s *snapshot.Snapshot, m *metrics.Sample) func(cells map[string]Cell){
	"vms":            perRow(fillVMs),
	"cpu":            perRow(fillCPU),
	"memory":         perRow(fillMemory),
	"disks":          perRow(fillDisks),
	"nics":           perRow(fillNICs),
	"nodes":          perRow(fillNodes),
	"pvcs":           fillPVCs,
	"storageClasses": perRow(fillClasses),
}

// perRow adapts a filler that needs nothing worked out once for the whole table.
func perRow(f func(s *snapshot.Snapshot, m *metrics.Sample, cells map[string]Cell)) func(*snapshot.Snapshot, *metrics.Sample) func(map[string]Cell) {
	return func(s *snapshot.Snapshot, m *metrics.Sample) func(map[string]Cell) {
		return func(c map[string]Cell) { f(s, m, c) }
	}
}

// withMetrics wraps a table that has metric columns: its rows get the figures
// from the snapshot's sample, and its state says why they are empty when the
// sample as a whole is unreachable or empty.
func withMetrics(t Table) Table {
	fill := fillers[t.ID]
	rows, note := t.Rows, t.Note
	t.Rows = func(s *snapshot.Snapshot) []Row {
		out := rows(s)
		var m *metrics.Sample
		if s != nil {
			m = s.Metrics
		}
		if fill != nil { // a table whose rows read the sample themselves has no cells to fill
			row := fill(s, m)
			for _, r := range out {
				row(r.Cells)
			}
		}
		return out
	}
	t.Note = func(s *snapshot.Snapshot) string {
		var parts []string
		if note != nil {
			if n := note(s); n != "" {
				parts = append(parts, n)
			}
		}
		if s != nil {
			if p := s.Metrics.Problem(); p != "" {
				parts = append(parts, p)
			}
		}
		return strings.Join(parts, " ")
	}
	return t
}

// scaled is a measurement as a whole number of 1/scale units, nil when it was
// not read. A measured zero is 0: only a missing figure is nil.
func scaled(v float64, ok bool, scale float64) Cell {
	if !ok {
		return nil
	}
	return int64(math.Round(v * scale))
}

func str(c Cell) string {
	s, _ := c.(string)
	return s
}

func running(s *snapshot.Snapshot, cells map[string]Cell, vmKey string) bool {
	return s.VMI(str(cells["namespace"]), str(cells[vmKey])) != nil
}

func fillVMs(s *snapshot.Snapshot, m *metrics.Sample, c map[string]Cell) {
	for _, k := range []string{"cpuUsage", "cpuReady", "memUsage", "netRx", "netTx", "iopsRead", "iopsWrite"} {
		c[k] = nil
	}
	if !running(s, c, "name") {
		return
	}
	ns, name := str(c["namespace"]), str(c["name"])
	v, ok := m.VM("m1-cpu-used", ns, name)
	c["cpuUsage"] = scaled(v, ok, 1000)
	v, ok = m.VM("m2-cpu-ready", ns, name)
	c["cpuReady"] = scaled(v, ok, 100)
	c["memUsage"] = memoryCell(m, ns, name)
	ifaces, drives := devicesOf(s.VM(ns, name), s.VMI(ns, name))
	v, ok = m.SumOver("m4-net-rx", "interface", ns, name, ifaces)
	c["netRx"] = scaled(v, ok, 1)
	v, ok = m.SumOver("m5-net-tx", "interface", ns, name, ifaces)
	c["netTx"] = scaled(v, ok, 1)
	v, ok = m.SumOver("m6-iops-read", "drive", ns, name, drives)
	c["iopsRead"] = scaled(v, ok, 100)
	v, ok = m.SumOver("m6-iops-write", "drive", ns, name, drives)
	c["iopsWrite"] = scaled(v, ok, 100)
}

// devicesOf are the interfaces and drives of a running VM: the instance's list,
// else the VM's own; an instance that lists no interface has the default pod
// network, named "default". A VM's total is known only if every one of them has
// a series.
func devicesOf(vm, vmi snapshot.Object) (ifaces, drives []string) {
	names := func(path ...string) []string {
		var out []string
		for _, o := range vmi.List(append([]string{"spec", "domain", "devices"}, path...)...) {
			out = append(out, o.Str("name"))
		}
		if len(out) == 0 {
			for _, o := range vm.List(append([]string{"spec", "template", "spec", "domain", "devices"}, path...)...) {
				out = append(out, o.Str("name"))
			}
		}
		return out
	}
	ifaces, drives = names("interfaces"), names("disks")
	if len(ifaces) == 0 {
		ifaces = []string{"default"}
	}
	return ifaces, drives
}

func memoryCell(m *metrics.Sample, ns, name string) Cell {
	v, ok := m.MemoryUsed(ns, name)
	return scaled(v, ok, 1)
}

const usedNoGuestStats = "the guest reports no memory statistics; the host process size is in the Host process size column"

func fillCPU(s *snapshot.Snapshot, m *metrics.Sample, c map[string]Cell) {
	c["usage"], c["ready"] = nil, nil
	if !running(s, c, "vm") {
		return
	}
	ns, name := str(c["namespace"]), str(c["vm"])
	v, ok := m.VM("m1-cpu-used", ns, name)
	c["usage"] = scaled(v, ok, 1000)
	v, ok = m.VM("m2-cpu-ready", ns, name)
	c["ready"] = scaled(v, ok, 100)
}

func fillMemory(s *snapshot.Snapshot, m *metrics.Sample, c map[string]Cell) {
	c["used"], c["hostResident"], c["usedReason"] = nil, nil, nil
	if !running(s, c, "vm") {
		return
	}
	ns, name := str(c["namespace"]), str(c["vm"])
	c["used"] = memoryCell(m, ns, name)
	v, ok := m.MemoryResident(ns, name)
	c["hostResident"] = scaled(v, ok, 1)
	if c["used"] == nil && m != nil && m.State == metrics.Connected {
		c["usedReason"] = usedNoGuestStats
	}
}

func fillDisks(s *snapshot.Snapshot, m *metrics.Sample, c map[string]Cell) {
	for _, k := range []string{"iopsRead", "iopsWrite", "latencyRead", "latencyWrite", "throughputRead", "throughputWrite"} {
		c[k] = nil
	}
	if !running(s, c, "vm") {
		return
	}
	ns, vm, drive := str(c["namespace"]), str(c["vm"]), str(c["disk"])
	v, ok := m.Drive("m6-iops-read", ns, vm, drive)
	c["iopsRead"] = scaled(v, ok, 100)
	v, ok = m.Drive("m6-iops-write", ns, vm, drive)
	c["iopsWrite"] = scaled(v, ok, 100)
	v, ok = m.Latency(metrics.Read, ns, vm, drive)
	c["latencyRead"] = scaled(v, ok, 100)
	v, ok = m.Latency(metrics.Write, ns, vm, drive)
	c["latencyWrite"] = scaled(v, ok, 100)
	v, ok = m.Drive("m8-throughput-read", ns, vm, drive)
	c["throughputRead"] = scaled(v, ok, 1)
	v, ok = m.Drive("m8-throughput-write", ns, vm, drive)
	c["throughputWrite"] = scaled(v, ok, 1)
}

func fillNICs(s *snapshot.Snapshot, m *metrics.Sample, c map[string]Cell) {
	c["rx"], c["tx"] = nil, nil
	if !running(s, c, "vm") {
		return
	}
	ns, vm, name := str(c["namespace"]), str(c["vm"]), str(c["name"])
	v, ok := m.Interface("m4-net-rx", ns, vm, name)
	c["rx"] = scaled(v, ok, 1)
	v, ok = m.Interface("m5-net-tx", ns, vm, name)
	c["tx"] = scaled(v, ok, 1)
}

// fillNodes turns the node's two fractions into whole hundredths of a percent.
func fillNodes(s *snapshot.Snapshot, m *metrics.Sample, c map[string]Cell) {
	name := str(c["name"])
	v, ok := m.Node("m11-node-cpu", name, nodeAddresses(s, name)...)
	c["cpuUsage"] = scaled(v, ok, 10000)
	v, ok = m.Node("m12-node-mem", name, nodeAddresses(s, name)...)
	c["memUsage"] = scaled(v, ok, 10000)
}

// NodeCPUUsage is a node's real CPU use as a fraction of its CPUs, as Prometheus
// gave it, not rounded to the hundredth of a percent the Nodes table holds.
func NodeCPUUsage(s *snapshot.Snapshot, name string) (float64, bool) {
	if s == nil || s.Metrics == nil {
		return 0, false
	}
	return s.Metrics.Node("m11-node-cpu", name, nodeAddresses(s, name)...)
}

func nodeAddresses(s *snapshot.Snapshot, name string) []string {
	var out []string
	for _, n := range s.Nodes() {
		if n.Str("metadata", "name") != name {
			continue
		}
		for _, a := range n.List("status", "addresses") {
			if a.Str("type") == "InternalIP" {
				out = append(out, a.Str("address"))
			}
		}
	}
	return out
}

// Why a claim's used figure is not known. A Block claim never shows the kubelet's
// figure: for a raw device the driver reports the device's size (the kubelet's
// own block provider reads only the size, and the CSI specification lets a driver
// leave used out), which showed 32 of the lab's 91 Block claims as full.
const (
	usedBlock      = "block volume: the driver cannot see what the guest wrote"
	usedNotMounted = "claim not mounted on a node"
	usedNoSeries   = "no series for this claim"
	usedNoMetrics  = "metrics not read: see the note above the table"
)

func fillPVCs(s *snapshot.Snapshot, m *metrics.Sample) func(map[string]Cell) {
	var mounts map[string][]string
	podsRead := readInScope(s, snapshot.ResPods)
	if podsRead {
		mounts = claimPodUses(s)
	}
	return func(c map[string]Cell) { fillPVC(m, podsRead, mounts, c) }
}

func fillPVC(m *metrics.Sample, podsRead bool, mounts map[string][]string, c map[string]Cell) {
	c["used"], c["usedReason"] = nil, nil
	ns, name := str(c["namespace"]), str(c["name"])
	if str(c["volumeMode"]) == "Block" {
		c["usedReason"] = usedBlock
		return
	}
	if v, ok := m.PVC("m16-pvc-used", ns, name); ok {
		c["used"] = scaled(v, true, 1)
		return
	}
	switch {
	case m == nil || m.State != metrics.Connected || m.Loading:
		c["usedReason"] = usedNoMetrics
	case podsRead && len(mounts[ns+"/"+name]) == 0:
		c["usedReason"] = usedNotMounted
	default:
		c["usedReason"] = usedNoSeries
	}
}

// fillClasses gives a Ceph class its pool's figures. The pool is the second part
// of its "<clusterID>/<pool>" cell, or the third of a CephFS class's
// "<clusterID>/<fsName>/<data pool>". A CephFS class that names no data pool uses
// the file system's first data pool, which Rook calls "<fsName>-data0" when the
// pool has no name of its own (rook pkg/operator/ceph/file/filesystem.go,
// generateDataPoolNames); if Prometheus holds no pool of that name the class
// shows nothing, never another pool's figures.
func fillClasses(_ *snapshot.Snapshot, m *metrics.Sample, c map[string]Cell) {
	c["capacity"], c["used"], c["free"] = nil, nil, nil
	parts := strings.Split(str(c["pool"]), "/")
	var pool string
	switch {
	case strings.HasSuffix(str(c["provisioner"]), "rbd.csi.ceph.com") && len(parts) == 2:
		pool = parts[1]
	case strings.HasSuffix(str(c["provisioner"]), "cephfs.csi.ceph.com") && len(parts) == 3:
		pool = parts[2]
	case strings.HasSuffix(str(c["provisioner"]), "cephfs.csi.ceph.com") && len(parts) == 2:
		pool = parts[1] + "-data0"
	}
	if pool == "" {
		return
	}
	stored, avail, ok := m.CephPool(pool)
	if !ok {
		return
	}
	c["capacity"], c["used"], c["free"] = scaled(stored+avail, true, 1), scaled(stored, true, 1), scaled(avail, true, 1)
}
