package httpapi_test

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/snapcache"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// memoryOf is the "snapshotMemory" block of a cluster's status.
type memoryOf struct {
	EstimatedBytes *int64 `json:"estimatedBytes"`
	LimitBytes     *int64 `json:"limitBytes"`
	Snapshots      int    `json:"snapshots"`
	ErrorPercent   int    `json:"errorPercent"`
	Reason         string `json:"reason"`
}

func (e *mEnv) memory(t *testing.T, cluster string, s signedIn) memoryOf {
	t.Helper()
	r := e.get(t, "/api/v1/status?cluster="+cluster, s)
	if r.StatusCode != 200 {
		t.Fatalf("status of %s: %d %s", cluster, r.StatusCode, r.Body)
	}
	return decode[struct {
		SnapshotMemory memoryOf `json:"snapshotMemory"`
	}](t, r).SnapshotMemory
}

// load makes the user's snapshot exist, as opening any page does.
func (e *mEnv) load(t *testing.T, cluster string, s signedIn) {
	t.Helper()
	if r := e.get(t, "/api/v1/tables/vms?cluster="+cluster, s); r.StatusCode != 200 {
		t.Fatalf("read %s: %d %s", cluster, r.StatusCode, r.Body)
	}
}

func (e *mEnv) logout(t *testing.T, cluster string, s signedIn) {
	t.Helper()
	if r := e.do(t, "POST", "/api/v1/logout?cluster="+cluster, nil, withCookies(s.cookie), withCSRF(s.csrf)); r.StatusCode != 204 {
		t.Fatalf("logout of %s: %d", cluster, r.StatusCode)
	}
}

func (e *mEnv) cacheOf(name string) *snapcache.Cache {
	for _, c := range e.cfg.Clusters {
		if c.Name == name {
			return c.Cache
		}
	}
	return nil
}

func TestStatusReportsWhatEachClustersSnapshotsHoldAsAnEstimateWithItsBound(t *testing.T) {
	e := newStartedMEnv(t, func(o *mOpts) { o.maxSnapshotBytes = 64 << 20 })
	a, b := e.signIn(t, "a", "tok-a-admin"), e.signIn(t, "b", "tok-b-admin")
	if m := e.memory(t, "a", a); m.EstimatedBytes == nil || *m.EstimatedBytes != 0 || m.Snapshots != 0 {
		t.Errorf("nothing read yet is a measured zero: %+v", m)
	}
	e.load(t, "a", a)
	ma, mb := e.memory(t, "a", a), e.memory(t, "b", b)
	if ma.EstimatedBytes == nil || *ma.EstimatedBytes <= 0 || ma.Snapshots != 1 {
		t.Errorf("cluster a holds a snapshot and says how large: %+v", ma)
	}
	if mb.EstimatedBytes == nil || *mb.EstimatedBytes != 0 || mb.Snapshots != 0 {
		t.Errorf("cluster b read nothing: its memory is its own, not a's: %+v", mb)
	}
	if ma.LimitBytes == nil || *ma.LimitBytes != 64<<20 || ma.ErrorPercent != snapshot.ApproxBytesErrorPercent {
		t.Errorf("the limit and the error bound of the estimate are stated: %+v", ma)
	}
}

func TestASignInPastAClusterMemoryLimitIsRefusedAndSaysWhichLimitAndWhatToDo(t *testing.T) {
	e := newStartedMEnv(t, func(o *mOpts) { o.maxSnapshotBytes = 1 })
	alice := e.signIn(t, "a", "tok-alice-a") // an empty cluster has room for the first person
	e.load(t, "a", alice)

	r := e.login(t, map[string]string{"cluster": "a", "token": "tok-bob-a"})
	if r.StatusCode != 429 || r.Header.Get("Retry-After") == "" {
		t.Fatalf("a second sign-in with the snapshots over the limit: %d %s", r.StatusCode, r.Body)
	}
	msg, _ := r.json(t)["error"].(string)
	for _, want := range []string{"cluster a", "memory", "--max-snapshot-memory", "sign out", "administrator"} {
		if !strings.Contains(msg, want) {
			t.Errorf("the refusal should mention %q: %s", want, msg)
		}
	}
	if strings.Contains(msg, "too many people") {
		t.Errorf("this is the memory limit, not the session count: %s", msg)
	}

	// Existing sessions are unaffected, and so is every other cluster.
	e.load(t, "a", alice)
	if r := e.get(t, "/api/v1/status?cluster=a", alice); r.StatusCode != 200 {
		t.Errorf("alice's session must carry on: %d", r.StatusCode)
	}
	if r := e.login(t, map[string]string{"cluster": "b", "token": "tok-b-admin"}); r.StatusCode != 200 {
		t.Errorf("cluster b holds nothing and has room: %d %s", r.StatusCode, r.Body)
	}

	// When the snapshot is released the next person can sign in.
	e.logout(t, "a", alice)
	if r := e.login(t, map[string]string{"cluster": "a", "token": "tok-bob-a"}); r.StatusCode != 200 {
		t.Errorf("after alice signs out: %d %s", r.StatusCode, r.Body)
	}
}

func TestAFullReadUserJoinsTheSnapshotAlreadyHeldEvenAtTheLimit(t *testing.T) {
	e := newStartedMEnv(t, func(o *mOpts) { o.maxSnapshotBytes = 1 })
	admin := e.signIn(t, "a", "tok-a-admin")
	e.load(t, "a", admin)
	if r := e.login(t, map[string]string{"cluster": "a", "token": "tok-bob-a"}); r.StatusCode != 200 {
		t.Errorf("bob can read everything, so he shares the snapshot held and adds none: %d %s", r.StatusCode, r.Body)
	}
}

func TestSigningInAndOutOverAndOverReturnsTheBytesToBaseline(t *testing.T) {
	e := newStartedMEnv(t, func(o *mOpts) { o.maxSnapshotBytes = 64 << 20 })
	cache := e.cacheOf("a")
	baseline := cache.Memory()
	if !baseline.Known || baseline.Bytes != 0 {
		t.Fatalf("baseline: %+v", baseline)
	}
	for i := range 15 {
		admin, alice := e.signIn(t, "a", "tok-a-admin"), e.signIn(t, "a", "tok-alice-a")
		e.load(t, "a", admin)
		e.load(t, "a", alice)
		if m := cache.Memory(); m.Bytes <= 0 || m.Snapshots != 2 {
			t.Fatalf("round %d: two snapshots should be counted while two people are in: %+v", i, m)
		}
		e.logout(t, "a", alice)
		e.logout(t, "a", admin)
		e.clock.Advance(time.Minute) // sign-in is rate limited by the minute
		if m := cache.Memory(); m != baseline {
			t.Fatalf("round %d: after both sign out the memory is %+v, baseline %+v", i, m, baseline)
		}
	}
	if m := e.memory(t, "a", e.signIn(t, "a", "tok-a-admin")); m.EstimatedBytes == nil || *m.EstimatedBytes != 0 {
		t.Errorf("a person who has just signed in and read nothing sees baseline: %+v", m)
	}
}

func TestSessionsThatExpireReleaseTheirSnapshotToo(t *testing.T) {
	e := newStartedMEnv(t, nil)
	e.load(t, "a", e.signIn(t, "a", "tok-alice-a"))
	e.clock.Advance(2 * time.Hour)
	e.store.Sweep() // what the janitor does on its interval
	if m := e.cacheOf("a").Memory(); m.Snapshots != 0 || m.Bytes != 0 {
		t.Errorf("an idle session that expired must give its snapshot back: %+v", m)
	}
}

// unsizable makes the snapshots a cache reads hold a value no size can be taken of.
type unsizable struct{ inner snapcache.Reader }

func (u unsizable) Collect(ctx context.Context, cfg *rest.Config, fullRead bool) (*snapshot.Snapshot, error) {
	snap, err := u.inner.Collect(ctx, cfg, fullRead)
	if snap != nil {
		snap.Objects["odd"] = []snapshot.Object{{"x": func() {}}}
	}
	return snap, err
}

func TestAMemoryThatCannotBeMeasuredIsNotKnownAndDoesNotRefuseAnyone(t *testing.T) {
	e := newMEnv(t, func(o *mOpts) { o.maxSnapshotBytes = 1 })
	reader := unsizable{collector.New(collector.Options{Now: e.clock.Now})}
	cache := snapcache.New(snapcache.Options{Reader: reader, Check: func(context.Context, *rest.Config) (bool, error) { return false, nil },
		Interval: time.Hour, Timeout: 10 * time.Second, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: e.clock.Now, ClusterName: "a"})
	t.Cleanup(cache.Close)
	e.cfg.Clusters[0].Cache = cache
	e.start(t)
	alice := e.signIn(t, "a", "tok-alice-a")
	e.load(t, "a", alice)
	m := e.memory(t, "a", alice)
	if m.EstimatedBytes != nil || m.Reason == "" {
		t.Errorf("a size that cannot be taken is null with a reason, never 0: %+v", m)
	}
	if m.LimitBytes == nil || *m.LimitBytes != 1 {
		t.Errorf("the limit is still stated: %+v", m)
	}
	if r := e.login(t, map[string]string{"cluster": "a", "token": "tok-bob-a"}); r.StatusCode != 200 {
		t.Errorf("a limit that cannot be checked refuses nobody: %d %s", r.StatusCode, r.Body)
	}
	if !strings.Contains(e.logs.String(), "memory limit not checked") {
		t.Errorf("the administrator is told in the log that the limit could not be checked:\n%s", e.logs.String())
	}
}
