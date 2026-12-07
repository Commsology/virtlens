package collector_test

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// VMs made from one template carry the same spec. The read holds that spec once, across pages, so that a read of a
// large estate does not hold every copy while it runs.
func TestAReadHoldsTheSpecOfVMsMadeFromOneTemplateOnce(t *testing.T) {
	l := newListing(t, map[string]int{"virtualmachines": 1200})
	l.spec = map[string]any{"template": map[string]any{"spec": map[string]any{"domain": map[string]any{"cpu": map[string]any{"cores": float64(2)}}}}}
	snap, err := collector.New(collector.Options{PageSize: 500, MaxObjectsPerKind: 5000}).Collect(context.Background(), l.cfg(), true)
	if err != nil {
		t.Fatal(err)
	}
	vms := snap.VMs()
	if len(vms) != 1200 {
		t.Fatalf("%d VMs", len(vms))
	}
	first, last := vms[0].Map("spec"), vms[len(vms)-1].Map("spec")
	if first == nil || reflect.ValueOf(first).Pointer() != reflect.ValueOf(last).Pointer() {
		t.Error("the first and the last VM, read in different pages, hold their equal spec twice")
	}
	if vms[0].Str("metadata", "name") == vms[1].Str("metadata", "name") {
		t.Error("two VMs became one")
	}
	if cores := last.Map("template", "spec", "domain", "cpu")["cores"]; fmt.Sprint(cores) != "2" {
		t.Errorf("the shared spec changed: %v", cores)
	}
}

// The byte cap counts the objects as they were decoded, so sharing never lets a read pass a limit it would have
// stopped at: a capped kind is still not kept.
func TestSharingDoesNotLetAReadPassTheByteCap(t *testing.T) {
	l := newListing(t, map[string]int{"virtualmachines": 3000})
	l.spec = map[string]any{"template": map[string]any{"spec": map[string]any{"note": string(make([]byte, 4000))}}}
	snap, err := collector.New(collector.Options{PageSize: 500, MaxObjectsPerKind: 5000, MaxSnapshotBytes: 2 << 20}).Collect(context.Background(), l.cfg(), true)
	if err != nil {
		t.Fatal(err)
	}
	if r, ok := capOf(snap, snapshot.ResVMs); !ok || r.CappedMiB == 0 || len(snap.VMs()) != 0 {
		t.Errorf("the kind went over the byte cap and must not be kept: %+v held=%d", r, len(snap.VMs()))
	}
}
