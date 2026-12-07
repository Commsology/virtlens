package httpapi

import (
	"sync"
	"time"
)

const limiterWindow = time.Minute

// limiter allows each address a number of events in any sliding minute.
type limiter struct {
	now       func() time.Time
	max       int
	mu        sync.Mutex
	hits      map[string][]time.Time
	lastSweep time.Time
}

func newLimiter(max int, now func() time.Time) *limiter {
	return &limiter{now: now, max: max, hits: map[string][]time.Time{}, lastSweep: now()}
}

// allow records an event for addr and says whether it is within the limit.
// A refused event is not recorded, so waiting out the minute is enough.
func (l *limiter) allow(addr string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.lastSweep) >= limiterWindow || len(l.hits) > 4096 {
		for a := range l.hits {
			if len(l.recent(a, now)) == 0 {
				delete(l.hits, a)
			}
		}
		l.lastSweep = now
	}
	recent := l.recent(addr, now)
	if len(recent) >= l.max {
		l.hits[addr] = recent
		return false
	}
	l.hits[addr] = append(recent, now)
	return true
}

// recent returns addr's events inside the window, dropping the older ones.
func (l *limiter) recent(addr string, now time.Time) []time.Time {
	kept := l.hits[addr][:0]
	for _, t := range l.hits[addr] {
		if now.Sub(t) < limiterWindow {
			kept = append(kept, t)
		}
	}
	return kept
}

func (l *limiter) size() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.hits)
}

// full says whether addr has used up its events in the last minute, without
// recording one.
func (l *limiter) full(addr string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.recent(addr, l.now())) >= l.max
}
