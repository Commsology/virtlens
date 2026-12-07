package fixtures_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// labBundle has the shapes the first lab capture showed leaking or being
// damaged: pod UIDs as map keys, host names under odd domains, well-known
// preference and data source names, registry paths, IBM Cloud ids and app labels.
func labBundle() *fixtures.Bundle {
	vm := snapshot.Object{
		"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachine",
		"metadata": map[string]any{
			"name": "vbr-cap-01", "namespace": "acme-lab", "uid": "11111111-2222-4333-8444-555555555555",
			"labels": map[string]any{"app": "vbr-cap", "tier": "vbr-cap-web", "kubevirt.io/domain": "vbr-cap-01"},
			"annotations": map[string]any{
				"kubevirt.io/cluster-preference-name": "fedora",
				"ibm-cloud.kubernetes.io/worker-id":   "kube-d4c9v2jw0e5q8h1k3a6g-example-default-0000abcd",
			},
		},
		"spec": map[string]any{
			"preference": map[string]any{"name": "fedora"}, "instancetype": map[string]any{"name": "u1.medium"},
			"dataVolumeTemplates": []any{map[string]any{
				"metadata": map[string]any{"name": "vbr-cap-01-root"},
				"spec":     map[string]any{"sourceRef": map[string]any{"kind": "DataSource", "name": "fedora", "namespace": "openshift-virtualization-os-images"}},
			}},
			"template": map[string]any{"spec": map[string]any{
				"domain":  map[string]any{"resources": map[string]any{}},
				"volumes": []any{map[string]any{"name": "root", "dataVolume": map[string]any{"name": "vbr-cap-01-root"}}},
			}},
		},
	}
	vmi := snapshot.Object{
		"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachineInstance",
		"metadata": map[string]any{"name": "vbr-cap-01", "namespace": "acme-lab"},
		"status": map[string]any{
			"nodeName":    "acme-wkr-7",
			"activePods":  map[string]any{"8643ac32-0ff5-4720-848a-14a622fb9915": "acme-wkr-7"},
			"perNode":     map[string]any{"acme-wkr-7": float64(1), "10.240.64.7": float64(2), "vbr-cap-01": float64(3)},
			"guestOSInfo": map[string]any{"id": "fedora", "name": "Fedora Linux", "prettyName": "Fedora Linux 45 (Cloud Edition)"},
			"interfaces":  []any{map[string]any{"ipAddress": "fe80::a8bb:ccff:fedd:eeff%eth0", "name": "default"}},
			"images": []any{
				"de.icr.io/acmeorg/app:1.2", "quay.io/acmeorg/tool@sha256:" + strings.Repeat("ab", 32),
				"registry.redhat.io/container-native-virtualization/virt-launcher-rhel9@sha256:" + strings.Repeat("cd", 32),
				"quay.io/containerdisks/fedora:42",
			},
			"hosts": []any{"host.acme.corp", "my_host.acme.com", "_ldap._tcp.acme.com", "server.acme.com.au"},
		},
	}
	node := snapshot.Object{"metadata": map[string]any{"name": "acme-wkr-7", "labels": map[string]any{
		"ibm-cloud.kubernetes.io/worker-id": "dc3r5fqw0u2e7n1i9k4m", "ibm-cloud.kubernetes.io/cluster-id": "d4c9v2jw0e5q8h1k3a6g"}}}
	return &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example", CapturedAt: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{
			{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines", Items: []snapshot.Object{vm}},
			{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachineinstances", Items: []snapshot.Object{vmi}},
			{Version: "v1", Resource: "nodes", Items: []snapshot.Object{node}},
			{Group: "cdi.kubevirt.io", Version: "v1beta1", Resource: "datasources", Items: []snapshot.Object{
				{"metadata": map[string]any{"name": "fedora", "namespace": "openshift-virtualization-os-images"}}}},
		},
		Subresources: map[string]json.RawMessage{
			"acme-lab/vbr-cap-01/guestosinfo": json.RawMessage(`{"hostname":"winsrv01.corp.acme","os":{"id":"fedora"}}`),
		},
	}
}

func sanitisedLab(t *testing.T) (*fixtures.Bundle, string) {
	t.Helper()
	out, err := fixtures.Sanitise(labBundle(), fixtures.Identity{ClusterName: "example"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	return out, strings.ToLower(names + content)
}

func TestMapKeysAreSanitisedLikeValuesButStructureIsNotRenamed(t *testing.T) {
	out, all := sanitisedLab(t)
	for _, s := range []string{"8643ac32-0ff5-4720-848a-14a622fb9915", "acme-wkr-7", "10.240.64.7", "vbr-cap-01", "acme-lab"} {
		if strings.Contains(all, s) {
			t.Errorf("%q survived, as a key or value", s)
		}
	}
	st := out.Snapshot().VMIs()[0].Map("status")
	if len(st.Map("activePods")) != 1 || len(st.Map("perNode")) != 3 {
		t.Fatalf("keys collapsed: %v %v", st["activePods"], st["perNode"])
	}
	if !out.Snapshot().VMs()[0].Map("spec", "template", "spec", "domain").Has("resources") {
		t.Fatal("a structural key was renamed")
	}
}

func TestEveryDomainFormIsReplacedWholeAndHostnameFieldsAreFound(t *testing.T) {
	out, all := sanitisedLab(t)
	for _, s := range []string{"acme", "my_host", "_ldap", "winsrv01", "corp"} {
		if strings.Contains(all, s) {
			t.Errorf("%q survived", s)
		}
	}
	hosts, _ := out.Snapshot().VMIs()[0].Map("status")["hosts"].([]any)
	for _, h := range hosts {
		if !strings.HasSuffix(h.(string), ".example.test") {
			t.Errorf("host became %q: replaced in part, or not at all", h)
		}
	}
	for _, frag := range []string{`.au"`, `.corp"`, `.com"`} {
		if strings.Contains(all, frag) {
			t.Errorf("a domain was cut and its tail %s left", frag)
		}
	}
}

func TestWellKnownNamesAreNotRenamed(t *testing.T) {
	out, _ := sanitisedLab(t)
	s := out.Snapshot()
	vm, vmi := s.VMs()[0], s.VMIs()[0]
	if vm.Str("spec", "preference", "name") != "fedora" || vm.Str("spec", "instancetype", "name") != "u1.medium" ||
		vm.Map("metadata", "annotations").Str("kubevirt.io/cluster-preference-name") != "fedora" {
		t.Errorf("preference or instance type renamed: %v", vm["spec"])
	}
	if got := vm.List("spec", "dataVolumeTemplates")[0].Str("spec", "sourceRef", "name"); got != "fedora" {
		t.Errorf("data source reference became %q", got)
	}
	g := vmi.Map("status", "guestOSInfo")
	if g.Str("id") != "fedora" || g.Str("name") != "Fedora Linux" || g.Str("prettyName") != "Fedora Linux 45 (Cloud Edition)" {
		t.Errorf("guest OS damaged: %v", g)
	}
	if got := s.Of("datasources.cdi.kubevirt.io")[0].Str("metadata", "name"); got != "fedora" {
		t.Errorf("a platform data source was renamed to %q", got)
	}
}

func TestRegistryHostsAreKeptAndCustomerPathsAreNot(t *testing.T) {
	out, all := sanitisedLab(t)
	if strings.Contains(all, "acmeorg") {
		t.Error("a registry organisation survived")
	}
	imgs, _ := out.Snapshot().VMIs()[0].Map("status")["images"].([]any)
	if len(imgs) != 4 {
		t.Fatal(imgs)
	}
	if !strings.HasPrefix(imgs[0].(string), "de.icr.io/") || !strings.HasSuffix(imgs[0].(string), ":1.2") {
		t.Errorf("icr image %q lost its host or tag", imgs[0])
	}
	if !strings.HasPrefix(imgs[1].(string), "quay.io/") || !strings.Contains(imgs[1].(string), "@sha256:") {
		t.Errorf("quay image %q", imgs[1])
	}
	if !strings.Contains(imgs[2].(string), "container-native-virtualization/virt-launcher-rhel9@sha256:") || imgs[3] != "quay.io/containerdisks/fedora:42" {
		t.Errorf("Red Hat's own images were changed: %v", imgs[2:])
	}
}

func TestIBMCloudClusterAndWorkerIDsAreReplaced(t *testing.T) {
	out, all := sanitisedLab(t)
	for _, s := range []string{"d4c9v2jw0e5q8h1k3a6g", "dc3r5fqw0u2e7n1i9k4m"} {
		if strings.Contains(all, s) {
			t.Errorf("id %s survived", s)
		}
	}
	labels := out.Snapshot().Of("nodes")[0].Map("metadata", "labels")
	if labels.Str("ibm-cloud.kubernetes.io/worker-id") == "redacted" || labels.Str("ibm-cloud.kubernetes.io/cluster-id") == labels.Str("ibm-cloud.kubernetes.io/worker-id") {
		t.Errorf("ids not replaced one for one: %v", labels)
	}
}

func TestLabelValuesThatEqualOrContainANameAreRenamed(t *testing.T) {
	out, all := sanitisedLab(t)
	if strings.Contains(all, "vbr-cap") {
		t.Error("an app label value survived")
	}
	l := out.Snapshot().VMs()[0].Map("metadata", "labels")
	if l.Str("app") == "" || l.Str("app") == "redacted" || l.Str("tier") == "" || l.Str("tier") == "redacted" {
		t.Errorf("labels were redacted rather than renamed: %v", l)
	}
}

func TestAnIPv6ZoneIsDroppedWithTheAddress(t *testing.T) {
	out, _ := sanitisedLab(t)
	ip := out.Snapshot().VMIs()[0].List("status", "interfaces")[0].Str("ipAddress")
	if !strings.HasPrefix(ip, "2001:db8::") || strings.Contains(ip, "%") {
		t.Errorf("address became %q", ip)
	}
}

func TestCheckFixtureAcceptsAListWithWindowsLineEnds(t *testing.T) {
	dir := t.TempDir()
	bundle := filepath.Join(dir, "b.tar.gz")
	if err := fixtures.WriteFile(bundle, seededBundle()); err != nil {
		t.Fatal(err)
	}
	list := filepath.Join(dir, "list")
	_ = os.WriteFile(list, []byte("zzz-not-there\r\npayroll-db-01\r\n"), 0o600)
	if out, code := runCheck(t, bundle, list); code != 1 || !strings.Contains(out, "payroll-db-01") {
		t.Fatalf("exit %d: %q", code, out)
	}
	_ = os.WriteFile(list, []byte("zzz-not-there\r\n"), 0o600)
	if out, code := runCheck(t, bundle, list); code != 0 {
		t.Fatalf("a clean list with CRLF failed: exit %d: %q", code, out)
	}
}
