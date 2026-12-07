package metricsread_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
	"github.com/neil1taylor/virtlens/internal/metricsread"
)

func usageAnswers() map[string]json.RawMessage {
	return map[string]json.RawMessage{
		"u1-cpu-p95": fakeprom.Vector([]string{"namespace", "team-a", "name", "a1", "0.4"}, []string{"namespace", "team-b", "name", "b1", "2"}),
	}
}

func TestAUserWithTheRightReadsUsageOverTheConfiguredWindowOnTheWebPort(t *testing.T) {
	web := fakeprom.New(usageAnswers(), fakeprom.Options{})
	defer web.Close()
	k := newKube(t, true, "")
	r := metricsread.New(metrics.NewFetcher(metrics.Options{WebURL: web.URL, Timeout: 5 * time.Second}))
	r.SetWindowDays(14)
	s := r.Usage(context.Background(), k.cfg("tok"), snap(true, nil, "team-a"))
	if s.State != metrics.Connected || s.WindowDays != 14 {
		t.Fatalf("%q window %d: %s", s.State, s.WindowDays, s.Reason)
	}
	for _, q := range web.Requests() {
		if q.Authorization != "Bearer tok" || !strings.Contains(q.PromQL, "[14d:5m]") {
			t.Errorf("request %+v", q)
		}
	}
	if v, ok := s.CPUP95("team-b", "b1"); !ok || v != 2 {
		t.Errorf("%v %v", v, ok)
	}
}

func TestAUserWithoutTheRightReadsUsageOnlyForTheirNamespacesOnTheTenancyPort(t *testing.T) {
	web := fakeprom.New(usageAnswers(), fakeprom.Options{})
	tenancy := fakeprom.New(usageAnswers(), fakeprom.Options{Tenancy: true})
	defer web.Close()
	defer tenancy.Close()
	k := newKube(t, false, "")
	r := metricsread.New(metrics.NewFetcher(metrics.Options{WebURL: web.URL, TenancyURL: tenancy.URL, Timeout: 5 * time.Second}))
	s := r.Usage(context.Background(), k.cfg("limited"), snap(false, []string{"team-a"}, "team-a"))
	if len(web.Requests()) != 0 {
		t.Fatalf("the web port was asked: %v", web.Requests())
	}
	if _, ok := s.CPUP95("team-b", "b1"); ok {
		t.Error("another team's figure reached a team-a user")
	}
	if v, ok := s.CPUP95("team-a", "a1"); !ok || v != 0.4 {
		t.Errorf("%v %v", v, ok)
	}
}

func TestTheDefaultWindowIsSevenDays(t *testing.T) {
	web := fakeprom.New(usageAnswers(), fakeprom.Options{})
	defer web.Close()
	k := newKube(t, true, "")
	r := metricsread.New(metrics.NewFetcher(metrics.Options{WebURL: web.URL, Timeout: 5 * time.Second}))
	if s := r.Usage(context.Background(), k.cfg("tok"), snap(true, nil, "team-a")); s.WindowDays != 7 {
		t.Fatalf("window %d", s.WindowDays)
	}
}
