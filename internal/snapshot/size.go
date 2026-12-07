package snapshot

import (
	"reflect"
	"time"
	"unsafe"
)

// ApproxBytesErrorPercent is how far ApproxBytes may be from what the Go heap
// holds for a snapshot, in either direction. It is a measured bound, not a
// promise about every snapshot: size_test.go holds the estimate of the lab
// capture, the demo estate and a plain 2 000-object snapshot to it against the
// heap's own accounting. A snapshot of another shape, a different Go release
// or a different map layout can be further off.
const ApproxBytesErrorPercent = 25

// Constants of the estimate. They describe a 64-bit Go heap: a string or slice
// header, a map's header, and the share of a map's slots that are empty.
const (
	mapHeader = 48
	// A Go map keeps its entries in groups of eight slots with eight control
	// bytes; it is at most 7/8 full and has at least one group.
	mapGroupSlots = 8
)

// sizeClasses are Go's allocation sizes: the heap rounds every request up to one.
var sizeClasses = []int64{8, 16, 24, 32, 48, 64, 80, 96, 112, 128, 144, 160, 176, 192, 208, 224, 240, 256, 288, 320, 352, 384, 416, 448, 480, 512,
	576, 640, 704, 768, 896, 1024, 1152, 1280, 1408, 1536, 1792, 2048, 2304, 2688, 3072, 3200, 3456, 4096, 4864, 5376, 6144, 6528, 6784, 6912, 8192,
	9472, 9728, 10240, 10880, 12288, 13568, 14336, 16384, 18432, 19072, 20480, 21760, 24576, 27264, 28672, 32768}

// alloc is what the heap takes for a request of n bytes.
func alloc(n int64) int64 {
	if n <= 0 {
		return 0
	}
	for _, c := range sizeClasses {
		if n <= c {
			return c
		}
	}
	return (n + 8191) &^ 8191
}

// ApproxBytes estimates how many bytes of heap the snapshot holds: the decoded
// objects, the metrics, usage, guest and object-graph readings, and the lists of
// kinds. It walks the snapshot's data and adds up string lengths, slice and map
// slots and the boxes that hold a value in an interface; data that two places
// share (the same object listed twice) is counted once.
//
// It is an estimate, within ApproxBytesErrorPercent of the heap for the shapes
// tested, and it leaves out the lookup indexes and the memoised results the
// snapshot builds for itself later, which add to the true figure. ok is false
// when the walk met a value it cannot size (a function, a channel): the size is
// then not known, never zero. A nil snapshot has no size and is not known.
func (s *Snapshot) ApproxBytes() (n int64, ok bool) {
	return ApproxBytesAll(s)
}

// ApproxBytesAll estimates the heap that the snapshots hold together. Data that two snapshots share (see ShareWith)
// is counted once, so users who hold the same objects cost the pod about one snapshot, not one each. A nil snapshot
// has no size and makes the total not known.
func ApproxBytesAll(snaps ...*Snapshot) (n int64, ok bool) {
	w := &sizer{seen: map[seenKey]bool{}, ok: true}
	for _, s := range snaps {
		if s == nil {
			return 0, false
		}
		n += int64(reflect.TypeFor[Snapshot]().Size())
		for _, v := range []any{s.Objects, s.Metrics, s.Usage, s.Guest, s.ObjectGraphs, s.Scope, s.Missing, s.Unread} {
			n += w.indirect(reflect.ValueOf(v))
		}
	}
	return n, w.ok
}

// ApproxObjectsBytes estimates the heap that the objects hold, by the same walk as ApproxBytes: how much of a page a
// collector has taken in. A value it cannot size counts as nothing here, because the objects come from decoded JSON,
// which holds only strings, numbers, booleans, maps and slices.
func ApproxObjectsBytes(objs []Object) int64 {
	if len(objs) == 0 {
		return 0
	}
	w := &sizer{seen: map[seenKey]bool{}, ok: true}
	return int64(len(objs))*int64(reflect.TypeFor[Object]().Size()) + w.indirect(reflect.ValueOf(objs))
}

type seenKey struct {
	ptr uintptr
	cap int
	typ reflect.Type
}

type sizer struct {
	seen map[seenKey]bool
	ok   bool
}

// first reports whether this pointer-shaped value has not been counted yet.
func (w *sizer) first(v reflect.Value, capacity int) bool {
	k := seenKey{v.Pointer(), capacity, v.Type()}
	if w.seen[k] {
		return false
	}
	w.seen[k] = true
	return true
}

var timeLocation = reflect.TypeOf(&time.Location{})

// indirect is the heap v points at, not counting v's own inline storage, which
// the value that holds v counts.
func (w *sizer) indirect(v reflect.Value) int64 {
	if !v.IsValid() {
		return 0
	}
	switch v.Kind() {
	case reflect.String:
		if v.Len() == 0 {
			return 0
		}
		// Text that two places hold as one (see ShareWith) is counted once, by where it is held.
		if !w.first(reflect.ValueOf(unsafe.StringData(v.String())), v.Len()) {
			return 0
		}
		return alloc(int64(v.Len()))
	case reflect.Slice:
		if v.IsNil() || !w.first(v, v.Cap()) {
			return 0
		}
		n := alloc(int64(v.Cap()) * int64(v.Type().Elem().Size()))
		for i := 0; i < v.Len(); i++ {
			n += w.indirect(v.Index(i))
		}
		return n
	case reflect.Array:
		var n int64
		for i := 0; i < v.Len(); i++ {
			n += w.indirect(v.Index(i))
		}
		return n
	case reflect.Map:
		if v.IsNil() || !w.first(v, 0) {
			return 0
		}
		slots := int64(mapGroupSlots)
		for slots*7/8 < int64(v.Len()) {
			slots *= 2
		}
		slot := int64(v.Type().Key().Size() + v.Type().Elem().Size())
		n := int64(mapHeader) + alloc(slots*slot+slots)
		for it := v.MapRange(); it.Next(); {
			n += w.indirect(it.Key()) + w.indirect(it.Value())
		}
		return n
	case reflect.Pointer:
		if v.IsNil() || v.Type() == timeLocation || !w.first(v, 0) {
			return 0
		}
		return alloc(int64(v.Type().Elem().Size())) + w.indirect(v.Elem())
	case reflect.Interface:
		if v.IsNil() {
			return 0
		}
		e := v.Elem()
		return w.boxed(e) + w.indirect(e)
	case reflect.Struct:
		var n int64
		for i := 0; i < v.NumField(); i++ {
			n += w.indirect(v.Field(i))
		}
		return n
	case reflect.Func, reflect.Chan, reflect.UnsafePointer:
		w.ok = false
		return 0
	}
	return 0
}

// boxed is the box an interface holds a value in. A pointer-shaped value (a
// map, a pointer) sits in the interface itself; anything else is
// copied to a box of its own.
func (w *sizer) boxed(e reflect.Value) int64 {
	switch e.Kind() {
	case reflect.Map, reflect.Pointer, reflect.Func, reflect.Chan, reflect.UnsafePointer:
		return 0
	}
	return alloc(int64(e.Type().Size()))
}
