package health

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func init() {
	register(Check{
		ID: "VM006", Title: "More vCPUs than the node has cores", Kind: KindVM,
		Needs:      []string{snapshot.ResVMs, snapshot.ResVMIs, snapshot.ResNodes},
		Run:        checkVM006,
		What:       "Compares the vCPU count of each running VM with the allocatable CPU of its node. The count is sockets times cores times threads, read from the instance's current topology, else the instance's spec, else the VM template, else the instance type's cpu.guest. It raises one finding per VM that has more vCPUs than the node has cores to give.",
		Severities: []Severity{SevWarning},
		Unknown:    "A running VM whose vCPU count is not known, or whose node's allocatable CPU is not known, is counted. The result carries a notice with the count, and each finding says how many more VMs could not be checked. A VM that is not yet on a node is skipped.",
		Fix:        "Give the VM fewer vCPUs than the cores of the smallest node it can run on.",
	})
	register(Check{
		ID: "VM007", Title: "vCPU change not applied", Kind: KindVM,
		Needs:      []string{snapshot.ResVMs, snapshot.ResVMIs},
		Run:        checkVM007,
		What:       "Compares the vCPU count that a VM instance runs with (status.currentCPUTopology) with the count the VM asks for (the VM template's cpu topology, else the instance type's cpu.guest). It raises one finding per VM where they differ. When the VM asks for more sockets than its maxSockets allows, the finding says the change cannot be applied to a running VM.",
		Severities: []Severity{SevWarning},
		Unknown:    "A VM whose instance reports no current topology, or whose requested count is not known, is left out, without a notice.",
		Fix:        "Wait for the change to reach the running VM, and restart the VM if it does not. If the VM asks for more sockets than maxSockets, restart it and raise maxSockets so that the next change can be made live.",
	})
	register(Check{
		ID: "VM008", Title: "VM waits for a host CPU", Kind: KindVM,
		Needs:      []string{snapshot.ResVMs, snapshot.ResVMIs},
		Run:        checkVM008,
		What:       "Reads the CPU ready figure of each VM, which is derived from kubevirt_vmi_vcpu_delay_seconds_total over the last 5 minutes, as a percentage of time per vCPU. It raises one finding per VM greater than 5 percent (warning) or greater than 10 percent (error). The limits are VirtLens's thresholds, based on common VMware guidance. A VM with dedicated CPUs, or whose instance is not in phase Running, is skipped.",
		Severities: []Severity{SevError, SevWarning},
		Unknown:    "If metrics were not read or Prometheus cannot be reached, the check does not run and the result carries a notice with the reason. A running VM for which Prometheus has no figure is counted in a notice.",
		Fix:        "Move VMs off its node, give it fewer vCPUs, or give it dedicated CPUs.",
	})
}

// milliCores reads a CPU quantity: "8", "7910m" or "0.5".
func milliCores(q string) (int64, bool) {
	q = strings.TrimSpace(q)
	if q == "" {
		return 0, false
	}
	if m, ok := strings.CutSuffix(q, "m"); ok {
		n, err := strconv.ParseInt(m, 10, 64)
		return n, err == nil && n >= 0
	}
	f, err := strconv.ParseFloat(q, 64)
	if err != nil || f < 0 {
		return 0, false
	}
	return int64(math.Round(f * 1000)), true
}

func checkVM006(in Input) (out Output) {
	nodes := map[string]snapshot.Object{}
	for _, n := range in.Snap.Nodes() {
		nodes[n.Str("metadata", "name")] = n
	}
	unknown := 0
	for _, v := range vmsOf(in.Snap) {
		if !v.running() {
			continue
		}
		if v.vmi.Str("status", "nodeName") == "" {
			continue // not scheduled: there is no node to compare with
		}
		n, ok := v.vcpus(in.Snap)
		node := nodes[v.vmi.Str("status", "nodeName")]
		if !ok || node == nil {
			unknown++
			continue
		}
		alloc, ok := milliCores(node.Str("status", "allocatable", "cpu"))
		if !ok {
			unknown++
			continue
		}
		if n*1000 <= alloc {
			continue
		}
		out.Findings = append(out.Findings, Finding{CheckID: "VM006", Severity: SevWarning, Kind: KindVM, Object: v.ref(),
			Related: []ObjectRef{{Kind: "Node", Name: node.Str("metadata", "name")}},
			Message: fmt.Sprintf("VM %s has %d vCPUs and its node %s has %s cores to give.", v.label(), n, node.Str("metadata", "name"), formatCores(alloc)),
			Impact:  "The vCPUs of the VM can never all run at once, so the guest is slow whenever it needs them all.",
			Fix:     "Give the VM fewer vCPUs than the cores of the smallest node it can run on.", DocURL: docURL("VM006")})
	}
	alsoOn(&out, 0, unknown, runningVMNoun)
	if unknown > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("VM006 could not tell for %s: the number of vCPUs or the node's cores is not known.", plural(unknown, "running VM", "running VMs")))
	}
	return out
}

func formatCores(milli int64) string {
	if milli%1000 == 0 {
		return strconv.FormatInt(milli/1000, 10)
	}
	return strconv.FormatFloat(float64(milli)/1000, 'f', -1, 64)
}

func checkVM007(in Input) (out Output) {
	for _, v := range vmsOf(in.Snap) {
		running, ok := topology(v.vmi.Map("status", "currentCPUTopology"))
		if !ok {
			continue
		}
		cfg := v.tpl.Map("domain", "cpu")
		want, ok := topology(cfg)
		if !ok {
			if it := v.instancetype(in.Snap); it != nil {
				if g, ok2 := it.Int("cpu", "guest"); ok2 && g > 0 {
					want, ok = g, true
				}
			}
		}
		if !ok || want == running {
			continue
		}
		state := "has not been applied yet"
		fix := "Wait for the change to reach the running VM; if it does not, restart the VM."
		max, hasMax := cfg.Int("maxSockets")
		if !hasMax {
			max, hasMax = v.vmi.Int("spec", "domain", "cpu", "maxSockets")
		}
		if sockets, ok := cfg.Int("sockets"); ok && hasMax && sockets > max {
			state = fmt.Sprintf("cannot be applied to a running VM: it asks for %d sockets and the most the VM allows is %d", sockets, max)
			fix = "Restart the VM to apply it, and raise maxSockets so the next change can be made live."
		}
		out.Findings = append(out.Findings, Finding{CheckID: "VM007", Severity: SevWarning, Kind: KindVM, Object: v.ref(),
			Message: fmt.Sprintf("VM %s is set to %d vCPUs and runs with %d; the change %s.", v.label(), want, running, state),
			Impact:  "The change that was asked for is not applied: the guest has the old number of vCPUs.",
			Fix:     fix, DocURL: docURL("VM007")})
	}
	return out
}

// CPU ready, percent of the time a vCPU waited for a host CPU. 5 % and 10 % per
// vCPU are VirtLens's thresholds, based on common VMware guidance (spec D14);
// VMware's own pages that were read (the esxtop CPU panel on techdocs.broadcom.com)
// define the measure but state no threshold. KubeVirt's delay counter is
// libvirt's vcpu.<n>.delay, the same quantity (research/2026-11-20-t14-metrics-sources.md).
const (
	readyWarning  = 5.0
	readyCritical = 10.0
)

// sampleProblem says why the sample cannot answer, or "" when it can.
func sampleProblem(m *metrics.Sample) string {
	if m == nil {
		return "no metrics were read for this snapshot"
	}
	if p := m.Problem(); p != "" && (m.Loading || m.State != metrics.Connected) {
		return strings.TrimSuffix(p, ".")
	}
	return ""
}

func checkVM008(in Input) (out Output) {
	if why := sampleProblem(in.Sample); why != "" {
		out.Notices = append(out.Notices, "VM008 (CPU ready) was not checked: "+why+".")
		return out
	}
	missing := 0
	for _, v := range vmsOf(in.Snap) {
		if !v.up() {
			continue
		}
		d, _ := v.domain()
		if isTrue(d.Map("cpu"), "dedicatedCpuPlacement") {
			continue
		}
		pct, ok := in.Sample.VM("m2-cpu-ready", v.ns, v.name)
		if !ok {
			missing++
			continue
		}
		sev := SevWarning
		switch {
		case pct > readyCritical:
			sev = SevError
		case pct <= readyWarning:
			continue
		}
		out.Findings = append(out.Findings, Finding{CheckID: "VM008", Severity: sev, Kind: KindVM, Object: v.ref(),
			Message: fmt.Sprintf("VM %s waited for a host CPU %.1f %% of the time per vCPU over the last 5 minutes (VirtLens warns above 5 %% and reports an error above 10 %%, thresholds based on common VMware guidance).", v.label(), pct),
			Impact:  "The guest is slow while its own CPU use looks low, because its vCPUs wait in the host's queue.",
			Fix:     "Move VMs off its node, give it fewer vCPUs, or give it dedicated CPUs.", DocURL: docURL("VM008")})
	}
	if missing > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("VM008 (CPU ready) could not tell for %s: Prometheus has no CPU ready figure for it.", plural(missing, "running VM", "running VMs")))
	}
	return out
}
