package fixtures_test

import (
	"bytes"
	"encoding/json"
	"net/netip"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Real-looking strings seeded into every kind of field. None may survive.
var seeded = []string{
	"acme-prod-cluster", "acmecorp", "acme-wkr-7", "api.acme-prod-cluster.acmecorp.com",
	"10.240.64.7", "172.30.45.9", "2a02:6b8:b081:1::5", "52:54:00:ab:cd:ef",
	"jsmith", "jane.smith@acmecorp.com", "svc-backup",
	"payroll-prod", "finance-eu", "payroll-db-01", "hr-web-02",
	"worker-acme-3.acmecorp.com", "10.240.0.12",
	"8f6c1d52-3b0a-4c3e-9d7e-5a1b2c3d4e5f", "0a1b2c3d-1111-2222-3333-444455556666",
	"s3cr3t-T0ken-value", "hunter2hunter2", "Unattend-Admin-P4ss", "internal-config-value-xyz",
	"images.acmecorp.com", "db.payroll.acmecorp.com", "payroll-db-credentials", "payroll-sa",
	"payroll-db-01-rootdisk",
}

func seededBundle() *fixtures.Bundle {
	const uid = "8f6c1d52-3b0a-4c3e-9d7e-5a1b2c3d4e5f"
	vm := func(ns, name string) snapshot.Object {
		return snapshot.Object{
			"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachine",
			"metadata": map[string]any{
				"name": name, "namespace": ns, "uid": uid, "generateName": "payroll-db-",
				"labels": map[string]any{
					"app": "db", "owner-host": "db.payroll.acmecorp.com", "note": "Payroll database for Acme",
					"acmecorp.com/team": "ops", "kubevirt.io/domain": name,
				},
				"annotations": map[string]any{
					"kubectl.kubernetes.io/last-applied-configuration": "{\"x\":\"jsmith\"}",
					"endpoint": "10.240.64.7:8443", "openshift.io/requester": "jsmith", "vm.kubevirt.io/os": "rhel9",
					"k8s.v1.cni.cncf.io/network-status": `[{"ips":["172.30.45.9"],"mac":"52:54:00:ab:cd:ef"}]`,
				},
				"managedFields":   []any{map[string]any{"manager": "jsmith"}},
				"ownerReferences": []any{map[string]any{"kind": "Thing", "name": "payroll-db-credentials", "uid": "0a1b2c3d-1111-2222-3333-444455556666"}},
			},
			"spec": map[string]any{
				"runStrategy": "Always",
				"template": map[string]any{"spec": map[string]any{
					"domain":   map[string]any{"cpu": map[string]any{"sockets": float64(1), "cores": float64(2)}},
					"networks": []any{map[string]any{"name": "default", "pod": map[string]any{}}},
					"volumes": []any{
						map[string]any{"name": "rootdisk", "persistentVolumeClaim": map[string]any{"claimName": "payroll-db-01-rootdisk"}},
						map[string]any{"name": "ci", "cloudInitNoCloud": map[string]any{
							"userData": "#cloud-config\nchpasswd: {list: 'root:hunter2hunter2'}", "userDataBase64": "aHVudGVyMmh1bnRlcjI=",
							"networkData": "addresses: 10.240.64.7/24", "secretRef": map[string]any{"name": "payroll-db-credentials"}}},
						map[string]any{"name": "unattend", "sysprep": map[string]any{"configMap": map[string]any{"name": "payroll-db-credentials"}, "inline": "Unattend-Admin-P4ss"}},
						map[string]any{"name": "sec", "secret": map[string]any{"secretName": "payroll-db-credentials"}},
						map[string]any{"name": "sa", "serviceAccount": map[string]any{"serviceAccountName": "payroll-sa"}},
					},
					"accessCredentials": []any{map[string]any{"sshPublicKey": map[string]any{"source": map[string]any{"secret": map[string]any{"secretName": "payroll-db-credentials"}}}}},
				}},
			},
			"status": map[string]any{"printableStatus": "Running"},
		}
	}
	vmi := vm("payroll-prod", "payroll-db-01")
	vmi["kind"] = "VirtualMachineInstance"
	delete(vmi, "spec")
	vmi["status"] = map[string]any{
		"nodeName":       "acme-wkr-7",
		"interfaces":     []any{map[string]any{"name": "default", "ipAddress": "10.240.64.7", "ipAddresses": []any{"10.240.64.7", "2a02:6b8:b081:1::5"}, "mac": "52:54:00:ab:cd:ef"}},
		"guestOSInfo":    map[string]any{"prettyName": "Red Hat Enterprise Linux 9.6"},
		"migrationState": map[string]any{"sourceNode": "worker-acme-3.acmecorp.com", "targetNode": "10.240.0.12"},
	}
	return &fixtures.Bundle{
		Meta: fixtures.Meta{
			BundleVersion: fixtures.BundleVersion, ClusterName: "acme-prod-cluster", ClusterVersion: "v1.34.2",
			CapturedAt: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC), VirtLensVersion: "dev", FullRead: false,
			Namespaces: []string{"payroll-prod", "finance-eu"},
			Refusals: []snapshot.Refusal{{Resource: "virtualmachines.kubevirt.io", Namespace: "finance-eu", Verb: "list",
				Role: "Ask for a role in namespace finance-eu that allows only: list virtualmachines. oc create role x -n finance-eu"}},
		},
		Lists: []fixtures.List{
			{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines", Items: []snapshot.Object{vm("payroll-prod", "payroll-db-01"), vm("finance-eu", "hr-web-02")}},
			{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachineinstances", Items: []snapshot.Object{vmi}},
			{Group: "", Version: "v1", Resource: "nodes", Items: []snapshot.Object{
				{"metadata": map[string]any{"name": "acme-wkr-7", "uid": "0a1b2c3d-1111-2222-3333-444455556666",
					"labels": map[string]any{"kubernetes.io/hostname": "acme-wkr-7"}},
					"status": map[string]any{"addresses": []any{map[string]any{"type": "InternalIP", "address": "10.240.0.12"}, map[string]any{"type": "Hostname", "address": "worker-acme-3.acmecorp.com"}}}},
			}},
			{Group: "", Version: "v1", Resource: "secrets", Items: []snapshot.Object{
				{"metadata": map[string]any{"name": "payroll-db-credentials", "namespace": "payroll-prod"}, "data": map[string]any{"password": "s3cr3t-T0ken-value"}},
			}},
			{Group: "", Version: "v1", Resource: "configmaps", Items: []snapshot.Object{
				{"metadata": map[string]any{"name": "payroll-sa", "namespace": "payroll-prod"}, "data": map[string]any{"cfg": "internal-config-value-xyz"}, "binaryData": map[string]any{"b": "c2VjcmV0"}},
			}},
			{Group: "cdi.kubevirt.io", Version: "v1beta1", Resource: "datavolumes", Items: []snapshot.Object{
				{"metadata": map[string]any{"name": "payroll-db-01-rootdisk", "namespace": "payroll-prod"},
					"spec": map[string]any{"source": map[string]any{"http": map[string]any{"url": "https://images.acmecorp.com/rhel9.qcow2"}}}},
			}},
			{Group: "", Version: "v1", Resource: "events", Items: []snapshot.Object{
				{"metadata": map[string]any{"name": "ev1", "namespace": "payroll-prod"},
					"involvedObject":    map[string]any{"name": "payroll-db-01", "namespace": "payroll-prod"},
					"message":           "Started payroll-db-01 on acme-wkr-7 (10.240.64.7) by jsmith; contact jane.smith@acmecorp.com",
					"reportingInstance": "svc-backup"},
			}},
			{Group: "", Version: "v1", Resource: "namespaces", Items: []snapshot.Object{
				{"metadata": map[string]any{"name": "payroll-prod", "annotations": map[string]any{"openshift.io/requester": "svc-backup"}}},
				{"metadata": map[string]any{"name": "openshift-cnv"}},
			}},
		},
		Subresources: map[string]json.RawMessage{
			"payroll-prod/payroll-db-01/userlist": json.RawMessage(`{"items":[{"userName":"jsmith","domain":"acmecorp"}]}`),
		},
		Prometheus: map[string]json.RawMessage{
			"cpu-usage": json.RawMessage(`{"status":"success","data":{"result":[{"metric":{"instance":"10.240.0.12:9100","namespace":"payroll-prod","node":"acme-wkr-7","name":"payroll-db-01"},"value":[1,"0.5"]}]}}`),
		},
	}
}

func identity() fixtures.Identity {
	return fixtures.Identity{
		ClusterName: "acme-prod-cluster", APIHost: "api.acme-prod-cluster.acmecorp.com:6443",
		Users: []string{"jsmith", "svc-backup"}, Extra: []string{"acmecorp"},
	}
}

func written(t *testing.T, b *fixtures.Bundle) (names, content string) {
	t.Helper()
	var buf bytes.Buffer
	if err := fixtures.Write(&buf, b); err != nil {
		t.Fatal(err)
	}
	var n, c strings.Builder
	for name, body := range entries(t, buf.Bytes()) {
		n.WriteString(name + "\n")
		c.WriteString(body + "\n")
	}
	return n.String(), c.String()
}

func TestNoSeededRealStringSurvivesAnywhereInTheBundle(t *testing.T) {
	out, err := fixtures.Sanitise(seededBundle(), identity())
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	all := strings.ToLower(names + content)
	for _, s := range seeded {
		if strings.Contains(all, strings.ToLower(s)) {
			i := strings.Index(all, strings.ToLower(s))
			t.Errorf("%q survived: ...%s...", s, all[max(0, i-60):min(len(all), i+80)])
		}
	}
	for _, s := range []string{"hunter2", "aHVudGVy", "Admin-P4ss", "c2VjcmV0", "last-applied", "managedFields"} {
		if strings.Contains(all, strings.ToLower(s)) {
			t.Errorf("%q survived", s)
		}
	}
}

func TestSecretsConfigMapDataCloudInitSysprepAndKeysAreNeverKept(t *testing.T) {
	out, err := fixtures.Sanitise(seededBundle(), identity())
	if err != nil {
		t.Fatal(err)
	}
	s := out.Snapshot()
	if got := s.Of("secrets"); len(got) != 0 || s.Objects["secrets"] != nil {
		t.Fatalf("secrets kept: %v", got)
	}
	for _, l := range out.Lists {
		if l.Resource == "secrets" {
			t.Fatal("a secrets list is in the bundle")
		}
	}
	cm := s.Of("configmaps")
	if len(cm) != 1 || cm[0].Has("data") || cm[0].Has("binaryData") {
		t.Fatalf("configmap data kept: %v", cm)
	}
	vm := s.VMs()[0]
	raw, _ := json.Marshal(vm)
	for _, key := range []string{"userData", "userDataBase64", "networkData", "accessCredentials", "inline", "generateName"} {
		if strings.Contains(string(raw), `"`+key+`"`) {
			t.Errorf("%s kept in %s", key, raw)
		}
	}
	var sawSysprep bool
	for _, v := range vm.Map("spec", "template", "spec").List("volumes") {
		if v.Has("sysprep") {
			sawSysprep = true
			if len(v.Map("sysprep")) != 0 {
				t.Errorf("sysprep content kept: %v", v)
			}
		}
	}
	if !sawSysprep {
		t.Error("the sysprep volume itself was dropped; only its content should go")
	}
}

func TestLabelAndAnnotationValuesThatCouldHoldAHostOrAddressAreRedacted(t *testing.T) {
	out, err := fixtures.Sanitise(seededBundle(), identity())
	if err != nil {
		t.Fatal(err)
	}
	md := out.Snapshot().VMs()[0].Map("metadata")
	labels, annotations := md.Map("labels"), md.Map("annotations")
	for _, k := range []string{"owner-host", "note"} {
		var found bool
		for lk, v := range labels {
			if strings.HasSuffix(lk, k) || lk == k {
				found = true
				if v != "redacted" {
					t.Errorf("label %s = %v", k, v)
				}
			}
		}
		if !found {
			t.Errorf("label %s removed instead of redacted", k)
		}
	}
	if v, _ := labels["app"].(string); v == "db" || v == "" || v == "redacted" {
		t.Errorf("a label's value is the customer's however harmless it looks, and is replaced by a fake: %v", labels["app"])
	}
	if annotations["endpoint"] != "redacted" || annotations["k8s.v1.cni.cncf.io/network-status"] != "redacted" {
		t.Errorf("%v", annotations)
	}
	if annotations["vm.kubevirt.io/os"] != "rhel9" {
		t.Errorf("a harmless annotation was changed: %v", annotations)
	}
}

func TestEachRealAddressBecomesOneStableFakeOneAndDistinctAddressesStayDistinct(t *testing.T) {
	out, err := fixtures.Sanitise(seededBundle(), identity())
	if err != nil {
		t.Fatal(err)
	}
	s := out.Snapshot()
	var ifaceIP string
	for _, i := range s.VMIs()[0].List("status", "interfaces") {
		ifaceIP = i.Str("ipAddress")
		ips, _ := i["ipAddresses"].([]any)
		if ips[0] != ifaceIP {
			t.Fatalf("one address became two: %q vs %v", ifaceIP, ips[0])
		}
		if ips[1] == ips[0] {
			t.Fatal("two addresses became one")
		}
		a, err := netip.ParseAddr(ifaceIP)
		if err != nil || !netip.MustParsePrefix("198.18.0.0/15").Contains(a) {
			t.Fatalf("fake address %q is not in the reserved test range", ifaceIP)
		}
		if _, err := netip.ParseAddr(ips[1].(string)); err != nil {
			t.Fatalf("fake IPv6 address %v does not parse", ips[1])
		}
	}
	// The address in the VM's annotation was redacted, but the same address in the event message is the same fake.
	var msg string
	for _, e := range s.Of("events") {
		msg = e.Str("message")
	}
	if !strings.Contains(msg, ifaceIP) {
		t.Fatalf("event message %q does not use the interface's fake address %s", msg, ifaceIP)
	}
	re := regexp.MustCompile(`(?i)\b[0-9a-f]{2}(:[0-9a-f]{2}){5}\b`)
	_, content := written(t, out)
	for _, mac := range re.FindAllString(content, -1) {
		if !strings.HasPrefix(strings.ToLower(mac), "02:") {
			t.Errorf("fake MAC %s is not locally administered", mac)
		}
	}
}

func TestUIDsAreReplacedConsistentlyAndStayUIDShaped(t *testing.T) {
	out, err := fixtures.Sanitise(seededBundle(), identity())
	if err != nil {
		t.Fatal(err)
	}
	s := out.Snapshot()
	uid := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	a := s.VMs()[0].Str("metadata", "uid")
	b := s.VMs()[1].Str("metadata", "uid")
	if !uid.MatchString(a) || a != b {
		t.Fatalf("the same real uid became %q and %q", a, b)
	}
	if owner := s.VMs()[0].List("metadata", "ownerReferences")[0].Str("uid"); owner == a || !uid.MatchString(owner) {
		t.Fatalf("a different uid became %q (the VM's is %q)", owner, a)
	}
}

func TestNamespacesVMsAndNodesGetStableFakesAndReferencesStillMatch(t *testing.T) {
	out, err := fixtures.Sanitise(seededBundle(), identity())
	if err != nil {
		t.Fatal(err)
	}
	s := out.Snapshot()
	vms, vmis := s.VMs(), s.VMIs()
	if len(vms) != 2 || len(vmis) != 1 {
		t.Fatalf("%d VMs %d VMIs", len(vms), len(vmis))
	}
	ns, name := vmis[0].Str("metadata", "namespace"), vmis[0].Str("metadata", "name")
	if s.VMI(ns, name) == nil {
		t.Fatal("instance and VM names no longer match")
	}
	var vm snapshot.Object
	for _, v := range vms {
		if v.Str("metadata", "namespace") == ns && v.Str("metadata", "name") == name {
			vm = v
		}
	}
	if vm == nil {
		t.Fatal("the instance's VM is gone")
	}
	claim := vm.Map("spec", "template", "spec").List("volumes")[0].Str("persistentVolumeClaim", "claimName")
	var dvName string
	for _, d := range s.Of("datavolumes.cdi.kubevirt.io") {
		dvName = d.Str("metadata", "name")
	}
	if claim == "" || claim != dvName {
		t.Fatalf("claim %q and data volume %q no longer match", claim, dvName)
	}
	node := vmis[0].Str("status", "nodeName")
	if got := s.Of("nodes")[0].Str("metadata", "name"); got != node || got == "" {
		t.Fatalf("node name %q and the instance's %q differ", got, node)
	}
	if got := s.Of("nodes")[0].Map("metadata", "labels").Str("kubernetes.io/hostname"); got != node {
		t.Fatalf("hostname label %q differs from node %q", got, node)
	}
	for _, l := range s.Of("namespaces") {
		if n := l.Str("metadata", "name"); n == "openshift-cnv" {
			return
		}
	}
	t.Fatal("a system namespace was renamed")
}

func TestKubeVirtsOwnNamesAndDomainsAreKept(t *testing.T) {
	out, err := fixtures.Sanitise(seededBundle(), identity())
	if err != nil {
		t.Fatal(err)
	}
	vm := out.Snapshot().VMs()[0]
	if vm.Str("apiVersion") != "kubevirt.io/v1" || vm.Str("kind") != "VirtualMachine" || vm.Str("status", "printableStatus") != "Running" {
		t.Fatalf("%v", vm)
	}
	if _, ok := vm.Map("metadata", "annotations")["vm.kubevirt.io/os"]; !ok {
		t.Fatal("a kubevirt.io annotation key was changed")
	}
	if got := out.Snapshot().VMIs()[0].Str("status", "guestOSInfo", "prettyName"); got != "Red Hat Enterprise Linux 9.6" {
		t.Fatalf("guest OS name changed: %q", got)
	}
}

func TestSanitisingIsDeterministicAndDoesNotChangeItsInput(t *testing.T) {
	in := seededBundle()
	a, err := fixtures.Sanitise(in, identity())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(in, seededBundle()) {
		t.Fatal("the input bundle was modified")
	}
	b, err := fixtures.Sanitise(seededBundle(), identity())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatal("two runs gave different fakes")
	}
}

func TestSanitisedListsAreInNamespaceAndNameOrderAndMetaCarriesTheVersion(t *testing.T) {
	out, err := fixtures.Sanitise(seededBundle(), identity())
	if err != nil {
		t.Fatal(err)
	}
	if out.Meta.SanitisationVersion != fixtures.SanitisationVersion || fixtures.SanitisationVersion < 1 {
		t.Fatalf("meta sanitisation version %d", out.Meta.SanitisationVersion)
	}
	if out.Meta.ClusterName == "" || strings.Contains(out.Meta.ClusterName, "acme") {
		t.Fatalf("cluster name %q", out.Meta.ClusterName)
	}
	if out.Meta.ClusterVersion != "v1.34.2" || !out.Meta.CapturedAt.Equal(seededBundle().Meta.CapturedAt) {
		t.Fatalf("%+v", out.Meta)
	}
	for _, l := range out.Lists {
		var ids []string
		for _, o := range l.Items {
			ids = append(ids, o.Str("metadata", "namespace")+"/"+o.Str("metadata", "name"))
		}
		if !sort.StringsAreSorted(ids) {
			t.Errorf("%s not in order: %v", l.ID(), ids)
		}
	}
}

func TestPathsOfSubresourcesAndPrometheusAnswersAreSanitisedToo(t *testing.T) {
	out, err := fixtures.Sanitise(seededBundle(), identity())
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Subresources) != 1 || len(out.Prometheus) != 1 {
		t.Fatalf("%v %v", out.Subresources, out.Prometheus)
	}
	for k := range out.Subresources {
		if strings.Contains(k, "payroll") || strings.Count(k, "/") != 2 || !strings.HasSuffix(k, "/userlist") {
			t.Errorf("subresource key %q", k)
		}
	}
	var p struct {
		Status string
		Data   struct{ Result []struct{ Value []any } }
	}
	if err := json.Unmarshal(out.Prometheus["cpu-usage"], &p); err != nil || p.Status != "success" || len(p.Data.Result) != 1 || p.Data.Result[0].Value[1] != "0.5" {
		t.Fatalf("prometheus answer changed shape: %s %v", out.Prometheus["cpu-usage"], err)
	}
}

func TestTheTableThatReadsTheSnapshotStillSeesTheSameFacts(t *testing.T) {
	out, err := fixtures.Sanitise(seededBundle(), identity())
	if err != nil {
		t.Fatal(err)
	}
	s := out.Snapshot()
	if got := s.VMs()[0].Map("spec", "template", "spec", "domain", "cpu"); got == nil {
		t.Fatal("VM spec structure damaged")
	}
	if n, ok := s.VMs()[0].Map("spec", "template", "spec", "domain", "cpu").Int("cores"); !ok || n != 2 {
		t.Fatalf("cores %d %v", n, ok)
	}
	if s.Scope.FullRead || len(s.Scope.Namespaces) != 2 {
		t.Fatalf("scope %+v", s.Scope)
	}
	for _, n := range s.Scope.Namespaces {
		if strings.Contains(n, "payroll") || strings.Contains(n, "finance") {
			t.Fatalf("scope namespace %q", n)
		}
	}
	for _, r := range s.Scope.Refusals {
		if strings.Contains(r.Namespace+r.Role, "finance") {
			t.Fatalf("refusal %+v", r)
		}
	}
}
