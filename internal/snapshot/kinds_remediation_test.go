package snapshot_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The ids are written out, so a misspelt plural or group fails. Group and version
// are cited from the operators' API types (see research/2026-11-20-t50-node-failure-sources.md).
func TestTheNodeFailureKindsAreRegisteredWithTheirGroupsVersionsAndScopes(t *testing.T) {
	for _, want := range []struct {
		id, group, version, resource string
		namespaced                   bool
	}{
		{"nodehealthchecks.remediation.medik8s.io", "remediation.medik8s.io", "v1alpha1", "nodehealthchecks", false},
		{"machinehealthchecks.machine.openshift.io", "machine.openshift.io", "v1beta1", "machinehealthchecks", true},
		{"selfnoderemediationtemplates.self-node-remediation.medik8s.io", "self-node-remediation.medik8s.io", "v1alpha1", "selfnoderemediationtemplates", true},
		{"fenceagentsremediationtemplates.fence-agents-remediation.medik8s.io", "fence-agents-remediation.medik8s.io", "v1alpha1", "fenceagentsremediationtemplates", true},
		{"nodemaintenances.nodemaintenance.medik8s.io", "nodemaintenance.medik8s.io", "v1beta1", "nodemaintenances", false},
	} {
		k, ok := find(want.id)
		if !ok {
			t.Errorf("%s is not registered", want.id)
			continue
		}
		if k.Group != want.group || k.Version != want.version || k.Resource != want.resource || k.Namespaced != want.namespaced || k.Namespace != "" || k.Project == nil {
			t.Errorf("%s registered as %+v", want.id, k)
		}
	}
}

func TestANodeHealthCheckIsKeptAsWhatItSelectsWhenItActsWhatItDoesAndWhatItSays(t *testing.T) {
	out := catProject(t, "nodehealthchecks.remediation.medik8s.io", snapshot.Object{
		"metadata": map[string]any{"name": "workers", "uid": "u", "creationTimestamp": "2026-11-01T10:00:00Z", "annotations": map[string]any{"a": "b"}, "managedFields": []any{"x"}},
		"spec": map[string]any{
			"selector":            map[string]any{"matchExpressions": []any{map[string]any{"key": "node-role.kubernetes.io/worker", "operator": "Exists"}}, "matchLabels": map[string]any{"pool": "a"}},
			"unhealthyConditions": []any{map[string]any{"type": "Ready", "status": "Unknown", "duration": "300s"}},
			"minHealthy":          "51%",
			"remediationTemplate": map[string]any{"apiVersion": "self-node-remediation.medik8s.io/v1alpha1", "kind": "SelfNodeRemediationTemplate", "name": "snr-template", "namespace": "openshift-workload-availability", "uid": "t", "resourceVersion": "9"},
			"escalatingRemediations": []any{map[string]any{"order": int64(1), "timeout": "5m",
				"remediationTemplate": map[string]any{"kind": "FenceAgentsRemediationTemplate", "name": "far-template", "namespace": "ns", "uid": "t"}}},
			"pauseRequests": []any{"upgrade-manager says: SECRET-REASON"}, "healthyDelay": "10m", "stormCooldownDuration": "5m",
		},
		"status": map[string]any{
			"observedNodes": int64(3), "healthyNodes": int64(2), "phase": "Remediating", "reason": "NHC is remediating 1 node", "lastUpdateTime": "2026-11-20T10:00:00Z",
			"conditions":           []any{map[string]any{"type": "Disabled", "status": "False", "reason": "NodeHealthCheckEnabled", "message": "enabled", "lastTransitionTime": "t", "observedGeneration": int64(1)}},
			"inFlightRemediations": map[string]any{"node-3": "2026-11-20T10:00:00Z"},
			"unhealthyNodes": []any{map[string]any{"name": "node-3", "conditionsHealthyTimestamp": "t", "remediations": []any{
				map[string]any{"resource": map[string]any{"kind": "SelfNodeRemediation", "name": "node-3", "uid": "r"}, "started": "2026-11-20T10:00:00Z", "templateName": "snr-template"}}}},
		},
	})
	if out.Str("metadata", "name") != "workers" || out.Str("metadata", "creationTimestamp") == "" {
		t.Fatalf("lost the name or the creation time: %v", out)
	}
	spec := out.Map("spec")
	for _, k := range []string{"selector", "unhealthyConditions", "minHealthy", "remediationTemplate", "escalatingRemediations"} {
		if _, ok := spec[k]; !ok {
			t.Errorf("spec.%s was dropped", k)
		}
	}
	if out.Str("spec", "remediationTemplate", "kind") != "SelfNodeRemediationTemplate" || out.Str("spec", "remediationTemplate", "name") != "snr-template" {
		t.Errorf("the template reference is not kept as kind and name: %v", spec["remediationTemplate"])
	}
	if out.Str("status", "phase") != "Remediating" || out.Str("status", "reason") == "" {
		t.Errorf("lost the phase or its reason: %v", out.Map("status"))
	}
	if n, ok := out.Int("status", "observedNodes"); !ok || n != 3 {
		t.Errorf("observedNodes = %v", out.Map("status")["observedNodes"])
	}
	if n, ok := out.Int("status", "healthyNodes"); !ok || n != 2 {
		t.Errorf("healthyNodes = %v", out.Map("status")["healthyNodes"])
	}
	un := out.List("status", "unhealthyNodes")
	if len(un) != 1 || un[0].Str("name") != "node-3" || len(un[0].List("remediations")) != 1 || un[0].List("remediations")[0].Str("resource", "kind") != "SelfNodeRemediation" {
		t.Errorf("the node under remediation is not kept with what remediates it: %v", un)
	}
	if c := out.List("status", "conditions"); len(c) != 1 || c[0].Str("type") != "Disabled" || c[0].Str("reason") != "NodeHealthCheckEnabled" {
		t.Errorf("conditions: %v", c)
	}
	text := strings.ToLower(jsonString(out))
	for _, bad := range []string{"secret-reason", "pauserequests", "healthydelay", "stormcooldown", "annotations", "managedfields", "\"uid\"", "resourceversion", "inflightremediations", "lastupdatetime", "templatename", "observedgeneration"} {
		if strings.Contains(text, bad) {
			t.Errorf("%q survived the projection: %s", bad, text)
		}
	}
}

func TestAMachineHealthCheckIsKeptAsWhatItSelectsAndTheConditionsItWatches(t *testing.T) {
	out := catProject(t, "machinehealthchecks.machine.openshift.io", snapshot.Object{
		"metadata": map[string]any{"name": "workers", "namespace": "openshift-machine-api", "uid": "u", "creationTimestamp": "2026-11-01T10:00:00Z", "annotations": map[string]any{"a": "b"}},
		"spec": map[string]any{
			"selector":            map[string]any{"matchLabels": map[string]any{"machine.openshift.io/cluster-api-machine-role": "worker"}},
			"unhealthyConditions": []any{map[string]any{"type": "Ready", "status": "Unknown", "timeout": "300s"}},
			"maxUnhealthy":        "40%", "nodeStartupTimeout": "10m",
			"remediationTemplate": map[string]any{"kind": "Metal3RemediationTemplate", "name": "t", "namespace": "ns", "uid": "x"},
		},
		"status": map[string]any{"expectedMachines": int64(3), "currentHealthy": int64(3), "remediationsAllowed": int64(1),
			"conditions": []any{map[string]any{"type": "RemediationAllowed", "status": "True", "lastTransitionTime": "t"}}},
	})
	if out.Str("metadata", "name") != "workers" || out.Str("metadata", "namespace") != "openshift-machine-api" {
		t.Fatalf("lost the name or namespace: %v", out)
	}
	for _, k := range []string{"selector", "unhealthyConditions", "maxUnhealthy", "nodeStartupTimeout", "remediationTemplate"} {
		if _, ok := out.Map("spec")[k]; !ok {
			t.Errorf("spec.%s was dropped", k)
		}
	}
	if l := out.List("spec", "unhealthyConditions"); len(l) != 1 || l[0].Str("timeout") != "300s" {
		t.Errorf("the timeout of a condition is not kept: %v", out.Map("spec")["unhealthyConditions"])
	}
	if n, ok := out.Int("status", "expectedMachines"); !ok || n != 3 {
		t.Errorf("expectedMachines: %v", out.Map("status"))
	}
	text := strings.ToLower(jsonString(out))
	for _, bad := range []string{"annotations", "\"uid\"", "lastTransitionTime"} {
		if strings.Contains(text, strings.ToLower(bad)) {
			t.Errorf("%q survived the projection: %s", bad, text)
		}
	}
}

func TestTheTemplatesAndMaintenanceAreKeptAsTheirNamesAndTheRemediatorAndNothingTheyMightHoldSecret(t *testing.T) {
	snr := catProject(t, "selfnoderemediationtemplates.self-node-remediation.medik8s.io", snapshot.Object{
		"metadata": map[string]any{"name": "snr-template", "namespace": "openshift-workload-availability", "uid": "u", "annotations": map[string]any{"a": "b"}},
		"spec":     map[string]any{"template": map[string]any{"spec": map[string]any{"remediationStrategy": "OutOfServiceTaint"}}},
	})
	if snr.Str("spec", "template", "spec", "remediationStrategy") != "OutOfServiceTaint" || snr.Str("metadata", "name") != "snr-template" {
		t.Errorf("SNR template: %v", snr)
	}
	far := catProject(t, "fenceagentsremediationtemplates.fence-agents-remediation.medik8s.io", snapshot.Object{
		"metadata": map[string]any{"name": "far-template", "namespace": "ns", "uid": "u"},
		"spec": map[string]any{"template": map[string]any{"spec": map[string]any{"agent": "fence_ipmilan", "remediationStrategy": "OutOfServiceTaint",
			"sharedparameters": map[string]any{"--username": "admin", "--ip": "10.1.1.1"}, "sharedSecretName": "bmc-password", "nodeSecretNames": map[string]any{"n": "s"}}}},
	})
	if far.Str("spec", "template", "spec", "agent") != "fence_ipmilan" {
		t.Errorf("FAR template lost its agent: %v", far)
	}
	text := strings.ToLower(jsonString(far))
	for _, bad := range []string{"10.1.1.1", "admin", "bmc-password", "sharedparameters", "secret", "uid"} {
		if strings.Contains(text, bad) {
			t.Errorf("%q survived the projection of a fence agents template: %s", bad, text)
		}
	}
	nm := catProject(t, "nodemaintenances.nodemaintenance.medik8s.io", snapshot.Object{
		"metadata": map[string]any{"name": "maint-1", "uid": "u", "creationTimestamp": "2026-11-20T10:00:00Z"},
		"spec":     map[string]any{"nodeName": "node-2", "reason": "SECRET-REASON"},
		"status":   map[string]any{"phase": "Running", "lastError": "cannot evict pod acme/db-1", "pendingPods": []any{"acme/db-1"}, "drainProgress": int64(40)},
	})
	if nm.Str("spec", "nodeName") != "node-2" || nm.Str("status", "phase") != "Running" {
		t.Errorf("NodeMaintenance lost the node or the phase: %v", nm)
	}
	text = strings.ToLower(jsonString(nm))
	for _, bad := range []string{"secret-reason", "acme", "lasterror", "pendingpods"} {
		if strings.Contains(text, bad) {
			t.Errorf("%q survived the projection of a maintenance: %s", bad, text)
		}
	}
}
