package health

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Boundaries, branches and wordings that the first cases do not pin down. Each
// was added after a reviewer changed the check and the tests still passed.

func notSaid(not ...string) func(t *testing.T, f []Finding) {
	return func(t *testing.T, f []Finding) {
		t.Helper()
		text := f[0].Message + " " + f[0].Impact + " " + f[0].Fix
		for _, n := range not {
			if strings.Contains(text, n) {
				t.Errorf("finding says %q: %s", n, text)
			}
		}
	}
}

func readyFalse(d time.Duration) func(w *world) {
	return func(w *world) {
		set(w.vmi, L{M{"type": "Ready", "status": "False", "lastTransitionTime": ago(d)}}, "status", "conditions")
	}
}

func agentLost(w *world) {
	set(w.vmi, L{M{"type": "AgentConnected", "status": "False"}}, "status", "conditions")
}

func runningSince(d time.Duration) func(w *world) {
	return func(w *world) {
		set(w.vmi, L{M{"phase": "Running", "phaseTransitionTimestamp": ago(d)}}, "status", "phaseTransitionTimestamps")
	}
}

func clusterInstancetype(name string, cpu int) func(w *world) {
	return func(w *world) {
		w.extra[snapshot.ResClusterInstancetypes] = []snapshot.Object{{"metadata": M{"name": name}, "spec": M{"cpu": M{"guest": cpu}}}}
		del(w.vm, "spec", "template", "spec", "domain", "cpu")
		set(w.vm, M{"name": name, "kind": "VirtualMachineClusterInstancetype"}, "spec", "instancetype")
	}
}

func secondNIC(name string, edit func(vm, vmi map[string]any)) func(w *world) {
	return func(w *world) { w.addVM(w.clone("prod", name, edit)) }
}

func setMAC(mac string) func(vm, vmi map[string]any) {
	return func(vm, vmi map[string]any) {
		set(vm, L{M{"name": "default", "macAddress": mac}}, "spec", "template", "spec", "domain", "devices", "interfaces")
		if vmi != nil {
			set(vmi, L{M{"name": "default", "mac": mac}}, "status", "interfaces")
			set(vmi, L{M{"name": "default", "macAddress": mac}}, "spec", "domain", "devices", "interfaces")
		}
	}
}

func onNetwork(network string, ip string, vm, vmi map[string]any) {
	secondary(vm, vmi, network)
	if vmi != nil {
		set(vmi, L{M{"name": "default", "mac": "02:00:00:00:00:09", "ipAddress": ip}}, "status", "interfaces")
	}
}

func preference(name string, spec M) func(w *world) {
	return func(w *world) {
		w.extra[snapshot.ResClusterPreferences] = []snapshot.Object{{"metadata": M{"name": name}, "spec": spec}}
	}
}

func windowsStopped(w *world) {
	stoppedVM(w)
	set(w.vm, "windows2k22", "spec", "template", "metadata", "annotations", "vm.kubevirt.io/os")
	set(w.vm, "windows.2k22", "spec", "preference", "name")
}

func launcherPod(state, lastState string) func(w *world) {
	return func(w *world) {
		cs := M{"name": "compute"}
		if state != "" {
			cs["state"] = M{"terminated": M{"reason": state}}
		}
		if lastState != "" {
			cs["lastState"] = M{"terminated": M{"reason": lastState}}
		}
		w.extra[snapshot.ResPods] = []snapshot.Object{{"metadata": M{"namespace": "prod", "name": "virt-launcher-web-x7k2p"}, "status": M{"containerStatuses": L{cs}}}}
	}
}

func migrations(ms ...snapshot.Object) func(w *world) {
	return func(w *world) { w.extra[snapshot.ResVMIMs] = ms }
}

func failedAt(name string, age time.Duration) snapshot.Object { return failedMigration(name, age, "x") }

var moreCases = []tcase{
	// VM001: every status the data model names, and the ones that are not errors.
	{name: "ErrorUnschedulable", id: "VM001", edit: func(w *world) { set(w.vm, "ErrorUnschedulable", "status", "printableStatus") }, findings: 1},
	{name: "ImagePullBackOff", id: "VM001", edit: func(w *world) { set(w.vm, "ImagePullBackOff", "status", "printableStatus") }, findings: 1},
	{name: "CrashLoopBackOff", id: "VM001", edit: func(w *world) { set(w.vm, "CrashLoopBackOff", "status", "printableStatus") }, findings: 1},
	{name: "DataVolumeError", id: "VM001", edit: func(w *world) { set(w.vm, "DataVolumeError", "status", "printableStatus") }, findings: 1},
	{name: "ErrorPvcNotFound", id: "VM001", edit: func(w *world) { set(w.vm, "ErrorPvcNotFound", "status", "printableStatus") }, findings: 1},
	{name: "ErrorVMStateInUse, a status in KubeVirt's API", id: "VM001", edit: func(w *world) { set(w.vm, "ErrorVMStateInUse", "status", "printableStatus") }, findings: 1},
	{name: "Starting is not an error", id: "VM001", edit: func(w *world) { set(w.vm, "Starting", "status", "printableStatus") }, findings: 0},
	{name: "WaitingForVolumeBinding is not an error", id: "VM001", edit: func(w *world) { set(w.vm, "WaitingForVolumeBinding", "status", "printableStatus") }, findings: 0},

	// VM002: the five-minute grace and the VM's own Ready condition.
	{name: "not ready for exactly 5 minutes", id: "VM002", edit: readyFalse(5 * time.Minute), findings: 0},
	{name: "not ready 4 minutes 59 seconds", id: "VM002", edit: readyFalse(5*time.Minute - time.Second), findings: 0},
	{name: "not ready 5 minutes 1 second", id: "VM002", edit: readyFalse(5*time.Minute + time.Second), findings: 1},
	{name: "the instance has no Ready condition, the VM's is False for 10 minutes", id: "VM002", edit: func(w *world) {
		set(w.vmi, L{}, "status", "conditions")
		set(w.vm, L{M{"type": "Ready", "status": "False", "lastTransitionTime": ago(10 * time.Minute)}}, "status", "conditions")
	}, findings: 1},
	{name: "the instance has no Ready condition, the VM's is False for 2 minutes", id: "VM002", edit: func(w *world) {
		set(w.vmi, L{}, "status", "conditions")
		set(w.vm, L{M{"type": "Ready", "status": "False", "lastTransitionTime": ago(2 * time.Minute)}}, "status", "conditions")
	}, findings: 0},
	{name: "not ready, but the VM is stopped", id: "VM002", edit: both(readyFalse(time.Hour), func(w *world) { set(w.vm, "Stopped", "status", "printableStatus") }), findings: 0},

	// VM003: a launcher container killed for memory, read from the pod's status.
	{name: "launcher OOMKilled in its state", id: "VM003", edit: launcherPod("OOMKilled", ""), findings: 1, in: said("memory was too low")},
	{name: "launcher OOMKilled in its last state, instance Failed", id: "VM003", edit: both(launcherPod("", "OOMKilled"), func(w *world) { set(w.vmi, "Failed", "status", "phase") }), findings: 1, in: said("memory was too low")},
	{name: "launcher ended with Error, not for memory", id: "VM003", edit: both(launcherPod("Error", ""), func(w *world) { set(w.vmi, "Failed", "status", "phase") }), findings: 1, in: notSaid("memory was too low")},
	{name: "launcher of another VM was OOMKilled", id: "VM003", edit: func(w *world) {
		launcherPod("OOMKilled", "")(w)
		w.extra[snapshot.ResPods][0]["metadata"] = M{"namespace": "prod", "name": "virt-launcher-other-x7k2p"}
	}, findings: 0},
	{name: "cannot tell: pods not readable, so only a failed instance is reported", id: "VM003", edit: both(refuse(snapshot.ResPods), func(w *world) { set(w.vmi, "Failed", "status", "phase") }), findings: 1, notice: true},

	// VM006: a node with exactly as many cores as the VM has vCPUs is enough.
	{name: "2 vCPUs on a 2 core node", id: "VM006", edit: func(w *world) { w.nodes[0]["status"] = M{"allocatable": M{"cpu": "2"}} }, findings: 0},
	{name: "2 vCPUs on a 2000m node", id: "VM006", edit: func(w *world) { w.nodes[0]["status"] = M{"allocatable": M{"cpu": "2000m"}} }, findings: 0},
	{name: "2 vCPUs on a 1999m node", id: "VM006", edit: func(w *world) { w.nodes[0]["status"] = M{"allocatable": M{"cpu": "1999m"}} }, findings: 1},

	// VM007: the socket ceiling and the instance type.
	{name: "sockets equal to maxSockets are pending, not impossible", id: "VM007", edit: func(w *world) {
		set(w.vm, M{"sockets": 4, "cores": 1, "threads": 1, "maxSockets": 4}, "spec", "template", "spec", "domain", "cpu")
	}, findings: 1, in: func(t *testing.T, f []Finding) {
		if strings.Contains(f[0].Message, "most the VM allows") {
			t.Errorf("4 sockets under a ceiling of 4 is not impossible: %s", f[0].Message)
		}
	}},
	{name: "the instance type sets 4 vCPUs, 2 run", id: "VM007", edit: clusterInstancetype("u1.big", 4), findings: 1, in: said("4 vCPUs", "runs with 2")},
	{name: "the instance type sets 2 vCPUs, 2 run", id: "VM007", edit: clusterInstancetype("u1.two", 2), findings: 0},
	{name: "the instance type cannot be read", id: "VM007", edit: both(clusterInstancetype("u1.big", 4), func(w *world) { delete(w.extra, snapshot.ResClusterInstancetypes) }), findings: 0},

	// VM008: exactly 10 percent is a warning; above it an error.
	{name: "exactly 10 percent", id: "VM008", edit: prom("m2-cpu-ready", []string{"namespace", "prod", "name", "web", "10"}), findings: 1, in: sev(SevWarning)},
	{name: "10.01 percent", id: "VM008", edit: prom("m2-cpu-ready", []string{"namespace", "prod", "name", "web", "10.01"}), findings: 1, in: sev(SevError)},
	{name: "a figure for a VM that is not running", id: "VM008", edit: both(prom("m2-cpu-ready", []string{"namespace", "prod", "name", "web", "30"}), func(w *world) { set(w.vmi, "Scheduling", "status", "phase") }), findings: 0},

	// VM009: MACs are compared whatever their case, per network, and pinned-only is a warning.
	{name: "one MAC in two cases", id: "VM009", edit: both(setMACFirst("02:aa:bb:cc:dd:ee"), secondNIC("web2", setMAC("02:AA:BB:CC:DD:EE"))), findings: 1, in: sev(SevError)},
	{name: "one MAC on two different secondary networks", id: "VM009", edit: func(w *world) {
		secondary(w.vm, w.vmi, "vlan10")
		w.addVM(w.clone("prod", "web2", func(vm, vmi map[string]any) { secondary(vm, vmi, "vlan20") }))
	}, findings: 0},
	{name: "one MAC on one secondary network", id: "VM009", edit: func(w *world) {
		secondary(w.vm, w.vmi, "vlan10")
		w.addVM(w.clone("prod", "web2", func(vm, vmi map[string]any) { secondary(vm, vmi, "vlan10") }))
	}, findings: 1, in: sev(SevError)},
	{name: "one MAC on the pod network of one VM and a secondary network of another", id: "VM009", edit: func(w *world) {
		w.addVM(w.clone("prod", "web2", func(vm, vmi map[string]any) { secondary(vm, vmi, "vlan10") }))
	}, findings: 0},
	{name: "pinned in two stopped VMs is a warning", id: "VM009", edit: func(w *world) {
		stoppedVM(w)
		vm, _ := w.clone("prod", "web2", nil)
		w.addVM(vm, nil)
	}, findings: 1, in: sev(SevWarning)},
	{name: "running VM and a stopped VM pinned to its MAC is an error", id: "VM009", edit: func(w *world) {
		vm, _ := w.clone("prod", "web2", func(vm, vmi map[string]any) { set(vm, "Stopped", "status", "printableStatus") })
		w.addVM(vm, nil)
		del(w.vm, "spec", "template", "spec", "domain", "devices", "interfaces")
	}, findings: 1, in: sev(SevError)},

	// VM010: addresses that mean nothing are left out, and so is an instance that is not running.
	{name: "link-local, loopback and unspecified addresses repeat", id: "VM010", edit: func(w *world) {
		for i, ip := range []string{"169.254.1.1", "fe80::1", "127.0.0.1", "::"} {
			for _, side := range []string{"a", "b"} {
				w.addVM(w.clone("prod", fmt.Sprintf("dup-%d%s", i, side), func(vm, vmi map[string]any) { onNetwork("vlan10", ip, vm, vmi) }))
			}
		}
	}, findings: 0},
	{name: "a real address repeats beside them", id: "VM010", edit: func(w *world) {
		for _, side := range []string{"a", "b"} {
			w.addVM(w.clone("prod", "dup-"+side, func(vm, vmi map[string]any) { onNetwork("vlan10", "10.1.1.1", vm, vmi) }))
		}
	}, findings: 1},
	{name: "a VM in the same address that is not Running keeps no claim to it", id: "VM010", edit: func(w *world) {
		secondary(w.vm, w.vmi, "vlan10")
		w.addVM(w.clone("prod", "web2", func(vm, vmi map[string]any) {
			onNetwork("vlan10", "10.0.0.5", vm, vmi)
			set(vmi, "Succeeded", "status", "phase")
		}))
	}, findings: 0},

	// VM011: a preference can turn the enlightenments on; an unknown OS is said, not skipped.
	{name: "stopped Windows VM, the preference sets preferredHyperv", id: "VM011", edit: both(windowsStopped, preference("windows.2k22", M{"features": M{"preferredHyperv": M{"relaxed": M{}}}})), findings: 0},
	{name: "stopped Windows VM, the preference sets none", id: "VM011", edit: both(windowsStopped, preference("windows.2k22", M{"features": M{}})), findings: 1},
	{name: "stopped Windows VM with Hyper-V features in its own spec", id: "VM011", edit: both(windowsStopped, func(w *world) {
		set(w.vm, M{"relaxed": M{}}, "spec", "template", "spec", "domain", "features", "hyperv")
	}), findings: 0},
	{name: "cannot tell: the guest OS is not known", id: "VM011", edit: func(w *world) {
		set(w.vmi, M{}, "status", "guestOSInfo")
		del(w.vm, "spec", "template", "metadata", "annotations")
	}, findings: 0, notice: true},
	{name: "Linux is not a cannot-tell", id: "VM011", edit: func(w *world) {}, findings: 0},

	// VM012
	{name: "tuning: host-passthrough is not flagged", id: "VM012", edit: func(w *world) { set(w.vmi, "host-passthrough", "spec", "domain", "cpu", "model") }, findings: 0},
	{name: "tuning: an unset disk bus is not flagged", id: "VM012", edit: func(w *world) {
		set(w.vmi, L{M{"name": "root", "disk": M{}}}, "spec", "domain", "devices", "disks")
	}, findings: 0},
	{name: "tuning: a CD-ROM on sata is not a disk on the wrong bus", id: "VM012", edit: func(w *world) {
		set(w.vmi, L{M{"name": "root", "disk": M{"bus": "virtio"}}, M{"name": "installer", "cdrom": M{"bus": "sata"}}}, "spec", "domain", "devices", "disks")
	}, findings: 0},
	{name: "tuning: a busy CD-ROM is not a disk needing an IOThread", id: "VM012", edit: both(
		func(w *world) {
			set(w.vmi, L{M{"name": "root", "disk": M{"bus": "virtio"}}, M{"name": "installer", "cdrom": M{"bus": "sata"}}}, "spec", "domain", "devices", "disks")
		},
		prom("m6-iops-read", []string{"namespace", "prod", "name", "web", "drive", "root", "1"}, []string{"namespace", "prod", "name", "web", "drive", "installer", "2000"}),
		prom("m6-iops-write", []string{"namespace", "prod", "name", "web", "drive", "root", "1"}, []string{"namespace", "prod", "name", "web", "drive", "installer", "0"})), findings: 0},
	{name: "tuning: a busy disk where the VM sets ioThreadsPolicy", id: "VM012", edit: both(
		prom("m6-iops-read", []string{"namespace", "prod", "name", "web", "drive", "root", "900"}),
		prom("m6-iops-write", []string{"namespace", "prod", "name", "web", "drive", "root", "400"}),
		func(w *world) { set(w.vmi, "auto", "spec", "domain", "ioThreadsPolicy") }), findings: 0},
	{name: "tuning: exactly 1000 IOPS is not busy", id: "VM012", edit: both(
		prom("m6-iops-read", []string{"namespace", "prod", "name", "web", "drive", "root", "600"}),
		prom("m6-iops-write", []string{"namespace", "prod", "name", "web", "drive", "root", "400"})), findings: 0},
	{name: "tuning: the disk has no IOPS figure for its write side", id: "VM012", edit: prom("m6-iops-write", []string{"namespace", "prod", "name", "other", "drive", "root", "1"}), findings: 0, notice: true},

	// VM013
	{name: "agent lost, running exactly 10 minutes", id: "VM013", edit: both(agentLost, runningSince(10*time.Minute)), findings: 0},
	{name: "agent lost, running 9 minutes 59 seconds", id: "VM013", edit: both(agentLost, runningSince(10*time.Minute-time.Second)), findings: 0},
	{name: "agent lost, running 10 minutes 1 second", id: "VM013", edit: both(agentLost, runningSince(10*time.Minute+time.Second)), findings: 1},
	{name: "agent lost 2 hours ago but the instance began 3 minutes ago", id: "VM013", edit: func(w *world) {
		set(w.vmi, L{M{"type": "AgentConnected", "status": "False", "lastTransitionTime": ago(2 * time.Hour)}}, "status", "conditions")
		runningSince(3 * time.Minute)(w)
	}, findings: 0},
	{name: "agent lost 5 minutes ago in an instance running for an hour", id: "VM013", edit: func(w *world) {
		set(w.vmi, L{M{"type": "AgentConnected", "status": "False", "lastTransitionTime": ago(5 * time.Minute)}}, "status", "conditions")
	}, findings: 0},
	{name: "agent lost 20 minutes ago in an instance running for an hour", id: "VM013", edit: func(w *world) {
		set(w.vmi, L{M{"type": "AgentConnected", "status": "False", "lastTransitionTime": ago(20 * time.Minute)}}, "status", "conditions")
	}, findings: 1},
	{name: "a paused instance has no agent to hear from", id: "VM013", edit: both(agentLost, func(w *world) {
		set(w.vmi, L{M{"type": "AgentConnected", "status": "False"}, M{"type": "Paused", "status": "True"}}, "status", "conditions")
	}), findings: 0},
	{name: "a VM that reads as Paused", id: "VM013", edit: both(agentLost, func(w *world) { set(w.vm, "Paused", "status", "printableStatus") }), findings: 0},
	{name: "the impact makes no claim about shutting down", id: "VM013", edit: agentLost, findings: 1, in: notSaid("gracefully", "shut it down")},

	// VM015: only a VM that is Stopped is info.
	{name: "network missing, VM still provisioning", id: "VM015", edit: both(func(w *world) {
		w.vmi = nil
		set(w.vm, "Provisioning", "status", "printableStatus")
		secondary(w.vm, nil, "gone")
	}), findings: 1, in: sev(SevWarning)},

	// VM016
	{name: "a failure exactly 7 days ago", id: "VM016", edit: migrations(failedAt("m1", 7*24*time.Hour)), findings: 1},
	{name: "a failure 6 days 23 hours ago", id: "VM016", edit: migrations(failedAt("m1", 7*24*time.Hour-time.Hour)), findings: 1},
	{name: "a failure 7 days 1 hour ago", id: "VM016", edit: migrations(failedAt("m1", 7*24*time.Hour+time.Hour)), findings: 0},
	{name: "a migration that succeeded", id: "VM016", edit: migrations(snapshot.Object{"metadata": M{"namespace": "prod", "name": "m1"}, "spec": M{"vmiName": "web"},
		"status": M{"phase": "Succeeded", "migrationState": M{"endTimestamp": ago(time.Hour)}}}), findings: 0},
	{name: "a migration marked failed whose phase is still Running", id: "VM016", edit: migrations(snapshot.Object{"metadata": M{"namespace": "prod", "name": "m1"}, "spec": M{"vmiName": "web"},
		"status": M{"phase": "Running", "migrationState": M{"failed": true, "endTimestamp": ago(time.Hour)}}}), findings: 1},
	{name: "cannot tell: a failed migration with no time at all", id: "VM016", edit: migrations(snapshot.Object{"metadata": M{"namespace": "prod", "name": "m1"}, "spec": M{"vmiName": "web"},
		"status": M{"phase": "Failed"}}), findings: 0, notice: true},
	{name: "dated by its last phase change", id: "VM016", edit: migrations(snapshot.Object{"metadata": M{"namespace": "prod", "name": "m1"}, "spec": M{"vmiName": "web"},
		"status": M{"phase": "Failed", "phaseTransitionTimestamps": L{M{"phase": "Failed", "phaseTransitionTimestamp": ago(time.Hour)}}}}), findings: 1},
	{name: "dated by its creation", id: "VM016", edit: migrations(snapshot.Object{"metadata": M{"namespace": "prod", "name": "m1", "creationTimestamp": ago(time.Hour)}, "spec": M{"vmiName": "web"},
		"status": M{"phase": "Failed"}}), findings: 1},

	// VM017: a limit on either resource counts, in the VM or in the namespace default.
	{name: "a CPU limit in the instance only", id: "VM017", edit: limitsOnly("vmi", M{"cpu": "2"}), findings: 0},
	{name: "a CPU limit in the VM's spec only", id: "VM017", edit: limitsOnly("vm", M{"cpu": "2"}), findings: 0},
	{name: "a memory limit in the instance only", id: "VM017", edit: limitsOnly("vmi", M{"memory": "4Gi"}), findings: 0},
	{name: "a memory limit in the VM's spec only", id: "VM017", edit: limitsOnly("vm", M{"memory": "4Gi"}), findings: 0},
	{name: "a request is not a limit", id: "VM017", edit: func(w *world) {
		limitsOnly("vmi", M{})(w)
		set(w.vmi, M{"requests": M{"cpu": "2", "memory": "4Gi"}}, "spec", "domain", "resources")
	}, findings: 1},
	{name: "a CPU limit only", id: "VM017", edit: func(w *world) {
		set(w.vmi, M{"limits": M{"cpu": "2"}}, "spec", "domain", "resources")
		set(w.vm, M{"limits": M{"cpu": "2"}}, "spec", "template", "spec", "domain", "resources")
	}, findings: 0},
	{name: "a limit only in the VM's own spec, not yet in the instance", id: "VM017", edit: func(w *world) {
		del(w.vmi, "spec", "domain", "resources")
	}, findings: 0},
	{name: "a CPU default in the namespace's limit range", id: "VM017", edit: func(w *world) {
		del(w.vm, "spec", "template", "spec", "domain", "resources")
		del(w.vmi, "spec", "domain", "resources")
		w.extra[snapshot.ResLimitRanges] = []snapshot.Object{{"metadata": M{"namespace": "prod", "name": "lr"}, "spec": M{"limits": L{M{"type": "Container", "default": M{"cpu": "1"}}}}}}
	}, findings: 0},
	{name: "a default in another namespace's limit range", id: "VM017", edit: func(w *world) {
		del(w.vm, "spec", "template", "spec", "domain", "resources")
		del(w.vmi, "spec", "domain", "resources")
		w.extra[snapshot.ResLimitRanges] = []snapshot.Object{{"metadata": M{"namespace": "dev", "name": "lr"}, "spec": M{"limits": L{M{"type": "Container", "default": M{"cpu": "1"}}}}}}
	}, findings: 1},
	{name: "a limit range with a maximum but no default", id: "VM017", edit: func(w *world) {
		del(w.vm, "spec", "template", "spec", "domain", "resources")
		del(w.vmi, "spec", "domain", "resources")
		w.extra[snapshot.ResLimitRanges] = []snapshot.Object{{"metadata": M{"namespace": "prod", "name": "lr"}, "spec": M{"limits": L{M{"type": "Container", "max": M{"cpu": "4"}}}}}}
	}, findings: 1},

	// VM019: a stopped VM is judged by the machine type in its spec, on any node.
	{name: "stopped VM whose spec names a deprecated type", id: "VM019", edit: both(stoppedVM, prom("m17-deprecated-machine-types", []string{"machine_type", "pc-q35-rhel9.6.0", "node", "node-9", "1"})), findings: 1},
	{name: "stopped VM whose spec names a current type", id: "VM019", edit: both(stoppedVM, prom("m17-deprecated-machine-types", []string{"machine_type", "pc-q35-rhel8.6.0", "node", "node-9", "1"})), findings: 0},
	{name: "running VM: the type it runs with, not the one in its spec", id: "VM019", edit: both(prom("m17-deprecated-machine-types", []string{"machine_type", "pc-q35-rhel8.6.0", "node", "node-1", "1"}),
		func(w *world) { set(w.vm, "pc-q35-rhel8.6.0", "spec", "template", "spec", "domain", "machine", "type") }), findings: 0},
}

func limitsOnly(where string, limits M) func(w *world) {
	return func(w *world) {
		del(w.vm, "spec", "template", "spec", "domain", "resources")
		del(w.vmi, "spec", "domain", "resources")
		if where == "vm" {
			set(w.vm, M{"limits": limits}, "spec", "template", "spec", "domain", "resources")
		} else if len(limits) > 0 {
			set(w.vmi, M{"limits": limits}, "spec", "domain", "resources")
		}
	}
}

func setMACFirst(mac string) func(w *world) {
	return func(w *world) { setMAC(mac)(w.vm, w.vmi) }
}

func TestTheChecksMore(t *testing.T) { runCases(t, moreCases) }

func TestVM013DoesNotSayItCannotShutTheGuestDown(t *testing.T) {
	w := healthy()
	agentLost(w)
	for _, f := range Run(w.snap()).Findings {
		if f.CheckID == "VM013" && strings.Contains(f.Impact, "gracefully") {
			t.Errorf("unsourced claim: %s", f.Impact)
		}
	}
}

// A limited user's snapshot is the full one cut to their namespaces. The cut is
// made here, and no finding may name an object outside it, even one that took
// part in a conflict with an object inside it.
func TestACutSnapshotGivesNoFindingThatNamesAnObjectOutsideIt(t *testing.T) {
	w := healthy()
	set(w.vm, "ErrImagePull", "status", "printableStatus")
	for _, ns := range []string{"secret-ns", "other-ns"} {
		w.addVM(w.clone(ns, "hidden", func(vm, vmi map[string]any) { set(vm, "ErrImagePull", "status", "printableStatus") })) // also shares web's MAC
	}
	full := w.snap()
	cut := func(s *snapshot.Snapshot, keep string) *snapshot.Snapshot {
		out := &snapshot.Snapshot{TakenAt: s.TakenAt, Scope: s.Scope, Objects: map[string][]snapshot.Object{}, Metrics: s.Metrics}
		for k, objs := range s.Objects {
			for _, o := range objs {
				if ns := o.Str("metadata", "namespace"); ns == "" || ns == keep {
					out.Objects[k] = append(out.Objects[k], o)
				}
			}
		}
		return out
	}
	named := func(s *snapshot.Snapshot, ns string) bool {
		for _, f := range Run(s).Findings {
			text := fmt.Sprintf("%+v", f)
			if strings.Contains(text, ns) {
				return true
			}
		}
		return false
	}
	if !named(full, "secret-ns") {
		t.Fatal("the full snapshot has no finding about secret-ns, so this test proves nothing")
	}
	if !conflictNames(full, "secret-ns") {
		t.Fatal("the full snapshot has no MAC conflict that names secret-ns")
	}
	limited := cut(full, "prod")
	for _, ns := range []string{"secret-ns", "other-ns"} {
		if named(limited, ns) {
			t.Errorf("a finding on the cut snapshot names %s", ns)
		}
	}
	if len(Run(limited).Findings) == 0 {
		t.Error("the cut snapshot has no findings at all; the namespace kept should still have its own")
	}
}

func conflictNames(s *snapshot.Snapshot, ns string) bool {
	for _, f := range Run(s).Findings {
		if f.CheckID != "VM009" {
			continue
		}
		for _, r := range f.Related {
			if r.Namespace == ns {
				return true
			}
		}
		if f.Object.Namespace == ns {
			return true
		}
	}
	return false
}
