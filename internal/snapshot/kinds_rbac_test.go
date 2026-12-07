package snapshot_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The ids are written out, so a misspelt plural or group fails.
func TestTheRBACKindsAreRegisteredAndOnlyRolesAndRoleBindingsAreNamespaced(t *testing.T) {
	for _, want := range []struct {
		id, resource string
		namespaced   bool
	}{
		{"roles.rbac.authorization.k8s.io", "roles", true},
		{"rolebindings.rbac.authorization.k8s.io", "rolebindings", true},
		{"clusterroles.rbac.authorization.k8s.io", "clusterroles", false},
		{"clusterrolebindings.rbac.authorization.k8s.io", "clusterrolebindings", false},
	} {
		k, ok := find(want.id)
		if !ok {
			t.Errorf("%s is not registered", want.id)
			continue
		}
		if k.Group != "rbac.authorization.k8s.io" || k.Version != "v1" || k.Resource != want.resource || k.Namespaced != want.namespaced || k.Namespace != "" || k.Project == nil {
			t.Errorf("%s registered as %+v", want.id, k)
		}
	}
	if snapshot.ResRoles != "roles.rbac.authorization.k8s.io" || snapshot.ResClusterRoleBindings != "clusterrolebindings.rbac.authorization.k8s.io" {
		t.Errorf("the constants are %q and %q", snapshot.ResRoles, snapshot.ResClusterRoleBindings)
	}
}

var rbacRules = []any{
	map[string]any{"apiGroups": []any{"kubevirt.io"}, "resources": []any{"virtualmachines"}, "resourceNames": []any{"web-01"}, "verbs": []any{"get", "delete"}, "comment": "free text"},
	map[string]any{"nonResourceURLs": []any{"/metrics"}, "verbs": []any{"get"}},
}

func TestARoleIsKeptAsItsRulesAndNothingElse(t *testing.T) {
	out := catProject(t, snapshot.ResRoles, snapshot.Object{
		"metadata": map[string]any{"name": "ops", "namespace": "prod", "uid": "u", "creationTimestamp": "2026-11-01T00:00:00Z",
			"annotations": map[string]any{"openshift.io/description": "the payroll team, call 555 0100"}, "labels": map[string]any{"owner": "alice"}},
		"rules": rbacRules,
	})
	if out.Str("metadata", "name") != "ops" || out.Str("metadata", "namespace") != "prod" {
		t.Fatalf("lost the name or namespace: %v", out)
	}
	rules := out.List("rules")
	if len(rules) != 1 {
		t.Fatalf("a rule with no resources (a non-resource URL rule) must be dropped, the other kept: %v", out["rules"])
	}
	r := rules[0]
	for _, k := range []string{"apiGroups", "resources", "resourceNames", "verbs"} {
		if _, ok := r[k]; !ok {
			t.Errorf("rule field %s was dropped", k)
		}
	}
	text := strings.ToLower(jsonString(out))
	for _, bad := range []string{"payroll", "555", "annotations", "uid", "free text", "nonresourceurls", "alice"} {
		if strings.Contains(text, bad) {
			t.Errorf("%q survived the projection: %s", bad, text)
		}
	}
}

func TestAClusterRoleKeepsItsLabelsAndItsAggregationRuleBecauseTheAggregationIsResolvedFromThem(t *testing.T) {
	out := catProject(t, snapshot.ResClusterRoles, snapshot.Object{
		"metadata": map[string]any{"name": "admin", "uid": "u", "annotations": map[string]any{"rbac.authorization.kubernetes.io/autoupdate": "true"},
			"labels": map[string]any{"rbac.authorization.k8s.io/aggregate-to-admin": "true"}},
		"aggregationRule": map[string]any{"clusterRoleSelectors": []any{map[string]any{"matchLabels": map[string]any{"rbac.authorization.k8s.io/aggregate-to-admin": "true"}}}},
		"rules":           rbacRules,
	})
	if out.Map("metadata", "labels")["rbac.authorization.k8s.io/aggregate-to-admin"] != "true" {
		t.Errorf("lost the labels: %v", out.Map("metadata"))
	}
	if len(out.List("aggregationRule", "clusterRoleSelectors")) != 1 {
		t.Errorf("lost the aggregation rule: %v", out)
	}
	if strings.Contains(jsonString(out), "autoupdate") || strings.Contains(jsonString(out), `"uid"`) {
		t.Errorf("annotations or uid survived: %v", out)
	}
	if len(out.List("rules")) != 1 {
		t.Errorf("rules %v", out["rules"])
	}
}

func TestABindingIsKeptAsItsRoleAndItsSubjects(t *testing.T) {
	for _, id := range []string{snapshot.ResRoleBindings, snapshot.ResClusterRoleBindings} {
		out := catProject(t, id, snapshot.Object{
			"metadata": map[string]any{"name": "b", "namespace": "prod", "uid": "u", "annotations": map[string]any{"openshift.io/description": "secret words"}},
			"roleRef":  map[string]any{"apiGroup": "rbac.authorization.k8s.io", "kind": "ClusterRole", "name": "kubevirt.io:edit"},
			"subjects": []any{
				map[string]any{"kind": "User", "apiGroup": "rbac.authorization.k8s.io", "name": "alice"},
				map[string]any{"kind": "ServiceAccount", "name": "robot", "namespace": "tools"},
				map[string]any{"kind": "Group", "name": "vm-team", "extra": "x"},
			},
		})
		if out.Str("roleRef", "kind") != "ClusterRole" || out.Str("roleRef", "name") != "kubevirt.io:edit" {
			t.Errorf("%s: lost the role: %v", id, out)
		}
		subjects := out.List("subjects")
		if len(subjects) != 3 || subjects[1].Str("namespace") != "tools" || subjects[2].Str("name") != "vm-team" {
			t.Errorf("%s: subjects %v", id, out["subjects"])
		}
		text := jsonString(out)
		for _, bad := range []string{"secret words", "annotations", `"uid"`, `"extra"`} {
			if strings.Contains(text, bad) {
				t.Errorf("%s: %q survived: %s", id, bad, text)
			}
		}
	}
}

func TestABindingWithNoSubjectsKeepsNoneAndDoesNotInventOne(t *testing.T) {
	out := catProject(t, snapshot.ResRoleBindings, snapshot.Object{
		"metadata": map[string]any{"name": "b", "namespace": "prod"}, "roleRef": map[string]any{"kind": "Role", "name": "r"},
	})
	if len(out.List("subjects")) != 0 {
		t.Errorf("%v", out)
	}
}
