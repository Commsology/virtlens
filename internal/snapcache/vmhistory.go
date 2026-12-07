package snapcache

import (
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// HistoryReader is a MetricsReader that can also read one VM's history (the
// range queries of its page and its availability) with a user's credentials.
type HistoryReader interface {
	History(ctx context.Context, cfg *rest.Config, snap *snapshot.Snapshot, namespace, name string, r metrics.Range, created time.Time) *metrics.VMHistory
}

const (
	// historyTTL is how long a read is kept for one user, VM and range.
	historyTTL = 5 * time.Minute
	// historyErrorTTL is how long a read that failed is kept, so a Prometheus
	// that is down is not asked again on every poll of a page.
	historyErrorTTL = 30 * time.Second
	// defaultHistoryMaxEntries bounds what is held; the least recently used goes first.
	defaultHistoryMaxEntries = 1000
)

type histEntry struct {
	key     string
	h       *metrics.VMHistory
	at      time.Time
	running bool
	el      *list.Element
}

// expired says a finished read is past its time: 5 minutes for a read that
// worked, 30 seconds for one that failed.
func (e *histEntry) expired(now time.Time) bool {
	if e.running || e.h == nil {
		return false
	}
	ttl := historyTTL
	if e.h.State == metrics.Unreachable {
		ttl = historyErrorTTL
	}
	return now.Sub(e.at) >= ttl
}

// sweepStep is how many of the least recently used reads one insert looks at
// for an expired one.
const sweepStep = 8

// historyKey names a read. The user's token is part of it, hashed: what one user
// may read from Prometheus is not what another may, so a read is never shared.
func historyKey(token, cluster, ns, name string, r metrics.Range) string {
	sum := sha256.Sum256([]byte(token + "\x00" + cluster + "\x00" + ns + "\x00" + name + "\x00" + string(r)))
	return hex.EncodeToString(sum[:])
}

// VMHistory is the history of one VM for one user. It never waits for
// Prometheus: with no read held it starts one in the background, inside the
// metrics deadline and limit, and answers loading. supported is false when the
// cache has no reader that can read history (demo and recorded data).
func (c *Cache) VMHistory(s *session.Session, snap *snapshot.Snapshot, ns, name string, r metrics.Range, created time.Time) (h *metrics.VMHistory, loading, supported bool) {
	reader, ok := c.o.Metrics.(HistoryReader)
	if !ok {
		return nil, false, false
	}
	cfg, ok := s.Credentials()
	if !ok {
		return &metrics.VMHistory{Range: r, State: metrics.Unreachable, Reason: "Your session has ended."}, false, true
	}
	key := historyKey(cfg.BearerToken, s.ClusterKey(), ns, name, r)
	session.Wipe(cfg)
	now := c.o.Now()

	c.histMu.Lock()
	defer c.histMu.Unlock()
	if e := c.hist[key]; e != nil {
		c.histLRU.MoveToFront(e.el)
		switch {
		case e.running:
			return e.h, true, true // the old read, while the new one runs; nil on a first read
		case !e.expired(now):
			return e.h, false, true
		}
		// Past its time: serve the old read while a new one runs, unless the old one failed.
		stale := e.h
		if stale.State != metrics.Connected {
			stale = nil
		}
		e.h, e.running = stale, true
		c.startHistory(e, reader, s, snap, ns, name, r, created)
		return stale, true, true
	}
	c.sweepHistory(now)
	e := &histEntry{key: key, running: true}
	e.el = c.histLRU.PushFront(e)
	c.hist[key] = e
	c.capHistory()
	c.startHistory(e, reader, s, snap, ns, name, r, created)
	return nil, true, true
}

// startHistory reads in the background and stores the answer on the entry, if
// the entry is still held when the read ends. The caller holds histMu.
func (c *Cache) startHistory(e *histEntry, reader HistoryReader, s *session.Session, snap *snapshot.Snapshot, ns, name string, r metrics.Range, created time.Time) {
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		res := c.readHistory(reader, s, snap, ns, name, r, created)
		c.histMu.Lock()
		defer c.histMu.Unlock()
		e.h, e.at, e.running = res, c.o.Now(), false
		if c.hist[e.key] == e {
			c.histLRU.MoveToFront(e.el)
		}
	}()
}

// sweepHistory drops expired reads among the least recently used few: a little
// work on each insert, never a walk of the whole map under the lock.
func (c *Cache) sweepHistory(now time.Time) {
	el := c.histLRU.Back()
	for i := 0; i < sweepStep && el != nil; i++ {
		prev := el.Prev()
		if e := el.Value.(*histEntry); e.expired(now) {
			c.dropHistory(e)
		}
		el = prev
	}
}

// capHistory evicts the least recently used finished reads until the cap holds.
// A read still running is never evicted: its answer has somewhere to go.
func (c *Cache) capHistory() {
	for el := c.histLRU.Back(); el != nil && len(c.hist) > c.o.HistoryMaxEntries; {
		prev := el.Prev()
		if e := el.Value.(*histEntry); !e.running {
			c.dropHistory(e)
		}
		el = prev
	}
}

func (c *Cache) dropHistory(e *histEntry) {
	c.histLRU.Remove(e.el)
	delete(c.hist, e.key)
}

// readHistory reads inside the metrics limits: the metrics semaphore and the
// deadline. A read that runs out is unreachable; one whose session ends stops.
func (c *Cache) readHistory(reader HistoryReader, s *session.Session, snap *snapshot.Snapshot, ns, name string, r metrics.Range, created time.Time) *metrics.VMHistory {
	unreachable := func(why string) *metrics.VMHistory {
		return &metrics.VMHistory{Range: r, State: metrics.Unreachable, Reason: why, Availability: metrics.Availability{Reason: why}}
	}
	select {
	case c.msem <- struct{}{}:
		defer func() { <-c.msem }()
	case <-c.ctx.Done():
		return unreachable("VirtLens is stopping.")
	}
	cfg, ok := s.Credentials()
	if !ok {
		return unreachable("Your session has ended.")
	}
	defer session.Wipe(cfg)
	ctx, cancel := context.WithTimeout(c.ctx, c.o.MetricsTimeout)
	defer cancel()
	go func() {
		select {
		case <-s.Done():
			cancel()
		case <-ctx.Done():
		}
	}()
	h := reader.History(ctx, cfg, snap, ns, name, r, created)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return unreachable("Prometheus did not answer within " + c.o.MetricsTimeout.String() + ".")
	}
	return h
}
