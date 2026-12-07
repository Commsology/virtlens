package health

import (
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// every check has, in this file, a case where it fires (positive), one where it
// must not (negative), and one where an input is missing: it must then say
// nothing about the VM and say in a notice that it could not tell.

type tcase struct {
	name string
	id   string
	edit func(w *world)
	// findings is how many findings of the check the case must give; notice is
	// whether a notice naming the check must be given.
	findings int
	notice   bool
	// in checks the findings further.
	in func(t *testing.T, f []Finding)
}

func refuse(resource string) func(w *world) {
	return func(w *world) {
		w.scope.Refusals = append(w.scope.Refusals, snapshot.Refusal{Resource: resource, Verb: "list", Role: "a role"})
	}
}

func secondary(vm, vmi map[string]any, network string) {
	net := L{M{"name": "default", "multus": M{"networkName": network}}}
	if vm != nil {
		set(vm, net, "spec", "template", "spec", "networks")
	}
	if vmi != nil {
		set(vmi, net, "spec", "networks")
	}
}

func sev(want Severity) func(t *testing.T, f []Finding) {
	return func(t *testing.T, f []Finding) {
		t.Helper()
		if f[0].Severity != want {
			t.Errorf("severity = %s, want %s", f[0].Severity, want)
		}
	}
}

func said(want ...string) func(t *testing.T, f []Finding) {
	return func(t *testing.T, f []Finding) {
		t.Helper()
		text := f[0].Message + " " + f[0].Impact + " " + f[0].Fix
		for _, w := range want {
			if !strings.Contains(text, w) {
				t.Errorf("finding %q does not say %q", f[0].Message, w)
			}
		}
	}
}

func prom(id string, rows ...[]string) func(w *world) {
	return func(w *world) { w.prom[id] = fakeprom.Vector(rows...) }
}

func both(fs ...func(w *world)) func(w *world) {
	return func(w *world) {
		for _, f := range fs {
			f(w)
		}
	}
}

func stoppedVM(w *world) {
	w.vmi = nil
	set(w.vm, "Stopped", "status", "printableStatus")
}

var cases = []tcase{
	// VM001
	{name: "cannot run: status ErrImagePull", id: "VM001", edit: func(w *world) { set(w.vm, "ErrImagePull", "status", "printableStatus") }, findings: 1, in: sev(SevError)},
	{name: "runs: status Running", id: "VM001", edit: func(w *world) {}, findings: 0},
	{name: "cannot tell: the cluster does not serve VMs", id: "VM001", edit: func(w *world) { w.missing = []string{snapshot.ResVMs} }, findings: 0, notice: true},

	// VM002
	{name: "not ready for 10 minutes", id: "VM002", edit: func(w *world) {
		set(w.vmi, L{M{"type": "Ready", "status": "False", "lastTransitionTime": ago(10 * time.Minute)}}, "status", "conditions")
	}, findings: 1, in: sev(SevError)},
	{name: "not ready for 2 minutes", id: "VM002", edit: func(w *world) {
		set(w.vmi, L{M{"type": "Ready", "status": "False", "lastTransitionTime": ago(2 * time.Minute)}}, "status", "conditions")
	}, findings: 0},
	{name: "cannot tell: not ready with no time", id: "VM002", edit: func(w *world) {
		set(w.vmi, L{M{"type": "Ready", "status": "False"}}, "status", "conditions")
	}, findings: 0, notice: true},

	// VM003
	{name: "instance failed", id: "VM003", edit: func(w *world) { set(w.vmi, "Failed", "status", "phase") }, findings: 1, in: sev(SevError)},
	{name: "instance failed and the launcher container was OOMKilled", id: "VM003", edit: both(
		func(w *world) { set(w.vmi, "Failed", "status", "phase") }, launcherPod("OOMKilled", "")), findings: 1, in: said("memory was too low")},
	{name: "instance running", id: "VM003", edit: func(w *world) {}, findings: 0},
	{name: "cannot tell: instances not readable", id: "VM003", edit: refuse(snapshot.ResVMIs), findings: 0, notice: true},

	// VM004
	{name: "not migratable with LiveMigrate", id: "VM004", edit: func(w *world) {
		set(w.vmi, L{M{"type": "LiveMigratable", "status": "False", "message": "disk is ReadWriteOnce"}}, "status", "conditions")
	}, findings: 1, in: said("ReadWriteOnce")},
	{name: "not migratable but LiveMigrateIfPossible", id: "VM004", edit: func(w *world) {
		set(w.vmi, L{M{"type": "LiveMigratable", "status": "False"}}, "status", "conditions")
		set(w.vmi, "LiveMigrateIfPossible", "spec", "evictionStrategy")
	}, findings: 0},
	{name: "cannot tell: instances not readable", id: "VM004", edit: refuse(snapshot.ResVMIs), findings: 0, notice: true},

	// VM005
	{name: "strategy None on the instance", id: "VM005", edit: func(w *world) { set(w.vmi, "None", "spec", "evictionStrategy") }, findings: 1, in: sev(SevWarning)},
	{name: "stopped VM, cluster default None", id: "VM005", edit: both(stoppedVM, func(w *world) {
		w.extra[snapshot.ResKubeVirt] = []snapshot.Object{{"metadata": M{"name": "kv"}, "spec": M{"configuration": M{"evictionStrategy": "None"}}}}
	}), findings: 1, in: said("None")},
	{name: "stopped VM, cluster default LiveMigrate", id: "VM005", edit: stoppedVM, findings: 0},
	{name: "strategy LiveMigrate", id: "VM005", edit: func(w *world) {}, findings: 0},
	{name: "cannot tell: stopped VM, cluster default not read", id: "VM005", edit: both(stoppedVM, func(w *world) { delete(w.extra, snapshot.ResKubeVirt) }), findings: 0, notice: true},
	{name: "cannot tell: stopped VM, the KubeVirt object sets no default", id: "VM005", edit: both(stoppedVM, func(w *world) {
		w.extra[snapshot.ResKubeVirt] = []snapshot.Object{{"metadata": M{"name": "kv"}, "spec": M{"configuration": M{}}}}
	}), findings: 0, notice: true},

	// VM006
	{name: "2 vCPUs on a 1 core node", id: "VM006", edit: func(w *world) { w.nodes[0]["status"] = M{"allocatable": M{"cpu": "1"}} }, findings: 1, in: said("2 vCPUs", "1 cores")},
	{name: "2 vCPUs on an 8 core node", id: "VM006", edit: func(w *world) {}, findings: 0},
	{name: "cannot tell: nodes not readable", id: "VM006", edit: refuse(snapshot.ResNodes), findings: 0, notice: true},

	// VM007
	{name: "configured 4, running 2", id: "VM007", edit: func(w *world) {
		set(w.vm, 4, "spec", "template", "spec", "domain", "cpu", "cores")
	}, findings: 1, in: said("has not been applied")},
	{name: "configured sockets above the ceiling", id: "VM007", edit: func(w *world) {
		set(w.vm, M{"sockets": 8, "cores": 1, "threads": 1, "maxSockets": 4}, "spec", "template", "spec", "domain", "cpu")
	}, findings: 1, in: said("most the VM allows is 4")},
	{name: "configured equals running", id: "VM007", edit: func(w *world) {}, findings: 0},
	{name: "cannot tell: instances not readable", id: "VM007", edit: refuse(snapshot.ResVMIs), findings: 0, notice: true},

	// VM008
	{name: "6 percent", id: "VM008", edit: prom("m2-cpu-ready", []string{"namespace", "prod", "name", "web", "6"}), findings: 1, in: sev(SevWarning)},
	{name: "12 percent", id: "VM008", edit: prom("m2-cpu-ready", []string{"namespace", "prod", "name", "web", "12"}), findings: 1, in: sev(SevError)},
	{name: "exactly 5 percent", id: "VM008", edit: prom("m2-cpu-ready", []string{"namespace", "prod", "name", "web", "5"}), findings: 0},
	{name: "12 percent but dedicated CPUs", id: "VM008", edit: both(prom("m2-cpu-ready", []string{"namespace", "prod", "name", "web", "12"}),
		func(w *world) { set(w.vmi, true, "spec", "domain", "cpu", "dedicatedCpuPlacement") }), findings: 0},
	{name: "1.5 percent", id: "VM008", edit: func(w *world) {}, findings: 0},
	{name: "cannot tell: no metrics", id: "VM008", edit: func(w *world) { w.nosamp = true }, findings: 0, notice: true},
	{name: "cannot tell: no figure for the VM", id: "VM008", edit: prom("m2-cpu-ready", []string{"namespace", "prod", "name", "other", "12"}), findings: 0, notice: true},

	// VM009
	{name: "two running VMs, one MAC", id: "VM009", edit: func(w *world) {
		w.addVM(w.clone("prod", "web2", nil))
	}, findings: 1, in: said("running VMs")},
	{name: "pinned in two stopped VMs", id: "VM009", edit: func(w *world) {
		stoppedVM(w)
		vm, _ := w.clone("prod", "web2", nil)
		w.addVM(vm, nil)
	}, findings: 1, in: said("pinned in the specs")},
	{name: "running MAC pinned in another VM", id: "VM009", edit: func(w *world) {
		vm, _ := w.clone("prod", "web2", func(vm, vmi map[string]any) { set(vm, "Stopped", "status", "printableStatus") })
		w.addVM(vm, nil)
		del(w.vm, "spec", "template", "spec", "domain", "devices", "interfaces")
	}, findings: 1, in: said("running VM and pinned")},
	{name: "different MACs", id: "VM009", edit: func(w *world) {
		vm, vmi := w.clone("prod", "web2", func(vm, vmi map[string]any) {
			set(vm, L{M{"name": "default", "macAddress": "02:00:00:00:00:02"}}, "spec", "template", "spec", "domain", "devices", "interfaces")
			set(vmi, L{M{"name": "default", "mac": "02:00:00:00:00:02"}}, "status", "interfaces")
			set(vmi, L{M{"name": "default", "macAddress": "02:00:00:00:00:02"}}, "spec", "domain", "devices", "interfaces")
		})
		w.addVM(vm, vmi)
	}, findings: 0},
	{name: "cannot tell: VMs not readable", id: "VM009", edit: refuse(snapshot.ResVMs), findings: 0, notice: true},

	// VM010
	{name: "one address on one secondary network", id: "VM010", edit: func(w *world) {
		secondary(w.vm, w.vmi, "vlan10")
		vm, vmi := w.clone("prod", "web2", func(vm, vmi map[string]any) { secondary(vm, vmi, "vlan10") })
		w.addVM(vm, vmi)
	}, findings: 1, in: said("10.0.0.5")},
	{name: "one address on two different networks", id: "VM010", edit: func(w *world) {
		secondary(w.vm, w.vmi, "vlan10")
		vm, vmi := w.clone("prod", "web2", func(vm, vmi map[string]any) { secondary(vm, vmi, "vlan20") })
		w.addVM(vm, vmi)
	}, findings: 0},
	{name: "one address on the pod network", id: "VM010", edit: func(w *world) {
		w.addVM(w.clone("prod", "web2", nil))
	}, findings: 0},
	{name: "cannot tell: instances not readable", id: "VM010", edit: refuse(snapshot.ResVMIs), findings: 0, notice: true},

	// VM011
	{name: "Windows without enlightenments", id: "VM011", edit: func(w *world) {
		set(w.vmi, M{"id": "mswindows", "name": "Microsoft Windows"}, "status", "guestOSInfo")
		w.addVM(w.clone("prod", "win2", func(vm, vmi map[string]any) {
			set(vmi, M{"id": "mswindows", "name": "Microsoft Windows"}, "status", "guestOSInfo")
		}))
	}, findings: 1, in: said("2 VMs", "prod/web")},
	{name: "Windows with enlightenments", id: "VM011", edit: func(w *world) {
		set(w.vmi, M{"id": "mswindows", "name": "Microsoft Windows"}, "status", "guestOSInfo")
		set(w.vmi, M{"relaxed": M{}}, "spec", "domain", "features", "hyperv")
	}, findings: 0},
	{name: "Linux without enlightenments", id: "VM011", edit: func(w *world) {}, findings: 0},
	{name: "cannot tell: preference of a stopped Windows VM not readable", id: "VM011", edit: func(w *world) {
		stoppedVM(w)
		set(w.vm, "windows.2k22", "spec", "preference", "name")
		set(w.vm, "windows2k22", "spec", "template", "metadata", "annotations", "vm.kubevirt.io/os")
	}, findings: 0, notice: true},

	// VM012
	{name: "tuning: disk bus", id: "VM012", edit: func(w *world) {
		set(w.vmi, L{M{"name": "root", "disk": M{"bus": "sata"}}}, "spec", "domain", "devices", "disks")
	}, findings: 1, in: said("disk bus")},
	{name: "tuning: NIC model", id: "VM012", edit: func(w *world) {
		set(w.vmi, L{M{"name": "default", "model": "e1000"}}, "spec", "domain", "devices", "interfaces")
	}, findings: 1, in: said("network card model")},
	{name: "tuning: no virtio-rng on Linux", id: "VM012", edit: func(w *world) { del(w.vmi, "spec", "domain", "devices", "rng") }, findings: 1, in: said("random number")},
	{name: "tuning: no virtio-rng on Windows is fine", id: "VM012", edit: func(w *world) {
		del(w.vmi, "spec", "domain", "devices", "rng")
		set(w.vmi, M{"id": "mswindows", "name": "Microsoft Windows"}, "status", "guestOSInfo")
	}, findings: 0},
	{name: "cannot tell: no virtio-rng, but the guest OS is not known", id: "VM012", edit: func(w *world) {
		del(w.vmi, "spec", "domain", "devices", "rng")
		set(w.vmi, M{}, "status", "guestOSInfo")
		del(w.vm, "spec", "template", "metadata", "annotations")
	}, findings: 0, notice: true},
	{name: "tuning: named CPU model", id: "VM012", edit: func(w *world) { set(w.vmi, "Nehalem", "spec", "domain", "cpu", "model") }, findings: 1, in: said("CPU model")},
	{name: "tuning: IOThreads on a busy disk, instant rate", id: "VM012", edit: both(
		prom("m6-iops-read", []string{"namespace", "prod", "name", "web", "drive", "root", "800"}),
		prom("m6-iops-write", []string{"namespace", "prod", "name", "web", "drive", "root", "400"})), findings: 1, in: said("IOThread", "not the 95th percentile")},
	{name: "tuning: busy disk with a dedicated IOThread", id: "VM012", edit: both(
		prom("m6-iops-read", []string{"namespace", "prod", "name", "web", "drive", "root", "800"}),
		prom("m6-iops-write", []string{"namespace", "prod", "name", "web", "drive", "root", "400"}),
		func(w *world) {
			set(w.vmi, L{M{"name": "root", "disk": M{"bus": "virtio"}, "dedicatedIOThread": true}}, "spec", "domain", "devices", "disks")
		}), findings: 0},
	{name: "tuning: fine as it is", id: "VM012", edit: func(w *world) {}, findings: 0},
	{name: "cannot tell: no metrics for the IOThreads part", id: "VM012", edit: func(w *world) { w.nosamp = true }, findings: 0, notice: true},
	{name: "cannot tell: stopped VM, CPU model default not read", id: "VM012", edit: both(stoppedVM, func(w *world) { delete(w.extra, snapshot.ResKubeVirt) }), findings: 0, notice: true},

	// VM013
	{name: "agent not connected for an hour", id: "VM013", edit: func(w *world) {
		set(w.vmi, L{M{"type": "AgentConnected", "status": "False"}}, "status", "conditions")
	}, findings: 1, in: sev(SevWarning)},
	{name: "agent not connected, running 3 minutes", id: "VM013", edit: func(w *world) {
		set(w.vmi, L{M{"type": "AgentConnected", "status": "False"}}, "status", "conditions")
		set(w.vmi, L{M{"phase": "Running", "phaseTransitionTimestamp": ago(3 * time.Minute)}}, "status", "phaseTransitionTimestamps")
	}, findings: 0},
	{name: "agent connected", id: "VM013", edit: func(w *world) {}, findings: 0},
	{name: "agent never connected: no condition at all", id: "VM013", edit: func(w *world) { set(w.vmi, L{}, "status", "conditions") }, findings: 1, in: sev(SevWarning)},
	{name: "cannot tell: no agent condition and no time the instance began running", id: "VM013", edit: func(w *world) {
		set(w.vmi, L{}, "status", "conditions")
		del(w.vmi, "status", "phaseTransitionTimestamps")
	}, findings: 0, notice: true},

	// VM014
	{name: "restart required", id: "VM014", edit: func(w *world) {
		set(w.vm, L{M{"type": "RestartRequired", "status": "True", "message": "a CPU change"}}, "status", "conditions")
	}, findings: 1, in: said("a CPU change")},
	{name: "no restart required", id: "VM014", edit: func(w *world) {}, findings: 0},
	{name: "cannot tell: VMs not readable", id: "VM014", edit: refuse(snapshot.ResVMs), findings: 0, notice: true},

	// VM015
	{name: "network missing, VM running", id: "VM015", edit: func(w *world) { secondary(w.vm, w.vmi, "gone") }, findings: 1, in: sev(SevWarning)},
	{name: "network missing, VM stopped", id: "VM015", edit: both(stoppedVM, func(w *world) { secondary(w.vm, w.vmi, "gone") }), findings: 1, in: sev(SevInfo)},
	{name: "network exists", id: "VM015", edit: func(w *world) { secondary(w.vm, w.vmi, "vlan10") }, findings: 0},
	{name: "cannot tell: network definitions not readable", id: "VM015", edit: both(
		func(w *world) { secondary(w.vm, w.vmi, "gone") }, refuse(snapshot.ResNADs)), findings: 0, notice: true},

	// VM016
	{name: "two failed migrations two days ago", id: "VM016", edit: func(w *world) {
		w.extra[snapshot.ResVMIMs] = []snapshot.Object{
			failedMigration("m1", 48*time.Hour, "network timeout"), failedMigration("m2", 50*time.Hour, "other"),
		}
	}, findings: 1, in: said("2 times", "network timeout")},
	{name: "a failure ten days ago", id: "VM016", edit: func(w *world) {
		w.extra[snapshot.ResVMIMs] = []snapshot.Object{failedMigration("m1", 240*time.Hour, "old")}
	}, findings: 0},
	{name: "cannot tell: migrations not readable", id: "VM016", edit: refuse(snapshot.ResVMIMs), findings: 0, notice: true},

	// VM017
	{name: "no limits, no default", id: "VM017", edit: func(w *world) {
		del(w.vm, "spec", "template", "spec", "domain", "resources")
		del(w.vmi, "spec", "domain", "resources")
	}, findings: 1, in: sev(SevInfo)},
	{name: "no limits, namespace default", id: "VM017", edit: func(w *world) {
		del(w.vm, "spec", "template", "spec", "domain", "resources")
		del(w.vmi, "spec", "domain", "resources")
		w.extra[snapshot.ResLimitRanges] = []snapshot.Object{{"metadata": M{"namespace": "prod", "name": "lr"}, "spec": M{"limits": L{M{"type": "Container", "default": M{"memory": "1Gi"}}}}}}
	}, findings: 0},
	{name: "limit set", id: "VM017", edit: func(w *world) {}, findings: 0},
	{name: "cannot tell: limit ranges not readable", id: "VM017", edit: both(func(w *world) {
		del(w.vm, "spec", "template", "spec", "domain", "resources")
		del(w.vmi, "spec", "domain", "resources")
	}, refuse(snapshot.ResLimitRanges)), findings: 0, notice: true},

	// VM018
	{name: "old launcher", id: "VM018", edit: func(w *world) { set(w.vmi, "x", "metadata", "labels", "kubevirt.io/outdatedLauncherImage") }, findings: 1, in: sev(SevWarning)},
	{name: "current launcher", id: "VM018", edit: func(w *world) {}, findings: 0},
	{name: "cannot tell: instances not readable", id: "VM018", edit: refuse(snapshot.ResVMIs), findings: 0, notice: true},

	// VM019
	{name: "deprecated machine type on its node", id: "VM019", edit: prom("m17-deprecated-machine-types", []string{"machine_type", "pc-q35-rhel9.6.0", "node", "node-1", "1"}), findings: 1, in: sev(SevInfo)},
	{name: "deprecated type on another node only", id: "VM019", edit: prom("m17-deprecated-machine-types", []string{"machine_type", "pc-q35-rhel9.6.0", "node", "node-2", "1"}), findings: 0},
	{name: "no deprecated type", id: "VM019", edit: func(w *world) {}, findings: 0},
	{name: "cannot tell: no metrics", id: "VM019", edit: func(w *world) { w.nosamp = true }, findings: 0, notice: true},
	{name: "cannot tell: the figure is cluster-wide and was not asked", id: "VM019", edit: func(w *world) { delete(w.prom, "m17-deprecated-machine-types") }, findings: 0, notice: true},
}

func failedMigration(name string, age time.Duration, reason string) snapshot.Object {
	return snapshot.Object{"metadata": M{"namespace": "prod", "name": name}, "spec": M{"vmiName": "web"},
		"status": M{"phase": "Failed", "migrationState": M{"failed": true, "endTimestamp": ago(age), "failureReason": reason}}}
}

func TestEveryCheckHasAPositiveANegativeAndACannotTellCase(t *testing.T) {
	type kinds struct{ pos, neg, unknown int }
	got := map[string]*kinds{}
	for _, c := range cases {
		k := got[c.id]
		if k == nil {
			k = &kinds{}
			got[c.id] = k
		}
		switch {
		case c.notice:
			k.unknown++
		case c.findings > 0:
			k.pos++
		default:
			k.neg++
		}
	}
	for i := 1; i <= 19; i++ {
		id := "VM0" + string(rune('0'+i/10)) + string(rune('0'+i%10))
		k := got[id]
		if k == nil || k.pos == 0 || k.neg == 0 || k.unknown == 0 {
			t.Errorf("%s needs a positive, a negative and a cannot-tell case, has %+v", id, k)
		}
	}
}

func TestTheChecks(t *testing.T) { runCases(t, cases) }

func runCases(t *testing.T, list []tcase) {
	for _, c := range list {
		t.Run(c.id+" "+c.name, func(t *testing.T) {
			w := healthy()
			c.edit(w)
			findings, notices := w.run(t, c.id)
			if len(findings) != c.findings {
				t.Fatalf("%d findings, want %d: %+v", len(findings), c.findings, findings)
			}
			if c.notice && len(notices) == 0 {
				t.Errorf("no notice names %s: it said nothing about not being able to tell", c.id)
			}
			if !c.notice && len(notices) > 0 {
				t.Errorf("unexpected notice about %s: %v", c.id, notices)
			}
			if c.in != nil && len(findings) > 0 {
				c.in(t, findings)
			}
			for _, f := range findings {
				if f.Message == "" || f.Impact == "" || f.Fix == "" || f.DocURL == "" || f.Kind == "" {
					t.Errorf("finding of %s lacks a field: %+v", c.id, f)
				}
			}
		})
	}
}
