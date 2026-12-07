package checkups_test

import (
	"context"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/checkups"
)

// An allow-list is a second wall behind the deny-list of platform names: when set, only its namespaces can run a
// checkup, whatever the caller can read.
func TestWithAnAllowListOnlyItsNamespacesCanRunACheckupAndTheAnswerIsTheSameForEveryOther(t *testing.T) {
	in := teamA()
	in.Namespaces = checkups.Names{Read: true, All: true}
	in.NADs = names(true, "team-a/blue", "team-b/blue", "team-zz/blue")
	in.Allowed = []string{"team-a", "team-c"}
	r := fullLatency()
	if p, ps := checkups.NewPlan(r, in, checkups.DefaultImages()); p == nil {
		t.Fatalf("an allowed namespace: %s", problemsOf(ps))
	}
	answer := func(ns string) string {
		r := fullLatency()
		r.Namespace = ns
		p, ps := checkups.NewPlan(r, in, checkups.DefaultImages())
		if p != nil {
			t.Fatalf("%s was accepted", ns)
		}
		return strings.ReplaceAll(problemsOf(ps), ns, "X")
	}
	if a, b := answer("team-b"), answer("team-zz"); a != b || !strings.Contains(a, "namespace:") || !strings.Contains(a, "limited to") {
		t.Errorf("%q vs %q", a, b)
	}
	in.Allowed = nil
	if p, _ := checkups.NewPlan(func() checkups.Request { r := fullLatency(); r.Namespace = "team-b"; return r }(), in, checkups.DefaultImages()); p == nil {
		t.Error("no allow-list means no limit")
	}
}

func TestTheRunnerHoldsToItsAllowListWhateverPlanItIsGiven(t *testing.T) {
	e := newRunEnv(t, func(o *checkups.RunnerOptions) { o.Namespaces = []string{"team-c"} })
	e.rbacFor("team-a", checkups.NetworkLatency)
	_, err := e.runner.Start(context.Background(), e.cfg(t, "tok-alice"), "alice", latencyPlan(t, "team-a"))
	if r := refusal(t, err); r.Code != checkups.CodeInvalid {
		t.Errorf("%+v", r)
	}
	if _, err := e.runner.Delete(context.Background(), e.cfg(t, "tok-alice"), "alice", "team-a", "aaaaaaaaaa"); err == nil {
		t.Error("a delete outside the allow-list")
	}
	if n := len(e.cluster.Calls()); n != 0 {
		t.Errorf("%d requests were made", n)
	}
	if got := e.runner.Namespaces(); len(got) != 1 || got[0] != "team-c" {
		t.Errorf("%v", got)
	}
}

func TestARunnerWithAnAllowListThatIsNotNamespacesIsRefusedAtConstruction(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("a runner with kube-system in its allow-list was built")
		}
	}()
	checkups.NewRunner(checkups.RunnerOptions{Namespaces: []string{"kube-system"}})
}
