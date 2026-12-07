package fixtures_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// A word of the cluster's name that no field names as a name can survive every rule (the lab's
// DataProtectionApplication did). The sanitiser therefore ends by looking for fragments of the
// cluster's identity in what it is about to return, and refuses to return it when one is there.
func widgetBundle(clusterName, widget string) *fixtures.Bundle {
	b := seededBundle()
	b.Meta.ClusterName = clusterName
	b.Lists = append(b.Lists, fixtures.List{Group: "widgets.example", Version: "v1", Resource: "widgets", Items: []snapshot.Object{
		{"apiVersion": "widgets.example/v1", "kind": "Widget", "metadata": map[string]any{"name": widget, "namespace": "openshift-console"}},
	}})
	return b
}

func TestSanitiseRefusesToReturnABundleThatStillHoldsAWordOfTheClustersName(t *testing.T) {
	b := widgetBundle("zorblat-prod-eude", "zorblat-widget")
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "zorblat-prod-eude"})
	var leak *fixtures.IdentityLeakError
	if !errors.As(err, &leak) {
		t.Fatalf("got %v", err)
	}
	if out != nil {
		t.Error("a bundle was returned with the error")
	}
	msg := err.Error()
	for _, want := range []string{"zorblat", "widgets.example_v1_widgets.json"} {
		if !strings.Contains(msg, want) {
			t.Errorf("the error does not say %q: %s", want, msg)
		}
	}
}

func TestTheNameTheCaptureKnowsTheClusterByIsCheckedToo(t *testing.T) {
	b := widgetBundle("", "zorblat-widget")
	_, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "zorblat-prod-eude"})
	if err == nil {
		t.Fatal("the caller's cluster name was not checked")
	}
}

func TestTheInfrastructureNameAndClusterIDAreCheckedToo(t *testing.T) {
	const uid = "11112222-3333-4444-5555-666677778888"
	infra := fixtures.List{Group: "config.openshift.io", Version: "v1", Resource: "infrastructures", Items: []snapshot.Object{
		{"metadata": map[string]any{"name": "cluster"}, "status": map[string]any{"infrastructureName": "qwertyfrag-abc12"}},
	}}
	b := widgetBundle("lab", "qwertyfrag-widget")
	b.Lists = append(b.Lists, infra)
	if _, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "lab"}); err == nil || !strings.Contains(err.Error(), "qwertyfrag") {
		t.Fatalf("a word of the infrastructure name was not checked: %v", err)
	}
	b = widgetBundle("lab", "mixed-"+uid)
	b.Lists = append(b.Lists, fixtures.List{Group: "config.openshift.io", Version: "v1", Resource: "clusterversions", Items: []snapshot.Object{
		{"metadata": map[string]any{"name": "version"}, "spec": map[string]any{"clusterID": uid}},
	}})
	if frags := fixtures.IdentityFragments(b, fixtures.Identity{ClusterName: "lab"}); !hasFragment(frags, uid) {
		t.Fatalf("the cluster ID is not among the fragments: %v", frags)
	}
}

func TestACleanBundleAndWordsThatAreOnlyGenericAreNotRefused(t *testing.T) {
	// "cluster", "prod" and "eude" say nothing about one cluster; "cluster-1" is what the sanitiser itself writes.
	b := widgetBundle("acme-prod-cluster", "plain-widget")
	if _, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "acme-prod-cluster"}); err != nil {
		t.Fatal(err)
	}
	frags := fixtures.IdentityFragments(b, fixtures.Identity{ClusterName: "api-zorblat-prod-eude-example-com:6443"})
	for _, f := range frags {
		if f == "prod" || f == "example" || f == "com" || f == "6443" || f == "cluster" {
			t.Errorf("%q is not a fragment worth refusing for", f)
		}
	}
	if !hasFragment(frags, "zorblat") {
		t.Errorf("the distinctive word is missing: %v", frags)
	}
}

func hasFragment(in []string, s string) bool {
	for _, v := range in {
		if v == s {
			return true
		}
	}
	return false
}
