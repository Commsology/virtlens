package demo

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func TestBundleWithVMsHasEveryVMWithItsInstanceAndClaim(t *testing.T) {
	const n = 2000
	s := BundleWithVMs(1, n).Snapshot()
	if got := len(s.VMs()); got != n {
		t.Fatalf("%d VMs, want %d", got, n)
	}
	seen, spaces, nodes := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, vm := range s.VMs() {
		id := vm.Str("metadata", "namespace") + "/" + vm.Str("metadata", "name")
		if seen[id] {
			t.Fatalf("%s appears twice", id)
		}
		seen[id] = true
		spaces[vm.Str("metadata", "namespace")] = true
	}
	for _, vmi := range s.VMIs() {
		if n := vmi.Str("status", "nodeName"); n != "" {
			nodes[n] = true
		}
		if !seen[vmi.Str("metadata", "namespace")+"/"+vmi.Str("metadata", "name")] {
			t.Fatalf("an instance has no VM: %s", vmi.Str("metadata", "name"))
		}
	}
	if len(spaces) < 30 {
		t.Fatalf("%d namespaces: a 2 000 VM estate is spread over many", len(spaces))
	}
	if len(nodes) != nodeCount {
		t.Fatalf("running VMs are on %d nodes, want %d", len(nodes), nodeCount)
	}
	claims := map[string]bool{}
	for _, p := range s.Of(snapshot.ResPVCs) {
		claims[p.Str("metadata", "namespace")+"/"+p.Str("metadata", "name")] = true
	}
	for _, vm := range s.VMs() {
		ns, name := vm.Str("metadata", "namespace"), vm.Str("metadata", "name")
		if name != "" && !claims[ns+"/"+name+"-rootdisk"] {
			t.Fatalf("%s/%s has no root disk claim", ns, name)
		}
	}
}

func TestBundleWithVMsIsTheSameForTheSameSeed(t *testing.T) {
	a, b := BundleWithVMs(1, 300).Snapshot(), BundleWithVMs(1, 300).Snapshot()
	if len(a.VMs()) != 300 || len(b.VMs()) != 300 || a.VMs()[250].Str("metadata", "name") != b.VMs()[250].Str("metadata", "name") {
		t.Fatal("two builds of one seed differ")
	}
}
