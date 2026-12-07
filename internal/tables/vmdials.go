package tables

import (
	"fmt"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Dial is one gauge on a VM's page: the latest figure, and what it is read
// against when it has a capacity. With no figure Value is nil and Reason says
// why; a figure that was not read is never 0.
type Dial struct {
	Value  *float64
	Max    *float64
	Unit   string
	Reason string
	// Note says what a figure leaves out.
	Note string
}

// VMDials are the dials of one VM. The figures are the VMs table's metric
// cells, in the unit the dial shows.
type VMDials struct {
	Running                                                                                      bool
	CPU, CPUReady, Memory, Storage, NetRx, NetTx, IOPSRead, IOPSWrite, LatencyRead, LatencyWrite Dial
}

const noFigure = "Prometheus has no figure for this VM."

func float(c Cell, scale float64) *float64 {
	var v float64
	switch n := c.(type) {
	case int64:
		v = float64(n)
	case float64:
		v = n
	default:
		return nil
	}
	v /= scale
	return &v
}

// sampleProblem is why no dial has a figure, or "" when the sample can answer.
func sampleProblem(s *snapshot.Snapshot, running bool) string {
	m := s.Metrics
	switch {
	case !running:
		return "The VM is not running."
	case m == nil:
		return "This server reads no metrics."
	case m.Loading:
		return "Metrics are loading."
	case m.State == metrics.Unreachable:
		return "Prometheus could not be read: " + m.Reason
	case m.State == metrics.NoData:
		return "Prometheus has no data to show: " + m.Reason
	}
	return ""
}

// VMDialsOf returns the dials of one VM, or false when the snapshot has no such VM.
func VMDialsOf(s *snapshot.Snapshot, namespace, name string) (VMDials, bool) {
	if s == nil {
		return VMDials{}, false
	}
	for _, vm := range s.VMs() {
		if vm.Str("metadata", "namespace") != namespace || vm.Str("metadata", "name") != name {
			continue
		}
		v := newLookup(s).view(vm)
		cells := v.cells()
		fillVMs(s, s.Metrics, cells)
		vmi := s.VMI(namespace, name)
		d := VMDials{Running: vmi != nil}
		why := sampleProblem(s, d.Running)
		dial := func(c Cell, scale float64, unit string, max *float64) Dial {
			if why != "" {
				return Dial{Unit: unit, Reason: why}
			}
			if x := float(c, scale); x != nil {
				return Dial{Value: x, Max: max, Unit: unit}
			}
			return Dial{Unit: unit, Reason: noFigure}
		}
		d.CPU = dial(cells["cpuUsage"], 1000, "cores", float(cells["vcpus"], 1))
		d.CPUReady = dial(cells["cpuReady"], 100, "percent", nil)
		d.Memory = dial(cells["memUsage"], 1, "bytes", float(cells["memory"], 1))
		d.NetRx = dial(cells["netRx"], 1, "bytes/s", nil)
		d.NetTx = dial(cells["netTx"], 1, "bytes/s", nil)
		d.IOPSRead = dial(cells["iopsRead"], 100, "ops/s", nil)
		d.IOPSWrite = dial(cells["iopsWrite"], 100, "ops/s", nil)
		d.Storage = storageDial(s, v, namespace, why)
		d.LatencyRead = latencyDial(s, vmi, vm, namespace, name, metrics.Read, why)
		d.LatencyWrite = latencyDial(s, vmi, vm, namespace, name, metrics.Write, why)
		return d, true
	}
	return VMDials{}, false
}

// storageDial is the space used on the VM's claims against the size of the same
// claims. It is known only when every claim has the kubelet's figure and none is
// a Block claim, whose figure is the device's size: a total that left a claim
// out would read as the whole. Disks that are not claims (an empty disk, a
// container image) have no figure from the kubelet, so they are in neither
// number and the note says so; the VMs table's Provisioned storage adds an empty disk and leaves out a container image.
func storageDial(s *snapshot.Snapshot, v vmView, ns, why string) Dial {
	unit := "bytes"
	if why != "" {
		return Dial{Unit: unit, Reason: why}
	}
	var claims []string
	var provisioned int64
	sized, others := true, 0
	counted := map[string]bool{}
	for _, vol := range v.tpl.List("volumes") {
		name := vol.Str("dataVolume", "name")
		if name == "" {
			name = vol.Str("persistentVolumeClaim", "claimName")
		}
		switch {
		case name != "":
			claims = append(claims, name)
			if counted[name] {
				continue
			}
			counted[name] = true
			if n, ok := v.volumeBytes(vol); ok {
				provisioned += n
			} else {
				sized = false
			}
		case vol.Has("emptyDisk") || vol.Has("containerDisk"):
			others++
		}
	}
	claims = uniqueNonEmpty(claims)
	if len(claims) == 0 {
		return Dial{Unit: unit, Reason: "The VM has no disk on a claim, so there is no used space to read."}
	}
	var note string
	if others > 0 {
		note = fmt.Sprintf("Claims only. The VM has %d more disk(s) on emptyDisk or a container image, which have no used figure; the Provisioned storage on the page counts an empty disk and leaves out a container image, whose size is not known.", others)
	}
	modes := map[string]string{}
	for _, p := range s.Of(snapshot.ResPVCs) {
		if p.Str("metadata", "namespace") == ns {
			modes[p.Str("metadata", "name")] = p.Str("spec", "volumeMode")
		}
	}
	total := 0.0
	for _, c := range claims {
		mode, ok := modes[c]
		switch {
		case !ok:
			return Dial{Unit: unit, Reason: fmt.Sprintf("The claim %s was not read, so the VM's used space is not known.", c), Note: note}
		case mode == "Block":
			return Dial{Unit: unit, Reason: "The claim " + c + " is a block volume: the driver cannot see what the guest wrote.", Note: note}
		}
		used, ok := s.Metrics.PVC("m16-pvc-used", ns, c)
		if !ok {
			return Dial{Unit: unit, Reason: "Prometheus has no figure for every claim of this VM.", Note: note}
		}
		total += used
	}
	d := Dial{Value: &total, Unit: unit, Note: note}
	if sized {
		max := float64(provisioned)
		d.Max = &max
	}
	return d
}

// latencyDial is the VM's average latency in one direction, weighted by each
// drive's operations a second. A drive under one operation a second is left out,
// as in the Disks table; with none left the latency is not known.
func latencyDial(s *snapshot.Snapshot, vmi, vm snapshot.Object, ns, name string, dir metrics.Direction, why string) Dial {
	unit := "ms"
	if why != "" {
		return Dial{Unit: unit, Reason: why}
	}
	_, drives := devicesOf(vm, vmi)
	iopsID := "m6-iops-read"
	if dir == metrics.Write {
		iopsID = "m6-iops-write"
	}
	var sum, ops float64
	for _, d := range drives {
		lat, ok := s.Metrics.Latency(dir, ns, name, d)
		if !ok {
			continue
		}
		iops, _ := s.Metrics.Drive(iopsID, ns, name, d)
		sum += lat * iops
		ops += iops
	}
	if ops == 0 {
		return Dial{Unit: unit, Reason: "No drive did one operation a second, so there is no latency to average."}
	}
	v := sum / ops
	return Dial{Value: &v, Unit: unit}
}
