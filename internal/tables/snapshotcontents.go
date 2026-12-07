package tables

import (
	"fmt"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// snapshotContentsTable is "snapshotContents" in data-model.md: the
// VolumeSnapshotContents no VolumeSnapshot is bound to. A content is what holds
// the storage's snapshot; deleting the VolumeSnapshot normally deletes the content,
// and with the Retain policy leaves it, so these are what is left behind.
func snapshotContentsTable() Table {
	return Table{
		ID:    "snapshotContents",
		Title: "Orphaned snapshot contents",
		About: "One row is a VolumeSnapshotContent that no VolumeSnapshot, VM snapshot or group snapshot uses, so it is left behind on the storage. Use the table to find stored snapshots that can be deleted and how much space that could free.",
		Columns: []Column{
			{Key: "name", Search: SearchText, Label: "Content", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The name of the VolumeSnapshotContent.",
				Source:  "metadata.name of the VolumeSnapshotContent.",
				Unknown: "Never. Every object has a name."},
			{Key: "status", Label: "Status", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Orphan: no VolumeSnapshot, VM snapshot or group snapshot uses this content. Waiting to be bound: a pre-provisioned content whose VolumeSnapshot has not been created yet. Being deleted: it has a deletion time. Not known: a kind that could say it is in use could not be read. Only orphans are counted in the totals.",
				Source:  "Worked out by VirtLens from the VolumeSnapshots, VM snapshot contents and group snapshot contents that refer to the content, and from metadata.deletionTimestamp.",
				Unknown: "Never. Every row has one of four values; Not known is a value."},
			{Key: "freesSpace", Label: "Frees space on delete", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Yes when the policy is Delete: deleting this object makes the driver delete the snapshot on the storage. No when it is Retain: the snapshot stays on the storage, and the space is freed only by deleting it there. How much is freed is at most the size: the size is that of the volume, and the space really freed can be smaller (Ceph snapshots share blocks with the volume). Empty for a content that is not an orphan, or whose policy is not known.",
				Source:  "Worked out by VirtLens: for an Orphan row, Yes when spec.deletionPolicy is Delete and No when it is Retain.",
				Unknown: "A dash for a row that is not an Orphan, and when spec.deletionPolicy is neither Delete nor Retain."},
			{Key: "size", Label: "Size", Type: TypeBytes, Unit: "bytes", Default: true, Filter: FilterRange, Sort: true,
				Help:    "The size of the volume the snapshot restores to (restore size). The space the snapshot uses on the storage can be smaller. Empty when the driver did not say.",
				Source:  "status.restoreSize of the VolumeSnapshotContent, in bytes.",
				Unknown: "A dash when the driver gave no size (absent or 0)."},
			{Key: "deletionPolicy", Label: "Deletion policy", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Delete removes the snapshot on the storage when the content is deleted; Retain leaves it there.",
				Source:  "spec.deletionPolicy of the VolumeSnapshotContent.",
				Unknown: "A dash when spec.deletionPolicy is neither Delete nor Retain."},
			{Key: "driver", Label: "Driver", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The CSI driver that made the snapshot.",
				Source:  "spec.driver of the VolumeSnapshotContent.",
				Unknown: "Never. The field is required on a VolumeSnapshotContent."},
			{Key: "snapshotHandle", Label: "Snapshot handle", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The storage driver's own id of the snapshot: what an administrator looks for on the storage to delete it there.",
				Source:  "status.snapshotHandle of the VolumeSnapshotContent, else spec.source.snapshotHandle.",
				Unknown: "A dash when neither is set: the driver has not made the snapshot yet."},
			{Key: "sourceNamespace", Label: "Source namespace", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The namespace of the VolumeSnapshot the content was made for.",
				Source:  "spec.volumeSnapshotRef.namespace of the VolumeSnapshotContent.",
				Unknown: "Never. The field is required on a VolumeSnapshotContent."},
			{Key: "snapshot", Label: "VolumeSnapshot", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "namespace/name of the VolumeSnapshot the content was made for.",
				Source:  "spec.volumeSnapshotRef.namespace and spec.volumeSnapshotRef.name of the VolumeSnapshotContent, as namespace/name.",
				Unknown: "Never. The reference is required on a VolumeSnapshotContent."},
			{Key: "class", Label: "Snapshot class", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The VolumeSnapshotClass of the content.",
				Source:  "spec.volumeSnapshotClassName of the VolumeSnapshotContent.",
				Unknown: "A dash when the content names no class."},
			{Key: "reason", Label: "Why it is an orphan", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "Why the row is listed, and what it means.",
				Source:  "Written by VirtLens together with the Status.",
				Unknown: "Never. Every row has a reason."},
			{Key: "created", Label: "Created", Type: TypeTime, Filter: FilterNone, Sort: true,
				Help:    "When the content was created.",
				Source:  "metadata.creationTimestamp of the VolumeSnapshotContent.",
				Unknown: "A dash when the object carries no creationTimestamp."},
			{Key: "age", Label: "Age", Type: TypeDuration, Unit: "seconds", Default: true, Filter: FilterRange, Sort: true,
				Help:    "Time from the creation of the content to the moment the inventory was read.",
				Source:  "Worked out by VirtLens: the time the inventory was read minus metadata.creationTimestamp.",
				Unknown: "A dash when the creation time or the time the inventory was read is missing, or the read time is before the creation time."},
			{Key: "ready", Label: "Ready", Type: TypeBadge, Filter: FilterEnum, Sort: true,
				Help:    "Ready when the snapshot on the storage can be restored from.",
				Source:  "status.readyToUse of the VolumeSnapshotContent: true shows Ready, false shows Not ready.",
				Unknown: "A dash when the driver has not written status.readyToUse."},
			{Key: "error", Label: "Error", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "What the snapshot controller said went wrong. Addresses in it are replaced.",
				Source:  "status.error.message of the VolumeSnapshotContent, with addresses replaced.",
				Unknown: "A dash when the content reports no error."},
		},
		Needs: snapshot.ResVolumeSnapshotContents,
		Rows:  snapshotContentRows,
		Totals: &TotalsDef{By: []string{"class", "driver", "sourceNamespace"}, Sum: "size", FreesColumn: "freesSpace", FreesValue: "Yes",
			OnlyColumn: "status", OnlyValue: statusOrphan},
		Unreadable: snapshotContentsUnreadable,
		Note:       snapshotContentsNote,
	}
}

// A content is an orphan only if no VolumeSnapshot, in any namespace, is bound to
// it. A view that misses some VolumeSnapshots cannot say so, and a false orphan
// invites someone to delete a snapshot a VolumeSnapshot still needs.
func snapshotContentsUnreadable(s *snapshot.Snapshot) string {
	if s == nil {
		return ""
	}
	partial := !s.Scope.FullRead || s.IsMissing(snapshot.ResVolumeSnapshots) || s.Refused(snapshot.ResVolumeSnapshots)
	for _, r := range s.Scope.Refusals {
		if r.Resource == snapshot.ResVolumeSnapshots {
			partial = true
		}
	}
	if !partial {
		return ""
	}
	return "Not shown: telling which snapshot contents are orphaned needs the VolumeSnapshots of every namespace, and your rights, or this cluster, do not give them. " +
		"A list here could name a content a VolumeSnapshot still uses."
}

// What a content nothing is bound to turns out to be.
const (
	statusOrphan  = "Orphan"
	statusWaiting = "Waiting to be bound"
	statusDeleted = "Being deleted"
	statusUnknown = "Not known"
)

// contentUsers are the kinds besides VolumeSnapshots that can say a content is in
// use: a VM snapshot's content names the volume snapshots it made, and a group
// snapshot's content lists the snapshots of its members.
var contentUsers = []string{snapshot.ResVMSnapshotContents, snapshot.ResVolumeGroupSnapshotContents, snapshot.ResOCPVolumeGroupSnapshotContent}

func kindRefused(s *snapshot.Snapshot, id string) bool {
	if s.Refused(id) {
		return true
	}
	for _, r := range s.Scope.Refusals {
		if r.Resource == id {
			return true
		}
	}
	return false
}

func refusedContentUsers(s *snapshot.Snapshot) []string {
	var out []string
	for _, id := range contentUsers {
		if kindRefused(s, id) {
			out = append(out, id)
		}
	}
	return out
}

func snapshotContentsNote(s *snapshot.Snapshot) string {
	if s == nil || snapshotContentsUnreadable(s) != "" {
		return ""
	}
	if refused := refusedContentUsers(s); len(refused) > 0 {
		var rights, capped []string
		for _, id := range refused {
			if _, ok := s.CappedAt(id); ok {
				capped = append(capped, s.NotListedBecause(id, ""))
			} else {
				rights = append(rights, id)
			}
		}
		var why []string
		if len(rights) > 0 {
			why = append(why, "your rights do not allow listing "+joinWords(rights))
		}
		why = append(why, capped...)
		return upperFirst(strings.Join(why, "; and ")) + ", which can say a content is in use, so the status of every content below is not known and none is counted in the totals."
	}
	return ""
}

func snapshotContentRows(s *snapshot.Snapshot) []Row {
	if s == nil || snapshotContentsUnreadable(s) != "" {
		return nil
	}
	bound := map[string]string{} // namespace/name of a volume snapshot -> the content it says it is bound to
	exists := map[string]bool{}
	for _, v := range s.Of(snapshot.ResVolumeSnapshots) {
		exists[nsName(v)] = true
		bound[nsName(v)] = v.Str("status", "boundVolumeSnapshotContentName")
	}
	// A VM snapshot's content names the volume snapshots it made (in its volume backups
	// and its status) before and while they exist, in its own namespace.
	madeByVMSnapshot := map[string]bool{}
	for _, c := range s.Of(snapshot.ResVMSnapshotContents) {
		ns := c.Str("metadata", "namespace")
		for _, b := range c.List("spec", "volumeBackups") {
			madeByVMSnapshot[ns+"/"+b.Str("volumeSnapshotName")] = true
		}
		for _, st := range c.List("status", "volumeSnapshotStatus") {
			madeByVMSnapshot[ns+"/"+st.Str("volumeSnapshotName")] = true
		}
	}
	inGroup := map[string]bool{} // snapshot handles of group snapshot members
	for _, id := range []string{snapshot.ResVolumeGroupSnapshotContents, snapshot.ResOCPVolumeGroupSnapshotContent} {
		for _, g := range s.Of(id) {
			for _, list := range []string{"volumeSnapshotHandlePairList", "volumeSnapshotInfoList"} {
				for _, m := range g.List("status", list) {
					inGroup[m.Str("snapshotHandle")] = true
				}
			}
			if hs, ok := g.Map("spec", "source", "groupSnapshotHandles")["volumeSnapshotHandles"].([]any); ok {
				for _, h := range hs {
					if str, ok := h.(string); ok {
						inGroup[str] = true
					}
				}
			}
		}
	}
	undecided := len(refusedContentUsers(s)) > 0
	var rows []Row
	for _, c := range s.Of(snapshot.ResVolumeSnapshotContents) {
		name := c.Str("metadata", "name")
		ref := c.Str("spec", "volumeSnapshotRef", "namespace") + "/" + c.Str("spec", "volumeSnapshotRef", "name")
		if exists[ref] && (bound[ref] == "" || bound[ref] == name) {
			continue
		}
		if h := contentHandle(c); madeByVMSnapshot[ref] || (h != "" && inGroup[h]) {
			continue
		}
		status, reason := statusOrphan, fmt.Sprintf("The VolumeSnapshot %s does not exist.", ref)
		switch {
		case exists[ref]:
			reason = fmt.Sprintf("The VolumeSnapshot %s is bound to %s, not to this content.", ref, bound[ref])
		case c.Str("spec", "source", "snapshotHandle") != "":
			status = statusWaiting
			reason = fmt.Sprintf("Pre-provisioned: the VolumeSnapshot %s has not been created yet.", ref)
		}
		switch {
		case c.Str("metadata", "deletionTimestamp") != "":
			status, reason = statusDeleted, "Deletion started at "+c.Str("metadata", "deletionTimestamp")+"."
		case undecided:
			status, reason = statusUnknown, "Not known whether a VM snapshot or group snapshot uses it: a kind that could say so could not be read."
		case status == statusOrphan && policyName(c.Str("spec", "deletionPolicy")) == "Delete":
			reason += " The controller would normally have deleted it already: check the driver."
		}
		rows = append(rows, Row{ID: name, Cells: contentCells(s, c, ref, status, reason)})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}

func contentHandle(c snapshot.Object) string {
	if h := c.Str("status", "snapshotHandle"); h != "" {
		return h
	}
	return c.Str("spec", "source", "snapshotHandle")
}

func contentCells(s *snapshot.Snapshot, c snapshot.Object, ref, status, reason string) map[string]Cell {
	created := c.Str("metadata", "creationTimestamp")
	policy := policyName(c.Str("spec", "deletionPolicy"))
	// Only an orphan's deletion is worth a promise: the others are not the thing to delete.
	frees := Cell(nil)
	if status == statusOrphan {
		switch policy {
		case "Delete":
			frees = "Yes"
		case "Retain":
			frees = "No"
		}
	}
	size, sized := quantityBytes(c, "status", "restoreSize")
	return map[string]Cell{
		"name": c.Str("metadata", "name"), "status": status, "freesSpace": frees, "size": bytesCell(size, sized), "deletionPolicy": policy,
		"driver": nilIfEmpty(c.Str("spec", "driver")), "snapshotHandle": nilIfEmpty(contentHandle(c)),
		"sourceNamespace": nilIfEmpty(c.Str("spec", "volumeSnapshotRef", "namespace")), "snapshot": ref,
		"class": nilIfEmpty(c.Str("spec", "volumeSnapshotClassName")), "reason": reason,
		"created": nilIfEmpty(created), "age": ageCell(s, created), "ready": readyCell(c), "error": errorMessage(c),
	}
}
