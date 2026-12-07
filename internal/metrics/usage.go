package metrics

import (
	"context"
	"fmt"
	"strconv"
	"time"
)

// stepsPerDay is the number of five-minute steps in a day.
const stepsPerDay = 288

// Window is how far back a usage query looks, in whole days.
type Window struct{ days int }

// MaxWindowDays is the longest window: Prometheus rarely keeps more.
const MaxWindowDays = 90

// NewWindow validates a window of 1 to MaxWindowDays days. The number is the
// only thing about a window that reaches a query, and it is written by
// strconv, so it cannot carry text.
func NewWindow(days int) (Window, error) {
	if days < 1 || days > MaxWindowDays {
		return Window{}, fmt.Errorf("a usage window is 1 to %d days, not %d", MaxWindowDays, days)
	}
	return Window{days: days}, nil
}

// Days is the window's length in days.
func (w Window) Days() int { return w.days }

func (w Window) promql() string { return strconv.Itoa(w.days) + "d" }

// UsageTemplates returns the queries that read a VM's usage over the window,
// for the selector. Each is a subquery over five-minute steps, so one
// instant query answers for the whole window. The retention query asks about
// Prometheus itself, so it is left out when the selector names a namespace.
func UsageTemplates(s Selector, w Window) []Query {
	m := "{" + s.matchers() + "}"
	win := w.promql()
	vm := []string{"namespace", "name"}
	all := []Query{
		// U1: the 95th percentile of the VM's CPU use, in cores, over the window.
		{ID: "u1-cpu-p95", By: vm, PromQL: "quantile_over_time(0.95, (sum by (namespace,name) (rate(kubevirt_vmi_cpu_usage_seconds_total" + m + "[5m])))[" + win + ":5m])"},
		// U2: the average memory the guest used, as M3 counts it.
		{ID: "u2-mem-avg", By: vm, PromQL: "avg_over_time((sum by (namespace,name) (kubevirt_vmi_memory_available_bytes" + m + " - kubevirt_vmi_memory_usable_bytes" + m + "))[" + win + ":5m])"},
		// U3: how many seconds of the window hold a sample of the VM. A VM younger
		// than the window, or a Prometheus that keeps less, has less than the window.
		{ID: "u3-data-age", By: vm, PromQL: "time() - min_over_time(timestamp(max by (namespace,name) (kubevirt_vmi_cpu_usage_seconds_total" + m + "))[" + win + ":5m])"},
		// U5: how many of the window's five-minute steps hold a sample of the VM, as
		// a fraction of all the steps. A VM can be old enough and still have gaps.
		{ID: "u5-coverage", By: vm, PromQL: "count_over_time(max by (namespace,name) (kubevirt_vmi_cpu_usage_seconds_total" + m + ")[" + win + ":5m]) / " + strconv.Itoa(w.days*stepsPerDay)},
	}
	if s.namespace != "" {
		return all
	}
	// U4: how many seconds of the window hold any sample at all, which is less
	// than the window when Prometheus keeps less than that.
	return append(all, Query{ID: "u4-retention", ClusterOnly: true, PromQL: "time() - min_over_time(timestamp(count(up))[" + win + ":5m])"})
}

// FetchUsage reads the usage figures over the window, with the user's own
// token, on the same ports and under the same rules as Fetch. A usage query is
// slow, so each has its own deadline (Options.UsageTimeout).
func (f *Fetcher) FetchUsage(ctx context.Context, req Request, w Window) *Sample {
	s := f.fetch(ctx, req, f.o.UsageTimeout, func(sel Selector) []Query { return UsageTemplates(sel, w) })
	s.WindowDays = w.days
	return s
}

// CPUP95 is the VM's 95th-percentile CPU use over the window, in cores.
func (s *Sample) CPUP95(namespace, name string) (float64, bool) {
	return s.VM("u1-cpu-p95", namespace, name)
}

// MemoryAverage is the memory the guest used on average over the window, in
// bytes; not known without the guest's balloon statistics.
func (s *Sample) MemoryAverage(namespace, name string) (float64, bool) {
	return s.VM("u2-mem-avg", namespace, name)
}

// DataAge is how much of the window holds a sample of the VM.
func (s *Sample) DataAge(namespace, name string) (time.Duration, bool) {
	v, ok := s.VM("u3-data-age", namespace, name)
	return time.Duration(v * float64(time.Second)), ok
}

// Coverage is the fraction of the window's five-minute steps that hold a sample
// of the VM, at most 1: the subquery can hold one step more than the divisor.
func (s *Sample) Coverage(namespace, name string) (float64, bool) {
	v, ok := s.VM("u5-coverage", namespace, name)
	return min(v, 1), ok
}

// Retention is how much of the window holds any sample at all: the usage
// window for a usage sample, 30 days for the cluster-wide sample. It is not known
// to a user who may not read cluster-wide metrics.
func (s *Sample) Retention() (time.Duration, bool) {
	if s == nil || s.State == Unreachable {
		return 0, false
	}
	ser := s.series["u4-retention"]
	if len(ser) == 0 {
		ser = s.series["m23-retention"]
	}
	if len(ser) == 0 {
		return 0, false
	}
	return time.Duration(ser[0].value * float64(time.Second)), true
}
