package fixtures_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
	"github.com/neil1taylor/virtlens/internal/metricsread"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/testcluster"
)

// responses use every label name VirtLens's queries return, with values the
// objects of seededBundle name (payroll-db-01, acme-wkr-7) and values only the
// metrics know (a VM since deleted, its pod, a claim, a node by address).
func responses() map[string]json.RawMessage {
	v := fakeprom.Vector
	return map[string]json.RawMessage{
		"m1-cpu-used": v(
			[]string{"namespace", "payroll-prod", "name", "payroll-db-01", "0.5"},
			[]string{"namespace", "payroll-prod", "name", "deleted-vm-9", "0.1"},
			[]string{"namespace", "gone-team", "name", "other-vm", "0.2"}),
		"m6-iops-read": v([]string{"namespace", "payroll-prod", "name", "payroll-db-01", "drive", "rootdisk", "12"}),
		"m4-net-rx":    v([]string{"namespace", "payroll-prod", "name", "payroll-db-01", "interface", "default", "7"}),
		"m11-node-cpu": v([]string{"instance", "acme-wkr-7", "0.3"}, []string{"instance", "10.240.0.12:9100", "0.4"}, []string{"instance", "acme-wkr-9.acmecorp.com", "0.5"}),
		"m16-pvc-used": v(
			[]string{"namespace", "payroll-prod", "persistentvolumeclaim", "payroll-db-01-rootdisk", "9"},
			[]string{"namespace", "payroll-prod", "persistentvolumeclaim", "payroll-archive-claim", "8"}),
		"m15-ceph-metadata": v([]string{"pool_id", "1", "name", "ocs-storagecluster-cephblockpool", "1"}),
		"extra-labels":      v([]string{"namespace", "payroll-prod", "name", "payroll-db-01", "pod", "virt-launcher-deleted-vm-9-x7k2p", "node", "acme-wkr-7", "kubevirt_vmi_label_owner", "jsmith", "1"}),
	}
}

func TestPrometheusLabelValuesAreHiddenLikeTheNamesTheyMatch(t *testing.T) {
	b := seededBundle()
	b.Prometheus = responses()
	out, err := fixtures.Sanitise(b, identity())
	if err != nil {
		t.Fatal(err)
	}
	_, content := written(t, out)
	for _, real := range []string{"payroll", "deleted-vm-9", "gone-team", "other-vm", "acme-wkr", "acmecorp", "archive-claim", "10.240.0.12", "jsmith"} {
		if strings.Contains(strings.ToLower(content), real) {
			t.Errorf("%q survived in the bundle", real)
		}
	}
	for _, kept := range []string{"ocs-storagecluster-cephblockpool", "rootdisk", "default"} {
		if !strings.Contains(content, kept) {
			t.Errorf("%q should stay: it names nothing of the customer's", kept)
		}
	}
}

func TestAMetricsNameIsTheSameFakeAsTheObjectsName(t *testing.T) {
	b := seededBundle()
	b.Prometheus = responses()
	out, err := fixtures.Sanitise(b, identity())
	if err != nil {
		t.Fatal(err)
	}
	snap := out.Snapshot()
	s0 := metrics.FromRecorded(out.Prometheus, snap.TakenAt)
	var vmNS, vmName string
	for _, vm := range snap.VMs() {
		if v, ok := s0.VM("m1-cpu-used", vm.Str("metadata", "namespace"), vm.Str("metadata", "name")); ok && v == 0.5 {
			vmNS, vmName = vm.Str("metadata", "namespace"), vm.Str("metadata", "name")
		}
	}
	if vmName == "" {
		t.Fatal("no sanitised VM has the CPU series recorded for payroll-db-01: the fake differs between objects and metrics")
	}
	node := snap.Nodes()[0].Str("metadata", "name")
	s := s0
	if v, ok := s.Node("m11-node-cpu", node); !ok || v != 0.3 {
		t.Errorf("the sanitised node %s has no CPU series (%v %v)", node, v, ok)
	}
	if v, ok := s.Drive("m6-iops-read", vmNS, vmName, "rootdisk"); !ok || v != 12 {
		t.Errorf("drive lookup %v %v", v, ok)
	}
}

func TestCaptureReadsTheMetricsWithTheCapturingUsersTokenAndKeepsTheRawAnswers(t *testing.T) {
	c := lab(t)
	c.AddUser("tok-admin", testcluster.User{Name: "jsmith", All: true, ClusterMetrics: true})
	web := fakeprom.New(map[string]json.RawMessage{
		"vmi-info":         fakeprom.Vector([]string{"namespace", "payroll-prod", "1"}),
		"node-cpu-present": fakeprom.Vector([]string{"1"}),
		"m1-cpu-used":      fakeprom.Vector([]string{"namespace", "payroll-prod", "name", "payroll-db-01", "0.5"}, []string{"namespace", "finance-eu", "name", "hr-web-02", "0.25"}),
		"m11-node-cpu":     fakeprom.Vector([]string{"instance", "acme-wkr-7", "0.3"}),
	}, fakeprom.Options{})
	defer web.Close()
	raw, id, err := fixtures.Capture(context.Background(), collector.New(collector.Options{}), cfgFor(t, c, "tok-admin"),
		fixtures.CaptureInfo{ClusterName: "acme-prod-cluster", Metrics: metricsread.New(metrics.NewFetcher(metrics.Options{WebURL: web.URL, KeepRaw: true}))})
	if err != nil {
		t.Fatal(err)
	}
	if len(raw.Prometheus) == 0 || raw.Prometheus["m1-cpu-used"] == nil {
		t.Fatalf("no responses captured: %v", raw.Prometheus)
	}
	for _, r := range web.Requests() {
		if r.Authorization != "Bearer tok-admin" {
			t.Errorf("a query carried %q", r.Authorization)
		}
	}
	san, err := fixtures.Sanitise(raw, id)
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, san)
	if !strings.Contains(names, "prometheus/m1-cpu-used.json") {
		t.Errorf("the bundle lists %s", names)
	}
	for _, real := range []string{"payroll", "hr-web-02", "finance-eu", "acme"} {
		if strings.Contains(strings.ToLower(content), real) {
			t.Errorf("%q survived capture and sanitising", real)
		}
	}
	// The loaded bundle carries a sample the tables read.
	if s := san.Snapshot(); s.Metrics == nil || s.Metrics.State != metrics.Connected {
		t.Fatalf("the bundle's snapshot has no sample: %+v", s.Metrics)
	}
}

func TestCaptureWithoutAMetricsReaderCapturesNoResponses(t *testing.T) {
	raw, _, err := fixtures.Capture(context.Background(), collector.New(collector.Options{}), cfgFor(t, lab(t), "tok-admin"), fixtures.CaptureInfo{ClusterName: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if len(raw.Prometheus) != 0 {
		t.Fatalf("%v", raw.Prometheus)
	}
}

func TestACephPoolNameInTheMetadataIsTheSameFakeAsInTheStorageClassParameters(t *testing.T) {
	b := seededBundle()
	b.Lists = append(b.Lists, fixtures.List{Group: "storage.k8s.io", Version: "v1", Resource: "storageclasses", Items: []snapshot.Object{
		{"metadata": map[string]any{"name": "acme-fast"}, "provisioner": "openshift-storage.rbd.csi.ceph.com",
			"parameters": map[string]any{"clusterID": "openshift-storage", "pool": "acme-fast-pool"}},
	}})
	b.Prometheus = map[string]json.RawMessage{"m15-ceph-metadata": fakeprom.Vector([]string{"pool_id", "7", "name", "acme-fast-pool", "1"})}
	out, err := fixtures.Sanitise(b, identity())
	if err != nil {
		t.Fatal(err)
	}
	pool := ""
	for _, c := range out.Snapshot().Of("storageclasses.storage.k8s.io") {
		pool = c.Str("parameters", "pool")
	}
	_, content := written(t, out)
	if pool == "" || pool == "acme-fast-pool" || strings.Contains(content, "acme-fast-pool") {
		t.Fatalf("the pool name survived or went missing: %q", pool)
	}
	b2, _ := out.Prometheus["m15-ceph-metadata"].MarshalJSON()
	if !strings.Contains(string(b2), `"name":"`+pool+`"`) {
		t.Errorf("the metadata names a different pool than the class: class %q, metadata %s", pool, b2)
	}
}
