// Package rbacrole writes the cluster role a report account needs: read access
// to exactly the kinds VirtLens reads. It is generated from the kind registry,
// the one list of what VirtLens reads, so the role cannot fall behind it.
package rbacrole

import (
	"sort"

	rbacv1 "k8s.io/api/rbac/v1"
	"sigs.k8s.io/yaml"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Verbs are everything the role allows. VirtLens only lists, but a reader of a
// read-only role expects get and watch beside list, and none of the three can
// change anything.
var Verbs = []string{"get", "list", "watch"}

// Rules lists one rule per API group, for the kinds given but the optional ones: groups in order with
// the core group first, resources in order, each named once. The optional kinds (ConfigMaps and Jobs, which only the
// checkups read) are left out, because an always-on role should not read every ConfigMap of a cluster for a feature
// that may be off; OptionalRules lists them.
func Rules(kinds []snapshot.Kind) []rbacv1.PolicyRule { return rules(kinds, false) }

// OptionalRules is Rules for the optional kinds alone.
func OptionalRules(kinds []snapshot.Kind) []rbacv1.PolicyRule { return rules(kinds, true) }

func rules(kinds []snapshot.Kind, optional bool) []rbacv1.PolicyRule {
	byGroup := map[string]map[string]bool{}
	for _, k := range kinds {
		if k.Optional != optional {
			continue
		}
		if byGroup[k.Group] == nil {
			byGroup[k.Group] = map[string]bool{}
		}
		byGroup[k.Group][k.Resource] = true
	}
	groups := make([]string, 0, len(byGroup))
	for g := range byGroup {
		groups = append(groups, g)
	}
	sort.Strings(groups)
	rules := make([]rbacv1.PolicyRule, 0, len(groups))
	for _, g := range groups {
		resources := make([]string, 0, len(byGroup[g]))
		for r := range byGroup[g] {
			resources = append(resources, r)
		}
		sort.Strings(resources)
		rules = append(rules, rbacv1.PolicyRule{APIGroups: []string{g}, Resources: resources, Verbs: append([]string(nil), Verbs...)})
	}
	return rules
}

// RulesYAML is Rules as a YAML list, for a template that supplies the rest of the role.
func RulesYAML(kinds []snapshot.Kind) ([]byte, error) { return yaml.Marshal(Rules(kinds)) }

// OptionalRulesYAML is OptionalRules as a YAML list.
func OptionalRulesYAML(kinds []snapshot.Kind) ([]byte, error) {
	return yaml.Marshal(OptionalRules(kinds))
}

// YAML is a ClusterRole named name holding Rules(kinds).
func YAML(name string, kinds []snapshot.Kind) ([]byte, error) { return YAMLWith(name, kinds, false) }

// YAMLWith is YAML, and with withOptional also holds OptionalRules(kinds).
func YAMLWith(name string, kinds []snapshot.Kind, withOptional bool) ([]byte, error) {
	r := Rules(kinds)
	if withOptional {
		r = append(r, OptionalRules(kinds)...)
	}
	return yaml.Marshal(map[string]any{
		"apiVersion": "rbac.authorization.k8s.io/v1",
		"kind":       "ClusterRole",
		"metadata":   map[string]any{"name": name},
		"rules":      r,
	})
}
