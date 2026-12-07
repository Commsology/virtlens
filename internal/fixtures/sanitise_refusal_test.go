package fixtures_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Seen in the lab capture of 20 November 2026: the suggestion text of a
// refusal names the resource and its API group, which are public, and the
// domain rule rewrote the group as a host name.
func TestARefusalsSuggestionKeepsTheResourceAndItsAPIGroup(t *testing.T) {
	const res = "clusteruserdefinednetworks.k8s.ovn.org"
	b := labBundle()
	b.Meta.Refusals = []snapshot.Refusal{
		{Resource: res, Verb: "list", Role: "Ask for a cluster role that allows only: list " + res + ". For example: oc create clusterrole virtlens-clusteruserdefinednetworks --verb=list --resource=" + res + ", bound to your user."},
		{Resource: "virtualmachines.kubevirt.io", Namespace: "acme-lab", Verb: "list", Role: "Ask for a role in namespace acme-lab that allows only: list virtualmachines.kubevirt.io. oc create role x --resource=virtualmachines.kubevirt.io -n acme-lab"},
	}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "example"})
	if err != nil {
		t.Fatal(err)
	}
	r := out.Meta.Refusals
	if len(r) != 2 || r[0].Resource != res {
		t.Fatalf("refusals %+v", r)
	}
	if strings.Count(r[0].Role, res) != 2 || strings.Contains(r[0].Role, "example.test") {
		t.Errorf("cluster-wide suggestion: %q", r[0].Role)
	}
	if strings.Count(r[1].Role, "virtualmachines.kubevirt.io") != 2 || strings.Contains(r[1].Role, "acme-lab") || strings.Contains(r[1].Role, "example.test") {
		t.Errorf("namespaced suggestion: %q", r[1].Role)
	}
}
