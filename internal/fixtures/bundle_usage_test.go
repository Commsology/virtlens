package fixtures_test

import (
	"encoding/json"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
)

func usageBundle(version string) *fixtures.Bundle {
	return &fixtures.Bundle{
		Meta: fixtures.Meta{VirtLensVersion: version},
		Prometheus: map[string]json.RawMessage{
			"m1-cpu-used":  fakeprom.Vector([]string{"namespace", "a", "name", "vm", "0.5"}),
			"u1-cpu-p95":   fakeprom.Vector([]string{"namespace", "a", "name", "vm", "0.8"}),
			"u4-retention": fakeprom.Vector([]string{"2592000"}),
		},
	}
}

func TestTheUsageAnswersOfABundleGoToTheUsageSampleAndTheRestToTheMetricsSample(t *testing.T) {
	s := usageBundle("1.0.0").Snapshot()
	if v, ok := s.Metrics.VM("m1-cpu-used", "a", "vm"); !ok || v != 0.5 {
		t.Errorf("metrics: %v %v", v, ok)
	}
	if _, ok := s.Metrics.CPUP95("a", "vm"); ok {
		t.Error("the metrics sample holds a usage answer")
	}
	if v, ok := s.Usage.CPUP95("a", "vm"); !ok || v != 0.8 {
		t.Errorf("usage: %v %v", v, ok)
	}
	if s.Usage.WindowDays != 7 || s.Usage.State != metrics.Connected {
		t.Errorf("usage sample: %+v", s.Usage)
	}
	if s.Usage.Reason != "" {
		t.Errorf("a recorded bundle's usage is not called sample data: %q", s.Usage.Reason)
	}
}

func TestOnlyADemoBundleCallsItsUsageSampleData(t *testing.T) {
	if got := usageBundle(fixtures.DemoVersion).Snapshot().Usage.Reason; got != fixtures.SampleUsageNote {
		t.Errorf("reason %q", got)
	}
}

func TestABundleWithNoUsageAnswerHasNoUsageSample(t *testing.T) {
	b := usageBundle("1.0.0")
	delete(b.Prometheus, "u1-cpu-p95")
	delete(b.Prometheus, "u4-retention")
	if b.Snapshot().Usage != nil {
		t.Error("a usage sample from no usage answer")
	}
}
