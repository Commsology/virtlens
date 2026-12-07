package health

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

const (
	kindPVC          = "PersistentVolumeClaim"
	kindStorageClass = "StorageClass"
)

func init() {
	register(Check{
		ID: "ST001", Title: "Claim lost or stuck Pending", Kind: KindStorage,
		Run:        checkST001,
		What:       "Reads the claims table. It raises an error for each claim whose status is Lost. It also raises an error for each claim that has been Pending longer than 10 minutes. For a claim on a class with the binding mode WaitForFirstConsumer, it raises a finding only when a running VM uses the claim, because Pending is normal until then.",
		Severities: []Severity{SevError},
		Unknown:    "A Pending claim with no creation time, or whose storage class binding mode cannot be read, is counted as not known and left out. The result carries a notice with the count. If you may not read the claims table, the check does not run and the result says so.",
		Fix:        "For a Lost claim, find out why the volume disappeared. If the data is still on the storage, restore the volume object. Otherwise restore the VM from a backup. For a Pending claim, read the claim's events: the storage class may not exist, may have no capacity, or its driver may be failing.",
	})
	register(Check{
		ID: "ST002", Title: "Data volume failed or restarting", Kind: KindStorage,
		Needs:      []string{snapshot.ResDataVolumes},
		Run:        checkST002,
		What:       "Reads each DataVolume. It raises one finding per data volume whose status.phase is Failed, or whose status.restartCount is greater than 3 (the limit of the CDIDataVolumeUnusualRestartCount alert).",
		Severities: []Severity{SevError},
		Unknown:    "A data volume that reports no restart count is treated as never restarted. If the cluster does not serve DataVolumes or you may not list them, the check does not run and the result says so.",
		Fix:        "Read the data volume's conditions and the importer pod's log. Fix the source address, the credentials or the storage class, then create the data volume again.",
	})
	register(Check{
		ID: "ST003", Title: "Orphaned claim", Kind: KindStorage,
		Run:        checkST003,
		What:       "Reads the Orphan column of the claims table. It raises one warning per claim marked Yes. Claims marked Review (nothing VirtLens can see uses them now, but a migration, a workload scaled to zero or a restore may need them) are one information finding (variant review) for the whole set.",
		Severities: []Severity{SevWarning, SevInfo},
		Unknown:    "A claim whose orphan state cannot be told, because something that would show whether it is used could not be read, is counted as not known. The result carries a notice with the count. If you may not read the claims table, the check does not run and the result says so.",
		Fix:        "Check the claim in the PVCs table (the Orphan reason column). Delete it only when you are sure nothing needs it. For the review set, filter the Orphan column to Review and read each claim's reason before deleting any.",
	})
	register(Check{
		ID: "ST004", Title: "Orphaned snapshot content", Kind: KindSnapshot,
		Run:        checkST004,
		What:       "Reads the snapshot contents table. It raises one finding per VolumeSnapshotContent marked Orphan, which no snapshot refers to. The finding says whether deleting it frees space, from its deletion policy.",
		Severities: []Severity{SevWarning},
		Unknown:    "A content whose state is Not known, because a kind that could show whether a VM snapshot or group snapshot uses it could not be read, is counted. The result carries a notice with the count. If you may not read the table, the check does not run and the result says so.",
		Fix:        "Check the content in the table of orphaned snapshot contents and delete it when nothing needs it. The snapshot driver may have failed to clean up.",
	})
	register(Check{
		ID: "ST005", Title: "Old snapshot", Kind: KindSnapshot,
		Run:        checkST005,
		What:       "Reads the snapshots table. It raises one finding per VM snapshot or volume snapshot older than 30 days. A volume snapshot that a VM snapshot made is counted with that VM snapshot, and snapshots in the openshift-virtualization-os-images namespace are skipped, because the cluster manages them.",
		Severities: []Severity{SevWarning},
		Unknown:    "A snapshot with no creation time is counted and left out. The result carries a notice with the count. If you may not read the snapshots table, the check does not run and the result says so.",
		Fix:        "Delete the snapshot if a newer one or a backup replaces it.",
	})
	register(Check{
		ID: "ST006", Title: "Volume attach or mount failures", Kind: KindStorage,
		Needs:      []string{snapshot.ResEvents},
		Run:        checkST006,
		What:       "Reads Events with the reason FailedAttachVolume or FailedMount that are not of type Normal, from the last 24 hours. It groups them per object, and maps a virt-launcher pod to its VM. It raises one finding per object that names the reasons, the number of events and the time of the latest.",
		Severities: []Severity{SevWarning},
		Unknown:    "An event with no time is counted as inside the window. If the cluster does not serve Events or you may not list them, the check does not run and the result says so.",
		Fix:        "Read the events in the Events table. The volume may still be attached to another node, the storage driver may be down, or the node may have lost its path to the storage.",
	})
	register(Check{
		ID: "ST007", Title: "Ceph health", Kind: KindStorage,
		Needs:      []string{snapshot.ResStorageClasses},
		Run:        checkST007,
		What:       "Reads the Prometheus metrics ceph_health_status and ceph_health_detail. It raises one finding (variant health) for the Ceph cluster: a warning for HEALTH_WARN and an error for HEALTH_ERR. It also raises one finding per raised Ceph health check, an error when that check's severity is HEALTH_ERR and a warning otherwise.",
		Severities: []Severity{SevError, SevWarning},
		Unknown:    "If the cluster has no Ceph storage class (provisioner ending in rbd.csi.ceph.com or cephfs.csi.ceph.com), the check says nothing. If it has one and the Ceph health figure was not read (it needs the right to read cluster-wide metrics), Prometheus cannot be reached, or Prometheus holds no ceph_health_status, the check cannot tell and the result carries a notice. If you may not list storage classes, the check does not run and the result says so.",
		Fix:        "Run ceph health detail in the Ceph tools pod, or read the raised checks, and fix the cause before another failure adds to it. Look each raised check up in the Ceph health checks page that the finding links to.",
	})
	register(Check{
		ID: "ST008", Title: "Storage class near full", Kind: KindStorage,
		Run:        checkST008,
		What:       "Reads the storage classes table, which gives each Ceph class's pool with its used and total space (from ceph_pool_stored and ceph_pool_max_avail). It raises one finding per pool: a warning when the pool is more than 80 percent full and an error when it is more than 90 percent full. Classes that share a pool are one finding. The two limits are common defaults, not read from the cluster.",
		Severities: []Severity{SevError, SevWarning},
		Unknown:    "A class whose pool has no figures in Prometheus is counted, and so is a Ceph class whose parameters name no pool. The result carries a notice for each count. If you may not read the table, the check does not run and the result says so.",
		Fix:        "Add storage to the Ceph cluster or free space (delete orphaned claims and old snapshots). A pool is full well before 100 percent, because Ceph stops writes at its full ratio.",
	})
	register(Check{
		ID: "ST009", Title: "No default virtualization storage class", Kind: KindStorage,
		Needs:      []string{snapshot.ResStorageClasses},
		Run:        checkST009,
		What:       "Reads the annotations of the storage classes. When the cluster has at least one storage class and none carries storageclass.kubevirt.io/is-default-virt-class set to true, it raises one finding for the cluster. The finding says whether a cluster default class exists as the fallback.",
		Severities: []Severity{SevInfo},
		Unknown:    "A cluster with no storage class gives no finding. The check reads one annotation that a class either carries or does not, so it has no other not-known case. If you may not list storage classes, the check does not run and the result says so.",
		Fix:        "Mark the class that VMs use by default with the annotation storageclass.kubevirt.io/is-default-virt-class=true.",
	})
}

// claimPendingLimit is how long a claim may stay Pending before ST001 reports it.
const claimPendingLimit = 10 * time.Minute

// snapshotMaxAge is the age above which ST005 reports a snapshot.
const snapshotMaxAge = 30 * 24 * time.Hour

// bootSourceNamespace holds the golden images OpenShift Virtualization imports
// on a schedule, some as volume snapshots. Their age says nothing about neglect.
const bootSourceNamespace = "openshift-virtualization-os-images"

// importRestartLimit is the restart count above which ST002 reports an import:
// the CDIDataVolumeUnusualRestartCount alert fires above 3.
const importRestartLimit = 3

func pvcRef(ns, name string) ObjectRef { return ObjectRef{Kind: kindPVC, Namespace: ns, Name: name} }

func storageClassNamed(s *snapshot.Snapshot, name string) (snapshot.Object, bool) {
	for _, c := range s.Of(snapshot.ResStorageClasses) {
		if c.Str("metadata", "name") == name {
			return c, true
		}
	}
	return nil, false
}

func defaultStorageClass(s *snapshot.Snapshot) snapshot.Object {
	for _, c := range s.Of(snapshot.ResStorageClasses) {
		for _, k := range []string{"storageclass.kubernetes.io/is-default-class", "storageclass.beta.kubernetes.io/is-default-class"} {
			if c.Str("metadata", "annotations", k) == "true" {
				return c
			}
		}
	}
	return nil
}

func checkST001(in Input) (out Output) {
	rows, ok, notice := rowsOf(in, "pvcs", "ST001 (claims)")
	if notice != "" {
		out.Notices = append(out.Notices, notice)
	}
	if !ok {
		return out
	}
	unknown := 0
	for _, r := range rows {
		ns, name := cellStr(r, "namespace"), cellStr(r, "name")
		key := ns + "/" + name
		switch cellStr(r, "status") {
		case "Lost":
			out.Findings = append(out.Findings, Finding{CheckID: "ST001", Severity: SevError, Kind: KindStorage, Object: pvcRef(ns, name),
				Message: fmt.Sprintf("Claim %s is Lost: the volume it was bound to is gone.", key),
				Impact:  "A VM that uses this claim cannot start, and the data on the volume may be lost.",
				Fix:     "Find out why the volume disappeared (the storage system, a deleted volume object). If the data is still on the storage, restore the volume object; otherwise restore the VM from a backup.",
				DocURL:  docURL("ST001")})
		case "Pending":
			created, err := time.Parse(time.RFC3339, cellStr(r, "created"))
			if err != nil || in.Snap.TakenAt.IsZero() {
				unknown++
				continue
			}
			age := in.Snap.TakenAt.Sub(created)
			if age <= claimPendingLimit {
				continue
			}
			runner := ""
			if mode, known := bindingMode(in.Snap, cellStr(r, "storageClass"), explicitNoClass(in.Snap, ns, name)); !known {
				unknown++
				continue
			} else if mode == "WaitForFirstConsumer" {
				if runner = runningVMOf(in.Snap, ns, cellStr(r, "vm")); runner == "" {
					continue // nothing uses it yet: Pending is what this class does
				}
			}
			msg := fmt.Sprintf("Claim %s has been Pending for %s.", key, durationText(age))
			if cellStr(r, "storageClass") == "" && explicitNoClass(in.Snap, ns, name) {
				msg = fmt.Sprintf("Claim %s has been Pending for %s: it asks for no storage class, so only a volume made by hand can bind it.", key, durationText(age))
			}
			if runner != "" {
				msg = fmt.Sprintf("Claim %s has been Pending for %s although the running VM %s uses it.", key, durationText(age), runner)
			}
			out.Findings = append(out.Findings, Finding{CheckID: "ST001", Severity: SevError, Kind: KindStorage, Object: pvcRef(ns, name),
				Message: msg,
				Impact:  "A VM that uses this claim cannot start, or cannot be created.",
				Fix:     "Read the claim's events: the storage class may not exist, may have no capacity, or its driver may be failing.",
				DocURL:  docURL("ST001")})
		}
	}
	if unknown > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("ST001 (claims) could not tell for %s that are Pending: the claim has no creation time, or the binding mode of its storage class could not be read.", plural(unknown, "claim", "claims")))
	}
	return out
}

// explicitNoClass says the claim sets storageClassName to "": no class, which is
// not the same as leaving it out (then the default class applies).
func explicitNoClass(s *snapshot.Snapshot, ns, name string) bool {
	for _, p := range s.Of(snapshot.ResPVCs) {
		if p.Str("metadata", "namespace") == ns && p.Str("metadata", "name") == name {
			v, has := p.Map("spec")["storageClassName"].(string)
			return has && v == ""
		}
	}
	return false
}

// bindingMode is the volume binding mode of the class a claim names, or of the
// default class when it names none. known is false when the class cannot be read.
func bindingMode(s *snapshot.Snapshot, class string, noClass bool) (mode string, known bool) {
	if class == "" {
		if noClass {
			return "Immediate", true // an explicit empty class asks for no class: only a volume made by hand can bind it
		}
		if c := defaultStorageClass(s); c != nil {
			return c.Str("volumeBindingMode"), true
		}
		return "Immediate", true // no class and no default: nothing will ever bind it
	}
	c, ok := storageClassNamed(s, class)
	if !ok {
		return "", false
	}
	if m := c.Str("volumeBindingMode"); m != "" {
		return m, true
	}
	return "Immediate", true
}

// runningVMOf is the first VM in the comma-separated list of the table's VM
// cell that has an instance in the namespace, or "".
func runningVMOf(s *snapshot.Snapshot, ns, cell string) string {
	for _, vm := range strings.Split(cell, ", ") {
		if vm != "" && s.VMI(ns, vm) != nil {
			return vm
		}
	}
	return ""
}

func durationText(d time.Duration) string {
	switch {
	case d >= 48*time.Hour:
		return fmt.Sprintf("%d days", int(d.Hours()/24))
	case d >= 2*time.Hour:
		return fmt.Sprintf("%d hours", int(d.Hours()))
	}
	return fmt.Sprintf("%d minutes", int(d.Minutes()))
}

func checkST002(in Input) (out Output) {
	for _, d := range in.Snap.Of(snapshot.ResDataVolumes) {
		ns, name := d.Str("metadata", "namespace"), d.Str("metadata", "name")
		restarts, _ := d.Int("status", "restartCount")
		failed := d.Str("status", "phase") == "Failed"
		if !failed && restarts <= importRestartLimit {
			continue
		}
		msg := fmt.Sprintf("Data volume %s/%s failed.", ns, name)
		if !failed {
			msg = fmt.Sprintf("The import of data volume %s/%s has restarted %d times.", ns, name, restarts)
		}
		out.Findings = append(out.Findings, Finding{CheckID: "ST002", Severity: SevError, Kind: KindStorage, Object: ObjectRef{Kind: "DataVolume", Namespace: ns, Name: name},
			Message: msg,
			Impact:  "The VM that needs this disk cannot be created, or starts without its data.",
			Fix:     "Read the data volume's conditions and the importer pod's log; fix the source address, the credentials or the storage class, then create the data volume again.",
			DocURL:  docURL("ST002")})
	}
	return out
}

func checkST003(in Input) (out Output) {
	rows, ok, notice := rowsOf(in, "pvcs", "ST003 (orphaned claims)")
	if notice != "" {
		out.Notices = append(out.Notices, notice)
	}
	if !ok {
		return out
	}
	unknown := 0
	var review []ObjectRef
	var reviewBytes int64
	reviewSized := true
	for _, r := range rows {
		ns, name := cellStr(r, "namespace"), cellStr(r, "name")
		bytes, sized := cellInt(r, "capacity")
		if !sized {
			bytes, sized = cellInt(r, "requested")
		}
		switch cellStr(r, "orphan") {
		case "Yes":
		case "Review":
			review = append(review, pvcRef(ns, name))
			reviewBytes += bytes
			reviewSized = reviewSized && sized
			continue
		case "No":
			continue
		default:
			unknown++
			continue
		}
		size := ""
		if sized {
			size = " of " + sizeText(bytes)
		}
		out.Findings = append(out.Findings, Finding{CheckID: "ST003", Severity: SevWarning, Kind: KindStorage, Object: pvcRef(ns, name),
			Message: fmt.Sprintf("Claim %s/%s%s is an orphan. %s", ns, name, size, cellStr(r, "orphanReason")),
			Impact:  "It holds storage that nothing uses, which is paid for and cannot be given to another VM.",
			Fix:     "Check the claim in the PVCs table (the Orphan reason column), and delete it only when you are sure nothing needs it.",
			DocURL:  docURL("ST003")})
	}
	if len(review) > 0 {
		// Claims for review are one line, not one each: a cluster can hold dozens that no pod
		// mounts now, and each needs a person's look, not a finding of its own.
		size := ""
		if reviewSized {
			size = "; " + sizeText(reviewBytes) + " in all"
		}
		out.Findings = append(out.Findings, Finding{CheckID: "ST003", Variant: "review", Severity: SevInfo, Kind: KindStorage, Object: ObjectRef{Kind: "PersistentVolumeClaims"}, Related: review,
			Message: fmt.Sprintf("%s may be orphans and are for review (%s%s): nothing that VirtLens can see uses them now, but a migration still running, a workload scaled to zero or a restore may need them.", plural(len(review), "claim", "claims"), claimNames(review), size),
			Impact:  "They may hold storage that nothing uses.",
			Fix:     "Open the PVCs table, filter the Orphan column to Review, and read each claim's reason before deleting any.",
			DocURL:  docURL("ST003")})
	}
	if unknown > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("ST003 (orphaned claims) could not tell for %s: something that would show whether it is used could not be read.", plural(unknown, "claim", "claims")))
	}
	return out
}

// claimNames is "ns/a, ns/b and ns/c", at most five of them, then "and N more".
func claimNames(l []ObjectRef) string {
	var n []string
	for _, r := range l {
		n = append(n, r.Namespace+"/"+r.Name)
	}
	if len(n) > 5 {
		return strings.Join(n[:5], ", ") + fmt.Sprintf(" and %d more", len(n)-5)
	}
	return joinAnd(n)
}

func checkST004(in Input) (out Output) {
	rows, ok, notice := rowsOf(in, "snapshotContents", "ST004 (orphaned snapshot contents)")
	if notice != "" {
		out.Notices = append(out.Notices, notice)
	}
	if !ok {
		return out
	}
	unknown := 0
	for _, r := range rows {
		switch cellStr(r, "status") {
		case "Orphan":
		case "Not known":
			unknown++
			continue
		default:
			continue
		}
		name := cellStr(r, "name")
		size := ""
		if n, ok := cellInt(r, "size"); ok {
			size = " of " + sizeText(n)
		}
		frees := "Deleting it may free space, but how much is not known."
		switch cellStr(r, "freesSpace") {
		case "Yes":
			frees = "Deleting it frees space on the storage."
		case "No":
			frees = "Deleting it does not free space: its deletion policy is Retain, so the data stays on the storage."
		}
		out.Findings = append(out.Findings, Finding{CheckID: "ST004", Severity: SevWarning, Kind: KindSnapshot, Object: ObjectRef{Kind: "VolumeSnapshotContent", Name: name},
			Message: fmt.Sprintf("Snapshot content %s%s is an orphan. %s %s", name, size, cellStr(r, "reason"), frees),
			Impact:  "It holds storage that no snapshot refers to.",
			Fix:     "Check the content in the table of orphaned snapshot contents; delete it when nothing needs it. The snapshot driver may have failed to clean up.",
			DocURL:  docURL("ST004")})
	}
	if unknown > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("ST004 (orphaned snapshot contents) could not tell for %s: a kind that could show whether a VM snapshot or group snapshot uses it could not be read.", plural(unknown, "content", "contents")))
	}
	return out
}

func checkST005(in Input) (out Output) {
	rows, ok, notice := rowsOf(in, "snapshots", "ST005 (old snapshots)")
	if notice != "" {
		out.Notices = append(out.Notices, notice)
	}
	if !ok {
		return out
	}
	unknown := 0
	for _, r := range rows {
		kind := cellStr(r, "kind")
		if cellStr(r, "vmSnapshot") != "" || kind != "VMSnapshot" && kind != "VolumeSnapshot" {
			continue // a volume snapshot a VM snapshot made is counted with that VM snapshot
		}
		if cellStr(r, "namespace") == bootSourceNamespace {
			continue // the boot sources a DataImportCron keeps: the cluster, not a person, makes and removes them
		}
		age, known := cellInt(r, "age")
		if !known {
			unknown++
			continue
		}
		if time.Duration(age)*time.Second <= snapshotMaxAge {
			continue
		}
		ns, name := cellStr(r, "namespace"), cellStr(r, "name")
		ref := ObjectRef{Kind: "VolumeSnapshot", Namespace: ns, Name: name}
		what := "Volume snapshot"
		if kind == "VMSnapshot" {
			ref.Kind, what = "VirtualMachineSnapshot", "VM snapshot"
		}
		of := ""
		if vm := cellStr(r, "vm"); vm != "" {
			of = " of " + vm
		}
		out.Findings = append(out.Findings, Finding{CheckID: "ST005", Severity: SevWarning, Kind: KindSnapshot, Object: ref,
			Message: fmt.Sprintf("%s %s/%s%s is %d days old (VirtLens reports a snapshot older than 30 days).", what, ns, name, of, age/86400),
			Impact:  "A snapshot grows as the disk changes, so an old one takes more storage and slows the disk; it is also not a recent restore point.",
			Fix:     "Delete the snapshot if a newer one or a backup replaces it.",
			DocURL:  docURL("ST005")})
	}
	if unknown > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("ST005 (old snapshots) could not tell for %s: they have no creation time.", plural(unknown, "snapshot", "snapshots")))
	}
	return out
}

var attachReasons = map[string]bool{"FailedAttachVolume": true, "FailedMount": true}

func checkST006(in Input) (out Output) {
	type group struct {
		ref     ObjectRef
		reasons map[string]bool
		events  int
		latest  time.Time
	}
	groups := map[string]*group{}
	var order []string
	for _, e := range in.Snap.Of(snapshot.ResEvents) {
		if !attachReasons[e.Str("reason")] || e.Str("type") == "Normal" {
			continue
		}
		at, hasTime := snapshot.EventTime(e)
		if hasTime && !in.Snap.TakenAt.IsZero() && at.Before(in.Snap.TakenAt.Add(-snapshot.EventWindow)) {
			continue
		}
		ns := e.Str("metadata", "namespace")
		kind, obj := e.Str("involvedObject", "kind"), e.Str("involvedObject", "name")
		ref := ObjectRef{Kind: kind, Namespace: ns, Name: obj}
		switch kind {
		case "Pod":
			if vm, ok := launcherVMName(obj); ok {
				ref = ObjectRef{Kind: kindVM, Namespace: ns, Name: vm}
			}
		case "VirtualMachineInstance", "VirtualMachine":
			ref.Kind = kindVM
		}
		key := ref.Kind + "/" + ns + "/" + ref.Name
		g := groups[key]
		if g == nil {
			g = &group{ref: ref, reasons: map[string]bool{}}
			groups[key] = g
			order = append(order, key)
		}
		g.reasons[e.Str("reason")] = true
		g.events++
		if hasTime && at.After(g.latest) {
			g.latest = at
		}
	}
	sort.Strings(order)
	for _, key := range order {
		g := groups[key]
		var reasons []string
		for r := range g.reasons {
			reasons = append(reasons, r)
		}
		sort.Strings(reasons)
		latest := ""
		if !g.latest.IsZero() {
			latest = ", the latest at " + g.latest.UTC().Format("2006-01-02 15:04 UTC")
		}
		running := ""
		if g.ref.Kind == kindVM && in.Snap.VMI(g.ref.Namespace, g.ref.Name) != nil {
			running = " The VM has an instance now, so the failure may have passed."
		}
		out.Findings = append(out.Findings, Finding{CheckID: "ST006", Severity: SevWarning, Kind: KindStorage, Object: g.ref,
			Message: fmt.Sprintf("%s %s: %s in the last 24 hours (%s)%s.%s", g.ref.Kind, objectLabel(g.ref), plural(g.events, "event", "events"), strings.Join(reasons, ", "), latest, running),
			Impact:  "The VM cannot start, or cannot get its disk, while the volume cannot be attached or mounted.",
			Fix:     "Read the events in the Events table: the volume may still be attached to another node, the storage driver may be down, or the node may have lost its path to the storage.",
			DocURL:  docURL("ST006")})
	}
	return out
}

func objectLabel(r ObjectRef) string {
	if r.Namespace == "" {
		return r.Name
	}
	return r.Namespace + "/" + r.Name
}

// launcherVMName is the VM a virt-launcher pod runs, from the pod's name:
// virt-launcher-<VM>-<five characters>.
func launcherVMName(pod string) (string, bool) {
	rest, ok := strings.CutPrefix(pod, "virt-launcher-")
	if !ok {
		return "", false
	}
	i := strings.LastIndex(rest, "-")
	if i <= 0 {
		return "", false
	}
	return rest[:i], true
}

func isCephClass(c snapshot.Object) bool {
	p := c.Str("provisioner")
	return strings.HasSuffix(p, "rbd.csi.ceph.com") || strings.HasSuffix(p, "cephfs.csi.ceph.com")
}

func checkST007(in Input) (out Output) {
	status, known := in.Sample.CephHealth()
	if !known {
		hasClass := false
		for _, c := range in.Snap.Of(snapshot.ResStorageClasses) {
			hasClass = hasClass || isCephClass(c)
		}
		if !hasClass {
			return out // no Ceph here: nothing to check, and nothing wrong
		}
		why := sampleProblem(in.Sample)
		switch {
		case why != "":
		case !in.Sample.Asked("m15-ceph-health"):
			why = "the Ceph health figure was not read (it is read only with the right to read cluster-wide metrics)"
		default:
			why = "Prometheus holds no ceph_health_status"
		}
		out.Notices = append(out.Notices, "ST007 (Ceph health) could not tell: this cluster has a Ceph storage class, but "+why+".")
		return out
	}
	ref := ObjectRef{Kind: "CephCluster"}
	if status > 0 {
		sev, word := SevWarning, "HEALTH_WARN"
		if status >= 2 {
			sev, word = SevError, "HEALTH_ERR"
		}
		out.Findings = append(out.Findings, Finding{CheckID: "ST007", Variant: "health", Severity: sev, Kind: KindStorage, Object: ref,
			Message: fmt.Sprintf("Ceph reports %s.", word),
			Impact:  "The storage under the VMs' disks is at risk: reads and writes may slow down, stop, or lose redundancy.",
			Fix:     "Run `ceph health detail` in the Ceph tools pod, or read the raised checks below, and fix the cause before another failure adds to it.",
			DocURL:  docURL("ST007")})
	}
	for _, c := range in.Sample.CephChecks() {
		sev := SevWarning
		if c.Severity == "HEALTH_ERR" {
			sev = SevError
		}
		out.Findings = append(out.Findings, Finding{CheckID: "ST007", Variant: c.Name, Severity: sev, Kind: KindStorage, Object: ref,
			Message: fmt.Sprintf("Ceph health check %s is raised (%s).", c.Name, c.Severity),
			Impact:  "The cluster's storage is degraded in the way this check names.",
			Fix:     "Look the check up in the Ceph health checks page (the link), and read its detail with `ceph health detail`.",
			DocURL:  docURL("ST007")})
	}
	return out
}

// Ceph pool usage above which ST008 warns and reports an error.
const (
	poolWarnPercent  = 80
	poolErrorPercent = 90
)

func checkST008(in Input) (out Output) {
	rows, ok, notice := rowsOf(in, "storageClasses", "ST008 (storage class near full)")
	if notice != "" {
		out.Notices = append(out.Notices, notice)
	}
	if !ok {
		return out
	}
	type pool struct {
		classes     []string
		used, total int64
	}
	pools := map[string]*pool{}
	var order []string
	unknown, noPool := 0, 0
	for _, r := range rows {
		p := cellStr(r, "pool")
		if p == "" {
			if strings.HasSuffix(cellStr(r, "provisioner"), "ceph.com") {
				noPool++ // a Ceph class whose parameters name no pool: its usage is not known
			}
			continue
		}
		used, okU := cellInt(r, "used")
		total, okC := cellInt(r, "capacity")
		if !okU || !okC || total <= 0 {
			unknown++
			continue
		}
		g := pools[p]
		if g == nil {
			g = &pool{used: used, total: total}
			pools[p] = g
			order = append(order, p)
		}
		g.classes = append(g.classes, cellStr(r, "name"))
	}
	sort.Strings(order)
	for _, name := range order {
		g := pools[name]
		var sev Severity
		switch {
		case g.used*100 > g.total*poolErrorPercent:
			sev = SevError
		case g.used*100 > g.total*poolWarnPercent:
			sev = SevWarning
		default:
			continue
		}
		sort.Strings(g.classes)
		f := Finding{CheckID: "ST008", Variant: name, Severity: sev, Kind: KindStorage,
			Impact: "When the pool is full, writes fail: VMs see disk errors and may stop.",
			Fix:    "Add storage to the Ceph cluster or free space (delete orphaned claims and old snapshots, listed above); a pool is full well before 100 % because Ceph stops writes at its full ratio.",
			DocURL: docURL("ST008")}
		pct := float64(g.used) * 100 / float64(g.total)
		if len(g.classes) == 1 {
			f.Object = ObjectRef{Kind: kindStorageClass, Name: g.classes[0]}
			f.Message = fmt.Sprintf("The Ceph pool %s of storage class %s is %.0f %% full (%s of %s). VirtLens warns above 80 %% and reports an error above 90 %%, common defaults, not read from the cluster.", name, g.classes[0], pct, sizeText(g.used), sizeText(g.total))
		} else {
			f.Object = ObjectRef{Kind: "StorageClasses"}
			for _, c := range g.classes {
				f.Related = append(f.Related, ObjectRef{Kind: kindStorageClass, Name: c})
			}
			f.Message = fmt.Sprintf("The Ceph pool %s, shared by storage classes %s, is %.0f %% full (%s of %s). VirtLens warns above 80 %% and reports an error above 90 %%, common defaults, not read from the cluster.", name, joinAnd(g.classes), pct, sizeText(g.used), sizeText(g.total))
		}
		out.Findings = append(out.Findings, f)
	}
	if unknown > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("ST008 (storage class near full) could not tell for %s: Prometheus has no figures for its Ceph pool.", plural(unknown, "storage class", "storage classes")))
	}
	if noPool > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("ST008 (storage class near full) could not tell for %s: its parameters name no Ceph pool.", plural(noPool, "Ceph storage class", "Ceph storage classes")))
	}
	return out
}

func joinAnd(l []string) string {
	if len(l) < 2 {
		return strings.Join(l, "")
	}
	return strings.Join(l[:len(l)-1], ", ") + " and " + l[len(l)-1]
}

func checkST009(in Input) (out Output) {
	classes := in.Snap.Of(snapshot.ResStorageClasses)
	if len(classes) == 0 {
		return out
	}
	for _, c := range classes {
		if c.Str("metadata", "annotations", "storageclass.kubevirt.io/is-default-virt-class") == "true" {
			return out
		}
	}
	fallback := "There is no default storage class either, so a disk made without a class stays Pending."
	if d := defaultStorageClass(in.Snap); d != nil {
		fallback = fmt.Sprintf("Disks made without a class use the cluster default, %s, which may not suit VMs.", d.Str("metadata", "name"))
	}
	out.Findings = append(out.Findings, Finding{CheckID: "ST009", Severity: SevInfo, Kind: KindStorage, Object: ObjectRef{Kind: kindStorageClass},
		Message: "No storage class is the default for virtualization (none carries storageclass.kubevirt.io/is-default-virt-class). " + fallback,
		Impact:  "Users pick a class by hand and can pick one that does not suit VMs (for example one that cannot be live-migrated).",
		Fix:     "Mark the class VMs use by default with the annotation storageclass.kubevirt.io/is-default-virt-class=true.",
		DocURL:  docURL("ST009")})
	return out
}
