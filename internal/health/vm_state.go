package health

import (
	"fmt"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func init() {
	register(Check{
		ID: "VM001", Title: "VM cannot run", Kind: KindVM,
		Needs:      []string{snapshot.ResVMs},
		Run:        checkVM001,
		What:       "Reads each VM's status.printableStatus. It raises one finding per VM whose status is ErrorUnschedulable, ErrImagePull, ImagePullBackOff, CrashLoopBackOff, DataVolumeError, ErrorPvcNotFound or ErrorVMStateInUse, and says what that status means.",
		Severities: []Severity{SevError},
		Unknown:    "A VM that reports no printableStatus matches none of these and is left out. If you may not list VMs, the check does not run and the result says so.",
		Fix:        "The fix depends on the status. For ErrorUnschedulable, free capacity or lower what the VM asks for. For the image errors, check the image address, tag and pull secret. For a data volume or claim error, fix the source, storage or claim name. For CrashLoopBackOff, read the virt-launcher pod log.",
	})
	register(Check{
		ID: "VM002", Title: "VM running but not ready", Kind: KindVM,
		Needs:      []string{snapshot.ResVMs, snapshot.ResVMIs},
		Run:        checkVM002,
		What:       "Looks at each VM whose printableStatus is Running. It reads the Ready condition from the VM instance, else from the VM. It raises one finding per VM whose Ready is False for more than 5 minutes.",
		Severities: []Severity{SevError},
		Unknown:    "A VM that is not ready but whose condition has no change time is counted and left out. The result carries a notice with the count.",
		Fix:        "Open the VM's console and check that the guest finished booting. Read the VM's conditions for the reason it is not ready.",
	})
	register(Check{
		ID: "VM003", Title: "VM crashed", Kind: KindVM,
		Needs:      []string{snapshot.ResVMs, snapshot.ResVMIs},
		Run:        checkVM003,
		What:       "Raises one finding per VM whose instance is in phase Failed, or whose virt-launcher pod has a container that ended with the reason OOMKilled (in its state or its last state). An out-of-memory finding says that the VM crashed because its memory was too low.",
		Severities: []Severity{SevError},
		Unknown:    "If you may not list pods, or the cluster does not serve them, the check still reports failed instances but cannot say whether they ran out of memory, and cannot see a launcher killed for memory while the instance looks well. The result carries a notice that says so.",
		Fix:        "Read the events of the VM and the log of its virt-launcher pod, then start it again. For an out-of-memory crash, raise the VM's memory (the guest's memory and its request) first.",
	})
	register(Check{
		ID: "VM004", Title: "VM blocks node drain", Kind: KindVM,
		Needs:      []string{snapshot.ResVMs, snapshot.ResVMIs},
		Run:        checkVM004,
		What:       "Looks at each VM with an instance whose LiveMigratable condition is False. The check raises one finding per VM when the eviction strategy that applies is LiveMigrate. That strategy is the instance's, else the VM template's, else the KubeVirt object's spec.configuration.evictionStrategy. The VM then blocks draining its node.",
		Severities: []Severity{SevWarning},
		Unknown:    "When the VM sets no eviction strategy and the cluster default cannot be read, the strategy is not known and the VM is left out, without a notice.",
		Fix:        "Remove what stops the migration (a ReadWriteOnce disk, a passed-through device or a node-local resource). Or set the eviction strategy to LiveMigrateIfPossible or None if shutting the VM down is acceptable.",
	})
	register(Check{
		ID: "VM005", Title: "VM shuts down during node maintenance", Kind: KindVM,
		Needs:      []string{snapshot.ResVMs},
		Run:        checkVM005,
		What:       "Reads the eviction strategy that applies to each VM: the instance's, else the VM template's, else the KubeVirt object's default. It raises one finding per VM whose strategy is None, because the VM is shut down, not migrated, when its node is drained.",
		Severities: []Severity{SevWarning},
		Unknown:    "A VM that sets no eviction strategy, when the cluster default (the KubeVirt object) cannot be read, is counted and left out. The result carries a notice with the count.",
		Fix:        "Set the VM's eviction strategy to LiveMigrate (or LiveMigrateIfPossible) if its disks and devices allow live migration.",
	})
	register(Check{
		ID: "VM013", Title: "Guest agent not connected", Kind: KindVM,
		Needs:      []string{snapshot.ResVMs, snapshot.ResVMIs},
		Run:        checkVM013,
		What:       "Looks at each VM whose instance is in phase Running and is not paused. It raises one finding per VM whose AgentConnected condition is not True for more than 10 minutes. A guest agent that never connected leaves no condition, and counts as not connected from the time the instance started.",
		Severities: []Severity{SevWarning},
		Unknown:    "A VM for which the cluster gives no time since when the agent has been missing is counted and left out. The result carries a notice with the count.",
		Fix:        "Install and start qemu-guest-agent in the guest, and make sure the VM has the guest-agent channel.",
	})
	register(Check{
		ID: "VM014", Title: "VM waits for a restart", Kind: KindVM,
		Needs:      []string{snapshot.ResVMs},
		Run:        checkVM014,
		What:       "Reads the conditions of each VM. It raises one finding per VM whose RestartRequired condition is True, and includes the message the cluster gives. The running VM does not yet have the configuration that was asked for.",
		Severities: []Severity{SevWarning},
		Unknown:    "A VM that reports no RestartRequired condition raises nothing. The check reads that one condition and has no other not-known case. If you may not list VMs, the check does not run and the result says so.",
		Fix:        "Restart the VM when it suits, so that it starts with the new configuration.",
	})
}

// Statuses in which the VM cannot run, and what each means.
var cannotRun = map[string][2]string{
	"ErrorUnschedulable": {"no node can run it with the CPU, memory, devices or labels it asks for", "Free capacity on a node, lower what the VM asks for, or fix its node selector, then check that the VM is scheduled."},
	"ErrImagePull":       {"the cluster cannot pull its container disk image", "Check the image address, its tag and the pull secret, and that the nodes can reach the registry."},
	"ImagePullBackOff":   {"the cluster keeps failing to pull its container disk image", "Check the image address, its tag and the pull secret, and that the nodes can reach the registry."},
	"CrashLoopBackOff":   {"its launcher pod keeps crashing", "Read the events and the virt-launcher pod log of the VM for the reason the pod ends."},
	"DataVolumeError":    {"a data volume it needs failed", "Open the VM's data volume and read its conditions; fix the source or the storage, then recreate the volume."},
	"ErrorPvcNotFound":   {"a claim it names does not exist", "Create the claim, or correct the claim name in the VM."},
	// ErrorVMStateInUse is in KubeVirt's API (kubevirt/api core/v1 types.go): the claim that holds the VM's state is in use by another running VM.
	"ErrorVMStateInUse": {"the claim that holds its state (TPM or firmware) is in use by another running VM", "Stop the other VM that uses the state claim, or give this VM a claim of its own."},
}

func checkVM001(in Input) (out Output) {
	for _, v := range vmsOf(in.Snap) {
		why, ok := cannotRun[v.status()]
		if !ok {
			continue
		}
		out.Findings = append(out.Findings, Finding{CheckID: "VM001", Severity: SevError, Kind: KindVM, Object: v.ref(),
			Message: fmt.Sprintf("VM %s cannot run: its status is %s, so %s.", v.label(), v.status(), why[0]),
			Impact:  "The VM cannot run, so whatever depends on it is down.",
			Fix:     why[1], DocURL: docURL("VM001")})
	}
	return out
}

const readyGrace = 5 * time.Minute

func checkVM002(in Input) (out Output) {
	unknown := 0
	for _, v := range vmsOf(in.Snap) {
		if v.status() != "Running" {
			continue
		}
		src := v.vmi
		status, at, ok := condition(src, "Ready")
		if status == "" {
			status, at, ok = condition(v.vm, "Ready")
		}
		if status != "False" {
			continue
		}
		if !ok || in.Snap.TakenAt.IsZero() {
			unknown++
			continue
		}
		if in.Snap.TakenAt.Sub(at) <= readyGrace {
			continue
		}
		out.Findings = append(out.Findings, Finding{CheckID: "VM002", Severity: SevError, Kind: KindVM, Object: v.ref(),
			Message: fmt.Sprintf("VM %s is running but has not been ready for %d minutes.", v.label(), int(in.Snap.TakenAt.Sub(at).Minutes())),
			Impact:  "The guest may be down or hung even though the VM is on.",
			Fix:     "Open the console of the VM and check that the guest finished booting; read the VM's conditions for the reason it is not ready.",
			DocURL:  docURL("VM002")})
	}
	if unknown > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("VM002 could not tell for %s that are running but not ready: the cluster gave no time for when they stopped being ready.", plural(unknown, "VM", "VMs")))
	}
	return out
}

// launcherOOM lists the VMs whose launcher pod has a container that terminated
// with reason OOMKilled, in its state or its last state. The kubelet records a
// container kill only in the pod's container status; as an event it records only
// a system-wide OOM, SystemOOM, against the node (pkg/kubelet/oom in
// kubernetes/kubernetes).
func launcherOOM(s *snapshot.Snapshot) map[string]bool {
	out := map[string]bool{}
	for _, p := range s.Pods() {
		name, ok := strings.CutPrefix(p.Str("metadata", "name"), "virt-launcher-")
		if !ok {
			continue
		}
		if i := strings.LastIndex(name, "-"); i > 0 {
			name = name[:i]
		}
		for _, c := range p.List("status", "containerStatuses") {
			if c.Str("state", "terminated", "reason") == "OOMKilled" || c.Str("lastState", "terminated", "reason") == "OOMKilled" {
				out[p.Str("metadata", "namespace")+"/"+name] = true
			}
		}
	}
	return out
}

func checkVM003(in Input) (out Output) {
	oom := launcherOOM(in.Snap)
	if in.Snap.Refused(snapshot.ResPods) || in.Snap.IsMissing(snapshot.ResPods) {
		out.Notices = append(out.Notices, "VM003 could not read the launcher pods, so it reports a failed instance without saying whether it ran out of memory, and cannot see a launcher killed for memory while the instance still looks well.")
	}
	for _, v := range vmsOf(in.Snap) {
		failed := v.vmi.Str("status", "phase") == "Failed"
		killed := oom[v.label()]
		if !failed && !killed {
			continue
		}
		msg := fmt.Sprintf("VM %s crashed: its instance is in phase Failed.", v.label())
		impact := "The VM crashed and is not running."
		fix := "Read the events of the VM and the log of its virt-launcher pod for why it ended, then start it again."
		if killed {
			msg = fmt.Sprintf("VM %s crashed: a container of its launcher pod was killed for memory (reason OOMKilled).", v.label())
			impact = "The VM crashed because its memory was too low."
			fix = "Raise the memory of the VM (the guest's memory and its request), then start it again."
		}
		out.Findings = append(out.Findings, Finding{CheckID: "VM003", Severity: SevError, Kind: KindVM, Object: v.ref(),
			Message: msg, Impact: impact, Fix: fix, DocURL: docURL("VM003")})
	}
	return out
}

func conditionMessage(o snapshot.Object, typ string) string {
	for _, c := range o.List("status", "conditions") {
		if c.Str("type") == typ {
			return c.Str("message")
		}
	}
	return ""
}

// effectiveEviction is the eviction strategy that applies to the VM: the
// instance's when it runs (the cluster default is already applied in it), else
// the VM's own, else the cluster default. known is false when the VM sets none
// and the default could not be read.
func effectiveEviction(s *snapshot.Snapshot, v vmFacts) (strategy string, known bool) {
	if v.running() {
		if e := v.vmi.Str("spec", "evictionStrategy"); e != "" {
			return e, true
		}
	}
	if e := v.tpl.Str("evictionStrategy"); e != "" {
		return e, true
	}
	return clusterEviction(s)
}

// clusterEviction is the KubeVirt object's default eviction strategy. When the
// object does not carry one, the default is not known: KubeVirt's own default
// (None) applies only if the object was read whole, and VirtLens keeps no marker
// for that, so the check stays silent rather than guess.
func clusterEviction(s *snapshot.Snapshot) (string, bool) {
	for _, kv := range s.Of(snapshot.ResKubeVirt) {
		if e := kv.Str("spec", "configuration", "evictionStrategy"); e != "" {
			return e, true
		}
	}
	return "", false
}

func checkVM004(in Input) (out Output) {
	for _, v := range vmsOf(in.Snap) {
		if !v.running() {
			continue
		}
		if st, _, _ := condition(v.vmi, "LiveMigratable"); st != "False" {
			continue
		}
		if e, _ := effectiveEviction(in.Snap, v); e != "LiveMigrate" {
			continue
		}
		reason := conditionMessage(v.vmi, "LiveMigratable")
		if reason != "" {
			reason = " The cluster says: " + reason
		}
		out.Findings = append(out.Findings, Finding{CheckID: "VM004", Severity: SevWarning, Kind: KindVM, Object: v.ref(),
			Message: fmt.Sprintf("VM %s must be live-migrated off its node (eviction strategy LiveMigrate) but cannot be live-migrated.%s", v.label(), reason),
			Impact:  "It blocks draining its node: a drain waits for it, so node maintenance and updates stall.",
			Fix:     "Remove what stops the migration (a ReadWriteOnce disk, a passed-through device or a node-local resource), or set the eviction strategy to LiveMigrateIfPossible or None if shutting the VM down is acceptable.",
			DocURL:  docURL("VM004")})
	}
	return out
}

func checkVM005(in Input) (out Output) {
	unknown := 0
	for _, v := range vmsOf(in.Snap) {
		e, ok := effectiveEviction(in.Snap, v)
		if !ok {
			unknown++
			continue
		}
		if e != "None" {
			continue
		}
		out.Findings = append(out.Findings, Finding{CheckID: "VM005", Severity: SevWarning, Kind: KindVM, Object: v.ref(),
			Message: fmt.Sprintf("VM %s has eviction strategy None: when its node is drained it is not migrated.", v.label()),
			Impact:  "The VM shuts down during node maintenance.",
			Fix:     "Set the eviction strategy of the VM to LiveMigrate (or LiveMigrateIfPossible) if its disks and devices allow live migration.",
			DocURL:  docURL("VM005")})
	}
	if unknown > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("VM005 could not tell for %s that set no eviction strategy of their own: the cluster's default (the KubeVirt object) could not be read, so none is reported.", plural(unknown, "VM", "VMs")))
	}
	return out
}

const agentGrace = 10 * time.Minute

func checkVM013(in Input) (out Output) {
	unknown := 0
	for _, v := range vmsOf(in.Snap) {
		if v.vmi.Str("status", "phase") != "Running" {
			continue
		}
		if paused, _, _ := condition(v.vmi, "Paused"); paused == "True" || v.status() == "Paused" {
			continue // a paused guest runs nothing, agent included
		}
		st, at, hasAt := condition(v.vmi, "AgentConnected")
		if st == "True" {
			continue
		}
		// A guest agent that never connected leaves no condition at all (seen on
		// the lab bundle: 33 of 44 instances), so a missing one counts as not connected.
		if since, ok := phaseSince(v.vmi); ok && (!hasAt || since.After(at)) {
			// The agent cannot have been connected before the instance ran.
			at, hasAt = since, true
		}
		if !hasAt || in.Snap.TakenAt.IsZero() {
			unknown++
			continue
		}
		if in.Snap.TakenAt.Sub(at) <= agentGrace {
			continue
		}
		out.Findings = append(out.Findings, Finding{CheckID: "VM013", Severity: SevWarning, Kind: KindVM, Object: v.ref(),
			Message: fmt.Sprintf("VM %s is running and its guest agent is not connected (it is not installed, not running, or cannot reach the host).", v.label()),
			Impact:  "KubeVirt cannot show the guest's IP addresses, file systems or operating system, which it reads through the agent.",
			Fix:     "Install and start qemu-guest-agent in the guest, and make sure the VM has the guest-agent channel.",
			DocURL:  docURL("VM013")})
	}
	if unknown > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("VM013 could not tell for %s: the cluster gave no time since when the agent has been missing.", plural(unknown, "running VM", "running VMs")))
	}
	return out
}

func checkVM014(in Input) (out Output) {
	for _, v := range vmsOf(in.Snap) {
		for _, c := range v.vm.List("status", "conditions") {
			if c.Str("type") != "RestartRequired" || c.Str("status") != "True" {
				continue
			}
			why := ""
			if m := c.Str("message"); m != "" {
				why = " The cluster says: " + m
			}
			out.Findings = append(out.Findings, Finding{CheckID: "VM014", Severity: SevWarning, Kind: KindVM, Object: v.ref(),
				Message: fmt.Sprintf("VM %s has a change that waits for a restart.%s", v.label(), why),
				Impact:  "The configuration that was asked for is not what the running VM has.",
				Fix:     "Restart the VM when it suits, so it starts with the new configuration.",
				DocURL:  docURL("VM014")})
		}
	}
	return out
}
