package rbacrole_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/rbacrole"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func grants(group, resource string, optionalToo bool) bool {
	rules := rbacrole.Rules(snapshot.Kinds())
	if optionalToo {
		rules = append(rules, rbacrole.OptionalRules(snapshot.Kinds())...)
	}
	for _, r := range rules {
		for _, res := range r.Resources {
			if r.APIGroups[0] == group && res == resource {
				return true
			}
		}
	}
	return false
}

// The always-on report role must not read every ConfigMap and Job in the cluster for a feature that may be off.
func TestTheReportRoleLeavesOutTheOptionalKindsAndTheirRulesAreAskedForOnTheirOwn(t *testing.T) {
	for _, r := range [][2]string{{"", "configmaps"}, {"batch", "jobs"}} {
		if grants(r[0], r[1], false) {
			t.Errorf("%s/%s is in the report role by default", r[0], r[1])
		}
		if !grants(r[0], r[1], true) {
			t.Errorf("%s/%s is in no role at all", r[0], r[1])
		}
	}
	if !grants("kubevirt.io", "virtualmachines", false) {
		t.Error("the required kinds are not in the report role")
	}
	if got := rbacrole.OptionalRules(snapshot.Kinds()); len(got) != 2 {
		t.Errorf("the optional rules are %v", got)
	}
}
