package health

// Every finding links one page. Each is either a KubeVirt alert runbook (the
// file is in the kubevirt/monitoring repository, docs/runbooks), a page of the
// KubeVirt user guide (kubevirt/user-guide, docs/<path>.md), for the two Ceph
// checks the Ceph health checks page (ceph/ceph, doc/<path>.rst) or, for the certificate
// check, a page of the Kubernetes documentation (kubernetes/website, content/en/docs/<path>.md;
// KubeVirt has no page on certificate expiry). The names of the
// files that exist are in testdata, and a test fails when a link names a file
// that is not there or a host that is not on the allow-list. A check with a
// runbook links the runbook of the alert that watches the same condition.

type doc struct {
	url  string
	file string // the repository file the page is built from, with its repository
}

func runbook(alert string) doc {
	return doc{url: "https://kubevirt.io/monitoring/runbooks/" + alert + ".html", file: "monitoring:" + alert + ".md"}
}

func guide(page string) doc {
	return doc{url: "https://kubevirt.io/user-guide/" + page + "/", file: "user-guide:" + page + ".md"}
}

func ceph(page string) doc {
	return doc{url: "https://docs.ceph.com/en/latest/" + page + "/", file: "ceph:" + page + ".rst"}
}

func kubernetes(page string) doc {
	return doc{url: "https://kubernetes.io/docs/" + page + "/", file: "kubernetes:" + page + ".md"}
}

// redhat is a page of Red Hat's documentation. The page is in testdata/redhat-docs-pages.txt, which lists the pages
// that answered HTTP 200 and held the section named, on the date in that file; there is no repository to list.
func redhat(page string) doc {
	return doc{url: "https://docs.redhat.com/en/documentation/" + page, file: "redhat:" + page}
}

// docs maps a check ID to its page.
var docs = map[string]doc{
	"VM001": runbook("VirtualMachineStuckInUnhealthyState"),
	"VM002": guide("user_workloads/liveness_and_readiness_probes"),
	"VM003": guide("compute/resources_requests_and_limits"),
	"VM004": runbook("VMCannotBeEvicted"),
	"VM005": guide("cluster_admin/node_maintenance"),
	"VM006": guide("compute/resources_requests_and_limits"),
	"VM007": guide("compute/cpu_hotplug"),
	"VM008": guide("compute/dedicated_cpu_resources"),
	"VM009": runbook("KubemacpoolMACCollisionDetected"),
	"VM010": guide("network/interfaces_and_networks"),
	"VM011": guide("compute/virtual_hardware"),
	"VM012": guide("compute/virtual_hardware"),
	"VM013": guide("user_workloads/guest_agent_information"),
	"VM014": guide("user_workloads/vm_rollout_strategies"),
	"VM015": guide("network/interfaces_and_networks"),
	"VM016": guide("compute/live_migration"),
	"VM017": guide("compute/resources_requests_and_limits"),
	"VM018": runbook("OutdatedVirtualMachineInstanceWorkloads"),
	"VM019": runbook("DeprecatedMachineType"),
	"ND001": guide("cluster_admin/unresponsive_nodes"),
	"ND002": guide("compute/node_overcommit"),
	"ND003": guide("cluster_admin/node_maintenance"),
	"ND004": runbook("VirtHandlerDaemonSetRolloutFailing"),
	"ND005": guide("network/interfaces_and_networks"),
	"ND006": guide("compute/dedicated_cpu_resources"),
	"ST001": guide("storage/disks_and_volumes"),
	"ST002": runbook("CDIDataVolumeUnusualRestartCount"),
	"ST003": guide("storage/disks_and_volumes"),
	"ST004": guide("storage/snapshot_restore_api"),
	"ST005": guide("storage/snapshot_restore_api"),
	"ST006": guide("storage/disks_and_volumes"),
	"ST007": ceph("rados/operations/health-checks"),
	"ST008": ceph("rados/operations/health-checks"),
	"ST009": runbook("CDINoDefaultStorageClass"),
	"PL001": runbook("HCOOperatorConditionsUnhealthy"),
	"PL002": guide("user_workloads/component_monitoring"),
	"PL003": guide("user_workloads/component_monitoring"),
	"PL004": guide("cluster_admin/scheduler"),
	"BK001": guide("storage/snapshot_restore_api"),
	"PL005": redhat("monitoring_stack_for_red_hat_openshift/5.0/html/configuring_core_platform_monitoring/storing-and-recording-data#configuring-a-persistent-volume-claim_storing-and-recording-data"),
	"AC001": guide("cluster_admin/authorization"),
	"DR001": ceph("rbd/rbd-mirroring"),
	"DR002": ceph("rbd/rbd-mirroring"),
	"NR001": guide("cluster_admin/unresponsive_nodes"),
	"NR002": guide("compute/run_strategies"),
	"NR003": guide("storage/disks_and_volumes"),
	"CT001": kubernetes("tasks/tls/certificate-rotation"),
	"NW001": guide("network/networkpolicy"),
}

// docURL is the page for the check.
func docURL(id string) string { return docs[id].url }
