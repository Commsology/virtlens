package snapshot

import (
	"strings"

	"sigs.k8s.io/yaml"

	"github.com/neil1taylor/virtlens/internal/metrics"
)

// The one ConfigMap that holds how the platform monitoring stack is configured. VirtLens reads this one named
// object with a GET and keeps nothing of it but whether prometheusK8s has a volumeClaimTemplate, which says whether
// Prometheus keeps its history through a restart.
const (
	MonitoringConfigNamespace = "openshift-monitoring"
	MonitoringConfigName      = "cluster-monitoring-config"
	// ResMonitoringConfig is the kind's id in snapshots and refusals: "configmaps" is the checkups' kind.
	ResMonitoringConfig = "configmaps/" + MonitoringConfigName
)

func init() {
	Register(Kind{Version: "v1", Resource: "configmaps", Namespaced: true, Namespace: MonitoringConfigNamespace, Name: MonitoringConfigName,
		Project: projectMonitoringConfig, Optional: true})
}

// Absent is what a GET of a named kind that answered 404 leaves in the snapshot: the user was allowed to ask and the
// object does not exist, which is an answer (for the monitoring ConfigMap, "the defaults apply"), not an unread kind.
func Absent(namespace, name string) Object {
	return Object{"metadata": map[string]any{"name": name, "namespace": namespace}, "absent": true}
}

// projectMonitoringConfig keeps the identity and one fact: whether config.yaml gives prometheusK8s a
// volumeClaimTemplate. Everything else in the ConfigMap (remote-write URLs and credentials, storage class names,
// retention) and its binary data is dropped. A config.yaml that is not a YAML map is kept as parseError, a fixed
// sentence that repeats nothing of the file.
func projectMonitoringConfig(o Object) Object {
	out := map[string]any{"metadata": map[string]any{"name": o.Str("metadata", "name"), "namespace": o.Str("metadata", "namespace")}}
	var cfg map[string]any
	if raw := o.Str("data", "config.yaml"); strings.TrimSpace(raw) != "" {
		if err := yaml.Unmarshal([]byte(raw), &cfg); err != nil {
			out["parseError"] = "config.yaml is not valid YAML"
			return Object(out)
		}
	}
	_, has := Object(cfg).Map("prometheusK8s")["volumeClaimTemplate"]
	out["prometheusK8s"] = map[string]any{"volumeClaimTemplate": has}
	return Object(out)
}

// StorageState is what the monitoring configuration says about Prometheus's storage.
type StorageState int

const (
	// StorageNotKnown: the configuration was not read (refused, any other error, not valid YAML, not recorded).
	StorageNotKnown StorageState = iota
	// StoragePersistent: prometheusK8s has a volumeClaimTemplate.
	StoragePersistent
	// StorageNone: the configuration was read and prometheusK8s has no volumeClaimTemplate.
	StorageNone
	// StorageDefaults: the cluster answered that no cluster-monitoring-config exists (a 404 to a user who was allowed to
	// ask), so the platform Prometheus runs on OpenShift's defaults, which have no persistent storage.
	StorageDefaults
)

// PrometheusStorage says whether Prometheus has persistent storage, from the monitoring configuration this user
// could read. With StorageNotKnown, the second result says why. Never a guess: a refused, absent, unreadable or
// unrecorded configuration is not known.
func (s *Snapshot) PrometheusStorage() (StorageState, string) {
	const what = "the monitoring configuration (the ConfigMap " + MonitoringConfigName + " in " + MonitoringConfigNamespace + ")"
	switch {
	case s == nil:
		return StorageNotKnown, "The " + what[4:] + " was not read."
	case s.IsMissing(ResMonitoringConfig):
		return StorageNotKnown, "This cluster does not serve ConfigMaps."
	case s.Refused(ResMonitoringConfig):
		for _, r := range s.Scope.Refusals {
			if r.Resource == ResMonitoringConfig && r.Why != "" {
				return StorageNotKnown, "The " + what[4:] + " " + r.Why + "."
			}
		}
		return StorageNotKnown, "Your rights do not allow reading " + what + "."
	case s.IsUnread(ResMonitoringConfig):
		return StorageNotKnown, "The " + what[4:] + " is not recorded in this bundle."
	}
	objs := s.Of(ResMonitoringConfig)
	switch {
	case len(objs) == 0:
		return StorageNotKnown, "Nothing was recorded for " + what + ": it was not found."
	case objs[0]["absent"] == true:
		return StorageDefaults, ""
	case objs[0].Str("parseError") != "":
		return StorageNotKnown, "The config.yaml in " + what + " is not valid YAML."
	case objs[0].Map("prometheusK8s")["volumeClaimTemplate"] == true:
		return StoragePersistent, ""
	}
	return StorageNone, ""
}

// HistoryAdvice is what to say after "Prometheus keeps N days": what the monitoring configuration shows about
// storage, and Red Hat's page on adding it. It claims only what was read.
func (s *Snapshot) HistoryAdvice() string {
	state, why := s.PrometheusStorage()
	var storage string
	switch state {
	case StorageNone:
		storage = "The monitoring configuration has no volumeClaimTemplate for prometheusK8s, so Prometheus loses its history each time it restarts."
	case StorageDefaults:
		storage = "There is no cluster-monitoring-config, so OpenShift's defaults apply, which have no volumeClaimTemplate for prometheusK8s, so Prometheus loses its history each time it restarts."
	case StoragePersistent:
		storage = "The monitoring configuration has a volumeClaimTemplate for prometheusK8s, so the history should survive a restart; the shortfall has another cause, such as a recent change of storage or a short retention."
	default:
		storage = "A Prometheus without persistent storage loses its history each time it restarts; whether this one has persistent storage is not known: " + why
	}
	return storage + " Red Hat describes how to add persistent storage: " + metrics.PersistentStorageDocs
}
