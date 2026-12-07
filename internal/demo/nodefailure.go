package demo

import (
	"time"
)

// The demo cluster is configured to recover from a node failure in part (T50). It uses no random
// numbers except in the claim helper, and every time is fixed against base, so the other generated
// values do not move.
//
//	workers-zones-1-2  a NodeHealthCheck that acts on the four workers of zones 1 and 2
//	node-3-fence       a NodeHealthCheck for node-3 that is disabled: it names a fence agents template
//	                   that does not exist
//	node-6             selected by no check, so NR001 names it
//	fence agents       its operator did not install (a Failed ClusterServiceVersion), so NR001 names it
//	dev/build-01       runStrategy Manual and running, so NR002 names it
//	data/etl-01        a spool disk on the hostpath provisioner, so NR003 names it
//	node-5             the NodeMaintenance of a fix pack, which is why it is cordoned (ND003)
//	termination MHC    the one MachineHealthCheck the Node Health Check operator tolerates; it selects
//	                   no Machine (no spot instances), so it covers no worker
//
// The wording of an operator's messages is the demo's own, in the shape the operators use
// (node-healthcheck-operator v0.11.0, controllers/resources/templates.go).

const nfNS = "openshift-workload-availability"

// hostpathDisk gives data/etl-01 a spool disk on the hostpath provisioner's class, whose volumes exist
// on one node. It runs before storage(), which makes the volume and the storage profile of every claim.
func (g *gen) hostpathDisk() {
	const class = "hostpath-csi"
	g.add("storage.k8s.io", "v1", "storageclasses", map[string]any{
		"metadata":    map[string]any{"name": class, "creationTimestamp": base.Add(-120 * 24 * time.Hour).Format(time.RFC3339)},
		"provisioner": "kubevirt.io.hostpath-provisioner", "volumeBindingMode": "WaitForFirstConsumer", "reclaimPolicy": "Delete",
	})
	g.storageClaim("data", "etl-01-spool", class, "200Gi",
		map[string]any{"creationTimestamp": base.Add(-60 * 24 * time.Hour).Format(time.RFC3339)},
		map[string]any{"accessModes": []any{"ReadWriteOnce"}, "volumeMode": "Filesystem"})
	vm := g.find("kubevirt.io", "virtualmachines", "data", "etl-01")
	tpl := sub(vm, "spec", "template", "spec")
	dev := sub(tpl, "domain", "devices")
	disks, _ := dev["disks"].([]any)
	dev["disks"] = append(disks, map[string]any{"name": "spool", "disk": map[string]any{"bus": "scsi"}})
	vols, _ := tpl["volumes"].([]any)
	tpl["volumes"] = append(vols, map[string]any{"name": "spool", "persistentVolumeClaim": map[string]any{"claimName": "etl-01-spool"}})
	st := sub(g.find("kubevirt.io", "virtualmachineinstances", "data", "etl-01"), "status")
	status, _ := st["volumeStatus"].([]any)
	st["volumeStatus"] = append(status, map[string]any{"name": "spool", "target": "sdb", "persistentVolumeClaimInfo": map[string]any{"claimName": "etl-01-spool",
		"capacity": map[string]any{"storage": "200Gi"}, "accessModes": []any{"ReadWriteOnce"}, "volumeMode": "Filesystem"}})
}

func (g *gen) nodeFailure() {
	at := func(d time.Duration) string { return base.Add(-d).Format(time.RFC3339) }
	meta := func(name, ns string, age time.Duration) map[string]any {
		m := map[string]any{"name": name, "creationTimestamp": at(age)}
		if ns != "" {
			m["namespace"] = ns
		}
		return m
	}
	ref := func(kind, name string) map[string]any {
		return map[string]any{"kind": kind, "name": name, "namespace": nfNS}
	}
	unhealthy := []any{
		map[string]any{"type": "Ready", "status": "False", "duration": "300s"},
		map[string]any{"type": "Ready", "status": "Unknown", "duration": "300s"},
	}

	const nhc = "remediation.medik8s.io"
	g.add(nhc, "v1alpha1", "nodehealthchecks", map[string]any{
		"metadata": meta("workers-zones-1-2", "", 40*24*time.Hour),
		"spec": map[string]any{
			"selector":            map[string]any{"matchExpressions": []any{map[string]any{"key": "topology.kubernetes.io/zone", "operator": "In", "values": []any{"demo-region-1", "demo-region-2"}}}},
			"unhealthyConditions": unhealthy, "minHealthy": "51%",
			"remediationTemplate": ref("SelfNodeRemediationTemplate", "self-node-remediation-automatic-strategy-template"),
		},
		"status": map[string]any{"phase": "Enabled", "observedNodes": 4, "healthyNodes": 4,
			"conditions": []any{map[string]any{"type": "Disabled", "status": "False", "reason": "NodeHealthCheckEnabled", "message": "enabled"}}},
	})
	g.add(nhc, "v1alpha1", "nodehealthchecks", map[string]any{
		"metadata": meta("node-3-fence", "", 12*24*time.Hour),
		"spec": map[string]any{
			"selector":            map[string]any{"matchLabels": map[string]any{"kubernetes.io/hostname": "node-3"}},
			"unhealthyConditions": unhealthy, "minHealthy": "1",
			"remediationTemplate": ref("FenceAgentsRemediationTemplate", "far-node-3"),
		},
		"status": map[string]any{"phase": "Disabled", "observedNodes": 0, "healthyNodes": 0,
			"reason": "NHC is disabled: RemediationTemplateNotFound: Remediation template not found: \"fenceagentsremediationtemplates.fence-agents-remediation.medik8s.io \\\"far-node-3\\\" not found\"",
			"conditions": []any{map[string]any{"type": "Disabled", "status": "True", "reason": "RemediationTemplateNotFound",
				"message": "Remediation template not found: \"fenceagentsremediationtemplates.fence-agents-remediation.medik8s.io \\\"far-node-3\\\" not found\""}}},
	})

	g.add("machine.openshift.io", "v1beta1", "machinehealthchecks", map[string]any{
		"metadata": meta("machine-api-termination-handler", "openshift-machine-api", 200*24*time.Hour),
		"spec": map[string]any{
			"selector":            map[string]any{"matchExpressions": []any{map[string]any{"key": "machine.openshift.io/interruptible-instance", "operator": "Exists"}}},
			"unhealthyConditions": []any{map[string]any{"type": "Terminating", "status": "True", "timeout": "0s"}},
			"maxUnhealthy":        "100%",
		},
		"status": map[string]any{"expectedMachines": 0, "currentHealthy": 0, "remediationsAllowed": 0},
	})

	g.add("self-node-remediation.medik8s.io", "v1alpha1", "selfnoderemediationtemplates", map[string]any{
		"metadata": meta("self-node-remediation-automatic-strategy-template", nfNS, 40*24*time.Hour),
		"spec":     map[string]any{"template": map[string]any{"spec": map[string]any{"remediationStrategy": "Automatic"}}},
	})
	g.add("fence-agents-remediation.medik8s.io", "v1alpha1", "fenceagentsremediationtemplates", map[string]any{
		"metadata": meta("far-node-6", nfNS, 20*24*time.Hour),
		"spec":     map[string]any{"template": map[string]any{"spec": map[string]any{"agent": "fence_ipmilan", "remediationStrategy": "OutOfServiceTaint"}}},
	})
	g.add("nodemaintenance.medik8s.io", "v1beta1", "nodemaintenances", map[string]any{
		"metadata": meta("node-5-fix-pack", "", 2*time.Hour),
		"spec":     map[string]any{"nodeName": "node-5"},
		"status":   map[string]any{"phase": "Running"},
	})

	for _, csv := range []struct {
		name, ns, display, version, phase, reason, message string
		age                                                time.Duration
	}{
		{"node-healthcheck-operator.v0.11.0", nfNS, "Node Health Check Operator", "0.11.0", "Succeeded", "InstallSucceeded", "install strategy completed with no errors", 40 * 24 * time.Hour},
		{"self-node-remediation.v0.12.1", nfNS, "Self Node Remediation Operator", "0.12.1", "Succeeded", "InstallSucceeded", "install strategy completed with no errors", 40 * 24 * time.Hour},
		{"fence-agents-remediation.v0.8.0", nfNS, "Fence Agents Remediation Operator", "0.8.0", "Failed", "InstallComponentFailed", "install failed: deployment fence-agents-remediation-controller-manager not ready before timeout: deployment \"fence-agents-remediation-controller-manager\" exceeded its progress deadline", 20 * 24 * time.Hour},
		{"node-maintenance-operator.v5.6.1", "openshift-operators", "Node Maintenance Operator", "5.6.1", "Succeeded", "InstallSucceeded", "install strategy completed with no errors", 90 * 24 * time.Hour},
	} {
		when := at(csv.age)
		g.add("operators.coreos.com", "v1alpha1", "clusterserviceversions", map[string]any{
			"metadata": meta(csv.name, csv.ns, csv.age),
			"spec":     map[string]any{"displayName": csv.display, "version": csv.version},
			"status": map[string]any{"phase": csv.phase, "reason": csv.reason, "message": csv.message,
				"conditions": []any{map[string]any{"phase": "Installing", "reason": "InstallWaiting", "message": "installing: waiting for deployment to become ready", "lastTransitionTime": when},
					map[string]any{"phase": csv.phase, "reason": csv.reason, "message": csv.message, "lastTransitionTime": when}}},
		})
	}

	sub(g.find("kubevirt.io", "virtualmachines", "dev", "build-01"), "spec")["runStrategy"] = "Manual"
}
