package snapshot_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// A checkup's results are a ConfigMap and its run is a Job. VirtLens reads only those carrying
// the label the OpenShift console and VirtLens both put on them, and keeps only what the table shows.
func TestTheCheckupConfigMapAndJobKindsAreRegisteredAndReadOnlyWhereTheCheckupLabelIsSet(t *testing.T) {
	cm, ok := find("configmaps")
	if !ok {
		t.Fatal("configmaps is not registered")
	}
	if cm.Group != "" || cm.Version != "v1" || !cm.Namespaced || cm.LabelSelector != "kiagnose/checkup-type" || cm.Project == nil {
		t.Errorf("configmaps registered as %+v", cm)
	}
	job, ok := find("jobs.batch")
	if !ok {
		t.Fatal("jobs.batch is not registered")
	}
	if job.Group != "batch" || job.Version != "v1" || !job.Namespaced || job.LabelSelector != "kiagnose/checkup-type" || job.Project == nil {
		t.Errorf("jobs registered as %+v", job)
	}
	if snapshot.ResConfigMaps != "configmaps" || snapshot.ResJobs != "jobs.batch" {
		t.Errorf("ids %q %q", snapshot.ResConfigMaps, snapshot.ResJobs)
	}
}

func TestACheckupConfigMapKeepsItsKnownKeysAndTheThreeLabelsAndTheImageNoteAndNothingElse(t *testing.T) {
	out := catProject(t, "configmaps", snapshot.Object{
		"metadata": map[string]any{"name": "virtlens-latency-ab12cd34ef", "namespace": "team-a", "uid": "u1", "creationTimestamp": "2026-11-20T10:00:00Z",
			"labels": map[string]any{"kiagnose/checkup-type": "kubevirt-vm-latency", "app.kubernetes.io/managed-by": "virtlens-checkup",
				"virtlens.io/checkup-run": "ab12cd34ef", "team": "payments"},
			"annotations": map[string]any{"virtlens.io/checkup-image": "registry.example/x:v1", "note": "private"}},
		"data": map[string]any{
			"spec.timeout": "5m", "spec.param.networkAttachmentDefinitionName": "blue", "spec.param.sourceNode": "node-1",
			"spec.param.secretThing": "hunter2", "something.else": "private",
			"status.succeeded": "true", "status.failureReason": "", "status.startTimestamp": "2026-11-20T10:00:07Z",
			"status.completionTimestamp": "2026-11-20T10:00:19Z", "status.result.maxLatencyNanoSec": "244000",
		},
		"binaryData": map[string]any{"x": "AAEC"},
	})
	if out.Str("metadata", "name") != "virtlens-latency-ab12cd34ef" || out.Str("metadata", "namespace") != "team-a" || out.Str("metadata", "creationTimestamp") == "" {
		t.Fatalf("lost identity: %v", out)
	}
	labels := out.Map("metadata", "labels")
	if len(labels) != 3 || labels["team"] != nil || labels["virtlens.io/checkup-run"] != "ab12cd34ef" {
		t.Errorf("labels %v", labels)
	}
	if out.Str("metadata", "annotations", "virtlens.io/checkup-image") != "registry.example/x:v1" || out.Map("metadata", "annotations")["note"] != nil {
		t.Errorf("annotations %v", out.Map("metadata", "annotations"))
	}
	data := out.Map("data")
	for _, want := range []string{"spec.timeout", "spec.param.networkAttachmentDefinitionName", "spec.param.sourceNode", "status.succeeded", "status.failureReason",
		"status.startTimestamp", "status.completionTimestamp", "status.result.maxLatencyNanoSec"} {
		if _, ok := data[want]; !ok {
			t.Errorf("data lost %s: %v", want, data)
		}
	}
	for _, drop := range []string{"spec.param.secretThing", "something.else"} {
		if _, ok := data[drop]; ok {
			t.Errorf("data kept %s", drop)
		}
	}
	if out["binaryData"] != nil || out["uid"] != nil || out.Str("metadata", "uid") != "" {
		t.Errorf("kept binaryData or uid: %v", out)
	}
}

func TestACheckupConfigMapsValuesAndResultKeysAreBounded(t *testing.T) {
	data := map[string]any{"status.result.big": strings.Repeat("x", 100000), "spec.timeout": "5m"}
	for i := range 100 {
		data["status.result.k"+strings.Repeat("a", i%7)+string(rune('A'+i%26))+string(rune('a'+i/26))] = "v"
	}
	out := catProject(t, "configmaps", snapshot.Object{"metadata": map[string]any{"name": "c", "namespace": "n"}, "data": data})
	got := out.Map("data")
	if len(got) > 41 {
		t.Errorf("%d keys kept", len(got))
	}
	if v, _ := got["status.result.big"].(string); len(v) == 0 || len(v) > 4200 {
		t.Errorf("a result value of 100000 bytes was kept as %d", len(v))
	}
	if got["spec.timeout"] != "5m" {
		t.Errorf("the timeout was not kept: %v", got["spec.timeout"])
	}
}

func TestACheckupJobKeepsItsStateItsImageAndWhichConfigMapItWritesTo(t *testing.T) {
	out := catProject(t, "jobs.batch", snapshot.Object{
		"metadata": map[string]any{"name": "virtlens-latency-ab12cd34ef", "namespace": "team-a", "uid": "j1", "creationTimestamp": "2026-11-20T10:00:00Z",
			"labels": map[string]any{"kiagnose/checkup-type": "kubevirt-vm-latency", "other": "x"}, "annotations": map[string]any{"a": "b"}},
		"spec": map[string]any{"activeDeadlineSeconds": int64(600), "ttlSecondsAfterFinished": int64(86400), "template": map[string]any{"spec": map[string]any{
			"serviceAccountName": "vm-latency-checkup-sa",
			"containers": []any{map[string]any{"name": "vm-latency-checkup", "image": "registry.example/latency:v4.21.0", "command": []any{"/secret"},
				"env": []any{
					map[string]any{"name": "CONFIGMAP_NAME", "value": "virtlens-latency-ab12cd34ef"},
					map[string]any{"name": "CONFIGMAP_NAMESPACE", "value": "team-a"},
					map[string]any{"name": "TOKEN", "value": "hunter2"},
				}}}}}},
		"status": map[string]any{"active": int64(0), "failed": int64(1), "startTime": "2026-11-20T10:00:01Z",
			"conditions": []any{map[string]any{"type": "Failed", "status": "True", "reason": "DeadlineExceeded", "message": "Job was active longer than specified deadline"}}},
	})
	if out.Str("metadata", "name") != "virtlens-latency-ab12cd34ef" || out.Str("metadata", "namespace") != "team-a" {
		t.Fatalf("identity: %v", out)
	}
	if got := out.Map("metadata", "labels"); len(got) != 1 || got["kiagnose/checkup-type"] != "kubevirt-vm-latency" {
		t.Errorf("labels %v", got)
	}
	cs := out.List("spec", "template", "spec", "containers")
	if len(cs) != 1 || cs[0].Str("image") != "registry.example/latency:v4.21.0" {
		t.Fatalf("containers %v", cs)
	}
	if cs[0]["command"] != nil {
		t.Errorf("command kept")
	}
	env := cs[0].List("env")
	if len(env) != 2 {
		t.Errorf("env kept %v", env)
	}
	if len(out.List("status", "conditions")) != 1 || out.List("status", "conditions")[0].Str("reason") != "DeadlineExceeded" {
		t.Errorf("conditions %v", out.List("status", "conditions"))
	}
	if out.List("status", "conditions")[0].Str("message") != "" {
		t.Errorf("free text of a condition kept")
	}
	if _, ok := out.Map("spec")["ttlSecondsAfterFinished"]; ok {
		t.Errorf("ttl kept")
	}
}
