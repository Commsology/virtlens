package fixtures_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func TestTheInfrastructureNameAddressAndClusterIDDoNotSurviveButTheNameStaysUsable(t *testing.T) {
	const realID = "8f6c1d52-3b0a-4c3e-9d7e-5a1b2c3d4e5f"
	b := &fixtures.Bundle{
		Meta: fixtures.Meta{ClusterName: "acme-prod", BundleVersion: fixtures.BundleVersion},
		Lists: []fixtures.List{
			{Group: "config.openshift.io", Version: "v1", Resource: "infrastructures", Items: []snapshot.Object{{
				"metadata": map[string]any{"name": "cluster"},
				"status": map[string]any{
					"infrastructureName": "acme-prod-x7k2p", "apiServerURL": "https://api.acme-prod.acmecorp.com:6443",
					"platformStatus": map[string]any{"type": "IBMCloud"},
				},
			}}},
			{Group: "config.openshift.io", Version: "v1", Resource: "clusterversions", Items: []snapshot.Object{{
				"metadata": map[string]any{"name": "version"},
				"spec":     map[string]any{"clusterID": realID},
				"status":   map[string]any{"desired": map[string]any{"version": "4.21.9"}},
			}}},
		},
	}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "acme-prod", APIHost: "api.acme-prod.acmecorp.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	_, content := written(t, out)
	for _, s := range []string{"acme", "x7k2p", realID} {
		if strings.Contains(strings.ToLower(content), s) {
			t.Errorf("%q survived", s)
		}
	}
	for _, s := range []string{"IBMCloud", "4.21.9", "infrastructureName"} {
		if !strings.Contains(content, s) {
			t.Errorf("%q was lost", s)
		}
	}
	if strings.Contains(content, `"infrastructureName":"cluster"`) {
		t.Error("the infrastructure name became the word cluster, which names no cluster")
	}
}
