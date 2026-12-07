package checkups_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/checkups"
	"github.com/neil1taylor/virtlens/internal/testcluster"
)

var complete = map[string]any{"conditions": []any{map[string]any{"type": "Complete", "status": "True"}}}

// A finished run must not hold a place until its deadline: with a cap of one, a user who has run in one namespace and
// finished can run in another.
func TestAFinishedRunGivesBackItsPlaceAtOnce(t *testing.T) {
	e := newRunEnv(t, func(o *checkups.RunnerOptions) { o.MaxActive = 1 })
	for _, ns := range []string{"team-a", "team-c"} {
		e.rbacFor(ns, checkups.NetworkLatency)
	}
	first, err := e.runner.Start(context.Background(), e.cfg(t, "tok-alice"), "alice", latencyPlan(t, "team-a"))
	if err != nil {
		t.Fatal(err)
	}
	e.cluster.SetJobStatus("team-a", first.Job, complete)
	if _, err := e.runner.Start(context.Background(), e.cfg(t, "tok-alice"), "alice", latencyPlan(t, "team-c")); err != nil {
		t.Errorf("the first run finished and still holds its place: %v", err)
	}
}

func TestARunThatIsStillGoingKeepsItsPlaceAndTheMessageSaysHowManyAreGoing(t *testing.T) {
	e := newRunEnv(t, func(o *checkups.RunnerOptions) { o.MaxActive = 1 })
	for _, ns := range []string{"team-a", "team-c"} {
		e.rbacFor(ns, checkups.NetworkLatency)
	}
	if _, err := e.runner.Start(context.Background(), e.cfg(t, "tok-alice"), "alice", latencyPlan(t, "team-a")); err != nil {
		t.Fatal(err)
	}
	_, err := e.runner.Start(context.Background(), e.cfg(t, "tok-alice"), "alice", latencyPlan(t, "team-c"))
	r := refusal(t, err)
	if r.Code != checkups.CodeLimit || !strings.Contains(r.Message, "already running 1 checkup of the 1") {
		t.Errorf("%+v", r)
	}
}

// What cannot be seen is not taken to be finished: a user who may not list Jobs in the namespace of a run cannot free its place.
func TestAPlaceHeldInANamespaceTheCallerCannotListIsNotFreedByThem(t *testing.T) {
	e := newRunEnv(t, func(o *checkups.RunnerOptions) { o.MaxActive = 1 })
	e.cluster.AddUser("tok-carol", testcluster.User{Name: "carol", Namespaces: []string{"team-c"}, Create: []string{"team-c"}})
	e.rbacFor("team-a", checkups.NetworkLatency)
	e.rbacFor("team-c", checkups.NetworkLatency)
	first, err := e.runner.Start(context.Background(), e.cfg(t, "tok-alice"), "alice", latencyPlan(t, "team-a"))
	if err != nil {
		t.Fatal(err)
	}
	e.cluster.SetJobStatus("team-a", first.Job, complete)
	_, err = e.runner.Start(context.Background(), e.cfg(t, "tok-carol"), "carol", latencyPlan(t, "team-c"))
	if r := refusal(t, err); r.Code != checkups.CodeLimit {
		t.Errorf("%+v", r)
	}
}

// A reservation made a moment ago, whose Job is not made yet, is not "nothing running".
func TestAReservationWhoseJobIsNotThereYetIsNotFreed(t *testing.T) {
	l := checkups.NewLimits(1, func() time.Time { return now })
	if err := l.Reserve("a", "r1", now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	held := l.Held()
	if len(held) != 1 || held[0].Namespace != "a" || held[0].RunID != "r1" || !held[0].Since.Equal(now) {
		t.Errorf("%+v", held)
	}
}
