package snapshot_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// A user who may read everything else but not ConfigMaps or Jobs is still a full-read user: the checkups' two kinds and
// the one named monitoring ConfigMap are optional for the full-read check, and no other kind is.
func TestOnlyTheTwoCheckupKindsAndTheMonitoringConfigAreOptionalForTheFullReadCheck(t *testing.T) {
	var optional []string
	for _, k := range snapshot.Kinds() {
		if k.Optional {
			optional = append(optional, k.ID())
		}
	}
	slices.Sort(optional)
	if want := []string{snapshot.ResConfigMaps, snapshot.ResMonitoringConfig, snapshot.ResJobs}; !slices.Equal(optional, want) {
		t.Errorf("optional kinds %v, want %v", optional, want)
	}
}

func checkupCM(ns, name string, age time.Duration) snapshot.Object {
	return snapshot.Object{"metadata": map[string]any{"name": name, "namespace": ns, "creationTimestamp": time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC).Add(-age).Format(time.RFC3339),
		"labels": map[string]any{"kiagnose/checkup-type": "kubevirt-vm-latency"}}, "data": map[string]any{}}
}

func hiddenIn(objs []snapshot.Object) map[string]int {
	out := map[string]int{}
	for _, o := range objs {
		if n, ok := snapshot.CheckupHiddenRuns(o); ok {
			out[o.Str("metadata", "namespace")] += n
		}
	}
	return out
}

func realIn(objs []snapshot.Object) map[string][]string {
	out := map[string][]string{}
	for _, o := range objs {
		if _, marker := snapshot.CheckupHiddenRuns(o); !marker {
			out[o.Str("metadata", "namespace")] = append(out[o.Str("metadata", "namespace")], o.Str("metadata", "name"))
		}
	}
	return out
}

// A namespace with years of finished runs would otherwise fill the snapshot and the table. VirtLens keeps the newest 50
// ConfigMaps of each namespace and adds one marker that says how many it left out, so the table can say so.
func TestOnlyTheNewestFiftyCheckupResultsOfANamespaceAreKeptAndTheRestAreCounted(t *testing.T) {
	k, _ := find(snapshot.ResConfigMaps)
	var objs []snapshot.Object
	for i := range 60 {
		objs = append(objs, checkupCM("a", fmt.Sprintf("run-%02d", i), time.Duration(60-i)*time.Hour)) // run-59 is the newest
	}
	for i := range 3 {
		objs = append(objs, checkupCM("b", fmt.Sprintf("b-%d", i), time.Duration(i)*time.Hour))
	}
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	out := k.Select(objs, now)
	real := realIn(out)
	if len(real["a"]) != 50 || len(real["b"]) != 3 {
		t.Fatalf("kept %d and %d", len(real["a"]), len(real["b"]))
	}
	if !slices.Contains(real["a"], "run-59") || slices.Contains(real["a"], "run-09") || !slices.Contains(real["a"], "run-10") {
		t.Errorf("not the newest fifty: %v", real["a"])
	}
	if h := hiddenIn(out); h["a"] != 10 || len(h) != 1 {
		t.Errorf("hidden %v", h)
	}
	// Select runs on each list and again on the merged result: doing it again changes nothing, and what was counted stays counted.
	again := k.Select(out, now)
	if h := hiddenIn(again); h["a"] != 10 || len(h) != 1 || len(realIn(again)["a"]) != 50 {
		t.Errorf("a second pass: hidden %v, kept %d", h, len(realIn(again)["a"]))
	}
	more := k.Select(append(slices.Clone(out), checkupCM("a", "run-60", 0)), now)
	if h := hiddenIn(more); h["a"] != 11 || len(realIn(more)["a"]) != 50 || !slices.Contains(realIn(more)["a"], "run-60") {
		t.Errorf("one more run: hidden %v", h)
	}
}

func TestOnlyTheNewestHundredCheckupJobsOfANamespaceAreKept(t *testing.T) {
	k, _ := find(snapshot.ResJobs)
	var objs []snapshot.Object
	for i := range 120 {
		o := checkupCM("a", fmt.Sprintf("job-%03d", i), time.Duration(120-i)*time.Hour)
		objs = append(objs, o)
	}
	out := k.Select(objs, time.Now())
	if len(out) != 100 || out[0].Str("metadata", "name") == "job-000" {
		t.Errorf("%d kept", len(out))
	}
	for _, o := range out {
		if _, marker := snapshot.CheckupHiddenRuns(o); marker || o.Str("metadata", "name") < "job-020" {
			t.Errorf("kept %v", o.Str("metadata", "name"))
		}
	}
}
