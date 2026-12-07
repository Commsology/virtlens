package checkups_test

import (
	"bytes"
	"context"
	"encoding/pem"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/access"
	"github.com/neil1taylor/virtlens/internal/checkups"
	"github.com/neil1taylor/virtlens/internal/testcluster"
)

type runEnv struct {
	cluster *testcluster.Cluster
	runner  *checkups.Runner
	logs    *bytes.Buffer
	clock   *fakeClock
	next    int
}

func newRunEnv(t *testing.T, tune func(*checkups.RunnerOptions)) *runEnv {
	t.Helper()
	e := &runEnv{cluster: testcluster.New(t), logs: &bytes.Buffer{}, clock: &fakeClock{now: now}}
	e.cluster.AllowCheckupWrites()
	e.cluster.AddUser("tok-alice", testcluster.User{Name: "alice", Namespaces: []string{"team-a", "team-c"}, Create: []string{"team-a", "team-c"}, ListNamespaces: true})
	e.cluster.AddUser("tok-viewer", testcluster.User{Name: "vera", Namespaces: []string{"team-a"}, ListNamespaces: true})
	opts := checkups.RunnerOptions{
		Images: checkups.DefaultImages(), Log: slog.New(slog.NewTextHandler(e.logs, nil)), Now: e.clock.Now, MaxActive: 4,
		NewRunID: func() string {
			e.next++
			return []string{"", "0a1b2c3d4e", "1b2c3d4e5f", "2c3d4e5f6a", "3d4e5f6a7b", "4e5f6a7b8c"}[e.next]
		},
	}
	if tune != nil {
		tune(&opts)
	}
	e.runner = checkups.NewRunner(opts)
	return e
}

func (e *runEnv) cfg(t *testing.T, token string) *rest.Config {
	t.Helper()
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: e.cluster.Certificate().Raw})
	cfg, _, err := access.TokenConfig(e.cluster.URL, token, ca)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// rbac gives the namespace what the latency checkup needs.
func (e *runEnv) rbacFor(ns string, kind checkups.Kind) {
	add := func(res, name string) {
		e.cluster.Add(res, ns, name, map[string]any{"metadata": map[string]any{}})
	}
	switch kind {
	case checkups.NetworkLatency:
		add("serviceaccounts", "vm-latency-checkup-sa")
		add("roles", "kubevirt-vm-latency-checker")
		add("roles", "kiagnose-configmap-access")
		add("rolebindings", "kubevirt-vm-latency-checker")
		add("rolebindings", "kiagnose-configmap-access")
	case checkups.Storage:
		add("serviceaccounts", "storage-checkup-sa")
		add("roles", "storage-checkup-role")
		add("rolebindings", "storage-checkup-role")
	}
}

func (e *runEnv) writes() []string {
	var out []string
	for _, c := range e.cluster.Calls() {
		if c.Method != http.MethodGet {
			out = append(out, c.Method+" "+c.Path)
		}
	}
	return out
}

func latencyPlan(t *testing.T, ns string) *checkups.Plan {
	t.Helper()
	in := teamA()
	in.Namespaces = checkups.Names{Read: true, All: true}
	in.NADs = names(true, ns+"/blue")
	r := fullLatency()
	r.Namespace = ns
	p, ps := checkups.NewPlan(r, in, checkups.DefaultImages())
	if p == nil {
		t.Fatal(problemsOf(ps))
	}
	return p
}

func refusal(t *testing.T, err error) *checkups.Refusal {
	t.Helper()
	var r *checkups.Refusal
	if !errors.As(err, &r) {
		t.Fatalf("want a refusal, got %v", err)
	}
	return r
}

func TestThePermissionsOfANamespaceAreReadWithTheUsersTokenAndEachMissingObjectIsNamed(t *testing.T) {
	e := newRunEnv(t, nil)
	e.cluster.Add("serviceaccounts", "team-a", "vm-latency-checkup-sa", map[string]any{"metadata": map[string]any{}})
	e.cluster.Add("roles", "team-a", "kubevirt-vm-latency-checker", map[string]any{"metadata": map[string]any{}})
	got, err := e.runner.Permissions(context.Background(), e.cfg(t, "tok-alice"), checkups.NetworkLatency, "team-a")
	if err != nil {
		t.Fatal(err)
	}
	state := map[string]string{}
	for _, o := range got.Objects {
		state[o.Kind+"/"+o.Name] = o.State
	}
	want := map[string]string{
		"ServiceAccount/vm-latency-checkup-sa": "present", "Role/kubevirt-vm-latency-checker": "present", "Role/kiagnose-configmap-access": "missing",
		"RoleBinding/kubevirt-vm-latency-checker": "missing", "RoleBinding/kiagnose-configmap-access": "missing",
	}
	for k, v := range want {
		if state[k] != v {
			t.Errorf("%s is %q, want %q", k, state[k], v)
		}
	}
	if got.AllPresent || !got.AnyMissing || !strings.Contains(got.YAML, "kind: RoleBinding") {
		t.Errorf("%+v", got)
	}
	for _, c := range e.cluster.Calls() {
		if c.Token != "tok-alice" || c.Method != http.MethodGet {
			t.Errorf("call %+v", c)
		}
	}
}

func TestAnObjectTheUserMayNotReadIsNotKnownAndDoesNotStopTheRun(t *testing.T) {
	e := newRunEnv(t, nil)
	e.rbacFor("team-a", checkups.NetworkLatency)
	e.cluster.AddUser("tok-nolist", testcluster.User{Name: "nora", Namespaces: []string{"team-a"}, Create: []string{"team-a"}, Forbidden: []string{"roles", "rolebindings"}})
	got, err := e.runner.Permissions(context.Background(), e.cfg(t, "tok-nolist"), checkups.NetworkLatency, "team-a")
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range got.Objects {
		if o.Kind == "ServiceAccount" && o.State != "present" || o.Kind != "ServiceAccount" && o.State != "not known" {
			t.Errorf("%+v", o)
		}
	}
	if got.AnyMissing {
		t.Errorf("an object nobody could look for is not missing: %+v", got)
	}
	if _, err := e.runner.Start(context.Background(), e.cfg(t, "tok-nolist"), "nora", latencyPlan(t, "team-a")); err != nil {
		t.Errorf("start: %v", err)
	}
}

func TestStartMakesTheConfigMapAndTheJobWithTheCallersTokenAndNothingElse(t *testing.T) {
	e := newRunEnv(t, nil)
	e.rbacFor("team-a", checkups.NetworkLatency)
	started, err := e.runner.Start(context.Background(), e.cfg(t, "tok-alice"), "alice", latencyPlan(t, "team-a"))
	if err != nil {
		t.Fatal(err)
	}
	if started.RunID != "0a1b2c3d4e" || started.ConfigMap != "virtlens-latency-0a1b2c3d4e" || started.Job != "virtlens-latency-0a1b2c3d4e" || started.Namespace != "team-a" {
		t.Errorf("%+v", started)
	}
	if got := e.writes(); !slices.Equal(got, []string{"POST /api/v1/namespaces/team-a/configmaps", "POST /apis/batch/v1/namespaces/team-a/jobs"}) {
		t.Errorf("writes %v", got)
	}
	for _, c := range e.cluster.Calls() {
		if c.Token != "tok-alice" {
			t.Errorf("a call with another token: %+v", c)
		}
	}
	if v := e.cluster.Violations(); len(v) != 0 {
		t.Errorf("violations %v", v)
	}
}

func TestStartMakesNothingWhenTheServiceAccountOrARoleIsMissingAndShowsTheYAMLToApply(t *testing.T) {
	e := newRunEnv(t, nil)
	e.cluster.Add("serviceaccounts", "team-a", "vm-latency-checkup-sa", map[string]any{"metadata": map[string]any{}})
	_, err := e.runner.Start(context.Background(), e.cfg(t, "tok-alice"), "alice", latencyPlan(t, "team-a"))
	r := refusal(t, err)
	if r.Code != checkups.CodePermissions || !strings.Contains(r.YAML, "kind: Role") || !strings.Contains(r.Message, "kubevirt-vm-latency-checker") {
		t.Errorf("%+v", r)
	}
	if w := e.writes(); len(w) != 0 {
		t.Errorf("writes %v", w)
	}
}

func TestStartNeverMakesAServiceAccountARoleOrABinding(t *testing.T) {
	e := newRunEnv(t, nil)
	_, _ = e.runner.Start(context.Background(), e.cfg(t, "tok-alice"), "alice", latencyPlan(t, "team-a"))
	e.rbacFor("team-a", checkups.NetworkLatency)
	_, _ = e.runner.Start(context.Background(), e.cfg(t, "tok-alice"), "alice", latencyPlan(t, "team-a"))
	for _, w := range e.writes() {
		if !strings.HasSuffix(w, "/configmaps") && !strings.HasSuffix(w, "/jobs") {
			t.Errorf("a write that is not a ConfigMap or a Job: %s", w)
		}
	}
}

func TestAUserWhoMayNotCreateIsRefusedByTheClusterAndNothingIsLeftBehind(t *testing.T) {
	e := newRunEnv(t, nil)
	e.rbacFor("team-a", checkups.NetworkLatency)
	_, err := e.runner.Start(context.Background(), e.cfg(t, "tok-viewer"), "vera", latencyPlan(t, "team-a"))
	if r := refusal(t, err); r.Code != checkups.CodeForbidden || !strings.Contains(r.Message, "vera") && !strings.Contains(r.Message, "cannot create") {
		t.Errorf("%+v", r)
	}
	if n := len(e.cluster.Objects("configmaps")) + len(e.cluster.Objects("jobs")); n != 0 {
		t.Errorf("%d objects left", n)
	}
}

func TestAJobThatCannotBeMadeTakesTheConfigMapAwayAgainAndOnlyThatOne(t *testing.T) {
	e := newRunEnv(t, nil)
	e.rbacFor("team-a", checkups.NetworkLatency)
	e.cluster.Add("configmaps", "team-a", "someone-elses", map[string]any{"metadata": map[string]any{"uid": "u-other", "labels": map[string]any{"kiagnose/checkup-type": "kubevirt-vm-latency"}}})
	e.cluster.FailJobCreates()
	_, err := e.runner.Start(context.Background(), e.cfg(t, "tok-alice"), "alice", latencyPlan(t, "team-a"))
	if err == nil {
		t.Fatal("no error")
	}
	if got := e.writes(); !slices.Equal(got, []string{"POST /api/v1/namespaces/team-a/configmaps", "POST /apis/batch/v1/namespaces/team-a/jobs", "DELETE /api/v1/namespaces/team-a/configmaps/virtlens-latency-0a1b2c3d4e"}) {
		t.Errorf("writes %v", got)
	}
	if got := e.cluster.Objects("configmaps"); len(got) != 1 || got[0] != "team-a/someone-elses" {
		t.Errorf("objects left: %v", got)
	}
}

func TestOnlyOneRunAtATimeInANamespaceAndTheClusterIsAskedNotJustTheMemory(t *testing.T) {
	e := newRunEnv(t, nil)
	e.rbacFor("team-a", checkups.NetworkLatency)
	e.cluster.Add("jobs", "team-a", "virtlens-latency-ffffffffff", map[string]any{
		"metadata": map[string]any{"labels": map[string]any{"app.kubernetes.io/managed-by": "virtlens-checkup", "kiagnose/checkup-type": "kubevirt-vm-latency"}},
		"status":   map[string]any{"active": int64(1)}})
	_, err := e.runner.Start(context.Background(), e.cfg(t, "tok-alice"), "alice", latencyPlan(t, "team-a"))
	if r := refusal(t, err); r.Code != checkups.CodeBusy {
		t.Errorf("%+v", r)
	}
	if w := e.writes(); len(w) != 0 {
		t.Errorf("writes %v", w)
	}
	// A finished run does not block a new one, and a second start while the first holds its reservation does.
	e2 := newRunEnv(t, nil)
	e2.rbacFor("team-a", checkups.NetworkLatency)
	e2.cluster.Add("jobs", "team-a", "virtlens-latency-eeeeeeeeee", map[string]any{
		"metadata": map[string]any{"labels": map[string]any{"app.kubernetes.io/managed-by": "virtlens-checkup", "kiagnose/checkup-type": "kubevirt-vm-latency"}},
		"status":   map[string]any{"conditions": []any{map[string]any{"type": "Complete", "status": "True"}}}})
	if _, err := e2.runner.Start(context.Background(), e2.cfg(t, "tok-alice"), "alice", latencyPlan(t, "team-a")); err != nil {
		t.Fatalf("after a finished run: %v", err)
	}
	if _, err := e2.runner.Start(context.Background(), e2.cfg(t, "tok-alice"), "alice", latencyPlan(t, "team-a")); err == nil || refusal(t, err).Code != checkups.CodeBusy {
		t.Errorf("a second run while the first runs: %v", err)
	}
}

func TestTheServerRunsAtMostItsCapAtOnceAndEachUserAFewAMinute(t *testing.T) {
	e := newRunEnv(t, func(o *checkups.RunnerOptions) { o.MaxActive = 1 })
	e.rbacFor("team-a", checkups.NetworkLatency)
	e.rbacFor("team-c", checkups.NetworkLatency)
	if _, err := e.runner.Start(context.Background(), e.cfg(t, "tok-alice"), "alice", latencyPlan(t, "team-a")); err != nil {
		t.Fatal(err)
	}
	_, err := e.runner.Start(context.Background(), e.cfg(t, "tok-alice"), "alice", latencyPlan(t, "team-c"))
	if r := refusal(t, err); r.Code != checkups.CodeLimit {
		t.Errorf("%+v", r)
	}

	e = newRunEnv(t, func(o *checkups.RunnerOptions) { o.MaxActive = 50; o.StartsPerMinute = 2 })
	for _, ns := range []string{"team-a", "team-c"} {
		e.rbacFor(ns, checkups.NetworkLatency)
		if _, err := e.runner.Start(context.Background(), e.cfg(t, "tok-alice"), "alice", latencyPlan(t, ns)); err != nil {
			t.Fatal(err)
		}
	}
	e.cluster.AddUser("tok-alice2", testcluster.User{Name: "alice", Namespaces: []string{"team-d"}, Create: []string{"team-d"}})
	e.rbacFor("team-d", checkups.NetworkLatency)
	_, err = e.runner.Start(context.Background(), e.cfg(t, "tok-alice2"), "alice", latencyPlan(t, "team-d"))
	if r := refusal(t, err); r.Code != checkups.CodeLimit {
		t.Errorf("a third start in a minute by one user: %+v", r)
	}
	e.clock.now = now.Add(61 * time.Second)
	if _, err := e.runner.Start(context.Background(), e.cfg(t, "tok-alice2"), "alice", latencyPlan(t, "team-d")); err != nil {
		t.Errorf("a minute later: %v", err)
	}
}

func seedRun(e *runEnv, ns, id string, jobStatus map[string]any, started bool) {
	labels := map[string]any{"kiagnose/checkup-type": "kubevirt-vm-latency", "app.kubernetes.io/managed-by": "virtlens-checkup", "virtlens.io/checkup-run": id}
	data := map[string]any{"spec.timeout": "5m"}
	if started {
		data["status.startTimestamp"] = "2026-11-20T11:59:00Z"
	}
	e.cluster.Add("configmaps", ns, "virtlens-latency-"+id, map[string]any{"metadata": map[string]any{"uid": "cm-" + id, "labels": labels}, "data": data})
	e.cluster.Add("jobs", ns, "virtlens-latency-"+id, map[string]any{"metadata": map[string]any{"uid": "job-" + id, "labels": labels}, "status": jobStatus})
}

func TestDeleteRemovesTheConfigMapAndJobOfOneRunAndNothingTheUserDidNotMakeThroughVirtLens(t *testing.T) {
	e := newRunEnv(t, nil)
	done := map[string]any{"conditions": []any{map[string]any{"type": "Complete", "status": "True"}}}
	seedRun(e, "team-a", "aaaaaaaaaa", done, true)
	seedRun(e, "team-a", "bbbbbbbbbb", done, true)
	// a console-made run of the same kind, a ConfigMap with the run's id but another manager, and an unrelated one
	e.cluster.Add("configmaps", "team-a", "kubevirt-vm-latency-checkup-config", map[string]any{"metadata": map[string]any{"uid": "u1", "labels": map[string]any{"kiagnose/checkup-type": "kubevirt-vm-latency"}}})
	e.cluster.Add("configmaps", "team-a", "virtlens-latency-aaaaaaaaaa-spoof", map[string]any{"metadata": map[string]any{"uid": "u2", "labels": map[string]any{
		"virtlens.io/checkup-run": "aaaaaaaaaa", "app.kubernetes.io/managed-by": "someone-else"}}})
	e.cluster.Add("configmaps", "team-a", "app-settings", map[string]any{"metadata": map[string]any{"uid": "u3"}})
	deleted, err := e.runner.Delete(context.Background(), e.cfg(t, "tok-alice"), "alice", "team-a", "aaaaaaaaaa")
	if err != nil {
		t.Fatal(err)
	}
	got := e.writes()
	slices.Sort(got)
	if want := []string{"DELETE /api/v1/namespaces/team-a/configmaps/virtlens-latency-aaaaaaaaaa", "DELETE /apis/batch/v1/namespaces/team-a/jobs/virtlens-latency-aaaaaaaaaa"}; !slices.Equal(got, want) {
		t.Errorf("writes %v", got)
	}
	if len(deleted.Objects) != 2 {
		t.Errorf("%+v", deleted)
	}
	left := e.cluster.Objects("configmaps")
	slices.Sort(left)
	if want := []string{"team-a/app-settings", "team-a/kubevirt-vm-latency-checkup-config", "team-a/virtlens-latency-aaaaaaaaaa-spoof", "team-a/virtlens-latency-bbbbbbbbbb"}; !slices.Equal(left, want) {
		t.Errorf("left %v", left)
	}
	if jobs := e.cluster.Objects("jobs"); !slices.Equal(jobs, []string{"team-a/virtlens-latency-bbbbbbbbbb"}) {
		t.Errorf("jobs left %v", jobs)
	}
	for _, c := range e.cluster.Calls() {
		if c.Token != "tok-alice" {
			t.Errorf("call %+v", c)
		}
	}
}

func TestDeleteChecksTheUIDAndTheLabelsOfWhatItDeletesAndNotJustTheName(t *testing.T) {
	e := newRunEnv(t, nil)
	// The name follows VirtLens's scheme but the object is not VirtLens's: no managed-by label.
	e.cluster.Add("configmaps", "team-a", "virtlens-latency-cccccccccc", map[string]any{"metadata": map[string]any{"uid": "x", "labels": map[string]any{"virtlens.io/checkup-run": "cccccccccc"}}})
	_, err := e.runner.Delete(context.Background(), e.cfg(t, "tok-alice"), "alice", "team-a", "cccccccccc")
	if r := refusal(t, err); r.Code != checkups.CodeNotFound {
		t.Errorf("%+v", r)
	}
	if w := e.writes(); len(w) != 0 {
		t.Errorf("writes %v", w)
	}
}

func TestDeleteRefusesARunThatIsStillRunningButNotOneThatNeverStarted(t *testing.T) {
	e := newRunEnv(t, nil)
	seedRun(e, "team-a", "aaaaaaaaaa", map[string]any{"active": int64(1)}, true)
	seedRun(e, "team-a", "bbbbbbbbbb", map[string]any{"active": int64(1)}, false)
	_, err := e.runner.Delete(context.Background(), e.cfg(t, "tok-alice"), "alice", "team-a", "aaaaaaaaaa")
	if r := refusal(t, err); r.Code != checkups.CodeRunning {
		t.Errorf("%+v", r)
	}
	if w := e.writes(); len(w) != 0 {
		t.Errorf("writes %v", w)
	}
	if _, err := e.runner.Delete(context.Background(), e.cfg(t, "tok-alice"), "alice", "team-a", "bbbbbbbbbb"); err != nil {
		t.Errorf("a run that never started: %v", err)
	}
}

func TestDeleteRefusesABadNamespaceOrRunIdBeforeAnyRequestIsMade(t *testing.T) {
	e := newRunEnv(t, nil)
	for _, tc := range [][2]string{{"kube-system", "aaaaaaaaaa"}, {"openshift-cnv", "aaaaaaaaaa"}, {"team-a", ""}, {"team-a", "AAAAAAAAAA"}, {"team-a", "aaaa"}, {"team-a", "aaaaaaaaaa,bbbbbbbbbb"}, {"team-a", "a=b"}, {"team-a", "aaaaaaaaaaa"}, {"Team A", "aaaaaaaaaa"}} {
		if _, err := e.runner.Delete(context.Background(), e.cfg(t, "tok-alice"), "alice", tc[0], tc[1]); err == nil {
			t.Errorf("%v accepted", tc)
		}
	}
	if n := len(e.cluster.Calls()); n != 0 {
		t.Errorf("%d requests were made", n)
	}
}

func TestEveryStartAndDeleteIsLoggedWithWhoWhereWhichRunAndWhichImageAndNeverTheToken(t *testing.T) {
	e := newRunEnv(t, nil)
	e.rbacFor("team-a", checkups.NetworkLatency)
	started, err := e.runner.Start(context.Background(), e.cfg(t, "tok-alice"), "alice", latencyPlan(t, "team-a"))
	if err != nil {
		t.Fatal(err)
	}
	// The run's Job is active, so make it finished before deleting it.
	e.cluster.SetJobStatus("team-a", started.Job, map[string]any{"conditions": []any{map[string]any{"type": "Complete", "status": "True"}}})
	if _, err := e.runner.Delete(context.Background(), e.cfg(t, "tok-alice"), "alice", "team-a", started.RunID); err != nil {
		t.Fatal(err)
	}
	log := e.logs.String()
	for _, want := range []string{"checkup started", "checkup deleted", "user=alice", "namespace=team-a", "run=0a1b2c3d4e", "kind=network-latency", "latency-checkup-rhel9"} {
		if !strings.Contains(log, want) {
			t.Errorf("the log lacks %q:\n%s", want, log)
		}
	}
	if strings.Contains(log, "tok-alice") || strings.Contains(strings.ToLower(log), "bearer") {
		t.Errorf("a token is in the log:\n%s", log)
	}
}

func TestAStartWithoutTheConfiguredLimitsOrImagesIsRefusedAtConstruction(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("a runner with an invalid image was built")
		}
	}()
	checkups.NewRunner(checkups.RunnerOptions{Images: checkups.Images{checkups.NetworkLatency: "bad image"}})
}

// A run's objects could be replaced between listing them and deleting them. Each delete says which object it means, by uid,
// so the cluster refuses to remove one that is not the object that was read.
func TestEveryDeleteNamesTheUIDOfTheObjectItMeans(t *testing.T) {
	e := newRunEnv(t, nil)
	seedRun(e, "team-a", "aaaaaaaaaa", map[string]any{"conditions": []any{map[string]any{"type": "Complete", "status": "True"}}}, true)
	if _, err := e.runner.Delete(context.Background(), e.cfg(t, "tok-alice"), "alice", "team-a", "aaaaaaaaaa"); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"/api/v1/namespaces/team-a/configmaps/virtlens-latency-aaaaaaaaaa":  "cm-aaaaaaaaaa",
		"/apis/batch/v1/namespaces/team-a/jobs/virtlens-latency-aaaaaaaaaa": "job-aaaaaaaaaa",
	}
	got := e.cluster.DeleteUIDs()
	for path, uid := range want {
		if got[path] != uid {
			t.Errorf("%s was deleted with the uid %q, want %q", path, got[path], uid)
		}
	}
}
