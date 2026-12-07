package metrics_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
)

func TestTheShortHistorySentenceNamesTheDaysHeldAndTheDaysNeededForEachReport(t *testing.T) {
	got := metrics.ShortHistory(46*time.Hour, metrics.Need{Days: 30, For: "availability"}, metrics.Need{Days: 7, For: "right-sizing"})
	want := "Prometheus keeps 1.9 days of data, fewer than the 30 needed for availability and the 7 needed for right-sizing."
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestTheClusterWideSampleAsksHowMuchHistoryPrometheusHoldsOverThirtyDays(t *testing.T) {
	q, ok := find(metrics.Templates(sel(t, "")), "m23-retention")
	want := `time() - min_over_time(timestamp(count(up))[30d:5m])`
	if !ok || q.PromQL != want || !q.ClusterOnly {
		t.Errorf("got %+v (found %v), want cluster-only %q", q, ok, want)
	}
	if _, ok := find(metrics.Templates(sel(t, "prod")), "m23-retention"); ok {
		t.Error("a namespace's user must not be asked about Prometheus itself")
	}
}

func TestTheClusterWideSampleReportsRetentionFromItsOwnQuery(t *testing.T) {
	s := metrics.FromRecorded(map[string]json.RawMessage{"m23-retention": fakeprom.Vector([]string{"161696"})}, time.Time{})
	got, ok := s.Retention()
	if !ok || got != 161696*time.Second {
		t.Errorf("retention %v %v", got, ok)
	}
	if _, ok := metrics.FromRecorded(map[string]json.RawMessage{}, time.Time{}).Retention(); ok {
		t.Error("no answer was read as a retention")
	}
}

func TestAvailabilityShortfallSaysHowManyDaysPrometheusHolds(t *testing.T) {
	p := fakeprom.New(nil, fakeprom.Options{})
	defer p.Close()
	p.SetAvailability(1)
	p.SetEarliest(time.Now().Add(-46 * time.Hour))
	h := historyFetcher(t, p).VMHistory(context.Background(), metrics.Request{Token: "tok", ClusterMetrics: true}, "prod", "web-01", metrics.Range1h, time.Now().Add(-90*24*time.Hour))
	a := h.Availability
	if a.Known {
		t.Fatalf("a partial window was shown as the full one: %+v", a)
	}
	for _, want := range []string{"1.9 days", "30 days"} {
		if !strings.Contains(a.Reason, want) {
			t.Errorf("the reason lacks %q: %s", want, a.Reason)
		}
	}
	if !a.ShortHistory {
		t.Error("a caller that can read the monitoring configuration is not told the reason is a short history")
	}
}
