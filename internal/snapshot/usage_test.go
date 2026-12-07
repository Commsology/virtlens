package snapshot_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func TestChangingTheMetricsSampleKeepsTheUsageSampleAndTheOtherWayRound(t *testing.T) {
	usage := &metrics.Sample{WindowDays: 7}
	live := metrics.NewConnected()
	s := (&snapshot.Snapshot{}).WithUsage(usage).WithMetrics(live)
	if s.Usage != usage || s.Metrics != live {
		t.Fatalf("usage %p metrics %p", s.Usage, s.Metrics)
	}
	s = s.WithUsage(nil)
	if s.Usage != nil || s.Metrics != live {
		t.Fatal("replacing usage lost the metrics sample")
	}
}
