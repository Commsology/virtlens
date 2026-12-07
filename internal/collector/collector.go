// Package collector reads a cluster into an inventory snapshot with one user's
// credentials. It discovers which kinds the cluster serves, lists each in
// pages, bounded in parallel, and turns a refused read into a Refusal that
// names the one resource and the narrowest role that would allow it. It only
// ever lists.
package collector

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/access"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Options tune a read. A zero field takes its default.
type Options struct {
	Concurrency int      // lists in flight at once
	QPS         float32  // client-side rate limit, requests per second
	Burst       int      // client-side burst
	PageSize    int64    // objects per list page
	Namespaces  []string // plain Kubernetes: the namespaces a limited user is read in (--namespaces)
	// RequestTimeout bounds each request to the cluster [60s]. Every call also
	// stops when the refresh's context ends.
	RequestTimeout time.Duration
	Now            func() time.Time // stamps each snapshot [time.Now]
	// MaxObjectsPerKind and MaxObjects cap how many objects one snapshot may hold of one kind and in all. A
	// kind that has more is not kept: it is recorded as not complete. They exist because the cluster
	// answering is not always one the operator controls, and a list that never ends must not fill memory.
	MaxObjectsPerKind int
	MaxObjects        int
	// MaxEventObjects is the cap on Events, a kind a busy cluster holds far more of than any other; it is counted
	// after the events the table would drop are dropped.
	MaxEventObjects int
	// MaxSnapshotBytes caps the approximate bytes (snapshot.ApproxObjectsBytes) that one read holds, in all kinds
	// together. A kind that takes the read past it is dropped whole, like one over an object cap.
	MaxSnapshotBytes int64
}

// Defaults are the values the architecture names.
func Defaults() Options {
	return Options{Concurrency: 8, QPS: 50, Burst: 100, PageSize: 500, RequestTimeout: 60 * time.Second,
		MaxObjectsPerKind: DefaultMaxObjectsPerKind, MaxObjects: DefaultMaxObjects, MaxEventObjects: DefaultMaxEventObjects, MaxSnapshotBytes: DefaultMaxSnapshotBytes}
}

// The default caps. A demo estate of 10 000 VMs holds about 40 000 objects in about 305 MiB (snapshot.ApproxBytes,
// 7.6 KiB an object): 50 000 of one kind is five times its VMs, and 150 000 objects in all is about 1.1 GiB at that
// size, which is what a pod of the chart's 1536 MiB limit can hold.
const (
	DefaultMaxObjectsPerKind = 50000
	DefaultMaxObjects        = 150000
	// DefaultMaxEventObjects is higher because a busy cluster commonly holds more than 50 000 events.
	DefaultMaxEventObjects = 200000
	// DefaultMaxSnapshotBytes is 512 MiB: the 10 000-VM estate (about 305 MiB by snapshot.ApproxBytes) with 1.7 times
	// room, and the lab capture (about 17 MiB) many times over.
	DefaultMaxSnapshotBytes = 512 << 20
)

// Collector reads clusters. It holds no credentials: each Collect call is given
// the user's own.
type Collector struct{ opts Options }

// New returns a collector with defaults filled in.
func New(o Options) *Collector {
	d := Defaults()
	if o.Concurrency <= 0 {
		o.Concurrency = d.Concurrency
	}
	if o.QPS <= 0 {
		o.QPS = d.QPS
	}
	if o.Burst <= 0 {
		o.Burst = d.Burst
	}
	if o.PageSize <= 0 {
		o.PageSize = d.PageSize
	}
	if o.RequestTimeout <= 0 {
		o.RequestTimeout = d.RequestTimeout
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.MaxObjectsPerKind <= 0 {
		o.MaxObjectsPerKind = d.MaxObjectsPerKind
	}
	if o.MaxObjects <= 0 {
		o.MaxObjects = d.MaxObjects
	}
	if o.MaxEventObjects <= 0 {
		o.MaxEventObjects = d.MaxEventObjects
	}
	if o.MaxSnapshotBytes <= 0 {
		o.MaxSnapshotBytes = d.MaxSnapshotBytes
	}
	return &Collector{opts: o}
}

var (
	projectsGVR   = schema.GroupVersionResource{Group: "project.openshift.io", Version: "v1", Resource: "projects"}
	namespacesGVR = schema.GroupVersionResource{Version: "v1", Resource: "namespaces"}
)

func gvr(k snapshot.Kind) schema.GroupVersionResource {
	return schema.GroupVersionResource{Group: k.Group, Version: k.Version, Resource: k.Resource}
}

// resourcesOf names kinds for the full-read check, which asks about every
// registered kind the cluster serves and exempts none.
func resourcesOf(kinds []snapshot.Kind) []access.Resource {
	var out []access.Resource
	for _, k := range kinds {
		out = append(out, access.Resource{Group: k.Group, Name: k.Resource, Namespace: k.Namespace, ObjectName: k.Name})
	}
	return out
}

type withoutOptionalKey struct{}

// WithoutOptional returns a context that makes a full-read Collect leave out the optional kinds, which it reports as
// refused. The cache reads that way for the users who may not list them, so they share a snapshot with one another
// and with nobody who can.
func WithoutOptional(ctx context.Context) context.Context {
	return context.WithValue(ctx, withoutOptionalKey{}, true)
}

// CanReadOptional says whether the user of cfg may list every optional kind the cluster serves, in every namespace.
// A cluster that serves none of them has nothing to refuse.
func (c *Collector) CanReadOptional(ctx context.Context, cfg *rest.Config) (bool, error) {
	cfg = c.Configure(cfg)
	disc, err := discovery.NewDiscoveryClientForConfig(cfg)
	if err != nil {
		return false, err
	}
	present, _, err := servedKinds(ctx, disc, snapshot.Kinds())
	if err != nil {
		return false, err
	}
	var optional []snapshot.Kind
	for _, k := range present {
		if k.Optional {
			optional = append(optional, k)
		}
	}
	if len(optional) == 0 {
		return true, nil
	}
	return access.CanListEverything(ctx, cfg, resourcesOf(optional))
}

// CanReadEverything is the full-read check: whether the user of cfg may list
// every registered kind the cluster serves, in every namespace, but for the
// optional kinds, which CanReadOptional asks about. A kind the
// cluster does not serve is skipped, since it holds nothing to leak. It asks
// with the user's own credentials, and a failure to ask is an error, never
// "yes".
func (c *Collector) CanReadEverything(ctx context.Context, cfg *rest.Config) (bool, error) {
	cfg = c.Configure(cfg)
	disc, err := discovery.NewDiscoveryClientForConfig(cfg)
	if err != nil {
		return false, err
	}
	present, _, err := servedKinds(ctx, disc, snapshot.Kinds())
	if err != nil {
		return false, err
	}
	var required []snapshot.Kind
	for _, k := range present {
		if !k.Optional {
			required = append(required, k)
		}
	}
	return access.CanListEverything(ctx, cfg, resourcesOf(required))
}

// servedKinds splits kinds into those the cluster serves and the ids of those
// it does not.
func servedKinds(ctx context.Context, disc discovery.DiscoveryInterface, kinds []snapshot.Kind) (present []snapshot.Kind, missing []string, err error) {
	served := map[string]map[string]bool{} // group/version -> resources served
	for _, k := range kinds {
		gv := k.Group + "/" + k.Version
		if _, done := served[gv]; done {
			continue
		}
		if served[gv], err = serves(ctx, disc, k.Group, k.Version); err != nil {
			return nil, nil, err
		}
	}
	for _, k := range kinds {
		if served[k.Group+"/"+k.Version][k.Resource] {
			present = append(present, k)
		} else {
			missing = append(missing, k.ID())
		}
	}
	return present, missing, nil
}

// Configure returns a copy of cfg with the client-side rate limit set.
func (c *Collector) Configure(cfg *rest.Config) *rest.Config {
	out := rest.CopyConfig(cfg)
	out.QPS, out.Burst = c.opts.QPS, c.opts.Burst
	out.Timeout = c.opts.RequestTimeout
	return out
}

type counting struct {
	next http.RoundTripper
	n    *atomic.Int64
}

// WrappedRoundTripper lets client-go cancel a request through this wrapper.
func (c counting) WrappedRoundTripper() http.RoundTripper { return c.next }

func (c counting) RoundTrip(r *http.Request) (*http.Response, error) {
	c.n.Add(1)
	return c.next.RoundTrip(r)
}

// Collect reads the cluster with cfg. A full-read user is read cluster-wide;
// anyone else only in the namespaces the cluster shows them. A kind the
// cluster does not serve is recorded as missing and a refused read as a
// refusal; neither fails the read. Any other error does.
func (c *Collector) Collect(ctx context.Context, cfg *rest.Config, fullRead bool) (*snapshot.Snapshot, error) {
	var calls atomic.Int64
	cfg = c.Configure(cfg)
	cfg.Wrap(func(rt http.RoundTripper) http.RoundTripper { return counting{rt, &calls} })
	disc, err := discovery.NewDiscoveryClientForConfig(cfg)
	if err != nil {
		return nil, err
	}
	dc, err := dynamic.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}
	snap := &snapshot.Snapshot{Scope: snapshot.Scope{FullRead: fullRead}}
	budget := newBudget(func(id string) (int, string) {
		if id == snapshot.ResEvents {
			return c.opts.MaxEventObjects, "--max-event-objects"
		}
		return c.opts.MaxObjectsPerKind, "--max-objects-per-kind"
	}, c.opts.MaxObjects, c.opts.MaxSnapshotBytes)

	present, missing, err := servedKinds(ctx, disc, snapshot.Kinds())
	if err != nil {
		return nil, err
	}
	snap.Missing = append(snap.Missing, missing...)

	var namespaces []string
	if !fullRead {
		var refusals []snapshot.Refusal
		if namespaces, refusals, err = c.namespaces(ctx, disc, dc, budget); err != nil {
			return nil, err
		}
		snap.Scope.Refusals = append(snap.Scope.Refusals, refusals...)
		snap.Scope.Namespaces = namespaces
	}

	now := c.opts.Now().UTC()
	r := &run{c: c, dc: dc, now: now, found: map[string][]snapshot.Object{}, budget: budget, share: snapshot.NewSharer()}
	var tasks []task
	leaveOut := fullRead && ctx.Value(withoutOptionalKey{}) != nil
	var skipped []snapshot.Refusal
	for _, k := range present {
		if k.Optional && leaveOut {
			rf := refusalOf(k, "")
			rf.Why = "could not be checked: it is read only by users who may list the checkups' ConfigMaps and Jobs, and you may not"
			skipped = append(skipped, rf)
			continue
		}
		if k.Namespace != "" {
			tasks = append(tasks, task{k: k, ns: k.Namespace})
			continue
		}
		if fullRead || !k.Namespaced {
			tasks = append(tasks, task{k: k})
			continue
		}
		for _, ns := range namespaces {
			tasks = append(tasks, task{k: k, ns: ns})
		}
	}
	if err := r.do(ctx, tasks); err != nil {
		return nil, err
	}
	snap.Objects = map[string][]snapshot.Object{}
	for _, k := range present {
		objs := r.found[k.ID()]
		if k.Select != nil {
			objs = k.Select(objs, now)
		}
		sort.Slice(objs, func(i, j int) bool { return id(objs[i]) < id(objs[j]) })
		snap.Objects[k.ID()] = objs
	}
	snap.Scope.Refusals = append(snap.Scope.Refusals, r.refusals...)
	snap.Scope.Refusals = append(snap.Scope.Refusals, skipped...)
	snap.Scope.Refusals = append(snap.Scope.Refusals, budget.refusals()...)
	sort.SliceStable(snap.Scope.Refusals, func(i, j int) bool {
		a, b := snap.Scope.Refusals[i], snap.Scope.Refusals[j]
		return a.Resource+"/"+a.Namespace < b.Resource+"/"+b.Namespace
	})
	snap.TakenAt = c.opts.Now().UTC()
	snap.APICalls = int(calls.Load())
	return snap, nil
}

// serves asks the cluster which resources a group version serves, with the
// refresh's context. A group version the cluster does not know serves none. The
// core group has an empty group name.
func serves(ctx context.Context, disc discovery.DiscoveryInterface, group, version string) (map[string]bool, error) {
	path := "/apis/" + group + "/" + version
	if group == "" {
		path = "/api/" + version
	}
	var list metav1.APIResourceList
	err := disc.RESTClient().Get().AbsPath(path).Do(ctx).Into(&list)
	out := map[string]bool{}
	if apierrors.IsNotFound(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, r := range list.APIResources {
		out[r.Name] = true
	}
	return out, nil
}

// namespaces finds the namespaces a limited user is read in. On OpenShift the
// projects API lists exactly the ones they may see. On plain Kubernetes the
// --namespaces flag is used if given, otherwise the namespace list.
func (c *Collector) namespaces(ctx context.Context, disc discovery.DiscoveryInterface, dc dynamic.Interface, budget *budget) ([]string, []snapshot.Refusal, error) {
	openshift, err := serves(ctx, disc, "project.openshift.io", "v1")
	if err != nil {
		return nil, nil, err
	}
	var gvr schema.GroupVersionResource
	switch {
	case openshift["projects"]:
		gvr = projectsGVR
	case len(c.opts.Namespaces) > 0:
		names := slices.Clone(c.opts.Namespaces)
		slices.Sort(names)
		return slices.Compact(names), nil, nil
	default:
		gvr = namespacesGVR
	}
	objs, err := c.list(ctx, dc, gvr, "", "", nil, nil, budget, "namespaces", nil)
	if errors.Is(err, errCapped) {
		return nil, nil, fmt.Errorf("the cluster lists more than %d namespaces, more than VirtLens reads (--max-objects-per-kind)", c.opts.MaxObjectsPerKind)
	}
	if apierrors.IsForbidden(err) {
		resource := gvr.Resource
		if gvr.Group != "" {
			resource += "." + gvr.Group
		}
		return nil, []snapshot.Refusal{{Resource: resource, Verb: "list", Role: roleFor(resource, "")}}, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var names []string
	for _, o := range objs {
		names = append(names, o.Str("metadata", "name"))
	}
	slices.Sort(names)
	return names, nil, nil
}

type task struct {
	k  snapshot.Kind
	ns string
}

type run struct {
	c   *Collector
	dc  dynamic.Interface
	now time.Time // for a kind's Select

	budget *budget
	// share holds the data the objects of this read have in common once.
	share *snapshot.Sharer

	mu       sync.Mutex
	found    map[string][]snapshot.Object
	refusals []snapshot.Refusal
}

// do runs the lists with at most Concurrency in flight. The first error that is
// not a refusal stops the rest.
func (r *run) do(ctx context.Context, tasks []task) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		wg       sync.WaitGroup
		once     sync.Once
		firstErr error
	)
	queue := make(chan task)
	for range min(r.c.opts.Concurrency, max(len(tasks), 1)) {
		wg.Go(func() {
			for t := range queue {
				if err := r.one(ctx, t); err != nil {
					once.Do(func() { firstErr = err; cancel() })
				}
			}
		})
	}
feed:
	for _, t := range tasks {
		select {
		case queue <- t:
		case <-ctx.Done():
			break feed
		}
	}
	close(queue)
	wg.Wait()
	if firstErr != nil {
		return firstErr
	}
	return ctx.Err()
}

func (r *run) one(ctx context.Context, t task) error {
	var objs []snapshot.Object
	var err error
	if t.k.Name != "" {
		objs, err = r.c.getOne(ctx, r.dc, gvr(t.k), t.ns, t.k.Name, t.k.Project)
	} else {
		var keep func(snapshot.Object) bool
		if t.k.Filter != nil {
			keep = func(o snapshot.Object) bool { return t.k.Filter(o, r.now) }
		}
		objs, err = r.c.list(ctx, r.dc, gvr(t.k), t.ns, t.k.LabelSelector, t.k.Project, keep, r.budget, t.k.ID(), r.share)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case errors.Is(err, errCapped):
		delete(r.found, t.k.ID())
		return nil
	case apierrors.IsForbidden(err):
		r.refusals = append(r.refusals, refusalOf(t.k, t.ns))
		return nil
	case err != nil && t.k.Optional && t.k.Name != "" && ctx.Err() == nil:
		// One named optional object that could not be read must not fail the snapshot: it is not known, and says why.
		rf := refusalOf(t.k, t.ns)
		rf.Why = "could not be read: the cluster answered with an error"
		if isTimeout(err) {
			rf.Why = "could not be read: the cluster did not answer in time"
		}
		r.refusals = append(r.refusals, rf)
		return nil
	case err != nil:
		return err
	}
	r.storeLocked(t.k, objs)
	return nil
}

// storeLocked keeps what one list read, unless its kind has been dropped for size in the meantime (another list of
// it went over a cap after this one's last page was counted). The caller holds r.mu.
func (r *run) storeLocked(k snapshot.Kind, objs []snapshot.Object) {
	if k.Select != nil {
		objs = k.Select(objs, r.now)
	}
	r.budget.keep(k.ID(), func() { r.found[k.ID()] = append(r.found[k.ID()], objs...) })
}

// isTimeout says whether err is a deadline or a network timeout.
func isTimeout(err error) bool {
	var ne net.Error
	return errors.Is(err, context.DeadlineExceeded) || errors.As(err, &ne) && ne.Timeout()
}

// getOne reads one named object with a GET. An object that is not there (404, which a user who may not ask never
// gets: that is a 403) is kept as snapshot.Absent, an answer the checks can use.
func (c *Collector) getOne(ctx context.Context, dc dynamic.Interface, gvr schema.GroupVersionResource, ns, name string, project func(snapshot.Object) snapshot.Object) ([]snapshot.Object, error) {
	u, err := dc.Resource(gvr).Namespace(ns).Get(ctx, name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return []snapshot.Object{snapshot.Absent(ns, name)}, nil
	}
	if err != nil {
		return nil, err
	}
	o := trim(u.Object)
	if project != nil {
		o = project(o)
	}
	return []snapshot.Object{o}, nil
}

// refusalOf is the refusal of a kind in a namespace: the verb the read used and what to ask for.
func refusalOf(k snapshot.Kind, ns string) snapshot.Refusal {
	if k.Name != "" {
		return snapshot.Refusal{Resource: k.ID(), Namespace: ns, Verb: "get", Role: fmt.Sprintf(
			"Ask for a role in namespace %s that allows only: get %s named %s. For example: oc create role virtlens-%s --verb=get --resource=%s --resource-name=%s -n %s, bound to your user.",
			ns, k.Resource, k.Name, k.Name, k.Resource, k.Name, ns)}
	}
	return snapshot.Refusal{Resource: k.ID(), Namespace: ns, Verb: "list", Role: roleFor(k.ID(), ns)}
}

// list reads one resource, cluster-wide or in one namespace, a page at a time,
// reducing each object with project (when not nil) as its page arrives and dropping those keep (when not nil) refuses.
// Every page's kept objects are counted, with their approximate bytes, in the budget under kindID, and the list stops with errCapped as soon as the kind goes over a cap, so a list that never ends is read
// no further than one page past the cap.
func (c *Collector) list(ctx context.Context, dc dynamic.Interface, gvr schema.GroupVersionResource, ns, selector string, project func(snapshot.Object) snapshot.Object, keep func(snapshot.Object) bool, budget *budget, kindID string, share *snapshot.Sharer) ([]snapshot.Object, error) {
	var ri dynamic.ResourceInterface = dc.Resource(gvr)
	if ns != "" {
		ri = dc.Resource(gvr).Namespace(ns)
	}
	var out []snapshot.Object
	cont, restarted, held, heldBytes := "", false, 0, int64(0)
	for {
		if budget.isCapped(kindID) {
			return nil, errCapped // another list of the same kind went over; nothing more is kept
		}
		page, err := ri.List(ctx, metav1.ListOptions{Limit: c.opts.PageSize, Continue: cont, LabelSelector: selector})
		if cont != "" && !restarted && (apierrors.IsResourceExpired(err) || apierrors.IsGone(err)) {
			// The continue token outlived the list's snapshot (410). Start this list
			// again from the beginning, once, as client-go's pager does.
			restarted, cont, out = true, "", nil
			budget.give(kindID, held, heldBytes)
			held, heldBytes = 0, 0
			continue
		}
		if err != nil {
			return nil, err
		}
		kept := make([]snapshot.Object, 0, len(page.Items))
		for i := range page.Items {
			o := trim(page.Items[i].Object)
			if project != nil {
				// Reduced as each page arrives, so the whole list is never held unreduced.
				o = project(o)
			}
			if keep == nil || keep(o) {
				kept = append(kept, o)
			}
		}
		// The limit counts the objects as decoded, before they are shared, so that sharing never lets a read pass it.
		bytes := snapshot.ApproxObjectsBytes(kept)
		if !budget.add(kindID, len(kept), bytes) {
			return nil, errCapped
		}
		share.Share(kept)
		held += len(kept)
		heldBytes += bytes
		out = append(out, kept...)
		if cont = page.GetContinue(); cont == "" {
			return out, nil
		}
	}
}

const lastApplied = "kubectl.kubernetes.io/last-applied-configuration"

// trim drops what makes objects large and says nothing the tables use:
// managedFields and the last-applied-configuration annotation.
func trim(o map[string]any) snapshot.Object {
	if md, ok := o["metadata"].(map[string]any); ok {
		delete(md, "managedFields")
		if an, ok := md["annotations"].(map[string]any); ok {
			delete(an, lastApplied)
		}
	}
	return snapshot.Object(o)
}

func id(o snapshot.Object) string {
	return o.Str("metadata", "namespace") + "/" + o.Str("metadata", "name")
}

// roleFor says what to ask for when a list was refused. It names the one
// resource and nothing else, so the person is never told to ask for more than
// the read needs.
func roleFor(resource, namespace string) string {
	plural, _, _ := strings.Cut(resource, ".")
	switch {
	case resource == "namespaces":
		return fmt.Sprintf("Ask for a cluster role that allows only: list %s. For example: oc create clusterrole virtlens-%s --verb=list --resource=%s, bound to your user. "+
			"Or start VirtLens with --namespaces a,b naming the namespaces you may read.", resource, plural, resource)
	case namespace == "":
		return fmt.Sprintf("Ask for a cluster role that allows only: list %s. For example: oc create clusterrole virtlens-%s --verb=list --resource=%s, bound to your user.", resource, plural, resource)
	default:
		return fmt.Sprintf("Ask for a role in namespace %s that allows only: list %s. For example: oc create role virtlens-%s --verb=list --resource=%s -n %s, bound to your user.",
			namespace, resource, plural, resource, namespace)
	}
}
