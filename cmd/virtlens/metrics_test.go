package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
	"github.com/neil1taylor/virtlens/internal/testcluster"
)

func TestCaptureWithAPrometheusAddressWritesTheSanitisedResponsesIntoTheBundle(t *testing.T) {
	c, kc := captureCluster(t)
	c.AddUser("tok-admin", testcluster.User{Name: "jsmith", All: true, ClusterMetrics: true})
	web := fakeprom.New(map[string]json.RawMessage{
		"vmi-info":    fakeprom.Vector([]string{"namespace", "payroll-prod", "1"}),
		"m1-cpu-used": fakeprom.Vector([]string{"namespace", "payroll-prod", "name", "payroll-db-01", "0.5"}),
	}, fakeprom.Options{})
	defer web.Close()
	out := filepath.Join(t.TempDir(), "lab.tar.gz")
	var stderr bytes.Buffer
	if err := run([]string{"capture", "--kubeconfig", kc, "-o", out, "--prometheus-url", web.URL}, &bytes.Buffer{}, &stderr); err != nil {
		t.Fatal(err)
	}
	b, err := fixtures.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if b.Prometheus["m1-cpu-used"] == nil || strings.Contains(string(b.Prometheus["m1-cpu-used"]), "payroll") {
		t.Fatalf("responses not captured or not sanitised: %s", b.Prometheus["m1-cpu-used"])
	}
	if !strings.Contains(stderr.String(), "metric") {
		t.Errorf("the summary does not mention the metrics: %s", stderr.String())
	}
}

func TestCaptureSaysSoWhenPrometheusCannotBeReadAndStillWritesTheBundle(t *testing.T) {
	_, kc := captureCluster(t)
	out := filepath.Join(t.TempDir(), "lab.tar.gz")
	var stderr bytes.Buffer
	if err := run([]string{"capture", "--kubeconfig", kc, "-o", out, "--prometheus-url", "https://127.0.0.1:1"}, &bytes.Buffer{}, &stderr); err != nil {
		t.Fatal(err)
	}
	b, err := fixtures.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Prometheus) != 0 || !strings.Contains(stderr.String(), "no metrics captured") {
		t.Fatalf("%d responses; summary: %s", len(b.Prometheus), stderr.String())
	}
}

func TestThePrometheusFlagsBecomeFetcherOptions(t *testing.T) {
	o := serveOptions{prometheusURL: "https://thanos-querier.openshift-monitoring.svc:9091"}
	got, err := prometheusOptions(o)
	if err != nil {
		t.Fatal(err)
	}
	if got.WebURL != o.prometheusURL || got.TenancyURL != "https://thanos-querier.openshift-monitoring.svc:9092" {
		t.Errorf("%+v", got)
	}
	o = serveOptions{prometheusURL: "https://x.example.com", prometheusTenancyURL: "https://y.example.com:9092"}
	if got, _ = prometheusOptions(o); got.TenancyURL != "https://y.example.com:9092" {
		t.Errorf("an explicit tenancy address was overridden: %+v", got)
	}
	if _, err := prometheusOptions(serveOptions{prometheusCAFile: "/does/not/exist"}); err == nil {
		t.Error("a missing CA file was accepted")
	}
}

func TestInClusterTheDefaultsAreTheThanosQuerierServicePorts(t *testing.T) {
	got, err := prometheusOptions(serveOptions{inCluster: true})
	if err != nil {
		t.Fatal(err)
	}
	if got.WebURL != "https://thanos-querier.openshift-monitoring.svc:9091" || got.TenancyURL != "https://thanos-querier.openshift-monitoring.svc:9092" {
		t.Errorf("%+v", got)
	}
	if got, _ = prometheusOptions(serveOptions{}); got.WebURL != "" || got.TenancyURL != "" {
		t.Errorf("out of cluster the route is discovered, nothing is assumed: %+v", got)
	}
}

func TestTheAlertmanagerAddressIsAFlagAndInAClusterTheServiceDefaultIsUsed(t *testing.T) {
	got, err := prometheusOptions(serveOptions{alertmanagerURL: "https://am.example.com:9094"})
	if err != nil || got.AlertmanagerURL != "https://am.example.com:9094" {
		t.Errorf("%+v %v", got, err)
	}
	if got, _ = prometheusOptions(serveOptions{inCluster: true}); got.AlertmanagerURL != "https://alertmanager-main.openshift-monitoring.svc:9094" {
		t.Errorf("in a cluster: %+v", got)
	}
	if got, _ = prometheusOptions(serveOptions{inCluster: true, alertmanagerURL: "https://x.example.com"}); got.AlertmanagerURL != "https://x.example.com" {
		t.Errorf("an explicit address was overridden: %+v", got)
	}
	if got, _ = prometheusOptions(serveOptions{}); got.AlertmanagerURL != "" {
		t.Errorf("out of cluster the route is discovered, nothing is assumed: %+v", got)
	}
}
