package migrationcheck

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// families are the instance type families offered by default, in the order that
// breaks a tie.
var families = []string{"u1", "o1", "cx1", "m1"}

type instanceType struct {
	name      string
	cpus      int64
	memoryMiB int64
}

func (t instanceType) ratio() float64 { return float64(t.memoryMiB) / float64(t.cpus) }

// clusterInstanceTypes are the cluster-wide instance types of the four families,
// read from the cluster, with their own CPU and memory.
func clusterInstanceTypes(s *snapshot.Snapshot) []instanceType {
	var out []instanceType
	for _, o := range s.Of(snapshot.ResClusterInstancetypes) {
		name := o.Str("metadata", "name")
		family, _, _ := strings.Cut(name, ".")
		if !containsString(families, family) {
			continue
		}
		cpus, ok := o.Int("spec", "cpu", "guest")
		mem, mok := quantityMiB(o.Str("spec", "memory", "guest"))
		if !ok || !mok || cpus <= 0 || mem <= 0 {
			continue
		}
		out = append(out, instanceType{name, cpus, mem})
	}
	return out
}

// likelyInstanceType is the instance type whose memory per CPU is nearest the
// VM's, among those at least as big in CPU and memory; the smallest of those if
// several are as near. VirtLens's own rule: the families' ratios are taken from
// the cluster's instance types, none is assumed.
func likelyInstanceType(v *VM, types []instanceType) string {
	if v.CPUs == Unknown || v.CPUs <= 0 || v.MemoryMiB == Unknown || v.MemoryMiB <= 0 {
		return "not known: the file gives no CPU count or memory size"
	}
	if len(types) == 0 {
		return "not known: no u1, o1, cx1 or m1 instance type was read from the cluster"
	}
	want := float64(v.MemoryMiB) / float64(v.CPUs)
	var fit []instanceType
	for _, t := range types {
		if t.cpus >= v.CPUs && t.memoryMiB >= v.MemoryMiB {
			fit = append(fit, t)
		}
	}
	if len(fit) == 0 {
		return fmt.Sprintf("no instance type is large enough for %d vCPUs and %d MiB; set the CPU and memory on the VM", v.CPUs, v.MemoryMiB)
	}
	dist := func(t instanceType) float64 { return math.Abs(math.Log(t.ratio() / want)) }
	sort.SliceStable(fit, func(i, j int) bool {
		a, b := fit[i], fit[j]
		if da, db := dist(a), dist(b); math.Abs(da-db) > 1e-9 {
			return da < db
		}
		if sa, sb := a.cpus*a.memoryMiB, b.cpus*b.memoryMiB; sa != sb {
			return sa < sb
		}
		fa, fb := familyRank(a.name), familyRank(b.name)
		if fa != fb {
			return fa < fb
		}
		return a.name < b.name
	})
	t := fit[0]
	return fmt.Sprintf("%s (%d vCPUs, %d MiB)", t.name, t.cpus, t.memoryMiB)
}

func familyRank(name string) int {
	f, _, _ := strings.Cut(name, ".")
	for i, x := range families {
		if x == f {
			return i
		}
	}
	return len(families)
}

func containsString(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// quantityMiB reads a Kubernetes memory quantity as whole MiB.
func quantityMiB(q string) (int64, bool) {
	q = strings.TrimSpace(q)
	units := []struct {
		suffix string
		mib    float64
	}{{"Ti", 1 << 20}, {"Gi", 1 << 10}, {"Mi", 1}, {"Ki", 1.0 / 1024}, {"T", 1e12 / (1 << 20)}, {"G", 1e9 / (1 << 20)}, {"M", 1e6 / (1 << 20)}, {"k", 1e3 / (1 << 20)}}
	for _, u := range units {
		if n, ok := strings.CutSuffix(q, u.suffix); ok {
			var f float64
			if _, err := fmt.Sscanf(n, "%g", &f); err != nil {
				return 0, false
			}
			return int64(f*u.mib + 0.5), true
		}
	}
	var f float64
	if _, err := fmt.Sscanf(q, "%g", &f); err != nil || q == "" {
		return 0, false
	}
	return int64(f/(1<<20) + 0.5), true
}
