// Package snapshot holds what the collector read from a cluster at one moment.
//
// Objects are kept as the decoded JSON the API returned (the same form a
// fixture bundle holds), read through the accessors below. An absent field is
// reported as absent, never as a zero value.
package snapshot

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/neil1taylor/virtlens/internal/guest"
	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/objectgraph"
)

// Object is one decoded Kubernetes object.
type Object map[string]any

// Kind ids ("<plural>.<group>", or the plural alone for the core group) of the
// kinds with accessors below. Every other kind is read through Of(id).
const (
	ResVMs  = "virtualmachines.kubevirt.io"
	ResVMIs = "virtualmachineinstances.kubevirt.io"
	// ResNodes and ResPods are core kinds, named by their plural alone. The pods
	// are every pod the user may read, reduced to its claims and its readiness.
	ResNodes = "nodes"
	ResPods  = "pods"
)

// Refusal is a read the cluster's API refused for this user. Role says, in
// words and one command, the narrowest role that would allow it: it names only
// the one resource.
type Refusal struct {
	Resource  string // "<plural>.<group>", or "namespaces" / "projects.project.openshift.io"
	Namespace string // empty when the cluster-wide list was refused
	Verb      string
	Role      string
	// Why, when set, says the read was not refused by the cluster but not made or not completed (the optional kinds
	// were left out for this user's group, or the read failed): a fixed sentence, never the text of an error.
	Why string `json:",omitempty"`
	// Capped, when set, is the number of objects the collector's limit allowed: the read stopped there because
	// the kind held more, so the kind is not complete and none of it is kept. Role says which flag raises it.
	Capped int `json:",omitempty"`
	// CappedMiB, when set, is the size in MiB the read's byte budget allowed: the read stopped because what it held
	// passed it, and the kind is not complete in the same way.
	CappedMiB int `json:",omitempty"`
}

// Scope says whose view this is: a full-read user's (every namespace, shared
// with other full-read users) or a limited user's own namespaces.
type Scope struct {
	FullRead   bool
	Namespaces []string // a limited user's namespaces; empty for a full-read user
	Refusals   []Refusal
}

// Snapshot is everything one principal could read at one moment. Immutable
// once built: callers must not modify it.
type Snapshot struct {
	TakenAt time.Time
	// ClusterName is the name the operator gave the cluster in the clusters file,
	// set by the reader of a several-cluster server. Empty in every other mode,
	// where the cluster is named by what it says about itself.
	ClusterName string
	Scope       Scope
	Missing     []string // resources the cluster does not serve ("<plural>.<group>")
	// Unread are resources the source never listed: a recorded bundle made before VirtLens read the kind.
	// An empty list of such a kind says nothing; it is not known.
	Unread   []string
	APICalls int // requests the read made, discovery and lists
	// Seq numbers the reads of one cache, so that what is made for one snapshot
	// (a member's metrics sample) is not taken for another's. 0 outside a cache.
	Seq uint64
	// Objects holds what was read, by kind id. Read it through Of and the
	// typed helpers; a kind with no objects (or not read) has no entry.
	Objects map[string][]Object
	// Metrics is the live metrics reading taken with this snapshot, by the same
	// user's credentials. Nil when metrics are not read at all (demo mode).
	Metrics *metrics.Sample
	// Usage is the usage over several days (right-sizing reads it), read in the
	// background by the same user's credentials. Nil when it was not asked for.
	Usage *metrics.Sample
	// Guest is what the guest agents of this user's VMs reported, read with the
	// same user's credentials and never shared between users: the right to read
	// a guest is the user's own. Nil when it was not asked for.
	Guest *guest.Set
	// ObjectGraphs holds the object graphs a fixture bundle recorded, by VM. A
	// live snapshot has none: the graph of a VM is read for the request that asks
	// for it, with that user's token. Nil when nothing was recorded.
	ObjectGraphs *objectgraph.Set

	vmiOnce sync.Once
	vmiByID map[string]Object
	vmOnce  sync.Once
	vmByID  map[string]Object

	memoMu sync.Mutex
	memo   map[string]any
}

// Of returns the objects of the kind with the id, in namespace/name order. A nil
// Snapshot has none.
func (s *Snapshot) Of(id string) []Object {
	if s == nil {
		return nil
	}
	return s.Objects[id]
}

// VMs returns the VirtualMachines.
func (s *Snapshot) VMs() []Object { return s.Of(ResVMs) }

// VMIs returns the VirtualMachineInstances.
func (s *Snapshot) VMIs() []Object { return s.Of(ResVMIs) }

// Nodes returns the Nodes.
func (s *Snapshot) Nodes() []Object { return s.Of(ResNodes) }

// Pods returns the pods, reduced to what the tables read.
func (s *Snapshot) Pods() []Object { return s.Of(ResPods) }

// IsMissing reports whether the cluster does not serve the resource.
func (s *Snapshot) IsMissing(resource string) bool {
	return s != nil && slices.Contains(s.Missing, resource)
}

// IsUnread reports whether the source never listed the resource.
func (s *Snapshot) IsUnread(resource string) bool {
	return s != nil && slices.Contains(s.Unread, resource)
}

// Refused reports whether this user could not read the resource at all: the
// cluster-wide list was refused, or every one of their namespaces was.
func (s *Snapshot) Refused(resource string) bool {
	if s == nil {
		return false
	}
	fixed := false
	if k, ok := kindByID(resource); ok {
		fixed = k.Namespace != ""
	}
	namespaces := 0
	for _, r := range s.Scope.Refusals {
		if r.Resource != resource {
			continue
		}
		if r.Namespace == "" || fixed {
			return true
		}
		namespaces++
	}
	return namespaces > 0 && namespaces >= len(s.Scope.Namespaces)
}

// CappedAt says whether the collector stopped reading the resource because it held more objects than a limit
// allows, and if so the limit. Such a kind is Refused too: it is not known, and none of it is kept.
func (s *Snapshot) CappedAt(resource string) (limit int, capped bool) {
	r, ok := s.cap(resource)
	return r.Capped, ok
}

// cap finds the refusal that is a cap, by object count or by bytes.
func (s *Snapshot) cap(resource string) (Refusal, bool) {
	if s == nil {
		return Refusal{}, false
	}
	for _, r := range s.Scope.Refusals {
		if r.Resource == resource && (r.Capped > 0 || r.CappedMiB > 0) {
			return r, true
		}
	}
	return Refusal{}, false
}

// NotListedBecause is the reason a kind's objects were not read, for a sentence about what is not known. The
// caller gives the words for the usual reason, that the person's rights do not allow the list; if the collector
// stopped reading the kind because it held too many objects, the reason is that instead, so a cap is never put
// down to the person's rights. A reason that starts a sentence keeps its capital.
func (s *Snapshot) NotListedBecause(resource, rights string) string {
	r, capped := s.cap(resource)
	if !capped {
		return rights
	}
	limit := fmt.Sprintf("%d objects", r.Capped)
	if r.CappedMiB > 0 {
		limit = fmt.Sprintf("%d MiB", r.CappedMiB)
	}
	why := fmt.Sprintf("the list of %s has more than %s, so VirtLens stopped reading it", resource, limit)
	if rights != "" && unicode.IsUpper([]rune(rights)[0]) {
		why = strings.ToUpper(why[:1]) + why[1:]
	}
	return why
}

// VMI returns the running instance of the named VM, or nil when the VM is not
// running. A nil Snapshot has no instances. The first call indexes the
// instances by namespace and name; every later lookup is a map read.
func (s *Snapshot) VMI(namespace, name string) Object {
	if s == nil {
		return nil
	}
	s.vmiOnce.Do(func() {
		s.vmiByID = make(map[string]Object, len(s.VMIs()))
		for _, v := range s.VMIs() {
			s.vmiByID[v.Str("metadata", "namespace")+"/"+v.Str("metadata", "name")] = v
		}
	})
	return s.vmiByID[namespace+"/"+name]
}

// VM returns the VirtualMachine with the name, or nil. The first call indexes
// the VMs; every later lookup is a map read.
func (s *Snapshot) VM(namespace, name string) Object {
	if s == nil {
		return nil
	}
	s.vmOnce.Do(func() {
		s.vmByID = make(map[string]Object, len(s.VMs()))
		for _, v := range s.VMs() {
			s.vmByID[v.Str("metadata", "namespace")+"/"+v.Str("metadata", "name")] = v
		}
	})
	return s.vmByID[namespace+"/"+name]
}

func (o Object) get(path []string) (any, bool) {
	var cur any = map[string]any(o)
	for _, p := range path {
		var m map[string]any
		switch v := cur.(type) {
		case map[string]any:
			m = v
		case Object:
			m = v
		default:
			return nil, false
		}
		next, ok := m[p]
		if !ok || next == nil {
			return nil, false
		}
		cur = next
	}
	return cur, true
}

// Has reports whether the path exists.
func (o Object) Has(path ...string) bool {
	_, ok := o.get(path)
	return ok
}

// Str returns the string at path, or "" when absent or not a string.
func (o Object) Str(path ...string) string {
	v, _ := o.get(path)
	s, _ := v.(string)
	return s
}

// Int returns the whole number at path. ok is false when it is absent, not a
// number or has a fraction, so a missing value is never mistaken for 0.
func (o Object) Int(path ...string) (n int64, ok bool) {
	v, found := o.get(path)
	if !found {
		return 0, false
	}
	switch x := v.(type) {
	case int:
		return int64(x), true
	case int64:
		return x, true
	case float64:
		if x != math.Trunc(x) {
			return 0, false
		}
		return int64(x), true
	}
	return 0, false
}

// Map returns the object at path, or nil.
func (o Object) Map(path ...string) Object {
	v, _ := o.get(path)
	switch m := v.(type) {
	case map[string]any:
		return Object(m)
	case Object:
		return m
	}
	return nil
}

// List returns the objects of the array at path, skipping non-objects.
func (o Object) List(path ...string) []Object {
	v, _ := o.get(path)
	items, _ := v.([]any)
	var out []Object
	for _, it := range items {
		switch m := it.(type) {
		case map[string]any:
			out = append(out, Object(m))
		case Object:
			out = append(out, m)
		}
	}
	return out
}

// Memo returns what f gives for the key, computing it once for this snapshot. It
// is for a result that is a pure function of the snapshot and costs enough to
// share between the callers of one request (the health findings). A nil snapshot
// computes each time.
func (s *Snapshot) Memo(key string, f func() any) any {
	if s == nil {
		return f()
	}
	s.memoMu.Lock()
	defer s.memoMu.Unlock()
	if v, ok := s.memo[key]; ok {
		return v
	}
	v := f()
	if s.memo == nil {
		s.memo = map[string]any{}
	}
	s.memo[key] = v
	return v
}

// WithMetrics returns a snapshot of the same objects with another metrics
// sample. The objects are shared, not copied.
func (s *Snapshot) WithMetrics(m *metrics.Sample) *Snapshot {
	return &Snapshot{TakenAt: s.TakenAt, Scope: s.Scope, Missing: s.Missing, APICalls: s.APICalls, Seq: s.Seq, Objects: s.Objects, Metrics: m, Usage: s.Usage, Guest: s.Guest, ObjectGraphs: s.ObjectGraphs}
}

// WithUsage returns a snapshot of the same objects with another usage sample.
func (s *Snapshot) WithUsage(u *metrics.Sample) *Snapshot {
	return &Snapshot{TakenAt: s.TakenAt, Scope: s.Scope, Missing: s.Missing, APICalls: s.APICalls, Seq: s.Seq, Objects: s.Objects, Metrics: s.Metrics, Usage: u, Guest: s.Guest, ObjectGraphs: s.ObjectGraphs}
}

// WithGuest returns a snapshot of the same objects with another set of guest data.
func (s *Snapshot) WithGuest(g *guest.Set) *Snapshot {
	return &Snapshot{TakenAt: s.TakenAt, Scope: s.Scope, Missing: s.Missing, APICalls: s.APICalls, Seq: s.Seq, Objects: s.Objects, Metrics: s.Metrics, Usage: s.Usage, Guest: g, ObjectGraphs: s.ObjectGraphs}
}
