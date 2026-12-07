package vmaccess_test

import (
	"encoding/json"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/vmaccess"
)

// cluster is a snapshot built from JSON objects of the four RBAC kinds.
type cluster struct {
	roles, bindings, clusterRoles, clusterBindings []string
	scope                                          snapshot.Scope
	unread                                         []string
}

func parse(t *testing.T, items []string) []snapshot.Object {
	t.Helper()
	var out []snapshot.Object
	for _, s := range items {
		var o snapshot.Object
		if err := json.Unmarshal([]byte(s), &o); err != nil {
			t.Fatalf("%v: %s", err, s)
		}
		out = append(out, o)
	}
	return out
}

func (c cluster) assess(t *testing.T) vmaccess.Result {
	t.Helper()
	sc := c.scope
	if sc.Namespaces == nil && len(sc.Refusals) == 0 {
		sc.FullRead = true
	}
	s := &snapshot.Snapshot{Scope: sc, Unread: c.unread, Objects: map[string][]snapshot.Object{
		snapshot.ResRoles: parse(t, c.roles), snapshot.ResRoleBindings: parse(t, c.bindings),
		snapshot.ResClusterRoles: parse(t, c.clusterRoles), snapshot.ResClusterRoleBindings: parse(t, c.clusterBindings),
	}}
	return vmaccess.Assess(s)
}

// clusterRole is a ClusterRole with the given rules (a JSON array).
func clusterRole(name, rules string) string {
	return `{"metadata":{"name":"` + name + `"},"rules":` + rules + `}`
}

// bindUser is a ClusterRoleBinding of a ClusterRole to one user.
func bindUser(binding, role, user string) string {
	return `{"metadata":{"name":"` + binding + `"},"roleRef":{"kind":"ClusterRole","name":"` + role + `"},"subjects":[{"kind":"User","name":"` + user + `"}]}`
}

// rightsOf is the rights one ClusterRole with these rules gives a user bound to it cluster-wide.
func rightsOf(t *testing.T, rules string) vmaccess.Entry {
	t.Helper()
	res := cluster{clusterRoles: []string{clusterRole("r", rules)}, clusterBindings: []string{bindUser("b", "r", "alice")}}.assess(t)
	if len(res.Entries) == 0 && res.BindingsRead == 1 && res.NoVMRights == 1 {
		// A binding that gives no right over VMs is counted, not listed: it is a row of "no".
		none := map[string]string{}
		for _, a := range vmaccess.Actions() {
			none[a.Key] = vmaccess.No
		}
		return vmaccess.Entry{Known: true, Rights: none}
	}
	if len(res.Entries) != 1 {
		t.Fatalf("want one entry, got %+v", res)
	}
	return res.Entries[0]
}

// want checks the grade of each action named; an action not named is not checked.
func want(t *testing.T, e vmaccess.Entry, grades map[string]string) {
	t.Helper()
	if !e.Known {
		t.Fatalf("the rights are not known: %+v", e)
	}
	for key, g := range grades {
		if e.Rights[key] != g {
			t.Errorf("%s: got %q, want %q (all: %v)", key, e.Rights[key], g, e.Rights)
		}
	}
}
