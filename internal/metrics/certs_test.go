package metrics_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
)

// The three certificate queries are fixed cluster-wide templates, written out in full: a PromQL change
// must be a visible change here. The kubelet gauges are live (time until the certificate's notAfter, in
// seconds, +Inf when unused), the API server one is the first percentile the upstream alert watches.
func TestTheCertificateQueriesAreFixedClusterWideTemplates(t *testing.T) {
	want := map[string]struct {
		promql string
		by     []string
	}{
		"m20-kubelet-client-cert":   {`min by (node) (kubelet_certificate_manager_client_ttl_seconds)`, []string{"node"}},
		"m21-kubelet-serving-cert":  {`min by (node) (kubelet_certificate_manager_server_ttl_seconds)`, []string{"node"}},
		"m22-apiserver-client-cert": {`histogram_quantile(0.01, sum by (le) (rate(apiserver_client_certificate_expiration_seconds_bucket[5m])))`, nil},
	}
	for id, w := range want {
		q, ok := find(metrics.Templates(sel(t, "")), id)
		if !ok {
			t.Errorf("%s is not a template", id)
			continue
		}
		if q.PromQL != w.promql || !q.ClusterOnly || strings.Join(q.By, ",") != strings.Join(w.by, ",") {
			t.Errorf("%s: query %q cluster-only %v by %v, want %q cluster-only true by %v", id, q.PromQL, q.ClusterOnly, q.By, w.promql, w.by)
		}
		if _, ok := find(metrics.Templates(sel(t, "payroll-prod")), id); ok {
			t.Errorf("%s must not be asked in a namespace", id)
		}
	}
}

func certSample() *metrics.Sample {
	return sample(map[string]json.RawMessage{
		"m20-kubelet-client-cert":   fakeprom.Vector([]string{"node", "node-1", "2592000"}, []string{"node", "node-2", "-3600"}),
		"m21-kubelet-serving-cert":  fakeprom.Vector([]string{"node", "node-1", "86400"}),
		"m22-apiserver-client-cert": fakeprom.Vector([]string{"432000"}),
	})
}

func TestKubeletCertificateLifetimesAreReadByNodeAndANegativeOneIsExpired(t *testing.T) {
	s := certSample()
	for _, c := range []struct {
		name    string
		got     func() (float64, bool)
		seconds float64
		known   bool
	}{
		{"client, node-1", func() (float64, bool) { return s.KubeletClientCertTTL("node-1") }, 2592000, true},
		{"client, expired", func() (float64, bool) { return s.KubeletClientCertTTL("node-2") }, -3600, true},
		{"client, node with no series", func() (float64, bool) { return s.KubeletClientCertTTL("node-9") }, 0, false},
		{"serving, node-1", func() (float64, bool) { return s.KubeletServingCertTTL("node-1") }, 86400, true},
		{"serving, node with no series", func() (float64, bool) { return s.KubeletServingCertTTL("node-2") }, 0, false},
		{"api server", s.APIServerClientCertTTL, 432000, true},
		{"nil sample", func() (float64, bool) { return (*metrics.Sample)(nil).KubeletClientCertTTL("node-1") }, 0, false},
		{"unreachable", func() (float64, bool) { return metrics.NewUnreachable("no route").APIServerClientCertTTL() }, 0, false},
	} {
		if v, ok := c.got(); v != c.seconds || ok != c.known {
			t.Errorf("%s: %v, %v; want %v, %v", c.name, v, ok, c.seconds, c.known)
		}
	}
}

// A series of the right query with no node label is nobody's: it must not answer for a node whose name is "".
func TestASeriesWithNoNodeLabelAnswersForNoNode(t *testing.T) {
	s := sample(map[string]json.RawMessage{"m20-kubelet-client-cert": fakeprom.Vector([]string{"100"})})
	if v, ok := s.KubeletClientCertTTL(""); ok {
		t.Errorf("the empty node got %v", v)
	}
}

func TestWhyACertificateFigureIsNotKnownSaysWhichOfFiveThings(t *testing.T) {
	asked := sample(map[string]json.RawMessage{"m20-kubelet-client-cert": fakeprom.Vector()})
	failed := metrics.NewConnected()
	failed.Failed = map[string]string{"m20-kubelet-client-cert": "timeout"}
	for _, c := range []struct {
		name string
		s    *metrics.Sample
		want string
	}{
		{"no sample", nil, "no metrics were read"},
		{"loading", metrics.NewLoading(), "loading"},
		{"unreachable", metrics.NewUnreachable("no route"), "no route"},
		{"query failed", failed, "timeout"},
		{"not asked", sample(map[string]json.RawMessage{}), "right to read cluster-wide metrics"},
		{"asked, no series", asked, ""},
	} {
		if got := c.s.WhyNotRead("m20-kubelet-client-cert"); !strings.Contains(got, c.want) || (c.want == "") != (got == "") {
			t.Errorf("%s: %q, want it to contain %q", c.name, got, c.want)
		}
	}
}
