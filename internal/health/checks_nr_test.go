package health

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The node failure checks: NR001 (is anything configured to remove a failed node's VMs from it),
// NR002 (will the VM's run strategy restart it elsewhere) and NR003 (can its disks be reached from
// another node). Each judges configuration; none says recovery will work. The healthy cluster has one
// NodeHealthCheck that selects every node and acts, and a VM with runStrategy Always.

func noCheck(w *world) { delete(w.extra, snapshot.ResNodeHealthChecks) }

func nhcObject(name, phase string, selector M) snapshot.Object {
	o := snapshot.Object{"metadata": M{"name": name}, "spec": M{"selector": selector,
		"remediationTemplate": M{"kind": "SelfNodeRemediationTemplate", "name": "snr", "namespace": "openshift-workload-availability"}}, "status": M{}}
	if phase != "" {
		o["status"].(M)["phase"] = phase
	}
	return o
}

func onlyCheck(o snapshot.Object) func(w *world) {
	return func(w *world) { w.extra[snapshot.ResNodeHealthChecks] = []snapshot.Object{o} }
}

func csvRow(operator, name, status string) M {
	return M{"kind": "ClusterServiceVersion", "operator": operator, "name": name, "namespace": "openshift-workload-availability", "status": status, "message": "the operator says so"}
}

func runStrategy(s string) func(w *world) {
	return func(w *world) {
		del(w.vm, "spec", "running")
		set(w.vm, s, "spec", "runStrategy")
	}
}

// inMessage checks the Message of the first finding alone: the sentence a person reads in the list.
func inMessage(want ...string) func(t *testing.T, f []Finding) {
	return func(t *testing.T, f []Finding) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(f[0].Message, w) {
				t.Errorf("the message %q does not say %q", f[0].Message, w)
			}
		}
	}
}

func notMentioned(not ...string) func(t *testing.T, f []Finding) {
	return func(t *testing.T, f []Finding) {
		t.Helper()
		for _, x := range f {
			text := x.Message + " " + x.Impact + " " + x.Fix
			for _, n := range not {
				if strings.Contains(text, n) {
					t.Errorf("finding says %q: %s", n, text)
				}
			}
		}
	}
}

func diskRow(vm, class, modes, volumeType string, node any) M {
	r := M{"vm": vm, "namespace": "prod", "volumeType": volumeType, "storageClass": nil, "accessModes": modes, "pvc": nil, "node": node}
	if class != "" {
		r["storageClass"] = class
		r["pvc"] = vm + "-root"
	}
	return r
}

func provisioner(class, p string) func(w *world) {
	return extra(snapshot.ResStorageClasses, snapshot.Object{"metadata": M{"name": class}, "provisioner": p})
}

var nrCases = []tcase{
	// NR001: workers no check that acts covers
	{name: "the check selects the worker and acts", id: "NR001", edit: func(w *world) {}, findings: 0},
	{name: "no NodeHealthCheck exists: the worker that runs a VM is named", id: "NR001", edit: noCheck, findings: 1,
		in: all(sev(SevWarning), objectIs("Node", "node-1"), related(1), said("node-1", "prod/web", "no NodeHealthCheck selects it"),
			// The finding says what VirtLens looked for. It does not claim that nothing else recovers the VM.
			said("may do this instead"), notMentioned("will not be restarted", "no remediation"),
			// The scoping is in the sentence a person reads in the list, not only in the impact line.
			inMessage("no NodeHealthCheck selects it", "a tool it does not read may do this instead"),
			// What the check does not model, so that an Enabled check is not read as a promise.
			said("minHealthy", "StormActive", "not modelled"))},
	{name: "the check selects other nodes only", id: "NR001", edit: onlyCheck(nhcObject("pool-a", "Enabled", M{"matchLabels": M{"pool": "a"}})), findings: 1, in: said("no NodeHealthCheck selects it")},
	{name: "a worker that runs no VM is not named", id: "NR001", edit: both(workers(2), func(w *world) {
		set(w.nodes[0], "node-1", "metadata", "labels", "kubernetes.io/hostname")
		onlyCheck(nhcObject("one", "Enabled", M{"matchLabels": M{"kubernetes.io/hostname": "node-1"}}))(w)
	}), findings: 0},
	{name: "two VMs on the uncovered worker are both named", id: "NR001", edit: both(noCheck, func(w *world) { w.addVM(w.clone("prod", "web2", nil)) }), findings: 1, in: related(2)},
	{name: "the check is disabled: the worker it selects is not covered and the check says why", id: "NR001",
		edit: onlyCheck(func() snapshot.Object {
			o := nhcObject("off", "Disabled", M{})
			o["status"].(M)["reason"] = "RemediationTemplate snr not found"
			return o
		}()), findings: 2, in: all(variantSev("disabled", SevWarning), variantSev("uncovered", SevWarning), said("RemediationTemplate snr not found", "node-1"))},
	{name: "the check is paused", id: "NR001", edit: onlyCheck(nhcObject("held", "Paused", M{})), findings: 2, in: said("paused")},
	{name: "the node health check kind is not served: the worker is named and the finding says what was looked for", id: "NR001", edit: both(noCheck,
		func(w *world) { w.missing = []string{snapshot.ResNodeHealthChecks, snapshot.ResMachineHealthChecks} }), findings: 1,
		in: all(said("not served", "NodeHealthCheck", "MachineHealthCheck"), notMentioned("no remediation"),
			inMessage("NodeHealthCheck is not served", "a tool it does not read may do this instead"))},
	{name: "cannot tell: node health checks not readable", id: "NR001", edit: both(noCheck, refuse(snapshot.ResNodeHealthChecks)), findings: 0, notice: true},
	{name: "cannot tell: a bundle that never captured node health checks", id: "NR001", edit: func(w *world) {
		noCheck(w)
		w.unread = []string{snapshot.ResNodeHealthChecks}
	}, findings: 0, notice: true},
	{name: "cannot tell: a MachineHealthCheck exists and selects Machines VirtLens does not read", id: "NR001", edit: both(noCheck,
		extra(snapshot.ResMachineHealthChecks, snapshot.Object{"metadata": M{"name": "m", "namespace": "openshift-machine-api"}})), findings: 0, notice: true},
	{name: "cannot tell: the check reports no phase", id: "NR001", edit: onlyCheck(nhcObject("quiet", "", M{})), findings: 0, notice: true},
	{name: "cannot tell: nodes not readable", id: "NR001", edit: refuse(snapshot.ResNodes), findings: 0, notice: true},
	{name: "cannot tell: instances not readable", id: "NR001", edit: refuse(snapshot.ResVMIs), findings: 0, notice: true},

	// NR001: the remediation operators' health
	{name: "Self Node Remediation is degraded", id: "NR001", edit: withTable("operators", TableOK, csvRow("Self Node Remediation", "self-node-remediation.v0.12.1", "Degraded")), findings: 1,
		in: all(variantSev("operator", SevWarning), said("self-node-remediation.v0.12.1", "the operator says so"), objectIs("ClusterServiceVersion", "self-node-remediation.v0.12.1"))},
	{name: "Node Health Check is degraded", id: "NR001", edit: withTable("operators", TableOK, csvRow("Node Health Check", "node-healthcheck-operator.v0.11.0", "Degraded")), findings: 1},
	{name: "Fence Agents Remediation is degraded", id: "NR001", edit: withTable("operators", TableOK, csvRow("Fence Agents Remediation", "fence-agents-remediation.v0.8.0", "Degraded")), findings: 1},
	{name: "the remediation operators are available", id: "NR001", edit: withTable("operators", TableOK, csvRow("Self Node Remediation", "self-node-remediation.v0.12.1", "Available")), findings: 0},
	{name: "an operator that is still installing is not a finding", id: "NR001", edit: withTable("operators", TableOK, csvRow("Self Node Remediation", "self-node-remediation.v0.12.1", "Progressing")), findings: 0},
	{name: "Node Maintenance degraded is about drains, not node failure", id: "NR001", edit: withTable("operators", TableOK, csvRow("Node Maintenance", "node-maintenance-operator.v5.6.1", "Degraded")), findings: 0},
	{name: "another operator degraded is PL001's", id: "NR001", edit: withTable("operators", TableOK, csvRow("OpenShift Virtualization", "kubevirt-hyperconverged-operator.v4.21.17", "Degraded")), findings: 0},
	{name: "cannot tell: operators table not readable", id: "NR001", edit: refusedTable("operators"), findings: 0, notice: true},

	// NR002: the run strategy
	{name: "Manual: the VM is not restarted elsewhere", id: "NR002", edit: runStrategy("Manual"), findings: 1,
		in: all(sev(SevInfo), related(1), said("Manual", "prod/web", "not expected to be restarted", "documentation", "not seen on a cluster"),
			notMentioned("will not recover", "even after the node is removed"))},
	{name: "Once", id: "NR002", edit: runStrategy("Once"), findings: 1, in: said("Once", "not expected to be restarted", "documentation")},
	{name: "Manual and the instance failed: it is not running, so it has nothing to be restarted from", id: "NR002", edit: both(runStrategy("Manual"), func(w *world) { set(w.vmi, "Failed", "status", "phase") }), findings: 0},
	{name: "Always", id: "NR002", edit: func(w *world) {}, findings: 0},
	{name: "RerunOnFailure", id: "NR002", edit: runStrategy("RerunOnFailure"), findings: 0},
	{name: "Manual but the VM is stopped", id: "NR002", edit: both(runStrategy("Manual"), stoppedVM), findings: 0},
	{name: "the old running flag, true, is Always", id: "NR002", edit: func(w *world) {
		del(w.vm, "spec", "runStrategy")
		set(w.vm, true, "spec", "running")
	}, findings: 0},
	{name: "the last recorded strategy is used when the spec sets none", id: "NR002", edit: func(w *world) {
		del(w.vm, "spec", "runStrategy")
		set(w.vm, "Manual", "status", "runStrategy")
	}, findings: 1},
	{name: "one finding for each strategy", id: "NR002", edit: both(runStrategy("Manual"), func(w *world) {
		w.addVM(w.clone("prod", "web2", func(vm, vmi map[string]any) { set(vm, "Once", "spec", "runStrategy") }))
	}), findings: 2},
	{name: "cannot tell: a strategy VirtLens does not know", id: "NR002", edit: runStrategy("WaitAsReceiver"), findings: 0, notice: true},
	{name: "cannot tell: the VM says nothing about its strategy", id: "NR002", edit: func(w *world) { del(w.vm, "spec", "runStrategy") }, findings: 0, notice: true},
	{name: "cannot tell: VMs not readable", id: "NR002", edit: refuse(snapshot.ResVMs), findings: 0, notice: true},

	// NR003: disks that exist on one node only
	{name: "a claim on a class with no provisioner (local volumes)", id: "NR003", edit: both(provisioner("local", "kubernetes.io/no-provisioner"),
		withTable("disks", TableOK, diskRow("web", "local", "ReadWriteOnce", "persistentVolumeClaim", "node-1"))), findings: 1,
		in: all(sev(SevWarning), related(1), said("prod/web", "local", "may exist only on one node", "restore", "NFS or iSCSI"),
			// A class with no provisioner also holds volumes made by hand that every node can reach.
			notMentioned("a disk on storage that exists only on one node"))},
	{name: "a claim on the hostpath provisioner", id: "NR003", edit: both(provisioner("hpp", "kubevirt.io.hostpath-provisioner"),
		withTable("disks", TableOK, diskRow("web", "hpp", "ReadWriteOnce", "dataVolume", "node-1"))), findings: 1,
		in: all(said("exists only on one node"), notMentioned("may exist"))},
	{name: "a claim on LVM storage and one with no provisioner say each its own wording", id: "NR003", edit: both(provisioner("lvms", "topolvm.io"), provisioner("local", "kubernetes.io/no-provisioner"),
		withTable("disks", TableOK, diskRow("web", "lvms", "ReadWriteOnce", "persistentVolumeClaim", "node-1"), diskRow("db", "local", "ReadWriteOnce", "persistentVolumeClaim", "node-1"))), findings: 1,
		in: all(said("prod/web (class lvms)", "prod/db (class local)", "exists only on one node", "may exist only on one node"), related(2))},
	{name: "a claim on LVM storage", id: "NR003", edit: both(provisioner("lvms", "topolvm.io"),
		withTable("disks", TableOK, diskRow("web", "lvms", "ReadWriteOnce", "persistentVolumeClaim", "node-1"))), findings: 1},
	{name: "a host disk", id: "NR003", edit: withTable("disks", TableOK, diskRow("web", "", "", "hostDisk", "node-1")), findings: 1, in: said("host disk")},
	{name: "a replicated block class that grants ReadWriteMany", id: "NR003", edit: both(extra(snapshot.ResStorageClasses, cephClass("rbd-virt", "pool")),
		withTable("disks", TableOK, diskRow("web", "rbd-virt", "ReadWriteMany", "persistentVolumeClaim", "node-1"))), findings: 0},
	{name: "local storage, but the VM is stopped", id: "NR003", edit: both(provisioner("local", "kubernetes.io/no-provisioner"),
		withTable("disks", TableOK, diskRow("web", "local", "ReadWriteOnce", "persistentVolumeClaim", nil))), findings: 0},
	{name: "a disk with no claim is not storage that moves or stays", id: "NR003", edit: withTable("disks", TableOK, diskRow("web", "", "", "containerDisk", "node-1")), findings: 0},
	{name: "cannot tell: a ReadWriteOnce Ceph block volume depends on fencing VirtLens does not read", id: "NR003", edit: both(extra(snapshot.ResStorageClasses, cephClass("rbd", "pool")),
		withTable("disks", TableOK, diskRow("web", "rbd", "ReadWriteOnce", "persistentVolumeClaim", "node-1"))), findings: 0, notice: true},
	{name: "a Ceph block volume that grants ReadWriteOnce and ReadWriteMany can be attached on two nodes", id: "NR003", edit: both(extra(snapshot.ResStorageClasses, cephClass("rbd", "pool")),
		withTable("disks", TableOK, diskRow("web", "rbd", "ReadWriteOnce, ReadWriteMany", "persistentVolumeClaim", "node-1"))), findings: 0},
	{name: "cannot tell: a ReadWriteOncePod Ceph block volume is single-node too", id: "NR003", edit: both(extra(snapshot.ResStorageClasses, cephClass("rbd", "pool")),
		withTable("disks", TableOK, diskRow("web", "rbd", "ReadWriteOncePod", "persistentVolumeClaim", "node-1"))), findings: 0, notice: true},
	{name: "cannot tell: a Ceph block volume whose access modes are not known", id: "NR003", edit: both(extra(snapshot.ResStorageClasses, cephClass("rbd", "pool")),
		withTable("disks", TableOK, diskRow("web", "rbd", "", "persistentVolumeClaim", "node-1"))), findings: 0, notice: true},
	{name: "cannot tell: the class of a claim is not known", id: "NR003", edit: withTable("disks", TableOK, M{"vm": "web", "namespace": "prod", "volumeType": "persistentVolumeClaim", "storageClass": nil, "pvc": "web-root", "node": "node-1"}), findings: 0, notice: true},
	{name: "cannot tell: the class is not among the classes read", id: "NR003", edit: withTable("disks", TableOK, diskRow("web", "ghost", "ReadWriteOnce", "persistentVolumeClaim", "node-1")), findings: 0, notice: true},
	{name: "cannot tell: disks table not readable", id: "NR003", edit: refusedTable("disks"), findings: 0, notice: true},
	{name: "cannot tell: storage classes not readable", id: "NR003", edit: both(withTable("disks", TableOK, diskRow("web", "local", "ReadWriteOnce", "persistentVolumeClaim", "node-1")), refuse(snapshot.ResStorageClasses)), findings: 0, notice: true},
}

func TestTheNodeFailureChecks(t *testing.T) { runT22(t, nrCases) }

func TestEveryNodeFailureFindingLinksAPageOfTheRegistry(t *testing.T) {
	known := map[string]bool{}
	for _, d := range docs {
		known[d.url] = true
	}
	for _, c := range nrCases {
		fakeTables = map[string]Table{}
		old := TableSource
		TableSource = func(_ *snapshot.Snapshot, id string) Table { return fakeTables[id] }
		w := healthy()
		c.edit(w)
		for _, f := range Run(w.snap()).Findings {
			if !known[f.DocURL] {
				t.Errorf("%s links %q, which is not in the registry", f.CheckID, f.DocURL)
			}
		}
		TableSource = old
	}
}

func TestTheNodeFailureChecksAreRegisteredWithTheirKindsAndNeeds(t *testing.T) {
	have := map[string]Check{}
	for _, c := range Checks() {
		have[c.ID] = c
	}
	for id, kind := range map[string]string{"NR001": KindNode, "NR002": KindVM, "NR003": KindVM} {
		c, ok := have[id]
		switch {
		case !ok:
			t.Errorf("%s is not registered", id)
		case c.Title == "" || c.Kind != kind || c.Run == nil || len(c.Needs) == 0:
			t.Errorf("%s: %+v", id, c)
		case docURL(id) == "":
			t.Errorf("%s has no documentation link", id)
		}
	}
}

func TestTheRunStrategyOfAVMFromTheOldRunningFlagTheSpecAndTheRecordedOne(t *testing.T) {
	for _, tc := range []struct {
		name  string
		vm    snapshot.Object
		want  string
		known bool
	}{
		{"the spec's strategy wins over the recorded one", snapshot.Object{"spec": M{"runStrategy": "Manual"}, "status": M{"runStrategy": "Always"}}, "Manual", true},
		{"running true is Always", snapshot.Object{"spec": M{"running": true}}, "Always", true},
		{"running false is Halted", snapshot.Object{"spec": M{"running": false}}, "Halted", true},
		{"the recorded strategy when the spec has neither", snapshot.Object{"status": M{"runStrategy": "Once"}}, "Once", true},
		{"nothing says", snapshot.Object{"spec": M{}}, "", false},
	} {
		got, known := runStrategyOf(tc.vm)
		if got != tc.want || known != tc.known {
			t.Errorf("%s: %q, %v; want %q, %v", tc.name, got, known, tc.want, tc.known)
		}
	}
}
