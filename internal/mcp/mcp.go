// Package mcp is a read-only Model Context Protocol server. It exposes a few
// tools, each of which reads one route of the VirtLens API with the caller's own
// credentials, and nothing else: there is no tool that writes, and the only
// request the server ever makes is GET.
//
// It speaks the 2026-07-28 revision (each request carries its own metadata) and
// the 2025-11-25 revision (an initialize handshake), over stdio and over
// streamable HTTP. It keeps no session and holds no credential between calls.
package mcp

import (
	"net/http"
	"sync"
	"time"
)

// Defaults for a Config field left at zero.
const (
	DefaultCallsPerMinute = 60
	DefaultMaxInFlight    = 4
	DefaultMaxResultBytes = 128 << 10
	DefaultCallTimeout    = 60 * time.Second
	DefaultBodyTimeout    = 30 * time.Second
)

// Config is what a server needs. API is the handler every tool reads through; it
// is the VirtLens handler itself, so a tool's answer is exactly what the web
// interface would be given, with the same sign-in, scope and limits.
type Config struct {
	API     http.Handler
	Version string
	// CallsPerMinute is how many tool calls one caller may make in a minute.
	CallsPerMinute int
	// MaxInFlight is how many tool calls may run at once, for all callers.
	MaxInFlight int
	// MaxInFlightPerCaller is how many of those one caller may hold; zero means half of MaxInFlight, at least one.
	MaxInFlightPerCaller int
	// BodyTimeout is how long a message may take to arrive over HTTP; zero means DefaultBodyTimeout.
	BodyTimeout time.Duration
	// LoopbackOnly says the server answers only on a loopback host name, as with a
	// kubeconfig's own credentials: a request for any other Host is refused.
	LoopbackOnly bool
	// MaxResultBytes is the largest answer from the API that a result will carry.
	// A larger one is refused whole, never cut.
	MaxResultBytes int
	// CallTimeout is how long one read may take.
	CallTimeout time.Duration
	Now         func() time.Time
}

// Server answers MCP requests.
type Server struct {
	cfg   Config
	slots chan struct{}
	rate  *rateLimit
	mu    sync.Mutex
	held  map[string]int // calls running now, by caller
}

// New builds a server.
func New(cfg Config) *Server {
	if cfg.CallsPerMinute <= 0 {
		cfg.CallsPerMinute = DefaultCallsPerMinute
	}
	if cfg.MaxInFlight <= 0 {
		cfg.MaxInFlight = DefaultMaxInFlight
	}
	if cfg.MaxInFlightPerCaller <= 0 {
		cfg.MaxInFlightPerCaller = max(1, cfg.MaxInFlight/2)
	}
	if cfg.BodyTimeout <= 0 {
		cfg.BodyTimeout = DefaultBodyTimeout
	}
	if cfg.MaxResultBytes <= 0 {
		cfg.MaxResultBytes = DefaultMaxResultBytes
	}
	if cfg.CallTimeout <= 0 {
		cfg.CallTimeout = DefaultCallTimeout
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Server{cfg: cfg, slots: make(chan struct{}, cfg.MaxInFlight), rate: newRateLimit(cfg.CallsPerMinute, cfg.Now), held: map[string]int{}}
}

// rateLimit allows each key a number of events in any sliding minute.
type rateLimit struct {
	now  func() time.Time
	max  int
	mu   sync.Mutex
	hits map[string][]time.Time
}

func newRateLimit(max int, now func() time.Time) *rateLimit {
	return &rateLimit{now: now, max: max, hits: map[string][]time.Time{}}
}

// allow records an event for key and says whether it is within the limit. A
// refused event is not recorded, so waiting out the minute is enough.
func (l *rateLimit) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if len(l.hits) > 4096 {
		for k := range l.hits {
			if len(l.recent(k, now)) == 0 {
				delete(l.hits, k)
			}
		}
	}
	recent := l.recent(key, now)
	if len(recent) >= l.max {
		l.hits[key] = recent
		return false
	}
	l.hits[key] = append(recent, now)
	return true
}

func (l *rateLimit) recent(key string, now time.Time) []time.Time {
	kept := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if now.Sub(t) < time.Minute {
			kept = append(kept, t)
		}
	}
	return kept
}

// acquire takes one of the shared slots for key, unless the server is full or
// key already holds its share. The returned function gives it back.
func (s *Server) acquire(key string) (release func(), ok bool) {
	s.mu.Lock()
	if s.held[key] >= s.cfg.MaxInFlightPerCaller {
		s.mu.Unlock()
		return nil, false
	}
	select {
	case s.slots <- struct{}{}:
	default:
		s.mu.Unlock()
		return nil, false
	}
	s.held[key]++
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		if s.held[key]--; s.held[key] == 0 {
			delete(s.held, key)
		}
		s.mu.Unlock()
		<-s.slots
	}, true
}
