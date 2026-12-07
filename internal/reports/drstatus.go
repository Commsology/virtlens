package reports

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/drcover"
	"github.com/neil1taylor/virtlens/internal/notknown"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// DRStatus is the id of the DR and backup status report and of its table.
const DRStatus = "drStatus"

// What the "seen" column says when nothing was found, and when something could not be read.
const (
	seenNothing = "No DR or backup VirtLens can see"
	seenUnknown = "Not known"
)

func drStatusTable() tables.Table {
	return tables.Table{
		ID:    DRStatus,
		Title: "DR and backup status",
		About: "One row is one VM. The table gathers what VirtLens can read that covers the VM: Regional DR replication groups, Kasten policies and restore points, KubeVirt snapshots and OADP backups. It also says that IBM Cloud Backup and Recovery cannot be read from the cluster.",
		Columns: []tables.Column{
			{Key: "vm", Label: "VM", Type: tables.TypeLink, Default: true, Filter: tables.FilterText, Sort: true, Search: tables.SearchText,
				LinkTable: "vms", LinkColumn: "name", Help: "Opens the VM in the VMs table.",
				Source: "metadata.name of the VirtualMachine.", Unknown: "Never. Every VM has a name."},
			{Key: "namespace", Label: "Namespace", Type: tables.TypeString, Default: true, Filter: tables.FilterEnum, Sort: true, Help: "The namespace the VM is in.",
				Source: "metadata.namespace of the VirtualMachine.", Unknown: "Never. Every VM has a namespace."},
			{Key: "status", Label: "Status", Type: tables.TypeBadge, Filter: tables.FilterEnum, Sort: true, Help: "The VM's status. A stopped VM is listed: its disks can still be lost.",
				Source: "status.printableStatus of the VirtualMachine.", Unknown: "A dash when the VirtualMachine has no printable status."},
			{Key: "seen", Label: "What VirtLens sees", Type: tables.TypeString, Default: true, Filter: tables.FilterEnum, Sort: true,
				Help: "What VirtLens read that covers the VM: Regional DR (a replication group lists its disks), a Kasten policy or restore point, a recent KubeVirt snapshot, a recent OADP backup. " +
					"No DR or backup VirtLens can see: nothing it reads covers the VM. That does not mean the VM is unprotected. " + drcover.Tools + " Not known: the answer needs something VirtLens could not read, and the reason column says what.",
				Source: "Rule: the words Regional DR, Kasten policy, Kasten restore point, Snapshot and Backup for each kind that covers the VM, from the columns of this row; else Not known when any of the three could not be read; else No DR or backup VirtLens can see.", Unknown: "Never. When nothing can be said the cell holds the words Not known or No DR or backup VirtLens can see."},
			{Key: "regional", Label: "Regional DR", Type: tables.TypeBadge, Default: true, Filter: tables.FilterEnum, Sort: true,
				Help:   "Whether a Regional DR volume replication group on this cluster lists the VM's disks. " + drcover.Proof + " Not installed: the cluster does not serve the kind. Not known: it could not be read.",
				Source: "Whether a VolumeReplicationGroup on the cluster lists the VM's disks: the claims named in the VM's spec.template.spec.volumes and spec.dataVolumeTemplates are matched with the claims the group lists.", Unknown: "Never. The cell holds a state: Not installed, Not known, No persistent disk, No replication group lists its disks, and the others."},
			{Key: "role", Label: "Role", Type: tables.TypeBadge, Default: true, Filter: tables.FilterEnum, Sort: true, Help: "Primary: this cluster runs the VM and replicates it to its peer. Secondary: this cluster holds the copy. Empty when the group does not say.",
				Source: "status.state of the VolumeReplicationGroup that lists the VM's disks.", Unknown: "A dash when no replication group lists the VM's disks, when Regional DR is not installed or could not be read, or when the group does not say. It is also empty when the groups that list the disks give different roles."},
			{Key: "group", Label: "Replication group", Type: tables.TypeString, Filter: tables.FilterText, Sort: true, Help: "The volume replication group that lists the VM's disks, or the one in its namespace.",
				Source: "metadata.name of each VolumeReplicationGroup that lists the VM's disks, or the one that covers the VM's namespace.", Unknown: "A dash when no group lists the disks or covers the namespace, or when Regional DR could not be read."},
			{Key: "interval", Label: "Schedule", Type: tables.TypeString, Filter: tables.FilterEnum, Sort: true, Help: "How often the group replicates, as the group writes it (5m, 1h, 1d). Empty when it does not say.",
				Source: "spec.async.schedulingInterval of the VolumeReplicationGroup.", Unknown: "A dash when no replication group lists the VM's disks, when Regional DR is not installed or could not be read, or when the group does not say. It is also empty when the groups give different intervals."},
			{Key: "lastSync", Label: "Last sync", Type: tables.TypeTime, Default: true, Filter: tables.FilterNone, Sort: true,
				Help:   "When the oldest of the VM's listed disks last finished a sync to the peer, as the group reports it. Empty when it does not say. A sync that finished does not show the peer can start the VM.",
				Source: "The oldest last-sync time of the VM's listed disks, as the VolumeReplicationGroup reports it; the group's own time when no disk has one.", Unknown: "A dash when no replication group lists the VM's disks, when Regional DR is not installed or could not be read, or when the group does not say."},
			{Key: "protected", Label: "Group reports data protected", Type: tables.TypeBadge, Filter: tables.FilterEnum, Sort: true,
				Help:   "The group's DataProtected condition for the VM's disks: True means the group says the data is in complete sync with its peer; False means it does not. Empty when the group does not say.",
				Source: "The DataProtected condition of the VolumeReplicationGroup for the VM's disks: False if any says False, True when every one says True.", Unknown: "A dash when no replication group lists the VM's disks, when Regional DR is not installed or could not be read, or when the group does not say. It is also empty when the group sets no DataProtected condition."},
			{Key: "cloneDisks", Label: "Disks made from a snapshot", Type: tables.TypeString, Filter: tables.FilterText, Sort: true,
				Help:   "A disk made from a snapshot of another has an RBD parent, and replication cannot be enabled on it until it is flattened. VirtLens cannot read the parent; it reads what makes one, and whether the replication class sets flattenMode to force.",
				Source: "The VM's claims that were made from a snapshot of another (an RBD parent), with the replication class's flattenMode (spec.parameters), when replication cannot be enabled on them until flattened.", Unknown: "A dash when no disk is in that state, or when no group lists the disks."},
			{Key: "kasten", Label: "Kasten", Type: tables.TypeBadge, Default: true, Filter: tables.FilterEnum, Sort: true,
				Help:   "A policy selects it: a Kasten policy with a backup action, which Kasten has validated, selects the VM. Kasten's own selectors are read by its documented rules; one VirtLens cannot decide leaves the VM not known.",
				Source: "Whether a Kasten Policy selects the VM: the policy's selectors are read by Kasten's documented rules, and the policy must have a backup action and be valid.", Unknown: "Never. The cell holds a state: Not installed, Not known, No policy selects it, and the others."},
			{Key: "kastenPolicies", Label: "Kasten policies", Type: tables.TypeString, Filter: tables.FilterText, Sort: true, Help: "The policies that select the VM. A paused one says so: it takes no backups.",
				Source: "metadata.name of each Kasten Policy that selects the VM, with (paused) or on-demand when it takes no scheduled backups.", Unknown: "A dash when no policy selects the VM, or when Kasten could not be read."},
			{Key: "kastenRestorePoint", Label: "Newest Kasten restore point", Type: tables.TypeTime, Filter: tables.FilterNone, Sort: true,
				Help:   "The action time of the newest restore point that holds the VM or its whole namespace. A restore point may not hold every disk of the VM.",
				Source: "The action time of the newest Kasten RestorePoint that holds the VM or its whole namespace.", Unknown: "A dash when no restore point holds the VM, or when restore points could not be read."},
			{Key: "kastenExport", Label: "Kasten export profile", Type: tables.TypeString, Filter: tables.FilterText, Sort: true, Help: "The profile a selecting policy exports to. Empty when none does.",
				Source: "The export profile named by the export action of a Kasten Policy that selects the VM.", Unknown: "A dash when no selecting policy has an export action."},
			{Key: "brs", Label: "IBM Cloud Backup and Recovery", Type: tables.TypeBadge, Default: true, Filter: tables.FilterEnum, Sort: true,
				Help:   "Not visible from the cluster: IBM's components run here, but the protection groups, schedules and recovery points are kept in IBM's service, so which VMs it covers cannot be read. No component found: no pod runs where IBM's install puts its connector and agent.",
				Source: "Whether pods run where IBM's install puts its connector and its agent (the connector's namespace, and namespaces named brs-backup-agent followed by an id). IBM's protection groups are kept in IBM's service and are not read.", Unknown: "Never. The cell holds a state: Not visible from the cluster, No component found or Not known."},
			{Key: "oadp", Label: "KubeVirt snapshot and OADP", Type: tables.TypeBadge, Filter: tables.FilterEnum, Sort: true, Help: "The Backup coverage report's answer for the VM (the same code).",
				Source: "The coverage column of the Backup coverage report for the VM (the same code).", Unknown: "Never. The cell holds the same coverage words as the Backup coverage report, including Not known."},
			{Key: "oadpLast", Label: "Last completed OADP backup", Type: tables.TypeTime, Filter: tables.FilterNone, Sort: true, Help: "From the Backup coverage report.",
				Source: "The last completed backup column of the Backup coverage report for the VM.", Unknown: "A dash when no completed Velero backup selects the VM, or when Velero's backups could not be read."},
			{Key: "reason", Label: "Reason", Type: tables.TypeString, Default: true, Filter: tables.FilterText, Sort: true,
				Help:   "Why something is not known, or a caution about a known answer. Empty otherwise.",
				Source: "A sentence the report writes: why Regional DR, Kasten or OADP coverage is not known, or a caution that a snapshot or backup is dated after the inventory was taken.", Unknown: "A dash when nothing is unknown for the VM and there is nothing to caution about."},
		},
		Needs: snapshot.ResVMs,
		Optional: []tables.Optional{
			{Resource: snapshot.ResVolumeReplicationGroups, Instead: "Regional DR is not known"},
			{Resource: snapshot.ResVolumeReplications, Instead: "the replication class of a disk is not known"},
			{Resource: snapshot.ResVolumeReplicationClasses, Instead: "flattenMode is not known"},
			{Resource: snapshot.ResVolumeGroupReplications, Instead: "the group replication of a disk is not known"},
			{Resource: snapshot.ResVolumeGroupReplicationClasses, Instead: "flattenMode of a group class is not known"},
			{Resource: snapshot.ResKastenPolicies, Instead: "Kasten is not known"},
			{Resource: snapshot.ResKastenRestorePoints, Instead: "the newest Kasten restore point is not known"},
			{Resource: snapshot.ResPods, Instead: "IBM Cloud Backup and Recovery's components are not known"},
			{Resource: snapshot.ResVMSnapshots, Instead: "snapshot coverage is not known"},
			{Resource: snapshot.ResVeleroBackups, Instead: "OADP's backups are not known"},
		},
		Rows: drRows,
		Note: drNote,
	}
}

// drNote is what the page says about the evidence: what is read, what is not, and what could not be read.
func drNote(s *snapshot.Snapshot) string {
	a := drcover.Assess(s)
	parts := []string{drcover.Tools, drcover.Proof, drcover.HotPlug}
	for _, p := range []drcover.Product{a.Regional, a.Kasten, a.BRS} {
		if p.State != drcover.ProdRead && p.State != drcover.ProdFound && p.Why != "" {
			parts = append(parts, p.Why)
		}
	}
	if sc := scopeOf(s); sc != "" {
		parts = append(parts, sc)
	}
	return strings.Join(parts, " ")
}

func timeOf(t time.Time, ok bool) tables.Cell { return timeCell(t, ok) }

// seenOf is what VirtLens read that covers the VM.
func seenOf(r drcover.Result) string {
	var parts []string
	if r.Regional.State == drcover.RDInGroup || r.Regional.State == drcover.RDPartly {
		parts = append(parts, "Regional DR")
	}
	switch r.Kasten.State {
	case drcover.KPolicy:
		parts = append(parts, "Kasten policy")
	case drcover.KRestoreOnly:
		parts = append(parts, "Kasten restore point")
	}
	switch r.OADP.Coverage {
	case "Snapshot and backup":
		parts = append(parts, "Snapshot", "Backup")
	case "Snapshot":
		parts = append(parts, "Snapshot")
	case "Backup":
		parts = append(parts, "Backup")
	}
	if len(parts) > 0 {
		return strings.Join(parts, ", ")
	}
	if r.Regional.State == drcover.RDUnknown || r.Kasten.State == drcover.KUnknown || r.OADP.Coverage == "Not known" {
		return seenUnknown
	}
	return seenNothing
}

func cloneText(clones []drcover.Clone) string {
	var parts []string
	for _, c := range clones {
		switch c.Flatten {
		case drcover.FlattenNever:
			if c.Protected == "True" {
				continue
			}
			parts = append(parts, fmt.Sprintf("%s (made from a snapshot; class %s does not set flattenMode to force)", c.Claim, strings.Join(c.Classes, ", ")))
		case drcover.FlattenUnknown:
			parts = append(parts, fmt.Sprintf("%s (made from a snapshot; flattenMode is not known: %s)", c.Claim, c.Why))
		}
	}
	return strings.Join(parts, "; ")
}

func drRows(s *snapshot.Snapshot) []tables.Row {
	if s == nil {
		return nil
	}
	a := drcover.Assess(s)
	var rows []tables.Row
	for _, vm := range s.VMs() {
		ns, name := vm.Str("metadata", "namespace"), vm.Str("metadata", "name")
		r := a.Of(vm)
		var reasons []string
		if r.Regional.State == drcover.RDUnknown && r.Regional.Why != "" {
			reasons = append(reasons, r.Regional.Why)
		}
		if r.Kasten.Why != "" && r.Kasten.State != drcover.KNotInstalled {
			reasons = append(reasons, r.Kasten.Why)
		}
		if r.OADP.Coverage == "Not known" && r.OADP.Reason != "" {
			reasons = append(reasons, r.OADP.Reason)
		}
		if r.OADP.Caution != "" {
			reasons = append(reasons, r.OADP.Caution)
		}
		c := map[string]tables.Cell{
			"vm": name, "namespace": ns, "status": nilIfEmpty(vm.Str("status", "printableStatus")), "seen": seenOf(r),
			"regional": r.Regional.State, "role": nilIfEmpty(r.Regional.Role), "group": nilIfEmpty(r.Regional.Group), "interval": nilIfEmpty(r.Regional.Interval),
			"lastSync": timeOf(r.Regional.LastSync, r.Regional.HasSync), "protected": nilIfEmpty(r.Regional.Protected), "cloneDisks": nilIfEmpty(cloneText(r.Clones)),
			"kasten": r.Kasten.State, "kastenPolicies": nilIfEmpty(strings.Join(r.Kasten.Policies, ", ")), "kastenRestorePoint": timeOf(r.Kasten.LastRestore, r.Kasten.HasRestore),
			"kastenExport": nilIfEmpty(r.Kasten.Export), "brs": r.BRS, "oadp": r.OADP.Coverage, "oadpLast": timeOf(r.OADP.LastCompleted, r.OADP.HasCompleted),
			"reason": nilIfEmpty(strings.Join(reasons, " ")),
		}
		rows = append(rows, tables.Row{ID: ns + "/" + name, Cells: c})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}

func buildDRStatus(s *snapshot.Snapshot) Report {
	a := drcover.Assess(s)
	rows := drRows(s)
	counts := map[string]int{}
	for _, r := range rows {
		for _, k := range []string{"regional", "kasten", "seen"} {
			v, _ := r.Cells[k].(string)
			counts[k+"/"+v]++
		}
	}
	n := len(rows)
	rep := Report{}
	regionalFound := counts["regional/"+drcover.RDInGroup] + counts["regional/"+drcover.RDPartly]
	regionalUnknown, kastenUnknown := counts["regional/"+drcover.RDUnknown], counts["kasten/"+drcover.KUnknown]
	regionalWhy, kastenWhy := reasonsWhere(rows, "regional", drcover.RDUnknown), reasonsWhere(rows, "kasten", drcover.KUnknown)
	productCard := func(id, label string, p drcover.Product, count, unknown int, why string) Card {
		if p.State == drcover.ProdNotKnown {
			return unknownCard(id, label, p.Why)
		}
		return foundCard(id, label, count, n, unknown, vmNoun, why)
	}
	seenUnknownN := counts["seen/"+seenUnknown]
	seenWhy := reasonsWhere(rows, "seen", seenUnknown)
	rep.Summary.Cards = []Card{
		countCard("vms", "VMs", n),
		withNote(productCard("regional", "VMs whose disks a replication group lists", a.Regional, regionalFound, regionalUnknown, regionalWhy), drcover.Proof),
		productCard("kasten", "VMs a Kasten policy selects", a.Kasten, counts["kasten/"+drcover.KPolicy], kastenUnknown, kastenWhy),
		foundCard("none", "VMs with no DR or backup VirtLens can see", counts["seen/"+seenNothing], n, seenUnknownN, vmNoun, seenWhy),
		countCard("notknown", "VMs whose answer is not known", counts["seen/"+seenUnknown]),
	}
	if n == 0 {
		rep.Sentences = []string{"There are no VMs to cover."}
		return rep
	}
	line := func(p drcover.Product, count, unknown int, why string, have notknown.Noun, checked string) string {
		if p.State == drcover.ProdRead {
			return notknown.Headline{Found: count, Total: n, Unknown: unknown, Thing: vmNoun,
				Have: have, Checked: checked, Reason: why}.Sentence()
		}
		return p.Why
	}
	none := notknown.Headline{Found: counts["seen/"+seenNothing], Total: n, Unknown: seenUnknownN, Thing: vmNoun,
		Have:    notknown.Noun{One: "has no DR or backup VirtLens can see", Many: "have no DR or backup VirtLens can see"},
		Checked: "for DR or a backup", Reason: seenWhy}.Sentence()
	if seenUnknownN < n {
		none += " That does not mean no tool protects them. VirtLens does not read the hub's DRPlacementControl objects, IBM's protection groups, Veeam, Cohesity, Trilio or RackWare."
	}
	rep.Sentences = []string{
		"Regional DR: " + line(a.Regional, regionalFound, regionalUnknown, regionalWhy, notknown.Noun{One: "has disks a replication group on this cluster lists", Many: "have disks a replication group on this cluster lists"}, "for Regional DR"),
		"Kasten: " + line(a.Kasten, counts["kasten/"+drcover.KPolicy], kastenUnknown, kastenWhy, notknown.Noun{One: "is selected by a policy that Kasten uses", Many: "are selected by a policy that Kasten uses"}, "for a Kasten policy"),
		a.BRS.Why,
		none,
	}
	if seenUnknownN > 0 && seenUnknownN < n {
		rep.Sentences = append(rep.Sentences, "The reason column says what could not be read.")
	}
	return rep
}
