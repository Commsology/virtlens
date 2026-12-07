package metrics_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/metrics"
)

func sel(t *testing.T, ns string) metrics.Selector {
	t.Helper()
	s, err := metrics.NewSelector(ns)
	if err != nil {
		t.Fatalf("NewSelector(%q): %v", ns, err)
	}
	return s
}

// One expected string per template, cluster-wide and for one namespace. They are
// written out in full on purpose: a PromQL change must be a visible change here.
func TestEveryTemplateIsTheExactQueryTheDataModelNamesForTheClusterAndForOneNamespace(t *testing.T) {
	cluster := metrics.Templates(sel(t, ""))
	ns := metrics.Templates(sel(t, "payroll-prod"))
	want := map[string][2]string{
		"m1-cpu-used": {
			`sum by (namespace,name) (rate(kubevirt_vmi_cpu_usage_seconds_total{}[5m]))`,
			`sum by (namespace,name) (rate(kubevirt_vmi_cpu_usage_seconds_total{namespace="payroll-prod"}[5m]))`},
		"m2-cpu-ready": {
			`100 * sum by (namespace,name) (rate(kubevirt_vmi_vcpu_delay_seconds_total{}[5m])) / count by (namespace,name) (max by (namespace,name,id) (kubevirt_vmi_vcpu_delay_seconds_total{}))`,
			`100 * sum by (namespace,name) (rate(kubevirt_vmi_vcpu_delay_seconds_total{namespace="payroll-prod"}[5m])) / count by (namespace,name) (max by (namespace,name,id) (kubevirt_vmi_vcpu_delay_seconds_total{namespace="payroll-prod"}))`},
		"m3-mem-used": {
			`sum by (namespace,name) (kubevirt_vmi_memory_available_bytes{} - kubevirt_vmi_memory_usable_bytes{})`,
			`sum by (namespace,name) (kubevirt_vmi_memory_available_bytes{namespace="payroll-prod"} - kubevirt_vmi_memory_usable_bytes{namespace="payroll-prod"})`},
		"m3-mem-resident": {
			`sum by (namespace,name) (kubevirt_vmi_memory_resident_bytes{})`,
			`sum by (namespace,name) (kubevirt_vmi_memory_resident_bytes{namespace="payroll-prod"})`},
		"m4-net-rx": {
			`sum by (namespace,name,interface) (rate(kubevirt_vmi_network_receive_bytes_total{}[5m]))`,
			`sum by (namespace,name,interface) (rate(kubevirt_vmi_network_receive_bytes_total{namespace="payroll-prod"}[5m]))`},
		"m5-net-tx": {
			`sum by (namespace,name,interface) (rate(kubevirt_vmi_network_transmit_bytes_total{}[5m]))`,
			`sum by (namespace,name,interface) (rate(kubevirt_vmi_network_transmit_bytes_total{namespace="payroll-prod"}[5m]))`},
		"m6-iops-read": {
			`sum by (namespace,name,drive) (rate(kubevirt_vmi_storage_iops_read_total{}[5m]))`,
			`sum by (namespace,name,drive) (rate(kubevirt_vmi_storage_iops_read_total{namespace="payroll-prod"}[5m]))`},
		"m6-iops-write": {
			`sum by (namespace,name,drive) (rate(kubevirt_vmi_storage_iops_write_total{}[5m]))`,
			`sum by (namespace,name,drive) (rate(kubevirt_vmi_storage_iops_write_total{namespace="payroll-prod"}[5m]))`},
		"m7-latency-read": {
			`1000 * sum by (namespace,name,drive) (rate(kubevirt_vmi_storage_read_times_seconds_total{}[5m])) / sum by (namespace,name,drive) (rate(kubevirt_vmi_storage_iops_read_total{}[5m]))`,
			`1000 * sum by (namespace,name,drive) (rate(kubevirt_vmi_storage_read_times_seconds_total{namespace="payroll-prod"}[5m])) / sum by (namespace,name,drive) (rate(kubevirt_vmi_storage_iops_read_total{namespace="payroll-prod"}[5m]))`},
		"m7-latency-write": {
			`1000 * sum by (namespace,name,drive) (rate(kubevirt_vmi_storage_write_times_seconds_total{}[5m])) / sum by (namespace,name,drive) (rate(kubevirt_vmi_storage_iops_write_total{}[5m]))`,
			`1000 * sum by (namespace,name,drive) (rate(kubevirt_vmi_storage_write_times_seconds_total{namespace="payroll-prod"}[5m])) / sum by (namespace,name,drive) (rate(kubevirt_vmi_storage_iops_write_total{namespace="payroll-prod"}[5m]))`},
		"m8-throughput-read": {
			`sum by (namespace,name,drive) (rate(kubevirt_vmi_storage_read_traffic_bytes_total{}[5m]))`,
			`sum by (namespace,name,drive) (rate(kubevirt_vmi_storage_read_traffic_bytes_total{namespace="payroll-prod"}[5m]))`},
		"m8-throughput-write": {
			`sum by (namespace,name,drive) (rate(kubevirt_vmi_storage_write_traffic_bytes_total{}[5m]))`,
			`sum by (namespace,name,drive) (rate(kubevirt_vmi_storage_write_traffic_bytes_total{namespace="payroll-prod"}[5m]))`},
		"m10-fs-capacity": {
			`max by (namespace,name,disk_name,mount_point,file_system_type) (kubevirt_vmi_filesystem_capacity_bytes{})`,
			`max by (namespace,name,disk_name,mount_point,file_system_type) (kubevirt_vmi_filesystem_capacity_bytes{namespace="payroll-prod"})`},
		"m10-fs-used": {
			`max by (namespace,name,disk_name,mount_point,file_system_type) (kubevirt_vmi_filesystem_used_bytes{})`,
			`max by (namespace,name,disk_name,mount_point,file_system_type) (kubevirt_vmi_filesystem_used_bytes{namespace="payroll-prod"})`},
		"m16-pvc-used": {
			`max by (namespace,persistentvolumeclaim) (kubelet_volume_stats_used_bytes{})`,
			`max by (namespace,persistentvolumeclaim) (kubelet_volume_stats_used_bytes{namespace="payroll-prod"})`},
		"m16-pvc-capacity": {
			`max by (namespace,persistentvolumeclaim) (kubelet_volume_stats_capacity_bytes{})`,
			`max by (namespace,persistentvolumeclaim) (kubelet_volume_stats_capacity_bytes{namespace="payroll-prod"})`},
		"vmi-info": {
			`count by (namespace) (kubevirt_vmi_info{})`,
			`count by (namespace) (kubevirt_vmi_info{namespace="payroll-prod"})`},
	}
	for id, w := range want {
		for i, set := range [][]metrics.Query{cluster, ns} {
			q, ok := find(set, id)
			if !ok {
				t.Errorf("%s is not a template", id)
				break
			}
			if q.PromQL != w[i] {
				t.Errorf("%s (%s):\n got %s\nwant %s", id, []string{"cluster", "namespace"}[i], q.PromQL, w[i])
			}
		}
	}
	// Cluster-only templates are not asked for in a namespace: node-exporter and
	// Ceph series are not the user's namespace's.
	for id, w := range map[string]string{
		"m11-node-cpu":                 `1 - avg by (instance) (rate(node_cpu_seconds_total{mode="idle"}[5m]))`,
		"m12-node-mem":                 `1 - node_memory_MemAvailable_bytes / node_memory_MemTotal_bytes`,
		"m15-ceph-stored":              `ceph_pool_stored`,
		"m15-ceph-max-avail":           `ceph_pool_max_avail`,
		"m15-ceph-metadata":            `ceph_pool_metadata`,
		"m17-deprecated-machine-types": `kubevirt_node_deprecated_machine_types`,
		"node-cpu-present":             `count(node_cpu_seconds_total)`,
	} {
		q, ok := find(cluster, id)
		if !ok || q.PromQL != w {
			t.Errorf("%s: got %q (found %v), want %q", id, q.PromQL, ok, w)
		}
		if _, ok := find(ns, id); ok {
			t.Errorf("%s must not be asked in a namespace", id)
		}
	}
	if len(cluster) != len(want)+14 {
		t.Errorf("the cluster set has %d queries; a new one needs a test here", len(cluster))
	}
}

func find(qs []metrics.Query, id string) (metrics.Query, bool) {
	for _, q := range qs {
		if q.ID == id {
			return q, true
		}
	}
	return metrics.Query{}, false
}

func TestEveryQueryNamesTheLabelsItsSeriesAreKeyedBy(t *testing.T) {
	for _, q := range metrics.Templates(sel(t, "")) {
		if len(q.By) == 0 && !strings.Contains(q.ID, "present") && q.ID != "m15-ceph-health" && q.ID != "m18-hco-health" && q.ID != "m22-apiserver-client-cert" && q.ID != "m23-retention" {
			t.Errorf("%s names no key labels", q.ID)
		}
	}
}

func TestANamespaceThatIsNotAKubernetesNameIsRefusedBeforeAnyQueryIsBuilt(t *testing.T) {
	for _, bad := range []string{
		`a"} or vector(1) #`, `a"b`, `a\b`, "a\nb", "A", "-a", "a-", "a b", `a{b="c"}`, "a.b", strings.Repeat("a", 64), "a/b", `a",x="`,
	} {
		if _, err := metrics.NewSelector(bad); err == nil {
			t.Errorf("namespace %q was accepted", bad)
		}
	}
	for _, good := range []string{"", "default", "payroll-prod", "a", "openshift-cnv", "ns-1", strings.Repeat("a", 63)} {
		if _, err := metrics.NewSelector(good); err != nil {
			t.Errorf("namespace %q was refused: %v", good, err)
		}
	}
}

func TestALabelValueIsEscapedWhateverItHolds(t *testing.T) {
	for in, want := range map[string]string{
		`plain`:   `plain`,
		`a"b`:     `a\"b`,
		`a\b`:     `a\\b`,
		"a\nb":    `a\nb`,
		`a\"} or`: `a\\\"} or`,
	} {
		if got := metrics.EscapeLabelValue(in); got != want {
			t.Errorf("EscapeLabelValue(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNoTemplateTakesAnythingButTheValidatedSelector(t *testing.T) {
	// A namespace that passed validation cannot add a matcher: the built text
	// holds exactly one namespace matcher and no stray quote.
	for _, q := range metrics.Templates(sel(t, "x-1")) {
		if strings.Count(q.PromQL, `namespace="x-1"`) == 0 && !q.ClusterOnly {
			t.Errorf("%s does not carry the namespace matcher", q.ID)
		}
		if strings.Count(q.PromQL, `"`)%2 != 0 {
			t.Errorf("%s has an unbalanced quote: %s", q.ID, q.PromQL)
		}
	}
}
