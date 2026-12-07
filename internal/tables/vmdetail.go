package tables

import (
	"fmt"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Note is one sentence of explanation about a VM, with a title.
type Note struct{ Title, Text string }

// DiskDetail is one disk of a VM. A field the spec does not give is nil.
type DiskDetail struct {
	Name          string
	Bus           *string
	Type          string // the volume's kind: dataVolume, persistentVolumeClaim, containerDisk ...
	Source        *string
	CapacityBytes *int64
}

// NICDetail is one network interface of a VM. A field the spec does not give is nil.
type NICDetail struct {
	Name    string
	Model   *string
	Binding *string
	Network *string
	MAC     *string
	IPs     []string
}

// Topology is a VM's CPU as sockets, cores and threads.
type Topology struct{ Sockets, Cores, Threads int64 }

// VMDetail is what the side drawer and the page of one VM show beyond its table
// row. Everything in it is built by the code that builds the tables' rows.
type VMDetail struct {
	ID    string
	Cells map[string]Cell // every column of the VMs table, hidden ones too
	Disks []DiskDetail
	NICs  []NICDetail
	Notes []Note
	// Topology is nil when neither the VM nor its instance sets any part of it.
	Topology *Topology
	// LastMigration is the newest row of the migrations table about this VM, nil when it never migrated.
	LastMigration map[string]Cell
	// Snapshots are the rows of the snapshots table about this VM.
	Snapshots []map[string]Cell
}

// VMDetailOf returns the detail of one VM, or false when the snapshot has none.
func VMDetailOf(s *snapshot.Snapshot, namespace, name string) (VMDetail, bool) {
	if s == nil {
		return VMDetail{}, false
	}
	for _, vm := range s.VMs() {
		if vm.Str("metadata", "namespace") != namespace || vm.Str("metadata", "name") != name {
			continue
		}
		v := newLookup(s).view(vm)
		cells := v.cells()
		fillVMs(s, s.Metrics, cells)
		cells["console"] = newConsoleLinker(consoleBase(s.Of(snapshot.ResConsoles))).link("VirtualMachine", namespace, name)
		d := VMDetail{ID: namespace + "/" + name, Cells: cells, Disks: v.diskDetails(), NICs: v.nicDetails(), Notes: v.notes()}
		if sk, c, t, ok := v.topology(); ok {
			d.Topology = &Topology{sk, c, t}
		}
		for _, r := range migrationRows(s) {
			if str(r.Cells["namespace"]) == namespace && str(r.Cells["vm"]) == name {
				d.LastMigration = r.Cells
				break
			}
		}
		for _, r := range snapshotRows(s) {
			if str(r.Cells["namespace"]) == namespace && str(r.Cells["vm"]) == name {
				d.Snapshots = append(d.Snapshots, r.Cells)
			}
		}
		return d, true
	}
	return VMDetail{}, false
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

var volumeSources = []struct{ kind, field string }{
	{"dataVolume", "name"}, {"persistentVolumeClaim", "claimName"}, {"containerDisk", "image"}, {"configMap", "name"},
	{"secret", "secretName"}, {"serviceAccount", "serviceAccountName"},
}

func (v vmView) diskDetails() []DiskDetail {
	vols := map[string]snapshot.Object{}
	for _, vol := range v.tpl.List("volumes") {
		vols[vol.Str("name")] = vol
	}
	var out []DiskDetail
	for _, d := range v.diskList() {
		name := d.Str("name")
		det := DiskDetail{Name: name}
		for _, dev := range []string{"disk", "cdrom", "lun"} {
			if b := d.Str(dev, "bus"); b != "" {
				det.Bus = &b
			}
		}
		if vol, ok := vols[name]; ok {
			for k := range vol {
				if k != "name" {
					det.Type = k
				}
			}
			for _, src := range volumeSources {
				if vol.Has(src.kind) {
					det.Source = strPtr(vol.Str(src.kind, src.field))
				}
			}
			if vol.Has("dataVolume") || vol.Has("persistentVolumeClaim") || vol.Has("emptyDisk") {
				if n, ok := v.volumeBytes(vol); ok {
					det.CapacityBytes = &n
				} else if n, ok := parseBytes(vol.Str("emptyDisk", "capacity")); ok {
					det.CapacityBytes = &n
				}
			}
		}
		out = append(out, det)
	}
	return out
}

var bindings = []string{"masquerade", "bridge", "sriov", "macvtap", "passt", "slirp", "l2bridge"}

func (v vmView) nicDetails() []NICDetail {
	status := map[string]snapshot.Object{}
	for _, i := range v.vmi.List("status", "interfaces") {
		status[i.Str("name")] = i
	}
	networks := map[string]snapshot.Object{}
	for _, n := range v.tpl.List("networks") {
		networks[n.Str("name")] = n
	}
	list := v.nicList()
	if len(list) == 0 && v.defaultPodNIC() {
		list = []snapshot.Object{{"name": "default", "masquerade": map[string]any{}}}
		networks["default"] = snapshot.Object{"pod": map[string]any{}}
	}
	var out []NICDetail
	for _, i := range list {
		name := i.Str("name")
		det := NICDetail{Name: name, Model: strPtr(i.Str("model"))}
		for _, b := range bindings {
			if i.Has(b) {
				det.Binding = strPtr(b)
			}
		}
		if b := i.Str("binding", "name"); b != "" {
			det.Binding = strPtr("plugin " + b)
		}
		if n, ok := networks[name]; ok {
			switch {
			case n.Has("pod"):
				det.Network = strPtr("Pod network")
			case n.Has("multus"):
				det.Network = strPtr(n.Str("multus", "networkName"))
			}
		}
		mac := i.Str("macAddress")
		st := status[name]
		if mac == "" {
			mac = st.Str("mac")
		}
		det.MAC = strPtr(mac)
		det.IPs = routableAddresses(st)
		out = append(out, det)
	}
	return out
}

func anyStrings(v any) []string {
	var out []string
	list, _ := v.([]any)
	for _, x := range list {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// notes explain what the table's cells cannot: a CPU or memory change that is
// waiting or cannot apply, and why a running VM cannot be moved.
func (v vmView) notes() []Note {
	var out []Note
	run, runOK := topologyProduct(v.vmi.Map("status", "currentCPUTopology"))
	cfg, cfgOK := v.configuredVCPUs()
	if runOK && cfgOK && run != cfg {
		prefix := fmt.Sprintf("Configured %d, running %d. ", cfg, run)
		cpu := v.tpl.Map("domain", "cpu")
		if cpu == nil {
			cpu = v.vmi.Map("spec", "domain", "cpu")
		}
		sockets, _ := cpu.Int("sockets")
		max, hasMax := v.maxSockets()
		switch {
		case !hasMax:
			out = append(out, Note{"vCPUs", prefix + "The change cannot be applied while the VM runs: no maximum is set for CPU hot-plug. It needs a restart."})
		case sockets > max:
			out = append(out, Note{"vCPUs", prefix + fmt.Sprintf("The change cannot be applied: it is above the maximum of %d sockets.", max)})
		default:
			out = append(out, Note{"vCPUs", prefix + "The change is waiting to be applied."})
		}
	}
	runMem, runMemOK := parseBytes(v.vmi.Str("status", "memory", "guestCurrent"))
	cfgMem, cfgMemOK := v.configuredMemory()
	if runMemOK && cfgMemOK && runMem != cfgMem {
		prefix := fmt.Sprintf("Configured %s, running %s. ", gib(cfgMem), gib(runMem))
		maxGuest, ok := parseBytes(v.vmi.Str("spec", "domain", "memory", "maxGuest"))
		if !ok {
			maxGuest, ok = parseBytes(v.tpl.Str("domain", "memory", "maxGuest"))
		}
		switch {
		case !ok:
			out = append(out, Note{"Memory", prefix + "The change cannot be applied while the VM runs: no maximum is set for memory hot-plug. It needs a restart."})
		case cfgMem > maxGuest:
			out = append(out, Note{"Memory", prefix + fmt.Sprintf("The change cannot be applied: it is above the maximum of %s.", gib(maxGuest))})
		default:
			out = append(out, Note{"Memory", prefix + "The change is waiting to be applied."})
		}
	}
	for _, c := range []struct{ typ, title string }{{"LiveMigratable", "Live migration"}, {"StorageLiveMigratable", "Storage migration"}} {
		for _, cond := range v.vmi.List("status", "conditions") {
			if cond.Str("type") == c.typ && cond.Str("status") == "False" {
				text := "Cannot be moved while the VM runs"
				if r := cond.Str("reason"); r != "" {
					text += " (" + r + ")"
				}
				text += "."
				if m := cond.Str("message"); m != "" {
					text += " " + m
				}
				out = append(out, Note{c.title, text})
			}
		}
	}
	return out
}

func (v vmView) maxSockets() (int64, bool) {
	if n, ok := v.vmi.Int("spec", "domain", "cpu", "maxSockets"); ok {
		return n, true
	}
	return v.tpl.Int("domain", "cpu", "maxSockets")
}

func gib(n int64) string {
	const gi = 1 << 30
	if n%gi == 0 {
		return fmt.Sprintf("%d GiB", n/gi)
	}
	return fmt.Sprintf("%.1f GiB", float64(n)/gi)
}
