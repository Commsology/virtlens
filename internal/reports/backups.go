package reports

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/backupcover"
	"github.com/neil1taylor/virtlens/internal/notknown"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// Backups is the id of the backup coverage report and of its table.
const Backups = "backups"

// windowHours is the window a snapshot or a completed backup covers a VM for, in the words of the page.
var windowHours = int(backupcover.Window.Hours())

func backupsTable() tables.Table {
	return tables.Table{
		ID:    Backups,
		Title: "Backup coverage",
		About: "One row is one VM. The table says whether a recent KubeVirt snapshot or a recent OADP/Velero backup that VirtLens can see covers the VM. It does not read other backup tools.",
		Columns: []tables.Column{
			{Key: "vm", Label: "VM", Type: tables.TypeLink, Default: true, Filter: tables.FilterText, Sort: true, Search: tables.SearchText,
				LinkTable: "vms", LinkColumn: "name", Help: "Opens the VM in the VMs table.",
				Source: "metadata.name of the VirtualMachine.", Unknown: "Never. Every VM has a name."},
			{Key: "namespace", Label: "Namespace", Type: tables.TypeString, Default: true, Filter: tables.FilterEnum, Sort: true, Help: "The namespace the VM is in.",
				Source: "metadata.namespace of the VirtualMachine.", Unknown: "Never. Every VM has a namespace."},
			{Key: "status", Label: "Status", Type: tables.TypeBadge, Default: true, Filter: tables.FilterEnum, Sort: true,
				Help:   "The VM's status. A stopped VM is listed: its disks can still be lost.",
				Source: "status.printableStatus of the VirtualMachine.", Unknown: "A dash when the VirtualMachine has no printable status."},
			{Key: "coverage", Label: "Coverage", Type: tables.TypeBadge, Default: true, Filter: tables.FilterEnum, Sort: true,
				Help: fmt.Sprintf("Snapshot: a ready KubeVirt snapshot of the VM is at most %d hours old. Backup: a completed OADP/Velero backup that selects the VM is at most %d hours old. "+
					"No recent backup VirtLens can see: neither. That does not mean the VM is unprotected. %s %s Not known: the answer needs something VirtLens could not read, and the reason column says what.",
					windowHours, windowHours, backupcover.Tools, backupcover.DisksCaveat),
				Source: "Rule: the newest ready VirtualMachineSnapshot of the VM (status.readyToUse and status.creationTime) and the newest Completed Velero Backup that selects the VM (status.startTimestamp), each tested against the 48-hour window before the inventory was taken.", Unknown: "Never. When the answer cannot be reached the word is Not known, not an empty cell."},
			{Key: "snapshot", Label: "Newest snapshot", Type: tables.TypeTime, Default: true, Filter: tables.FilterNone, Sort: true,
				Help:   "When the newest ready KubeVirt snapshot of the VM was taken. Empty when it has none.",
				Source: "status.creationTime (else metadata.creationTimestamp) of the newest VirtualMachineSnapshot of the VM that is ready to use.", Unknown: "A dash when the VM has no ready snapshot, or when snapshots could not be read."},
			{Key: "snapshotAge", Label: "Snapshot age", Type: tables.TypeDuration, Unit: "seconds", Filter: tables.FilterRange, Sort: true,
				Help:   "Time from that snapshot to the moment the inventory was read.",
				Source: "The time the inventory was taken minus the time of the newest ready snapshot.", Unknown: "A dash when the VM has no ready snapshot, or the inventory has no time."},
			{Key: "backup", Label: "Newest backup", Type: tables.TypeString, Default: true, Filter: tables.FilterText, Sort: true,
				Help:   "The newest OADP/Velero backup that selects the VM, of any phase: its namespace is included and not excluded, its resources include VMs, and the VM's labels match its label selector. Empty when none does, or when OADP's backups could not be read.",
				Source: "metadata.name of the newest Velero Backup, of any phase, that selects the VM: its spec includes the VM's namespace and does not exclude it, its included resources include VMs, and its label selector matches the VM's labels.", Unknown: "A dash when no backup selects the VM, or when Velero's backups could not be read."},
			{Key: "backupPhase", Label: "Backup phase", Type: tables.TypeBadge, Default: true, Filter: tables.FilterEnum, Sort: true,
				Help:   "The phase of that backup. Only a Completed backup covers a VM; a PartiallyFailed or Failed one does not.",
				Source: "status.phase of that backup.", Unknown: "A dash when there is no such backup, or it has no phase."},
			{Key: "lastCompleted", Label: "Last completed backup", Type: tables.TypeTime, Default: true, Filter: tables.FilterNone, Sort: true,
				Help:   "When the newest completed backup that selects the VM started. Velero decides, volume by volume, which disks a backup copies; VirtLens does not read that, so a backup that selects a VM may not hold its disks.",
				Source: "status.startTimestamp (else metadata.creationTimestamp) of the newest Velero Backup in phase Completed that selects the VM.", Unknown: "A dash when no completed backup selects the VM, or when Velero's backups could not be read."},
			{Key: "location", Label: "Storage location", Type: tables.TypeString, Filter: tables.FilterEnum, Sort: true,
				Help:   "The Velero backup storage location of the newest backup.",
				Source: "The velero.io/storage-location label (else spec.storageLocation) of that backup.", Unknown: "A dash when there is no such backup, or it names no location."},
			{Key: "schedule", Label: "Schedule", Type: tables.TypeString, Default: true, Filter: tables.FilterText, Sort: true,
				Help:   "The Velero schedules whose template selects the VM. A paused schedule says so: it makes no backups.",
				Source: "metadata.name of each Velero Schedule whose spec.template selects the VM, with (paused) when spec.paused is true.", Unknown: "A dash when no schedule selects the VM, or when Velero's schedules could not be read."},
			{Key: "reason", Label: "Reason", Type: tables.TypeString, Default: true, Filter: tables.FilterText, Sort: true,
				Help:   "Why the coverage is not known, or a caution about a known one (a time after the inventory was taken counts as recent). Empty otherwise.",
				Source: "A sentence the report writes: why coverage is not known, or a caution that a snapshot or backup is dated after the inventory was taken.", Unknown: "A dash when coverage is known and there is nothing to caution about."},
		},
		Needs: snapshot.ResVMs,
		Optional: []tables.Optional{
			{Resource: snapshot.ResVMSnapshots, Instead: "snapshot coverage is not known"},
			{Resource: snapshot.ResVeleroBackups, Instead: "OADP's backups are not known"},
		},
		Rows: backupRows,
		Note: backupNote,
	}
}

// backupNote is what the page says about the evidence: what is read, what is not, and what could not be read.
func backupNote(s *snapshot.Snapshot) string {
	a := backupcover.Assess(s)
	parts := []string{backupcover.Tools, backupcover.DisksCaveat,
		fmt.Sprintf("A snapshot or a completed backup covers a VM when it is at most %d hours old.", windowHours)}
	switch a.Velero {
	case backupcover.NotInstalled:
		parts = append(parts, "OADP is not installed on this cluster (the cluster does not serve backups.velero.io), so this report uses KubeVirt snapshots only.")
	case backupcover.Unreadable:
		parts = append(parts, a.VeleroWhy)
	}
	if !a.SnapshotsRead {
		parts = append(parts, a.SnapshotsWhy)
	}
	if sc := scopeOf(s); sc != "" {
		parts = append(parts, sc)
	}
	return strings.Join(parts, " ")
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func timeCell(t time.Time, ok bool) tables.Cell {
	if !ok {
		return nil
	}
	return t.UTC().Format(time.RFC3339)
}

func backupRows(s *snapshot.Snapshot) []tables.Row {
	if s == nil {
		return nil
	}
	a := backupcover.Assess(s)
	var rows []tables.Row
	for _, vm := range s.VMs() {
		ns, name := vm.Str("metadata", "namespace"), vm.Str("metadata", "name")
		r := a.Of(vm)
		c := map[string]tables.Cell{
			"vm": name, "namespace": ns, "status": nilIfEmpty(vm.Str("status", "printableStatus")), "coverage": r.Coverage,
			"snapshot": timeCell(r.Snapshot, r.HasSnapshot), "snapshotAge": nil,
			"backup": nil, "backupPhase": nil, "lastCompleted": timeCell(r.LastCompleted, r.HasCompleted), "location": nil,
			"schedule": nil, "reason": nilIfEmpty(firstNonEmpty(r.Reason, r.Caution)),
		}
		if r.HasSnapshot && a.TimeKnown {
			c["snapshotAge"] = int64(s.TakenAt.Sub(r.Snapshot) / time.Second)
		}
		if r.Latest != nil {
			c["backup"], c["backupPhase"], c["location"] = r.Latest.Name, nilIfEmpty(r.Latest.Phase), nilIfEmpty(r.Latest.Location)
		}
		if len(r.Schedules) > 0 {
			c["schedule"] = strings.Join(r.Schedules, ", ")
		}
		rows = append(rows, tables.Row{ID: ns + "/" + name, Cells: c})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}

func buildBackups(s *snapshot.Snapshot) Report {
	a := backupcover.Assess(s)
	counts := map[string]int{}
	var none []string
	vms := backupRows(s)
	for _, r := range vms {
		cov, _ := r.Cells["coverage"].(string)
		counts[cov]++
		if cov == backupcover.CoverNone {
			none = append(none, r.ID)
		}
	}
	n := len(vms)
	r := Report{}
	backupsKnown, snapshotsKnown := a.Velero != backupcover.Unreadable, a.SnapshotsRead
	card := func(id, label string, v int, known bool, reason string) Card {
		if !known {
			return unknownCard(id, label, reason)
		}
		return countCard(id, label, v)
	}
	either := a.VeleroWhy
	if !snapshotsKnown {
		either = a.SnapshotsWhy
	}
	why := reasonsWhere(vms, "coverage", backupcover.CoverUnknown)
	r.Summary.Cards = []Card{
		countCard("vms", "VMs", n),
		withNote(card("both", "VMs with a snapshot and a backup", counts[backupcover.CoverBoth], backupsKnown && snapshotsKnown, either), backupcover.DisksCaveat),
		snapshotOnlyCard(counts[backupcover.CoverSnapshot], a),
		withNote(card("backup", "VMs with a backup only", counts[backupcover.CoverBackup], backupsKnown && snapshotsKnown, either), backupcover.DisksCaveat),
		foundCard("none", "VMs with no recent backup VirtLens can see", counts[backupcover.CoverNone], n, counts[backupcover.CoverUnknown], vmNoun, why),
		countCard("notknown", "VMs whose coverage is not known", counts[backupcover.CoverUnknown]),
	}
	if n == 0 {
		r.Sentences = []string{"There are no VMs to cover."}
		return r
	}
	unknown := counts[backupcover.CoverUnknown]
	head := notknown.Headline{
		Found: counts[backupcover.CoverNone], Total: n, Unknown: unknown, Thing: vmNoun,
		Have:    notknown.Noun{One: noBackupSeen, Many: noBackupSeenMany},
		Checked: "for a recent backup", Reason: why,
	}.Sentence()
	if unknown < n {
		head += " That does not mean no tool protects them. " + toolsLeftOut
	}
	r.Sentences = []string{head}
	if len(none) > 0 {
		shown := none
		if len(shown) > 3 {
			shown = shown[:3]
		}
		rest := ""
		if len(none) > 3 {
			rest = fmt.Sprintf(" and %d more", len(none)-3)
		}
		r.Sentences = append(r.Sentences, "They include "+strings.Join(shown, ", ")+rest+".")
	}
	if counts[backupcover.CoverBoth]+counts[backupcover.CoverBackup] > 0 {
		r.Sentences = append(r.Sentences, backupcover.DisksCaveat)
	}
	if unknown > 0 && unknown < n {
		r.Sentences = append(r.Sentences, "The reason column says what could not be read.")
	}
	return r
}

// snapshotOnlyCard counts the VMs with a recent KubeVirt snapshot and no backup VirtLens can see. The snapshot list is
// the evidence, so the count is known whenever it was read. When Velero's backups were not, the count still stands for
// what was read, and the note says a VM counted here may also have a backup.
func snapshotOnlyCard(n int, a *backupcover.Assessment) Card {
	const label = "VMs with a snapshot only"
	if !a.SnapshotsRead {
		return unknownCard("snapshot", label, a.SnapshotsWhy)
	}
	c := countCard("snapshot", label, n)
	if a.Velero == backupcover.Unreadable {
		c.Note = "Counted from the KubeVirt snapshots that were read. A VM counted here may also have a backup: " + a.VeleroWhy
	}
	return c
}

var noBackupSeen, noBackupSeenMany = fmt.Sprintf("has no recent backup VirtLens can see (none in the last %d hours)", windowHours),
	fmt.Sprintf("have no recent backup VirtLens can see (none in the last %d hours)", windowHours)

// toolsLeftOut is the end of the summary's first sentence.
const toolsLeftOut = "VirtLens does not read Veeam, Cohesity, Kasten, IBM Cloud Backup and Recovery or Regional DR."
