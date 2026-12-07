package tables_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/health"
)

// VM017 is one finding for each namespace. Counted by hand from the demo: dev,
// edge and data hold VMs with no limit and no LimitRange default (16, 11 and 7
// VMs); prod has a default. Of 79 findings VM017 is 3, not 34 of 110.
func TestTheDemoShowsVM017OncePerNamespaceAndItDoesNotCrowdTheOthers(t *testing.T) {
	var vm017 []health.Finding
	total := 0
	for _, f := range health.Run(demo.Snapshot()).Findings {
		total++
		if f.CheckID == "VM017" {
			vm017 = append(vm017, f)
		}
	}
	want := map[string]int{"dev": 16, "edge": 11, "data": 7}
	if len(vm017) != len(want) {
		t.Fatalf("%d VM017 findings, want %d", len(vm017), len(want))
	}
	for _, f := range vm017 {
		if len(f.Related) != want[f.Object.Namespace] {
			t.Errorf("%s lists %d VMs, want %d", f.Object.Namespace, len(f.Related), want[f.Object.Namespace])
		}
	}
	if total != 79 {
		t.Errorf("%d findings, want 79", total)
	}
}
