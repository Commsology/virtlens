package collector

import (
	"errors"
	"fmt"
	"sync"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// errCapped is what a list returns when its kind went over a cap.
var errCapped = errors.New("collector: over a cap")

// A cap that stopped a kind: its object limit, or, when bytes is set, the byte budget of the read.
type stopped struct {
	limit int
	flag  string
	bytes bool
}

// budget counts the objects, and their approximate bytes, that one read holds: per kind, in all, and the bytes in
// all. It remembers which kinds went over a cap. A kind that goes over is dropped whole and its count is given
// back, so what is held never passes a cap by more than the pages in flight.
type budget struct {
	perKind          func(id string) (limit int, flag string)
	total            int
	maxBytes         int64
	heldObjs         map[string]int
	heldBytes        map[string]int64
	usedObjs         int
	usedBytes        int64
	capped           map[string]stopped
	mu               sync.Mutex
	maxBytesMiBLabel int
}

func newBudget(perKind func(string) (int, string), total int, maxBytes int64) *budget {
	return &budget{perKind: perKind, total: total, maxBytes: maxBytes, maxBytesMiBLabel: int(maxBytes >> 20),
		heldObjs: map[string]int{}, heldBytes: map[string]int64{}, capped: map[string]stopped{}}
}

// add counts n more objects of the kind, holding bytes between them. It says false, and drops the kind, when that
// goes over a cap.
func (b *budget) add(id string, n int, bytes int64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, over := b.capped[id]; over {
		return false
	}
	limit, flag := b.perKind(id)
	switch {
	case b.heldObjs[id]+n > limit:
		b.capped[id] = stopped{limit: limit, flag: flag}
	case b.usedObjs+n > b.total:
		b.capped[id] = stopped{limit: b.total, flag: "--max-objects"}
	case b.usedBytes+bytes > b.maxBytes:
		b.capped[id] = stopped{limit: b.maxBytesMiBLabel, flag: "--max-snapshot-size", bytes: true}
	default:
		b.heldObjs[id] += n
		b.heldBytes[id] += bytes
		b.usedObjs += n
		b.usedBytes += bytes
		return true
	}
	b.usedObjs -= b.heldObjs[id]
	b.usedBytes -= b.heldBytes[id]
	delete(b.heldObjs, id)
	delete(b.heldBytes, id)
	return false
}

// give returns what a list counted, when it starts again from the beginning.
func (b *budget) give(id string, n int, bytes int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, over := b.capped[id]; over {
		return
	}
	b.heldObjs[id] -= n
	b.heldBytes[id] -= bytes
	b.usedObjs -= n
	b.usedBytes -= bytes
}

// keep runs fn, which stores objects of the kind, only if the kind has not been dropped, and does so while holding
// the budget's lock, so a kind cannot be dropped between the check and the storing.
func (b *budget) keep(id string, fn func()) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, over := b.capped[id]; over {
		return false
	}
	fn()
	return true
}

func (b *budget) isCapped(id string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, over := b.capped[id]
	return over
}

// refusals are the not-complete records of the kinds that went over, one each.
func (b *budget) refusals() []snapshot.Refusal {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []snapshot.Refusal
	for id, s := range b.capped {
		r := snapshot.Refusal{Resource: id, Verb: "list"}
		var what string
		if s.bytes {
			r.CappedMiB, what = s.limit, fmt.Sprintf("%d MiB", s.limit)
		} else {
			r.Capped, what = s.limit, fmt.Sprintf("%d objects", s.limit)
		}
		r.Why = "not complete: more than " + what + ", so VirtLens stopped reading it"
		r.Role = fmt.Sprintf("It holds more than VirtLens reads (%s), so VirtLens stopped and shows none of it; it is not known. "+
			"The person who runs VirtLens can raise the limit with %s (the chart's maxObjectsPerKind, maxObjects, maxEventObjects and maxSnapshotSizeMiB), mindful of the memory it needs.", what, s.flag)
		out = append(out, r)
	}
	return out
}
