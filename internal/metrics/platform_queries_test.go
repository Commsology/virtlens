package metrics_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
)

// The queries the platform and Ceph checks ask. Each is a fixed
// cluster-wide template: none carries a namespace, none is sent to the tenancy
// port.
func TestThePlatformAndCephQueriesAreFixedClusterWideTemplates(t *testing.T) {
	want := map[string]string{
		"m18-hco-health":         `max(kubevirt_hco_system_health_status)`,
		"m15-ceph-health":        `max(ceph_health_status)`,
		"m15-ceph-health-detail": `max by (name,severity) (ceph_health_detail)`,
	}
	for id, promql := range want {
		q, ok := find(metrics.Templates(sel(t, "")), id)
		if !ok {
			t.Errorf("%s is not a template", id)
			continue
		}
		if q.PromQL != promql || !q.ClusterOnly {
			t.Errorf("%s: query %q cluster-only %v, want %q cluster-only true", id, q.PromQL, q.ClusterOnly, promql)
		}
		if _, ok := find(metrics.Templates(sel(t, "payroll-prod")), id); ok {
			t.Errorf("%s must not be asked in a namespace", id)
		}
	}
}

func sample(raw map[string]json.RawMessage) *metrics.Sample {
	return metrics.FromRecorded(raw, time.Unix(1700000000, 0))
}

func TestHCOHealthIsKnownOnlyWhenTheFigureWasRead(t *testing.T) {
	for _, c := range []struct {
		name   string
		s      *metrics.Sample
		status int
		known  bool
	}{
		{"healthy", sample(map[string]json.RawMessage{"m18-hco-health": fakeprom.Vector([]string{"0"})}), 0, true},
		{"critical", sample(map[string]json.RawMessage{"m18-hco-health": fakeprom.Vector([]string{"2"})}), 2, true},
		{"asked, no series", sample(map[string]json.RawMessage{"m18-hco-health": fakeprom.Vector()}), 0, false},
		{"not asked", sample(map[string]json.RawMessage{}), 0, false},
		{"no sample", nil, 0, false},
		{"unreachable", metrics.NewUnreachable("no route"), 0, false},
		{"loading", metrics.NewLoading(), 0, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if st, ok := c.s.HCOHealth(); st != c.status || ok != c.known {
				t.Errorf("status %d known %v, want %d %v", st, ok, c.status, c.known)
			}
		})
	}
}

func TestCephHealthAndItsFiringChecks(t *testing.T) {
	s := sample(map[string]json.RawMessage{
		"m15-ceph-health": fakeprom.Vector([]string{"1"}),
		"m15-ceph-health-detail": fakeprom.Vector(
			[]string{"name", "OSD_DOWN", "severity", "HEALTH_WARN", "1"},
			[]string{"name", "OSDMAP_FLAGS", "severity", "HEALTH_WARN", "0"},
			[]string{"name", "OSD_FULL", "severity", "HEALTH_ERR", "1"}),
	})
	if st, ok := s.CephHealth(); st != 1 || !ok {
		t.Errorf("health %d known %v", st, ok)
	}
	got := s.CephChecks()
	if len(got) != 2 || got[0].Name != "OSD_DOWN" || got[0].Severity != "HEALTH_WARN" || got[1].Name != "OSD_FULL" || got[1].Severity != "HEALTH_ERR" {
		t.Errorf("checks %+v: want the two with value above 0, by name", got)
	}
	if !s.Asked("m15-ceph-health") {
		t.Error("the figure was asked")
	}
	none := sample(map[string]json.RawMessage{"m15-ceph-health": fakeprom.Vector()})
	if _, ok := none.CephHealth(); ok {
		t.Error("an answer with no series is not a Ceph health figure")
	}
	if !none.Asked("m15-ceph-health") {
		t.Error("asked and answered empty is still asked")
	}
	if sample(map[string]json.RawMessage{}).Asked("m15-ceph-health") || (*metrics.Sample)(nil).Asked("m15-ceph-health") || metrics.NewUnreachable("x").Asked("m15-ceph-health") {
		t.Error("a figure that was not read must not count as asked")
	}
	if got := (*metrics.Sample)(nil).CephChecks(); len(got) != 0 {
		t.Errorf("no sample, checks %+v", got)
	}
}
