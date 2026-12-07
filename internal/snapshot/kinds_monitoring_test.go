package snapshot_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func monitoringKind(t *testing.T) snapshot.Kind {
	t.Helper()
	for _, k := range snapshot.Kinds() {
		if k.ID() == snapshot.ResMonitoringConfig {
			return k
		}
	}
	t.Fatalf("%s is not registered", snapshot.ResMonitoringConfig)
	return snapshot.Kind{}
}

func monitoringCM(configYAML string) snapshot.Object {
	data := map[string]any{}
	if configYAML != "-" {
		data["config.yaml"] = configYAML
	}
	return snapshot.Object{"metadata": map[string]any{"name": "cluster-monitoring-config", "namespace": "openshift-monitoring"}, "data": data,
		"binaryData": map[string]any{"x": "c2VjcmV0"}}
}

func TestTheMonitoringConfigIsOneNamedObjectReadByGetAndOptionalForTheFullReadCheck(t *testing.T) {
	k := monitoringKind(t)
	if k.Resource != "configmaps" || k.Group != "" || k.Namespace != "openshift-monitoring" || k.Name != "cluster-monitoring-config" || !k.Optional || !k.Namespaced {
		t.Errorf("%+v", k)
	}
	if k.LabelSelector != "" {
		t.Errorf("a named read has no selector: %q", k.LabelSelector)
	}
}

// Hostile: the config holds a remote-write URL, a bearer token and a customer name. The snapshot keeps none of it.
func TestTheMonitoringConfigIsReducedToWhetherPrometheusHasAVolumeClaimTemplateAndNothingElse(t *testing.T) {
	cfg := `
prometheusK8s:
  retention: 15d
  volumeClaimTemplate:
    spec:
      storageClassName: acme-gold
      resources: {requests: {storage: 40Gi}}
  remoteWrite:
  - url: https://metrics.acme.example/api/v1/write
    bearerToken: s3cr3t-token
`
	out := monitoringKind(t).Project(monitoringCM(cfg))
	b, _ := json.Marshal(out)
	for _, leak := range []string{"acme", "s3cr3t", "remoteWrite", "40Gi", "retention", "c2VjcmV0", "config.yaml"} {
		if strings.Contains(string(b), leak) {
			t.Errorf("the projection kept %q: %s", leak, b)
		}
	}
	if got := (out.Map("prometheusK8s")["volumeClaimTemplate"] == true); !got {
		t.Errorf("a configured volumeClaimTemplate was not seen: %s", b)
	}
	if out.Str("metadata", "name") != "cluster-monitoring-config" || out.Str("metadata", "namespace") != "openshift-monitoring" {
		t.Errorf("identity lost: %s", b)
	}
}

func TestTheMonitoringConfigProjectionTellsAbsentFromPresentFromUnreadable(t *testing.T) {
	for name, tc := range map[string]struct {
		cfg                string
		present, bad, none bool
	}{
		"a template":                    {cfg: "prometheusK8s:\n  volumeClaimTemplate:\n    spec: {}\n", present: true},
		"an empty template is present":  {cfg: "prometheusK8s:\n  volumeClaimTemplate: {}\n", present: true},
		"prometheusK8s without one":     {cfg: "prometheusK8s:\n  retention: 7d\n", none: true},
		"only the alertmanager has one": {cfg: "alertmanagerMain:\n  volumeClaimTemplate:\n    spec: {}\n", none: true},
		"an empty config":               {cfg: "", none: true},
		"no config.yaml key":            {cfg: "-", none: true},
		"not YAML":                      {cfg: "prometheusK8s: [unclosed\n  - : :", bad: true},
		"YAML that is not a map":        {cfg: "- a\n- b\n", bad: true},
	} {
		out := monitoringKind(t).Project(monitoringCM(tc.cfg))
		if got := (out.Map("prometheusK8s")["volumeClaimTemplate"] == true); got != tc.present {
			t.Errorf("%s: volumeClaimTemplate %v", name, got)
		}
		if got := out.Str("parseError") != ""; got != tc.bad {
			t.Errorf("%s: parseError %q", name, out.Str("parseError"))
		}
		if tc.bad && strings.Contains(out.Str("parseError"), "unclosed") {
			t.Errorf("%s: the error repeats the file's text: %q", name, out.Str("parseError"))
		}
	}
}

func storageSnap(objs []snapshot.Object, edit func(*snapshot.Snapshot)) *snapshot.Snapshot {
	s := &snapshot.Snapshot{Objects: map[string][]snapshot.Object{snapshot.ResMonitoringConfig: objs}}
	if edit != nil {
		edit(s)
	}
	return s
}

func TestPrometheusStorageIsKnownOnlyWhenTheConfigWasReadAndSaysWhyOtherwise(t *testing.T) {
	k := monitoringKind(t)
	cases := []struct {
		name  string
		snap  *snapshot.Snapshot
		want  snapshot.StorageState
		whyIn string
	}{
		{"a template", storageSnap([]snapshot.Object{k.Project(monitoringCM("prometheusK8s:\n  volumeClaimTemplate: {}\n"))}, nil), snapshot.StoragePersistent, ""},
		{"no template", storageSnap([]snapshot.Object{k.Project(monitoringCM("prometheusK8s: {}\n"))}, nil), snapshot.StorageNone, ""},
		{"bad YAML", storageSnap([]snapshot.Object{k.Project(monitoringCM("a: [b"))}, nil), snapshot.StorageNotKnown, "not valid YAML"},
		{"no ConfigMap exists, which the cluster answered", storageSnap([]snapshot.Object{{"metadata": map[string]any{"name": "cluster-monitoring-config", "namespace": "openshift-monitoring"}, "absent": true}}, nil), snapshot.StorageDefaults, ""},
		{"nothing was recorded", storageSnap(nil, nil), snapshot.StorageNotKnown, "was not found"},
		{"refused", storageSnap(nil, func(s *snapshot.Snapshot) {
			s.Scope.Refusals = []snapshot.Refusal{{Resource: snapshot.ResMonitoringConfig, Namespace: "openshift-monitoring", Verb: "get"}}
		}), snapshot.StorageNotKnown, "do not allow"},
		{"recorded before it was read", storageSnap(nil, func(s *snapshot.Snapshot) { s.Unread = []string{snapshot.ResMonitoringConfig} }), snapshot.StorageNotKnown, "not recorded"},
		{"no snapshot", nil, snapshot.StorageNotKnown, "not read"},
	}
	for _, c := range cases {
		got, why := c.snap.PrometheusStorage()
		if got != c.want || (c.whyIn == "") != (why == "") || !strings.Contains(why, c.whyIn) {
			t.Errorf("%s: %v %q", c.name, got, why)
		}
	}
}

func TestTheHistoryAdviceSaysWhatTheConfigurationShowsAndNeverMoreThanThat(t *testing.T) {
	k := monitoringKind(t)
	none := storageSnap([]snapshot.Object{k.Project(monitoringCM("prometheusK8s: {}\n"))}, nil).HistoryAdvice()
	has := storageSnap([]snapshot.Object{k.Project(monitoringCM("prometheusK8s:\n  volumeClaimTemplate: {}\n"))}, nil).HistoryAdvice()
	absent := storageSnap([]snapshot.Object{{"metadata": map[string]any{"name": "cluster-monitoring-config", "namespace": "openshift-monitoring"}, "absent": true}}, nil).HistoryAdvice()
	if !strings.Contains(absent, "no cluster-monitoring-config") || !strings.Contains(absent, "defaults") || !strings.Contains(absent, "no volumeClaimTemplate for prometheusK8s") || !strings.Contains(absent, "loses its history") {
		t.Errorf("absent: %s", absent)
	}
	unknown := storageSnap(nil, func(s *snapshot.Snapshot) {
		s.Scope.Refusals = []snapshot.Refusal{{Resource: snapshot.ResMonitoringConfig, Namespace: "openshift-monitoring", Verb: "get"}}
	}).HistoryAdvice()
	if !strings.Contains(none, "has no volumeClaimTemplate for prometheusK8s") || !strings.Contains(none, "loses its history") || !strings.Contains(none, "docs.redhat.com") {
		t.Errorf("none: %s", none)
	}
	if !strings.Contains(has, "has a volumeClaimTemplate for prometheusK8s") || strings.Contains(has, "loses its history") {
		t.Errorf("has: %s", has)
	}
	if !strings.Contains(unknown, "not known") || strings.Contains(unknown, "has no volumeClaimTemplate") || !strings.Contains(unknown, "docs.redhat.com") {
		t.Errorf("unknown: %s", unknown)
	}
}
