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

func window(t *testing.T, days int) metrics.Window {
	t.Helper()
	w, err := metrics.NewWindow(days)
	if err != nil {
		t.Fatalf("NewWindow(%d): %v", days, err)
	}
	return w
}

func TestAWindowIsWholeDaysFromOneToNinety(t *testing.T) {
	for _, d := range []int{1, 7, 90} {
		if w, err := metrics.NewWindow(d); err != nil || w.Days() != d {
			t.Errorf("NewWindow(%d) = %v, %v", d, w, err)
		}
	}
	for _, d := range []int{-1, 0, 91, 1000} {
		if _, err := metrics.NewWindow(d); err == nil {
			t.Errorf("NewWindow(%d) was accepted", d)
		}
	}
}

// Written out in full, as the instant templates are: a PromQL change must be a visible change here.
func TestEveryUsageTemplateIsTheExactQueryTheDataModelNames(t *testing.T) {
	cluster := metrics.UsageTemplates(sel(t, ""), window(t, 7))
	ns := metrics.UsageTemplates(sel(t, "payroll-prod"), window(t, 14))
	want := map[string][2]string{
		"u1-cpu-p95": {
			`quantile_over_time(0.95, (sum by (namespace,name) (rate(kubevirt_vmi_cpu_usage_seconds_total{}[5m])))[7d:5m])`,
			`quantile_over_time(0.95, (sum by (namespace,name) (rate(kubevirt_vmi_cpu_usage_seconds_total{namespace="payroll-prod"}[5m])))[14d:5m])`},
		"u2-mem-avg": {
			`avg_over_time((sum by (namespace,name) (kubevirt_vmi_memory_available_bytes{} - kubevirt_vmi_memory_usable_bytes{}))[7d:5m])`,
			`avg_over_time((sum by (namespace,name) (kubevirt_vmi_memory_available_bytes{namespace="payroll-prod"} - kubevirt_vmi_memory_usable_bytes{namespace="payroll-prod"}))[14d:5m])`},
		"u3-data-age": {
			`time() - min_over_time(timestamp(max by (namespace,name) (kubevirt_vmi_cpu_usage_seconds_total{}))[7d:5m])`,
			`time() - min_over_time(timestamp(max by (namespace,name) (kubevirt_vmi_cpu_usage_seconds_total{namespace="payroll-prod"}))[14d:5m])`},
		"u5-coverage": {
			`count_over_time(max by (namespace,name) (kubevirt_vmi_cpu_usage_seconds_total{})[7d:5m]) / 2016`,
			`count_over_time(max by (namespace,name) (kubevirt_vmi_cpu_usage_seconds_total{namespace="payroll-prod"})[14d:5m]) / 4032`},
	}
	for id, w := range want {
		if got := queryOf(cluster, id); got != w[0] {
			t.Errorf("%s cluster-wide:\n got %s\nwant %s", id, got, w[0])
		}
		if got := queryOf(ns, id); got != w[1] {
			t.Errorf("%s for one namespace:\n got %s\nwant %s", id, got, w[1])
		}
	}
	if got, want := queryOf(cluster, "u4-retention"), `time() - min_over_time(timestamp(count(up))[7d:5m])`; got != want {
		t.Errorf("u4-retention:\n got %s\nwant %s", got, want)
	}
	if queryOf(ns, "u4-retention") != "" {
		t.Error("a query about Prometheus itself is part of a namespace's set")
	}
	for _, q := range cluster {
		if len(q.By) == 0 && q.ID != "u4-retention" {
			t.Errorf("%s names no label", q.ID)
		}
	}
}

func queryOf(qs []metrics.Query, id string) string {
	for _, q := range qs {
		if q.ID == id {
			return q.PromQL
		}
	}
	return ""
}

func TestNoUserTextReachesAUsageQuery(t *testing.T) {
	if _, err := metrics.NewSelector(`a"} or vector(1) #`); err == nil {
		t.Fatal("a hostile namespace was accepted")
	}
	for _, q := range metrics.UsageTemplates(sel(t, "team-a"), window(t, 7)) {
		if strings.Count(q.PromQL, `"`)%2 != 0 || strings.Contains(q.PromQL, "vector(") {
			t.Errorf("%s: %s", q.ID, q.PromQL)
		}
	}
}

func usageAnswers() map[string]json.RawMessage {
	v := fakeprom.Vector
	return map[string]json.RawMessage{
		"u1-cpu-p95": v(
			[]string{"namespace", "team-a", "name", "a1", "0.4"},
			[]string{"namespace", "team-b", "name", "b1", "3"}),
		"u2-mem-avg": v([]string{"namespace", "team-a", "name", "a1", "1073741824"}),
		"u3-data-age": v(
			[]string{"namespace", "team-a", "name", "a1", "604800"},
			[]string{"namespace", "team-b", "name", "b1", "259200"}),
		"u4-retention": v([]string{"518400"}),
		"u5-coverage": v(
			[]string{"namespace", "team-a", "name", "a1", "0.97"},
			[]string{"namespace", "team-b", "name", "b1", "1.0003"}),
	}
}

func TestAUserWhoMayReadClusterMetricsReadsUsageOnTheWebPortWithTheirOwnToken(t *testing.T) {
	web := fakeprom.New(usageAnswers(), fakeprom.Options{})
	tenancy := fakeprom.New(usageAnswers(), fakeprom.Options{Tenancy: true})
	defer web.Close()
	defer tenancy.Close()
	s := newFetcher(web.URL, tenancy.URL).FetchUsage(context.Background(), metrics.Request{Token: "user-token", ClusterMetrics: true}, window(t, 7))
	if s.State != metrics.Connected {
		t.Fatalf("%q: %s", s.State, s.Reason)
	}
	if len(tenancy.Requests()) != 0 {
		t.Errorf("the tenancy port was asked: %v", tenancy.Requests())
	}
	reqs := web.Requests()
	if len(reqs) != 5 {
		t.Errorf("%d requests, want one per usage template", len(reqs))
	}
	for _, r := range reqs {
		if r.Authorization != "Bearer user-token" {
			t.Errorf("a request carried %q", r.Authorization)
		}
	}
	if s.WindowDays != 7 {
		t.Errorf("window %d", s.WindowDays)
	}
	if v, ok := s.CPUP95("team-a", "a1"); !ok || v != 0.4 {
		t.Errorf("p95 %v %v", v, ok)
	}
	if v, ok := s.MemoryAverage("team-a", "a1"); !ok || v != 1073741824 {
		t.Errorf("memory %v %v", v, ok)
	}
	if v, ok := s.DataAge("team-b", "b1"); !ok || v != 3*24*time.Hour {
		t.Errorf("age %v %v", v, ok)
	}
	if v, ok := s.Retention(); !ok || v != 6*24*time.Hour {
		t.Errorf("retention %v %v", v, ok)
	}
	if _, ok := s.MemoryAverage("team-b", "b1"); ok {
		t.Error("a VM with no memory series has a memory figure")
	}
	// Coverage is a fraction of the window's five-minute samples; a count one over the divisor is still all of it.
	if v, ok := s.Coverage("team-a", "a1"); !ok || v != 0.97 {
		t.Errorf("coverage %v %v", v, ok)
	}
	if v, ok := s.Coverage("team-b", "b1"); !ok || v != 1 {
		t.Errorf("coverage above one %v %v", v, ok)
	}
	if _, ok := s.Coverage("team-c", "c1"); ok {
		t.Error("a VM with no coverage series has a coverage figure")
	}
}

func TestALimitedUserReadsUsageOnlyOnTheTenancyPortOnePerNamespaceWithoutTheRetentionQuery(t *testing.T) {
	web := fakeprom.New(usageAnswers(), fakeprom.Options{})
	tenancy := fakeprom.New(usageAnswers(), fakeprom.Options{Tenancy: true})
	defer web.Close()
	defer tenancy.Close()
	s := newFetcher(web.URL, tenancy.URL).FetchUsage(context.Background(), metrics.Request{Token: "limited", Namespaces: []string{"team-a"}}, window(t, 7))
	if len(web.Requests()) != 0 {
		t.Fatalf("the cluster-wide port was asked: %v", web.Requests())
	}
	for _, r := range tenancy.Requests() {
		if r.Namespace != "team-a" || !strings.Contains(r.PromQL, `namespace="team-a"`) || r.Authorization != "Bearer limited" {
			t.Errorf("unexpected request %+v", r)
		}
	}
	if len(tenancy.Requests()) != 4 {
		t.Errorf("%d requests, want four", len(tenancy.Requests()))
	}
	if _, ok := s.CPUP95("team-b", "b1"); ok {
		t.Error("a namespace the user cannot read has a value")
	}
	if _, ok := s.Retention(); ok {
		t.Error("a limited user has a retention figure")
	}
}

func TestUsageNeedsABearerTokenAndSaysSo(t *testing.T) {
	web := fakeprom.New(usageAnswers(), fakeprom.Options{})
	defer web.Close()
	s := newFetcher(web.URL, "").FetchUsage(context.Background(), metrics.Request{ClusterMetrics: true}, window(t, 7))
	if len(web.Requests()) != 0 || s.State != metrics.Unreachable || !strings.Contains(s.Reason, "token") {
		t.Fatalf("%d requests, %q: %s", len(web.Requests()), s.State, s.Reason)
	}
}

func TestAUsageQueryGetsItsOwnLongerDeadline(t *testing.T) {
	// A seven-day window is slow. The deadline of one usage query is its own option
	// and is not the instant queries' 20 s.
	web := fakeprom.New(usageAnswers(), fakeprom.Options{Delay: 50 * time.Millisecond})
	defer web.Close()
	f := metrics.NewFetcher(metrics.Options{WebURL: web.URL, Timeout: time.Millisecond, UsageTimeout: 5 * time.Second})
	s := f.FetchUsage(context.Background(), metrics.Request{Token: "t", ClusterMetrics: true}, window(t, 7))
	if s.State != metrics.Connected {
		t.Fatalf("%q: %s", s.State, s.Reason)
	}
	if _, ok := f.Fetch(context.Background(), metrics.Request{Token: "t", ClusterMetrics: true}).VM("m1-cpu-used", "team-a", "a1"); ok {
		t.Error("the instant queries were given the usage deadline")
	}
}
