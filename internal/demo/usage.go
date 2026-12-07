package demo

import (
	"fmt"
	"hash/fnv"
	"math"
	"time"

	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// historyReason is the same sentence in the form the history of a VM carries.
const historyReason = "Sample history made up by the demo; none of it was read from a cluster."

// usageWindowDays is the window the demo's usage figures say they look back over.
const usageWindowDays = 7

// unit is a number in [0, 1) that depends only on the text, so every figure of the demo is the same on every run.
func unit(parts ...string) float64 {
	h := fnv.New64a()
	for _, p := range parts {
		_, _ = h.Write([]byte(p))
		_, _ = h.Write([]byte{0})
	}
	return float64(h.Sum64()%1000003) / 1000003
}

// vmFigures is what the demo says one running VM uses now. Every other number the demo shows of it (the usage over
// seven days, the charts) is made from these, so the dials, the reports and the charts agree.
type vmFigures struct {
	ns, name string
	vcpus    float64
	memory   float64 // the guest's memory, in bytes
	cpu      float64 // cores in use
	memUsed  float64 // bytes the guest uses
	ready    float64 // CPU ready, percent per vCPU
	ifaces   []string
	rx, tx   float64 // bytes a second, for each interface
	drives   []driveFigures
}

type driveFigures struct {
	name                  string
	readIOPS, writeIOPS   float64
	readLatency, writeLat float64 // milliseconds
}

func sizeOf(q string, fallback float64) float64 {
	if v, err := resource.ParseQuantity(q); err == nil {
		return v.AsApproximateFloat64()
	}
	return fallback
}

func namesOf(vm, vmi snapshot.Object, path ...string) []string {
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

func vcpusOf(vmi snapshot.Object) float64 {
	t := vmi.Map("status", "currentCPUTopology")
	if t == nil {
		return 1
	}
	n := 1.0
	for _, k := range []string{"sockets", "cores", "threads"} {
		if v, ok := t[k].(int); ok {
			n *= float64(v)
		} else if v, ok := t[k].(float64); ok {
			n *= v
		}
	}
	return math.Max(1, n)
}

// figuresOf works out the figures of a running instance from the objects alone, so the generator and the history read
// the same ones.
func figuresOf(vm, vmi snapshot.Object) vmFigures {
	ns, name := vmi.Str("metadata", "namespace"), vmi.Str("metadata", "name")
	f := vmFigures{ns: ns, name: name, vcpus: vcpusOf(vmi)}
	f.memory = sizeOf(vmi.Str("status", "memory", "guestCurrent"), 2<<30)
	// A VM uses between 5 % and 55 % of its vCPUs, and between 25 % and 80 % of its memory.
	f.cpu = f.vcpus * (0.05 + 0.5*unit(ns, name, "cpu"))
	f.memUsed = f.memory * (0.25 + 0.55*unit(ns, name, "mem"))
	f.ready = readyOf(ns, name)
	f.ifaces = namesOf(vm, vmi, "interfaces")
	if len(f.ifaces) == 0 {
		f.ifaces = []string{"default"}
	}
	f.rx = 20000 + 8e6*unit(ns, name, "rx")
	f.tx = 15000 + 5e6*unit(ns, name, "tx")
	r, w := iopsOf(ns, name)
	for i, d := range namesOf(vm, vmi, "disks") {
		df := driveFigures{name: d, readIOPS: float64(r), writeIOPS: float64(w)}
		switch {
		case ns+"/"+name == "prod/db-01" && d == "data":
			df.readIOPS, df.writeIOPS = 200, 60
		case ns+"/"+name == "prod/db-01" && d == "scratch":
			df.readIOPS, df.writeIOPS = 12, 3
		case i > 0:
			df.readIOPS, df.writeIOPS = math.Max(1, float64(r)/8), math.Max(1, float64(w)/8)
		}
		df.readLatency = 0.8 + 3*unit(ns, name, d, "rl")
		df.writeLat = 1.2 + 4*unit(ns, name, d, "wl")
		f.drives = append(f.drives, df)
	}
	return f
}

// runningFigures are the figures of every VM with a running instance on a node.
func (g *gen) runningFigures() []vmFigures {
	vms := g.byName("kubevirt.io", "", "virtualmachines")
	var out []vmFigures
	for _, v := range g.list("kubevirt.io", "", "virtualmachineinstances").Items {
		if v.Str("status", "nodeName") == "" || v.Str("status", "phase") != "Running" {
			continue
		}
		out = append(out, figuresOf(vms[vmKey(v)], v))
	}
	return out
}

// usageAnswers are the answers of the usage queries (U1 to U5) for the running VMs: the 95th percentile of CPU is a third
// above the figure now, the average memory a little below it, the VM has the whole window of data and nearly every step
// of it, and Prometheus keeps 30 days.
func usageAnswers(all []vmFigures) map[string][][]string {
	var cpu, mem, age, cov [][]string
	for _, f := range all {
		id := []string{"namespace", f.ns, "name", f.name}
		row := func(v string) []string { return append(append([]string{}, id...), v) }
		cpu = append(cpu, row(fmt.Sprintf("%.3f", math.Min(f.cpu*1.35, f.vcpus*0.98))))
		mem = append(mem, row(fmt.Sprintf("%.0f", f.memUsed*0.95)))
		age = append(age, row(fmt.Sprint(usageWindowDays*86400+3600)))
		cov = append(cov, row(fmt.Sprintf("%.3f", 0.93+0.07*unit(f.ns, f.name, "cov"))))
	}
	return map[string][][]string{"u1-cpu-p95": cpu, "u2-mem-avg": mem, "u3-data-age": age, "u5-coverage": cov, "u4-retention": {{fmt.Sprint(30 * 86400)}}}
}

// metricAnswers are the instant answers of the metrics the dials and tables read that the demo did not give before:
// CPU, memory, network, latency, the space the kubelet counts on file system claims, and the load of each node.
func (g *gen) metricAnswers(all []vmFigures) map[string][][]string {
	var cpu, mem, rx, tx, readLat, writeLat [][]string
	for _, f := range all {
		id := []string{"namespace", f.ns, "name", f.name}
		with := func(extra ...string) []string { return append(append([]string{}, id...), extra...) }
		cpu = append(cpu, with(fmt.Sprintf("%.4f", f.cpu)))
		mem = append(mem, with(fmt.Sprintf("%.0f", f.memUsed)))
		for _, i := range f.ifaces {
			rx = append(rx, with("interface", i, fmt.Sprintf("%.0f", f.rx)))
			tx = append(tx, with("interface", i, fmt.Sprintf("%.0f", f.tx)))
		}
		for _, d := range f.drives {
			readLat = append(readLat, with("drive", d.name, fmt.Sprintf("%.2f", d.readLatency)))
			writeLat = append(writeLat, with("drive", d.name, fmt.Sprintf("%.2f", d.writeLat)))
		}
	}
	var pvcs [][]string
	for _, p := range g.list("", "v1", "persistentvolumeclaims").Items {
		// The kubelet counts the space of a claim a pod mounts as a file system; a block volume has no such figure.
		if p.Str("status", "phase") != "Bound" || p.Str("spec", "volumeMode") != "Filesystem" {
			continue
		}
		ns, name := p.Str("metadata", "namespace"), p.Str("metadata", "name")
		size := sizeOf(p.Str("status", "capacity", "storage"), 0)
		if size == 0 {
			continue
		}
		pvcs = append(pvcs, []string{"namespace", ns, "persistentvolumeclaim", name, fmt.Sprintf("%.0f", size*(0.2+0.5*unit(ns, name, "pvc")))})
	}
	var nodeCPU, nodeMem [][]string
	for _, n := range g.list("", "v1", "nodes").Items {
		name := n.Str("metadata", "name")
		nodeCPU = append(nodeCPU, []string{"instance", name, fmt.Sprintf("%.2f", 0.15+0.45*unit(name, "cpu"))})
		nodeMem = append(nodeMem, []string{"instance", name, fmt.Sprintf("%.2f", 0.35+0.4*unit(name, "mem"))})
	}
	return map[string][][]string{
		"m1-cpu-used": cpu, "m3-mem-used": mem, "m4-net-rx": rx, "m5-net-tx": tx,
		"m7-latency-read": readLat, "m7-latency-write": writeLat, "m16-pvc-used": pvcs,
		"m11-node-cpu": nodeCPU, "m12-node-mem": nodeMem,
	}
}

// History is the sample history of one VM that the demo serves in place of Prometheus: a series for every chart of the
// range, made from the VM's figures with the daily rise and fall a working VM has, and its availability over 30 days or
// its life. It holds nothing for a VM with no running instance. now is the end of the range; the figures at one moment
// are the same on every call.
func History(s *snapshot.Snapshot, ns, name string, rng metrics.Range, created, now time.Time) *metrics.VMHistory {
	step := rng.Step()
	end := now.Truncate(step)
	h := &metrics.VMHistory{Range: rng, End: end, Start: end.Add(-rng.Span()), Step: step, State: metrics.Connected, Reason: historyReason, Series: map[string][]metrics.Point{}}
	vm, vmi := s.VM(ns, name), s.VMI(ns, name)
	if vm == nil || vmi == nil || vmi.Str("status", "phase") != "Running" || vmi.Str("status", "nodeName") == "" {
		h.Availability.Reason = "The demo's sample history covers running VMs only."
		return h
	}
	f := figuresOf(vm, vmi)
	var iopsRead, iopsWrite, readLat, writeLat float64
	for _, d := range f.drives {
		iopsRead += d.readIOPS
		iopsWrite += d.writeIOPS
		readLat += d.readLatency * d.readIOPS
		writeLat += d.writeLat * d.writeIOPS
	}
	if iopsRead > 0 {
		readLat /= iopsRead
	}
	if iopsWrite > 0 {
		writeLat /= iopsWrite
	}
	ifaces := float64(len(f.ifaces))
	// shape is how far above or below its usual a figure is at one moment: a daily wave and a little noise. It depends on
	// the moment only, so the three ranges agree where they overlap.
	shape := func(t time.Time, what string, swing float64) float64 {
		day := float64(t.Unix()%86400) / 86400
		wave := math.Sin(2*math.Pi*day - 2*math.Pi*unit(f.ns, f.name, "phase"))
		noise := unit(f.ns, f.name, what, fmt.Sprint(t.Unix()/60)) - 0.5
		return math.Max(0.05, 1+swing*wave+0.2*swing*noise)
	}
	for _, c := range []struct {
		id         string
		base       float64
		swing, cap float64
	}{
		{"cpu", f.cpu, 0.35, f.vcpus}, {"cpu-ready", f.ready, 0.3, 100}, {"mem-used", f.memUsed, 0.04, f.memory},
		{"net-rx", f.rx * ifaces, 0.5, math.Inf(1)}, {"net-tx", f.tx * ifaces, 0.5, math.Inf(1)},
		{"iops-read", iopsRead, 0.4, math.Inf(1)}, {"iops-write", iopsWrite, 0.4, math.Inf(1)},
		{"latency-read", readLat, 0.25, math.Inf(1)}, {"latency-write", writeLat, 0.25, math.Inf(1)},
	} {
		pts := make([]metrics.Point, 0, int(rng.Span()/step)+1)
		for t := h.Start; !t.After(end); t = t.Add(step) {
			pts = append(pts, metrics.Point{T: t.Unix(), V: math.Min(c.base*shape(t, c.id, c.swing), c.cap)})
		}
		h.Series[c.id] = pts
	}
	h.Availability = availabilityOf(f, created, now)
	return h
}

// availabilityOf is the share of 5-minute steps with a running instance. Most VMs have been up the whole time, some were
// restarted once, and prod/db-02 was down for a few hours.
func availabilityOf(f vmFigures, created, now time.Time) metrics.Availability {
	window, since := metrics.AvailabilityWindow, false
	if !created.IsZero() && now.Sub(created) < window {
		const step = 5 * time.Minute
		window, since = ((now.Sub(created)+step-1)/step)*step, true
	}
	share := 1.0
	switch {
	case f.ns+"/"+f.name == "prod/db-02":
		share = 0.9965
	case unit(f.ns, f.name, "avail") > 0.6:
		share = 1 - 0.0002*math.Ceil(10*unit(f.ns, f.name, "loss"))
	}
	return metrics.Availability{Known: true, Share: share, Window: window, SinceCreated: since}
}
