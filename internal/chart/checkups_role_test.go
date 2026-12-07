package chart_test

import (
	"os"
	"reflect"
	"strings"
	"testing"

	rbacv1 "k8s.io/api/rbac/v1"
	"sigs.k8s.io/yaml"

	"github.com/neil1taylor/virtlens/internal/rbacrole"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func roleRulesOf(t *testing.T, docs []obj) []rbacv1.PolicyRule {
	t.Helper()
	b, _ := yaml.Marshal(get(one(t, docs, "ClusterRole"), "rules"))
	var got []rbacv1.PolicyRule
	if err := yaml.UnmarshalStrict(b, &got); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestTheOptionalRulesAreGeneratedIntoTheirOwnFile(t *testing.T) {
	b, err := os.ReadFile(chartDir + "/files/checkups-role-rules.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var got []rbacv1.PolicyRule
	if err := yaml.UnmarshalStrict(b, &got); err != nil {
		t.Fatal(err)
	}
	if want := rbacrole.OptionalRules(snapshot.Kinds()); !reflect.DeepEqual(got, want) {
		t.Fatal("deploy/helm/virtlens/files/checkups-role-rules.yaml is out of step with the kind registry; regenerate it: go run ./cmd/virtlens rbac --rules-only --checkups-only > deploy/helm/virtlens/files/checkups-role-rules.yaml")
	}
}

// The scheduled export's role is always on when asked for, so it reads ConfigMaps and Jobs only when checkups are on
// (or the export is told to).
func TestTheExportRoleHoldsNoConfigMapOrJobUnlessCheckupsAreOnOrTheExportIsToldTo(t *testing.T) {
	base := rbacrole.Rules(snapshot.Kinds())
	both := append(append([]rbacv1.PolicyRule{}, base...), rbacrole.OptionalRules(snapshot.Kinds())...)
	for name, tc := range map[string]struct {
		set  []string
		want []rbacv1.PolicyRule
	}{
		"default":                {nil, base},
		"checkups on":            {[]string{"--set", "checkups.enabled=true"}, both},
		"export told to":         {[]string{"--set", "scheduledExport.includeCheckups=true"}, both},
		"checkups on, export no": {[]string{"--set", "checkups.enabled=true", "--set", "scheduledExport.includeCheckups=false"}, both},
	} {
		docs := scheduled(t, toPVC, append([]string{"--set", "scheduledExport.createReadRole=true"}, tc.set...))
		got := roleRulesOf(t, docs)
		has := func(rules []rbacv1.PolicyRule, res string) bool {
			for _, r := range rules {
				for _, x := range r.Resources {
					if x == res {
						return true
					}
				}
			}
			return false
		}
		for _, res := range []string{"configmaps", "jobs"} {
			if has(got, res) != has(tc.want, res) {
				t.Errorf("%s: %s in the role is %v, want %v", name, res, has(got, res), has(tc.want, res))
			}
		}
		if !strings.Contains(name, "default") {
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: rules %v", name, got)
		}
	}
}
