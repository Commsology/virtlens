package fixtures_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// readWords are words of names that VirtLens's own reads depend on (the roles KubeVirt installs, its pods and its
// migrations, the names of its metrics), made customer namespaces.
var readWords = []string{"admin", "edit", "view", "migrate", "handler", "virt", "launcher", "evacuation", "workload", "update", "phase", "count",
	"vmi", "cdi", "kubevirt", "controller", "install", "strategy"}

func platformReadsBundle() *fixtures.Bundle {
	m := func(kv ...any) map[string]any {
		out := map[string]any{}
		for i := 0; i < len(kv); i += 2 {
			out[kv[i].(string)] = kv[i+1]
		}
		return out
	}
	rbac := "rbac.authorization.k8s.io"
	var spaces []snapshot.Object
	for _, w := range readWords {
		spaces = append(spaces, snapshot.Object{"apiVersion": "v1", "kind": "Namespace", "metadata": m("name", w)})
	}
	spaces = append(spaces, snapshot.Object{"apiVersion": "v1", "kind": "Namespace", "metadata": m("name", "payroll")})
	role := func(kind, name string) snapshot.Object {
		return snapshot.Object{"apiVersion": rbac + "/v1", "kind": kind, "metadata": m("name", name), "rules": []any{m("apiGroups", []any{"kubevirt.io"}, "resources", []any{"virtualmachines"}, "verbs", []any{"get"})}}
	}
	var roles, bindings []snapshot.Object
	for _, n := range []string{"kubevirt.io:admin", "kubevirt.io:edit", "kubevirt.io:view", "kubevirt.io:migrate", "admin", "edit", "view", "kubevirt.io:team-payroll"} {
		roles = append(roles, role("ClusterRole", n))
		bindings = append(bindings, snapshot.Object{"apiVersion": rbac + "/v1", "kind": "RoleBinding", "metadata": m("name", "bind-"+n, "namespace", "payroll"),
			"roleRef":  m("apiGroup", rbac, "kind", "ClusterRole", "name", n),
			"subjects": []any{m("kind", "Group", "name", "system:authenticated")}})
	}
	vm := snapshot.Object{"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachine",
		"metadata": m("name", "zorbax-db-01", "namespace", "payroll",
			"labels", m("zorbax-db-01-owner", "x", "vm.kubevirt.io/zorbax-db-01", "y", "app", "zorbax-db-01", "kubevirt.io/zorbax-db-01", "y",
				"kubevirt.io/zorbax-db-01-owner", "y", "kubernetes.io/zorbax-db-01", "y", "app.kubernetes.io/zorbax-db-01", "y"),
			"annotations", m("zorbax-db-01-backup", "z", "kubevirt.io/zorbax-db-01-backup", "z"))}
	pods := []snapshot.Object{
		{"apiVersion": "v1", "kind": "Pod", "metadata": m("name", "virt-handler-abcde", "namespace", "openshift-cnv", "labels", m("kubevirt.io", "virt-handler"))},
		{"apiVersion": "v1", "kind": "Pod", "metadata": m("name", "virt-launcher-zorbax-db-01-x7k2p", "namespace", "payroll", "labels", m("kubevirt.io", "virt-launcher", "vm.kubevirt.io/name", "zorbax-db-01"))},
	}
	pods = append(pods, snapshot.Object{"apiVersion": "v1", "kind": "Pod", "metadata": m("name", "install-job-x1", "namespace", "openshift-cnv", "labels", m("kubevirt.io", "install-strategy-job"))})
	var migrations []snapshot.Object
	for _, n := range []string{"kubevirt-evacuation-x5r2k", "kubevirt-workload-update-q1w2e", "kubevirt-migrate-vm-m3n4o"} {
		migrations = append(migrations, snapshot.Object{"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachineInstanceMigration", "metadata": m("name", n, "namespace", "payroll"),
			"spec": m("vmiName", "zorbax-db-01")})
	}
	b := &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example-cluster", CapturedAt: time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{
			{Version: "v1", Resource: "namespaces", Items: spaces},
			{Version: "v1", Resource: "pods", Items: pods},
			{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines", Items: []snapshot.Object{vm}},
			{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachineinstancemigrations", Items: migrations},
			{Group: rbac, Version: "v1", Resource: "clusterroles", Items: roles},
			{Group: rbac, Version: "v1", Resource: "rolebindings", Items: bindings},
		},
	}
	b.Prometheus = map[string]json.RawMessage{
		"m1-cpu-used": fakeprom.Vector([]string{"__name__", "kubevirt_vmi_phase_count", "namespace", "payroll", "name", "zorbax-db-01", "phase", "running", "1"}),
	}
	return b
}

func sanitisedPlatformReads(t *testing.T) (*fixtures.Bundle, string) {
	t.Helper()
	out, err := fixtures.Sanitise(platformReadsBundle(), fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	_, content := written(t, out)
	return out, strings.ReplaceAll(content, `": "`, `":"`)
}

// The customer's name inside the key of its own label or annotation, or inside a vm.kubevirt.io key a customer made
// up, is hidden.
func TestACustomerNameInsideALabelOrAnnotationKeyIsHidden(t *testing.T) {
	_, content := sanitisedPlatformReads(t)
	if strings.Contains(content, "zorbax") {
		i := strings.Index(content, "zorbax")
		t.Errorf("the customer's name survived: %s", content[max(0, i-60):min(len(content), i+60)])
	}
}

func TestACustomerRoleUnderAPlatformDomainIsHidden(t *testing.T) {
	_, content := sanitisedPlatformReads(t)
	if strings.Contains(content, "team-payroll") {
		t.Errorf("the customer's role name survived")
	}
}

func TestAMetricNameIsNotChangedByACustomerNamespaceCalledLikeAWordOfIt(t *testing.T) {
	_, content := sanitisedPlatformReads(t)
	if !strings.Contains(content, `"__name__":"kubevirt_vmi_phase_count"`) {
		t.Errorf("the metric name changed: %s", content)
	}
}

func TestTheRolesAndNamesKubeVirtReadsAreNotChangedByCustomerNamespacesCalledLikeWordsOfThem(t *testing.T) {
	out, content := sanitisedPlatformReads(t)
	for _, want := range []string{
		`"name":"kubevirt.io:admin"`, `"name":"kubevirt.io:edit"`, `"name":"kubevirt.io:view"`, `"name":"kubevirt.io:migrate"`,
		`"kubevirt.io":"virt-handler"`, `"kubevirt.io":"virt-launcher"`, `"kubevirt.io":"install-strategy-job"`,
		`"name":"virt-handler-abcde"`, `"name":"virt-launcher-vm-001-x7k2p"`,
		`"name":"kubevirt-evacuation-x5r2k"`, `"name":"kubevirt-workload-update-q1w2e"`, `"name":"kubevirt-migrate-vm-m3n4o"`,
	} {
		if !strings.Contains(content, want) {
			t.Errorf("%s was changed", want)
		}
	}
	var refs []string
	for _, l := range out.Lists {
		if l.Resource != "rolebindings" {
			continue
		}
		for _, o := range l.Items {
			refs = append(refs, o.Str("roleRef", "name"))
		}
	}
	got := strings.Join(refs, " ")
	for _, want := range []string{"kubevirt.io:admin", "kubevirt.io:edit", "kubevirt.io:view", "kubevirt.io:migrate"} {
		if !strings.Contains(got, want) {
			t.Errorf("a role reference to %s was changed: %s", want, got)
		}
	}
}
