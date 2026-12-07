package fixtures_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// platformWords are words a customer can use as a whole name (a namespace, a VM, a claim, a label value) and that also
// make up the names of the platform's namespaces and the objects in them.
var platformWords = []string{"storage", "monitoring", "config", "kube", "local", "machine", "version", "migrator", "observe", "system",
	"operator", "openshift", "cluster", "ingress", "console", "network", "apiserver", "marketplace", "virt", "ibm"}

func hostileKeptNamesBundle(t *testing.T) (*fixtures.Bundle, []string) {
	t.Helper()
	raw, err := os.ReadFile("testdata/live-platform-namespaces.txt")
	if err != nil {
		t.Fatal(err)
	}
	var platform []string
	for _, ns := range strings.Fields(string(raw)) {
		if ns != "kasten-io" { // a product's namespace keeps its name but the names of the objects in it are hidden
			platform = append(platform, ns)
		}
	}
	rbac := "rbac.authorization.k8s.io"
	var spaces, pods, roles, bindings, events, vms, claims []snapshot.Object
	for _, w := range platformWords {
		spaces = append(spaces, snapshot.Object{"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": w, "labels": map[string]any{"app": w, "team": w}}})
		vms = append(vms, snapshot.Object{"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachine", "metadata": map[string]any{"name": w, "namespace": w, "labels": map[string]any{"app": w}}})
		claims = append(claims, snapshot.Object{"apiVersion": "v1", "kind": "PersistentVolumeClaim", "metadata": map[string]any{"name": w, "namespace": w}})
	}
	for _, ns := range platform {
		spaces = append(spaces, snapshot.Object{"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": ns}})
		pods = append(pods, snapshot.Object{"apiVersion": "v1", "kind": "Pod", "metadata": map[string]any{"name": ns + "-0", "namespace": ns}})
		roles = append(roles, snapshot.Object{"apiVersion": rbac + "/v1", "kind": "Role", "metadata": map[string]any{"name": ns + "-reader", "namespace": ns}})
		bindings = append(bindings, snapshot.Object{"apiVersion": rbac + "/v1", "kind": "RoleBinding",
			"metadata": map[string]any{"name": ns + "-reader", "namespace": ns},
			"roleRef":  map[string]any{"apiGroup": rbac, "kind": "Role", "name": ns + "-reader"},
			"subjects": []any{map[string]any{"kind": "ServiceAccount", "name": ns, "namespace": ns}}})
		events = append(events, snapshot.Object{"apiVersion": "v1", "kind": "Event", "metadata": map[string]any{"name": ns + ".1", "namespace": ns},
			"involvedObject": map[string]any{"kind": "Pod", "name": ns + "-0", "namespace": ns},
			"message":        "pod " + ns + "/" + ns + "-0 in namespace " + ns + " restarted"})
	}
	b := &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example-cluster", CapturedAt: time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{
			{Version: "v1", Resource: "namespaces", Items: spaces},
			{Version: "v1", Resource: "pods", Items: pods},
			{Version: "v1", Resource: "events", Items: events},
			{Version: "v1", Resource: "persistentvolumeclaims", Items: claims},
			{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines", Items: vms},
			{Group: rbac, Version: "v1", Resource: "roles", Items: roles},
			{Group: rbac, Version: "v1", Resource: "rolebindings", Items: bindings},
		},
	}
	var rows [][]string
	for _, ns := range platform {
		rows = append(rows, []string{"namespace", ns, "pod", ns + "-0", "1"})
	}
	b.Prometheus = map[string]json.RawMessage{"m1-cpu-used": fakeprom.Vector(rows...)}
	return b, platform
}

func TestACustomerWordInsideAKeptPlatformNameDoesNotChangeIt(t *testing.T) {
	b, platform := hostileKeptNamesBundle(t)
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	_, content := written(t, out)
	platformSet := map[string]bool{}
	for _, ns := range platform {
		platformSet[ns] = true
	}
	have := map[string]bool{}
	for _, l := range out.Lists {
		for _, o := range l.Items {
			have[o.Str("metadata", "namespace")+"|"+o.Str("metadata", "name")] = true
		}
	}
	for _, w := range platformWords {
		for _, customer := range []string{"|" + w, w + "|" + w} {
			if have[customer] && !platformSet[w] {
				t.Errorf("the customer's %q was not replaced", customer)
			}
		}
	}
	for _, ns := range platform {
		for _, want := range []string{"|" + ns, ns + "|" + ns + "-0", ns + "|" + ns + "-reader", ns + "|" + ns + ".1"} {
			if !have[want] && (!strings.HasPrefix(want, "|") || ns != "default") {
				t.Errorf("%q is not in the bundle unchanged", want)
			}
		}
		if !strings.Contains(content, `"`+ns+`-0"`) {
			t.Errorf("the metrics label %q is not unchanged", ns+"-0")
		}
		if !strings.Contains(content, "pod "+ns+"/"+ns+"-0 in namespace "+ns+" restarted") {
			t.Errorf("the event message of %q changed", ns)
		}
	}
}

// A storage class, an operator or a definition the platform made keeps its whole name when a customer's VM, claim or
// namespace is called by one word of it; a name that only starts like one of them (ibmc-, rook-) is still the customer's.
func TestCustomerWordsInsideKeptStorageClassOperatorAndPoolNamesDoNotChangeThem(t *testing.T) {
	kept := []string{"ibmc-block-gold", "ocs-storagecluster-ceph-rbd", "local-storage", "kubevirt-hyperconverged-operator.v4.19.0", "default.rgw.control"}
	customerWords := []string{"block", "gold", "ceph", "rbd", "ocs", "local", "machine", "config", "apiserver", "operator", "hyperconverged", "control", "kube"}
	var spaces, vms, claims, classes, versions []snapshot.Object
	for _, w := range customerWords {
		spaces = append(spaces, snapshot.Object{"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": w}})
		vms = append(vms, snapshot.Object{"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachine", "metadata": map[string]any{"name": w, "namespace": w}})
		claims = append(claims, snapshot.Object{"apiVersion": "v1", "kind": "PersistentVolumeClaim", "metadata": map[string]any{"name": w, "namespace": w},
			"spec": map[string]any{"storageClassName": "ibmc-block-gold"}})
	}
	for _, c := range []string{"ibmc-block-gold", "ocs-storagecluster-ceph-rbd", "local-storage"} {
		classes = append(classes, snapshot.Object{"apiVersion": "storage.k8s.io/v1", "kind": "StorageClass", "metadata": map[string]any{"name": c}, "provisioner": "x.csi.ibm.io"})
	}
	versions = append(versions, snapshot.Object{"apiVersion": "operators.coreos.com/v1alpha1", "kind": "ClusterServiceVersion",
		"metadata": map[string]any{"name": "kubevirt-hyperconverged-operator.v4.19.0", "namespace": "openshift-cnv"}})
	events := []snapshot.Object{{"apiVersion": "v1", "kind": "Event", "metadata": map[string]any{"name": "e.1", "namespace": "openshift-cnv"},
		"message": "ibmc-block-gold is used by ocs-storagecluster-ceph-rbd"}}
	b := &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example-cluster", CapturedAt: time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{
			{Version: "v1", Resource: "namespaces", Items: spaces},
			{Version: "v1", Resource: "persistentvolumeclaims", Items: claims},
			{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines", Items: vms},
			{Group: "storage.k8s.io", Version: "v1", Resource: "storageclasses", Items: classes},
			{Group: "operators.coreos.com", Version: "v1alpha1", Resource: "clusterserviceversions", Items: versions},
			{Version: "v1", Resource: "events", Items: events},
		},
		Prometheus: map[string]json.RawMessage{"m15-ceph-metadata": fakeprom.Vector([]string{"pool_id", "1", "name", "default.rgw.control", "1"})},
	}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	_, content := written(t, out)
	for _, k := range kept {
		if !strings.Contains(content, `"`+k+`"`) {
			t.Errorf("%q changed", k)
		}
	}
	if !strings.Contains(content, "ibmc-block-gold is used by ocs-storagecluster-ceph-rbd") {
		t.Error("the names inside a message changed")
	}
	for _, l := range out.Lists {
		if l.Resource != "namespaces" && l.Resource != "virtualmachines" && l.Resource != "persistentvolumeclaims" {
			continue
		}
		for _, o := range l.Items {
			for _, w := range customerWords {
				if o.Str("metadata", "name") == w || o.Str("metadata", "namespace") == w {
					t.Errorf("the customer's %s %q was not replaced", l.Resource, w)
				}
			}
		}
	}
}

// A name that only starts like a platform storage class is the customer's, and is hidden even beside a kept one.
func TestAnIbmcPrefixDoesNotKeepACustomersNamespace(t *testing.T) {
	b := namespaceBundle([]string{"ibmc-payroll-prod"})
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	if strings.Contains(strings.ToLower(names+content), "payroll") {
		t.Error("the customer's name survived")
	}
}

func objectsOf(kind, apiVersion string, names ...[2]string) []snapshot.Object {
	var out []snapshot.Object
	for _, n := range names {
		meta := map[string]any{"name": n[1]}
		if n[0] != "" {
			meta["namespace"] = n[0]
		}
		out = append(out, snapshot.Object{"apiVersion": apiVersion, "kind": kind, "metadata": meta})
	}
	return out
}

// A customer's own definition, operator version and cluster operator carry the customer's words, and nothing makes
// them the platform's: none survives, though a platform operator's version beside them is kept.
func TestACustomersCRDCSVAndClusterOperatorAreHiddenBesideThePlatformsOwn(t *testing.T) {
	b := &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example-cluster", CapturedAt: time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{
			{Version: "v1", Resource: "namespaces", Items: objectsOf("Namespace", "v1", [2]string{"", "payrollapp"})},
			{Group: "apiextensions.k8s.io", Version: "v1", Resource: "customresourcedefinitions", Items: objectsOf("CustomResourceDefinition", "apiextensions.k8s.io/v1",
				[2]string{"", "widgets.payrollapp.example.com"}, [2]string{"", "payrollwidgets.payrollapp.io"})},
			{Group: "operators.coreos.com", Version: "v1alpha1", Resource: "clusterserviceversions", Items: objectsOf("ClusterServiceVersion", "operators.coreos.com/v1alpha1",
				[2]string{"payrollapp", "payrollapp-operator.v1.0.0"}, [2]string{"openshift-cnv", "kubevirt-hyperconverged-operator.v4.19.0"})},
			{Group: "config.openshift.io", Version: "v1", Resource: "clusteroperators", Items: objectsOf("ClusterOperator", "config.openshift.io/v1", [2]string{"", "payrollapp"})},
		},
	}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	if strings.Contains(strings.ToLower(names+content), "payroll") {
		t.Errorf("a customer word survived:\n%s", firstLine(content, "payroll"))
	}
	if !strings.Contains(content, `"kubevirt-hyperconverged-operator.v4.19.0"`) {
		t.Error("the platform's operator version changed")
	}
}

func firstLine(s, sub string) string {
	for _, l := range strings.Split(strings.ToLower(s), "\n") {
		if strings.Contains(l, sub) {
			return l
		}
	}
	return ""
}

// OLM copies an operator's version into every namespace that can use it. The copy in a customer's namespace names the
// platform's operator, so it does not make the name the customer's, and the operators table still finds the version
// by its prefix.
func TestACopiedOperatorVersionInACustomerNamespaceStillMatchesItsOperator(t *testing.T) {
	const csv = "kubevirt-hyperconverged-operator.v4.19.0"
	hco := snapshot.Object{"apiVersion": "hco.kubevirt.io/v1beta1", "kind": "HyperConverged", "metadata": map[string]any{"name": "kubevirt-hyperconverged", "namespace": "openshift-cnv"},
		"status": map[string]any{"conditions": []any{map[string]any{"type": "Available", "status": "True"}}}}
	b := &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example-cluster", CapturedAt: time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{
			{Version: "v1", Resource: "namespaces", Items: objectsOf("Namespace", "v1", [2]string{"", "payrollapp"})},
			{Group: "hco.kubevirt.io", Version: "v1beta1", Resource: "hyperconvergeds", Items: []snapshot.Object{hco}},
			{Group: "operators.coreos.com", Version: "v1alpha1", Resource: "clusterserviceversions", Items: objectsOf("ClusterServiceVersion", "operators.coreos.com/v1alpha1",
				[2]string{"payrollapp", csv}, [2]string{"openshift-cnv", csv})},
		},
	}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range out.Lists {
		if l.Resource != "clusterserviceversions" {
			continue
		}
		for _, o := range l.Items {
			if o.Str("metadata", "name") != csv {
				t.Errorf("the version %q became %q in %q", csv, o.Str("metadata", "name"), o.Str("metadata", "namespace"))
			}
		}
	}
	tbl, ok := tables.Get("operators")
	if !ok {
		t.Fatal("no operators table")
	}
	for _, r := range tbl.Rows(out.Snapshot()) {
		if r.Cells["kind"] == "HyperConverged" && r.Cells["csv"] != csv {
			t.Errorf("the operators table found csv %v", r.Cells["csv"])
		}
	}
}

// A name equal to a platform namespace's or a platform storage class's stays whatever object carries it, because the
// name is public; it is not a customer's secret and it must stay readable.
func TestAnObjectCalledByAPlatformNamespaceOrStorageClassKeepsThatName(t *testing.T) {
	b := &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example-cluster", CapturedAt: time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{
			{Version: "v1", Resource: "namespaces", Items: objectsOf("Namespace", "v1", [2]string{"", "team-a"})},
			{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines", Items: objectsOf("VirtualMachine", "kubevirt.io/v1", [2]string{"team-a", "openshift-monitoring"}, [2]string{"team-a", "kube-system"})},
			{Version: "v1", Resource: "persistentvolumeclaims", Items: objectsOf("PersistentVolumeClaim", "v1", [2]string{"team-a", "ibmc-block-gold"})},
		},
	}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	_, content := written(t, out)
	for _, n := range []string{"openshift-monitoring", "kube-system", "ibmc-block-gold"} {
		if !strings.Contains(content, `"`+n+`"`) {
			t.Errorf("%q changed", n)
		}
	}
}
