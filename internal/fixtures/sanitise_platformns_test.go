package fixtures_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/platformns"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// testdata/live-platform-namespaces.txt is the platform namespaces read from the lab cluster on 21 November 2026.
func TestEveryPlatformNamespaceSeenOnTheLabIsInTheList(t *testing.T) {
	raw, err := os.ReadFile("testdata/live-platform-namespaces.txt")
	if err != nil {
		t.Fatal(err)
	}
	names := strings.Fields(string(raw))
	if len(names) != 76 {
		t.Fatalf("%d names", len(names))
	}
	for _, ns := range names {
		if !platformns.Is(ns) {
			t.Errorf("%q is a platform namespace on the lab and is not in the list", ns)
		}
	}
	for _, ns := range []string{"openshift-catalogd", "openshift-operator-controller", "openshift-cluster-olm-operator", "openshift-cluster-api", "openshift-cloud-platform-infra", "openshift-platform-operators"} {
		if !platformns.Is(ns) {
			t.Errorf("%q (OpenShift 4.21) is not in the list", ns)
		}
	}
}

// Kasten's namespace and the BRS connector's keep their names, but an object in them can carry a customer's name,
// so it is still hidden: they are public, not system.
func TestAnObjectInKastensNamespaceHasItsNameHiddenWhileTheNamespaceStays(t *testing.T) {
	b := &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example-cluster", CapturedAt: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{{Version: "v1", Resource: "configmaps", Items: []snapshot.Object{{
			"apiVersion": "v1", "kind": "ConfigMap", "metadata": map[string]any{"name": "payroll-export-settings", "namespace": "kasten-io"},
		}}}},
	}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	all := names + content
	if strings.Contains(all, "payroll") {
		t.Error("the object's name survived")
	}
	if !strings.Contains(all, `"kasten-io"`) {
		t.Error("the namespace was replaced")
	}
}
