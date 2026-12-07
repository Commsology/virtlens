package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/access"
	"github.com/neil1taylor/virtlens/internal/clusters"
	"github.com/neil1taylor/virtlens/internal/export"
	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/internal/snapcache"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// Cluster is one cluster a several-cluster server reads. A request can only name
// a cluster from this list, and a user signs in to each cluster on its own: the
// token of a session of one cluster is sent to that cluster's address and to no other.
type Cluster struct {
	// Name is the operator's name for the cluster: see clusters.ValidName.
	Name string
	// Host is the cluster's API address, https://host[:port], and CAData the PEM
	// that signs its certificate (empty: the system's roots). Both come from the
	// clusters file or the owner's kubeconfig, never from a request.
	Host   string
	CAData []byte
	// Cache holds this cluster's snapshots. Each cluster has its own, so a
	// snapshot of one is never in another's.
	Cache *snapcache.Cache
	// Single, in --kubeconfig mode, is the owner's session for this cluster: there
	// is no sign-in page, and every request is served with it.
	Single *session.Session
}

// Defaults of the several-cluster server.
const (
	// DefaultClusterTimeout is how long the all-clusters view waits for one cluster.
	DefaultClusterTimeout = 20 * time.Second
	// DefaultMaxSessionsPerCluster is the most live sessions of one cluster, so
	// one cluster's users cannot use up the places of another's.
	DefaultMaxSessionsPerCluster = 50
)

const sessionCookiePrefix = sessionCookie + "_"

type unit struct {
	Cluster
	key string
}

type multi struct {
	units      []*unit
	byName     map[string]*unit
	timeout    time.Duration
	perCluster int
	// snapshotLimit is the most estimated bytes the snapshots of one cluster may hold.
	snapshotLimit int64
	singles       int
}

func newMulti(cfg Config) *multi {
	m := &multi{byName: map[string]*unit{}, timeout: cfg.ClusterTimeout, perCluster: cfg.Auth.MaxSessionsPerCluster, snapshotLimit: cfg.Auth.MaxSnapshotBytes}
	if m.snapshotLimit <= 0 {
		m.snapshotLimit = DefaultMaxSnapshotBytes
	}
	if m.timeout <= 0 {
		m.timeout = DefaultClusterTimeout
	}
	if m.perCluster <= 0 {
		m.perCluster = DefaultMaxSessionsPerCluster
	}
	for _, c := range cfg.Clusters {
		if !clusters.ValidName(c.Name) || m.byName[c.Name] != nil || c.Cache == nil {
			panic("httpapi: a cluster needs a valid, unique name and a cache: " + c.Name)
		}
		bound, _ := access.BindToCluster(&rest.Config{}, c.Host, c.CAData) // an empty config never impersonates
		u := &unit{Cluster: c, key: session.ClusterKeyOf(bound)}
		if c.Single != nil {
			m.singles++
			u.key = c.Single.ClusterKey()
		}
		m.units = append(m.units, u)
		m.byName[c.Name] = u
	}
	if m.singles != 0 && m.singles != len(m.units) {
		panic("httpapi: either every cluster has the owner's session or none does")
	}
	return m
}

func (m *multi) allSingle() bool { return m.singles == len(m.units) }

type (
	unitKey struct{}
	allKey  struct{}
)

func (a *authn) isMulti() bool { return a != nil && a.m != nil }

// cached says whether the server reads clusters at all (one cache or several).
func (a *authn) cached() bool { return a != nil && (a.cache != nil || a.m != nil) }

// cacheOf is the cache of the cluster a request is about. A request in the
// several-cluster server always carries its cluster, put there by the guard.
func (a *authn) cacheOf(r *http.Request) *snapcache.Cache {
	if a.m != nil {
		return r.Context().Value(unitKey{}).(*unit).Cache
	}
	return a.cache
}

func allClustersAsked(r *http.Request) bool {
	all, _ := r.Context().Value(allKey{}).(bool)
	return all
}

func writeClusterError(w http.ResponseWriter, status int, msg, cluster string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	body := map[string]string{"error": msg, "requestId": requestID(w)}
	if cluster != "" {
		body["cluster"] = cluster
	}
	_ = json.NewEncoder(w).Encode(body)
}

// sessionFor is the live session of this browser for the cluster, or nil. A
// session counts only if it was made for this very cluster: its name and its
// address-and-trust key both match, so a session ID presented under another
// cluster's cookie name is no session at all.
func (a *authn) sessionFor(r *http.Request, u *unit) (sess *session.Session, hadCookie bool) {
	if u.Single != nil {
		return u.Single, false
	}
	c, err := r.Cookie(sessionCookiePrefix + u.Name)
	if err != nil {
		return nil, false
	}
	sess, _ = a.auth.Sessions.Get(c.Value)
	if sess != nil && (sess.Cluster != u.Name || sess.ClusterKey() != u.key) {
		a.log.Warn("a session cookie was presented for a cluster it was not made for", "cluster", u.Name)
		return nil, true
	}
	return sess, true
}

// guardMulti is guard for the several-cluster server. The request names its
// cluster with cluster=<name>, or with cluster=all on the routes that allow it.
func (a *authn) guardMulti(next http.HandlerFunc, allowAll bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		names := r.URL.Query()["cluster"]
		if len(names) != 1 || names[0] == "" {
			writeError(w, http.StatusBadRequest, "Name a cluster: add cluster=<name> to the request.")
			return
		}
		name := names[0]
		if name == clusters.Reserved {
			if !allowAll {
				writeError(w, http.StatusBadRequest, "This view shows one cluster at a time. Choose a cluster.")
				return
			}
			a.serveAll(w, r, next)
			return
		}
		u := a.m.byName[name]
		if u == nil {
			writeError(w, http.StatusNotFound, "No such cluster.")
			return
		}
		sess, had := a.sessionFor(r, u)
		if sess == nil {
			if had {
				a.clearClusterCookie(w, r, u.Name)
			}
			w.Header().Set("WWW-Authenticate", `Cookie realm="virtlens"`)
			msg := "Not signed in to this cluster. Sign in to continue."
			if had {
				msg = "Your session on this cluster has ended. Sign in again."
			}
			writeClusterError(w, http.StatusUnauthorized, msg, u.Name)
			return
		}
		ctx := withSession(r.Context(), sess)
		next(w, r.WithContext(context.WithValue(ctx, unitKey{}, u)))
	})
}

// serveAll runs next for a request about every cluster the caller is signed in
// to, and answers 401 when they are signed in to none.
func (a *authn) serveAll(w http.ResponseWriter, r *http.Request, next http.HandlerFunc) {
	signedIn := false
	for _, u := range a.m.units {
		if s, _ := a.sessionFor(r, u); s != nil {
			signedIn = true
		}
	}
	if !signedIn {
		w.Header().Set("WWW-Authenticate", `Cookie realm="virtlens"`)
		writeError(w, http.StatusUnauthorized, "Not signed in to any cluster. Sign in to continue.")
		return
	}
	next(w, r.WithContext(context.WithValue(r.Context(), allKey{}, true)))
}

// guardAcross is the guard of a route that is always about every cluster: it takes
// no cluster=, and a request that names one is refused, so there is one way to ask.
func (a *authn) guardAcross(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("cluster") {
			writeError(w, http.StatusBadRequest, "This view always covers every cluster you are signed in to. Do not name a cluster.")
			return
		}
		a.serveAll(w, r, next)
	})
}

// guardAll is guard for a route that also answers cluster=all.
func (a *authn) guardAll(next http.HandlerFunc) http.Handler {
	if a.isMulti() {
		return a.guardMulti(next, true)
	}
	return a.guard(next)
}

func (a *authn) clearClusterCookie(w http.ResponseWriter, r *http.Request, name string) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookiePrefix + name, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: cookieSecure(r), SameSite: http.SameSiteStrictMode,
	})
}

// ---- sign-in ----

func (a *authn) loginMulti(w http.ResponseWriter, r *http.Request) {
	req, ok := a.readLogin(w, r, true)
	if !ok {
		return
	}
	if req.APIURL != "" || req.CACertificate != "" {
		writeError(w, http.StatusBadRequest, "The address and CA certificate of each cluster are set by the administrator. Choose a cluster by name and give a token or a kubeconfig.")
		return
	}
	u := a.m.byName[req.Cluster]
	if u == nil {
		writeError(w, http.StatusBadRequest, "Choose one of the listed clusters to sign in to.")
		return
	}
	if u.Single != nil {
		writeError(w, http.StatusBadRequest, "This cluster is already signed in with the kubeconfig VirtLens was started with.")
		return
	}
	cfg, err := buildClusterConfig(u, req)
	if err != nil {
		a.refuseLogin(w, err)
		return
	}
	user, err := access.Identify(r.Context(), cfg)
	if err != nil {
		session.Wipe(cfg)
		a.refuseLogin(w, err)
		return
	}
	// Signing in again to a cluster from the same browser replaces that cluster's earlier session, whose
	// token would otherwise stay held. The replacement is one step: a refused sign-in leaves the old one.
	previous, _ := a.sessionFor(r, u)
	fullRead := u.Cache.Admit(r.Context(), cfg)
	if !a.snapshotRoom(w, u, cfg, previous, fullRead) {
		session.Wipe(cfg)
		return
	}
	sess, ok := a.auth.Sessions.Replace(previous, a.maxSessions, a.m.perCluster, user, u.Name, cfg, fullRead)
	if !ok {
		session.Wipe(cfg)
		a.tooMany(w)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookiePrefix + u.Name, Value: sess.ID, Path: "/",
		HttpOnly: true, Secure: cookieSecure(r), SameSite: http.SameSiteStrictMode,
	})
	a.log.Info("sign-in", "user", user.Name, "cluster", u.Name)
	r.AddCookie(&http.Cookie{Name: sessionCookiePrefix + u.Name, Value: sess.ID})
	writeJSON(w, a.multiSessionBody(r))
}

// snapshotRoom says whether this sign-in may go on: whether the snapshots of u's
// cluster, with the one this person would add, stay within the limit. When it
// may not, the 429 is written here. A cluster whose held snapshots cannot be
// sized is let through and the log says the limit was not checked, because
// refusing everyone for a measurement VirtLens cannot make would be a lock-out
// no one chose.
func (a *authn) snapshotRoom(w http.ResponseWriter, u *unit, cfg *rest.Config, previous *session.Session, fullRead bool) bool {
	limit := a.m.snapshotLimit
	switch u.Cache.Room(limit, cfg, previous, fullRead) {
	case snapcache.Over:
		w.Header().Set("Retry-After", "60")
		a.log.Warn("sign-in refused: snapshot memory limit reached", "cluster", u.Name, "limitBytes", limit)
		writeClusterError(w, http.StatusTooManyRequests, fmt.Sprintf(
			"VirtLens is holding as much of cluster %s in memory as its limit for that cluster allows (%d MiB, --max-snapshot-memory). "+
				"People already signed in are not affected. Wait for someone to sign out and try again, or ask the administrator to raise the limit.",
			u.Name, limit>>20), u.Name)
		return false
	case snapcache.NotKnown:
		a.log.Warn("memory limit not checked: a snapshot held cannot be sized", "cluster", u.Name)
	}
	return true
}

// buildClusterConfig makes the credentials of a sign-in to u: the user's token or
// the credentials in the user's kubeconfig, aimed at u's address and CA and no other.
func buildClusterConfig(u *unit, req loginRequest) (*rest.Config, error) {
	if req.Kubeconfig != "" {
		if req.Token != "" {
			return nil, &access.UserError{Msg: "Give either a token or a kubeconfig, not both."}
		}
		kc, err := access.ParseKubeconfig([]byte(req.Kubeconfig), access.PastedKubeconfig)
		if err != nil {
			return nil, err
		}
		name := req.Context
		if name == "" {
			name = kc.Current()
		}
		if name == "" {
			return nil, &access.UserError{Msg: "Choose which context of the kubeconfig to use."}
		}
		cfg, _, err := kc.Config(name)
		if err != nil {
			return nil, err
		}
		return access.BindToCluster(cfg, u.Host, u.CAData)
	}
	cfg, _, err := access.TokenConfig(u.Host, req.Token, u.CAData)
	return cfg, err
}

func (a *authn) logoutMulti(w http.ResponseWriter, r *http.Request) {
	names := r.URL.Query()["cluster"]
	if len(names) != 1 {
		writeError(w, http.StatusBadRequest, "Name a cluster to sign out of, or all.")
		return
	}
	var targets []*unit
	switch name := names[0]; {
	case name == clusters.Reserved:
		targets = a.m.units
	case a.m.byName[name] != nil:
		targets = []*unit{a.m.byName[name]}
	default:
		writeError(w, http.StatusNotFound, "No such cluster.")
		return
	}
	type held struct {
		u    *unit
		sess *session.Session
	}
	var live []held
	for _, u := range targets {
		if u.Single != nil {
			continue
		}
		if s, _ := a.sessionFor(r, u); s != nil {
			live = append(live, held{u, s})
		}
	}
	// Each session that is ended needs its own cluster's CSRF token. A request for all clusters sends them
	// comma-separated; one token is not enough to end the sessions of the others.
	var tokens []string
	for _, t := range strings.Split(r.Header.Get(csrfHeader), ",") {
		tokens = append(tokens, strings.TrimSpace(t))
	}
	for _, h := range live {
		if !slices.ContainsFunc(tokens, func(t string) bool { return t != "" && equal(h.sess.CSRFToken, t) }) {
			writeError(w, http.StatusForbidden, "The sign-out request was refused. Reload the page and try again.")
			return
		}
	}
	for _, h := range live {
		a.auth.Sessions.Delete(h.sess.ID)
		a.log.Info("sign-out", "user", h.sess.User.Name, "cluster", h.u.Name)
	}
	for _, u := range targets {
		if _, err := r.Cookie(sessionCookiePrefix + u.Name); err == nil {
			a.clearClusterCookie(w, r, u.Name)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- the session answer: every cluster, its sign-in state, and a summary ----

type clusterSessionJSON struct {
	Name       string    `json:"name"`
	SignedIn   bool      `json:"signedIn"`
	User       *userJSON `json:"user,omitempty"`
	CSRFToken  string    `json:"csrfToken,omitempty"`
	SingleUser bool      `json:"singleUser,omitempty"`
	// State is the state of the cluster's snapshot (loading, idle, refreshing or
	// failed) for a user signed in to it.
	State string `json:"state,omitempty"`
	// VMs is the number of VMs this user may read in the cluster, null when it is not
	// known; VMsNote then says why, for a cluster signed in to. Never 0 for unread.
	VMs     *int   `json:"vms,omitempty"`
	VMsNote string `json:"vmsNote,omitempty"`
}

type knownCount struct {
	// Known is the sum over the clusters whose count is known, and null when none is.
	Known           *int `json:"known"`
	ClustersCounted int  `json:"clustersCounted"`
	ClustersTotal   int  `json:"clustersTotal"`
}

type summaryJSON struct {
	VMs knownCount `json:"vms"`
}

type multiSessionJSON struct {
	Cluster      clusterJSON          `json:"cluster"`
	Demo         bool                 `json:"demo"`
	MultiCluster bool                 `json:"multiCluster"`
	Clusters     []clusterSessionJSON `json:"clusters"`
	Summary      summaryJSON          `json:"summary"`
}

// multiSessionBody lists every configured cluster by name, with this browser's
// sign-in state for each. The names are the operator's labels: they are shown to
// anyone who reaches the sign-in page, because a person cannot choose a cluster
// to sign in to without them. No address, CA or credential is ever in it.
func (a *authn) multiSessionBody(r *http.Request) multiSessionJSON {
	out := multiSessionJSON{Cluster: clusterJSON{}, MultiCluster: true, Clusters: []clusterSessionJSON{}}
	out.Summary.VMs.ClustersTotal = len(a.m.units)
	sum := 0
	for _, u := range a.m.units {
		c := clusterSessionJSON{Name: u.Name}
		if sess, _ := a.sessionFor(r, u); sess != nil {
			groups := sess.User.Groups
			if groups == nil {
				groups = []string{}
			}
			c.SignedIn, c.User, c.CSRFToken, c.SingleUser = true, &userJSON{Name: sess.User.Name, Groups: groups}, sess.CSRFToken, u.Single != nil
			c.State = u.Cache.Status(sess).State
			if out.Cluster.Name == "" {
				out.Cluster.Name = u.Name
			}
			snap := u.Cache.Peek(sess)
			if n, known := vmCount(snap); known {
				sum += n
				out.Summary.VMs.ClustersCounted++
				c.VMs = &n
			} else {
				c.VMsNote = vmsNote(snap, c.State)
			}
		}
		out.Clusters = append(out.Clusters, c)
	}
	if out.Summary.VMs.ClustersCounted > 0 {
		out.Summary.VMs.Known = &sum
	}
	return out
}

// vmCount is the number of VMs the snapshot holds, and false when it holds no
// snapshot or could not list VMs, so that a cluster that did not answer is
// never counted as having none.
func vmCount(snap *snapshot.Snapshot) (int, bool) {
	if snap == nil || snap.IsMissing(snapshot.ResVMs) || snap.Refused(snapshot.ResVMs) {
		return 0, false
	}
	return len(snap.VMs()), true
}

// vmsNote says why a cluster signed in to has no VM count: nothing read yet, the
// read failed, or the snapshot holds no VM list this user may see.
func vmsNote(snap *snapshot.Snapshot, state string) string {
	switch {
	case snap == nil && state == "failed":
		return "could not be read"
	case snap == nil:
		return "not read yet"
	case snap.Refused(snapshot.ResVMs):
		return snap.NotListedBecause(snapshot.ResVMs, "this user may not list VMs there")
	default:
		return "the VMs could not be read"
	}
}

func (a *authn) sessionMulti(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, a.multiSessionBody(r))
}

// ---- reading every cluster at once ----

// The state of a cluster in an all-clusters answer.
const (
	clusterOK          = "ok"
	clusterNotSignedIn = "not_signed_in"
	clusterSlow        = "slow"
	clusterUnreachable = "unreachable"
)

// clusterRead is the outcome of reading one cluster for the all-clusters view.
type clusterRead struct {
	name    string
	state   string
	message string
	snap    *snapshot.Snapshot
	user    string
}

func (c clusterRead) ok() bool { return c.state == clusterOK }

// stateLabel is the short label of a state, for a workbook.
func stateLabel(state string) string {
	switch state {
	case clusterNotSignedIn:
		return "Not signed in"
	case clusterSlow:
		return "Did not answer"
	case clusterUnreachable:
		return "Unreachable"
	}
	return "Included"
}

// allReader reads every cluster for an all-clusters answer; nil on a server of one cluster.
type allReader func(r *http.Request, kind readKind) []clusterRead

func (a *authn) allReader() allReader {
	if !a.isMulti() {
		return nil
	}
	return a.readAll
}

// readAll reads every cluster the user may, together, each within the cluster
// timeout. A cluster the user is not signed in to is not read at all. One that
// is slow or fails is reported with its own state and does not hold up the others.
func (a *authn) readAll(r *http.Request, kind readKind) []clusterRead {
	reads := make([]clusterRead, len(a.m.units))
	var wg sync.WaitGroup
	for i, u := range a.m.units {
		sess, had := a.sessionFor(r, u)
		reads[i] = clusterRead{name: u.Name, state: clusterNotSignedIn, message: "You are not signed in to this cluster."}
		if sess == nil {
			if had {
				reads[i].message = "Your session on this cluster has ended. Sign in again."
			}
			continue
		}
		reads[i].user = sess.User.Name
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(r.Context(), a.m.timeout)
			defer cancel()
			var snap *snapshot.Snapshot
			var err error
			switch kind {
			case readWithUsage:
				snap, err = u.Cache.SnapshotWithUsage(ctx, sess)
			case readWithGuest:
				snap, err = u.Cache.SnapshotWithGuest(ctx, sess)
			default:
				snap, err = u.Cache.Snapshot(ctx, sess)
			}
			reads[i] = a.classify(reads[i], u, snap, err, r.Context().Err() != nil)
		}()
	}
	wg.Wait()
	return reads
}

func (a *authn) classify(c clusterRead, u *unit, snap *snapshot.Snapshot, err error, clientGone bool) clusterRead {
	switch {
	case err == nil:
		c.state, c.message, c.snap = clusterOK, "", snap
	case errors.Is(err, snapcache.ErrSessionEnded):
		c.state, c.message = clusterNotSignedIn, "Your session on this cluster has ended. Sign in again."
	case clientGone:
	case errors.Is(err, snapcache.ErrBusy):
		c.state, c.message = clusterSlow, busyTryAgain
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, snapcache.ErrNotReady):
		c.state = clusterSlow
		c.message = "This cluster did not answer in time (" + a.m.timeout.Round(time.Second).String() + "), so it is not in this view. It is still being read; try again in a moment."
	default:
		a.log.Warn("all-clusters read: the cluster could not be read", "cluster", u.Name, "error", err.Error())
		c.state, c.message = clusterUnreachable, "VirtLens could not read this cluster just now. The reason is in the server log."
	}
	return c
}

// partsOf is the clusters that answered, as the table registry reads them. The
// name of each is the configured one.
func partsOf(reads []clusterRead) []tables.ClusterPart {
	var parts []tables.ClusterPart
	for _, c := range reads {
		if c.ok() {
			info := tables.ClusterOf(c.snap)
			info.Name = c.name
			parts = append(parts, tables.ClusterPart{Info: info, Snap: c.snap})
		}
	}
	return parts
}

// missing is the clusters that did not answer, as name:state pairs for a header.
func missing(reads []clusterRead) string {
	var out []string
	for _, c := range reads {
		if !c.ok() {
			out = append(out, c.name+":"+c.state)
		}
	}
	return strings.Join(out, ",")
}

// exportedBy names who exported: the one user, or each user with their cluster
// when the clusters know them by different names.
func exportedBy(reads []clusterRead) string {
	var names []string
	for _, c := range reads {
		if c.user != "" && !slices.Contains(names, c.user) {
			names = append(names, c.user)
		}
	}
	if len(names) <= 1 {
		return strings.Join(names, "")
	}
	var parts []string
	for _, c := range reads {
		if c.user != "" {
			parts = append(parts, c.user+" ("+c.name+")")
		}
	}
	return strings.Join(parts, ", ")
}

// tableRowsAcross serves a table, as JSON or CSV, read from every cluster the
// user is signed in to. The rows of each cluster are the rows that user may read
// in it; clusters that did not answer are listed with their state.
func tableRowsAcross(w http.ResponseWriter, r *http.Request, base tables.Table, isCSV bool, all allReader) {
	t := base.WithCluster()
	if len(r.URL.RawQuery) > tables.MaxQueryString {
		writeError(w, http.StatusBadRequest, "the query string is longer than 8 KiB")
		return
	}
	q, err := tables.ParseQuery(t, r.URL.Query())
	if err != nil {
		var qe *tables.QueryError
		if errors.As(err, &qe) {
			writeError(w, http.StatusBadRequest, qe.Msg)
			return
		}
		writeError(w, http.StatusInternalServerError, "could not read the request")
		return
	}
	reads := all(r, kindOfTable(base.ID))
	parts := partsOf(reads)
	if isCSV {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+base.ID+`-all-clusters.csv"`)
		w.Header().Set("Cache-Control", "no-store")
		if m := missing(reads); m != "" {
			w.Header().Set("X-Clusters-Missing", m)
		}
		_ = tables.WriteCSVMerged(w, base, t.SelectAcross(parts, q), q.Columns, parts)
		return
	}
	res := t.RunAcross(parts, q)
	out := rowsJSON{
		Table: base.ID, State: tables.StateOK, Total: res.Total, UnfilteredTotal: res.UnfilteredTotal,
		Page: res.Page, PageSize: res.PageSize, Facets: res.Facets, Hints: q.Hints,
		Rows: make([]rowJSON, len(res.Rows)),
	}
	for i, row := range res.Rows {
		out.Rows[i] = rowJSON{ID: row.ID, Cells: row.Cells}
	}
	for _, tot := range res.Totals {
		tj := totalJSON{Key: tot.Key, Label: tot.Label, Groups: make([]groupJSON, len(tot.Groups))}
		for i, g := range tot.Groups {
			tj.Groups[i] = groupJSON{Value: g.Value, Rows: g.Rows, Bytes: g.Bytes, UnknownSize: g.UnknownSize, FreesBytes: g.FreesBytes}
		}
		out.Totals = append(out.Totals, tj)
	}
	var notes []string
	degraded := false
	for _, c := range reads {
		n := clusterNoteJSON{Name: c.name, State: c.state, Message: c.message}
		switch {
		case !c.ok():
			degraded = true
			notes = append(notes, c.name+": "+c.message)
		default:
			st := base.State(c.snap)
			switch st.Kind {
			case tables.StateRefused, tables.StateNotInstalled:
				degraded = true
				n.State, n.Message = st.Kind, st.Message
				notes = append(notes, c.name+": "+st.Message)
			default:
				rows := len(base.Rows(c.snap))
				n.Rows, n.Message = &rows, st.Message
				if st.Kind != tables.StateOK || st.Message != "" {
					degraded = degraded || st.Kind != tables.StateOK
					notes = append(notes, c.name+": "+st.Message)
				}
			}
		}
		out.Clusters = append(out.Clusters, n)
	}
	out.StateMessage = strings.Join(notes, " ")
	if degraded {
		out.State = tables.StatePartial
	}
	writeJSON(w, out)
}

// workbookAcross serves one workbook holding every cluster the user is signed in
// to, with the rest named on its Summary and Issues sheets.
func workbookAcross(w http.ResponseWriter, r *http.Request, layout, version string, all allReader) {
	if layout == "rvtools" {
		writeError(w, http.StatusBadRequest, "The RVTools layout holds one cluster. Choose a cluster to export it.")
		return
	}
	reads := all(r, readWithGuest)
	var parts []export.ClusterPart
	var left []export.NotIncluded
	for _, c := range reads {
		if c.ok() {
			parts = append(parts, export.ClusterPart{Name: c.name, Snap: c.snap})
		} else {
			left = append(left, export.NotIncluded{Name: c.name, State: stateLabel(c.state), Reason: c.message})
		}
	}
	at := time.Now().UTC()
	var buf bytes.Buffer
	if err := export.CombinedWorkbook(&buf, parts, left, export.Info{User: exportedBy(reads), Version: version, At: at}); err != nil {
		writeError(w, http.StatusInternalServerError, "could not build the workbook")
		return
	}
	h := w.Header()
	h.Set("Content-Type", xlsxContentType)
	h.Set("Content-Disposition", `attachment; filename="`+export.CombinedFileName(len(parts), at)+`"`)
	h.Set("Cache-Control", "no-store")
	if m := missing(reads); m != "" {
		h.Set("X-Clusters-Missing", m)
	}
	h.Set("Content-Length", strconv.Itoa(buf.Len()))
	_, _ = w.Write(buf.Bytes())
}
