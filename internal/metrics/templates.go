// Package metrics reads live usage figures from Prometheus (through the
// Thanos querier) with the signed-in user's own token, and holds one sample of
// them next to an inventory snapshot.
//
// Every PromQL query VirtLens sends is built in this file from a fixed
// template. The only thing that varies is the namespace of a validated
// Selector, so no text a user types ever reaches a query.
package metrics

import (
	"fmt"
	"strings"

	"k8s.io/apimachinery/pkg/util/validation"
)

// Selector limits queries to one namespace, or to none (the whole cluster). It
// can only be made by NewSelector, which refuses anything that is not a
// Kubernetes namespace name.
type Selector struct{ namespace string }

// NewSelector validates the namespace. An empty one selects the whole cluster.
func NewSelector(namespace string) (Selector, error) {
	if namespace != "" {
		if errs := validation.IsDNS1123Label(namespace); len(errs) > 0 {
			return Selector{}, fmt.Errorf("%q is not a Kubernetes namespace name: %s", namespace, errs[0])
		}
	}
	return Selector{namespace: namespace}, nil
}

// Namespace is the namespace selected, "" for the whole cluster.
func (s Selector) Namespace() string { return s.namespace }

// EscapeLabelValue makes v safe inside a double-quoted PromQL label value.
// NewSelector already refuses every name that would need it; this is the second
// line of defence.
func EscapeLabelValue(v string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(v)
}

// matchers is the text between the braces of a selector.
func (s Selector) matchers() string {
	if s.namespace == "" {
		return ""
	}
	return `namespace="` + EscapeLabelValue(s.namespace) + `"`
}

// Query is one fixed PromQL query.
type Query struct {
	// ID names the query in a fixture bundle (prometheus/<ID>.json) and in a Sample.
	ID     string
	PromQL string
	// By lists the labels that identify one series of the answer.
	By []string
	// ClusterOnly marks a query about the cluster's own components (node
	// exporter, Ceph). It is never sent to the tenancy port: those series are not
	// in a user's namespace.
	ClusterOnly bool
}

// Templates returns every query for the selector. A query marked ClusterOnly is
// left out when the selector names a namespace.
func Templates(s Selector) []Query {
	m := "{" + s.matchers() + "}"
	vm := []string{"namespace", "name"}
	drive := []string{"namespace", "name", "drive"}
	iface := []string{"namespace", "name", "interface"}
	pvc := []string{"namespace", "persistentvolumeclaim"}
	fs := []string{"namespace", "name", "disk_name", "mount_point", "file_system_type"}
	q := func(id, promql string, by []string) Query { return Query{ID: id, PromQL: promql, By: by} }
	rate := func(metric string) string { return "rate(" + metric + m + "[5m])" }
	sumRate := func(metric string, by string) string { return "sum by (" + by + ") (" + rate(metric) + ")" }
	all := []Query{
		// M1: CPU used, in cores.
		q("m1-cpu-used", sumRate("kubevirt_vmi_cpu_usage_seconds_total", "namespace,name"), vm),
		// M2: CPU ready, percent per vCPU. The vCPU count is the number of vCPU ids,
		// one delay series each, because a vCPU's state label changes and a count of
		// the "running" series would shrink while vCPUs idle. The max over pods
		// counts each id once while a live migration has the VM on two nodes.
		q("m2-cpu-ready", "100 * "+sumRate("kubevirt_vmi_vcpu_delay_seconds_total", "namespace,name")+
			" / count by (namespace,name) (max by (namespace,name,id) (kubevirt_vmi_vcpu_delay_seconds_total"+m+"))", vm),
		// M3: memory used, as the guest sees it (needs balloon statistics): the
		// guest's total (available_bytes) minus what it can still use
		// (usable_bytes, MemAvailable). The
		// host's resident size as the fallback for a VM that has none.
		q("m3-mem-used", "sum by (namespace,name) (kubevirt_vmi_memory_available_bytes"+m+" - kubevirt_vmi_memory_usable_bytes"+m+")", vm),
		q("m3-mem-resident", "sum by (namespace,name) (kubevirt_vmi_memory_resident_bytes"+m+")", vm),
		// M4, M5: network bytes per second.
		q("m4-net-rx", sumRate("kubevirt_vmi_network_receive_bytes_total", "namespace,name,interface"), iface),
		q("m5-net-tx", sumRate("kubevirt_vmi_network_transmit_bytes_total", "namespace,name,interface"), iface),
		// M6: IOPS per drive.
		q("m6-iops-read", sumRate("kubevirt_vmi_storage_iops_read_total", "namespace,name,drive"), drive),
		q("m6-iops-write", sumRate("kubevirt_vmi_storage_iops_write_total", "namespace,name,drive"), drive),
		// M7: latency in milliseconds per drive. A drive with under one IOPS has no
		// meaningful latency; the Sample leaves it out.
		q("m7-latency-read", "1000 * "+sumRate("kubevirt_vmi_storage_read_times_seconds_total", "namespace,name,drive")+" / "+sumRate("kubevirt_vmi_storage_iops_read_total", "namespace,name,drive"), drive),
		q("m7-latency-write", "1000 * "+sumRate("kubevirt_vmi_storage_write_times_seconds_total", "namespace,name,drive")+" / "+sumRate("kubevirt_vmi_storage_iops_write_total", "namespace,name,drive"), drive),
		// M8: throughput per drive.
		q("m8-throughput-read", sumRate("kubevirt_vmi_storage_read_traffic_bytes_total", "namespace,name,drive"), drive),
		q("m8-throughput-write", sumRate("kubevirt_vmi_storage_write_traffic_bytes_total", "namespace,name,drive"), drive),
		// M10: guest file systems, as the guest agent reports them to virt-handler.
		q("m10-fs-capacity", "max by (namespace,name,disk_name,mount_point,file_system_type) (kubevirt_vmi_filesystem_capacity_bytes"+m+")", fs),
		q("m10-fs-used", "max by (namespace,name,disk_name,mount_point,file_system_type) (kubevirt_vmi_filesystem_used_bytes"+m+")", fs),
		// M16: claim usage, as the kubelet counts it.
		q("m16-pvc-used", "max by (namespace,persistentvolumeclaim) (kubelet_volume_stats_used_bytes"+m+")", pvc),
		q("m16-pvc-capacity", "max by (namespace,persistentvolumeclaim) (kubelet_volume_stats_capacity_bytes"+m+")", pvc),
		// Check: does Prometheus hold virtual machine series at all.
		q("vmi-info", "count by (namespace) (kubevirt_vmi_info"+m+")", []string{"namespace"}),
	}
	if s.namespace != "" {
		return all
	}
	cluster := func(id, promql string, by ...string) Query {
		return Query{ID: id, PromQL: promql, By: by, ClusterOnly: true}
	}
	return append(all,
		// M11, M12: node CPU and memory as fractions, shown as percent.
		cluster("m11-node-cpu", `1 - avg by (instance) (rate(node_cpu_seconds_total{mode="idle"}[5m]))`, "instance"),
		cluster("m12-node-mem", "1 - node_memory_MemAvailable_bytes / node_memory_MemTotal_bytes", "instance"),
		// M15: Ceph pools. The pool's name is in the metadata series.
		cluster("m15-ceph-stored", "ceph_pool_stored", "pool_id"),
		cluster("m15-ceph-max-avail", "ceph_pool_max_avail", "pool_id"),
		cluster("m15-ceph-metadata", "ceph_pool_metadata", "pool_id"),
		// M15, health: the Ceph manager's overall status (0 OK, 1 WARN, 2 ERR) and one
		// series per health check with its severity (value 1 while it is raised).
		cluster("m15-ceph-health", "max(ceph_health_status)"),
		cluster("m15-ceph-health-detail", "max by (name,severity) (ceph_health_detail)", "name", "severity"),
		// M18: the HyperConverged operator's own summary of its alerts (0, 1 warning, 2 critical).
		cluster("m18-hco-health", "max(kubevirt_hco_system_health_status)"),
		// M17: machine types libvirt marks deprecated, by node. KubeVirt's own gauge;
		// the machine type and node are its labels.
		cluster("m17-deprecated-machine-types", "kubevirt_node_deprecated_machine_types", "machine_type", "node"),
		// M20, M21: the seconds until each node's kubelet client and serving certificate
		// expires, the kubelet's own live gauges (negative once expired, +Inf when unused).
		// The node label is the one the kubelet scrape sets.
		cluster("m20-kubelet-client-cert", "min by (node) (kubelet_certificate_manager_client_ttl_seconds)", "node"),
		cluster("m21-kubelet-serving-cert", "min by (node) (kubelet_certificate_manager_server_ttl_seconds)", "node"),
		// M22: the first percentile of the remaining lifetime of the client certificates the API
		// servers were shown in the last five minutes, the figure the upstream alert
		// KubeClientCertificateExpiration watches. Prometheus interpolates it from the histogram's
		// buckets, so it is an estimate, and it says nothing of whose certificate it is.
		cluster("m22-apiserver-client-cert", "histogram_quantile(0.01, sum by (le) (rate(apiserver_client_certificate_expiration_seconds_bucket[5m])))"),
		// Check: does Prometheus hold node series at all.
		cluster("node-cpu-present", "count(node_cpu_seconds_total)"),
		// M23: how many seconds of the last 30 days hold any sample at all, which is
		// less than 30 days when Prometheus keeps less (D15). Its own series, so a
		// restart that lost the history shows here.
		cluster("m23-retention", "time() - min_over_time(timestamp(count(up))[30d:5m])"),
	)
}
