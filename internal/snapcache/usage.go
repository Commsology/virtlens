package snapcache

import (
	"context"
	"errors"
	"time"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// usageEntry is what the cache knows of one session's usage: the sample it
// holds, when it was read, and whether a read is running. A usage sample is
// never shared between sessions: the right to read it, and the namespaces it
// covers, are the user's own.
type usageEntry struct {
	sample  *metrics.Sample
	readAt  time.Time
	reading bool
}

// retryAfterFailure is how soon a read that failed is made again, so a
// Prometheus that is down is not asked at every request and a recovered one is
// found within a minute.
const retryAfterFailure = time.Minute

// SnapshotWithUsage is Snapshot with the session's usage sample attached. It
// never waits for Prometheus: a sample that is not there yet is "loading", an old
// one stays on show while a new one is read in the background, and the read
// starts only when a request like this one asks for the usage.
func (c *Cache) SnapshotWithUsage(ctx context.Context, s *session.Session) (*snapshot.Snapshot, error) {
	snap, err := c.Snapshot(ctx, s)
	if err != nil {
		return nil, err
	}
	return snap.WithUsage(c.usageOf(s, snap)), nil
}

func (c *Cache) usageOf(s *session.Session, snap *snapshot.Snapshot) *metrics.Sample {
	if _, ok := c.o.Metrics.(UsageReader); !ok {
		return metrics.NewUnreachable("This VirtLens cannot read usage over several days.")
	}
	now := c.o.Now()
	c.usageMu.Lock()
	for other := range c.usage {
		if ended(other) {
			delete(c.usage, other)
		}
	}
	e := c.usage[s]
	if e == nil {
		e = &usageEntry{}
		c.usage[s] = e
	}
	ttl := c.o.UsageTTL
	if e.sample != nil && e.sample.State != metrics.Connected {
		ttl = min(ttl, retryAfterFailure)
	}
	start := !e.reading && (e.sample == nil || now.Sub(e.readAt) >= ttl)
	if start {
		e.reading = true
	}
	shown := e.sample
	c.usageMu.Unlock()
	if start {
		c.wg.Add(1)
		go func() {
			defer c.wg.Done()
			c.readUsage(s, e, snap)
		}()
	}
	if shown == nil {
		return &metrics.Sample{State: metrics.NoData, Loading: true, Reason: "usage loading"}
	}
	return shown
}

// readUsage reads one session's usage inside the metrics limits: the metrics
// semaphore and a deadline of its own. A read that runs out is unreachable.
func (c *Cache) readUsage(s *session.Session, e *usageEntry, snap *snapshot.Snapshot) {
	sample := c.usageSample(s, snap)
	c.usageMu.Lock()
	e.sample, e.readAt, e.reading = sample, c.o.Now(), false
	c.usageMu.Unlock()
	c.usageReads.Add(1)
}

func (c *Cache) usageSample(s *session.Session, snap *snapshot.Snapshot) *metrics.Sample {
	select {
	case c.msem <- struct{}{}:
		defer func() { <-c.msem }()
	case <-c.ctx.Done():
		return metrics.NewUnreachable("VirtLens is stopping.")
	}
	cfg, ok := s.Credentials()
	if !ok {
		return metrics.NewUnreachable("Your session has ended.")
	}
	defer session.Wipe(cfg)
	ctx, cancel := context.WithTimeout(c.ctx, c.o.UsageReadTimeout)
	defer cancel()
	go func() {
		select {
		case <-s.Done():
			cancel()
		case <-ctx.Done():
		}
	}()
	sample := c.o.Metrics.(UsageReader).Usage(ctx, cfg, snap)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return metrics.NewUnreachable("Prometheus did not answer the usage queries within " + c.o.UsageReadTimeout.String() + ".")
	}
	return sample
}
