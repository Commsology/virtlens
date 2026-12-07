package tables_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/tables"
)

// The ids are written out, so a misspelt plural or group fails.
const (
	rNHC = "nodehealthchecks.remediation.medik8s.io"
	rMHC = "machinehealthchecks.machine.openshift.io"
	rSNR = "selfnoderemediationtemplates.self-node-remediation.medik8s.io"
	rFAR = "fenceagentsremediationtemplates.fence-agents-remediation.medik8s.io"
	rNM  = "nodemaintenances.nodemaintenance.medik8s.io"
)

var remediationKinds = []string{rNHC, rSNR, rFAR, rNM}

func nhcJSON(name, phase, reason string) string {
	s := `{"metadata":{"name":"` + name + `"},"spec":{"selector":{}},"status":{`
	if phase != "" {
		s += `"phase":"` + phase + `"`
	}
	if reason != "" {
		if phase != "" {
			s += ","
		}
		s += `"reason":"` + reason + `"`
	}
	return s + `}}`
}

func TestTheFourRemediationOperatorsAreRowsWithTheirVersionFromTheirCSVAndTheirHealthFromWhatTheyReport(t *testing.T) {
	rows := catSnap{of: map[string][]string{
		rNHC: {nhcJSON("workers", "Enabled", ""), nhcJSON("busy", "Remediating", ""),
			`{"metadata":{"name":"off"},"status":{"phase":"Disabled","reason":"RemediationTemplate not found","conditions":[{"type":"Disabled","status":"True","reason":"RemediationTemplateNotFound","message":"template snr not found in ns"}]}}`,
			nhcJSON("held", "Paused", "paused by the upgrade manager"),
			nhcJSON("quiet", "", "")},
		rSNR: {`{"metadata":{"name":"snr-template","namespace":"openshift-workload-availability"}}`},
		rFAR: {`{"metadata":{"name":"far-template","namespace":"openshift-workload-availability"}}`},
		rNM:  {`{"metadata":{"name":"drain-1"}}`},
		cCSVs: {olmCSV("node-healthcheck-operator.v0.11.0", "openshift-workload-availability", "0.11.0", "Succeeded"),
			olmCSV("self-node-remediation.v0.12.1", "openshift-workload-availability", "0.12.1", "Failed"),
			olmCSV("fence-agents-remediation.v0.8.0", "openshift-workload-availability", "0.8.0", "Succeeded"),
			olmCSV("node-maintenance-operator.v5.6.1", "openshift-operators", "5.6.1", "Installing")},
	}, missing: []string{rMHC}}.rows(t, "operators")
	catWant(t, "operators", rows, map[string]map[string]tables.Cell{
		"Operator/NodeHealthCheck/workers": {"operator": "Node Health Check", "kind": "NodeHealthCheck", "installed": "Installed", "version": "0.11.0", "status": "Available", "csv": "node-healthcheck-operator.v0.11.0", "namespace": nil},
		// A disabled check does not act, whatever the operator's own pods say: the row is degraded with the operator's reason.
		"Operator/NodeHealthCheck/off":   {"status": "Degraded", "message": "template snr not found in ns"},
		"Operator/NodeHealthCheck/held":  {"status": "Degraded", "message": "paused by the upgrade manager"},
		"Operator/NodeHealthCheck/quiet": {"status": nil, "message": nil},
		// A check that is remediating a node is acting.
		"Operator/NodeHealthCheck/busy": {"status": "Available", "message": nil},
		"Operator/SelfNodeRemediationTemplate/openshift-workload-availability/snr-template":    {"operator": "Self Node Remediation", "kind": "SelfNodeRemediationTemplate", "installed": "Installed", "version": "0.12.1", "status": nil},
		"Operator/FenceAgentsRemediationTemplate/openshift-workload-availability/far-template": {"operator": "Fence Agents Remediation", "version": "0.8.0", "status": nil},
		"Operator/NodeMaintenance/drain-1":                                                     {"operator": "Node Maintenance", "kind": "NodeMaintenance", "version": "5.6.1", "status": nil},
		// The version and the health of each operator are on its own ClusterServiceVersion row, which names the product.
		"CSV/openshift-workload-availability/node-healthcheck-operator.v0.11.0": {"operator": "Node Health Check", "version": "0.11.0", "status": "Available"},
		"CSV/openshift-workload-availability/self-node-remediation.v0.12.1":     {"operator": "Self Node Remediation", "version": "0.12.1", "status": "Degraded", "phase": "Failed"},
		"CSV/openshift-workload-availability/fence-agents-remediation.v0.8.0":   {"operator": "Fence Agents Remediation", "status": "Available"},
		"CSV/openshift-operators/node-maintenance-operator.v5.6.1":              {"operator": "Node Maintenance", "status": "Progressing"},
	})
}

func TestARemediationKindThatIsNotServedIsNotInstalledAndOneWithNoObjectHasNoInstance(t *testing.T) {
	rows := catSnap{missing: []string{rNHC, rMHC, rSNR}, of: map[string][]string{rFAR: nil}}.rows(t, "operators")
	catWant(t, "operators", rows, map[string]map[string]tables.Cell{
		"Operator/NodeHealthCheck":                {"installed": "Not installed", "status": nil, "version": nil},
		"Operator/SelfNodeRemediationTemplate":    {"installed": "Not installed"},
		"Operator/FenceAgentsRemediationTemplate": {"installed": "No instance"},
	})
}

// A bundle made before VirtLens read the kind lists nothing for it, which says nothing about the cluster.
func TestARemediationKindAnOlderBundleNeverCapturedIsNotKnownNotNoInstance(t *testing.T) {
	s := catSnap{}.snapshot(t)
	s.Unread = []string{rNHC, rSNR}
	var got map[string]tables.Cell
	for _, r := range catTable(t, "operators").Rows(s) {
		if r.ID == "Operator/NodeHealthCheck" {
			got = r.Cells
		}
	}
	if got == nil || got["installed"] != nil || got["status"] != nil {
		t.Errorf("an unread kind: %v", got)
	}
}

func TestTheOperatorsTableHasARowForEveryComponentIncludingTheRemediationOnes(t *testing.T) {
	rows := catSnap{missing: append(append([]string{}, allOperatorKinds...), append(remediationKinds, cCSVs)...)}.rows(t, "operators")
	if len(rows) != 14 {
		t.Fatalf("%d rows on a cluster with none of them: %v", len(rows), rows)
	}
}
