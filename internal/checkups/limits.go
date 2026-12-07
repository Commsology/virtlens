package checkups

import (
	"errors"
	"sort"
	"sync"
	"time"
)

// Why a run cannot start now.
var (
	ErrNamespaceBusy = errors.New("a checkup is already running in that namespace")
	ErrServerBusy    = errors.New("VirtLens is running as many checkups as it is set to run at once")
)

type reservation struct {
	runID      string
	made, till time.Time
}

// Limits holds what stops two runs in one namespace and caps the runs across the server. A reservation ends when its
// run is deleted, is found finished, or when its deadline passes, whichever is first.
type Limits struct {
	now func() time.Time
	max int
	mu  sync.Mutex
	by  map[string]reservation
}

// NewLimits returns limits that allow at most max runs at once.
func NewLimits(max int, now func() time.Time) *Limits {
	return &Limits{now: now, max: max, by: map[string]reservation{}}
}

func (l *Limits) sweepLocked() {
	now := l.now()
	for ns, r := range l.by {
		if now.After(r.till) {
			delete(l.by, ns)
		}
	}
}

// Reserve takes the namespace for a run until the time.
func (l *Limits) Reserve(namespace, runID string, until time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sweepLocked()
	if _, held := l.by[namespace]; held {
		return ErrNamespaceBusy
	}
	if len(l.by) >= l.max {
		return ErrServerBusy
	}
	l.by[namespace] = reservation{runID: runID, made: l.now(), till: until}
	return nil
}

// Release gives the namespace back, if this run holds it.
func (l *Limits) Release(namespace, runID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if r, held := l.by[namespace]; held && r.runID == runID {
		delete(l.by, namespace)
	}
}

// ReleaseStale gives the namespace back when its reservation is older than age: the cluster has just said nothing runs
// there, and the run that made the reservation has had time to make its Job.
func (l *Limits) ReleaseStale(namespace string, age time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if r, held := l.by[namespace]; held && l.now().Sub(r.made) >= age {
		delete(l.by, namespace)
	}
}

// Held is one reservation: the namespace, the run that holds it and when it was made.
type Held struct {
	Namespace, RunID string
	Since            time.Time
}

// Held lists the current reservations, in namespace order.
func (l *Limits) Held() []Held {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sweepLocked()
	var out []Held
	for ns, r := range l.by {
		out = append(out, Held{ns, r.runID, r.made})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Namespace < out[j].Namespace })
	return out
}

// Max is the most runs the server may have at once.
func (l *Limits) Max() int { return l.max }
