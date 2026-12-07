package demo

import "github.com/neil1taylor/virtlens/internal/snapshot"

// monitoringConfig is the platform monitoring ConfigMap as VirtLens keeps it: the identity and whether prometheusK8s
// has a volumeClaimTemplate. The demo's has none, which is what the lab cluster has (read on 20 November 2026), so PL005
// fires on it.
func (g *gen) monitoringConfig() {
	g.addNamed("", "v1", "configmaps", snapshot.MonitoringConfigName, map[string]any{
		"metadata":      map[string]any{"name": snapshot.MonitoringConfigName, "namespace": snapshot.MonitoringConfigNamespace},
		"prometheusK8s": map[string]any{"volumeClaimTemplate": false},
	})
}
