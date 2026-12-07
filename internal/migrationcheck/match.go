package migrationcheck

import (
	"fmt"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The three ways a VMware VM is matched, strongest first.
const (
	byUUID = "BIOS UUID"
	byMAC  = "MAC address"
	byName = "name"
)

// Check matches the file's VMs to the VMs in the snapshot and reads the rest as
// a readiness report. A match is made only when exactly one VM fits and no other
// VMware VM fits it by the same method; otherwise the VM is listed as ambiguous.
// A VM that a stronger method has matched is not offered to a weaker one.
func Check(f *File, s *snapshot.Snapshot) *Report {
	cl := clusterVMs(s)
	r := &Report{
		Matched: []Matched{}, Ambiguous: []Ambiguous{}, Unmatched: []Unmatched{}, OpenShiftUnmatched: []OpenShiftVM{},
		Rules: rules, NotChecked: notChecked,
		Summary: Summary{VMwareVMs: len(f.VMs), Templates: f.Templates, ByMethod: map[string]int{}},
	}
	pool := map[int]bool{} // cluster VMs still free to match
	for i := range cl {
		pool[i] = true
	}
	matched := map[int]int{} // VMware index -> cluster index
	via := map[int]string{}
	method := map[int]string{}
	ambiguous := map[int]bool{}
	var ambs []Ambiguous

	phases := []struct {
		name string
		fits func(v *VM) map[int]string // cluster index -> how it fits
	}{
		{byUUID, func(v *VM) map[int]string { return fitUUID(v, cl) }},
		{byMAC, func(v *VM) map[int]string { return fitMAC(v, cl) }},
		{byName, func(v *VM) map[int]string { return fitName(v, cl) }},
	}
	for _, ph := range phases {
		claims := map[int][]int{} // cluster index -> VMware indexes that fit only it
		how := map[[2]int]string{}
		taken := map[int]bool{}
		for i := range f.VMs {
			if _, done := matched[i]; done || ambiguous[i] {
				continue
			}
			cands := map[int]string{}
			for c, h := range ph.fits(&f.VMs[i]) {
				if pool[c] {
					cands[c] = h
				}
			}
			switch len(cands) {
			case 0:
			case 1:
				for c, h := range cands {
					claims[c] = append(claims[c], i)
					how[[2]int{i, c}] = h
				}
			default:
				var idx []int
				for c := range cands {
					idx = append(idx, c)
					taken[c] = true
				}
				ambiguous[i] = true
				ambs = append(ambs, ambiguousOf(f.VMs[i].Name, ph.name, cl, idx, fmt.Sprintf("%d VMs on the cluster fit by %s.", len(idx), ph.name)))
			}
		}
		for c, owners := range claims {
			taken[c] = true
			if len(owners) == 1 {
				matched[owners[0]] = c
				via[owners[0]] = how[[2]int{owners[0], c}]
				method[owners[0]] = ph.name
				continue
			}
			for _, i := range owners {
				ambiguous[i] = true
				ambs = append(ambs, ambiguousOf(f.VMs[i].Name, ph.name, cl, []int{c},
					fmt.Sprintf("%d VMware VMs fit this one VM on the cluster by %s.", len(owners), ph.name)))
			}
		}
		for c := range taken {
			delete(pool, c)
		}
	}

	types := clusterInstanceTypes(s)
	for i := range f.VMs {
		v := &f.VMs[i]
		switch c, ok := matched[i]; {
		case ok:
			m := Matched{VMware: v.Name, OpenShift: cl[c].ref, Method: method[i], Via: via[i]}
			m.Differences, m.NotCompared = compare(v, cl[c])
			if m.Differences == nil {
				m.Differences = []Difference{}
			}
			if m.NotCompared == nil {
				m.NotCompared = []string{}
			}
			r.Matched = append(r.Matched, m)
			r.Summary.Matched++
			r.Summary.ByMethod[m.Method]++
			if len(m.Differences) > 0 {
				r.Summary.WithDifferences++
			}
		case ambiguous[i]:
		default:
			u := Unmatched{VMware: v.Name, OS: firstNonEmpty(v.OSTools, v.OS), InstanceType: likelyInstanceType(v, types),
				DiskBus: "virtio (sata when the migration plan uses compatibility mode)", NICModel: "virtio (e1000e when the migration plan uses compatibility mode)",
				Findings: findings(v)}
			if u.Findings == nil {
				u.Findings = []Finding{}
			}
			if v.CPUs != Unknown {
				u.VCPUs = &v.CPUs
			}
			if v.MemoryMiB != Unknown {
				u.MemoryMiB = &v.MemoryMiB
			}
			r.Unmatched = append(r.Unmatched, u)
		}
	}
	sort.Slice(ambs, func(i, j int) bool { return ambs[i].VMware < ambs[j].VMware })
	if ambs != nil {
		r.Ambiguous = ambs
	}
	r.Summary.Ambiguous, r.Summary.Unmatched = len(r.Ambiguous), len(r.Unmatched)
	for i := range cl {
		if pool[i] {
			r.OpenShiftUnmatched = append(r.OpenShiftUnmatched, OpenShiftVM{Ref: cl[i].ref, Status: cl[i].status, Source: cl[i].source})
		}
	}
	r.Summary.OpenShiftUnmatched = len(r.OpenShiftUnmatched)
	return r
}

func ambiguousOf(vmware, method string, cl []*clusterVM, idx []int, reason string) Ambiguous {
	sort.Ints(idx)
	a := Ambiguous{VMware: vmware, Method: method, Reason: reason}
	for _, i := range idx {
		a.Candidates = append(a.Candidates, cl[i].ref)
	}
	return a
}

func fitUUID(v *VM, cl []*clusterVM) map[int]string {
	out := map[int]string{}
	for _, col := range []struct{ name, value string }{{"SMBIOS UUID", v.BIOSUUID}, {"VM UUID", v.InstanceUUID}} {
		u := normaliseUUID(col.value)
		if u == "" {
			continue
		}
		for i, c := range cl {
			if field, ok := c.uuids[u]; ok {
				if _, seen := out[i]; !seen {
					out[i] = fmt.Sprintf("%s equals the file's %s", field, col.name)
				}
			}
		}
	}
	return out
}

func fitMAC(v *VM, cl []*clusterVM) map[int]string {
	out := map[int]string{}
	for _, n := range v.NICs {
		m := normaliseMAC(n.MAC)
		if m == "" {
			continue
		}
		for i, c := range cl {
			if containsString(c.macs, m) {
				if _, seen := out[i]; !seen {
					out[i] = "both have the MAC address " + m
				}
			}
		}
	}
	return out
}

func fitName(v *VM, cl []*clusterVM) map[int]string {
	out := map[int]string{}
	if v.Name == "" {
		return out
	}
	renamed := ChangeVmName(v.Name)
	for i, c := range cl {
		switch {
		case strings.EqualFold(c.ref.Name, v.Name):
			out[i] = "same name, ignoring case"
		case c.ref.Name == renamed:
			out[i] = "the name Forklift gives a VM called this: renamed to " + renamed
		}
	}
	return out
}

// compare lists what differs between a matched pair. A fact that one side does
// not know is not compared, and is named in the second result.
func compare(v *VM, c *clusterVM) (diffs []Difference, notCompared []string) {
	add := func(field, a, b string) { diffs = append(diffs, Difference{field, a, b}) }
	skip := func(field string) { notCompared = append(notCompared, field) }

	if v.CPUs != Unknown && c.vcpus != Unknown {
		if v.CPUs != c.vcpus {
			add("vCPUs", fmt.Sprint(v.CPUs), fmt.Sprint(c.vcpus))
		}
	} else {
		skip("vCPUs")
	}
	if v.Sockets != Unknown && v.CoresPerSocket != Unknown && c.sockets != Unknown && c.cores != Unknown {
		if v.Sockets != c.sockets || v.CoresPerSocket != c.cores {
			add("Sockets x cores", fmt.Sprintf("%d x %d", v.Sockets, v.CoresPerSocket), fmt.Sprintf("%d x %d", c.sockets, c.cores))
		}
	} else {
		skip("Sockets x cores")
	}
	if v.MemoryMiB != Unknown && c.memoryMiB != Unknown {
		if v.MemoryMiB != c.memoryMiB {
			add("Memory (MiB)", fmt.Sprint(v.MemoryMiB), fmt.Sprint(c.memoryMiB))
		}
	} else {
		skip("Memory (MiB)")
	}

	vDisks := int64(len(v.Disks))
	if vDisks == 0 {
		vDisks = v.DiskCount
	}
	if vDisks != Unknown && vDisks != 0 || len(c.disks) > 0 {
		if vDisks != int64(len(c.disks)) {
			add("Disk count", fmt.Sprint(vDisks), fmt.Sprint(len(c.disks)))
		}
	}
	vSizes, vKnown := sizes(v.Disks)
	if vKnown && len(v.Disks) > 0 && allKnown(c.disks) && len(c.disks) > 0 {
		cs := append([]int64(nil), c.disks...)
		sort.Slice(cs, func(i, j int) bool { return cs[i] < cs[j] })
		if joinInts(vSizes) != joinInts(cs) {
			add("Disk sizes (MiB)", joinInts(vSizes), joinInts(cs))
		}
	} else if len(v.Disks) > 0 || len(c.disks) > 0 {
		skip("Disk sizes (MiB)")
	}

	if len(v.NICs) != c.nics {
		add("NIC count", fmt.Sprint(len(v.NICs)), fmt.Sprint(c.nics))
	}
	vm, cm := macSet(v), uniqueSorted(c.macs)
	if strings.Join(vm, ", ") != strings.Join(cm, ", ") {
		add("MAC addresses", listOrNone(vm), listOrNone(cm))
	}

	if c.ipsKnown {
		vi, ci := vmwareIPs(v), uniqueSorted(c.ips)
		if strings.Join(vi, ", ") != strings.Join(ci, ", ") {
			add("IP addresses", listOrNone(vi), listOrNone(ci))
		}
	} else {
		skip("IP addresses")
	}

	vos, cos := osFamily(firstNonEmpty(v.OSTools, v.OS)), osFamily(c.os)
	if vos != "" && cos != "" {
		if vos != cos {
			add("Operating system", firstNonEmpty(v.OSTools, v.OS), c.os)
		}
	} else {
		skip("Operating system")
	}
	return diffs, notCompared
}

func sizes(d []Disk) (sorted []int64, known bool) {
	for _, x := range d {
		if x.CapacityMiB == Unknown {
			return nil, false
		}
		sorted = append(sorted, x.CapacityMiB)
	}
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	return sorted, true
}

func allKnown(l []int64) bool {
	for _, n := range l {
		if n == Unknown {
			return false
		}
	}
	return true
}

func joinInts(l []int64) string {
	parts := make([]string, len(l))
	for i, n := range l {
		parts[i] = fmt.Sprint(n)
	}
	return strings.Join(parts, ", ")
}

func uniqueSorted(l []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range l {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

func macSet(v *VM) []string {
	var l []string
	for _, n := range v.NICs {
		if m := normaliseMAC(n.MAC); m != "" {
			l = append(l, m)
		}
	}
	return uniqueSorted(l)
}

func vmwareIPs(v *VM) []string {
	var l []string
	for _, n := range v.NICs {
		l = append(l, n.IPs...)
	}
	if len(l) == 0 && v.PrimaryIP != "" {
		l = append(l, v.PrimaryIP)
	}
	return uniqueSorted(l)
}

func listOrNone(l []string) string {
	if len(l) == 0 {
		return "none"
	}
	return strings.Join(l, ", ")
}

// osFamily says whether an OS name is Windows or Linux; "" for anything else, or
// for no name. Names differ between VMware and the guest agent for the same
// system, so only a change of family is reported.
func osFamily(name string) string {
	l := strings.ToLower(name)
	switch {
	case strings.Contains(l, "windows"):
		return "Windows"
	}
	for _, w := range []string{"linux", "red hat", "rhel", "centos", "ubuntu", "debian", "fedora", "suse", "rocky", "alma", "coreos"} {
		if strings.Contains(l, w) {
			return "Linux"
		}
	}
	return ""
}
