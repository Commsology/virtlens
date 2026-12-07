package snapcache

import (
	"errors"
	"sync"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// ErrBusy is returned when a read would make the snapshots held in this pod pass the pod-wide limit. It is a
// refusal to start something new, never an empty or zero result: the person is told to try again, and the snapshots
// already held, and the people they serve, are not affected.
var ErrBusy = errors.New("the memory VirtLens may hold for snapshots is in use")

// Budget is the most memory the snapshots of every cache in the pod may hold together, as estimated
// (snapshot.Snapshot.ApproxBytes). It is the limit of one cache times the number of caches that share it, so one
// cluster gets the limit and each cluster of a several-cluster server adds one more. Only the first snapshot of a
// group (one limited user, or one set of full-read users) is held to it, and a refresh that makes the snapshots held
// larger is held to it by the growth. A refresh that does not grow them is never refused. While a read runs the
// snapshot already held stays in memory beside the one being built, so a read in flight is counted at the size of the
// snapshot its group holds. A pod that holds nothing, or one snapshot, always has room, so one person can use an
// estate whose snapshot is larger than the limit. The zero value and a nil *Budget set no limit.
type Budget struct {
	perCache int64

	// rmu guards inflight: the extra memory each read now running may take, at the size of the snapshot its group holds.
	rmu      sync.Mutex
	inflight map[*group]int64

	// mu is held while a first snapshot is checked and published, so two caches cannot both take the last room.
	mu     sync.Mutex
	caches []*Cache
	// all is the measure of the snapshots held, kept while they stay the same.
	all pooled
}

// NewBudget makes a budget of perCache bytes for each cache that is given it in Options.
func NewBudget(perCache int64) *Budget { return &Budget{perCache: perCache} }

func (b *Budget) join(c *Cache) {
	b.mu.Lock()
	b.caches = append(b.caches, c)
	b.mu.Unlock()
}

// held is what every cache holds now. known is false when a snapshot cannot be sized. It does not take b.mu.
func (b *Budget) held(caches []*Cache) (bytes int64, n int, known bool) {
	list := b.list(caches)
	known = true
	for _, h := range list {
		known = known && h.sizeable
	}
	if !known || len(list) == 0 {
		return 0, len(list), known
	}
	bytes, known = b.all.size(list)
	return bytes, len(list), known
}

// list is every snapshot the caches hold.
func (b *Budget) list(caches []*Cache) []held {
	var list []held
	for _, c := range caches {
		list = append(list, c.heldSnapshots()...)
	}
	return list
}

// reserve counts a read of g as taking extra bytes until the returned function is called.
func (b *Budget) reserve(g *group, extra int64) func() {
	if b == nil || extra <= 0 {
		return func() {}
	}
	b.rmu.Lock()
	if b.inflight == nil {
		b.inflight = map[*group]int64{}
	}
	b.inflight[g] = extra
	b.rmu.Unlock()
	return func() {
		b.rmu.Lock()
		delete(b.inflight, g)
		b.rmu.Unlock()
	}
}

// reservedExcept is what the reads running now, other than the one of g, may take.
func (b *Budget) reservedExcept(g *group) int64 {
	b.rmu.Lock()
	defer b.rmu.Unlock()
	var sum int64
	for other, n := range b.inflight {
		if other != g {
			sum += n
		}
	}
	return sum
}

func (b *Budget) members() ([]*Cache, int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]*Cache(nil), b.caches...), b.perCache * int64(len(b.caches))
}

// full says whether the snapshots held are already at the limit, so a read that would start a new snapshot is not
// worth making. What cannot be measured is never full: refusing everyone for a measurement VirtLens cannot make would
// be a lock-out no one chose.
func (b *Budget) full() bool {
	if b == nil {
		return false
	}
	caches, limit := b.members()
	bytes, n, known := b.held(caches)
	return known && n > 0 && bytes+b.reservedExcept(nil) >= limit
}

// fits says whether snap, a first snapshot of g not yet held, keeps the snapshots within the limit, counting the reads
// of other groups now running. The caller holds b.mu.
func (b *Budget) fits(g *group, snap *snapshot.Snapshot) bool {
	list := b.list(b.caches)
	for _, h := range list {
		if !h.sizeable {
			return true
		}
	}
	if len(list) == 0 {
		return true
	}
	// What the snapshot adds is what it holds that no snapshot held holds already (see Snapshot.ShareWith).
	snaps := []*snapshot.Snapshot{snap}
	for _, h := range list {
		snaps = append(snaps, h.snap)
	}
	with, ok := snapshot.ApproxBytesAll(snaps...)
	return !ok || with+b.reservedExcept(g) <= b.perCache*int64(len(b.caches))
}

// fitsGrowth says whether snap, the refresh of the snapshot g holds, keeps the snapshots within the limit: the others
// held, with snap in place of the one it replaces, and the reads of other groups now running. A refresh that holds no
// more than what it replaces always fits, and so does the only snapshot the pod holds. The caller holds b.mu.
func (b *Budget) fitsGrowth(g *group, snap *snapshot.Snapshot) bool {
	list := b.list(b.caches)
	old, _, _ := g.size()
	if len(list) <= 1 || old == nil {
		return true
	}
	now := []*snapshot.Snapshot{}
	after := []*snapshot.Snapshot{snap}
	for _, h := range list {
		if !h.sizeable {
			return true
		}
		now = append(now, h.snap)
		if h.snap != old {
			after = append(after, h.snap)
		}
	}
	held, ok := snapshot.ApproxBytesAll(now...)
	grown, ok2 := snapshot.ApproxBytesAll(after...)
	return !ok || !ok2 || grown <= held || grown+b.reservedExcept(g) <= b.perCache*int64(len(b.caches))
}
