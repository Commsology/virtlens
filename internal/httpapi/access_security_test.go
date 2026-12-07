package httpapi_test

import (
	"strings"
	"testing"
)

// The RBAC kinds, served by the fake cluster. team-b's bindings name a subject no limited user of team-a may learn of,
// and so does the cluster-wide binding, which alice may not list.
func (e *invEnv) serveRBAC() {
	e.cluster.Define("rbac.authorization.k8s.io", "v1", "roles", "Role", true)
	e.cluster.Define("rbac.authorization.k8s.io", "v1", "rolebindings", "RoleBinding", true)
	e.cluster.Define("rbac.authorization.k8s.io", "v1", "clusterroles", "ClusterRole", false)
	e.cluster.Define("rbac.authorization.k8s.io", "v1", "clusterrolebindings", "ClusterRoleBinding", false)
	e.cluster.Add("clusterroles", "", "deleter", map[string]any{"rules": []any{map[string]any{"apiGroups": []any{"kubevirt.io"}, "resources": []any{"virtualmachines"}, "verbs": []any{"delete"}}}})
	for _, ns := range []string{"team-a", "team-b"} {
		who := "carol"
		if ns == "team-b" {
			who = "bob-secret"
		}
		e.cluster.Add("rolebindings", ns, "ops", map[string]any{
			"roleRef":  map[string]any{"kind": "ClusterRole", "name": "deleter"},
			"subjects": []any{map[string]any{"kind": "User", "name": who}},
		})
	}
	e.cluster.Add("clusterrolebindings", "", "everywhere", map[string]any{
		"roleRef":  map[string]any{"kind": "ClusterRole", "name": "deleter"},
		"subjects": []any{map[string]any{"kind": "Group", "name": "cluster-secret-group"}, map[string]any{"kind": "ServiceAccount", "name": "robot", "namespace": "team-b-secret"}},
	})
}

var accessSecrets = []string{"bob-secret", "cluster-secret-group", "team-b"}

func TestALimitedUserSeesOnlyTheBindingsOfTheirOwnNamespacesAndLearnsNothingOfTheOthers(t *testing.T) {
	for _, order := range []string{"admin loads the shared snapshot first", "alice goes first"} {
		t.Run(order, func(t *testing.T) {
			e := newInvEnv(t, nil)
			e.serveRBAC()
			if strings.HasPrefix(order, "admin") {
				admin, _ := e.signIn(t, "tok-admin")
				if got := rowNames(t, e.get(t, "/api/v1/tables/access", admin)); len(got) != 4 {
					t.Fatalf("the full-read user sees %v: want the two role bindings and the two subjects of the cluster binding", got)
				}
			}
			alice, _ := e.signIn(t, "tok-alice")
			for _, p := range []string{"/api/v1/tables/access", "/api/v1/tables/access?pageSize=500", "/api/v1/tables/access?q=secret", "/api/v1/tables/access.csv",
				"/api/v1/reports/access", "/api/v1/search?q=secret", "/api/v1/health", "/api/v1/tables/findings"} {
				r := e.get(t, p, alice)
				if r.StatusCode != 200 {
					t.Errorf("%s: %d %s", p, r.StatusCode, r.Body)
				}
				for _, secret := range accessSecrets {
					if strings.Contains(string(r.Body), secret) {
						t.Errorf("%s: %q reached a limited user: %.300s", p, secret, r.Body)
					}
				}
			}
			rows := rowNames(t, e.get(t, "/api/v1/tables/access", alice))
			if len(rows) != 1 || !strings.Contains(rows[0], "carol") {
				t.Errorf("alice sees %v, want only carol's binding in team-a", rows)
			}
			table := e.get(t, "/api/v1/tables/access", alice).json(t)
			text, _ := table["stateMessage"].(string)
			if !strings.Contains(text, "clusterrolebindings") {
				t.Errorf("the table must say the cluster-wide bindings could not be read, so a missing row is not 'no access': %v", table["stateMessage"])
			}
		})
	}
}

func TestTheAccessReportReadsOnlyWhatIsAlreadyInTheSnapshotAndNeverTestsARight(t *testing.T) {
	e := newInvEnv(t, nil)
	e.serveRBAC()
	admin, _ := e.signIn(t, "tok-admin")
	alice, _ := e.signIn(t, "tok-alice")
	e.get(t, "/api/v1/tables/access", admin)
	e.get(t, "/api/v1/tables/access", alice)
	before := len(e.cluster.Calls())
	for _, who := range []string{"admin", "alice"} {
		cookie := admin
		if who == "alice" {
			cookie = alice
		}
		for _, p := range []string{"/api/v1/tables/access", "/api/v1/tables/access.csv", "/api/v1/reports/access", "/api/v1/health"} {
			if r := e.get(t, p, cookie); r.StatusCode != 200 {
				t.Errorf("%s as %s: %d", p, who, r.StatusCode)
			}
		}
	}
	for _, c := range e.cluster.Calls()[before:] {
		t.Errorf("a request reached the cluster while the report was served: %s %s", c.Method, c.Path)
	}
	for _, c := range e.cluster.Calls() {
		if strings.Contains(strings.ToLower(c.Path), "subjectaccessreviews") && c.Method == "POST" && !strings.Contains(c.Path, "selfsubjectaccessreviews") {
			t.Errorf("a SubjectAccessReview (a test of another subject's right) was made: %s", c.Path)
		}
	}
	if v := e.cluster.Violations(); len(v) != 0 {
		t.Errorf("writes were refused: %v", v)
	}
}
