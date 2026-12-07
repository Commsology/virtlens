package httpapi

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/access"
	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/internal/snapcache"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
	"github.com/neil1taylor/virtlens/internal/updatecheck"
)

// Auth switches the server from demo mode to real sign-in. With Single set,
// the process's own credentials serve everyone who can reach the loopback
// address and there is no login page. Without it, users sign in with a token
// or a kubeconfig and Sessions holds them.
type Auth struct {
	Sessions *session.Store
	Single   *session.Session
	Logger   *slog.Logger
	// LoginsPerMinute is how many sign-in attempts one client address may make a
	// minute (in a pod: how many times one rejected token may be tried a minute, counted per token and
	// not per address), and MaxSessions how many sessions, or tokens in a pod, may be live at once. Zero
	// means the defaults. Behind a reverse proxy every client has the proxy's address.
	LoginsPerMinute int
	MaxSessions     int
	// TotalLoginsPerMinute is how many sign-in attempts all client addresses together may make a minute.
	// Zero means the default.
	TotalLoginsPerMinute int
	// AllowedAPIHosts, when set, is the list of API addresses plain --login signs people in to (a typed address
	// or the server of a pasted kubeconfig). Nil means any https address, which is only safe on loopback.
	AllowedAPIHosts *access.AllowedHosts
	// LoginTimeout bounds one whole sign-in attempt, and LoginFloor is the least a sign-in that failed to
	// reach a Kubernetes API server takes, so that a refused connection does not answer faster than a slow
	// host. Zero means the defaults.
	LoginTimeout time.Duration
	LoginFloor   time.Duration
	// RefreshesPerMinute is how many times a session may press Refresh in a
	// minute. Zero means the default.
	RefreshesPerMinute int
	Now                func() time.Time // default time.Now
	// MaxSessionsPerCluster is how many sessions of one cluster may be live at
	// once on a several-cluster server. Zero means the default.
	MaxSessionsPerCluster int
	// MaxSnapshotBytes is the most the snapshots of one cluster may hold, as
	// estimated (snapshot.ApproxBytes), before a new sign-in to that cluster is
	// refused on a several-cluster server. Sessions already signed in are not
	// affected. Zero means the default.
	MaxSnapshotBytes int64
	// MaxTokensPerUser is how many tokens of one user name the in-cluster cache holds at once. A user who
	// presents more has the least recently used of their own let go. Zero means the default.
	MaxTokensPerUser int
	// TokenLookupsPerMinute and TokenLookupsPerAddress are how many times a minute, in all and from one caller
	// address, a token VirtLens has not seen is checked with the cluster (in-cluster mode). Behind the sign-in
	// proxy every caller is the proxy on loopback, and behind the console plugin every caller is the plugin's
	// pod, so the per-address count is then the whole of that path. Zero means the defaults.
	TokenLookupsPerMinute  int
	TokenLookupsPerAddress int
	// InCluster, when set, is VirtLens running in a pod: no sign-in page and no
	// sessions in Sessions; each request carries the user's token (see incluster.go).
	InCluster *InCluster

	tokenOnce  sync.Once
	tokenCache *tokenCache
}

// Defaults for the limits above.
const (
	DefaultLoginsPerMinute    = 10
	DefaultMaxSessions        = 100
	DefaultRefreshesPerMinute = 6
	// DefaultTotalLoginsPerMinute is the sign-in attempts of all addresses together.
	DefaultTotalLoginsPerMinute = 60
	DefaultLoginTimeout         = 20 * time.Second
	DefaultLoginFloor           = time.Second
	// DefaultMaxTokensPerUser is the tokens of one user name the in-cluster cache holds.
	DefaultMaxTokensPerUser = 10
	// DefaultTokenLookupsPerMinute and DefaultTokenLookupsPerAddress bound the identity checks of tokens not seen
	// before. A hundred people arriving in one minute through the one sidecar address fit.
	DefaultTokenLookupsPerMinute  = 300
	DefaultTokenLookupsPerAddress = 120
	// DefaultMaxSnapshotBytes is 256 MiB of estimated snapshot memory for each
	// cluster of a several-cluster server. One snapshot of 2 000 VMs is far below it.
	DefaultMaxSnapshotBytes = 256 << 20
)

const (
	sessionCookie = "virtlens_session"
	loginCookie   = "virtlens_login"
	csrfHeader    = "X-CSRF-Token"
	maxLoginBody  = 1 << 20
)

// Routes that may be POSTed to. Every other route answers GET and HEAD only.
var loginPosts = []string{"/api/v1/login", "/api/v1/login/contexts", "/api/v1/logout"}

type authn struct {
	auth         *Auth
	log          *slog.Logger
	inventory    bool
	checkups     bool
	cache        *snapcache.Cache
	limit        *limiter
	totalLimit   *limiter // sign-in attempts of every address together
	loginTimeout time.Duration
	loginFloor   time.Duration
	refreshLimit *limiter
	badTokens    *limiter // rejected tokens, counted per token (not per address), in a pod
	lookups      *limiter // identity checks of tokens not seen before, all callers together, in a pod
	lookupAddr   *limiter // the same, per caller address
	maxSessions  int
	m            *multi // set when the server reads several clusters
	update       *updatecheck.Checker
}

type ctxKey struct{}

func newAuthn(cfg Config) *authn {
	if cfg.Auth == nil {
		return nil
	}
	log := cfg.Auth.Logger
	if log == nil {
		log = slog.Default()
	}
	now := cfg.Auth.Now
	if now == nil {
		now = time.Now
	}
	rate, maxSessions := cfg.Auth.LoginsPerMinute, cfg.Auth.MaxSessions
	if rate == 0 {
		rate = DefaultLoginsPerMinute
	}
	if maxSessions == 0 {
		maxSessions = DefaultMaxSessions
	}
	refreshes := cfg.Auth.RefreshesPerMinute
	if refreshes == 0 {
		refreshes = DefaultRefreshesPerMinute
	}
	total, timeout, floor := cfg.Auth.TotalLoginsPerMinute, cfg.Auth.LoginTimeout, cfg.Auth.LoginFloor
	if total == 0 {
		total = DefaultTotalLoginsPerMinute
	}
	if timeout == 0 {
		timeout = DefaultLoginTimeout
	}
	if floor == 0 {
		floor = DefaultLoginFloor
	}
	lookups, lookupAddr := cfg.Auth.TokenLookupsPerMinute, cfg.Auth.TokenLookupsPerAddress
	if lookups == 0 {
		lookups = DefaultTokenLookupsPerMinute
	}
	if lookupAddr == 0 {
		lookupAddr = DefaultTokenLookupsPerAddress
	}
	a := &authn{
		auth: cfg.Auth, log: log, inventory: cfg.Snapshot != nil || cfg.Cache != nil || len(cfg.Clusters) > 0, checkups: cfg.Checkups != nil && cfg.Cache != nil, cache: cfg.Cache,
		limit: newLimiter(rate, now), refreshLimit: newLimiter(refreshes, now), badTokens: newLimiter(rate, now), lookups: newLimiter(lookups, now), lookupAddr: newLimiter(lookupAddr, now), maxSessions: maxSessions,
		totalLimit: newLimiter(total, now), loginTimeout: timeout, loginFloor: floor, update: cfg.Update,
	}
	if len(cfg.Clusters) > 0 {
		if cfg.Auth.InCluster != nil || cfg.Auth.Single != nil || cfg.Cache != nil {
			panic("httpapi: several clusters cannot be combined with in-cluster mode, a single session or one cache")
		}
		a.m = newMulti(cfg)
	}
	return a
}

// guard lets a request through only with a live session, and hands the
// session on in the request's context. Without sign-in (demo mode) it does nothing.
func (a *authn) guard(next http.HandlerFunc) http.Handler {
	if a == nil {
		return next
	}
	if a.m != nil {
		return a.guardMulti(next, false)
	}
	if a.auth.InCluster != nil {
		return a.inClusterGuard(next)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess, had := a.current(r)
		if sess == nil {
			if had {
				a.clearSessionCookie(w, r)
			}
			w.Header().Set("WWW-Authenticate", `Cookie realm="virtlens"`)
			msg := "Not signed in. Sign in to continue."
			if had {
				msg = "Your session has ended. Sign in again."
			}
			writeError(w, http.StatusUnauthorized, msg)
			return
		}
		next(w, r.WithContext(withSession(r.Context(), sess)))
	})
}

// current finds the session for a request, and says whether the request
// carried a session cookie at all.
func (a *authn) current(r *http.Request) (sess *session.Session, hadCookie bool) {
	if a.auth.Single != nil {
		return a.auth.Single, false
	}
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return nil, false
	}
	sess, _ = a.auth.Sessions.Get(c.Value)
	return sess, true
}

type userJSON struct {
	Name   string   `json:"name"`
	Groups []string `json:"groups"`
}

type clusterJSON struct {
	// Name is what tells this cluster from another: the name the operator gave it, or the name the cluster's own
	// objects give. It is empty when none is known, never an address.
	Name string `json:"name"`
	// Address is the API address the server reads, given only when the cluster has no usable name of its own
	// or when the name came from the cluster's objects; it is secondary text, never the heading.
	Address string `json:"address,omitempty"`
}

// clusterShown says how a cluster is shown. configured is what the session or the recording was
// called, which may be an API address. A usable configured name is the name. Otherwise the name
// is the one the snapshot's objects give, when a snapshot is held, and the configured text is
// kept apart as the address. With neither, there is no name.
func clusterShown(configured string, snap *snapshot.Snapshot) clusterJSON {
	if tables.UsableClusterName(configured) {
		return clusterJSON{Name: configured}
	}
	return clusterJSON{Name: tables.ClusterOf(snap).Name, Address: configured}
}

type sessionJSON struct {
	Cluster         clusterJSON `json:"cluster"`
	Demo            bool        `json:"demo"`
	User            *userJSON   `json:"user,omitempty"`
	SingleUser      bool        `json:"singleUser,omitempty"`
	InventoryLoaded *bool       `json:"inventoryLoaded,omitempty"`
	CSRFToken       string      `json:"csrfToken,omitempty"`
	// ClusterSignIn is true in a pod: the cluster signs people in, never VirtLens.
	ClusterSignIn bool `json:"clusterSignIn,omitempty"`
	// CheckupsEnabled is true when the server was started with --enable-checkups and the checkup routes exist.
	CheckupsEnabled bool `json:"checkupsEnabled,omitempty"`
}

func (a *authn) sessionBody(sess *session.Session) sessionJSON {
	groups := sess.User.Groups
	if groups == nil {
		groups = []string{}
	}
	loaded := a.inventory
	cluster := clusterJSON{Name: sess.Cluster}
	if a.m == nil {
		var snap *snapshot.Snapshot
		if a.cache != nil {
			snap = a.cache.Peek(sess)
		}
		cluster = clusterShown(sess.Cluster, snap)
	}
	return sessionJSON{
		Cluster: cluster, User: &userJSON{Name: sess.User.Name, Groups: groups},
		SingleUser: a.auth.Single != nil, InventoryLoaded: &loaded, CSRFToken: sess.CSRFToken, ClusterSignIn: a.auth.InCluster != nil,
		CheckupsEnabled: a.checkups,
	}
}

func (a *authn) sessionInfo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, a.sessionBody(r.Context().Value(ctxKey{}).(*session.Session)))
}

// inventoryReady answers 503 for table data until a collector has read the cluster.
func (a *authn) inventoryReady(next http.HandlerFunc) http.HandlerFunc {
	if a == nil || a.inventory {
		return next
	}
	return func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusServiceUnavailable, "The inventory is not loaded yet.")
	}
}

// ---- login ----

func (a *authn) register(mux *router) {
	if a.auth.Single != nil || a.auth.InCluster != nil || (a.m != nil && a.m.allSingle()) {
		return
	}
	mux.HandleFunc("GET /api/v1/login", a.loginForm)
	mux.HandleFunc("POST /api/v1/login", a.login)
	mux.HandleFunc("POST /api/v1/login/contexts", a.contexts)
	mux.HandleFunc("POST /api/v1/logout", a.logout)
}

// postRoutes are the paths POST is allowed on. Refresh is the one route that
// changes state besides sign-in and sign-out, and exists only with a collector.
func (a *authn) postRoutes() []string {
	if a == nil {
		return nil
	}
	var posts []string
	if a.auth.Single == nil && a.auth.InCluster == nil && (a.m == nil || !a.m.allSingle()) {
		posts = append(posts, loginPosts...)
	}
	if a.cached() {
		posts = append(posts, refreshPath)
	}
	return posts
}

// loginForm gives the login page its CSRF token. The same value goes in a
// cookie, and a login is only accepted when the header matches the cookie.
func (a *authn) loginForm(w http.ResponseWriter, r *http.Request) {
	token := session.RandomToken()
	http.SetCookie(w, &http.Cookie{
		Name: loginCookie, Value: token, Path: "/api/v1/login", MaxAge: 3600,
		HttpOnly: true, Secure: cookieSecure(r), SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, map[string]string{"csrfToken": token})
}

func (a *authn) loginCSRFOK(r *http.Request) bool {
	c, err := r.Cookie(loginCookie)
	return err == nil && c.Value != "" && equal(c.Value, r.Header.Get(csrfHeader))
}

func equal(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

type loginRequest struct {
	// Cluster names the cluster to sign in to on a several-cluster server.
	Cluster       string `json:"cluster"`
	APIURL        string `json:"apiUrl"`
	Token         string `json:"token"`
	CACertificate string `json:"caCertificate"`
	Kubeconfig    string `json:"kubeconfig"`
	Context       string `json:"context"`
}

func (a *authn) readLogin(w http.ResponseWriter, r *http.Request, counted bool) (loginRequest, bool) {
	var req loginRequest
	if !a.loginCSRFOK(r) {
		writeError(w, http.StatusForbidden, "The sign-in form has expired. Reload the page and try again.")
		return req, false
	}
	if counted {
		// The total is looked at first, without counting: an attempt it turns away must not use up its address's own
		// allowance. Trade-off, accepted: enough addresses, each under its own limit, can use the total up and block every
		// sign-in for a minute (six addresses at 10 a minute against 60). Behind a reverse proxy every person has the
		// proxy's address, so the per-address limit is already the whole server's.
		if a.totalLimit.full("all") {
			a.refuseTotal(w)
			return req, false
		}
		if !a.limit.allow(clientAddr(r)) {
			w.Header().Set("Retry-After", "60")
			a.log.Info("sign-in limited", "address", clientAddr(r))
			writeError(w, http.StatusTooManyRequests, "Too many sign-in attempts from this address. Wait a minute and try again.")
			return req, false
		}
		if !a.totalLimit.allow("all") { // another attempt took the last place between the two checks
			a.refuseTotal(w)
			return req, false
		}
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxLoginBody)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "The sign-in request was not understood.")
		return req, false
	}
	return req, true
}

func (a *authn) contexts(w http.ResponseWriter, r *http.Request) {
	req, ok := a.readLogin(w, r, false)
	if !ok {
		return
	}
	kc, err := access.ParseKubeconfig([]byte(req.Kubeconfig), access.PastedKubeconfig)
	if err != nil {
		a.refuseLogin(w, err)
		return
	}
	type contextJSON struct {
		Name    string `json:"name"`
		Cluster string `json:"cluster"`
		User    string `json:"user"`
		Refused string `json:"refused,omitempty"`
	}
	list := []contextJSON{}
	for _, c := range kc.Contexts() {
		list = append(list, contextJSON{Name: c.Name, Cluster: c.Cluster, User: c.User, Refused: c.Refused})
	}
	writeJSON(w, map[string]any{"current": kc.Current(), "contexts": list})
}

func (a *authn) login(w http.ResponseWriter, r *http.Request) {
	if a.m != nil {
		a.loginMulti(w, r)
		return
	}
	req, ok := a.readLogin(w, r, true)
	if !ok {
		return
	}
	previous, _ := a.current(r)
	if previous == nil {
		a.auth.Sessions.Sweep()
		if a.auth.Sessions.Len() >= a.maxSessions {
			a.tooMany(w)
			return
		}
	}
	cfg, cluster, err := buildConfig(req)
	if err != nil {
		a.refuseLogin(w, err)
		return
	}
	if !a.auth.AllowedAPIHosts.Allows(hostOfURL(cfg.Host)) {
		session.Wipe(cfg)
		a.refuseLogin(w, &access.UserError{
			Msg:    "That address is not one this VirtLens signs in to. The person who runs VirtLens lists the API addresses it may use with --allowed-api-hosts.",
			Detail: "address " + hostOfURL(cfg.Host) + " is not in --allowed-api-hosts",
		})
		return
	}
	started := time.Now()
	ctx, cancel := context.WithTimeout(r.Context(), a.loginTimeout)
	defer cancel()
	user, err := access.Identify(ctx, cfg)
	if err != nil {
		session.Wipe(cfg)
		a.holdToFloor(r.Context(), started, err)
		a.refuseLogin(w, err)
		return
	}
	// A browser signing in again leaves its earlier session behind otherwise,
	// with the earlier token still held.
	if previous != nil {
		a.auth.Sessions.Delete(previous.ID)
	}
	fullRead := a.cache != nil && a.cache.Admit(ctx, cfg)
	sess, ok := a.auth.Sessions.CreateAs(a.maxSessions, user, cluster, cfg, fullRead)
	if !ok {
		session.Wipe(cfg)
		a.tooMany(w)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: sess.ID, Path: "/",
		HttpOnly: true, Secure: cookieSecure(r), SameSite: http.SameSiteStrictMode,
	})
	a.log.Info("sign-in", "user", user.Name, "cluster", cluster)
	writeJSON(w, a.sessionBody(sess))
}

// holdToFloor waits until a sign-in that did not reach a Kubernetes API server has taken at least the floor, so
// that a connection refused at once is not told from a host that answered slowly. It is no defence against a
// host that is slower than the floor: the limit of this is in the decision ledger.
func (a *authn) holdToFloor(ctx context.Context, started time.Time, err error) {
	if !access.IsUnreachable(err) {
		return
	}
	if wait := a.loginFloor - time.Since(started); wait > 0 {
		select {
		case <-time.After(wait):
		case <-ctx.Done():
		}
	}
}

// hostOfURL is the host:port of a cluster address as the credentials hold it.
func hostOfURL(address string) string {
	if u, err := url.Parse(address); err == nil && u.Host != "" {
		return u.Host
	}
	return address
}

func (a *authn) refuseTotal(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "60")
	a.log.Warn("sign-in limited: too many attempts from all addresses together")
	writeError(w, http.StatusTooManyRequests, "Too many sign-in attempts have been made to VirtLens in the last minute. Wait a minute and try again.")
}

func (a *authn) tooMany(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "60")
	a.log.Warn("sign-in refused: session cap reached", "max", a.maxSessions)
	writeError(w, http.StatusTooManyRequests, "VirtLens has too many people signed in right now. Try again in a few minutes.")
}

// clientAddr is the address the connection came from. X-Forwarded-For is not
// trusted: any client can set it.
func clientAddr(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

func buildConfig(req loginRequest) (*rest.Config, string, error) {
	if req.Kubeconfig != "" {
		if req.APIURL != "" || req.Token != "" {
			return nil, "", &access.UserError{Msg: "Give either an API address and a token, or a kubeconfig, not both."}
		}
		kc, err := access.ParseKubeconfig([]byte(req.Kubeconfig), access.PastedKubeconfig)
		if err != nil {
			return nil, "", err
		}
		name := req.Context
		if name == "" {
			name = kc.Current()
		}
		if name == "" {
			return nil, "", &access.UserError{Msg: "Choose which context of the kubeconfig to use."}
		}
		return kc.Config(name)
	}
	return access.TokenConfig(req.APIURL, req.Token, []byte(req.CACertificate))
}

// refuseLogin answers a failed sign-in. A message meant for the person is
// shown; anything else is logged by type only and shown as a general failure.
func (a *authn) refuseLogin(w http.ResponseWriter, err error) {
	var ue *access.UserError
	if errors.As(err, &ue) {
		a.log.Info("sign-in refused", "reason", ue.Msg, "detail", ue.Detail)
		writeError(w, http.StatusBadRequest, ue.Msg)
		return
	}
	a.log.Error("sign-in failed", "error_type", fmt.Sprintf("%T", err))
	writeError(w, http.StatusInternalServerError, "Sign-in failed. Try again.")
}

func (a *authn) logout(w http.ResponseWriter, r *http.Request) {
	if a.m != nil {
		a.logoutMulti(w, r)
		return
	}
	sess, _ := a.current(r)
	if sess == nil {
		a.clearSessionCookie(w, r)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if !equal(sess.CSRFToken, r.Header.Get(csrfHeader)) {
		writeError(w, http.StatusForbidden, "The sign-out request was refused. Reload the page and try again.")
		return
	}
	a.auth.Sessions.Delete(sess.ID)
	a.clearSessionCookie(w, r)
	a.log.Info("sign-out", "user", sess.User.Name, "cluster", sess.Cluster)
	w.WriteHeader(http.StatusNoContent)
}

func (a *authn) clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: cookieSecure(r), SameSite: http.SameSiteStrictMode,
	})
}

// cookieSecure is true except for one documented case: a request over plain
// HTTP to a loopback address, which is how a person runs VirtLens on their own
// machine without a certificate. Browsers other than Chrome and Firefox refuse
// a Secure cookie there. Anywhere else the cookie is Secure.
// overHTTPS is true when the request arrived over TLS, directly or, as the sign-in proxy and the route
// do, through a proxy that says so in X-Forwarded-Proto.
func overHTTPS(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

func cookieSecure(r *http.Request) bool {
	return overHTTPS(r) || !isLoopbackHost(r.Host)
}

func isLoopbackHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// loopbackHostOnly refuses a request whose Host header is not a loopback name.
// In single-user mode the server holds the owner's credentials, and a web page
// on another site could otherwise reach it by pointing its own name at
// 127.0.0.1 (DNS rebinding). The same holds for a server with no sign-in that
// listens on loopback, which serves its whole bundle to any request: always is
// true for it.
func (a *authn) loopbackHostOnly(always bool, next http.Handler) http.Handler {
	single := a != nil && (a.auth.Single != nil || (a.m != nil && a.m.singles > 0))
	if !always && !single {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopbackHost(r.Host) {
			writeError(w, http.StatusForbidden, "This VirtLens answers only on localhost.")
			return
		}
		next.ServeHTTP(w, r)
	})
}
