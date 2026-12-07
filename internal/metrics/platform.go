package metrics

import "sort"

// CephCheck is one Ceph health check that is raised.
type CephCheck struct{ Name, Severity string }

// Asked says the figure was read: the query got an answer, even an empty one. A
// sample that is loading, unreachable or missing holds no answers.
func (s *Sample) Asked(id string) bool {
	if s == nil {
		return false
	}
	_, ok := s.series[id]
	return ok
}

// single is the one value of a query that gives one series.
func (s *Sample) single(id string) (int, bool) {
	if !s.Asked(id) || len(s.series[id]) == 0 {
		return 0, false
	}
	return int(s.series[id][0].value), true
}

// HCOHealth is kubevirt_hco_system_health_status: 0 healthy, 1 warning, 2
// critical. known is false when the figure was not read or Prometheus holds none.
func (s *Sample) HCOHealth() (status int, known bool) { return s.single("m18-hco-health") }

// CephHealth is ceph_health_status: 0 HEALTH_OK, 1 HEALTH_WARN, 2 HEALTH_ERR.
// known is false when the figure was not read or Prometheus holds none.
func (s *Sample) CephHealth() (status int, known bool) { return s.single("m15-ceph-health") }

// CephChecks lists the Ceph health checks that are raised (ceph_health_detail
// above 0; the exporter writes 0 for one that is not), by name.
func (s *Sample) CephChecks() []CephCheck {
	if !s.Asked("m15-ceph-health-detail") {
		return nil
	}
	var out []CephCheck
	for _, x := range s.series["m15-ceph-health-detail"] {
		if x.value > 0 {
			out = append(out, CephCheck{Name: x.labels["name"], Severity: x.labels["severity"]})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
