package health

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func monitoringConfig(prometheusHasClaim bool) snapshot.Object {
	return snapshot.Object{"metadata": M{"name": "cluster-monitoring-config", "namespace": "openshift-monitoring"},
		"prometheusK8s": M{"volumeClaimTemplate": prometheusHasClaim}}
}

// monitoringIs replaces the configuration the healthy world holds.
func monitoringIs(o snapshot.Object) func(w *world) {
	return func(w *world) { w.extra[snapshot.ResMonitoringConfig] = []snapshot.Object{o} }
}

var pl005Cases = []tcase{
	{name: "the configuration has no volumeClaimTemplate for Prometheus", id: "PL005", edit: monitoringIs(monitoringConfig(false)), findings: 1,
		in: all(sev(SevInfo), said("no volumeClaimTemplate", "prometheusK8s", "loses its history", "restart"), func(t *testing.T, f []Finding) {
			if f[0].Kind != KindPlatform || f[0].Object.Kind != "ConfigMap" || f[0].Object.Namespace != "openshift-monitoring" || f[0].Object.Name != "cluster-monitoring-config" {
				t.Errorf("kind %q object %+v", f[0].Kind, f[0].Object)
			}
			if !strings.Contains(f[0].DocURL, "docs.redhat.com") || !strings.Contains(f[0].DocURL, "configuring-a-persistent-volume-claim") {
				t.Errorf("doc link %q", f[0].DocURL)
			}
			if !strings.Contains(f[0].Fix, "volumeClaimTemplate") {
				t.Errorf("fix %q", f[0].Fix)
			}
		})},
	{name: "the configuration has a volumeClaimTemplate", id: "PL005", edit: monitoringIs(monitoringConfig(true)), findings: 0},
	{name: "cannot tell: the configuration is not readable", id: "PL005", edit: refuse(snapshot.ResMonitoringConfig), findings: 0, notice: true},
	{name: "no cluster-monitoring-config exists, so the defaults apply", id: "PL005", edit: monitoringIs(snapshot.Object{"metadata": M{"name": "cluster-monitoring-config", "namespace": "openshift-monitoring"}, "absent": true}), findings: 1,
		in: all(sev(SevInfo), said("no cluster-monitoring-config", "defaults", "no volumeClaimTemplate", "prometheusK8s"))},
	{name: "cannot tell: nothing was recorded for it", id: "PL005", edit: func(w *world) { delete(w.extra, snapshot.ResMonitoringConfig) }, findings: 0, notice: true},
	{name: "cannot tell: the configuration is not valid YAML", id: "PL005", edit: monitoringIs(snapshot.Object{"metadata": M{"name": "cluster-monitoring-config", "namespace": "openshift-monitoring"}, "parseError": "config.yaml is not valid YAML"}), findings: 0, notice: true},
	{name: "cannot tell: the bundle was recorded before the configuration was read", id: "PL005", edit: func(w *world) { w.unread = append(w.unread, snapshot.ResMonitoringConfig) }, findings: 0, notice: true},
}

func TestPL005(t *testing.T) { runT22(t, pl005Cases) }

func TestPL005IsRegisteredAsAPlatformCheckWithAllItsFields(t *testing.T) {
	for _, c := range Checks() {
		if c.ID != "PL005" {
			continue
		}
		if c.Title != "Prometheus has no persistent storage" || c.Kind != KindPlatform || c.Run == nil || docURL("PL005") == "" {
			t.Errorf("%+v", c)
		}
		return
	}
	t.Error("PL005 is not registered")
}
