package tables_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

const (
	oHCO = "hyperconvergeds.hco.kubevirt.io"
	oKV  = "kubevirts.kubevirt.io"
	oCDI = "cdis.cdi.kubevirt.io"
)

func olmCSV(name, ns, version, phase string) string {
	return `{"metadata":{"name":"` + name + `","namespace":"` + ns + `"},"spec":{"displayName":"x","version":"` + version + `"},
	  "status":{"phase":"` + phase + `","reason":"R","message":"the message","conditions":[{"phase":"Installing","reason":"InstallWaiting","message":"waiting"},{"phase":"` + phase + `","reason":"InstallSucceeded","message":"the message"}]}}`
}

var allOperatorKinds = []string{oHCO, oKV, oCDI, "ssps.ssp.kubevirt.io", "networkaddonsconfigs.networkaddonsoperator.network.kubevirt.io",
	"hostpathprovisioners.hostpathprovisioner.kubevirt.io", "forkliftcontrollers.forklift.konveyor.io", "dataprotectionapplications.oadp.openshift.io",
	"nmstates.nmstate.io", "kubedeschedulers.operator.openshift.io"}

func TestEachOperatorIsARowWithItsVersionFromItsCSVAndItsHealthFromItsConditions(t *testing.T) {
	rows := catSnap{of: map[string][]string{
		oHCO: {`{"metadata":{"name":"kubevirt-hyperconverged","namespace":"openshift-cnv"},"status":{"versions":[{"name":"operator","version":"4.21.16"}],
		  "conditions":[{"type":"Available","status":"True","message":"Reconcile completed successfully"},{"type":"Progressing","status":"False"},{"type":"Degraded","status":"False"},{"type":"Upgradeable","status":"True"}]}}`},
		oKV: {`{"metadata":{"name":"kubevirt-kubevirt-hyperconverged","namespace":"openshift-cnv"},"status":{"phase":"Deployed","observedKubeVirtVersion":"v1.7.0",
		  "conditions":[{"type":"Available","status":"True"},{"type":"Progressing","status":"True","message":"updating 10.1.2.3"},{"type":"Degraded","status":"False"}]}}`},
		oCDI: {`{"metadata":{"name":"cdi-kubevirt-hyperconverged"},"status":{"phase":"Deployed","observedVersion":"v1.64.0",
		  "conditions":[{"type":"Available","status":"False","message":"no replicas"},{"type":"Degraded","status":"True","message":"cdi-deployment is degraded"}]}}`},
		"ssps.ssp.kubevirt.io":                     {`{"metadata":{"name":"ssp-kubevirt-hyperconverged","namespace":"openshift-cnv"},"status":{"conditions":[{"type":"Available","status":"False"},{"type":"Progressing","status":"False"}]}}`},
		"forkliftcontrollers.forklift.konveyor.io": {`{"metadata":{"name":"forklift-controller","namespace":"openshift-mtv"},"status":{"conditions":[{"type":"Running","status":"True"},{"type":"Successful","status":"True"}]}}`},
		"kubedeschedulers.operator.openshift.io":   {`{"metadata":{"name":"cluster","namespace":"openshift-kube-descheduler-operator"},"status":{"conditions":[{"type":"TargetConfigControllerDegraded","status":"True","message":"x"},{"type":"Available","status":"True"}]}}`},
		cCSVs: {olmCSV("kubevirt-hyperconverged-operator.v4.21.17", "openshift-cnv", "4.21.17", "Succeeded"), olmCSV("mtv-operator.v2.10.1", "openshift-mtv", "2.10.1", "Succeeded"),
			olmCSV("kubevirt-hyperconverged-operator.v4.21.16", "openshift-cnv", "4.21.16", "Replacing"), olmCSV("odf-operator.v4.21.0", "openshift-storage", "4.21.0", "Failed"), olmCSV("other.v1", "openshift-operators", "1.0", "Installing")},
	},
		missing: []string{"dataprotectionapplications.oadp.openshift.io"},
	}.rows(t, "operators")
	catWant(t, "operators", rows, map[string]map[string]tables.Cell{
		// Version from the CSV that is Succeeded, not the older one still being replaced, and not the 4.21.16 the object itself reports.
		"Operator/HyperConverged/openshift-cnv/kubevirt-hyperconverged": {"operator": "OpenShift Virtualization", "kind": "HyperConverged", "name": "kubevirt-hyperconverged", "namespace": "openshift-cnv",
			"installed": "Installed", "version": "4.21.17", "phase": nil, "status": "Available", "conditions": "Available=True, Progressing=False, Degraded=False, Upgradeable=True",
			"csv": "kubevirt-hyperconverged-operator.v4.21.17", "message": nil},
		// KubeVirt, CDI and SSP come from the same CSV as HyperConverged.
		"Operator/KubeVirt/openshift-cnv/kubevirt-kubevirt-hyperconverged": {"operator": "OpenShift Virtualization", "version": "4.21.17", "phase": "Deployed", "status": "Progressing", "message": "updating [address]", "csv": "kubevirt-hyperconverged-operator.v4.21.17"},
		// Degraded wins over available being false, and its message is the one shown.
		"Operator/CDI/cdi-kubevirt-hyperconverged":               {"namespace": nil, "version": "4.21.17", "status": "Degraded", "message": "cdi-deployment is degraded"},
		"Operator/SSP/openshift-cnv/ssp-kubevirt-hyperconverged": {"status": "Unavailable", "version": "4.21.17"},
		// ForkliftController's conditions are the Ansible operator's: running and successful say nothing about Available.
		"Operator/ForkliftController/openshift-mtv/forklift-controller": {"operator": "Migration Toolkit for Virtualization", "installed": "Installed", "version": "2.10.1", "status": nil, "conditions": "Running=True, Successful=True", "csv": "mtv-operator.v2.10.1"},
		// Kinds the cluster does not serve are rows that say so.
		"Operator/DataProtectionApplication": {"kind": "DataProtectionApplication", "installed": "Not installed", "version": nil, "status": nil, "name": nil, "namespace": nil},
		// KubeDescheduler's conditions are not the shared ones, so even an Available one gives no status.
		"Operator/Descheduler/openshift-kube-descheduler-operator/cluster": {"installed": "Installed", "status": nil, "message": nil},
		// Served and read, with no object: the CRD is there and nothing is configured.
		"Operator/NMState":             {"installed": "No instance"},
		"Operator/HostPathProvisioner": {"installed": "No instance"},
		"Operator/NetworkAddonsConfig": {"installed": "No instance"},
		// Every ClusterServiceVersion is a row of its own, with OLM's phase and the last thing it said.
		"CSV/openshift-storage/odf-operator.v4.21.0": {"operator": nil, "kind": "ClusterServiceVersion", "name": "odf-operator.v4.21.0", "namespace": "openshift-storage", "installed": "Installed",
			"version": "4.21.0", "phase": "Failed", "status": "Degraded", "message": "the message", "conditions": "Failed (InstallSucceeded)"},
		"CSV/openshift-cnv/kubevirt-hyperconverged-operator.v4.21.16": {"operator": "OpenShift Virtualization", "phase": "Replacing", "status": "Progressing", "version": "4.21.16"},
		"CSV/openshift-operators/other.v1":                            {"phase": "Installing", "status": "Progressing"},
		"CSV/openshift-cnv/kubevirt-hyperconverged-operator.v4.21.17": {"phase": "Succeeded", "status": "Available"},
	})
}

func TestAnOperatorsKindTheUserMayNotListIsNotKnownNotMissing(t *testing.T) {
	s := catSnap{scope: refusedAll(oHCO, cCSVs), of: map[string][]string{
		oKV: {`{"metadata":{"name":"kv","namespace":"openshift-cnv"},"status":{"observedKubeVirtVersion":"v1.7.0","conditions":[{"type":"Available","status":"True"}]}}`}}}
	rows := s.rows(t, "operators")
	catWant(t, "operators", rows, map[string]map[string]tables.Cell{
		"Operator/HyperConverged": {"installed": nil, "version": nil, "status": nil},
		// Without the CSV the version is what the object itself reports.
		"Operator/KubeVirt/openshift-cnv/kv": {"installed": "Installed", "version": "v1.7.0", "csv": nil, "status": "Available"},
	})
	for id := range rows {
		if len(id) > 4 && id[:4] == "CSV/" {
			t.Errorf("a CSV row %s when the CSVs were refused", id)
		}
	}
}

func TestTheOperatorsTableHasARowForEveryComponentOfTheCatalogueEvenOnABareCluster(t *testing.T) {
	rows := catSnap{missing: append(slices.Clone(allOperatorKinds), cCSVs)}.rows(t, "operators")
	// Ten components, and the four node failure operators (T50), whose kinds are not in this list.
	if len(rows) != 14 {
		t.Fatalf("%d rows on a cluster with none of them: %v", len(rows), rows)
	}
	for id, c := range rows {
		if strings.HasPrefix(id, "Operator/NodeHealthCheck") || strings.HasPrefix(id, "Operator/SelfNode") || strings.HasPrefix(id, "Operator/FenceAgents") || strings.HasPrefix(id, "Operator/NodeMaintenance") {
			continue // these four kinds are served here and empty: "No instance"
		}
		if c["installed"] != "Not installed" || c["version"] != nil || c["status"] != nil {
			t.Errorf("%s: %v", id, c)
		}
	}
	if st := (catSnap{missing: allOperatorKinds}).state(t, "operators"); st.Kind != tables.StateOK {
		t.Errorf("the table always shows its rows: %+v", st)
	}
}

func TestTheOperatorsTableDefinesItsColumns(t *testing.T) {
	want := []string{"operator", "kind", "name", "namespace", "installed", "version", "phase", "status", "conditions", "message", "csv", "console"}
	if got := catColumns(t, "operators"); !slices.Equal(got, want) {
		t.Errorf("columns %v, want %v", got, want)
	}
	if tbl := catTable(t, "operators"); tbl.Title != "Platform operators" {
		t.Errorf("title %q", tbl.Title)
	}
}

func refusedAll(ids ...string) snapshot.Scope {
	sc := snapshot.Scope{FullRead: true}
	for _, id := range ids {
		sc.Refusals = append(sc.Refusals, snapshot.Refusal{Resource: id, Verb: "list"})
	}
	return sc
}
