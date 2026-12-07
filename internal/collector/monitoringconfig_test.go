package collector_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/testcluster"
)

const monitoringPath = "/api/v1/namespaces/openshift-monitoring/configmaps/cluster-monitoring-config"

func monitoringCluster(t *testing.T) *testcluster.Cluster {
	c := newCluster(t)
	c.Define("", "v1", "configmaps", "ConfigMap", true)
	c.Add("configmaps", "openshift-monitoring", "cluster-monitoring-config", map[string]any{"data": map[string]any{
		"config.yaml": "prometheusK8s:\n  remoteWrite:\n  - url: https://metrics.acme.example/write\n    bearerToken: s3cr3t\n",
	}})
	c.Add("configmaps", "openshift-monitoring", "other-config", map[string]any{"data": map[string]any{"k": "v"}})
	c.AddUser("tok-nocm", testcluster.User{Name: "nora", All: true, Forbidden: []string{"configmaps"}})
	c.AddUser("tok-limited", testcluster.User{Name: "lena", Namespaces: []string{"a"}, ListNamespaces: true})
	return c
}

func TestTheMonitoringConfigIsReadByOneGetWithTheUsersTokenAndNeverListed(t *testing.T) {
	c := monitoringCluster(t)
	snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-admin"), true)
	if err != nil {
		t.Fatal(err)
	}
	objs := snap.Of(snapshot.ResMonitoringConfig)
	if len(objs) != 1 || objs[0].Map("prometheusK8s")["volumeClaimTemplate"] != false {
		t.Fatalf("read %v", objs)
	}
	got := false
	for _, call := range c.Calls() {
		if call.Method != "GET" {
			t.Errorf("a %s was sent to %s", call.Method, call.Path)
		}
		if call.Path == monitoringPath {
			got = true
			if call.Token != "tok-admin" {
				t.Errorf("the request carried %q, not the user's token", call.Token)
			}
		}
		if call.Path == "/api/v1/namespaces/openshift-monitoring/configmaps" {
			t.Errorf("the namespace's ConfigMaps were listed: %s?%s", call.Path, call.Query)
		}
	}
	if !got {
		t.Error("the one named ConfigMap was never asked for")
	}
	for _, o := range snap.Of(snapshot.ResConfigMaps) {
		if o.Str("metadata", "name") == "other-config" || o.Str("metadata", "name") == "cluster-monitoring-config" {
			t.Errorf("the checkups' list picked up %v", o)
		}
	}
}

func TestAUserWhoMayNotReadTheMonitoringConfigGetsARefusalAndNoDataOfIt(t *testing.T) {
	c := monitoringCluster(t)
	reader := collector.New(collector.Options{})
	for _, tc := range []struct {
		token    string
		fullRead bool
	}{{"tok-nocm", true}, {"tok-limited", false}} {
		snap, err := reader.Collect(context.Background(), cfgFor(t, c, tc.token), tc.fullRead)
		if err != nil {
			t.Fatal(err)
		}
		if len(snap.Of(snapshot.ResMonitoringConfig)) != 0 || !snap.Refused(snapshot.ResMonitoringConfig) {
			t.Errorf("%s: objects %v refused %v", tc.token, snap.Of(snapshot.ResMonitoringConfig), snap.Refused(snapshot.ResMonitoringConfig))
		}
		state, why := snap.PrometheusStorage()
		if state != snapshot.StorageNotKnown || !strings.Contains(why, "do not allow") {
			t.Errorf("%s: %v %q", tc.token, state, why)
		}
		for _, r := range snap.Scope.Refusals {
			if r.Resource == snapshot.ResMonitoringConfig && (r.Verb != "get" || !strings.Contains(r.Role, "cluster-monitoring-config") || strings.Contains(r.Role, "list")) {
				t.Errorf("%s: the refusal asks for more than a get of the one object: %+v", tc.token, r)
			}
		}
	}
}

// A 404 is an answer: the user was allowed to ask (a user without the right gets 403), and the cluster runs on
// OpenShift's defaults, which have no persistent storage for Prometheus.
func TestAMonitoringConfigThatDoesNotExistIsKeptAsAnAnswerAndMeansTheDefaults(t *testing.T) {
	c := newCluster(t)
	c.Define("", "v1", "configmaps", "ConfigMap", true)
	snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-admin"), true)
	if err != nil {
		t.Fatal(err)
	}
	state, why := snap.PrometheusStorage()
	if snap.Refused(snapshot.ResMonitoringConfig) || state != snapshot.StorageDefaults || why != "" {
		t.Errorf("%v %q", state, why)
	}
}

// The full-read check asks for the right the collector uses: get on the one object, not list on every ConfigMap.
func TestTheOptionalCheckAsksForAGetOfTheOneConfigMapNotAListOfThem(t *testing.T) {
	c := monitoringCluster(t)
	reader := collector.New(collector.Options{})
	if ok, err := reader.CanReadOptional(context.Background(), cfgFor(t, c, "tok-admin")); err != nil || !ok {
		t.Fatalf("%v %v", ok, err)
	}
	if ok, err := reader.CanReadOptional(context.Background(), cfgFor(t, c, "tok-nocm")); err != nil || ok {
		t.Fatalf("a user without ConfigMaps may read the optional kinds: %v %v", ok, err)
	}
}

// The check must ask for the right the read uses. Were it "list", a user holding get on the one ConfigMap would be told
// no, and one holding list would be told yes though the read asks for get.
func TestTheOptionalCheckSendsAGetReviewNamingTheOneConfigMapInItsNamespace(t *testing.T) {
	c := monitoringCluster(t)
	if _, err := collector.New(collector.Options{}).CanReadOptional(context.Background(), cfgFor(t, c, "tok-admin")); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range c.Reviews() {
		if r.Resource != "configmaps" || r.Name == "" {
			continue
		}
		found = true
		if r.Verb != "get" || r.Name != "cluster-monitoring-config" || r.Namespace != "openshift-monitoring" || r.Group != "" || r.Token != "tok-admin" {
			t.Errorf("the review was %+v", r)
		}
	}
	if !found {
		t.Errorf("no review named the ConfigMap: %+v", c.Reviews())
	}
}

// An error that is neither a refusal nor a 404 on this optional ConfigMap is "not known" with a reason; it never
// fails the snapshot, which everything else in the cluster would otherwise lose.
func TestAFailedReadOfTheMonitoringConfigIsNotKnownAndDoesNotFailTheSnapshot(t *testing.T) {
	for name, tc := range map[string]struct {
		code int
		why  string
	}{"a 500": {500, "answered with an error"}, "no answer in time": {0, "did not answer in time"}} {
		c := monitoringCluster(t)
		c.AddVM("a", "vm", "node-1")
		c.FailPath(monitoringPath, tc.code)
		snap, err := collector.New(collector.Options{RequestTimeout: 400 * time.Millisecond}).Collect(context.Background(), cfgFor(t, c, "tok-admin"), true)
		if err != nil {
			t.Fatalf("%s: the snapshot failed: %v", name, err)
		}
		if len(snap.Of(snapshot.ResVMs)) == 0 {
			t.Errorf("%s: nothing else was read", name)
		}
		state, why := snap.PrometheusStorage()
		if state != snapshot.StorageNotKnown || !strings.Contains(why, tc.why) || strings.Contains(why, "do not allow") {
			t.Errorf("%s: %v %q", name, state, why)
		}
	}
}

// When the optional group is left out because the user cannot list the checkups' ConfigMaps and Jobs, the monitoring
// ConfigMap was never asked for, and the text does not claim the user lacks the right to read it.
func TestWhenTheOptionalGroupIsLeftOutTheMonitoringConfigIsNotCheckedAndTheTextSaysSo(t *testing.T) {
	c := monitoringCluster(t)
	snap, err := collector.New(collector.Options{}).Collect(collector.WithoutOptional(context.Background()), cfgFor(t, c, "tok-admin"), true)
	if err != nil {
		t.Fatal(err)
	}
	state, why := snap.PrometheusStorage()
	if state != snapshot.StorageNotKnown || !strings.Contains(why, "could not be checked") || strings.Contains(why, "do not allow") {
		t.Errorf("%v %q", state, why)
	}
	for _, call := range c.Calls() {
		if call.Path == monitoringPath {
			t.Error("the ConfigMap was asked for although the group was left out")
		}
	}
}
