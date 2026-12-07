// Package backupcover says, for each VM, whether a KubeVirt snapshot or an OADP/Velero backup
// that VirtLens can see covers it, in the last 48 hours. The backup coverage report and
// the BK001 health check both use it, so the report and the Health view cannot disagree.
//
// VirtLens reads KubeVirt snapshots and OADP/Velero backups and schedules. It does not read
// Veeam, Cohesity, Kasten, IBM Cloud Backup and Recovery or Regional DR, so a VM nothing was
// found for is "no backup VirtLens can see", never "not backed up".
package backupcover

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Window is how old the newest snapshot or completed backup may be and still cover a VM.
const Window = 48 * time.Hour

// What the coverage of one VM is, in the words a person reads.
const (
	CoverBoth     = "Snapshot and backup"
	CoverSnapshot = "Snapshot"
	CoverBackup   = "Backup"
	CoverNone     = "No recent backup VirtLens can see"
	CoverUnknown  = "Not known"
)

// Tools is what VirtLens reads and does not read, as a sentence.
const Tools = "VirtLens reads KubeVirt snapshots and OADP/Velero backups and schedules. It does not read Veeam, Cohesity, Kasten, IBM Cloud Backup and Recovery or Regional DR, so a VM shown as having no recent backup VirtLens can see may still be protected by one of them."

// DisksCaveat goes wherever a backup is said to cover a VM.
const DisksCaveat = "A backup that selects a VM may not hold its disks: Velero and its KubeVirt plug-in decide, volume by volume, which disks are copied, and VirtLens does not read that."

// Velero is how far the cluster's Velero objects could be read.
type Velero int

const (
	// NotInstalled: the cluster does not serve Velero's backups, and no DataProtectionApplication says OADP is meant to be there.
	NotInstalled Velero = iota
	// Read: the backups and schedules were listed.
	Read
	// Unreadable: Velero's objects may exist but were not read; Why says why.
	Unreadable
)

// Backup is one Velero backup that selects a VM.
type Backup struct {
	Name, Phase, Location, Schedule string
	At                              time.Time // when it started
	HasTime                         bool
}

type backup struct {
	Backup
	spec *spec
}

type schedule struct {
	name   string
	paused bool
	spec   *spec
}

// Assessment is what one snapshot says about every VM's coverage.
type Assessment struct {
	// Velero says whether backups were read; VeleroWhy gives the sentence when they could not be.
	Velero    Velero
	VeleroWhy string
	// SnapshotsRead is false when the user may not list VM snapshots; SnapshotsWhy says so.
	SnapshotsRead bool
	SnapshotsWhy  string
	// OADPInstalled is whether a DataProtectionApplication was found.
	OADPInstalled bool
	// TimeKnown is whether the inventory has the time it was taken, without which no age can be told.
	TimeKnown bool

	now       time.Time
	snapshots map[string]time.Time // newest ready VM snapshot by namespace/name
	backups   []*backup
	schedules []*schedule
}

// Assess reads the snapshot once. It does not memoise on the snapshot: a health check calls it
// while the snapshot's memo is held.
func Assess(s *snapshot.Snapshot) *Assessment {
	a := &Assessment{now: s.TakenAt, TimeKnown: !s.TakenAt.IsZero(), snapshots: map[string]time.Time{}}
	a.OADPInstalled = len(s.Of(snapshot.ResDPA)) > 0
	switch {
	case s.Refused(snapshot.ResVMSnapshots):
		a.SnapshotsWhy = s.NotListedBecause(snapshot.ResVMSnapshots, "Your rights do not allow listing VM snapshots") + "."
	default:
		a.SnapshotsRead = true
		a.readSnapshots(s)
	}
	limited := !s.Scope.FullRead && len(s.Scope.Namespaces) > 0
	switch {
	case s.IsUnread(snapshot.ResVeleroBackups):
		a.Velero, a.VeleroWhy = Unreadable, "OADP's backups were not captured in this bundle, so they are not known."
	case s.IsMissing(snapshot.ResVeleroBackups) && a.OADPInstalled:
		a.Velero, a.VeleroWhy = Unreadable, "OADP is installed (a DataProtectionApplication exists) but the cluster does not serve backups.velero.io, so its backups cannot be read."
	case s.IsMissing(snapshot.ResVeleroBackups) && limited:
		a.Velero, a.VeleroWhy = Unreadable, "OADP was not found; a user who cannot read openshift-adp cannot tell whether it is installed, so its backups are not known."
	case s.IsMissing(snapshot.ResVeleroBackups):
		a.Velero = NotInstalled
	case s.Refused(snapshot.ResVeleroBackups):
		a.Velero, a.VeleroWhy = Unreadable, s.NotListedBecause(snapshot.ResVeleroBackups, "Your rights do not allow listing Velero backups")+", so OADP's backups are not known."
	case limited:
		a.Velero, a.VeleroWhy = Unreadable, "Velero keeps its backups in the namespace OADP runs in, which is outside your namespaces, so OADP's backups are not known."
	default:
		a.Velero = Read
		a.readBackups(s)
	}
	return a
}

func parseTime(s string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, s)
	return t, err == nil
}

func (a *Assessment) readSnapshots(s *snapshot.Snapshot) {
	for _, sn := range s.Of(snapshot.ResVMSnapshots) {
		if k := sn.Str("spec", "source", "kind"); k != "" && k != "VirtualMachine" {
			continue
		}
		if ready, _ := sn.Map("status")["readyToUse"].(bool); !ready {
			continue
		}
		at, ok := parseTime(sn.Str("status", "creationTime"))
		if !ok {
			if at, ok = parseTime(sn.Str("metadata", "creationTimestamp")); !ok {
				continue
			}
		}
		key := sn.Str("metadata", "namespace") + "/" + sn.Str("spec", "source", "name")
		if at.After(a.snapshots[key]) {
			a.snapshots[key] = at
		}
	}
}

func (a *Assessment) readBackups(s *snapshot.Snapshot) {
	for _, b := range s.Of(snapshot.ResVeleroBackups) {
		x := &backup{spec: parseSpec(b.Map("spec"))}
		x.Name, x.Phase = b.Str("metadata", "name"), b.Str("status", "phase")
		x.Location = b.Str("metadata", "labels", "velero.io/storage-location")
		if x.Location == "" {
			x.Location = b.Str("spec", "storageLocation")
		}
		x.Schedule = b.Str("metadata", "labels", "velero.io/schedule-name")
		x.At, x.HasTime = parseTime(b.Str("status", "startTimestamp"))
		if !x.HasTime {
			x.At, x.HasTime = parseTime(b.Str("metadata", "creationTimestamp"))
		}
		a.backups = append(a.backups, x)
	}
	for _, sc := range s.Of(snapshot.ResVeleroSchedules) {
		paused, _ := sc.Map("spec")["paused"].(bool)
		a.schedules = append(a.schedules, &schedule{name: sc.Str("metadata", "name"), paused: paused, spec: parseSpec(sc.Map("spec", "template"))})
	}
}

// Result is the coverage of one VM and what it rests on.
type Result struct {
	Coverage string
	// Reason says why the coverage is not known; "" otherwise.
	Reason string
	// Snapshot is the time of the newest ready KubeVirt snapshot of the VM, when it has one.
	Snapshot    time.Time
	HasSnapshot bool
	// Latest is the newest Velero backup that selects the VM, of any phase.
	Latest *Backup
	// LastCompleted is the start of the newest completed backup that selects the VM.
	LastCompleted time.Time
	HasCompleted  bool
	// Caution is a note on a covered VM: a time after the inventory was taken counts as recent, and says so.
	Caution string
	// Schedules are the schedules whose template selects the VM; a paused one says so.
	Schedules []string
}

// Of works out the coverage of the VM.
func (a *Assessment) Of(vm snapshot.Object) Result {
	ns, name := vm.Str("metadata", "namespace"), vm.Str("metadata", "name")
	labels := map[string]string{}
	for k, v := range vm.Map("metadata", "labels") {
		if s, ok := v.(string); ok {
			labels[k] = s
		}
	}
	var r Result
	r.Snapshot, r.HasSnapshot = a.snapshots[ns+"/"+name]
	var undecided []string
	backupRecent := false
	for _, b := range a.backups {
		switch b.spec.selects(ns, labels) {
		case no:
			continue
		case maybe:
			if b.Phase == "Completed" && (!b.HasTime || a.recent(b.At)) {
				undecided = append(undecided, b.Name)
			}
			continue
		}
		if b.HasTime && (r.Latest == nil || b.At.After(r.Latest.At) || b.At.Equal(r.Latest.At) && b.Name > r.Latest.Name) {
			c := b.Backup
			r.Latest = &c
		}
		if b.Phase != "Completed" {
			continue
		}
		if !b.HasTime {
			undecided = append(undecided, b.Name)
			continue
		}
		if !r.HasCompleted || b.At.After(r.LastCompleted) {
			r.LastCompleted, r.HasCompleted = b.At, true
		}
		if a.recent(b.At) {
			backupRecent = true
		}
	}
	seen := map[string]bool{}
	for _, sc := range a.schedules {
		if sc.spec.selects(ns, labels) != yes || seen[sc.name] {
			continue
		}
		seen[sc.name] = true
		label := sc.name
		if sc.paused {
			label += " (paused)"
		}
		r.Schedules = append(r.Schedules, label)
	}
	sort.Strings(r.Schedules)
	sort.Strings(undecided)
	r.Coverage, r.Reason = a.verdict(r, backupRecent, undecided)
	if a.TimeKnown && (r.HasSnapshot && r.Snapshot.After(a.now) || r.HasCompleted && r.LastCompleted.After(a.now)) {
		r.Caution = "A snapshot or backup of this VM is dated after the inventory was taken (a clock running ahead); it is counted as recent."
	}
	return r
}

// recent says the time is inside the window before the inventory was taken. The edge counts.
func (a *Assessment) recent(at time.Time) bool {
	return a.TimeKnown && a.now.Sub(at) <= Window
}

func (a *Assessment) verdict(r Result, backupRecent bool, undecided []string) (string, string) {
	if !a.TimeKnown {
		return CoverUnknown, "The inventory has no time, so the age of a snapshot or a backup cannot be told."
	}
	snapRecent := r.HasSnapshot && a.recent(r.Snapshot)
	switch {
	case snapRecent && backupRecent:
		return CoverBoth, ""
	case snapRecent:
		return CoverSnapshot, ""
	case backupRecent:
		return CoverBackup, ""
	}
	var why []string
	if !a.SnapshotsRead {
		why = append(why, a.SnapshotsWhy)
	}
	if a.Velero == Unreadable {
		why = append(why, a.VeleroWhy)
	}
	if len(undecided) > 0 {
		why = append(why, fmt.Sprintf("%s may cover it, but %s or resources by a pattern VirtLens cannot read.", listNames(undecided), selects(len(undecided))))
	}
	if len(why) == 0 {
		return CoverNone, ""
	}
	return CoverUnknown, strings.Join(why, " ")
}

func selects(n int) string {
	if n == 1 {
		return "it selects namespaces"
	}
	return "each selects namespaces"
}

func listNames(names []string) string {
	if len(names) <= 3 {
		return "Velero backup " + strings.Join(names, ", ")
	}
	return fmt.Sprintf("Velero backups %s and %d more", strings.Join(names[:3], ", "), len(names)-3)
}
