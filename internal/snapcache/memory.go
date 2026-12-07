package snapcache

import (
	"reflect"
	"slices"
	"strings"
	"sync"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Memory is what the snapshots this cache holds take of the heap, as an
// estimate (see snapshot.Snapshot.ApproxBytes for the method and its error
// bound). It counts snapshots only: not a read still running, the metrics
// samples kept for members of a shared snapshot, the VM history reads, or the
// rest of the process.
type Memory struct {
	// Bytes is the estimated size of every snapshot held, a shared one once and the objects that people hold in common
	// (see snapshot.Snapshot.ShareWith) once.
	// It means nothing when Known is false.
	Bytes int64
	// Known is false when at least one snapshot held could not be sized. The
	// total is then not known: it is never reported as zero or as a partial sum.
	Known bool
	// Snapshots is how many snapshots are held.
	Snapshots int
}

// held is one snapshot held by a group, with its estimated size.
type held struct {
	key      string
	shared   bool
	snap     *snapshot.Snapshot
	bytes    int64
	sizeable bool
}

// pooled measures held snapshots together, so that what several of them hold in common is counted once. The walk is
// the cost of the snapshots, so the last answer is kept for as long as the same snapshots are held.
type pooled struct {
	mu    sync.Mutex
	snaps []*snapshot.Snapshot
	bytes int64
	ok    bool
}

func pointerOf(s *snapshot.Snapshot) uintptr { return reflect.ValueOf(s).Pointer() }

// size is the estimated bytes the snapshots of list hold together, and false when one cannot be sized.
func (p *pooled) size(list []held) (int64, bool) {
	snaps := make([]*snapshot.Snapshot, len(list))
	for i, h := range list {
		snaps[i] = h.snap
	}
	slices.SortFunc(snaps, func(a, b *snapshot.Snapshot) int { return int(pointerOf(a)) - int(pointerOf(b)) })
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.snaps != nil && slices.Equal(p.snaps, snaps) {
		return p.bytes, p.ok
	}
	p.bytes, p.ok = snapshot.ApproxBytesAll(snaps...)
	p.snaps = snaps
	return p.bytes, p.ok
}

// size is the snapshot g holds and its estimated size, taken once per snapshot. The snapshot is nil when g holds none.
func (g *group) size() (snap *snapshot.Snapshot, bytes int64, ok bool) {
	g.mu.Lock()
	snap, sized := g.snap, g.sized
	bytes, ok = g.sizeBytes, g.sizeOK
	g.mu.Unlock()
	if snap == nil {
		return nil, 0, false
	}
	if sized != snap {
		bytes, ok = snap.ApproxBytes()
		g.mu.Lock()
		if g.snap == snap {
			g.sized, g.sizeBytes, g.sizeOK = snap, bytes, ok
		}
		g.mu.Unlock()
	}
	return snap, bytes, ok
}

// heldSnapshots reaps the groups no live session uses (so memory that is owed
// back is given back now, not at the next refresh tick) and sizes the snapshot
// of each group that holds one.
func (c *Cache) heldSnapshots() []held {
	c.mu.Lock()
	groups := make([]*group, 0, len(c.groups))
	for _, g := range c.groups {
		groups = append(groups, g)
	}
	c.mu.Unlock()
	var out []held
	for _, g := range groups {
		if c.reap(g) {
			continue
		}
		snap, bytes, ok := g.size()
		if snap == nil {
			continue
		}
		out = append(out, held{key: g.key, shared: g.shared, snap: snap, bytes: bytes, sizeable: ok})
	}
	return out
}

// Memory estimates what the snapshots held now take. A snapshot whose last
// session has ended is released first, so the figure falls as soon as people
// sign out.
func (c *Cache) Memory() Memory {
	m := Memory{Known: true}
	list := c.heldSnapshots()
	m.Snapshots = len(list)
	for _, h := range list {
		m.Known = m.Known && h.sizeable
	}
	if m.Known && len(list) > 0 {
		m.Bytes, m.Known = c.pool.size(list)
	}
	return m
}

// Admission is the answer of Room.
type Admission int

const (
	// Fits: the snapshots held, plus the one this sign-in would add, stay within the limit.
	Fits Admission = iota
	// Over: they would pass it.
	Over
	// NotKnown: what is held cannot be measured, so nothing can be said about the limit.
	NotKnown
)

func (a Admission) String() string { return [...]string{"fits", "over", "not known"}[a] }

// Room says whether a person signing in with cfg would keep this cache's
// snapshots within limit bytes. The snapshot they will cause is not read yet,
// so it is projected as the size of the largest one held now, and as nothing
// when the person is a full-read user who will join a shared snapshot already
// held. prev is the session this sign-in replaces, if any: when it holds a
// snapshot of its own, that snapshot is freed by the replacement and does not
// count. A person who adds nothing is never refused, and a cache that holds nothing always has room, so a cluster whose
// snapshot is larger than the limit can still be used by one person.
func (c *Cache) Room(limit int64, cfg *rest.Config, prev *session.Session, fullRead bool) Admission {
	list := c.heldSnapshots()
	var each, largest, freed int64
	var joins bool
	ck := session.ClusterKeyOf(cfg)
	own := ""
	if prev != nil {
		own, _ = keyFor(prev)
	}
	for _, h := range list {
		if !h.sizeable {
			return NotKnown
		}
		each += h.bytes
		largest = max(largest, h.bytes)
		if h.key == own && !h.shared {
			freed += h.bytes
		}
		if fullRead && h.shared && strings.HasSuffix(h.key, "|"+ck) {
			joins = true
		}
	}
	total := each
	if len(list) > 0 {
		var ok bool
		if total, ok = c.pool.size(list); !ok {
			return NotKnown
		}
	}
	// The snapshot this person will cause is not read yet. What it will share with the ones held is not known, so it
	// is projected as the largest held, less the share of what is held that people already hold in common.
	add := largest
	if each > 0 {
		add = largest * total / each
	}
	if joins {
		add = 0
	}
	if add > 0 && total-freed+add > limit {
		return Over
	}
	return Fits
}
