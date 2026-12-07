package checkups_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/checkups"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

var now = time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }

type cmSpec struct {
	ns, name, typ string
	data          map[string]any
	labels        map[string]any
	annotations   map[string]any
	created       time.Duration
}

func cm(c cmSpec) snapshot.Object {
	labels := map[string]any{"kiagnose/checkup-type": c.typ}
	for k, v := range c.labels {
		labels[k] = v
	}
	md := map[string]any{"name": c.name, "namespace": c.ns, "creationTimestamp": at(c.created), "labels": labels}
	if c.annotations != nil {
		md["annotations"] = c.annotations
	}
	return snapshot.Object{"metadata": md, "data": c.data}
}

type jobSpec struct {
	ns, name, image, cmName string
	created                 time.Duration
	active, failed          int64
	conditions              []any
}

func job(j jobSpec) snapshot.Object {
	cmName := j.cmName
	if cmName == "" {
		cmName = j.name
	}
	return snapshot.Object{
		"metadata": map[string]any{"name": j.name, "namespace": j.ns, "creationTimestamp": at(j.created)},
		"spec": map[string]any{"template": map[string]any{"spec": map[string]any{"containers": []any{map[string]any{
			"name": "c", "image": j.image, "env": []any{
				map[string]any{"name": "CONFIGMAP_NAME", "value": cmName}, map[string]any{"name": "CONFIGMAP_NAMESPACE", "value": j.ns}}}}}}},
		"status": map[string]any{"active": j.active, "failed": j.failed, "conditions": j.conditions},
	}
}

func snap(cms []snapshot.Object, jobs []snapshot.Object, tune ...func(*snapshot.Snapshot)) *snapshot.Snapshot {
	s := &snapshot.Snapshot{TakenAt: now, Scope: snapshot.Scope{FullRead: true}, Objects: map[string][]snapshot.Object{
		snapshot.ResConfigMaps: cms, snapshot.ResJobs: jobs}}
	for _, f := range tune {
		f(s)
	}
	return s
}

func only(t *testing.T, s *snapshot.Snapshot) checkups.Run {
	t.Helper()
	runs := checkups.Assess(s)
	if len(runs) != 1 {
		t.Fatalf("%d runs: %+v", len(runs), runs)
	}
	return runs[0]
}

const latency = "kubevirt-vm-latency"

func TestASucceededRunShowsItsRawResultItsTimestampsItsImageAndAReadableLatency(t *testing.T) {
	r := only(t, snap([]snapshot.Object{cm(cmSpec{ns: "team-a", name: "lat", typ: latency, created: -time.Hour,
		annotations: map[string]any{"virtlens.io/checkup-image": "registry.example/latency:v4.21.0"},
		data: map[string]any{"spec.timeout": "5m", "status.succeeded": "true", "status.failureReason": "",
			"status.startTimestamp": at(-10 * time.Minute), "status.completionTimestamp": at(-9 * time.Minute),
			"status.result.minLatencyNanoSec": "135000", "status.result.avgLatencyNanoSec": "177000", "status.result.maxLatencyNanoSec": "244000",
			"status.result.measurementDurationSec": "5", "status.result.sourceNode": "node-a", "status.result.targetNode": "node-b"}})}, nil))
	if r.State != checkups.StateSucceeded || r.Succeeded != "true" || r.ID != "team-a/lat" || r.Type != "network-latency" {
		t.Errorf("%+v", r)
	}
	if !r.HasStarted || !r.Started.Equal(now.Add(-10*time.Minute)) || !r.HasCompleted || !r.Completed.Equal(now.Add(-9*time.Minute)) {
		t.Errorf("timestamps %+v", r)
	}
	if r.Image != "registry.example/latency:v4.21.0" {
		t.Errorf("image %q", r.Image)
	}
	for _, want := range []string{"min 0.135 ms", "avg 0.177 ms", "max 0.244 ms", "node-a", "node-b"} {
		if !strings.Contains(r.Summary, want) {
			t.Errorf("summary %q lacks %q", r.Summary, want)
		}
	}
}

func TestAFailedRunSaysFailedWithTheCheckupsOwnReason(t *testing.T) {
	r := only(t, snap([]snapshot.Object{cm(cmSpec{ns: "n", name: "s", typ: "kubevirt-storage", data: map[string]any{
		"status.succeeded": "false", "status.failureReason": "ErrNoDefaultStorageClass",
		"status.startTimestamp": at(-5 * time.Minute), "status.completionTimestamp": at(-4 * time.Minute)}})}, nil))
	if r.State != checkups.StateFailed || r.Succeeded != "false" || r.FailureReason != "ErrNoDefaultStorageClass" || r.Type != "storage" {
		t.Errorf("%+v", r)
	}
}

func TestACompletedRunWhoseSucceededIsNeitherTrueNorFalseIsNotKnownNeverSucceeded(t *testing.T) {
	for _, v := range []any{"", "yes", "True", nil} {
		data := map[string]any{"status.completionTimestamp": at(-time.Minute)}
		if v != nil {
			data["status.succeeded"] = v
		}
		r := only(t, snap([]snapshot.Object{cm(cmSpec{ns: "n", name: "x", typ: latency, data: data})}, nil))
		if r.State != checkups.StateNotKnown || r.Reason == "" {
			t.Errorf("succeeded=%v: %+v", v, r)
		}
	}
}

func TestATimestampThatIsNotATimeIsNotKnownAndTheRunIsNotMadeUp(t *testing.T) {
	r := only(t, snap([]snapshot.Object{cm(cmSpec{ns: "n", name: "x", typ: latency, data: map[string]any{
		"status.succeeded": "true", "status.startTimestamp": "yesterday", "status.completionTimestamp": at(-time.Minute)}})}, nil))
	if r.State != checkups.StateSucceeded || r.HasStarted {
		t.Errorf("%+v", r)
	}
}

func TestARunWithoutACompletionIsRunningOnlyWhileItsJobIsAndItHasReportedStarting(t *testing.T) {
	data := map[string]any{"status.startTimestamp": at(-2 * time.Minute)}
	r := only(t, snap([]snapshot.Object{cm(cmSpec{ns: "n", name: "run", typ: latency, data: data})},
		[]snapshot.Object{job(jobSpec{ns: "n", name: "run", image: "reg/x:1", created: -3 * time.Minute, active: 1})}))
	if r.State != checkups.StateRunning {
		t.Errorf("%+v", r)
	}
	if r.Image != "reg/x:1" {
		t.Errorf("the image comes from the Job when the ConfigMap does not say: %q", r.Image)
	}
}

func TestAJobThatHasNotReportedStartingIsStartingAtFirstAndNotStartedOnceThreeMinutesHavePassed(t *testing.T) {
	for _, tc := range []struct {
		age  time.Duration
		want string
	}{{-30 * time.Second, checkups.StateStarting}, {-2*time.Minute - 59*time.Second, checkups.StateStarting}, {-3 * time.Minute, checkups.StateNotStarted}, {-time.Hour, checkups.StateNotStarted}} {
		r := only(t, snap([]snapshot.Object{cm(cmSpec{ns: "n", name: "j", typ: latency, created: tc.age, data: map[string]any{"spec.timeout": "5m"}})},
			[]snapshot.Object{job(jobSpec{ns: "n", name: "j", created: tc.age, active: 1})}))
		if r.State != tc.want {
			t.Errorf("age %v: %q, want %q", tc.age, r.State, tc.want)
		}
		if tc.want == checkups.StateNotStarted && !strings.Contains(r.Reason, "image") {
			t.Errorf("a run that did not start says what to look at: %q", r.Reason)
		}
	}
}

func TestAJobThatFailedItsDeadlineIsTimedOutAndAnyOtherFailedJobIsFailedToRun(t *testing.T) {
	cond := func(reason string) []any {
		return []any{map[string]any{"type": "Failed", "status": "True", "reason": reason}}
	}
	for reason, want := range map[string]string{"DeadlineExceeded": checkups.StateTimedOut, "BackoffLimitExceeded": checkups.StateFailedToRun, "SomethingNew": checkups.StateFailedToRun} {
		r := only(t, snap([]snapshot.Object{cm(cmSpec{ns: "n", name: "j", typ: latency, data: map[string]any{"status.startTimestamp": at(-20 * time.Minute)}})},
			[]snapshot.Object{job(jobSpec{ns: "n", name: "j", failed: 1, conditions: cond(reason)})}))
		if r.State != want || !strings.Contains(r.Reason, reason) {
			t.Errorf("%s: %+v", reason, r)
		}
	}
}

func TestACompleteJobThatWroteNoResultIsEndedWithoutAResultNotSucceeded(t *testing.T) {
	r := only(t, snap([]snapshot.Object{cm(cmSpec{ns: "n", name: "j", typ: latency, data: map[string]any{}})},
		[]snapshot.Object{job(jobSpec{ns: "n", name: "j", conditions: []any{map[string]any{"type": "Complete", "status": "True"}}})}))
	if r.State != checkups.StateNoResult {
		t.Errorf("%+v", r)
	}
}

func TestARunWhoseJobCannotBeSeenIsNotKnownAndSaysWhy(t *testing.T) {
	for name, tune := range map[string]func(*snapshot.Snapshot){
		"gone": nil,
		"refused": func(s *snapshot.Snapshot) {
			s.Scope.Refusals = []snapshot.Refusal{{Resource: snapshot.ResJobs, Verb: "list", Role: "x"}}
		},
		"unread": func(s *snapshot.Snapshot) { s.Unread = []string{snapshot.ResJobs} },
	} {
		var tunes []func(*snapshot.Snapshot)
		if tune != nil {
			tunes = append(tunes, tune)
		}
		r := only(t, snap([]snapshot.Object{cm(cmSpec{ns: "n", name: "j", typ: latency, data: map[string]any{"status.startTimestamp": at(-time.Minute)}})}, nil, tunes...))
		if r.State != checkups.StateNotKnown || r.Reason == "" {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

func TestAJobIsMatchedToItsConfigMapByTheNameItWritesToNotByItsOwnName(t *testing.T) {
	r := only(t, snap([]snapshot.Object{cm(cmSpec{ns: "n", name: "latency-config", typ: latency, data: map[string]any{"status.startTimestamp": at(-time.Minute)}})},
		[]snapshot.Object{job(jobSpec{ns: "n", name: "latency-job", cmName: "latency-config", active: 1, image: "reg/x:2"})}))
	if r.State != checkups.StateRunning || r.Image != "reg/x:2" {
		t.Errorf("%+v", r)
	}
	other := only(t, snap([]snapshot.Object{cm(cmSpec{ns: "n", name: "latency-config", typ: latency, data: map[string]any{}})},
		[]snapshot.Object{job(jobSpec{ns: "other", name: "latency-config", active: 1})}))
	if other.State == checkups.StateRunning || other.State == checkups.StateStarting {
		t.Errorf("a Job of another namespace was taken for this run's: %+v", other)
	}
}

func TestARunVirtLensMadeSaysSoAndItsRunIdAndOneItDidNotMakeDoesNot(t *testing.T) {
	runs := checkups.Assess(snap([]snapshot.Object{
		cm(cmSpec{ns: "n", name: "ours", typ: latency, labels: map[string]any{"app.kubernetes.io/managed-by": "virtlens-checkup", "virtlens.io/checkup-run": "ab12cd34ef"}, data: map[string]any{}}),
		cm(cmSpec{ns: "n", name: "theirs", typ: latency, data: map[string]any{}}),
		cm(cmSpec{ns: "n", name: "spoof", typ: latency, labels: map[string]any{"app.kubernetes.io/managed-by": "someone-else", "virtlens.io/checkup-run": "ab12cd34ef"}, data: map[string]any{}}),
	}, nil))
	got := map[string]checkups.Run{}
	for _, r := range runs {
		got[r.Name] = r
	}
	if !got["ours"].Managed || got["ours"].RunID != "ab12cd34ef" {
		t.Errorf("ours: %+v", got["ours"])
	}
	if got["theirs"].Managed || got["theirs"].RunID != "" || got["spoof"].Managed || got["spoof"].RunID != "" {
		t.Errorf("theirs %+v spoof %+v", got["theirs"], got["spoof"])
	}
}

func TestAnUnknownCheckupTypeIsKeptAsItsLabelSaysAndItsResultsAreListedAsTheyAre(t *testing.T) {
	r := only(t, snap([]snapshot.Object{cm(cmSpec{ns: "n", name: "d", typ: "kubevirt-dpdk", data: map[string]any{
		"status.succeeded": "true", "status.completionTimestamp": at(-time.Minute), "status.result.trafficGenSentPackets": "1000"}})}, nil))
	if r.Type != "kubevirt-dpdk" || !strings.Contains(r.Summary, "trafficGenSentPackets: 1000") {
		t.Errorf("%+v", r)
	}
}

func TestRunsAreInNamespaceAndNameOrderAndAnEmptySnapshotHasNone(t *testing.T) {
	var cms []snapshot.Object
	for _, n := range []string{"b/z", "a/y", "b/a", "a/b"} {
		ns, name, _ := strings.Cut(n, "/")
		cms = append(cms, cm(cmSpec{ns: ns, name: name, typ: latency, data: map[string]any{}}))
	}
	var ids []string
	for _, r := range checkups.Assess(snap(cms, nil)) {
		ids = append(ids, r.ID)
	}
	if fmt.Sprint(ids) != "[a/b a/y b/a b/z]" {
		t.Errorf("%v", ids)
	}
	if got := checkups.Assess(&snapshot.Snapshot{}); len(got) != 0 {
		t.Errorf("%v", got)
	}
}

// A Job names the ConfigMap it reports to by name and namespace. One in another namespace that names this namespace's
// ConfigMap does not decide its state: a user who can read that namespace must not be able to say what happened in this one.
func TestAJobOfAnotherNamespaceThatNamesThisConfigMapDoesNotDecideItsState(t *testing.T) {
	foreign := job(jobSpec{ns: "elsewhere", name: "j", cmName: "mine", active: 1, image: "reg/x:9"})
	foreign["spec"].(map[string]any)["template"].(map[string]any)["spec"].(map[string]any)["containers"].([]any)[0].(map[string]any)["env"] = []any{
		map[string]any{"name": "CONFIGMAP_NAME", "value": "mine"}, map[string]any{"name": "CONFIGMAP_NAMESPACE", "value": "here"}}
	r := only(t, snap([]snapshot.Object{cm(cmSpec{ns: "here", name: "mine", typ: latency, data: map[string]any{"status.startTimestamp": at(-time.Minute)}})}, []snapshot.Object{foreign}))
	if r.State != checkups.StateNotKnown || r.Image == "reg/x:9" {
		t.Errorf("%+v", r)
	}
}

// A namespace's older results are not all kept (the newest fifty are), and the page says how many it left out.
func TestTheRunsLeftOutOfANamespaceAreCountedAndTheMarkerIsNotARun(t *testing.T) {
	marker := snapshot.Object{"metadata": map[string]any{"name": "older-runs-not-listed", "namespace": "a", "labels": map[string]any{snapshot.CheckupHiddenLabel: "true"}}, "data": map[string]any{"hidden": "12"}}
	marker2 := snapshot.Object{"metadata": map[string]any{"name": "older-runs-not-listed", "namespace": "b", "labels": map[string]any{snapshot.CheckupHiddenLabel: "true"}}, "data": map[string]any{"hidden": "3"}}
	s := snap([]snapshot.Object{cm(cmSpec{ns: "a", name: "r", typ: latency, data: map[string]any{}}), marker, marker2}, nil)
	if runs := checkups.Assess(s); len(runs) != 1 || runs[0].Name != "r" {
		t.Errorf("runs %+v", runs)
	}
	if n, namespaces := checkups.HiddenRuns(s); n != 15 || namespaces != 2 {
		t.Errorf("hidden %d in %d namespaces", n, namespaces)
	}
	if n, _ := checkups.HiddenRuns(snap(nil, nil)); n != 0 {
		t.Errorf("hidden %d", n)
	}
}
