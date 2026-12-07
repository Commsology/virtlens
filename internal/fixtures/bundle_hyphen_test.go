package fixtures_test

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// network-attachment-definitions is a real resource name with hyphens; a bundle
// that holds it must write and read back.
func TestAListOfAResourceWithHyphensInItsNameRoundTrips(t *testing.T) {
	b := &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, SanitisationVersion: fixtures.SanitisationVersion, ClusterName: "c"},
		Lists: []fixtures.List{{Group: "k8s.cni.cncf.io", Version: "v1", Resource: "network-attachment-definitions",
			Items: []snapshot.Object{{"metadata": map[string]any{"name": "a", "namespace": "n"}}}}},
	}
	var buf bytes.Buffer
	if err := fixtures.Write(&buf, b); err != nil {
		t.Fatal(err)
	}
	got, err := fixtures.Read(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Lists, b.Lists) {
		t.Fatalf("%v", got.Lists)
	}
}

func TestAListNameThatLeavesTheBundleIsStillRefused(t *testing.T) {
	for _, res := range []string{"../etc", "a/b", "-x", ""} {
		b := &fixtures.Bundle{Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "c"},
			Lists: []fixtures.List{{Group: "g.io", Version: "v1", Resource: res}}}
		var buf bytes.Buffer
		if err := fixtures.Write(&buf, b); err == nil {
			if _, err := fixtures.Read(&buf); err == nil {
				t.Errorf("resource %q was accepted", res)
			}
		}
	}
}
