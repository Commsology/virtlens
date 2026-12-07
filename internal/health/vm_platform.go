package health

import (
	"fmt"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func init() {
	register(Check{
		ID: "VM016", Title: "Failed live migration", Kind: KindVM,
		Needs:      []string{snapshot.ResVMIMs},
		Run:        checkVM016,
		What:       "Reads the VirtualMachineInstanceMigration objects. It raises one finding per VM that had one or more failed live migrations (phase Failed, or migrationState.failed true) that ended in the last 7 days. The finding gives the count, the latest time and the failure reason when there is one.",
		Severities: []Severity{SevWarning},
		Unknown:    "If the snapshot has no time, the last 7 days cannot be told, the check does not run and the result carries a notice. A failed migration with no usable time is counted and left out, and the result carries a notice with the count. If the cluster does not serve migrations or you may not list them, the check does not run and the result says so.",
		Fix:        "Read the failed migration's reason and the virt-launcher log on the source node, and fix it before the next drain.",
	})
	register(Check{
		ID: "VM018", Title: "VM on an old launcher", Kind: KindVM,
		Needs:      []string{snapshot.ResVMs, snapshot.ResVMIs},
		Run:        checkVM018,
		What:       "Reads the label kubevirt.io/outdatedLauncherImage on each VM instance. It raises one finding per VM whose instance has that label, which KubeVirt sets when the launcher pod is from before the last KubeVirt update.",
		Severities: []Severity{SevWarning},
		Unknown:    "A VM with no running instance is not looked at. The check reads only that label. If you may not list VMs or instances, the check does not run and the result says so.",
		Fix:        "Live-migrate or restart the VM so that it gets a current launcher. Check the KubeVirt workload update strategy if VMs are not moved on their own.",
	})
	register(Check{
		ID: "VM019", Title: "Deprecated machine type", Kind: KindVM,
		Needs:      []string{snapshot.ResVMs},
		Run:        checkVM019,
		What:       "Reads each VM's machine type (the instance's status.machine.type, else the VM template's domain.machine.type) and asks Prometheus whether the libvirt on the VM's node marks that type as deprecated. It raises one finding per VM whose machine type is deprecated.",
		Severities: []Severity{SevInfo},
		Unknown:    "The deprecated machine types are a cluster-wide figure. If it was not read (not asked, or you have only namespace metrics), or Prometheus cannot be reached, the VMs are counted as not known and left out. The result carries a notice with the count and the reason.",
		Fix:        "Change the VM's machine type to a current one, or remove it so that KubeVirt picks the newest, and restart the VM.",
	})
}

const migrationWindow = 7 * 24 * time.Hour

// migrationEnded is when a migration ended, else the last phase change, else
// when it was created.
func migrationEnded(m snapshot.Object) (time.Time, bool) {
	for _, s := range []string{m.Str("status", "migrationState", "endTimestamp")} {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			return t, true
		}
	}
	var last time.Time
	for _, p := range m.List("status", "phaseTransitionTimestamps") {
		if t, err := time.Parse(time.RFC3339, p.Str("phaseTransitionTimestamp")); err == nil && t.After(last) {
			last = t
		}
	}
	if !last.IsZero() {
		return last, true
	}
	t, err := time.Parse(time.RFC3339, m.Str("metadata", "creationTimestamp"))
	return t, err == nil
}

func checkVM016(in Input) (out Output) {
	if in.Snap.TakenAt.IsZero() {
		out.Notices = append(out.Notices, "VM016 was not checked: the snapshot has no time, so the last 7 days cannot be told.")
		return out
	}
	type rec struct {
		count  int
		latest time.Time
		reason string
	}
	by := map[string]*rec{}
	var order []string
	undated := 0
	for _, m := range in.Snap.Of(snapshot.ResVMIMs) {
		failed, _ := m.Map("status", "migrationState")["failed"].(bool)
		if m.Str("status", "phase") != "Failed" && !failed {
			continue
		}
		vm := m.Str("spec", "vmiName")
		if vm == "" {
			continue
		}
		at, ok := migrationEnded(m)
		if !ok {
			undated++
			continue
		}
		if in.Snap.TakenAt.Sub(at) > migrationWindow {
			continue
		}
		key := m.Str("metadata", "namespace") + "/" + vm
		r := by[key]
		if r == nil {
			r = &rec{}
			by[key] = r
			order = append(order, key)
		}
		r.count++
		if at.After(r.latest) {
			r.latest = at
			r.reason = m.Str("status", "migrationState", "failureReason")
		}
	}
	for _, key := range order {
		r := by[key]
		ns, name, _ := strings.Cut(key, "/")
		why := "the cluster gave no reason"
		if r.reason != "" {
			why = "reason: " + r.reason
		}
		out.Findings = append(out.Findings, Finding{CheckID: "VM016", Severity: SevWarning, Kind: KindVM, Object: ObjectRef{Kind: kindVM, Namespace: ns, Name: name},
			Message: fmt.Sprintf("Live migration of VM %s failed %s in the last 7 days; the latest was on %s (%s).", key, plural(r.count, "time", "times"), r.latest.UTC().Format("2006-01-02 15:04 UTC"), why),
			Impact:  "Node maintenance is at risk: a drain that has to move this VM may fail or wait.",
			Fix:     "Read the failed migration's reason and the virt-launcher log on the source node; fix it before the next drain.",
			DocURL:  docURL("VM016")})
	}
	if undated > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("VM016 could not date %s, so they are not counted.", plural(undated, "failed migration", "failed migrations")))
	}
	return out
}

func checkVM018(in Input) (out Output) {
	for _, v := range vmsOf(in.Snap) {
		if !v.running() || !v.vmi.Has("metadata", "labels", "kubevirt.io/outdatedLauncherImage") {
			continue
		}
		out.Findings = append(out.Findings, Finding{CheckID: "VM018", Severity: SevWarning, Kind: KindVM, Object: v.ref(),
			Message: fmt.Sprintf("VM %s runs in a launcher pod from before the last KubeVirt update.", v.label()),
			Impact:  "The VM does not have the fixes and features of the current launcher until it is moved or restarted.",
			Fix:     "Live-migrate or restart the VM so it gets a current launcher; check the KubeVirt workload update strategy if VMs are not moved on their own.",
			DocURL:  docURL("VM018")})
	}
	return out
}

func checkVM019(in Input) (out Output) {
	unknown := 0
	for _, v := range vmsOf(in.Snap) {
		mt := v.vmi.Str("status", "machine", "type")
		if mt == "" {
			mt = v.tpl.Str("domain", "machine", "type")
		}
		if mt == "" {
			continue
		}
		bad, known := in.Sample.DeprecatedMachineType(mt, v.vmi.Str("status", "nodeName"))
		if !known {
			unknown++
			continue
		}
		if !bad {
			continue
		}
		out.Findings = append(out.Findings, Finding{CheckID: "VM019", Severity: SevInfo, Kind: KindVM, Object: v.ref(),
			Message: fmt.Sprintf("VM %s uses the machine type %s, which its node's libvirt marks as deprecated.", v.label(), mt),
			Impact:  "It will break on a future upgrade: a newer node may not support the type, so the VM may fail to migrate or to start.",
			Fix:     "Change the machine type of the VM to a current one (or remove it so KubeVirt picks the newest), and restart the VM.",
			DocURL:  docURL("VM019")})
	}
	if unknown > 0 {
		why := "no metrics were read for this snapshot"
		if p := sampleProblem(in.Sample); p != "" {
			why = p
		} else if in.Sample != nil {
			why = "the deprecated machine types are a cluster-wide figure that was not read for this snapshot (it was not asked, or the user has only namespace metrics)"
		}
		out.Notices = append(out.Notices, fmt.Sprintf("VM019 (deprecated machine type) could not tell for %s: %s.", plural(unknown, "VM", "VMs"), why))
	}
	return out
}
