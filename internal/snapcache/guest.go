package snapcache

import (
	"context"
	"errors"
	"sync"
	"time"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/guest"
	"github.com/neil1taylor/virtlens/internal/objectgraph"
	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// GuestReader reads the guest agent of one VM with a user's credentials.
// guest.Reader is one.
type GuestReader interface {
	Read(ctx context.Context, cfg *rest.Config, namespace, name string, parts guest.Part) (*guest.VM, error)
}

// guestEntry is what the cache knows of one session's guest reads: the set it
// holds, when it was read, and whether a read is running. A set is never shared
// between sessions: the right to read a guest agent is the user's own, and what
// the agent says is not for another user's eyes.
type guestEntry struct {
	set     *guest.Set
	readAt  time.Time
	reading bool
}

// SnapshotWithGuest is Snapshot with the session's file system reads attached.
// It never waits for the guest agents: a set that is not there yet is "loading",
// an old one stays on show while a new one is read in the background, and the
// read starts only when a request like this one asks for the guest data. With no
// guest reader nothing is attached.
func (c *Cache) SnapshotWithGuest(ctx context.Context, s *session.Session) (*snapshot.Snapshot, error) {
	snap, err := c.Snapshot(ctx, s)
	if err != nil {
		return nil, err
	}
	if c.o.Guest == nil {
		return snap, nil
	}
	return snap.WithGuest(c.guestOf(s, snap)), nil
}

func (c *Cache) guestOf(s *session.Session, snap *snapshot.Snapshot) *guest.Set {
	now := c.o.Now()
	c.guestMu.Lock()
	for other := range c.guestSets {
		if ended(other) {
			delete(c.guestSets, other)
		}
	}
	e := c.guestSets[s]
	if e == nil {
		e = &guestEntry{}
		c.guestSets[s] = e
	}
	ttl := c.o.GuestTTL
	if e.set != nil && anyFailed(e.set) {
		ttl = min(ttl, retryAfterFailure)
	}
	start := !e.reading && (e.set == nil || now.Sub(e.readAt) >= ttl)
	if start {
		e.reading = true
	}
	shown := e.set
	c.guestMu.Unlock()
	if start {
		c.wg.Add(1)
		go func() {
			defer c.wg.Done()
			set := c.readGuests(s, snap)
			c.guestMu.Lock()
			e.set, e.readAt, e.reading = set, c.o.Now(), false
			c.guestMu.Unlock()
		}()
	}
	if shown == nil {
		return &guest.Set{Loading: true}
	}
	return shown
}

func anyFailed(set *guest.Set) bool {
	for _, vm := range set.VMs {
		if vm.FileSystems != nil && vm.FileSystems.State == guest.Failed {
			return true
		}
	}
	return false
}

// agentConnected lists the running instances whose guest agent says it is connected.
func agentConnected(snap *snapshot.Snapshot) [][2]string {
	var out [][2]string
	for _, vmi := range snap.VMIs() {
		for _, cond := range vmi.List("status", "conditions") {
			if cond.Str("type") == "AgentConnected" && cond.Str("status") == "True" {
				out = append(out, [2]string{vmi.Str("metadata", "namespace"), vmi.Str("metadata", "name")})
				break
			}
		}
	}
	return out
}

// readGuests reads the file systems of every VM with a connected agent, a few at
// a time, inside one deadline. A VM the deadline cut off is shown as not read,
// with that reason; it is never shown as having no file systems.
func (c *Cache) readGuests(s *session.Session, snap *snapshot.Snapshot) *guest.Set {
	set := &guest.Set{VMs: map[string]*guest.VM{}}
	cfg, ok := s.Credentials()
	if !ok {
		set.Reason = "Your session has ended."
		return set
	}
	defer session.Wipe(cfg)
	ctx, cancel := context.WithTimeout(c.ctx, c.o.GuestReadTimeout)
	defer cancel()
	go func() {
		select {
		case <-s.Done():
			cancel()
		case <-ctx.Done():
		}
	}()

	refs := agentConnected(snap)
	var mu sync.Mutex
	var wg sync.WaitGroup
	next := make(chan [2]string)
	failed := func(why string) *guest.VM {
		return &guest.VM{FileSystems: &guest.Read[[]guest.FileSystem]{State: guest.Failed, Reason: why}}
	}
	for range min(c.o.GuestConcurrency, max(len(refs), 1)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ref := range next {
				vm := c.readOne(ctx, cfg, ref[0], ref[1], guest.FileSystems)
				if vm.FileSystems == nil {
					vm = failed("the guest agent could not be read")
				}
				mu.Lock()
				set.VMs[ref[0]+"/"+ref[1]] = vm
				mu.Unlock()
			}
		}()
	}
	for _, ref := range refs {
		next <- ref
	}
	close(next)
	wg.Wait()
	return set
}

// readOne is one read inside the shared limit on guest reads. A read cut off by
// its context says it ran out of time.
func (c *Cache) readOne(ctx context.Context, cfg *rest.Config, ns, name string, parts guest.Part) *guest.VM {
	fail := func(why string) *guest.VM {
		return &guest.VM{FileSystems: &guest.Read[[]guest.FileSystem]{State: guest.Failed, Reason: why}}
	}
	select {
	case c.gsem <- struct{}{}:
		defer func() { <-c.gsem }()
	case <-ctx.Done():
		return fail("the read ran out of time or the session ended")
	}
	vm, err := c.o.Guest.Read(ctx, cfg, ns, name, parts)
	switch {
	case ctx.Err() != nil:
		return fail("the read ran out of time (" + c.o.GuestReadTimeout.String() + ") or the session ended")
	case err != nil || vm == nil:
		msg := "unknown"
		if err != nil {
			msg = err.Error()
		}
		return fail(msg)
	}
	return vm
}

// VMGuest reads all three guest subresources of one VM with the session's own
// credentials and waits for them. supported is false when the cache has no guest
// reader. An error means the read could not be made at all; a subresource that
// was refused or failed is a state on its part.
func (c *Cache) VMGuest(ctx context.Context, s *session.Session, namespace, name string) (vm *guest.VM, supported bool, err error) {
	if c.o.Guest == nil {
		return nil, false, nil
	}
	cfg, ok := s.Credentials()
	if !ok {
		return nil, true, ErrSessionEnded
	}
	defer session.Wipe(cfg)
	ctx, cancel := context.WithTimeout(ctx, c.o.MetricsTimeout)
	defer cancel()
	select {
	case c.psem <- struct{}{}:
		defer func() { <-c.psem }()
	case <-ctx.Done():
		return nil, true, errors.New("too many guest reads are running; try again in a moment")
	}
	vm, err = c.o.Guest.Read(ctx, cfg, namespace, name, guest.FileSystems|guest.Users|guest.OSInfo)
	return vm, true, err
}

// ObjectGraphReader reads the object graph of one VM with a user's credentials.
// objectgraph.Reader is one.
type ObjectGraphReader interface {
	Read(ctx context.Context, cfg *rest.Config, namespace, name string) (*objectgraph.Result, error)
}

// VMObjectGraph reads the object graph of one VM with the session's own
// credentials and waits for it. supported is false when the cache has no reader.
// An error means the read could not be made at all (the session ended, the read
// ran out of time); a cluster that answered anything else is a state on the result.
func (c *Cache) VMObjectGraph(ctx context.Context, s *session.Session, namespace, name string) (r *objectgraph.Result, supported bool, err error) {
	if c.o.ObjectGraph == nil {
		return nil, false, nil
	}
	cfg, ok := s.Credentials()
	if !ok {
		return nil, true, ErrSessionEnded
	}
	defer session.Wipe(cfg)
	ctx, cancel := context.WithTimeout(ctx, c.o.MetricsTimeout)
	defer cancel()
	select {
	case c.psem <- struct{}{}:
		defer func() { <-c.psem }()
	case <-ctx.Done():
		return nil, true, errors.New("too many reads of this kind are running; try again in a moment")
	}
	r, err = c.o.ObjectGraph.Read(ctx, cfg, namespace, name)
	return r, true, err
}
