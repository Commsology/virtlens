// Package snapcache holds inventory snapshots and keeps them fresh.
//
// Users who pass the full-read check on the same cluster share one snapshot,
// read with one of their credentials, so fifty administrators cost one set of
// list calls. Every other user has a snapshot of their own, built only from
// their own reads, and never sees anyone else's; what two people's reads have equal (an object, a spec, a piece of text)
// is held once, but only ever as the copy of what the person's own read returned (see snapshot.Snapshot.ShareWith). A snapshot is served stale
// while a refresh runs, refreshed in the background every interval while a
// session uses it, and dropped when none does.
package snapcache

import (
	"container/list"
	"context"
	"errors"
	"log/slog"
	"runtime"
	"slices"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// ErrSessionEnded is returned when a read was dropped because the session
// whose credentials it used ended and no other session could take over.
var ErrSessionEnded = errors.New("the session ended before the cluster was read")

// ErrNotReady is returned when no snapshot could be produced for a session even
// though its session is live. It is never answered as an empty cluster.
var ErrNotReady = errors.New("the inventory is not ready yet")

// Reader reads a cluster with one user's credentials. The collector is one.
type Reader interface {
	Collect(ctx context.Context, cfg *rest.Config, fullRead bool) (*snapshot.Snapshot, error)
}

// MetricsReader reads the live metrics for a snapshot with one user's
// credentials, the same user's that read the snapshot.
type MetricsReader interface {
	Sample(ctx context.Context, cfg *rest.Config, snap *snapshot.Snapshot) *metrics.Sample
	// CanReadCluster says whether the user may read cluster-wide metrics.
	CanReadCluster(ctx context.Context, cfg *rest.Config) bool
}

// UsageReader is a MetricsReader that can also read the usage over several
// days. The cache reads usage only from a reader that is one.
type UsageReader interface {
	Usage(ctx context.Context, cfg *rest.Config, snap *snapshot.Snapshot) *metrics.Sample
}

// Options configure a Cache. Zero values take the defaults in brackets.
type Options struct {
	Reader Reader
	// Check says whether the credentials may list everything the collector reads,
	// in every namespace.
	Check func(ctx context.Context, cfg *rest.Config) (bool, error)
	// CheckOptional says whether the credentials may also list the optional kinds (see snapshot.Kind). Full-read users who
	// may and who may not are read in two shared snapshots, and only the first reads the optional kinds. Nil means
	// nobody may: the optional kinds are not read for a full-read user.
	CheckOptional func(ctx context.Context, cfg *rest.Config) (bool, error)
	Interval      time.Duration // background refresh [60s]
	Timeout       time.Duration // one refresh [60s]
	Recheck       time.Duration // how often a user's full-read right is checked again while they are active [60s]; negative never
	// End ends a session whose token the cluster rejected. In the server it deletes
	// the session from the store.
	End func(*session.Session)
	// Metrics, when set, reads a metrics sample for each snapshot, before the
	// snapshot is published. Without it a snapshot has no sample.
	Metrics MetricsReader
	// MetricsTimeout bounds one metrics read, apart from the collection's own
	// timeout [30s]. A read that runs out is shown as unreachable.
	MetricsTimeout time.Duration
	// UsageTTL is how long a usage sample is shown before one is read again [30m].
	UsageTTL time.Duration
	// UsageReadTimeout bounds one usage read, which looks back over days [120s].
	UsageReadTimeout time.Duration
	// Guest, when set, reads the guest agents of the user's running VMs for the
	// Guest file systems table and the VM page. Without it there is no guest data.
	Guest GuestReader
	// ObjectGraph, when set, reads the object graph of one VM for the VM dependency
	// view, with the user's own credentials. Without it the view says the graph was not read.
	ObjectGraph ObjectGraphReader
	// GuestTTL is how long a read of every VM's file systems is shown before one is read again [5m].
	GuestTTL time.Duration
	// GuestReadTimeout bounds one read of every VM's file systems [120s].
	GuestReadTimeout time.Duration
	// GuestConcurrency is how many guest reads run at once for a read of every VM, and how many for VM pages, each pool apart [8].
	GuestConcurrency int
	// HistoryMaxEntries caps the VM history reads held [1000]; the least recently used goes first.
	HistoryMaxEntries int
	MaxRefreshes      int // refreshes running at once, across all snapshots [4]
	// Budget, when set, is the pod-wide limit on snapshot memory, shared by every cache of the pod. A read that would
	// start a snapshot past it fails with ErrBusy. Nil sets no limit.
	Budget *Budget
	// ClusterName, when set, is put on every snapshot this cache reads: the name
	// the operator gave the cluster. A server of several clusters makes one cache per cluster.
	ClusterName string
	Logger      *slog.Logger
	Now         func() time.Time
}

// Cache holds the snapshots.
type Cache struct {
	o      Options
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	sem    chan struct{}
	// msem bounds the metrics reads running at once, apart from the collections,
	// so a slow Prometheus cannot hold up a refresh of the cluster.
	msem chan struct{}
	seq  atomic.Uint64

	mu     sync.Mutex
	groups map[string]*group
	// pool measures the snapshots held together, so that data people hold in common is counted once.
	pool pooled

	// own holds, per session of a shared snapshot, the metrics sample that
	// session may see when it is not the shared one.
	ownMu        sync.Mutex
	metricsReads atomic.Int64
	usageReads   atomic.Int64
	own          map[*session.Session]*memberMetrics

	// usage holds, per session, the usage sample that session was read.
	usageMu sync.Mutex
	usage   map[*session.Session]*usageEntry

	// guestSets holds, per session, the file system reads of that session's VMs.
	guestMu   sync.Mutex
	guestSets map[*session.Session]*guestEntry
	// gsem bounds the fleet's guest reads running at once; psem bounds the VM pages' own,
	// apart from it so a large fleet read cannot starve a page.
	gsem, psem chan struct{}

	// hist holds the reads of a VM's history, by user, VM and range.
	histMu  sync.Mutex
	hist    map[string]*histEntry
	histLRU *list.List

	hits, misses atomic.Int64
	callsMu      sync.Mutex
	calls        []callSample
}

type callSample struct {
	at time.Time
	n  int
}

// New returns a cache. Close stops its background work.
func New(o Options) *Cache {
	if o.Interval <= 0 {
		o.Interval = 60 * time.Second
	}
	if o.Timeout <= 0 {
		o.Timeout = 60 * time.Second
	}
	if o.Recheck == 0 {
		o.Recheck = 60 * time.Second
	}
	if o.MetricsTimeout <= 0 {
		o.MetricsTimeout = 30 * time.Second
	}
	if o.UsageTTL <= 0 {
		o.UsageTTL = 30 * time.Minute
	}
	if o.UsageReadTimeout <= 0 {
		o.UsageReadTimeout = 120 * time.Second
	}
	if o.GuestTTL <= 0 {
		o.GuestTTL = 5 * time.Minute
	}
	if o.GuestReadTimeout <= 0 {
		o.GuestReadTimeout = 120 * time.Second
	}
	if o.GuestConcurrency <= 0 {
		o.GuestConcurrency = 8
	}
	if o.HistoryMaxEntries <= 0 {
		o.HistoryMaxEntries = defaultHistoryMaxEntries
	}
	if o.MaxRefreshes <= 0 {
		o.MaxRefreshes = 4
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	ctx, cancel := context.WithCancel(context.Background())
	c := &Cache{o: o, ctx: ctx, cancel: cancel, sem: make(chan struct{}, o.MaxRefreshes), msem: make(chan struct{}, o.MaxRefreshes),
		groups: map[string]*group{}, own: map[*session.Session]*memberMetrics{}, usage: map[*session.Session]*usageEntry{}, guestSets: map[*session.Session]*guestEntry{}, gsem: make(chan struct{}, o.GuestConcurrency), psem: make(chan struct{}, o.GuestConcurrency), hist: map[string]*histEntry{}, histLRU: list.New()}
	if o.Budget != nil {
		o.Budget.join(c)
	}
	return c
}

// Close stops background refreshes and waits for them.
func (c *Cache) Close() {
	c.cancel()
	c.wg.Wait()
}

// group is one snapshot and the sessions that use it.
type group struct {
	key    string
	shared bool
	// optional says the members of a shared group may list the optional kinds, so the group's snapshot reads them.
	optional bool
	gone     chan struct{}

	mu       sync.Mutex
	sessions []*session.Session // in the order they joined
	snap     *snapshot.Snapshot
	// sized is the snapshot whose estimated size sizeBytes and sizeOK are: the
	// size is worked out once for each snapshot published, when memory is asked.
	sized     *snapshot.Snapshot
	sizeBytes int64
	sizeOK    bool
	lastErr   error
	flight    *flight
	looping   bool
	dead      bool
	// covered is the set of kind ids the last published snapshot held, which the
	// members' full-read checks covered (a kind the cluster does not serve is not
	// part of a check). Nil until the first snapshot is published.
	covered map[string]bool
	// ind turns each reading's state into the one the header shows.
	ind metrics.Indicator
	// mrunning is set while a metrics read of the group runs; mwant is the
	// newest snapshot still waiting for one.
	mrunning bool
	mwant    *snapshot.Snapshot
}

type flight struct {
	done chan struct{}
	err  error
}

// live returns the sessions that still use this group: not ended and, for the
// shared one, still full-read.
func (g *group) live() []*session.Session {
	var out []*session.Session
	for _, s := range g.sessions {
		select {
		case <-s.Done():
			continue
		default:
		}
		if g.shared && (!s.FullRead() || s.OptionalRead() != g.optional) {
			continue
		}
		out = append(out, s)
	}
	return out
}

// byRecentCheck orders sessions with the most recently checked full-read right first.
func byRecentCheck(list []*session.Session) []*session.Session {
	sort.SliceStable(list, func(i, j int) bool { return list[i].FullReadCheckedAt().After(list[j].FullReadCheckedAt()) })
	return list
}

func keyFor(s *session.Session) (key string, shared bool) {
	if s.FullRead() {
		return "shared|" + map[bool]string{true: "optional|", false: "required|"}[s.OptionalRead()] + s.ClusterKey(), true
	}
	return "own|" + s.ClusterKey() + "|" + s.ID, false
}

// attach finds or makes the group the session belongs to and adds the session.
func (c *Cache) attach(s *session.Session) *group {
	key, shared := keyFor(s)
	c.mu.Lock()
	defer c.mu.Unlock()
	g := c.groups[key]
	if g == nil {
		g = &group{key: key, shared: shared, optional: s.OptionalRead(), gone: make(chan struct{})}
		c.groups[key] = g
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.sessions = g.live()
	if !slices.Contains(g.sessions, s) {
		g.sessions = append(g.sessions, s)
	}
	if !g.looping {
		g.looping = true
		c.wg.Add(1)
		go c.loop(g)
	}
	return g
}

func (c *Cache) lookup(s *session.Session) *group {
	key, _ := keyFor(s)
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.groups[key]
}

// reap drops the group when no session uses it any more.
func (c *Cache) reap(g *group) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.dead {
		return true
	}
	if len(g.live()) > 0 {
		return false
	}
	g.dead = true
	g.snap = nil
	close(g.gone)
	if c.groups[g.key] == g {
		delete(c.groups, g.key)
	}
	return true
}

func (c *Cache) loop(g *group) {
	defer c.wg.Done()
	t := time.NewTicker(c.o.Interval)
	defer t.Stop()
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-g.gone:
			return
		case <-t.C:
		}
		if c.reap(g) {
			return
		}
		g.mu.Lock()
		c.startLocked(g)
		g.mu.Unlock()
	}
}

// startLocked starts a refresh of g, or returns the one already running.
func (c *Cache) startLocked(g *group) *flight {
	if g.flight != nil {
		return g.flight
	}
	f := &flight{done: make(chan struct{})}
	g.flight = f
	c.wg.Add(1)
	go c.run(g, f)
	return f
}

func (c *Cache) run(g *group, f *flight) {
	defer c.wg.Done()
	var snap *snapshot.Snapshot
	var err error
	select {
	case c.sem <- struct{}{}:
		ctx, cancel := context.WithTimeout(c.ctx, c.o.Timeout)
		var extra int64
		if c.o.Budget != nil {
			_, extra, _ = g.size()
		}
		done := c.o.Budget.reserve(g, extra)
		snap, err = c.collect(ctx, g)
		done()
		cancel()
		<-c.sem
	case <-c.ctx.Done():
		err = c.ctx.Err()
	}
	var shared []*snapshot.Snapshot
	if err == nil {
		shared = c.donors(g)
		snap = snap.ShareWith(shared...)
	}
	snap, unlock := c.admitFirst(g, snap, shared, &err)
	g.mu.Lock()
	if err == nil && !g.dead {
		snap.Seq = c.seq.Add(1)
		g.snap, g.lastErr = snap, nil
	} else if err != nil {
		g.lastErr = err
	}
	g.flight = nil
	published := err == nil && !g.dead
	g.mu.Unlock()
	unlock()
	if published && c.o.Metrics != nil {
		c.startMetrics(g, snap)
	}
	if err == nil {
		c.recordCalls(snap.APICalls)
	} else {
		c.o.Logger.Warn("refresh failed", "error", err.Error())
	}
	f.err = err
	close(f.done)
	if errors.Is(err, ErrSessionEnded) {
		c.reap(g)
	}
}

// donors are the snapshots of this cluster that a new snapshot of g may share data with: g's own last one first, since
// most objects do not change between two reads, then the others, the newest first. Every one of them was read by a
// person, with that person's own rights, and ShareWith uses only what is equal to what the new read returned.
func (c *Cache) donors(g *group) []*snapshot.Snapshot {
	c.mu.Lock()
	groups := make([]*group, 0, len(c.groups))
	for _, o := range c.groups {
		groups = append(groups, o)
	}
	c.mu.Unlock()
	var own *snapshot.Snapshot
	var others []*snapshot.Snapshot
	for _, o := range groups {
		o.mu.Lock()
		if o == g {
			own = o.snap
		} else if o.snap != nil && !o.dead {
			others = append(others, o.snap)
		}
		o.mu.Unlock()
	}
	sort.Slice(others, func(i, j int) bool { return others[i].Seq > others[j].Seq })
	if own != nil {
		others = append([]*snapshot.Snapshot{own}, others...)
	}
	return others
}

// admitFirst holds a snapshot that would be the first of its group, and a refresh that makes the snapshots held larger,
// to the pod-wide budget. A refresh that does not grow them is let through. When it is refused, *err is set to
// ErrBusy and the snapshot is dropped, so a refresh that grew too far leaves the snapshot already held in place. The
// returned function releases the budget and is called once the snapshot is published or dropped. The snapshot
// returned is the one to publish. Reads that finish together have shared data with none of each other, so under the
// lock a first snapshot is shared again with what has been published since (shared is what it was shared with), and
// only then measured: a person is refused for memory only when what they hold that nobody else holds does not fit.
func (c *Cache) admitFirst(g *group, snap *snapshot.Snapshot, shared []*snapshot.Snapshot, err *error) (*snapshot.Snapshot, func()) {
	b := c.o.Budget
	if b == nil || *err != nil {
		return snap, func() {}
	}
	g.mu.Lock()
	first := g.snap == nil && !g.dead
	grows := g.snap != nil && !g.dead
	g.mu.Unlock()
	if !first && !grows {
		return snap, func() {}
	}
	b.mu.Lock()
	if now := c.donors(g); !slices.Equal(now, shared) {
		snap = snap.ShareWith(now...)
	}
	if (first && !b.fits(g, snap)) || (grows && !b.fitsGrowth(g, snap)) {
		c.o.Logger.Warn("snapshot refused: the pod-wide snapshot memory limit is reached", "limitBytes", b.perCache*int64(len(b.caches)), "refresh", grows)
		*err = ErrBusy
	}
	return snap, b.mu.Unlock
}

// collect reads the cluster with the credentials of one live session of g. If
// that session ends while the read runs, the read is stopped, its result is
// dropped, and the next session is tried; with none left the read fails. The
// read uses a private copy of the credentials, so the session ending can never
// leave it with half a token.
func (c *Cache) collect(ctx context.Context, g *group) (*snapshot.Snapshot, error) {
	tried := map[*session.Session]bool{}
	for {
		g.mu.Lock()
		var sess *session.Session
		for _, s := range byRecentCheck(g.live()) {
			if !tried[s] {
				sess = s
				break
			}
		}
		g.mu.Unlock()
		if sess == nil {
			return nil, ErrSessionEnded
		}
		tried[sess] = true
		cfg, ok := sess.Credentials()
		if !ok {
			continue
		}
		snap, err := c.readAs(ctx, sess, cfg, g.shared, g.optional)
		session.Wipe(cfg)
		select {
		case <-sess.Done():
			continue
		default:
		}
		if g.shared && err == nil && c.newlyServed(g, snap) {
			c.checkMembers(ctx, g)
		}
		if g.shared && (!sess.FullRead() || sess.OptionalRead() != g.optional) {
			continue // failed a check or was moved while reading: not a member to read for
		}
		if g.shared && err == nil {
			g.mu.Lock()
			g.covered = servedIn(snap)
			g.mu.Unlock()
		}
		return snap, err
	}
}

// servedIn is the ids of the kinds a snapshot holds: the registered kinds the
// cluster served when it was read.
func servedIn(snap *snapshot.Snapshot) map[string]bool {
	out := make(map[string]bool, len(snap.Objects))
	for id := range snap.Objects {
		out[id] = true
	}
	return out
}

// newlyServed says whether snap holds a kind the previous snapshot of g did not.
// Members' full-read checks skip a kind the cluster does not serve, so a kind
// that has just appeared was not part of any member's last check. The first
// snapshot has nothing to compare with; a kind that appeared between a sign-in
// check and the first read is caught by the next periodic check.
func (c *Cache) newlyServed(g *group, snap *snapshot.Snapshot) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.covered == nil {
		return false
	}
	for id := range snap.Objects {
		if !g.covered[id] {
			return true
		}
	}
	return false
}

// checkMembers runs the full-read check again for every live member of g, so a
// member who may not list a newly served kind leaves the shared snapshot before
// it is published to them.
func (c *Cache) checkMembers(ctx context.Context, g *group) {
	g.mu.Lock()
	members := g.live()
	g.mu.Unlock()
	for _, s := range members {
		c.checkNow(ctx, s)
	}
}

func (c *Cache) readAs(ctx context.Context, sess *session.Session, cfg *rest.Config, fullRead, optional bool) (*snapshot.Snapshot, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if fullRead && !optional {
		ctx = collector.WithoutOptional(ctx)
	}
	go func() {
		select {
		case <-sess.Done():
			cancel()
		case <-ctx.Done():
		}
	}()
	snap, err := c.o.Reader.Collect(ctx, cfg, fullRead)
	if snap != nil {
		snap.ClusterName = c.o.ClusterName
	}
	return snap, err
}

func (c *Cache) recordCalls(n int) {
	now := c.o.Now()
	c.callsMu.Lock()
	defer c.callsMu.Unlock()
	c.calls = append(c.calls, callSample{now, n})
	c.trimCallsLocked(now)
}

func (c *Cache) trimCallsLocked(now time.Time) {
	i := 0
	for i < len(c.calls) && now.Sub(c.calls[i].at) >= time.Minute {
		i++
	}
	c.calls = c.calls[i:]
}

// Admit runs the full-read check for credentials that have just signed in. A
// check that fails leaves the user limited.
func (c *Cache) Admit(ctx context.Context, cfg *rest.Config) bool {
	ok, err := c.o.Check(ctx, cfg)
	if err != nil {
		c.o.Logger.Warn("full-read check failed; treating the user as limited", "error", err.Error())
		return false
	}
	return ok
}

// recheck asks the cluster again, once a minute while the user is active,
// whether they may read everything, and fails closed: a no, or any error, moves
// the user to a snapshot of their own at once, and a later yes moves them back.
// A token the cluster rejects (401) ends the session.
func (c *Cache) recheck(ctx context.Context, s *session.Session) {
	if c.o.CheckOptional != nil && s.FullRead() && s.OptionalCheckedAt().IsZero() {
		c.checkOptionalNow(ctx, s) // before the first read, so the user is never put in the wrong shared snapshot
	}
	now := c.o.Now()
	if c.o.Recheck < 0 || now.Sub(s.FullReadCheckedAt()) < c.o.Recheck {
		return
	}
	s.SetFullRead(s.FullRead(), now) // claim this interval so concurrent requests do not all ask
	c.checkNow(ctx, s)
}

// checkNow asks the cluster, with the user's own token, whether they may read
// everything, and records the answer. A no or an error fails closed.
func (c *Cache) checkNow(ctx context.Context, s *session.Session) {
	now := c.o.Now()
	cfg, ok := s.Credentials()
	if !ok {
		return
	}
	defer session.Wipe(cfg)
	allowed, err := c.o.Check(ctx, cfg)
	switch {
	case apierrors.IsUnauthorized(err):
		s.SetFullRead(false, now)
		c.o.Logger.Info("the cluster rejected the user's token; ending the session", "user", s.User.Name)
		if c.o.End != nil {
			c.o.End(s)
		}
	case err != nil:
		s.SetFullRead(false, now)
		c.o.Logger.Warn("full-read check failed; the user reads only their own snapshot until it passes", "error", err.Error())
	default:
		if allowed != s.FullRead() {
			c.o.Logger.Info("full-read right changed", "user", s.User.Name, "full_read", allowed)
		}
		s.SetFullRead(allowed, now)
		if allowed && c.o.CheckOptional != nil {
			c.checkOptionalNow(ctx, s)
		}
	}
}

// checkOptionalNow asks the cluster, with the user's own token, whether they may also list the optional kinds, and
// records the answer. A no or an error fails closed: the user reads in the group that does not read them.
func (c *Cache) checkOptionalNow(ctx context.Context, s *session.Session) {
	now := c.o.Now()
	cfg, ok := s.Credentials()
	if !ok {
		return
	}
	defer session.Wipe(cfg)
	allowed, err := c.o.CheckOptional(ctx, cfg)
	if err != nil {
		c.o.Logger.Warn("the check of the optional kinds failed; the user reads without them until it passes", "error", err.Error())
		allowed = false
	}
	s.SetOptionalRead(allowed, now)
}

func ended(s *session.Session) bool {
	select {
	case <-s.Done():
		return true
	default:
		return false
	}
}

// Peek returns the snapshot the session reads if one is held, and nil if not. It
// never reads the cluster and never waits, so a page that only summarises (the
// list of clusters) cannot be held up by a cluster that is slow.
func (c *Cache) Peek(s *session.Session) *snapshot.Snapshot {
	g := c.lookup(s)
	if g == nil {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.snap
}

// Snapshot returns the session's snapshot: at once if one is held, even if a
// refresh is running or the last one failed; otherwise it waits for the first
// read. It never returns nil without an error, and a session whose right moved
// while it waited is answered from the snapshot it now belongs to, never the
// one it left.
func (c *Cache) Snapshot(ctx context.Context, s *session.Session) (*snapshot.Snapshot, error) {
	c.recheck(ctx, s)
	for range 3 {
		if ended(s) {
			return nil, ErrSessionEnded
		}
		g := c.attach(s)
		g.mu.Lock()
		snap := g.snap
		var f *flight
		if snap == nil {
			g.mu.Unlock()
			if c.o.Budget.full() {
				return nil, ErrBusy
			}
			g.mu.Lock()
			snap = g.snap
		}
		if snap == nil {
			f = c.startLocked(g)
		}
		g.mu.Unlock()
		if f != nil {
			c.misses.Add(1)
			select {
			case <-f.done:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			g.mu.Lock()
			snap = g.snap
			g.mu.Unlock()
		} else {
			c.hits.Add(1)
		}
		if key, _ := keyFor(s); key != g.key {
			continue // moved between the two kinds of snapshot meanwhile
		}
		if snap != nil {
			if c.o.Metrics != nil {
				snap = c.metricsView(g, s, snap)
			}
			return snap, nil
		}
		if f.err != nil && (!errors.Is(f.err, ErrSessionEnded) || ended(s)) {
			return nil, f.err
		}
	}
	return nil, ErrNotReady
}

// Refresh starts a refresh of the session's snapshot, or joins one already
// running, and returns when the new data is ready. A failed refresh leaves the
// last snapshot in place and returns the error.
func (c *Cache) Refresh(ctx context.Context, s *session.Session) error {
	c.recheck(ctx, s)
	for range 2 {
		if ended(s) {
			return ErrSessionEnded
		}
		g := c.attach(s)
		g.mu.Lock()
		f := c.startLocked(g)
		g.mu.Unlock()
		select {
		case <-f.done:
		case <-ctx.Done():
			return ctx.Err()
		}
		if errors.Is(f.err, ErrSessionEnded) && !ended(s) {
			continue // the session moved to another snapshot while the read ran
		}
		return f.err
	}
	return ErrNotReady
}

// Status describes the session's snapshot.
type Status struct {
	// State is "loading" (nothing read yet), "idle", "refreshing" (a snapshot is
	// held and a newer one is being read) or "failed" (nothing read and the last
	// attempt failed).
	State    string
	TakenAt  time.Time // zero while loading
	Age      time.Duration
	Interval time.Duration
	Shared   bool
	// Stale is set when the last refresh failed and the snapshot is older than it
	// should be. Error is a plain sentence, never raw error text.
	Stale   bool
	Error   string
	Scope   snapshot.Scope
	Missing []string
	// Metrics is what the header shows about Prometheus; nil when metrics are not
	// read or nothing has been read yet.
	Metrics *metrics.Status
}

// Status reports the state of the snapshot the session reads.
func (c *Cache) Status(s *session.Session) Status {
	st := Status{State: "loading", Interval: c.o.Interval}
	g := c.lookup(s)
	if g == nil {
		return st
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	st.Shared = g.shared
	st.Metrics = g.ind.Current()
	if ind := c.ownIndicatorWithoutRight(s); ind != nil && g.shared {
		st.Metrics = ind.Current()
	}
	if snap := g.snap; snap != nil {
		st.TakenAt, st.Age = snap.TakenAt, c.o.Now().Sub(snap.TakenAt)
		st.Scope, st.Missing = snap.Scope, snap.Missing
		st.State = "idle"
		if g.flight != nil {
			st.State = "refreshing"
		}
		if g.lastErr != nil {
			st.Stale = true
		}
	} else if g.flight == nil && g.lastErr != nil {
		st.State = "failed"
	}
	if g.lastErr != nil {
		st.Error = "VirtLens could not read the cluster just now. The reason is in the server log."
	}
	return st
}

// Footprint is what VirtLens costs the cluster and the machine it runs on.
type Footprint struct {
	APICallsPerMinute int
	CacheHits         int64
	CacheMisses       int64
	MemoryBytes       uint64
	Snapshots         int
	// MetricsReads counts the metrics samples read and published, and
	// MemberSamples the members of shared snapshots holding a sample of their own.
	MetricsReads  int64
	MemberSamples int
	// UsageReads counts the usage samples read over several days.
	UsageReads int64
	// HistoryEntries counts the VM history reads held.
	HistoryEntries int
}

// Footprint reports the cost of running VirtLens, across every snapshot.
func (c *Cache) Footprint() Footprint {
	fp := Footprint{CacheHits: c.hits.Load(), CacheMisses: c.misses.Load(), MetricsReads: c.metricsReads.Load(), UsageReads: c.usageReads.Load()}
	c.histMu.Lock()
	fp.HistoryEntries = len(c.hist)
	c.histMu.Unlock()
	c.ownMu.Lock()
	for _, m := range c.own {
		if m.view != nil {
			fp.MemberSamples++
		}
	}
	c.ownMu.Unlock()
	c.callsMu.Lock()
	c.trimCallsLocked(c.o.Now())
	for _, s := range c.calls {
		fp.APICallsPerMinute += s.n
	}
	c.callsMu.Unlock()
	c.mu.Lock()
	for _, g := range c.groups {
		g.mu.Lock()
		if g.snap != nil {
			fp.Snapshots++
		}
		g.mu.Unlock()
	}
	c.mu.Unlock()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	fp.MemoryBytes = m.HeapAlloc
	return fp
}

// memberMetrics is what the cache knows about one member of a shared snapshot's
// metrics: whether they hold the right to read cluster-wide metrics, and the
// sample they were read when they do not.
type memberMetrics struct {
	checkedFor uint64 // the snapshot (Seq) the right was last asked for
	known, can bool
	checking   chan struct{} // closed when the check for checkedFor has an answer
	readFor    uint64        // the snapshot a read of their own sample was started for
	view       *snapshot.Snapshot
	viewFor    uint64
	ind        metrics.Indicator
}

// ownIndicatorWithoutRight returns the member's own metrics indicator when the
// check has answered that they lack the right, and nil otherwise. The flags are
// read under ownMu, where checkMember writes them.
func (c *Cache) ownIndicatorWithoutRight(s *session.Session) *metrics.Indicator {
	c.ownMu.Lock()
	defer c.ownMu.Unlock()
	if m := c.own[s]; m != nil && m.known && !m.can {
		return &m.ind
	}
	return nil
}

// memberLocked returns the member's entry, making it and freeing the entries of
// sessions that have ended. The caller holds ownMu.
func (c *Cache) memberLocked(s *session.Session) *memberMetrics {
	m := c.own[s]
	if m == nil {
		m = &memberMetrics{}
		c.own[s] = m
	}
	return m
}

func (c *Cache) sweepMembers() {
	c.ownMu.Lock()
	defer c.ownMu.Unlock()
	for s := range c.own {
		if ended(s) {
			delete(c.own, s)
		}
	}
}

// metricsView is the snapshot as the session may see its metrics. It never
// waits for Prometheus or the cluster: what is not there yet is "loading", and a
// background read is started if none is running.
func (c *Cache) metricsView(g *group, s *session.Session, snap *snapshot.Snapshot) *snapshot.Snapshot {
	if !g.shared {
		if snap.Metrics == nil {
			return snap.WithMetrics(metrics.NewLoading())
		}
		return snap
	}
	// The full-read check covers Kubernetes kinds, not metrics, so a sample read
	// with the right to read cluster-wide metrics is shown only to a member who
	// holds that right too; everyone else sees a sample read with their own token.
	c.ownMu.Lock()
	m := c.memberLocked(s)
	holder := m.checkedFor == snap.Seq && m.known && m.can
	view := m.view
	viewFor := m.viewFor
	c.ownMu.Unlock()
	switch {
	case holder && snap.Metrics != nil:
		// Only a right-holder's read is published on the group's snapshot, so
		// whatever it says is shown, also a read that ran out or was refused:
		// those samples are not marked cluster-wide, and waiting for one that is
		// would show "loading" for ever.
		return snap
	case view != nil && viewFor == snap.Seq:
		return view
	}
	c.ensureMember(g, s, snap)
	return snap.WithMetrics(metrics.NewLoading())
}

// checkMember asks, once for each snapshot, whether the member may read
// cluster-wide metrics, with their own token. A check that fails is a no.
func (c *Cache) checkMember(s *session.Session, snap *snapshot.Snapshot) bool {
	c.ownMu.Lock()
	m := c.memberLocked(s)
	if m.checkedFor == snap.Seq {
		done := m.checking
		c.ownMu.Unlock()
		<-done // another caller is asking, or has asked
		c.ownMu.Lock()
		defer c.ownMu.Unlock()
		return m.can
	}
	m.checkedFor = snap.Seq
	done := make(chan struct{})
	m.checking = done
	c.ownMu.Unlock()
	can := false
	if cfg, ok := s.Credentials(); ok {
		ctx, cancel := context.WithTimeout(c.ctx, c.o.MetricsTimeout)
		can = c.o.Metrics.CanReadCluster(ctx, cfg)
		cancel()
		session.Wipe(cfg)
	}
	c.ownMu.Lock()
	m.can, m.known = can, true
	c.ownMu.Unlock()
	close(done)
	return can
}

// sampleAs reads a sample with one session's credentials, inside the metrics
// limits: the metrics semaphore and the deadline. A read that runs out is shown
// as unreachable.
func (c *Cache) sampleAs(s *session.Session, snap *snapshot.Snapshot) *metrics.Sample {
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
	ctx, cancel := context.WithTimeout(c.ctx, c.o.MetricsTimeout)
	defer cancel()
	go func() {
		select {
		case <-s.Done():
			cancel()
		case <-ctx.Done():
		}
	}()
	sample := c.o.Metrics.Sample(ctx, cfg, snap)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return metrics.NewUnreachable("Prometheus did not answer within " + c.o.MetricsTimeout.String() + ".")
	}
	return sample
}

// readMember reads a member's own sample, once for each snapshot.
func (c *Cache) readMember(s *session.Session, snap *snapshot.Snapshot) {
	c.ownMu.Lock()
	m := c.memberLocked(s)
	if m.readFor == snap.Seq {
		c.ownMu.Unlock()
		return
	}
	m.readFor = snap.Seq
	c.ownMu.Unlock()
	sample := c.sampleAs(s, snap)
	view := snap.WithMetrics(sample)
	m.ind.Observe(sample)
	c.ownMu.Lock()
	m.view, m.viewFor = view, snap.Seq
	c.ownMu.Unlock()
	c.metricsReads.Add(1)
}

// ensureMember starts, in the background, what a member needs to see metrics for
// this snapshot: their right asked, then their own read if they lack it.
func (c *Cache) ensureMember(g *group, s *session.Session, snap *snapshot.Snapshot) {
	c.ownMu.Lock()
	started := c.memberLocked(s).checkedFor == snap.Seq
	c.ownMu.Unlock()
	if started {
		return
	}
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		if c.checkMember(s, snap) {
			g.mu.Lock()
			missing := g.snap != nil && g.snap.Seq == snap.Seq && g.snap.Metrics == nil && !g.mrunning
			g.mu.Unlock()
			if missing {
				c.startMetrics(g, snap)
			}
			return
		}
		c.readMember(s, snap)
	}()
}

// startMetrics reads the metrics of the group's newest snapshot in the
// background: one read at a time for the group, and the newest snapshot wins.
func (c *Cache) startMetrics(g *group, snap *snapshot.Snapshot) {
	g.mu.Lock()
	g.mwant = snap
	if g.mrunning {
		g.mu.Unlock()
		return
	}
	g.mrunning = true
	g.mu.Unlock()
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		for {
			g.mu.Lock()
			want := g.mwant
			g.mwant = nil
			if want == nil || g.dead {
				g.mrunning = false
				g.mu.Unlock()
				return
			}
			g.mu.Unlock()
			c.readGroupMetrics(g, want)
		}
	}()
}

func (c *Cache) readGroupMetrics(g *group, snap *snapshot.Snapshot) {
	c.sweepMembers()
	g.mu.Lock()
	live := byRecentCheck(g.live())
	g.mu.Unlock()
	if len(live) == 0 {
		return
	}
	if !g.shared {
		c.publishMetrics(g, snap, c.sampleAs(live[0], snap))
		return
	}
	var wg sync.WaitGroup
	can := make([]bool, len(live))
	for i, s := range live {
		wg.Add(1)
		go func() { defer wg.Done(); can[i] = c.checkMember(s, snap) }()
	}
	wg.Wait()
	var holder *session.Session
	for i, s := range live {
		if can[i] && holder == nil {
			holder = s
		}
		if !can[i] {
			wg.Add(1)
			go func() { defer wg.Done(); c.readMember(s, snap) }()
		}
	}
	if holder != nil {
		c.publishMetrics(g, snap, c.sampleAs(holder, snap))
	}
	wg.Wait()
}

// publishMetrics puts the group's sample on its snapshot, if that is still the
// snapshot the sample was read for.
func (c *Cache) publishMetrics(g *group, snap *snapshot.Snapshot, sample *metrics.Sample) {
	g.mu.Lock()
	if !g.dead && g.snap != nil && g.snap.Seq == snap.Seq {
		g.snap = g.snap.WithMetrics(sample)
		g.ind.Observe(sample)
	}
	g.mu.Unlock()
	c.metricsReads.Add(1)
}
