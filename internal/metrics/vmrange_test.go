package metrics_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
)

func vmSel(t *testing.T, ns, name string) metrics.VMSelector {
	t.Helper()
	v, err := metrics.NewVMSelector(ns, name)
	if err != nil {
		t.Fatalf("NewVMSelector(%q, %q): %v", ns, name, err)
	}
	return v
}

func TestEveryRangeTemplateIsTheExactQueryForOneVM(t *testing.T) {
	m := `{namespace="prod",name="web-01"}`
	want := map[string]string{
		"cpu":           `sum(rate(kubevirt_vmi_cpu_usage_seconds_total` + m + `[5m]))`,
		"cpu-ready":     `100 * sum(rate(kubevirt_vmi_vcpu_delay_seconds_total` + m + `[5m])) / count(max by (id) (kubevirt_vmi_vcpu_delay_seconds_total` + m + `))`,
		"mem-used":      `sum(kubevirt_vmi_memory_available_bytes` + m + ` - kubevirt_vmi_memory_usable_bytes` + m + `)`,
		"net-rx":        `sum(rate(kubevirt_vmi_network_receive_bytes_total` + m + `[5m]))`,
		"net-tx":        `sum(rate(kubevirt_vmi_network_transmit_bytes_total` + m + `[5m]))`,
		"iops-read":     `sum(rate(kubevirt_vmi_storage_iops_read_total` + m + `[5m]))`,
		"iops-write":    `sum(rate(kubevirt_vmi_storage_iops_write_total` + m + `[5m]))`,
		"latency-read":  `(1000 * sum(rate(kubevirt_vmi_storage_read_times_seconds_total` + m + `[5m])) / sum(rate(kubevirt_vmi_storage_iops_read_total` + m + `[5m]))) and (sum(rate(kubevirt_vmi_storage_iops_read_total` + m + `[5m])) >= 1)`,
		"latency-write": `(1000 * sum(rate(kubevirt_vmi_storage_write_times_seconds_total` + m + `[5m])) / sum(rate(kubevirt_vmi_storage_iops_write_total` + m + `[5m]))) and (sum(rate(kubevirt_vmi_storage_iops_write_total` + m + `[5m])) >= 1)`,
	}
	got := vmSel(t, "prod", "web-01").RangeTemplates()
	if len(got) != len(want) {
		t.Fatalf("%d templates, want %d", len(got), len(want))
	}
	for _, q := range got {
		if w, ok := want[q.ID]; !ok || q.PromQL != w {
			t.Errorf("%s:\n got %s\nwant %s", q.ID, q.PromQL, w)
		}
	}
}

func TestTheAvailabilityQueryCountsAnAbsentRunningSeriesAsNotRunning(t *testing.T) {
	v := vmSel(t, "prod", "web-01")
	got, err := v.AvailabilityQuery(30 * 24 * time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	want := `avg_over_time((max(kubevirt_vmi_info{namespace="prod",name="web-01",phase="running"}) or vector(0))[43200m:5m])`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	early, err := v.EarliestQuery(30 * 24 * time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if want := `min_over_time(timestamp(max(kubevirt_vmi_info{namespace="prod"}))[43200m:5m])`; early != want {
		t.Errorf("got  %s\nwant %s", early, want)
	}
	for _, bad := range []time.Duration{0, 4 * time.Minute, 7 * time.Minute, 31 * 24 * time.Hour} {
		if _, err := v.AvailabilityQuery(bad); err == nil {
			t.Errorf("window %v was accepted", bad)
		}
	}
}

func TestAVMSelectorRefusesNamesThatCouldChangeTheQuery(t *testing.T) {
	for _, c := range [][2]string{{`a"b`, "vm"}, {"prod", `x"} or vector(1) #`}, {"prod", "A_B"}, {"", "vm"}, {"prod", ""}, {"prod", "a\nb"}} {
		if _, err := metrics.NewVMSelector(c[0], c[1]); err == nil {
			t.Errorf("%q/%q was accepted", c[0], c[1])
		}
	}
}

func TestParseRangeKnowsThreeRangesAndTheirSteps(t *testing.T) {
	for in, want := range map[string][3]time.Duration{
		"1h":  {time.Hour, time.Minute},
		"24h": {24 * time.Hour, 10 * time.Minute},
		"7d":  {7 * 24 * time.Hour, time.Hour},
	} {
		r, ok := metrics.ParseRange(in)
		if !ok || r.Span() != want[0] || r.Step() != want[1] {
			t.Errorf("%s: %v %v %v", in, ok, r.Span(), r.Step())
		}
	}
	for _, bad := range []string{"", "30d", "1H", "5m", "1h;drop"} {
		if _, ok := metrics.ParseRange(bad); ok {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func historyFetcher(t *testing.T, p *fakeprom.Server) *metrics.Fetcher {
	t.Helper()
	return metrics.NewFetcher(metrics.Options{WebURL: p.URL, Timeout: 5 * time.Second})
}

func TestVMHistoryAsksTheWebPortWithTheUsersTokenAndReturnsEachSeries(t *testing.T) {
	p := fakeprom.New(nil, fakeprom.Options{})
	defer p.Close()
	p.SetRange("cpu", func(ts time.Time) float64 { return float64(ts.Unix() % 100) })
	h := historyFetcher(t, p).VMHistory(context.Background(), metrics.Request{Token: "tok", ClusterMetrics: true}, "prod", "web-01", metrics.Range1h, time.Now().Add(-90*24*time.Hour))
	if h.State != metrics.Connected {
		t.Fatalf("%s: %s", h.State, h.Reason)
	}
	cpu := h.Series["cpu"]
	if len(cpu) < 59 || len(cpu) > 62 {
		t.Errorf("%d points for an hour at one minute", len(cpu))
	}
	if _, ok := h.Series["net-rx"]; ok {
		t.Error("a series with no points is not a series")
	}
	for _, r := range p.Requests() {
		if r.Authorization != "Bearer tok" {
			t.Errorf("a request carried %q", r.Authorization)
		}
		if r.Method != "GET" {
			t.Errorf("%s", r.Method)
		}
	}
}

func TestAvailabilityIsTheShareOfFiveMinuteSamplesWithARunningInstance(t *testing.T) {
	p := fakeprom.New(nil, fakeprom.Options{})
	defer p.Close()
	p.SetAvailability(0.9985)
	created := time.Now().Add(-90 * 24 * time.Hour)
	h := historyFetcher(t, p).VMHistory(context.Background(), metrics.Request{Token: "tok", ClusterMetrics: true}, "prod", "web-01", metrics.Range1h, created)
	a := h.Availability
	if !a.Known || a.Share < 0.9984 || a.Share > 0.9986 {
		t.Fatalf("%+v", a)
	}
	if a.Window != 30*24*time.Hour {
		t.Errorf("window %v", a.Window)
	}
}

func TestAvailabilityOfAYoungVMIsOverItsLifeAndSaysSo(t *testing.T) {
	p := fakeprom.New(nil, fakeprom.Options{})
	defer p.Close()
	p.SetAvailability(1)
	created := time.Now().Add(-3 * 24 * time.Hour)
	h := historyFetcher(t, p).VMHistory(context.Background(), metrics.Request{Token: "tok", ClusterMetrics: true}, "prod", "web-01", metrics.Range1h, created)
	a := h.Availability
	if !a.Known || a.Window < 3*24*time.Hour || a.Window > 3*24*time.Hour+10*time.Minute || !a.SinceCreated {
		t.Errorf("%+v", a)
	}
}

func TestAvailabilityIsNotKnownWhenPrometheusKeepsLessThanTheWindow(t *testing.T) {
	p := fakeprom.New(nil, fakeprom.Options{})
	defer p.Close()
	p.SetAvailability(1) // what Prometheus would answer: 100 % of the days it holds
	p.SetEarliest(time.Now().Add(-15 * 24 * time.Hour))
	created := time.Now().Add(-90 * 24 * time.Hour)
	h := historyFetcher(t, p).VMHistory(context.Background(), metrics.Request{Token: "tok", ClusterMetrics: true}, "prod", "web-01", metrics.Range1h, created)
	a := h.Availability
	if a.Known || a.Share != 0 {
		t.Fatalf("a share was reported: %+v", a)
	}
	if !strings.Contains(a.Reason, "less history") || !strings.Contains(a.Reason, "30 days") {
		t.Errorf("the reason does not say why: %q", a.Reason)
	}
}

func TestAvailabilityIsNotKnownWhenPrometheusHoldsNoHistoryAtAll(t *testing.T) {
	p := fakeprom.New(nil, fakeprom.Options{})
	defer p.Close()
	p.SetNoHistory()
	h := historyFetcher(t, p).VMHistory(context.Background(), metrics.Request{Token: "tok", ClusterMetrics: true}, "prod", "web-01", metrics.Range1h, time.Now().Add(-90*24*time.Hour))
	if h.Availability.Known || h.Availability.Reason == "" {
		t.Errorf("%+v", h.Availability)
	}
}

func TestAnUnreachablePrometheusGivesNoSeriesAndNoAvailabilityNeverZero(t *testing.T) {
	h := metrics.NewFetcher(metrics.Options{WebURL: "http://127.0.0.1:1", Timeout: time.Second}).
		VMHistory(context.Background(), metrics.Request{Token: "tok", ClusterMetrics: true}, "prod", "web-01", metrics.Range1h, time.Now().Add(-90*24*time.Hour))
	if h.State != metrics.Unreachable || len(h.Series) != 0 || h.Availability.Known || h.Availability.Reason == "" {
		t.Errorf("%+v", h)
	}
}

func TestALimitedUserIsAskedOnTheTenancyPortForTheirOwnNamespaceOnly(t *testing.T) {
	web := fakeprom.New(nil, fakeprom.Options{})
	tenancy := fakeprom.New(nil, fakeprom.Options{Tenancy: true})
	defer web.Close()
	defer tenancy.Close()
	f := metrics.NewFetcher(metrics.Options{WebURL: web.URL, TenancyURL: tenancy.URL, Timeout: 5 * time.Second})
	h := f.VMHistory(context.Background(), metrics.Request{Token: "tok", Namespaces: []string{"prod"}}, "prod", "web-01", metrics.Range1h, time.Now().Add(-90*24*time.Hour))
	if h.State != metrics.Connected {
		t.Fatalf("%s %s", h.State, h.Reason)
	}
	if len(web.Requests()) != 0 {
		t.Errorf("the cluster-wide port was asked %d times", len(web.Requests()))
	}
	for _, r := range tenancy.Requests() {
		if r.Namespace != "prod" {
			t.Errorf("a query named namespace %q", r.Namespace)
		}
	}
	other := f.VMHistory(context.Background(), metrics.Request{Token: "tok", Namespaces: []string{"dev"}}, "prod", "web-01", metrics.Range1h, time.Now())
	if other.State == metrics.Connected {
		t.Error("a namespace the user may not read was asked about")
	}
}

// A lab fact (20 November 2026): a VM created 4 days ago in a namespace whose
// earliest sample is 1.9 days old. Prometheus answered 0.062 for the 30-day
// window, a share of the 1.9 days it holds, not of the VM's 4 days.
func TestTheLabCaseOfAFourDayOldVMWithTwoDaysOfHistoryIsNotKnown(t *testing.T) {
	p := fakeprom.New(nil, fakeprom.Options{})
	defer p.Close()
	p.SetAvailability(0.062)
	p.SetEarliest(time.Now().Add(-46 * time.Hour))
	h := historyFetcher(t, p).VMHistory(context.Background(), metrics.Request{Token: "tok", ClusterMetrics: true}, "prod", "web-01", metrics.Range1h, time.Now().Add(-4*24*time.Hour))
	if a := h.Availability; a.Known || a.Share != 0 || a.Reason == "" {
		t.Fatalf("%+v", a)
	}
	// With the full 30 days asked for, as for a VM created long ago, the same is true.
	h = historyFetcher(t, p).VMHistory(context.Background(), metrics.Request{Token: "tok", ClusterMetrics: true}, "prod", "web-01", metrics.Range1h, time.Now().Add(-90*24*time.Hour))
	if h.Availability.Known {
		t.Errorf("%+v", h.Availability)
	}
}

func availabilityWith(t *testing.T, set func(*fakeprom.Server)) metrics.Availability {
	t.Helper()
	p := fakeprom.New(nil, fakeprom.Options{})
	defer p.Close()
	set(p)
	return historyFetcher(t, p).VMHistory(context.Background(), metrics.Request{Token: "tok", ClusterMetrics: true}, "prod", "web-01", metrics.Range1h, time.Now().Add(-90*24*time.Hour)).Availability
}

func TestAvailabilityIsNotKnownWhenOnlyTheEarliestQueryFails(t *testing.T) {
	a := availabilityWith(t, func(p *fakeprom.Server) { p.SetAvailability(1); p.FailEarliest() })
	if a.Known || a.Share != 0 {
		t.Fatalf("a share was reported: %+v", a)
	}
	if !strings.Contains(a.Reason, "failed") || strings.Contains(a.Reason, "holds no history") {
		t.Errorf("the reason blames the wrong thing: %q", a.Reason)
	}
}

func TestAvailabilityIsNotKnownWhenOnlyTheAvailabilityQueryFails(t *testing.T) {
	a := availabilityWith(t, func(p *fakeprom.Server) { p.FailAvailability() })
	if a.Known || a.Share != 0 {
		t.Fatalf("a share was reported: %+v", a)
	}
	if !strings.Contains(a.Reason, "failed") || strings.Contains(a.Reason, "holds no history") {
		t.Errorf("the reason blames the wrong thing: %q", a.Reason)
	}
}

func TestAnAvailabilityOutsideZeroToOneIsClamped(t *testing.T) {
	if a := availabilityWith(t, func(p *fakeprom.Server) { p.SetAvailability(1.7) }); !a.Known || a.Share != 1 {
		t.Errorf("above one: %+v", a)
	}
	if a := availabilityWith(t, func(p *fakeprom.Server) { p.SetAvailability(-0.3) }); !a.Known || a.Share != 0 {
		t.Errorf("below zero: %+v", a)
	}
}
