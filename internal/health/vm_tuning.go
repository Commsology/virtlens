package health

import (
	"fmt"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func init() {
	register(Check{
		ID: "VM011", Title: "Windows without Hyper-V enlightenments", Kind: KindVM,
		Needs:      []string{snapshot.ResVMs},
		Run:        checkVM011,
		What:       "Looks for Windows VMs with no Hyper-V enlightenments. A guest counts as Windows from the guest agent's OS information, else from the vm.kubevirt.io/os annotation, else from the preference name. It raises one finding for the set of VMs that have no spec.domain.features.hyperv and, when they name a preference, whose preference does not set preferredHyperv.",
		Severities: []Severity{SevWarning},
		Unknown:    "A Windows VM that names a preference that cannot be read is counted. A VM whose guest OS is not known (no guest agent and no OS set on the VM) is counted too. The result carries a notice for each count.",
		Fix:        "Turn on the Hyper-V features in the VM, or choose a Windows preference that sets them, and restart the VMs.",
	})
	register(Check{
		ID: "VM012", Title: "Tuning", Kind: KindVM,
		Needs:      []string{snapshot.ResVMs},
		Run:        checkVM012,
		What:       "Reports configuration that costs speed. Each variant is one finding for a set of VMs. Variant disk-bus: a disk on a bus other than virtio. Variant nic-model: a network card whose model is not virtio. Variant virtio-rng: a Linux VM with no rng device. Variant iothreads: a running VM with a disk greater than 1000 IOPS (read plus write over the last 5 minutes, from kubevirt_vmi_storage_iops_read_total and kubevirt_vmi_storage_iops_write_total) and no dedicated IOThread or ioThreadsPolicy. Variant cpu-model: a CPU model that is neither host-model nor host-passthrough, taken from the instance, else the VM, else the instance type, else the cluster default.",
		Severities: []Severity{SevInfo},
		Unknown:    "For virtio-rng, a VM whose guest OS is not known, or a Linux VM that names a preference, is counted and left out. For cpu-model, a VM whose model cannot be told, because the cluster default or the preference could not be read, is counted. For iothreads, if metrics were not read the variant is not checked, and a running VM with no IOPS figure for a drive is counted. The result carries a notice for each case.",
		Fix:        "For a disk, move it to bus virtio. For a network card, set the model to virtio. For the random number generator, add an rng device. For a busy disk, set dedicatedIOThread on it or ioThreadsPolicy on the VM. For the CPU model, use host-model, or host-passthrough where all nodes have the same CPU. The guest needs the virtio drivers for the first two.",
	})
	register(Check{
		ID: "VM017", Title: "No resource limits", Kind: KindVM,
		Needs:      []string{snapshot.ResVMs, snapshot.ResLimitRanges},
		Run:        checkVM017,
		What:       "Reads the resource limits of each VM (the instance's spec.domain.resources.limits, else the VM template's) and the LimitRanges. It raises one finding per namespace, listing the VMs in it that set no CPU limit and no memory limit, when the namespace has no LimitRange that sets a default CPU or memory limit.",
		Severities: []Severity{SevInfo},
		Unknown:    "If you may not list LimitRanges, or the cluster does not serve them, the check does not run and the result says so. The check reads only the limits that are set, so it has no other not-known case.",
		Fix:        "Set a limit on the VM, or give the namespace a LimitRange with default limits.",
	})
}

// fleet is the object of a finding about a set of VMs.
var fleet = ObjectRef{Kind: "VirtualMachines"}

func checkVM011(in Input) (out Output) {
	var hit []vmFacts
	unknown, noOS := 0, 0
	for _, v := range vmsOf(in.Snap) {
		d, applied := v.domain()
		if len(d.Map("features", "hyperv")) > 0 {
			continue
		}
		switch v.family() {
		case osUnknown:
			noOS++
			continue
		case osLinux:
			continue
		}
		if !applied && v.namesAPreference() {
			p := v.preference(in.Snap)
			if p == nil {
				unknown++
				continue
			}
			if len(p.Map("features", "preferredHyperv")) > 0 {
				continue
			}
		}
		hit = append(hit, v)
	}
	if unknown > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("VM011 could not tell for %s that name a preference that could not be read, which may turn the Hyper-V enlightenments on.", plural(unknown, "Windows VM", "Windows VMs")))
	}
	if noOS > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("VM011 could not tell for %s whose guest OS is not known (no guest agent and no OS set on the VM), so it cannot say whether they run Windows.", plural(noOS, "VM", "VMs")))
	}
	if len(hit) == 0 {
		return out
	}
	out.Findings = append(out.Findings, Finding{CheckID: "VM011", Severity: SevWarning, Kind: KindVM, Object: fleet, Related: refs(hit),
		Message: fmt.Sprintf("%s run Windows without Hyper-V enlightenments: %s.", plural(len(hit), "VM", "VMs"), names(hit)),
		Impact:  "Windows guests are slower and use more host CPU without them, mostly in timers and interrupts.",
		Fix:     "Turn on the Hyper-V features in the VM (or choose a Windows preference that sets them) and restart the VMs.",
		DocURL:  docURL("VM011")})
	return out
}

func isDisk(d snapshot.Object) bool {
	return d.Has("disk") || (!d.Has("cdrom") && !d.Has("lun") && !d.Has("floppy") && !d.Has("filesystem"))
}

func checkVM012(in Input) (out Output) {
	type group struct{ vms []vmFacts }
	g := map[string]*group{}
	add := func(variant string, v vmFacts) {
		if g[variant] == nil {
			g[variant] = &group{}
		}
		g[variant].vms = append(g[variant].vms, v)
	}
	def, haveDef := defaultCPUModel(in.Snap)
	cpuUnknown, rngUnknown, noOS := 0, 0, 0
	sampleWhy := sampleProblem(in.Sample)
	ioUnknown := 0
	for _, v := range vmsOf(in.Snap) {
		d, applied := v.domain()
		devs := d.Map("devices")
		for _, disk := range devs.List("disks") {
			if bus := disk.Str("disk", "bus"); isDisk(disk) && bus != "" && bus != "virtio" {
				add("disk-bus", v)
				break
			}
		}
		for _, nic := range devs.List("interfaces") {
			if m := nic.Str("model"); m != "" && !strings.HasPrefix(m, "virtio") {
				add("nic-model", v)
				break
			}
		}
		switch {
		case v.family() == osWindows:
		case v.family() == osUnknown:
			noOS++
		case !applied && v.namesAPreference():
			rngUnknown++
		case !devs.Has("rng"):
			add("virtio-rng", v)
		}
		model, known := v.cpuModel(in.Snap, d, applied, def, haveDef)
		switch {
		case !known:
			cpuUnknown++
		case model != "host-model" && model != "host-passthrough":
			add("cpu-model", v)
		}
		if sampleWhy == "" && v.up() {
			busy, unknown := busyDisks(in, v, devs, d)
			if unknown {
				ioUnknown++
			}
			if busy {
				add("iothreads", v)
			}
		}
	}
	text := map[string][3]string{
		"disk-bus":   {"use a disk bus that is not virtio", "Disks on sata, scsi or usb are slower than virtio and cost more host CPU.", "Move the disk to bus virtio (the guest needs the virtio storage driver; Windows needs it installed first)."},
		"nic-model":  {"use a network card model that is not virtio", "An emulated card such as e1000 or rtl8139 is slower and costs more host CPU than virtio.", "Set the interface model to virtio (the guest needs the virtio network driver)."},
		"virtio-rng": {"have no virtio random number generator", "A guest short of entropy can stall at boot or in programs that need random numbers.", "Add an rng device to the VM."},
		"cpu-model":  {"use a CPU model that is not host-model or host-passthrough", "A named CPU model hides CPU features from the guest and can stop live migration between nodes of different CPUs.", "Use host-model, or host-passthrough where all nodes have the same CPU."},
		"iothreads":  {"have a disk above 1 000 IOPS and no dedicated IOThread", "A busy disk shares the VM's main thread, which caps its speed and slows the rest of the guest.", "Set dedicatedIOThread on the busy disk, or ioThreadsPolicy on the VM. IOPS here is the read plus write rate over the last 5 minutes, not the 95th percentile, which VirtLens does not keep."},
	}
	for _, variant := range []string{"disk-bus", "nic-model", "virtio-rng", "iothreads", "cpu-model"} {
		gr := g[variant]
		if gr == nil {
			continue
		}
		t := text[variant]
		out.Findings = append(out.Findings, Finding{CheckID: "VM012", Variant: variant, Severity: SevInfo, Kind: KindVM, Object: fleet, Related: refs(gr.vms),
			Message: fmt.Sprintf("%s %s: %s.", plural(len(gr.vms), "VM", "VMs"), t[0], names(gr.vms)),
			Impact:  t[1], Fix: t[2], DocURL: docURL("VM012")})
	}
	if sampleWhy != "" {
		out.Notices = append(out.Notices, "VM012 (IOThreads on busy disks) was not checked: "+sampleWhy+".")
	}
	if ioUnknown > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("VM012 (IOThreads) could not tell for %s: Prometheus has no IOPS figure for one of its drives.", plural(ioUnknown, "running VM", "running VMs")))
	}
	if cpuUnknown > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("VM012 (CPU model) could not tell for %s that set no CPU model: the cluster's default (the KubeVirt object) or the VM's preference could not be read.", plural(cpuUnknown, "VM", "VMs")))
	}
	if noOS > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("VM012 (virtio-rng) could not tell for %s whose guest OS is not known (no guest agent and no OS set on the VM), because only Linux guests are checked.", plural(noOS, "VM", "VMs")))
	}
	if rngUnknown > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("VM012 (virtio-rng) could not tell for %s that name a preference.", plural(rngUnknown, "Linux VM", "Linux VMs")))
	}
	return out
}

// cpuModel is the model the VM gets: the instance's (KubeVirt writes the model
// into every instance, so an instance with none is not known), else the VM's,
// else its instance type's, else the cluster default. known is false when one
// of those could not be read.
func (v vmFacts) cpuModel(s *snapshot.Snapshot, d snapshot.Object, applied bool, def string, haveDef bool) (string, bool) {
	if m := d.Str("cpu", "model"); m != "" {
		return m, true
	}
	if applied {
		return "", false
	}
	if v.vm.Has("spec", "instancetype") {
		it := v.instancetype(s)
		if it == nil {
			return "", false
		}
		if m := it.Str("cpu", "model"); m != "" {
			return m, true
		}
	}
	return def, haveDef
}

// defaultCPUModel is the cluster's default CPU model: the KubeVirt object's
// cpuModel, else host-model, which KubeVirt uses when none is set. false when
// the object was not read.
func defaultCPUModel(s *snapshot.Snapshot) (string, bool) {
	kvs := s.Of(snapshot.ResKubeVirt)
	if len(kvs) == 0 {
		return "", false
	}
	if m := kvs[0].Str("spec", "configuration", "cpuModel"); m != "" {
		return m, true
	}
	return "host-model", true
}

const busyIOPS = 1000

// busyDisks says whether a running VM has a drive over busyIOPS with no
// dedicated IOThread, and whether some drive had no figure.
func busyDisks(in Input, v vmFacts, devs, d snapshot.Object) (busy, unknown bool) {
	if d.Str("ioThreadsPolicy") != "" {
		return false, false
	}
	for _, disk := range devs.List("disks") {
		if !isDisk(disk) || isTrue(disk, "dedicatedIOThread") {
			continue
		}
		name := disk.Str("name")
		r, okR := in.Sample.Drive("m6-iops-read", v.ns, v.name, name)
		w, okW := in.Sample.Drive("m6-iops-write", v.ns, v.name, name)
		if !okR || !okW {
			unknown = true
			continue
		}
		if r+w > busyIOPS {
			busy = true
		}
	}
	return busy, unknown
}

func checkVM017(in Input) (out Output) {
	defaults := map[string]bool{}
	for _, lr := range in.Snap.Of(snapshot.ResLimitRanges) {
		for _, item := range lr.List("spec", "limits") {
			def := item.Map("default")
			if def.Str("cpu") != "" || def.Str("memory") != "" {
				defaults[lr.Str("metadata", "namespace")] = true
			}
		}
	}
	byNamespace := map[string][]vmFacts{}
	var order []string
	for _, v := range vmsOf(in.Snap) {
		d, _ := v.domain()
		lim := d.Map("resources", "limits")
		tpl := v.tpl.Map("domain", "resources", "limits")
		if lim.Str("cpu") != "" || lim.Str("memory") != "" || tpl.Str("cpu") != "" || tpl.Str("memory") != "" || defaults[v.ns] {
			continue
		}
		if byNamespace[v.ns] == nil {
			order = append(order, v.ns)
		}
		byNamespace[v.ns] = append(byNamespace[v.ns], v)
	}
	for _, ns := range order {
		hit := byNamespace[ns]
		out.Findings = append(out.Findings, Finding{CheckID: "VM017", Variant: ns, Severity: SevInfo, Kind: KindVM,
			Object: ObjectRef{Kind: fleet.Kind, Namespace: ns}, Related: refs(hit),
			Message: fmt.Sprintf("%s in namespace %s set no CPU or memory limit, and the namespace has no LimitRange that sets a default: %s.", plural(len(hit), "VM", "VMs"), ns, names(hit)),
			Impact:  "A VM without a limit can take more than it asked for and slow its neighbours.",
			Fix:     "Set a limit on each VM, or give the namespace a LimitRange with default limits.",
			DocURL:  docURL("VM017")})
	}
	return out
}
