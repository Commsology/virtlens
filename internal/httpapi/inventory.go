package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/internal/snapcache"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
	"github.com/neil1taylor/virtlens/internal/updatecheck"
)

const refreshPath = "/api/v1/refresh"

func sessionOf(r *http.Request) *session.Session {
	return r.Context().Value(ctxKey{}).(*session.Session)
}

// snapshotFor is the snapshot the signed-in user may read: the one shared with
// other full-read users if they are full-read, otherwise their own.
func (a *authn) snapshotFor(r *http.Request) (*snapshot.Snapshot, error) {
	return a.cacheOf(r).Snapshot(r.Context(), sessionOf(r))
}

// snapshotWithUsage is snapshotFor with the user's usage over days attached. It
// returns at once; the usage is read in the background.
func (a *authn) snapshotWithUsage(r *http.Request) (*snapshot.Snapshot, error) {
	return a.cacheOf(r).SnapshotWithUsage(r.Context(), sessionOf(r))
}

// snapshotWithGuest is snapshotFor with the user's reads of the guest agents'
// file system lists attached. It returns at once; they are read in the background.
func (a *authn) snapshotWithGuest(r *http.Request) (*snapshot.Snapshot, error) {
	return a.cacheOf(r).SnapshotWithGuest(r.Context(), sessionOf(r))
}

const busyTryAgain = "VirtLens is busy: it is holding as much memory for people's views of the cluster as it is allowed. Try again in a minute; people already using it are not affected."

const couldNotRead = "VirtLens could not read the cluster just now. Try Refresh in a moment; the reason is in the server log."

// snapshotFailed answers a table request whose snapshot could not be read. The
// cluster's own error text stays in the log.
func (a *authn) snapshotFailed(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, snapcache.ErrSessionEnded):
		writeError(w, http.StatusUnauthorized, "Your session has ended. Sign in again.")
	case errors.Is(err, snapcache.ErrNotReady):
		w.Header().Set("Retry-After", "5")
		writeError(w, http.StatusServiceUnavailable, "The inventory is not ready yet. Try again in a moment.")
	case errors.Is(err, snapcache.ErrBusy):
		w.Header().Set("Retry-After", "60")
		writeError(w, http.StatusServiceUnavailable, busyTryAgain)
	case errors.Is(err, context.Canceled):
		// The browser went away; nobody is listening.
	default:
		a.log.Warn("table request: the cluster could not be read", "error", err.Error())
		writeError(w, http.StatusBadGateway, couldNotRead)
	}
}

type refusalJSON struct {
	Resource  string `json:"resource"`
	Namespace string `json:"namespace,omitempty"`
	Verb      string `json:"verb"`
	Role      string `json:"role"`
}

type scopeJSON struct {
	FullRead   bool     `json:"fullRead"`
	Namespaces []string `json:"namespaces"`
}

type footprintJSON struct {
	APICallsPerMinute int    `json:"apiCallsPerMinute"`
	CacheHits         int64  `json:"cacheHits"`
	CacheMisses       int64  `json:"cacheMisses"`
	MemoryBytes       uint64 `json:"memoryBytes"`
	Snapshots         int    `json:"snapshots"`
}

// snapshotMemoryJSON is what the snapshots held for one cluster take of memory.
// EstimatedBytes is an estimate, off by up to ErrorPercent in either direction
// for the shapes tested; it is null, never 0, when it cannot be taken, and Reason
// says why. LimitBytes is the limit a new sign-in is held to, null where none is
// applied (only a several-cluster server refuses sign-ins for memory).
type snapshotMemoryJSON struct {
	EstimatedBytes *int64 `json:"estimatedBytes"`
	LimitBytes     *int64 `json:"limitBytes"`
	Snapshots      int    `json:"snapshots"`
	ErrorPercent   int    `json:"errorPercent"`
	Reason         string `json:"reason,omitempty"`
}

// metricsJSON is the three-state indicator: connected, no_data or unreachable.
type metricsJSON struct {
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
}

type statusJSON struct {
	State                  string        `json:"state"`
	TakenAt                *time.Time    `json:"takenAt,omitempty"`
	AgeSeconds             *int          `json:"ageSeconds,omitempty"`
	RefreshIntervalSeconds int           `json:"refreshIntervalSeconds"`
	Refreshable            bool          `json:"refreshable"`
	Shared                 bool          `json:"shared"`
	Stale                  bool          `json:"stale"`
	Error                  string        `json:"error,omitempty"`
	Scope                  scopeJSON     `json:"scope"`
	Refusals               []refusalJSON `json:"refusals"`
	Missing                []string      `json:"missing"`
	// Cluster is the name the snapshot's objects give the cluster, for a page whose session could only
	// name it by address. Absent when the snapshot gives none, and on a server of several clusters.
	Cluster           *clusterJSON  `json:"cluster,omitempty"`
	KubeVirtInstalled *bool         `json:"kubevirtInstalled,omitempty"`
	Footprint         footprintJSON `json:"footprint"`
	// SnapshotMemory is what the snapshots of this cluster hold, as an estimate.
	SnapshotMemory *snapshotMemoryJSON `json:"snapshotMemory,omitempty"`
	// Metrics is absent when VirtLens reads no metrics (demo mode) or has not
	// read any yet.
	Metrics *metricsJSON `json:"metrics,omitempty"`
	// Update is the opt-in update check: always present, and "off" unless the administrator turned it on.
	Update updateJSON `json:"update"`
}

type updateJSON struct {
	Enabled   bool       `json:"enabled"`
	State     string     `json:"state"`
	Current   string     `json:"current,omitempty"`
	Latest    string     `json:"latest,omitempty"`
	URL       string     `json:"url,omitempty"`
	CheckedAt *time.Time `json:"checkedAt,omitempty"`
	Reason    string     `json:"reason,omitempty"`
}

func updateOf(c *updatecheck.Checker) updateJSON {
	s := c.Status()
	return updateJSON{Enabled: s.Enabled, State: string(s.State), Current: s.Current, Latest: s.Latest, URL: s.URL, CheckedAt: s.CheckedAt, Reason: s.Reason}
}

func (a *authn) statusBody(cache *snapcache.Cache, sess *session.Session) statusJSON {
	st, fp := cache.Status(sess), cache.Footprint()
	out := statusJSON{
		State: st.State, RefreshIntervalSeconds: int(st.Interval.Seconds()), Refreshable: true, Shared: st.Shared,
		Stale: st.Stale, Error: st.Error,
		Scope:    scopeJSON{FullRead: sess.FullRead(), Namespaces: append([]string{}, st.Scope.Namespaces...)},
		Refusals: []refusalJSON{}, Missing: append([]string{}, st.Missing...), Update: updateOf(a.update),
		Footprint: footprintJSON{
			APICallsPerMinute: fp.APICallsPerMinute, CacheHits: fp.CacheHits, CacheMisses: fp.CacheMisses,
			MemoryBytes: fp.MemoryBytes, Snapshots: fp.Snapshots,
		},
	}
	if a.m == nil {
		if name := tables.ClusterOf(cache.Peek(sess)).Name; name != "" {
			out.Cluster = &clusterJSON{Name: name}
		}
	}
	mem := cache.Memory()
	out.SnapshotMemory = &snapshotMemoryJSON{Snapshots: mem.Snapshots, ErrorPercent: snapshot.ApproxBytesErrorPercent}
	if mem.Known {
		out.SnapshotMemory.EstimatedBytes = &mem.Bytes
	} else {
		out.SnapshotMemory.Reason = "A snapshot held contains data VirtLens cannot take the size of, so the total is not known."
	}
	if a.m != nil {
		out.SnapshotMemory.LimitBytes = &a.m.snapshotLimit
	}
	if st.Metrics != nil {
		out.Metrics = &metricsJSON{State: string(st.Metrics.State), Reason: st.Metrics.Reason}
	}
	for _, r := range st.Scope.Refusals {
		out.Refusals = append(out.Refusals, refusalJSON{Resource: r.Resource, Namespace: r.Namespace, Verb: r.Verb, Role: r.Role})
	}
	if !st.TakenAt.IsZero() {
		age := int(st.Age.Seconds())
		installed := !contains(st.Missing, snapshot.ResVMs)
		out.TakenAt, out.AgeSeconds, out.KubeVirtInstalled = &st.TakenAt, &age, &installed
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func (a *authn) status(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, a.statusBody(a.cacheOf(r), sessionOf(r)))
}

// demoStatus describes the sample cluster: a fixed snapshot. The page still
// re-reads every 60 seconds, as it would against a cluster, but there is no
// Refresh button because there is nothing to read.
func demoStatus(snap *snapshot.Snapshot, update *updatecheck.Checker) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		installed := true
		out := statusJSON{
			State: "idle", RefreshIntervalSeconds: 60, Scope: scopeJSON{FullRead: true, Namespaces: []string{}}, Refusals: []refusalJSON{}, Missing: []string{},
			KubeVirtInstalled: &installed, Update: updateOf(update),
		}
		if snap != nil && !snap.TakenAt.IsZero() {
			age := int(time.Since(snap.TakenAt).Seconds())
			out.TakenAt, out.AgeSeconds = &snap.TakenAt, &age
		}
		if snap != nil && snap.Metrics != nil {
			out.Metrics = &metricsJSON{State: string(snap.Metrics.State), Reason: snap.Metrics.Reason}
		}
		writeJSON(w, out)
	}
}

// refresh starts a refresh of the user's snapshot, or joins one already
// running, and answers when the new data is ready. It is the one route besides
// sign-in and sign-out that changes state, so it needs the session's CSRF
// token, and it is limited per session.
func (a *authn) refresh(w http.ResponseWriter, r *http.Request) {
	sess := sessionOf(r)
	if csrfNeeded(r) && (sess.CSRFToken == "" || !equal(sess.CSRFToken, r.Header.Get(csrfHeader))) {
		writeError(w, http.StatusForbidden, "The refresh request was refused. Reload the page and try again.")
		return
	}
	if !a.refreshLimit.allow(sess.ID) {
		w.Header().Set("Retry-After", "60")
		writeError(w, http.StatusTooManyRequests, "Too many refreshes. Wait a minute; VirtLens also refreshes by itself.")
		return
	}
	if err := a.cacheOf(r).Refresh(r.Context(), sess); err != nil {
		a.snapshotFailed(w, r, err)
		return
	}
	writeJSON(w, a.statusBody(a.cacheOf(r), sess))
}

func errorType(err error) string { return fmt.Sprintf("%T", err) }
