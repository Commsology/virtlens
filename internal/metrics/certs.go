package metrics

// KubeletClientCertTTL is the seconds until the node's kubelet client certificate expires, negative once it has.
// known is false when the figure was not read, or Prometheus holds none for the node (the kubelet reports +Inf for a
// certificate that is invalid or unused, which is not a figure).
func (s *Sample) KubeletClientCertTTL(node string) (seconds float64, known bool) {
	return s.byNode("m20-kubelet-client-cert", node)
}

// KubeletServingCertTTL is the same for the kubelet's serving certificate.
func (s *Sample) KubeletServingCertTTL(node string) (seconds float64, known bool) {
	return s.byNode("m21-kubelet-serving-cert", node)
}

// APIServerClientCertTTL is the first percentile of the seconds of life left on the client certificates the API
// servers were shown. It is interpolated from a histogram, so it is an estimate.
func (s *Sample) APIServerClientCertTTL() (seconds float64, known bool) {
	if !s.Asked("m22-apiserver-client-cert") || len(s.series["m22-apiserver-client-cert"]) == 0 {
		return 0, false
	}
	return s.series["m22-apiserver-client-cert"][0].value, true
}

func (s *Sample) byNode(id, node string) (float64, bool) {
	if node == "" || !s.Asked(id) {
		return 0, false
	}
	for _, x := range s.series[id] {
		if x.labels["node"] == node {
			return x.value, true
		}
	}
	return 0, false
}

// WhyNotRead says in a few words why the answer to a cluster-wide query is not in the sample: the sample is
// missing, still loading or unreachable, the query got no answer, or it was never asked because the user may not
// read cluster-wide metrics. It is "" when the query was asked and answered, even with no series: what is then
// missing is Prometheus's, not the sample's.
func (s *Sample) WhyNotRead(id string) string {
	switch {
	case s == nil:
		return "no metrics were read for this snapshot"
	case s.Loading:
		return "metrics are loading"
	case s.State != Connected:
		return "Prometheus could not be read: " + s.Reason
	}
	if why, failed := s.Failed[id]; failed {
		return "Prometheus did not answer (" + why + ")"
	}
	if !s.Asked(id) {
		return "the figure is read only with the right to read cluster-wide metrics, and a bundle captured before VirtLens asked for it holds none"
	}
	return ""
}
