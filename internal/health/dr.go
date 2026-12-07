package health

import (
	"fmt"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/drcover"
	"github.com/neil1taylor/virtlens/internal/notknown"
)

func init() {
	register(Check{
		ID: "DR001", Title: "VM in Regional DR whose data is not in sync or not synced recently", Kind: KindStorage,
		Run:        checkDR001,
		What:       "Looks at each VM that a Regional DR volume replication group lists on this cluster. It raises one finding for a VM when the group's DataProtected condition is False, when the VM's newest sync is older than twice the group's schedule interval (Primary groups only), or when the group lists some of the VM's disks but not all of them. A group in the Secondary role is not judged. When the cluster does not serve the volume replication group resource, Regional DR is not installed and the check does nothing.",
		Severities: []Severity{SevWarning},
		Unknown:    "If the volume replication groups were not captured or you may not list them, the check does not run and the result carries a notice that says so. A VM that a group in a namespace you cannot read may list is counted as not known. The notice gives the count and the reason, and each finding says how many more VMs could not be checked. The check does not show whether the peer cluster can start the VM.",
		Fix:        "Look at the volume replication group named in the finding on this cluster, and at the DRPlacementControl on the hub cluster. The check cannot show whether the peer can start the VM.",
	})
	register(Check{
		ID: "DR002", Title: "Disk made from a snapshot that Regional DR cannot protect", Kind: KindStorage,
		Run:        checkDR002,
		What:       "Looks at each VM's disks that were made from a snapshot in a namespace that Regional DR covers. It raises one finding per VM when the replication class does not set flattenMode to force, and the replication group does not report that disk as in sync. Ceph CSI cannot enable replication on such a disk unless its RBD parent is mirrored. When the cluster does not serve the volume replication group resource, the check does nothing.",
		Severities: []Severity{SevWarning},
		Unknown:    "If the volume replication groups were not captured or you may not list them, the check does not run and the result carries a notice that says so. A disk whose replication class cannot be read is counted as not known, with the reason in a notice, and each finding says how many more disks could not be checked. VirtLens cannot read an RBD image's parent. It reads only that the disk was made from a snapshot.",
		Fix:        "Set flattenMode to force in the VolumeReplicationClass (and in the VolumeGroupReplicationClass, if one is used) that protects the disk, or flatten the disk.",
	})
}

// drNotice says a DR check could not tell, once for the cluster when the volume replication groups could not
// be read, and once for the VMs a limited user's namespaces leave unknown.
func drNotice(check string, a *drcover.Assessment, unknown int, reasons map[string]bool) []string {
	var out []string
	if a.Regional.State == drcover.ProdNotKnown {
		out = append(out, fmt.Sprintf("%s was not checked: %s", check, a.Regional.Why))
		return out
	}
	if unknown > 0 {
		var why []string
		for r := range reasons {
			why = append(why, r)
		}
		sort.Strings(why)
		out = append(out, fmt.Sprintf("%s could not tell for %s: %s", check, plural(unknown, "VM", "VMs"), strings.Join(why, " ")))
	}
	return out
}

func checkDR001(in Input) (out Output) {
	a := drcover.Assess(in.Snap)
	if a.Regional.State == drcover.ProdNotInstalled {
		return out
	}
	unknown, reasons := 0, map[string]bool{}
	for _, v := range vmsOf(in.Snap) {
		r := a.Of(v.vm)
		if r.Regional.State == drcover.RDUnknown {
			unknown++
			reasons[r.Regional.Why] = true
		}
		if len(r.Regional.Issues) == 0 {
			continue
		}
		var details []string
		for _, i := range r.Regional.Issues {
			details = append(details, i.Detail)
		}
		out.Findings = append(out.Findings, Finding{CheckID: "DR001", Severity: SevWarning, Kind: KindStorage, Object: v.ref(),
			Message: fmt.Sprintf("%s is in Regional DR on this cluster. %s", v.label(), strings.Join(details, " ")),
			Impact:  "A failover may start the VM from older data than the schedule plans for, or the disks may not be replicating.",
			Fix:     "Look at the volume replication group " + r.Regional.Group + " on this cluster and at the DRPlacementControl on the hub. " + drcover.Proof + " VirtLens does not show whether the peer can start the VM.",
			DocURL:  docURL("DR001")})
	}
	alsoOn(&out, 0, unknown, vmNoun)
	out.Notices = append(out.Notices, drNotice("DR001 (Regional DR protection)", a, unknown, reasons)...)
	return out
}

func checkDR002(in Input) (out Output) {
	a := drcover.Assess(in.Snap)
	if a.Regional.State == drcover.ProdNotInstalled {
		return out
	}
	unknownDisks, unknownVMs, reasons := 0, 0, map[string]bool{}
	for _, v := range vmsOf(in.Snap) {
		r := a.Of(v.vm)
		var flagged, classes []string
		unknownHere := false
		for _, c := range r.Clones {
			switch c.Flatten {
			case drcover.FlattenNever:
				if c.Protected == "True" {
					continue // the group reports the disk in sync, so its replication works
				}
				flagged = append(flagged, c.Claim)
				classes = append(classes, c.Classes...)
			case drcover.FlattenUnknown:
				unknownDisks++
				unknownHere = true
				reasons[c.Why] = true
			}
		}
		if unknownHere {
			unknownVMs++
		}
		if len(flagged) == 0 {
			continue
		}
		out.Findings = append(out.Findings, Finding{CheckID: "DR002", Severity: SevWarning, Kind: KindStorage, Object: v.ref(),
			Message: fmt.Sprintf("%s: %s made from a snapshot in a namespace Regional DR covers, and the replication class %s does not set flattenMode to force.",
				v.label(), map[bool]string{true: "disk " + strings.Join(flagged, ", ") + " was", false: "disks " + strings.Join(flagged, ", ") + " were"}[len(flagged) == 1], strings.Join(uniqueSorted(classes), ", ")),
			Impact: "Ceph CSI refuses to enable replication on a disk that has an RBD parent unless the class forces flattening or the parent is itself mirrored, so where the parent is not mirrored replication cannot be enabled on the disk.",
			Fix: "Set flattenMode to force in the VolumeReplicationClass (and the VolumeGroupReplicationClass, if one is used) that protects the disk, or flatten the disk. " +
				"VirtLens cannot read an RBD image's parent; it reads that the disk was made from a snapshot.",
			DocURL: docURL("DR002")})
	}
	if a.Regional.State != drcover.ProdNotKnown {
		alsoOn(&out, 0, unknownDisks, notknown.Noun{One: "disk", Many: "disks"})
	}
	out.Notices = append(out.Notices, drNotice("DR002 (disks Regional DR cannot protect)", a, 0, nil)...)
	if a.Regional.State != drcover.ProdNotKnown && unknownDisks > 0 {
		var why []string
		for r := range reasons {
			why = append(why, r)
		}
		sort.Strings(why)
		out.Notices = append(out.Notices, fmt.Sprintf("DR002 (disks Regional DR cannot protect) could not tell for %s: %s", plural(unknownDisks, "disk", "disks"), strings.Join(why, " ")))
	}
	return out
}

func uniqueSorted(in []string) []string {
	sort.Strings(in)
	var out []string
	for i, v := range in {
		if i == 0 || v != in[i-1] {
			out = append(out, v)
		}
	}
	return out
}
