package snapshot

import (
	"hash/maphash"
	"math"
	"reflect"
	"slices"
	"sync"
)

// MaxDonors is the most snapshots ShareWith reads to find data it can share. The cost of a call grows with it, and
// a snapshot that has taken what it could from its donors has itself become one for the next.
const MaxDonors = 8

// ShareWith returns the snapshot with its objects rebuilt so that any map, list or text that is equal to one held by
// a donor is the donor's own copy (donors are snapshots that ShareWith returned, so that the parts they share inside
// themselves are the same parts; a donor that is not shares less), and the same inside the snapshot itself. Several users who read the same objects
// then hold them once, and the many VMs of one template hold the template's spec once.
//
// What is shared is only ever equal to what s itself read: a map is replaced by a donor's map only when every key and
// every value is equal, so a user's snapshot never gains an object, a field or a value that their own read did not
// return, and never loses one. Rights stay per user: nothing is looked up by name or by who read it. s and the donors
// are not changed; the result is a new Snapshot over new containers. Shared data must never be modified, which is
// already the rule for a Snapshot.
func (s *Snapshot) ShareWith(donors ...*Snapshot) *Snapshot {
	if s == nil || len(s.Objects) == 0 {
		return s
	}
	p := newSharePool()
	p.track = true
	for i, d := range donors {
		if i == MaxDonors {
			break
		}
		if d == nil {
			continue
		}
		for _, list := range d.Objects {
			for _, o := range list {
				p.adopt(map[string]any(o))
			}
		}
	}
	objects := make(map[string][]Object, len(s.Objects))
	for id, list := range s.Objects {
		shared := make([]Object, len(list))
		for i, o := range list {
			if o == nil {
				continue
			}
			n, _ := p.canon(map[string]any(o))
			shared[i], _ = n.(map[string]any)
		}
		objects[id] = shared
	}
	return &Snapshot{TakenAt: s.TakenAt, ClusterName: s.ClusterName, Scope: s.Scope, Missing: s.Missing, Unread: s.Unread, APICalls: s.APICalls,
		Seq: s.Seq, Objects: objects, Metrics: s.Metrics, Usage: s.Usage, Guest: s.Guest, ObjectGraphs: s.ObjectGraphs}
}

// Sharer shares data between the objects of one read as the pages arrive, so that the read never holds every copy of
// what its objects have in common (the spec that a fleet of VMs takes from one template). It is safe for use by
// several goroutines. The zero value is not usable; a nil *Sharer shares nothing.
type Sharer struct {
	mu sync.Mutex
	p  *sharePool
}

// NewSharer makes a Sharer for one read.
func NewSharer() *Sharer { return &Sharer{p: newSharePool()} }

// Share replaces each object of objs, in place, by one of equal content that shares its parts with the objects given
// before. objs must belong to the caller alone; the objects in it are not changed.
func (h *Sharer) Share(objs []Object) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for i, o := range objs {
		if o == nil {
			continue
		}
		// An object is not held in the pool itself: no two objects of one read are equal (each has its own uid), so
		// that would only cost memory. Its parts are.
		out := make(map[string]any, len(o))
		for k, e := range o {
			ck, _ := h.p.str(k)
			out[ck], _ = h.p.canon(e)
		}
		objs[i] = out
	}
}

func newSharePool() *sharePool {
	return &sharePool{seed: maphash.MakeSeed(), strs: map[string]string{}, nodes: map[uint64]any{}}
}

// sharePool finds a node (a map or a list) or a string already held, by its content.
type sharePool struct {
	seed  maphash.Seed
	strs  map[string]string
	nodes map[uint64]any   // by content hash: the first node held with it, a map[string]any or a []any
	more  map[uint64][]any // the others held with the same hash: nodes that look alike and are not, which is rare
	// track makes the pool remember where each node it holds is, so that a node that is already one of its own is
	// found by its address. It is for adopted donors; a read that only receives fresh pages does not need it.
	track bool
	known map[nodeKey]uint64
	// entries and parts are the stacks on which the parts of the maps and lists being canonicalised are gathered.
	entries []entry
	parts   []any
}

// nodeKey is the identity of a map or list: where it is held and, for a list, how long it is.
type nodeKey struct {
	ptr  uintptr
	n    int
	list bool
}

func keyOf(v any) (nodeKey, bool) {
	switch x := v.(type) {
	case map[string]any:
		if len(x) == 0 {
			return nodeKey{}, false
		}
		return nodeKey{ptr: reflect.ValueOf(x).Pointer()}, true
	case []any:
		if len(x) == 0 {
			return nodeKey{}, false
		}
		return nodeKey{ptr: reflect.ValueOf(x).Pointer(), n: len(x), list: true}, true
	}
	return nodeKey{}, false
}

func (p *sharePool) str(s string) (string, uint64) {
	if c, ok := p.strs[s]; ok {
		return c, maphash.String(p.seed, c)
	}
	p.strs[s] = s
	return s, maphash.String(p.seed, s)
}

func mix(a, b uint64) uint64 {
	h := (a ^ (b + 0x9E3779B97F4A7C15 + (a << 6) + (a >> 2))) * 0xFF51AFD7ED558CCD
	return h ^ (h >> 33)
}

// leaf hashes a value that is neither a map, a list nor a string. ok is false for a value that cannot be compared,
// which is then never shared.
func leaf(v any) (uint64, bool) {
	switch x := v.(type) {
	case nil:
		return 1, true
	case bool:
		if x {
			return 3, true
		}
		return 2, true
	case int64:
		return mix(4, uint64(x)), true
	case float64:
		return mix(5, math.Float64bits(x)), true
	case int:
		return mix(6, uint64(x)), true
	}
	return 0, false
}

// entry is one key and value of a map being rebuilt.
type entry struct {
	k string
	v any
}

// canon returns the pool's equal of v, adding v's own parts to the pool when it has none. The hash is of content,
// and is 0 for a value that cannot be shared, which makes every node above it unshareable too. A node that the pool
// already holds is found without being copied: the parts of v are gathered on a stack, and a new map or list is made
// only when none equal to them is held.
func (p *sharePool) canon(v any) (any, uint64) {
	switch x := v.(type) {
	case string:
		c, h := p.str(x)
		return c, h
	case map[string]any:
		if len(x) == 0 {
			return v, 1
		}
		key, _ := keyOf(x)
		if h, ok := p.known[key]; ok {
			return v, h
		}
		base := len(p.entries)
		var sum uint64 = 7
		whole := true
		for k, e := range x {
			ck, kh := p.str(k)
			ce, eh := p.canon(e)
			p.entries = append(p.entries, entry{ck, ce})
			whole = whole && eh != 0
			sum += mix(kh, eh)
		}
		mine := p.entries[base:]
		defer func() { clear(mine); p.entries = p.entries[:base] }()
		if whole {
			if c, ok := p.find(sum, func(c any) bool { return sameEntries(c, mine) }); ok {
				return c, sum
			}
		}
		out := make(map[string]any, len(mine))
		for _, e := range mine {
			out[e.k] = e.v
		}
		if !whole {
			return out, 0
		}
		p.add(out, sum)
		return out, sum
	case []any:
		if len(x) == 0 {
			return v, 1
		}
		key, _ := keyOf(x)
		if h, ok := p.known[key]; ok {
			return v, h
		}
		base := len(p.parts)
		var sum uint64 = 11
		whole := true
		for _, e := range x {
			ce, eh := p.canon(e)
			p.parts = append(p.parts, ce)
			whole = whole && eh != 0
			sum = mix(sum, eh)
		}
		mine := p.parts[base:]
		defer func() { clear(mine); p.parts = p.parts[:base] }()
		if whole {
			if c, ok := p.find(sum, func(c any) bool { return sameList(c, mine) }); ok {
				return c, sum
			}
		}
		out := slices.Clone(mine)
		if !whole {
			return out, 0
		}
		p.add(out, sum)
		return out, sum
	}
	h, ok := leaf(v)
	if !ok {
		return v, 0
	}
	return v, h
}

// find returns the node held with hash h for which same is true.
func (p *sharePool) find(h uint64, same func(any) bool) (any, bool) {
	c, ok := p.nodes[h]
	if !ok {
		return nil, false
	}
	if same(c) {
		return c, true
	}
	for _, c := range p.more[h] {
		if same(c) {
			return c, true
		}
	}
	return nil, false
}

// add holds n, which has no equal in the pool.
func (p *sharePool) add(n any, h uint64) {
	if _, ok := p.nodes[h]; ok {
		p.hold(n, h)
		return
	}
	p.nodes[h] = n
	p.remember(n, h)
}

func (p *sharePool) hold(n any, h uint64) {
	if p.more == nil {
		p.more = map[uint64][]any{}
	}
	p.more[h] = append(p.more[h], n)
	p.remember(n, h)
}

func (p *sharePool) remember(n any, h uint64) {
	if !p.track {
		return
	}
	if p.known == nil {
		p.known = map[nodeKey]uint64{}
	}
	k, _ := keyOf(n)
	p.known[k] = h
}

// adopt records the parts of a node a donor holds, as they are, so that equal nodes read later can be replaced by them.
func (p *sharePool) adopt(v any) uint64 {
	switch x := v.(type) {
	case string:
		_, h := p.str(x)
		return h
	case map[string]any:
		if len(x) == 0 {
			return 1
		}
		key, _ := keyOf(x)
		if h, ok := p.known[key]; ok {
			return h
		}
		var sum uint64 = 7
		whole := true
		for k, e := range x {
			_, kh := p.str(k)
			eh := p.adopt(e)
			whole = whole && eh != 0
			sum += mix(kh, eh)
		}
		if !whole {
			return 0
		}
		p.register(x, key, sum)
		return sum
	case []any:
		if len(x) == 0 {
			return 1
		}
		key, _ := keyOf(x)
		if h, ok := p.known[key]; ok {
			return h
		}
		var sum uint64 = 11
		whole := true
		for _, e := range x {
			eh := p.adopt(e)
			whole = whole && eh != 0
			sum = mix(sum, eh)
		}
		if !whole {
			return 0
		}
		p.register(x, key, sum)
		return sum
	}
	h, _ := leaf(v)
	return h
}

func (p *sharePool) register(n any, key nodeKey, h uint64) {
	if p.known == nil {
		p.known = map[nodeKey]uint64{}
	}
	p.known[key] = h
	if _, ok := p.nodes[h]; !ok {
		p.nodes[h] = n
		return
	}
	p.hold(n, h)
}

// A part of a node is equal to another when it is the same map or list, which the pool made sure of, or text or a number
// of equal value (see samePart).

// sameEntries says whether the node c, a map, holds exactly the keys and parts in es.
func sameEntries(c any, es []entry) bool {
	m, ok := c.(map[string]any)
	if !ok || len(m) != len(es) {
		return false
	}
	for _, e := range es {
		f, ok := m[e.k]
		if !ok || !samePart(f, e.v) {
			return false
		}
	}
	return true
}

// sameList says whether the node c, a list, holds exactly the parts in ps, in order.
func sameList(c any, ps []any) bool {
	l, ok := c.([]any)
	if !ok || len(l) != len(ps) {
		return false
	}
	for i := range ps {
		if !samePart(l[i], ps[i]) {
			return false
		}
	}
	return true
}

func samePart(a, b any) bool {
	ka, isA := keyOf(a)
	kb, isB := keyOf(b)
	if isA || isB {
		return isA && isB && ka == kb
	}
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		return ok && len(x) == 0 && len(y) == 0
	case []any:
		y, ok := b.([]any)
		return ok && len(x) == 0 && len(y) == 0
	case string:
		y, ok := b.(string)
		return ok && x == y
	}
	if _, ok := leaf(a); !ok {
		return false
	}
	return a == b
}
