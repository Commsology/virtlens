// Package platformns is the one list of the namespaces a platform or an installed operator creates, by exact name.
// A customer can make a namespace that starts with ibm-, openshift-, kube- or kasten-io, and that name is theirs, so no
// prefix is trusted. The list is public product data. Names seen on the lab cluster (example-cluster, 21 November 2026)
// are all in it; openshift-catalogd, openshift-operator-controller, openshift-cluster-olm-operator, openshift-cluster-api,
// openshift-cloud-platform-infra and openshift-platform-operators are from OpenShift 4.21 and were not seen on a cluster,
// as are cert-manager-operator, openshift-gitops, openshift-logging and the other product defaults.
package platformns

import (
	"sort"
	"strings"
)

var names = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`
	cert-manager cert-manager-operator default ibm-brs-data-source-connector ibm-cert-store ibm-kube-audit
	ibm-observe ibm-openshift-virt-operator ibm-system kasten-io kube-node-lease kube-public kube-system kubevirt
	kubevirt-hyperconverged openshift openshift-adp openshift-apiserver openshift-apiserver-operator
	openshift-authentication openshift-authentication-operator openshift-catalogd
	openshift-cloud-controller-manager openshift-cloud-controller-manager-operator
	openshift-cloud-credential-operator openshift-cloud-network-config-controller openshift-cloud-platform-infra
	openshift-cluster-api openshift-cluster-csi-drivers openshift-cluster-machine-approver
	openshift-cluster-node-tuning-operator openshift-cluster-olm-operator openshift-cluster-samples-operator
	openshift-cluster-storage-operator openshift-cluster-version openshift-cnv openshift-config
	openshift-config-managed openshift-config-operator openshift-console openshift-console-operator
	openshift-console-user-settings openshift-controller-manager openshift-controller-manager-operator
	openshift-distributed-tracing openshift-dns openshift-dns-operator openshift-dr-ops openshift-etcd
	openshift-etcd-operator openshift-frr-k8s openshift-gitops openshift-host-network openshift-image-registry
	openshift-infra openshift-ingress openshift-ingress-canary openshift-ingress-operator openshift-insights
	openshift-kni-infra openshift-kube-apiserver openshift-kube-apiserver-operator
	openshift-kube-controller-manager openshift-kube-controller-manager-operator
	openshift-kube-descheduler-operator openshift-kube-scheduler openshift-kube-scheduler-operator
	openshift-kube-storage-version-migrator openshift-kube-storage-version-migrator-operator
	openshift-local-storage openshift-logging openshift-machine-api openshift-machine-config-operator
	openshift-marketplace openshift-monitoring openshift-mtv openshift-multus openshift-network-console
	openshift-network-diagnostics openshift-network-node-identity openshift-network-operator openshift-nmstate
	openshift-node openshift-oauth-apiserver openshift-openstack-infra openshift-operator-controller
	openshift-operator-lifecycle-manager openshift-operators openshift-operators-redhat openshift-ovirt-infra
	openshift-ovn-kubernetes openshift-pipelines openshift-platform-operators openshift-route-controller-manager
	openshift-sdn openshift-service-ca openshift-service-ca-operator openshift-storage
	openshift-user-workload-monitoring openshift-virtualization-os-images openshift-vsphere-infra
	openshift-workload-availability`) {
		m[w] = true
	}
	return m
}()

// Is reports whether ns is exactly the name of a platform namespace.
func Is(ns string) bool { return names[ns] }

// Names is every platform namespace name, sorted.
func Names() []string {
	out := make([]string, 0, len(names))
	for n := range names {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}
