package fixtures_test

import (
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func rbacBundle() *fixtures.Bundle {
	m := func(kv ...any) map[string]any {
		out := map[string]any{}
		for i := 0; i < len(kv); i += 2 {
			out[kv[i].(string)] = kv[i+1]
		}
		return out
	}
	rbac := "rbac.authorization.k8s.io"
	return &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example-cluster", CapturedAt: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{
			{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines", Items: []snapshot.Object{{
				"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachine", "metadata": m("name", "payroll-db-01", "namespace", "acme-payroll"),
			}}},
			{Group: rbac, Version: "v1", Resource: "clusterroles", Items: []snapshot.Object{
				{"apiVersion": rbac + "/v1", "kind": "ClusterRole", "metadata": m("name", "acme-vm-operator"),
					"rules": []any{m("apiGroups", []any{"kubevirt.io"}, "resources", []any{"virtualmachines"}, "resourceNames", []any{"payroll-db-01", "acme-secret-vm"}, "verbs", []any{"get"})}},
				{"apiVersion": rbac + "/v1", "kind": "ClusterRole", "metadata": m("name", "kubevirt.io:edit", "labels", m("rbac.authorization.k8s.io/aggregate-to-edit", "true")),
					"rules": []any{m("apiGroups", []any{"kubevirt.io"}, "resources", []any{"virtualmachines"}, "verbs", []any{"get"})}},
				{"apiVersion": rbac + "/v1", "kind": "ClusterRole", "metadata": m("name", "edit"),
					"aggregationRule": m("clusterRoleSelectors", []any{m("matchLabels", m("rbac.authorization.k8s.io/aggregate-to-edit", "true"))}),
					"rules":           []any{m("apiGroups", []any{"kubevirt.io"}, "resources", []any{"virtualmachines"}, "verbs", []any{"get"})}},
				{"apiVersion": rbac + "/v1", "kind": "ClusterRole", "metadata": m("name", "cluster-admin")},
			}},
			{Group: rbac, Version: "v1", Resource: "clusterrolebindings", Items: []snapshot.Object{
				{"apiVersion": rbac + "/v1", "kind": "ClusterRoleBinding", "metadata": m("name", "acme-ops-crb"),
					"roleRef": m("apiGroup", rbac, "kind", "ClusterRole", "name", "acme-vm-operator"),
					"subjects": []any{m("kind", "User", "name", "IAM#alice.smith@acme.com"), m("kind", "Group", "name", "acme-vm-admins"),
						m("kind", "ServiceAccount", "name", "acme-robot", "namespace", "acme-tools")}},
				{"apiVersion": rbac + "/v1", "kind": "ClusterRoleBinding", "metadata": m("name", "cluster-admins"),
					"roleRef":  m("apiGroup", rbac, "kind", "ClusterRole", "name", "cluster-admin"),
					"subjects": []any{m("kind", "Group", "name", "system:masters"), m("kind", "Group", "name", "system:authenticated"), m("kind", "ServiceAccount", "name", "operator", "namespace", "openshift-cnv")}},
			}},
			{Group: rbac, Version: "v1", Resource: "roles", Items: []snapshot.Object{
				{"apiVersion": rbac + "/v1", "kind": "Role", "metadata": m("name", "payroll-ops", "namespace", "acme-payroll"),
					"rules": []any{m("apiGroups", []any{"kubevirt.io"}, "resources", []any{"virtualmachines"}, "verbs", []any{"delete"})}},
			}},
			{Group: rbac, Version: "v1", Resource: "rolebindings", Items: []snapshot.Object{
				{"apiVersion": rbac + "/v1", "kind": "RoleBinding", "metadata": m("name", "payroll-ops-rb", "namespace", "acme-payroll"),
					"roleRef":  m("apiGroup", rbac, "kind", "Role", "name", "payroll-ops"),
					"subjects": []any{m("kind", "User", "name", "bob.jones@acme.com"), m("kind", "ServiceAccount", "name", "payroll-sa", "namespace", "acme-payroll")}},
				{"apiVersion": rbac + "/v1", "kind": "RoleBinding", "metadata": m("name", "edit-rb", "namespace", "acme-payroll"),
					"roleRef":  m("apiGroup", rbac, "kind", "ClusterRole", "name", "kubevirt.io:edit"),
					"subjects": []any{m("kind", "Group", "name", "acme-vm-admins"), m("kind", "ServiceAccount", "name", "default", "namespace", "acme-elsewhere")}},
			}},
		},
	}
}

func TestCustomerNamesInRBACObjectsAreReplacedAndPlatformNamesStay(t *testing.T) {
	out, err := fixtures.Sanitise(rbacBundle(), fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	all := strings.ToLower(names + content)
	for _, s := range []string{"acme", "alice", "smith", "bob.jones", "payroll", "jones", "robot", "elsewhere", "secret-vm"} {
		if strings.Contains(all, s) {
			t.Errorf("%q survived", s)
		}
	}
	for _, keep := range []string{"system:masters", "system:authenticated", "kubevirt.io:edit", `"cluster-admin"`, `"name": "edit"`, "openshift-cnv",
		"rbac.authorization.k8s.io/aggregate-to-edit", `"name": "operator"`, `"name": "default"`} {
		if !strings.Contains(content, keep) {
			t.Errorf("%q was replaced: it is a platform name and the report reads it", keep)
		}
	}
}

func TestARoleNameStaysTheSameInTheRoleAndInTheBindingThatNamesIt(t *testing.T) {
	out, err := fixtures.Sanitise(rbacBundle(), fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	var clusterRole, roleRef, role, roleRefRole, subjectsA, subjectsB string
	for _, l := range out.Lists {
		for _, o := range l.Items {
			switch o.Str("kind") {
			case "ClusterRole":
				if clusterRole == "" && o.Str("metadata", "name") != "kubevirt.io:edit" && o.Str("metadata", "name") != "edit" && o.Str("metadata", "name") != "cluster-admin" {
					clusterRole = o.Str("metadata", "name")
				}
			case "ClusterRoleBinding":
				if o.Str("roleRef", "name") != "cluster-admin" {
					roleRef = o.Str("roleRef", "name")
					subjectsA = o.List("subjects")[1].Str("name")
				}
			case "Role":
				role = o.Str("metadata", "name")
			case "RoleBinding":
				if o.Str("roleRef", "kind") == "Role" {
					roleRefRole = o.Str("roleRef", "name")
				} else {
					subjectsB = o.List("subjects")[0].Str("name")
				}
			}
		}
	}
	if clusterRole == "" || clusterRole != roleRef || strings.Contains(clusterRole, "acme") {
		t.Errorf("the ClusterRole is %q and the binding names %q", clusterRole, roleRef)
	}
	if role == "" || role != roleRefRole {
		t.Errorf("the Role is %q and the binding names %q", role, roleRefRole)
	}
	if subjectsA == "" || subjectsA != subjectsB || strings.Contains(subjectsA, "acme") {
		t.Errorf("the group is %q in one binding and %q in another", subjectsA, subjectsB)
	}
}

func TestAServiceAccountsNamespaceIsTheSameFakeAsTheNamespaceOfTheVMs(t *testing.T) {
	out, err := fixtures.Sanitise(rbacBundle(), fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	var vmNS, saNS string
	for _, l := range out.Lists {
		for _, o := range l.Items {
			switch o.Str("kind") {
			case "VirtualMachine":
				vmNS = o.Str("metadata", "namespace")
			case "RoleBinding":
				if o.Str("roleRef", "kind") == "Role" {
					saNS = o.List("subjects")[1].Str("namespace")
				}
			}
		}
	}
	if vmNS == "" || vmNS != saNS {
		t.Errorf("the VMs are in %q and the service account in %q", vmNS, saNS)
	}
}

func TestTheRoleANonexistentBindingNamesAndAPlainUserNameAreHiddenToo(t *testing.T) {
	rbac := "rbac.authorization.k8s.io"
	b := &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example-cluster", CapturedAt: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{{Group: rbac, Version: "v1", Resource: "clusterrolebindings", Items: []snapshot.Object{{
			"apiVersion": rbac + "/v1", "kind": "ClusterRoleBinding", "metadata": map[string]any{"name": "system:something"},
			"roleRef":  map[string]any{"apiGroup": rbac, "kind": "ClusterRole", "name": "zebra-operators"},
			"subjects": []any{map[string]any{"kind": "User", "name": "jdoe-admin"}},
		}}}},
	}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	_, content := written(t, out)
	for _, s := range []string{"zebra", "jdoe"} {
		if strings.Contains(strings.ToLower(content), s) {
			t.Errorf("%q survived", s)
		}
	}
}
