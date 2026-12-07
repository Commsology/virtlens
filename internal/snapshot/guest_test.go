package snapshot_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/guest"
	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func TestWithGuestSharesTheObjectsAndKeepsTheOtherSamples(t *testing.T) {
	base := &snapshot.Snapshot{Seq: 7, Objects: map[string][]snapshot.Object{"nodes": {{}}}, Metrics: metrics.NewConnected(), Usage: metrics.NewConnected()}
	g := &guest.Set{Loading: true}
	got := base.WithGuest(g)
	if got.Guest != g {
		t.Fatal("the guest set was not attached")
	}
	if got.Seq != 7 || len(got.Objects["nodes"]) != 1 || got.Metrics != base.Metrics || got.Usage != base.Usage {
		t.Errorf("WithGuest changed more than the guest set: %+v", got)
	}
	if base.Guest != nil {
		t.Error("the original snapshot was changed")
	}
}

func TestOtherWithMethodsKeepTheGuestSet(t *testing.T) {
	g := &guest.Set{}
	base := (&snapshot.Snapshot{}).WithGuest(g)
	if base.WithMetrics(metrics.NewConnected()).Guest != g {
		t.Error("WithMetrics dropped the guest set")
	}
	if base.WithUsage(metrics.NewConnected()).Guest != g {
		t.Error("WithUsage dropped the guest set")
	}
}
