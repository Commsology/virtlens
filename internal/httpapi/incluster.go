package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/access"
	"github.com/neil1taylor/virtlens/internal/session"
)

// In a pod nobody signs in to VirtLens. Each request carries the user's own
// token, one of two ways:
//
//   - X-Forwarded-Access-Token, set by the oauth-proxy sidecar. It is believed
//     only when the connection comes from a loopback address, which is the
//     sidecar sharing the pod's network. From any other address the header is
//     ignored, as if it were not there.
//   - Authorization: Bearer, sent by the console's proxy for the console plugin.
//
// Either way the cluster is asked who the token belongs to (a
// SelfSubjectReview), the answer is remembered for 60 seconds, and every read
// is made with that token. No cookie is set and no session is stored.
const (
	forwardedTokenHeader = "X-Forwarded-Access-Token"
	identityTTL          = 60 * time.Second
	// A token not seen for this long is forgotten, and its snapshot with it.
	tokenIdle = 5 * time.Minute
)

type credentialSource int

const (
	fromProxy credentialSource = iota + 1
	fromBearer
)

type sourceKey struct{}

// InCluster names the cluster a pod runs in. Requests carry the user's token
// in a header; the pod's own service account token is never used to read.
type InCluster struct {
	Host   string
	CAData []byte
	Name   string
}

// Janitor forgets idle tokens every interval until ctx ends.
func (a *Auth) Janitor(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			a.tokens().sweep()
		}
	}
}

// End ends a session whose token the cluster rejected: it leaves the store, or
// the in-cluster token cache, and its credentials are wiped.
func (a *Auth) End(s *session.Session) {
	if a.Sessions != nil {
		a.Sessions.Delete(s.ID)
	}
	a.tokens().forget(s)
}

func (a *Auth) tokens() *tokenCache {
	a.tokenOnce.Do(func() {
		now := a.Now
		if now == nil {
			now = time.Now
		}
		max := a.MaxSessions
		if max == 0 {
			max = DefaultMaxSessions
		}
		perUser := a.MaxTokensPerUser
		if perUser == 0 {
			perUser = DefaultMaxTokensPerUser
		}
		a.tokenCache = &tokenCache{now: now, max: max, perUser: perUser, secret: []byte(session.RandomToken()), entries: map[string]*tokenEntry{}}
	})
	return a.tokenCache
}

type tokenEntry struct {
	ready    chan struct{} // closed when sess or err is set
	sess     *session.Session
	err      error
	user     string // the user name the cluster gave, once the entry is ready and not an error
	checked  time.Time
	lastUsed time.Time
}

// tokenCache holds who each token belongs to. It is keyed by a hash of the
// token; the token itself is held only inside the session's credentials.
//
// Room is made by policy and never by locking people out: one user name holds at most perUser entries (the
// least recently used of that user goes first), and when the cache holds more than max, the least recently used
// entry of the user holding the most goes first. An entry still being asked about is never let go.
type tokenCache struct {
	now     func() time.Time
	max     int
	perUser int
	// refusedFull counts the new people turned away since the last warning, and lastFullWarn is when it was given.
	refusedFull  int
	lastFullWarn time.Time
	secret       []byte
	mu           sync.Mutex
	entries      map[string]*tokenEntry
}

var (
	errTooManyTokens  = errors.New("too many people are using VirtLens at once")
	errRejectedOften  = errors.New("this token was rejected too many times in a minute")
	errTooManyLookups = errors.New("too many tokens VirtLens has not seen before were checked in a minute")
)

func tokenID(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// csrfFor is the CSRF token of whoever holds this token. It is derived from a
// secret only this process knows, so it stays the same when the identity is
// read again and a page on another site cannot work it out.
func (c *tokenCache) csrfFor(id string) string {
	m := hmac.New(sha256.New, c.secret)
	m.Write([]byte("csrf|" + id))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func sameUser(a, b session.User) bool { return a.Name == b.Name && slices.Equal(a.Groups, b.Groups) }

// session returns the session for a token, asking the cluster who the token
// belongs to when the last answer is older than 60 seconds. Concurrent requests
// with one token share one question.
func (a *authn) tokenSession(ctx context.Context, token, addr string) (*session.Session, error) {
	c := a.auth.tokens()
	id := tokenID(token)
	for {
		c.mu.Lock()
		e := c.entries[id]
		now := c.now()
		switch {
		case e != nil && !isReady(e):
			c.mu.Unlock()
			select {
			case <-e.ready:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			continue
		case e != nil && e.err == nil && !ended(e.sess) && now.Sub(e.checked) < identityTTL:
			e.lastUsed = now
			c.mu.Unlock()
			return e.sess, nil
		}
		c.sweepLocked(now)
		c.mu.Unlock()
		// Only a token the cluster has already rejected is held back, and only
		// that token: a token the cluster accepts is never refused here.
		if a.badTokens.full(id) {
			return nil, errRejectedOften
		}
		c.mu.Lock()
		if again := c.entries[id]; again != e {
			c.mu.Unlock()
			continue
		}
		if e == nil {
			// A full cache has room only for a person who is not active: an entry used in the last minute is
			// never let go, so people taking turns cannot make each other ask the cluster again. Checked before
			// anything is spent on the new token.
			if !c.roomLocked(now) {
				c.mu.Unlock()
				a.noteCacheFull(c, now)
				return nil, errTooManyTokens
			}
			// A token never seen (or forgotten) costs the cluster an identity check, however it came: counted
			// for this caller address and for all callers, so random tokens cannot send unlimited checks. It is
			// spent here, once the entry is known to be ours to make, so several requests with one new token
			// spend one check.
			if !a.lookupAddr.allow(addr) || !a.lookups.allow("all") {
				c.mu.Unlock()
				return nil, errTooManyLookups
			}
		}
		fresh := &tokenEntry{ready: make(chan struct{}), lastUsed: now}
		previous := e
		c.entries[id] = fresh
		c.mu.Unlock()
		a.identify(ctx, c, id, token, previous, fresh)
		if fresh.err != nil {
			return nil, fresh.err
		}
		return fresh.sess, nil
	}
}

func isReady(e *tokenEntry) bool {
	select {
	case <-e.ready:
		return true
	default:
		return false
	}
}

func ended(s *session.Session) bool {
	select {
	case <-s.Done():
		return true
	default:
		return false
	}
}

// identify fills in a new entry. If the same user is still behind the token,
// the entry keeps the session it had, so the user's snapshot is not rebuilt
// every minute.
func (a *authn) identify(ctx context.Context, c *tokenCache, id, token string, previous, fresh *tokenEntry) {
	ic := a.auth.InCluster
	cfg := access.UserConfig(&rest.Config{Host: ic.Host, TLSClientConfig: rest.TLSClientConfig{CAData: ic.CAData}}, token)
	user, err := access.Identify(ctx, cfg)
	var sess *session.Session
	var reuse bool
	if err == nil {
		reuse = previous != nil && previous.err == nil && previous.sess != nil && !ended(previous.sess) && sameUser(previous.sess.User, user)
		if !reuse {
			full := a.cache != nil && a.cache.Admit(ctx, cfg)
			sess = session.Transient(id, user, ic.Name, cfg, full, c.now())
			sess.CSRFToken = c.csrfFor(id)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	defer close(fresh.ready)
	if err != nil {
		var ue *access.UserError
		if errors.As(err, &ue) && ue.Msg != access.Unreachable {
			a.badTokens.allow(id)
		}
		session.Wipe(cfg)
		fresh.err = err
		delete(c.entries, id)
		if previous != nil && previous.sess != nil {
			previous.sess.End()
		}
		return
	}
	fresh.checked = c.now()
	fresh.user = user.Name
	if reuse {
		session.Wipe(cfg)
		fresh.sess = previous.sess
		return
	}
	fresh.sess = sess
	if previous != nil && previous.sess != nil {
		previous.sess.End()
	}
	if !c.makeRoomLocked(id, user.Name) {
		sess.End()
		fresh.sess, fresh.err = nil, errTooManyTokens
		delete(c.entries, id)
	}
}

// makeRoomLocked lets go of entries so that the new one for user (already in the cache under keepID) fits. It
// first holds the user to perUser entries, letting go of their least recently used; then, while the cache holds
// more than max, it lets go of the least recently used entry of whoever holds the most. It says false only when
// the cache is over max and every entry but the new one is still being asked about.
func (c *tokenCache) makeRoomLocked(keepID, user string) bool {
	now := c.now()
	for {
		others, oldest := 0, ""
		for id, e := range c.entries {
			if id == keepID || !isReady(e) || e.sess == nil || e.user != user {
				continue
			}
			others++
			if oldest == "" || e.lastUsed.Before(c.entries[oldest].lastUsed) {
				oldest = id
			}
		}
		if others < c.perUser {
			break
		}
		c.evictLocked(oldest)
	}
	for len(c.entries) > c.max {
		counts := map[string]int{}
		oldest := map[string]string{}
		for id, e := range c.entries {
			if id == keepID || !isReady(e) || e.sess == nil || now.Sub(e.lastUsed) < identityTTL {
				continue // an entry used in the last minute is in use: it is not let go for a newcomer
			}
			counts[e.user]++
			if o, ok := oldest[e.user]; !ok || e.lastUsed.Before(c.entries[o].lastUsed) {
				oldest[e.user] = id
			}
		}
		heaviest, found := "", false
		for u, n := range counts {
			if !found || n > counts[heaviest] || n == counts[heaviest] && c.entries[oldest[u]].lastUsed.Before(c.entries[oldest[heaviest]].lastUsed) {
				heaviest, found = u, true
			}
		}
		if !found {
			return false
		}
		c.evictLocked(oldest[heaviest])
	}
	return true
}

// roomLocked says whether a new entry fits: the cache is under its size, or some entry has been idle long enough to
// be let go.
func (c *tokenCache) roomLocked(now time.Time) bool {
	if len(c.entries) < c.max {
		return true
	}
	for _, e := range c.entries {
		if isReady(e) && e.sess != nil && now.Sub(e.lastUsed) >= identityTTL {
			return true
		}
	}
	return false
}

// noteCacheFull counts a person turned away because every entry is in use, and says so in the log once a minute, so
// that an owner can see the limit is too small.
func (a *authn) noteCacheFull(c *tokenCache, now time.Time) {
	c.mu.Lock()
	c.refusedFull++
	n, warn := c.refusedFull, c.lastFullWarn.IsZero() || now.Sub(c.lastFullWarn) >= time.Minute
	if warn {
		c.lastFullWarn, c.refusedFull = now, 0
	}
	c.mu.Unlock()
	if warn {
		a.log.Warn("token cache is full of people active in the last minute, so a new person was refused; raise --max-sessions (maxUsers in the chart)", "limit", c.max, "refused", n)
	}
}

func (c *tokenCache) evictLocked(id string) {
	if e := c.entries[id]; e != nil && e.sess != nil {
		e.sess.End()
	}
	delete(c.entries, id)
}

func (c *tokenCache) sweep() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sweepLocked(c.now())
}

func (c *tokenCache) sweepLocked(now time.Time) {
	for id, e := range c.entries {
		if isReady(e) && now.Sub(e.lastUsed) >= tokenIdle {
			if e.sess != nil {
				e.sess.End()
			}
			delete(c.entries, id)
		}
	}
}

func (c *tokenCache) forget(s *session.Session) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e := c.entries[s.ID]; e != nil && e.sess == s {
		delete(c.entries, s.ID)
	}
	s.End()
}

// credentials finds the user's token in the request: the proxy's header from a
// loopback connection first, otherwise an Authorization: Bearer header.
func credentials(r *http.Request) (string, credentialSource) {
	if isLoopbackAddr(r.RemoteAddr) {
		if t := strings.TrimSpace(r.Header.Get(forwardedTokenHeader)); t != "" {
			return t, fromProxy
		}
	}
	if scheme, rest, ok := strings.Cut(r.Header.Get("Authorization"), " "); ok && strings.EqualFold(scheme, "Bearer") {
		if t := strings.TrimSpace(rest); t != "" {
			return t, fromBearer
		}
	}
	return "", 0
}

func isLoopbackAddr(remote string) bool {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

// inClusterGuard is guard for a pod: the token in the request is the sign-in.
func (a *authn) inClusterGuard(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, source := credentials(r)
		if token == "" {
			w.Header().Set("WWW-Authenticate", `Bearer realm="virtlens"`)
			writeClusterSignIn(w)
			return
		}
		sess, err := a.tokenSession(r.Context(), token, clientAddr(r))
		if err != nil {
			a.refuseToken(w, err)
			return
		}
		ctx := withSession(r.Context(), sess)
		ctx = context.WithValue(ctx, sourceKey{}, source)
		next(w, r.WithContext(ctx))
	})
}

func (a *authn) refuseToken(w http.ResponseWriter, err error) {
	var ue *access.UserError
	switch {
	case errors.Is(err, errTooManyTokens):
		w.Header().Set("Retry-After", "60")
		writeError(w, http.StatusTooManyRequests, "VirtLens has too many people using it right now: every place was used in the last minute. The person who runs VirtLens can raise --max-sessions (maxUsers in the chart). Try again in a few minutes.")
	case errors.Is(err, errTooManyLookups):
		w.Header().Set("Retry-After", "60")
		a.log.Warn("token lookups limited: too many tokens not seen before in a minute")
		writeError(w, http.StatusTooManyRequests, "VirtLens is checking too many new sign-ins right now. Wait a minute and try again.")
	case errors.Is(err, errRejectedOften):
		w.Header().Set("Retry-After", "60")
		writeError(w, http.StatusTooManyRequests, "This token was rejected too many times. Wait a minute and try again.")
	case errors.Is(err, context.Canceled):
	case errors.As(err, &ue) && ue.Msg != access.Unreachable:
		a.log.Info("token refused", "reason", ue.Msg)
		w.Header().Set("WWW-Authenticate", `Bearer realm="virtlens", error="invalid_token"`)
		writeClusterSignIn(w)
	default:
		a.log.Warn("could not ask the cluster who a token belongs to", "error_type", errorType(err))
		writeError(w, http.StatusBadGateway, "VirtLens could not reach the cluster to check who you are. Try again in a moment.")
	}
}

const clusterSignInFailed = "Sign-in through the cluster failed. Reload the page. If it happens again, sign out of the cluster console and sign in again."

// writeClusterSignIn answers a request that came without a usable token. In a
// pod there is no VirtLens sign-in form: the cluster signs people in, so the
// answer says that and the page shows the message instead of a form.
func writeClusterSignIn(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": clusterSignInFailed, "signIn": "cluster", "requestId": requestID(w)})
}

// csrfNeeded says whether a state-changing request must carry the CSRF token.
// A browser can be made to send the proxy's cookie from another site, so
// requests the proxy authenticated need it. A request with an Authorization
// header cannot be forged from another site, so a bearer request does not.
func csrfNeeded(r *http.Request) bool {
	src, _ := r.Context().Value(sourceKey{}).(credentialSource)
	return src != fromBearer
}
