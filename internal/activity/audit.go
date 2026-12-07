package activity

import (
	"fmt"
	"strings"

	"github.com/neil1taylor/virtlens/internal/auditlog"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// AuditScope says whose audit lines to read for one VM: the VM, and the live migrations
// and VM snapshots the snapshot holds for it, which are named by the cluster or the user
// and not after the VM. false when the snapshot has no such VM.
func AuditScope(s *snapshot.Snapshot, namespace, vm string) (auditlog.Scope, bool) {
	if s == nil {
		return auditlog.Scope{}, false
	}
	found := false
	for _, v := range s.VMs() {
		if v.Str("metadata", "namespace") == namespace && v.Str("metadata", "name") == vm {
			found = true
		}
	}
	if !found {
		return auditlog.Scope{}, false
	}
	d := load(s)
	sc := auditlog.Scope{Namespace: namespace, VM: vm}
	for _, m := range d.migs[key(namespace, vm)] {
		sc.Migrations = append(sc.Migrations, cellStr(m.Cells["name"]))
	}
	for _, sn := range d.snaps[key(namespace, vm)] {
		if cellStr(sn.Cells["kind"]) == "VMSnapshot" {
			sc.Snapshots = append(sc.Snapshots, cellStr(sn.Cells["name"]))
		}
	}
	return sc, true
}

// audited is what a request in the audit log is, as a row: its task, the family of object
// row it may be the same thing as, and whether it is listed at all. Only requests that
// change something a person would ask about are listed; the cluster's own updates to a VM
// are reconciliation, one for every change of its status, and are left out.
func audited(e auditlog.Entry) (task, family string, ok bool) {
	switch e.Resource {
	case "virtualmachines":
		switch e.Subresource {
		case "start":
			return "Started", famStart, true
		case "stop":
			return "Stopped", famStop, true
		case "restart":
			return "Restarted", famStart, true
		case "migrate":
			return "Migration", famMigration, true
		case "pause":
			return "Paused", "", true
		case "unpause":
			return "Unpaused", "", true
		case "":
			switch e.Verb {
			case "create":
				return "Created", famCreate, true
			case "delete":
				return "Deleted", "", true
			case "update", "patch":
				return "Changed", "", !e.Cluster
			}
		}
	case "virtualmachineinstances":
		switch e.Subresource {
		case "pause":
			return "Paused", "", true
		case "unpause":
			return "Unpaused", "", true
		}
	case "virtualmachineinstancemigrations":
		if e.Verb == "create" && e.Subresource == "" {
			return "Migration", famMigration, true
		}
	case "virtualmachinesnapshots":
		if e.Verb == "create" && e.Subresource == "" {
			return "Snapshot", famSnapshot, true
		}
	}
	return "", "", false
}

func refusal(code int) bool { return code == 401 || code == 403 }

// withAudit adds what the audit log says. A request that worked is folded into the row of
// the object that records the same thing (same family, inside its span give or take two
// minutes) and names who did it, unless that row already names someone; a request that did
// not work (refused, or failed) is a row of its own, for nothing it asked for happened.
func withAudit(rs []*row, a *auditlog.Result, ns, vm string) []*row {
	if a == nil || a.State != auditlog.Read {
		return rs
	}
	for _, e := range a.Entries {
		task, family, ok := audited(e)
		if !ok {
			continue
		}
		if e.Code != 0 && e.Code < 400 {
			if t := auditTarget(rs, family, e); t != nil {
				if t.initiator == "" {
					credit(t, e)
				}
				t.source = addSource(t.source, "Audit log")
				if t.auditID == "" {
					t.auditID, t.client = e.ID, e.Client
				}
				continue
			}
		}
		r := point(&row{family: family, task: task, source: "Audit log", namespace: ns, vm: vm}, e.At, true)
		credit(r, e)
		switch {
		case e.Code == 0:
			// No data is not success: a record with no response says nothing of whether it worked.
			r.detail = "The audit log records no response for this request, so whether it worked is not known."
		case refusal(e.Code):
			r.outcome, r.detail = "Refused", refusedText(e)
		case e.Code >= 400:
			r.outcome, r.detail = "Failed", fmt.Sprintf("The request failed (HTTP %d)%s", e.Code, tail(e.Message))
		default:
			r.outcome, r.detail = "Succeeded", fmt.Sprintf("%s requested (HTTP %d)", task, e.Code)
		}
		rs = append(rs, r)
	}
	return rs
}

func tail(msg string) string {
	if msg == "" {
		return "."
	}
	return ": " + msg
}

func refusedText(e auditlog.Entry) string {
	return fmt.Sprintf("Refused (HTTP %d)%s", e.Code, tail(e.Message))
}

func auditTarget(rs []*row, family string, e auditlog.Entry) *row {
	if family == "" {
		return nil
	}
	var named *row
	for _, r := range rs {
		if r.family != family || !r.hasAt || e.At.Before(r.from.Add(-slack)) || e.At.After(r.to.Add(slack)) {
			continue
		}
		if r.initiator == "" {
			return r
		}
		if named == nil {
			named = r
		}
	}
	if named != nil && e.Cluster {
		return named // the row already names the cluster or MTV: the audit entry only adds its ID
	}
	return nil
}

// credit names who made the request on the row, and says how that is known.
func credit(r *row, e auditlog.Entry) {
	r.client, r.auditID = e.Client, e.ID
	switch {
	case e.Cluster:
		r.initiator = cluster
		r.basis = fmt.Sprintf("The cluster's audit log (audit ID %s) records this request from %s, a service account of the platform, not a person.", e.ID, e.User)
	case e.ActedThrough != "":
		r.initiator = e.User
		r.basis = fmt.Sprintf("The cluster's audit log (audit ID %s) records this request made by %s on behalf of %s, so it is credited to %s. Made with a %s client.", e.ID, e.ActedThrough, e.User, e.User, strings.ToLower(e.Client))
	default:
		r.initiator = e.User
		r.basis = fmt.Sprintf("The cluster's audit log (audit ID %s) records this request from %s. Made with a %s client.", e.ID, e.User, strings.ToLower(e.Client))
	}
}

// addSource appends a source to a row's "Read from": "Instance and Event", then "Instance, Event and Audit log".
func addSource(s, add string) string {
	if strings.HasSuffix(s, add) {
		return s
	}
	return strings.Replace(s, " and ", ", ", 1) + " and " + add
}

// explain puts, where a row's name is not known, the true reason into its basis.
func explain(rs []*row, a *auditlog.Result) {
	var why string
	switch {
	case a == nil:
		why = "the table does not read the audit log; the VM page does"
	case a.State != auditlog.Read:
		why = strings.TrimSuffix(a.Reason, ".")
	default:
		why = fmt.Sprintf("the audit log has no request that matches this row (it is read for the last %d days, the newest %d requests)", auditlog.WindowDays, auditlog.Limit)
	}
	for _, r := range rs {
		r.basis = strings.ReplaceAll(r.basis, whyHolder, why)
	}
}
