package vmaccess_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/vmaccess"
)

const deleteVMs = `[{"apiGroups":["kubevirt.io"],"resources":["virtualmachines"],"verbs":["delete"]}]`
const viewVMs = `[{"apiGroups":["kubevirt.io"],"resources":["virtualmachines"],"verbs":["get","list"]}]`

func find(t *testing.T, res vmaccess.Result, subject string) vmaccess.Entry {
	t.Helper()
	for _, e := range res.Entries {
		if e.Subject == subject {
			return e
		}
	}
	t.Fatalf("no entry for %s in %+v", subject, res.Entries)
	return vmaccess.Entry{}
}

func TestARoleBindingToAClusterRoleIsScopedToItsNamespaceAndAClusterRoleBindingIsNot(t *testing.T) {
	res := cluster{
		clusterRoles:    []string{clusterRole("deleter", deleteVMs)},
		bindings:        []string{`{"metadata":{"name":"rb","namespace":"prod"},"roleRef":{"kind":"ClusterRole","name":"deleter"},"subjects":[{"kind":"User","name":"alice"}]}`},
		clusterBindings: []string{bindUser("crb", "deleter", "bob")},
	}.assess(t)
	a, b := find(t, res, "alice"), find(t, res, "bob")
	if a.Scope != "prod" || a.ClusterWide || a.GrantedBy != "RoleBinding" || a.Binding != "rb" || a.Role != "deleter" || a.RoleKind != "ClusterRole" {
		t.Errorf("alice: %+v", a)
	}
	if b.Scope != vmaccess.AllNamespaces || !b.ClusterWide || b.GrantedBy != "ClusterRoleBinding" || b.Binding != "crb" {
		t.Errorf("bob: %+v", b)
	}
	want(t, a, map[string]string{"delete": yes})
	want(t, b, map[string]string{"delete": yes})
}

func TestARoleBindingToARoleUsesTheRoleOfItsOwnNamespaceOnly(t *testing.T) {
	res := cluster{
		roles: []string{
			`{"metadata":{"name":"ops","namespace":"prod"},"rules":` + deleteVMs + `}`,
			`{"metadata":{"name":"ops","namespace":"dev"},"rules":` + viewVMs + `}`,
		},
		bindings: []string{
			`{"metadata":{"name":"rb","namespace":"dev"},"roleRef":{"kind":"Role","name":"ops"},"subjects":[{"kind":"User","name":"carol"}]}`,
		},
	}.assess(t)
	e := find(t, res, "carol")
	want(t, e, map[string]string{"view": yes, "delete": no})
	if e.RoleKind != "Role" {
		t.Errorf("%+v", e)
	}
}

func TestAClusterRoleBoundInOneNamespaceGivesNothingInAnother(t *testing.T) {
	res := cluster{
		clusterRoles: []string{clusterRole("deleter", deleteVMs)},
		bindings:     []string{`{"metadata":{"name":"rb","namespace":"prod"},"roleRef":{"kind":"ClusterRole","name":"deleter"},"subjects":[{"kind":"User","name":"alice"}]}`},
	}.assess(t)
	for _, e := range res.Entries {
		if e.Scope != "prod" {
			t.Errorf("an entry outside prod: %+v", e)
		}
	}
}

func TestSubjectsAreUsersGroupsAndServiceAccountsAndAServiceAccountWithoutANamespaceTakesTheBindings(t *testing.T) {
	res := cluster{
		clusterRoles: []string{clusterRole("viewer", viewVMs)},
		bindings: []string{`{"metadata":{"name":"rb","namespace":"prod"},"roleRef":{"kind":"ClusterRole","name":"viewer"},"subjects":[
			{"kind":"User","name":"alice"},{"kind":"Group","name":"vm-team"},{"kind":"ServiceAccount","name":"robot"},{"kind":"ServiceAccount","name":"other","namespace":"tools"}]}`},
		clusterBindings: []string{`{"metadata":{"name":"crb"},"roleRef":{"kind":"ClusterRole","name":"viewer"},"subjects":[{"kind":"ServiceAccount","name":"nowhere"},{"kind":"ServiceAccount","name":"ok","namespace":"tools"}]}`},
	}.assess(t)
	got := map[string]string{}
	for _, e := range res.Entries {
		got[e.Subject] = e.SubjectKind + "/" + e.SubjectNamespace
	}
	want := map[string]string{"alice": "User/", "vm-team": "Group/", "robot": "ServiceAccount/prod", "other": "ServiceAccount/tools", "ok": "ServiceAccount/tools"}
	if len(got) != len(want) {
		t.Fatalf("subjects %v, want %v (a cluster binding's service account with no namespace matches no one)", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %q, want %q", k, got[k], v)
		}
	}
}

func TestBroadGroupsAreFlaggedWithWhoTheyReach(t *testing.T) {
	res := cluster{
		clusterRoles: []string{clusterRole("viewer", viewVMs)},
		clusterBindings: []string{`{"metadata":{"name":"crb"},"roleRef":{"kind":"ClusterRole","name":"viewer"},"subjects":[
			{"kind":"Group","name":"system:authenticated"},{"kind":"Group","name":"system:unauthenticated"},{"kind":"Group","name":"system:serviceaccounts"},{"kind":"Group","name":"system:serviceaccounts:prod"},{"kind":"Group","name":"vm-team"}]}`},
	}.assess(t)
	for subject, flag := range map[string]string{
		"system:authenticated": "every signed-in user", "system:unauthenticated": "everyone, signed in or not",
		"system:serviceaccounts": "every service account", "system:serviceaccounts:prod": "every service account in prod",
	} {
		if f := strings.Join(find(t, res, subject).Flags, ", "); !strings.Contains(f, flag) {
			t.Errorf("%s: flags %q lack %q", subject, f, flag)
		}
	}
	if f := find(t, res, "vm-team").Flags; len(f) != 0 {
		t.Errorf("an ordinary group was flagged: %v", f)
	}
}

func TestTheKubeVirtRolesAreFlaggedByName(t *testing.T) {
	res := cluster{
		clusterRoles:    []string{clusterRole("kubevirt.io:edit", viewVMs), clusterRole("other", viewVMs)},
		clusterBindings: []string{bindUser("a", "kubevirt.io:edit", "alice"), bindUser("b", "other", "bob")},
	}.assess(t)
	if f := strings.Join(find(t, res, "alice").Flags, ", "); !strings.Contains(f, "kubevirt.io:edit") {
		t.Errorf("flags %q", f)
	}
	if f := find(t, res, "bob").Flags; len(f) != 0 {
		t.Errorf("flags %v", f)
	}
}

func TestABindingThatGivesNoRightOverVMsIsCountedAndNotListed(t *testing.T) {
	res := cluster{
		clusterRoles:    []string{clusterRole("pods", `[{"apiGroups":[""],"resources":["pods"],"verbs":["get"]}]`), clusterRole("viewer", viewVMs)},
		clusterBindings: []string{bindUser("a", "pods", "alice"), bindUser("b", "viewer", "bob")},
	}.assess(t)
	if len(res.Entries) != 1 || res.Entries[0].Subject != "bob" {
		t.Fatalf("entries %+v", res.Entries)
	}
	if res.BindingsRead != 2 || res.NoVMRights != 1 {
		t.Errorf("read %d, no rights %d", res.BindingsRead, res.NoVMRights)
	}
}

func TestARoleBoundToNobodyReadableIsMissingNotAllowed(t *testing.T) {
	res := cluster{clusterBindings: []string{bindUser("a", "gone", "alice")}}.assess(t)
	e := find(t, res, "alice")
	want(t, e, map[string]string{"view": no, "delete": no})
	if !strings.Contains(e.Reason, "gone") || !strings.Contains(e.Reason, "no such") {
		t.Errorf("reason %q should say the role does not exist", e.Reason)
	}
}

// The aggregation: the ClusterRole "admin" selects, by label, the ClusterRoles aggregated into it. The cluster copies
// their rules into its own, and its authorizer reads only those copies.
func aggregated(rules string) []string {
	return []string{
		`{"metadata":{"name":"admin"},"aggregationRule":{"clusterRoleSelectors":[{"matchLabels":{"rbac.authorization.k8s.io/aggregate-to-admin":"true"}}]},"rules":` + rules + `}`,
		`{"metadata":{"name":"kubevirt.io:admin","labels":{"rbac.authorization.k8s.io/aggregate-to-admin":"true"}},"rules":` + deleteVMs + `}`,
		`{"metadata":{"name":"unrelated","labels":{"rbac.authorization.k8s.io/aggregate-to-view":"true"}},"rules":[{"apiGroups":["subresources.kubevirt.io"],"resources":["virtualmachineinstances/console"],"verbs":["get"]}]}`,
	}
}

func TestAnAggregatedRoleGivesTheRulesTheClusterCopiedIntoIt(t *testing.T) {
	res := cluster{clusterRoles: aggregated(deleteVMs), clusterBindings: []string{bindUser("b", "admin", "alice")}}.assess(t)
	e := find(t, res, "alice")
	want(t, e, map[string]string{"delete": yes, "console": no})
	for _, n := range res.Notes {
		if strings.Contains(n, "aggregat") {
			t.Errorf("a complete aggregation was reported as pending: %q", n)
		}
	}
}

func TestAnAggregatedRoleWhoseRulesTheClusterHasNotCopiedYetGivesNothingAndSaysSo(t *testing.T) {
	res := cluster{clusterRoles: aggregated(`[]`), clusterBindings: []string{bindUser("b", "admin", "alice")}}.assess(t)
	e := find(t, res, "alice")
	want(t, e, map[string]string{"delete": no})
	joined := strings.Join(res.Notes, " ") + e.Reason
	if !strings.Contains(joined, "admin") || !strings.Contains(joined, "aggregat") || !strings.Contains(joined, "kubevirt.io:admin") {
		t.Errorf("no note says the aggregation of admin is behind (the role it is missing: kubevirt.io:admin): notes %v, reason %q", res.Notes, e.Reason)
	}
}

func TestAnAggregationSelectsByMatchExpressionsToo(t *testing.T) {
	roles := []string{
		`{"metadata":{"name":"agg"},"aggregationRule":{"clusterRoleSelectors":[{"matchExpressions":[{"key":"team","operator":"In","values":["vm","db"]}]}]},"rules":[]}`,
		`{"metadata":{"name":"picked-zzz","labels":{"team":"vm"}},"rules":` + deleteVMs + `}`,
		`{"metadata":{"name":"skipped-qqq","labels":{"team":"web"}},"rules":` + viewVMs + `}`,
	}
	res := cluster{clusterRoles: roles, clusterBindings: []string{bindUser("b", "agg", "alice")}}.assess(t)
	joined := strings.Join(res.Notes, " ")
	if !strings.Contains(joined, "picked-zzz") || strings.Contains(joined, "skipped-qqq") {
		t.Errorf("the note should name the selected role and not the other: %v", res.Notes)
	}
}

func TestARoleThatIsNotAggregatedIsNeverReportedAsBehind(t *testing.T) {
	res := cluster{clusterRoles: aggregated(deleteVMs)[1:], clusterBindings: []string{bindUser("b", "kubevirt.io:admin", "alice")}}.assess(t)
	for _, n := range res.Notes {
		if strings.Contains(n, "aggregat") {
			t.Errorf("%q", n)
		}
	}
}

func refusal(resource, ns string) snapshot.Refusal {
	return snapshot.Refusal{Resource: resource, Namespace: ns, Verb: "list", Role: "Ask for a role that allows only: list " + resource}
}

func TestClusterRolesThatCannotBeReadMakeTheRightsOfARoleBindingNotKnown(t *testing.T) {
	res := cluster{
		scope: snapshot.Scope{Namespaces: []string{"prod"}, Refusals: []snapshot.Refusal{refusal(snapshot.ResClusterRoles, ""), refusal(snapshot.ResClusterRoleBindings, "")}},
		roles: []string{`{"metadata":{"name":"ops","namespace":"prod"},"rules":` + deleteVMs + `}`},
		bindings: []string{
			`{"metadata":{"name":"b1","namespace":"prod"},"roleRef":{"kind":"ClusterRole","name":"kubevirt.io:edit"},"subjects":[{"kind":"User","name":"alice"}]}`,
			`{"metadata":{"name":"b2","namespace":"prod"},"roleRef":{"kind":"Role","name":"ops"},"subjects":[{"kind":"User","name":"bob"}]}`,
		},
	}.assess(t)
	a := find(t, res, "alice")
	if a.Known || len(a.Rights) != 0 || !strings.Contains(a.Reason, snapshot.ResClusterRoles) {
		t.Errorf("alice's rights must be not known, naming the unreadable kind: %+v", a)
	}
	if a.Role != "kubevirt.io:edit" {
		t.Errorf("the role is still named: %+v", a)
	}
	want(t, find(t, res, "bob"), map[string]string{"delete": yes})
	if res.ClusterBindings.Read || !strings.Contains(res.ClusterBindings.Why, snapshot.ResClusterRoleBindings) {
		t.Errorf("the cluster bindings were not read: %+v", res.ClusterBindings)
	}
	if !res.RoleBindings.Read {
		t.Errorf("the role bindings were read: %+v", res.RoleBindings)
	}
}

func TestANamespaceWhoseRoleBindingsWereRefusedIsListedAsUnread(t *testing.T) {
	res := cluster{
		scope:        snapshot.Scope{Namespaces: []string{"dev", "prod"}, Refusals: []snapshot.Refusal{refusal(snapshot.ResRoleBindings, "dev")}},
		clusterRoles: []string{clusterRole("viewer", viewVMs)},
		bindings:     []string{`{"metadata":{"name":"b","namespace":"prod"},"roleRef":{"kind":"ClusterRole","name":"viewer"},"subjects":[{"kind":"User","name":"alice"}]}`},
	}.assess(t)
	if len(res.UnreadNamespaces) != 1 || res.UnreadNamespaces[0] != "dev" {
		t.Errorf("unread namespaces %v", res.UnreadNamespaces)
	}
	if !res.RoleBindings.Read {
		t.Errorf("one namespace was read: %+v", res.RoleBindings)
	}
}

func TestRolesRefusedInOneNamespaceMakeOnlyThatNamespacesRoleBindingsNotKnown(t *testing.T) {
	res := cluster{
		scope: snapshot.Scope{Namespaces: []string{"dev", "prod"}, Refusals: []snapshot.Refusal{refusal(snapshot.ResRoles, "dev")}},
		roles: []string{`{"metadata":{"name":"ops","namespace":"prod"},"rules":` + deleteVMs + `}`},
		bindings: []string{
			`{"metadata":{"name":"b","namespace":"prod"},"roleRef":{"kind":"Role","name":"ops"},"subjects":[{"kind":"User","name":"alice"}]}`,
			`{"metadata":{"name":"b","namespace":"dev"},"roleRef":{"kind":"Role","name":"ops"},"subjects":[{"kind":"User","name":"bob"}]}`,
		},
	}.assess(t)
	want(t, find(t, res, "alice"), map[string]string{"delete": yes})
	if b := find(t, res, "bob"); b.Known || !strings.Contains(b.Reason, "dev") {
		t.Errorf("bob: %+v", b)
	}
}

func TestAKindTheRecordingNeverListedIsNotKnownAndNotNone(t *testing.T) {
	res := cluster{unread: []string{snapshot.ResRoleBindings, snapshot.ResClusterRoleBindings, snapshot.ResRoles, snapshot.ResClusterRoles}}.assess(t)
	if res.RoleBindings.Read || res.ClusterBindings.Read || len(res.Entries) != 0 {
		t.Fatalf("%+v", res)
	}
	if !strings.Contains(res.RoleBindings.Why, "recording") || !strings.Contains(res.ClusterBindings.Why, "recording") {
		t.Errorf("the reason must say the recording never listed them: %q / %q", res.RoleBindings.Why, res.ClusterBindings.Why)
	}
}

func TestANilSnapshotHasNothing(t *testing.T) {
	if res := vmaccess.Assess(nil); len(res.Entries) != 0 {
		t.Errorf("%+v", res)
	}
}

func TestEntriesAreInAStableOrder(t *testing.T) {
	c := cluster{
		clusterRoles:    []string{clusterRole("viewer", viewVMs)},
		clusterBindings: []string{bindUser("b", "viewer", "zed"), bindUser("a", "viewer", "amy")},
		bindings:        []string{`{"metadata":{"name":"rb","namespace":"prod"},"roleRef":{"kind":"ClusterRole","name":"viewer"},"subjects":[{"kind":"User","name":"mia"}]}`},
	}
	a, b := c.assess(t), c.assess(t)
	var order []string
	for _, e := range a.Entries {
		order = append(order, e.Scope+"/"+e.Subject)
	}
	if strings.Join(order, ",") != "All namespaces/amy,All namespaces/zed,prod/mia" {
		t.Errorf("order %v", order)
	}
	if len(a.Entries) != len(b.Entries) {
		t.Fatal("different lengths")
	}
}

func TestARoleBindingToARoleThatExistsOnlyInAnotherNamespaceFindsNothing(t *testing.T) {
	res := cluster{
		roles:    []string{`{"metadata":{"name":"ops","namespace":"prod"},"rules":` + deleteVMs + `}`},
		bindings: []string{`{"metadata":{"name":"rb","namespace":"dev"},"roleRef":{"kind":"Role","name":"ops"},"subjects":[{"kind":"User","name":"carol"}]}`},
	}.assess(t)
	e := find(t, res, "carol")
	want(t, e, map[string]string{"delete": no})
	if !strings.Contains(e.Reason, "no such Role") {
		t.Errorf("reason %q", e.Reason)
	}
}

func TestAnAggregationSelectsByNotInExistsAndDoesNotExistToo(t *testing.T) {
	selector := func(expr string) []string {
		return []string{
			`{"metadata":{"name":"agg"},"aggregationRule":{"clusterRoleSelectors":[{"matchExpressions":[` + expr + `]}]},"rules":[]}`,
			`{"metadata":{"name":"labelled-aaa","labels":{"team":"vm"}},"rules":` + deleteVMs + `}`,
			`{"metadata":{"name":"bare-bbb"},"rules":` + viewVMs + `}`,
		}
	}
	for _, c := range []struct {
		expr          string
		picks, avoids string
	}{
		{`{"key":"team","operator":"NotIn","values":["vm"]}`, "bare-bbb", "labelled-aaa"},
		{`{"key":"team","operator":"Exists"}`, "labelled-aaa", "bare-bbb"},
		{`{"key":"team","operator":"DoesNotExist"}`, "bare-bbb", "labelled-aaa"},
		{`{"key":"team","operator":"Unknown"}`, "", "labelled-aaa"},
	} {
		res := cluster{clusterRoles: selector(c.expr), clusterBindings: []string{bindUser("b", "agg", "alice")}}.assess(t)
		joined := strings.Join(res.Notes, " ")
		if c.picks != "" && !strings.Contains(joined, c.picks) || strings.Contains(joined, c.avoids) {
			t.Errorf("%s: want a note naming %q and not %q, got %v", c.expr, c.picks, c.avoids, res.Notes)
		}
	}
}

func TestAnAggregationThatIsBehindNamesOnlyTheRolesWhoseRulesAreMissing(t *testing.T) {
	roles := append(aggregated(deleteVMs), `{"metadata":{"name":"extra-ccc","labels":{"rbac.authorization.k8s.io/aggregate-to-admin":"true"}},"rules":`+viewVMs+`}`)
	res := cluster{clusterRoles: roles, clusterBindings: []string{bindUser("b", "admin", "alice")}}.assess(t)
	joined := strings.Join(res.Notes, " ")
	if !strings.Contains(joined, "extra-ccc") || strings.Contains(joined, "kubevirt.io:admin") {
		t.Errorf("the note should name extra-ccc, whose rules were not copied, and not kubevirt.io:admin, whose were: %v", res.Notes)
	}
	want(t, find(t, res, "alice"), map[string]string{"delete": yes})
}
