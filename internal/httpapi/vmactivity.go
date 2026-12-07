package httpapi

import (
	"net/http"
	"time"

	"github.com/neil1taylor/virtlens/internal/activity"
	"github.com/neil1taylor/virtlens/internal/auditlog"
	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/internal/tables"
)

type activityCoverageJSON struct {
	// Events is how many events about VMs, instances, migrations and launcher pods the snapshot holds, of any VM.
	Events int `json:"events"`
	// EventsSince is the time of the oldest of them: how far back an event-only row can go. Null when there are none.
	EventsSince *string `json:"eventsSince"`
}

// auditJSON says whether the audit log was read for this answer and, when it was not, why. state is
// read, not_known (it could not be read for this user; reason says why) or not_read (this server reads
// none, as in demo mode).
type auditJSON struct {
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
	// Detail is the raw wording behind Reason (a status number, an error text), shown only when asked for.
	Detail string `json:"detail,omitempty"`
	// Truncated says as many requests as were asked for came back, so older ones may be missing.
	Truncated bool `json:"truncated,omitempty"`
}

// auditFor reads the audit log for one request's user. Nil: this server reads none.
type auditFor func(r *http.Request, sc auditlog.Scope) *auditlog.Result

// auditOf reads the audit log with the signed-in user's own token. A session that has ended, or one
// signed in with a certificate, has no token to send and is told so.
func auditOf(reader *auditlog.Reader) auditFor {
	if reader == nil {
		return nil
	}
	return func(r *http.Request, sc auditlog.Scope) *auditlog.Result {
		cfg, ok := sessionOf(r).Credentials()
		if !ok {
			return &auditlog.Result{State: auditlog.NotKnown, Reason: "Your session has ended."}
		}
		// The token is a Go string, which cannot be zeroed: the Request holds the same string for this one
		// call only and nothing stores it. Wipe clears the config's own copy when the read ends.
		defer session.Wipe(cfg)
		return reader.Read(r.Context(), auditlog.Request{Token: cfg.BearerToken, Scope: sc})
	}
}

type vmActivityJSON struct {
	VM           string               `json:"vm"`
	State        string               `json:"state"`
	StateMessage string               `json:"stateMessage,omitempty"`
	Columns      []columnJSON         `json:"columns"`
	Rows         []rowJSON            `json:"rows"`
	Coverage     activityCoverageJSON `json:"coverage"`
	// HiddenPodEvents is how many launcher pod events the rows leave out; 0 when they are included.
	HiddenPodEvents int       `json:"hiddenPodEvents"`
	Audit           auditJSON `json:"audit"`
}

// vmActivity serves what happened to one VM, from the snapshot the caller may
// read. The columns are the activity table's, so the page defines none of its own.
// The audit log is read with the caller's own token. A VM the caller cannot read is the same plain 404 as one that does not exist.
func vmActivity(src source, failed func(http.ResponseWriter, *http.Request, error), audit auditFor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		snap, err := src(r)
		if err != nil {
			failed(w, r, err)
			return
		}
		ns, name := r.PathValue("ns"), r.PathValue("name")
		if _, ok := tables.VMDetailOf(snap, ns, name); !ok {
			writeError(w, http.StatusNotFound, "No such VM.")
			return
		}
		t, ok := tables.Get("activity")
		if !ok {
			writeError(w, http.StatusInternalServerError, "The activity table is not registered.")
			return
		}
		state := t.State(snap)
		out := vmActivityJSON{VM: ns + "/" + name, State: state.Kind, StateMessage: state.Message, Columns: make([]columnJSON, len(t.Columns)), Rows: []rowJSON{}}
		for i, c := range t.Columns {
			out.Columns[i] = columnOf(c)
		}
		out.Audit = auditJSON{State: "not_read", Reason: "This server reads no audit log (demo mode, recorded data, or several clusters), so no name of a person is shown."}
		var res *auditlog.Result
		if scope, ok := activity.AuditScope(snap, ns, name); ok && audit != nil {
			res = audit(r, scope)
			out.Audit = auditJSON{State: res.State, Reason: res.Reason, Detail: res.Detail, Truncated: res.Truncated}
		}
		rows := activity.OfAudited(snap, ns, name, res)
		if r.URL.Query().Get("podEvents") != "true" {
			rows, out.HiddenPodEvents = activity.WithoutPodEvents(rows)
		}
		for _, row := range rows {
			out.Rows = append(out.Rows, rowJSON{ID: row.ID, Cells: row.Cells})
		}
		cov := activity.CoverageOf(snap)
		out.Coverage.Events = cov.Events
		if cov.EventsSince != nil {
			since := cov.EventsSince.UTC().Format(time.RFC3339)
			out.Coverage.EventsSince = &since
		}
		writeJSON(w, out)
	}
}
