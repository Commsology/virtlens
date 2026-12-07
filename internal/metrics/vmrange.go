package metrics

import (
	"fmt"
	"strconv"
	"time"

	"k8s.io/apimachinery/pkg/util/validation"
)

// Range is one of the three spans a VM page can show.
type Range string

// The ranges of GET /api/v1/vms/{ns}/{name}/metrics.
const (
	Range1h  Range = "1h"
	Range24h Range = "24h"
	Range7d  Range = "7d"
)

// ParseRange accepts exactly the three ranges.
func ParseRange(s string) (Range, bool) {
	switch r := Range(s); r {
	case Range1h, Range24h, Range7d:
		return r, true
	}
	return "", false
}

// Span is how far back the range reaches.
func (r Range) Span() time.Duration {
	switch r {
	case Range24h:
		return 24 * time.Hour
	case Range7d:
		return 7 * 24 * time.Hour
	}
	return time.Hour
}

// Step is the distance between points: 60, 144 and 168 points.
func (r Range) Step() time.Duration {
	switch r {
	case Range24h:
		return 10 * time.Minute
	case Range7d:
		return time.Hour
	}
	return time.Minute
}

// AvailabilityWindow is the window of D15, and the longest the availability
// queries take.
const AvailabilityWindow = 30 * 24 * time.Hour

// availabilityStep is the distance between the samples availability counts.
const availabilityStep = 5 * time.Minute

// VMSelector names one VM in a query. It can only be made by NewVMSelector,
// which refuses anything that is not a Kubernetes namespace and VM name.
type VMSelector struct{ namespace, name string }

// NewVMSelector validates both names.
func NewVMSelector(namespace, name string) (VMSelector, error) {
	if errs := validation.IsDNS1123Label(namespace); len(errs) > 0 {
		return VMSelector{}, fmt.Errorf("%q is not a Kubernetes namespace name: %s", namespace, errs[0])
	}
	if errs := validation.IsDNS1123Subdomain(name); len(errs) > 0 {
		return VMSelector{}, fmt.Errorf("%q is not a Kubernetes VM name: %s", name, errs[0])
	}
	return VMSelector{namespace, name}, nil
}

// Namespace is the VM's namespace.
func (v VMSelector) Namespace() string { return v.namespace }

func (v VMSelector) matchers() string {
	return `{namespace="` + EscapeLabelValue(v.namespace) + `",name="` + EscapeLabelValue(v.name) + `"}`
}

// RangeQuery is one fixed PromQL expression, run as a range query. Each one
// adds up over the VM's interfaces or drives, so it answers with one series.
type RangeQuery struct{ ID, PromQL string }

// RangeTemplates are the series of a VM page's charts. They are the instant
// queries M1 to M7 with the VM named and the sum taken over the whole VM.
func (v VMSelector) RangeTemplates() []RangeQuery {
	m := v.matchers()
	rate := func(metric string) string { return "sum(rate(" + metric + m + "[5m]))" }
	latency := func(times, iops string) string {
		return "(1000 * " + rate(times) + " / " + rate(iops) + ") and (" + rate(iops) + " >= 1)"
	}
	return []RangeQuery{
		{"cpu", rate("kubevirt_vmi_cpu_usage_seconds_total")},
		{"cpu-ready", "100 * " + rate("kubevirt_vmi_vcpu_delay_seconds_total") + " / count(max by (id) (kubevirt_vmi_vcpu_delay_seconds_total" + m + "))"},
		{"mem-used", "sum(kubevirt_vmi_memory_available_bytes" + m + " - kubevirt_vmi_memory_usable_bytes" + m + ")"},
		{"net-rx", rate("kubevirt_vmi_network_receive_bytes_total")},
		{"net-tx", rate("kubevirt_vmi_network_transmit_bytes_total")},
		{"iops-read", rate("kubevirt_vmi_storage_iops_read_total")},
		{"iops-write", rate("kubevirt_vmi_storage_iops_write_total")},
		{"latency-read", latency("kubevirt_vmi_storage_read_times_seconds_total", "kubevirt_vmi_storage_iops_read_total")},
		{"latency-write", latency("kubevirt_vmi_storage_write_times_seconds_total", "kubevirt_vmi_storage_iops_write_total")},
	}
}

// subquery is the window and step of an availability query: whole minutes, a
// multiple of the 5-minute step, at most the 30-day window.
func subquery(window time.Duration) (string, error) {
	if window < availabilityStep || window > AvailabilityWindow || window%availabilityStep != 0 {
		return "", fmt.Errorf("the availability window %v is not a multiple of 5 minutes between 5 minutes and 30 days", window)
	}
	return "[" + strconv.Itoa(int(window/time.Minute)) + "m:5m]", nil
}

// AvailabilityQuery is M9 for one VM: the share of 5-minute samples in the
// window with a running instance. A moment with no running series counts as 0,
// which `or vector(0)` makes explicit: without it the average would run over
// the moments the VM ran only, and always read 100 %.
func (v VMSelector) AvailabilityQuery(window time.Duration) (string, error) {
	sub, err := subquery(window)
	if err != nil {
		return "", err
	}
	m := `{namespace="` + EscapeLabelValue(v.namespace) + `",name="` + EscapeLabelValue(v.name) + `",phase="running"}`
	return "avg_over_time((max(kubevirt_vmi_info" + m + ") or vector(0))" + sub + ")", nil
}

// EarliestQuery is the time of the earliest sample Prometheus holds, within the
// window, of any VM in the namespace: it says how far back Prometheus can answer.
func (v VMSelector) EarliestQuery(window time.Duration) (string, error) {
	sub, err := subquery(window)
	if err != nil {
		return "", err
	}
	return `min_over_time(timestamp(max(kubevirt_vmi_info{namespace="` + EscapeLabelValue(v.namespace) + `"}))` + sub + ")", nil
}
