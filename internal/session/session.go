// Package session keeps signed-in users in memory. A session holds the user's
// own credentials for the cluster; nothing is written to disk, and the browser
// only ever sees a random session ID.
package session

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"slices"
	"sync"
	"time"

	"k8s.io/client-go/rest"
)

const (
	// IdleTimeout ends a session that has not been used for this long.
	IdleTimeout = time.Hour
	// AbsoluteTimeout ends a session this long after sign-in, however busy.
	AbsoluteTimeout = 8 * time.Hour
)

// User is who the cluster says the token belongs to.
type User struct {
	Name   string
	Groups []string
}

// Session is one sign-in. Config holds the user's credentials and is wiped
// when the session ends.
type Session struct {
	ID        string
	CSRFToken string
	User      User
	Cluster   string
	Config    *rest.Config

	created time.Time
	lastUse time.Time

	key  string
	done chan struct{}

	mu         sync.Mutex // guards ended, Config's contents, the full-read fields and held
	held       map[string]any
	ended      bool
	fullRead   bool
	fullReadAt time.Time
	// optional says whether the user may also list the optional kinds (ConfigMaps and Jobs, for the checkups) cluster-wide;
	// optionalAt is when that was last decided, zero before it ever was.
	optional   bool
	optionalAt time.Time
}

func newSession(u User, cluster string, cfg *rest.Config) *Session {
	return &Session{
		ID: RandomToken(), CSRFToken: RandomToken(), User: u, Cluster: cluster, Config: cfg,
		key: clusterKey(cfg), done: make(chan struct{}),
	}
}

// clusterKey names the cluster a config talks to: its address and the trust
// root it was given. Two sessions share a snapshot only when this matches, so a
// user who names their own address, or the same address under another CA, can
// never be handed another cluster's data.
func clusterKey(cfg *rest.Config) string { return ClusterKeyOf(cfg) }

// ClusterKeyOf is the key a session made with cfg has: the address and the trust
// root. The several-cluster server compares it with the key of the cluster a
// request names, so a session of one cluster is never used for another.
func ClusterKeyOf(cfg *rest.Config) string {
	if cfg == nil {
		return ""
	}
	sum := sha256.Sum256(cfg.CAData)
	return cfg.Host + "|" + base64.RawURLEncoding.EncodeToString(sum[:8])
}

// ClusterKey identifies the cluster and trust root this session signed in to.
func (s *Session) ClusterKey() string { return s.key }

// Done is closed when the session ends (logout, expiry or replacement). Work
// done with the session's credentials stops when it closes.
func (s *Session) Done() <-chan struct{} { return s.done }

// Credentials returns a private copy of the session's credentials for one
// piece of work, and false once the session has ended. Wiping the session
// later does not change the copy, so a request already running never sends a
// half-cleared token. The caller drops the copy with Wipe when it is done.
func (s *Session) Credentials() (*rest.Config, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended || s.Config == nil {
		return nil, false
	}
	cp := rest.CopyConfig(s.Config)
	cp.CAData = slices.Clone(cp.CAData)
	cp.CertData = slices.Clone(cp.CertData)
	cp.KeyData = slices.Clone(cp.KeyData)
	return cp, true
}

// FullRead says whether the cluster last told VirtLens that this user may list
// everything the collector reads, in every namespace.
func (s *Session) FullRead() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fullRead
}

// FullReadCheckedAt is when FullRead was last decided.
func (s *Session) FullReadCheckedAt() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fullReadAt
}

// SetFullRead records the result of a full-read check.
func (s *Session) SetFullRead(v bool, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fullRead, s.fullReadAt = v, at
}

// OptionalRead says whether the cluster last told VirtLens that this user may list the optional kinds in every namespace.
func (s *Session) OptionalRead() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.optional
}

// OptionalCheckedAt is when OptionalRead was last decided; zero if it never was.
func (s *Session) OptionalCheckedAt() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.optionalAt
}

// SetOptionalRead records the result of the check of the optional kinds.
func (s *Session) SetOptionalRead(v bool, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.optional, s.optionalAt = v, at
}

// Hold keeps a value in memory for as long as this session lives, under a key of
// the caller's. It is dropped when the session ends. A nil value drops the key.
// Nothing here is written to disk. A session that has ended holds nothing.
func (s *Session) Hold(key string, v any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return
	}
	if v == nil {
		delete(s.held, key)
		return
	}
	if s.held == nil {
		s.held = map[string]any{}
	}
	s.held[key] = v
}

// Held returns what Hold kept under key, or nil.
func (s *Session) Held(key string) any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.held[key]
}

// end closes Done and wipes the session's own credentials. Copies handed out
// by Credentials are not touched.
func (s *Session) end() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return
	}
	s.ended = true
	s.held = nil
	close(s.done)
	Wipe(s.Config)
}

// Store holds the live sessions.
type Store struct {
	now      func() time.Time
	mu       sync.Mutex
	sessions map[string]*Session
}

// NewStore returns an empty store that reads time from now.
func NewStore(now func() time.Time) *Store {
	return &Store{now: now, sessions: map[string]*Session{}}
}

// RandomToken returns 32 random bytes as base64url, for session IDs and CSRF tokens.
func RandomToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("no secure random source: " + err.Error())
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// Create starts a session for a user who has just signed in.
func (s *Store) Create(u User, cluster string, cfg *rest.Config) *Session {
	sess, _ := s.CreateIfRoom(0, u, cluster, cfg)
	return sess
}

// CreateIfRoom is Create, but refuses (after sweeping expired sessions) when
// max sessions are already live. A max of 0 means no limit.
func (s *Store) CreateIfRoom(max int, u User, cluster string, cfg *rest.Config) (*Session, bool) {
	return s.CreateAs(max, u, cluster, cfg, false)
}

// CreateAs is CreateIfRoom for a user whose full-read check has been made:
// fullRead is its result, taken now.
func (s *Store) CreateAs(max int, u User, cluster string, cfg *rest.Config, fullRead bool) (*Session, bool) {
	return s.CreateWithin(max, 0, u, cluster, cfg, fullRead)
}

// CreateWithin is CreateAs that also refuses when maxCluster sessions of the
// named cluster are already live. A maxCluster of 0 means no limit. Both limits
// are checked and the session added under one lock, so two sign-ins at once
// cannot both take the last place.
func (s *Store) CreateWithin(max, maxCluster int, u User, cluster string, cfg *rest.Config, fullRead bool) (*Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweepLocked()
	if max > 0 && len(s.sessions) >= max {
		return nil, false
	}
	if maxCluster > 0 {
		n := 0
		for _, sess := range s.sessions {
			if sess.Cluster == cluster {
				n++
			}
		}
		if n >= maxCluster {
			return nil, false
		}
	}
	now := s.now()
	sess := newSession(u, cluster, cfg)
	sess.created, sess.lastUse = now, now
	sess.fullRead, sess.fullReadAt = fullRead, now
	s.sessions[sess.ID] = sess
	return sess, true
}

// Replace is CreateWithin for a user who is signing in again to the cluster
// they already hold prev for: prev takes no place while the new session is
// counted, and is ended only when the new one has been added, all under one
// lock. A refused replacement leaves prev alone, so a user is never left with
// no session by a sign-in that did not go through. prev may be nil.
func (s *Store) Replace(prev *Session, max, maxCluster int, u User, cluster string, cfg *rest.Config, fullRead bool) (*Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweepLocked()
	total, inCluster := 0, 0
	for _, sess := range s.sessions {
		if sess == prev {
			continue
		}
		total++
		if sess.Cluster == cluster {
			inCluster++
		}
	}
	if (max > 0 && total >= max) || (maxCluster > 0 && inCluster >= maxCluster) {
		return nil, false
	}
	if prev != nil {
		if _, held := s.sessions[prev.ID]; held {
			s.dropLocked(prev)
		}
	}
	now := s.now()
	sess := newSession(u, cluster, cfg)
	sess.created, sess.lastUse = now, now
	sess.fullRead, sess.fullReadAt = fullRead, now
	s.sessions[sess.ID] = sess
	return sess, true
}

// Permanent is a session that is not in any store and never expires. Single-user
// mode uses it for the credentials of the person who started the process.
func Permanent(u User, cluster string, cfg *rest.Config) *Session {
	return newSession(u, cluster, cfg)
}

// Transient is a session that is in no store: its owner holds it and ends it.
// The in-cluster server makes one per token and names it by a hash of the token
// so the same user keeps the same snapshot from one identity check to the next.
func Transient(id string, u User, cluster string, cfg *rest.Config, fullRead bool, at time.Time) *Session {
	s := newSession(u, cluster, cfg)
	s.ID = id
	s.fullRead, s.fullReadAt = fullRead, at
	return s
}

// End ends a session that is in no store: closes Done and wipes its credentials.
func (s *Session) End() { s.end() }

// Get finds a live session and counts the call as use. An expired session is
// wiped and not found.
func (s *Store) Get(id string) (*Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[id]
	if !ok {
		return nil, false
	}
	if s.expired(sess) {
		s.dropLocked(sess)
		return nil, false
	}
	sess.lastUse = s.now()
	return sess, true
}

// Delete ends a session and drops its credentials.
func (s *Store) Delete(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess, ok := s.sessions[id]; ok {
		s.dropLocked(sess)
	}
}

// LenFor is the number of live sessions of the named cluster.
func (s *Store) LenFor(cluster string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, sess := range s.sessions {
		if sess.Cluster == cluster && !s.expired(sess) {
			n++
		}
	}
	return n
}

// Sweep wipes every expired session.
func (s *Store) Sweep() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweepLocked()
}

// Len is the number of sessions held, expired or not.
func (s *Store) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sessions)
}

// Janitor sweeps every interval until ctx ends, so a token does not sit in
// memory after its session expired just because nobody called.
func (s *Store) Janitor(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.Sweep()
		}
	}
}

func (s *Store) expired(sess *Session) bool {
	now := s.now()
	return now.Sub(sess.lastUse) >= IdleTimeout || now.Sub(sess.created) >= AbsoluteTimeout
}

func (s *Store) sweepLocked() {
	for _, sess := range s.sessions {
		if s.expired(sess) {
			s.dropLocked(sess)
		}
	}
}

func (s *Store) dropLocked(sess *Session) {
	delete(s.sessions, sess.ID)
	sess.end()
}

// Wipe drops the session's references to the credentials in cfg and zeroes the
// key bytes it holds. Go strings cannot be zeroed and client-go keeps its own
// copy of a token, so this does not promise the token has left the process's memory.
func Wipe(cfg *rest.Config) {
	if cfg == nil {
		return
	}
	cfg.BearerToken = ""
	cfg.BearerTokenFile = ""
	cfg.Username = ""
	cfg.Password = ""
	clear(cfg.KeyData)
	cfg.KeyData = nil
	cfg.CertData = nil
}
