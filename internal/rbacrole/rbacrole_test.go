package rbacrole_test

import (
	"sort"
	"strings"
	"testing"

	rbacv1 "k8s.io/api/rbac/v1"
	"sigs.k8s.io/yaml"

	"github.com/neil1taylor/virtlens/internal/rbacrole"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func TestEveryRegisteredKindIsReadableAndNothingElseIsGranted(t *testing.T) {
	want := map[string]bool{}
	for _, k := range snapshot.Kinds() {
		want[k.Group+"/"+k.Resource] = true
	}
	got := map[string]bool{}
	for _, r := range append(rbacrole.Rules(snapshot.Kinds()), rbacrole.OptionalRules(snapshot.Kinds())...) {
		if len(r.APIGroups) != 1 {
			t.Errorf("a rule names %d API groups: %v", len(r.APIGroups), r.APIGroups)
		}
		for _, res := range r.Resources {
			got[r.APIGroups[0]+"/"+res] = true
		}
	}
	for k := range want {
		if !got[k] {
			t.Errorf("%s is read by VirtLens but not granted", k)
		}
	}
	for k := range got {
		if !want[k] {
			t.Errorf("%s is granted but VirtLens does not read it", k)
		}
	}
	if len(want) < 10 {
		t.Fatalf("the registry looks empty: %d kinds", len(want))
	}
}

func TestOnlyGetListAndWatchAreGrantedAndNoWildcardAppears(t *testing.T) {
	for _, r := range rbacrole.Rules(snapshot.Kinds()) {
		verbs := append([]string(nil), r.Verbs...)
		sort.Strings(verbs)
		if strings.Join(verbs, ",") != "get,list,watch" {
			t.Errorf("verbs %v", r.Verbs)
		}
		for _, s := range append(append(append([]string(nil), r.APIGroups...), r.Resources...), r.ResourceNames...) {
			if strings.Contains(s, "*") {
				t.Errorf("wildcard in %v", r)
			}
		}
		if len(r.NonResourceURLs) != 0 || len(r.ResourceNames) != 0 {
			t.Errorf("unexpected selectors in %v", r)
		}
	}
}

func TestRulesAreGroupedSortedAndStable(t *testing.T) {
	kinds := []snapshot.Kind{
		{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines"},
		{Version: "v1", Resource: "pods"},
		{Group: "kubevirt.io", Version: "v1", Resource: "kubevirts"},
		{Version: "v1", Resource: "nodes"},
		{Group: "kubevirt.io", Version: "v1", Resource: "kubevirts"},
	}
	rules := rbacrole.Rules(kinds)
	if len(rules) != 2 {
		t.Fatalf("%v", rules)
	}
	if rules[0].APIGroups[0] != "" || strings.Join(rules[0].Resources, ",") != "nodes,pods" {
		t.Errorf("%v", rules[0])
	}
	if rules[1].APIGroups[0] != "kubevirt.io" || strings.Join(rules[1].Resources, ",") != "kubevirts,virtualmachines" {
		t.Errorf("%v", rules[1])
	}
}

func TestYAMLIsAClusterRoleThatParsesBack(t *testing.T) {
	b, err := rbacrole.YAML("virtlens-report", snapshot.Kinds())
	if err != nil {
		t.Fatal(err)
	}
	var cr rbacv1.ClusterRole
	if err := yaml.UnmarshalStrict(b, &cr); err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	if cr.Kind != "ClusterRole" || cr.APIVersion != "rbac.authorization.k8s.io/v1" || cr.Name != "virtlens-report" {
		t.Fatalf("%+v", cr.TypeMeta)
	}
	if len(cr.Rules) != len(rbacrole.Rules(snapshot.Kinds())) {
		t.Fatalf("%d rules", len(cr.Rules))
	}
	if strings.Contains(string(b), "creationTimestamp") {
		t.Errorf("noise in the output:\n%s", b)
	}
}
