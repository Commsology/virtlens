package snapshot_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The ids are written out, so a misspelt plural or group fails.
func TestTheVeleroKindsAreRegisteredNamespacedAndReadWhereverTheUserMay(t *testing.T) {
	for _, want := range []struct{ id, resource string }{
		{"backups.velero.io", "backups"},
		{"schedules.velero.io", "schedules"},
	} {
		k, ok := find(want.id)
		if !ok {
			t.Errorf("%s is not registered", want.id)
			continue
		}
		if k.Group != "velero.io" || k.Version != "v1" || k.Resource != want.resource || !k.Namespaced || k.Namespace != "" || k.Project == nil {
			t.Errorf("%s registered as %+v", want.id, k)
		}
	}
}

func TestABackupIsKeptAsWhatSelectsVMsItsPhaseItsTimesAndItsLocationAndNothingElse(t *testing.T) {
	out := catProject(t, "backups.velero.io", snapshot.Object{
		"metadata": map[string]any{"name": "nightly-1", "namespace": "openshift-adp", "uid": "u", "creationTimestamp": "2026-11-20T02:00:00Z",
			"labels":      map[string]any{"velero.io/schedule-name": "nightly", "velero.io/storage-location": "default", "other": "x"},
			"annotations": map[string]any{"a": "b"}},
		"spec": map[string]any{
			"storageLocation":    "default",
			"includedNamespaces": []any{"prod"}, "excludedNamespaces": []any{"kube-system"},
			"includedResources": []any{"virtualmachines"}, "excludedResources": []any{"events"},
			"includedNamespaceScopedResources": []any{"secrets"}, "excludedNamespaceScopedResources": []any{"configmaps"},
			"labelSelector":           map[string]any{"matchLabels": map[string]any{"app": "web"}},
			"orLabelSelectors":        []any{map[string]any{"matchLabels": map[string]any{"app": "db"}}},
			"hooks":                   map[string]any{"resources": []any{map[string]any{"name": "secret-hook", "pre": []any{map[string]any{"exec": map[string]any{"command": []any{"/bin/sh", "-c", "PASSWORD=hunter2"}}}}}}},
			"volumeSnapshotLocations": []any{"vsl"},
		},
		"status": map[string]any{
			"phase": "Completed", "startTimestamp": "2026-11-20T02:00:05Z", "completionTimestamp": "2026-11-20T02:10:00Z", "expiration": "2026-12-20T02:00:05Z",
			"failureReason": "", "errors": int64(0), "warnings": int64(2), "validationErrors": []any{"x"},
			"progress": map[string]any{"totalItems": int64(10)}, "formatVersion": "1.1.0",
		},
	})
	if out.Str("metadata", "name") != "nightly-1" || out.Str("metadata", "namespace") != "openshift-adp" {
		t.Fatalf("lost the name or namespace: %v", out)
	}
	labels := out.Map("metadata", "labels")
	if labels["velero.io/schedule-name"] != "nightly" || labels["velero.io/storage-location"] != "default" {
		t.Errorf("lost the schedule or location labels: %v", labels)
	}
	if _, ok := labels["other"]; ok {
		t.Errorf("an unrelated label was kept: %v", labels)
	}
	for _, k := range []string{"includedNamespaces", "excludedNamespaces", "includedResources", "excludedResources", "includedNamespaceScopedResources", "excludedNamespaceScopedResources", "labelSelector", "orLabelSelectors", "storageLocation"} {
		if _, ok := out.Map("spec")[k]; !ok {
			t.Errorf("spec.%s was dropped: a backup could not be judged against a VM", k)
		}
	}
	if out.Str("status", "phase") != "Completed" || out.Str("status", "startTimestamp") == "" || out.Str("status", "completionTimestamp") == "" {
		t.Errorf("lost the phase or times: %v", out.Map("status"))
	}
	text := strings.ToLower(jsonString(out))
	for _, bad := range []string{"hunter2", "hooks", "annotations", "uid", "validationerrors", "volumesnapshotlocations", "progress"} {
		if strings.Contains(text, bad) {
			t.Errorf("%q survived the projection: %s", bad, text)
		}
	}
}

func TestAScheduleIsKeptAsItsTemplateSelectionItsPausedFlagAndItsPhase(t *testing.T) {
	out := catProject(t, "schedules.velero.io", snapshot.Object{
		"metadata": map[string]any{"name": "nightly", "namespace": "openshift-adp", "uid": "u", "creationTimestamp": "2026-10-01T00:00:00Z"},
		"spec": map[string]any{"schedule": "0 2 * * *", "paused": true, "useOwnerReferencesInBackup": true,
			"template": map[string]any{"includedNamespaces": []any{"prod"}, "labelSelector": map[string]any{"matchLabels": map[string]any{"app": "web"}},
				"hooks": map[string]any{"x": "SECRET"}, "ttl": "720h", "storageLocation": "default"}},
		"status": map[string]any{"phase": "Enabled", "lastBackup": "2026-11-20T02:00:00Z", "validationErrors": []any{"x"}},
	})
	if out.Str("metadata", "name") != "nightly" || out.Str("spec", "schedule") != "0 2 * * *" || out.Map("spec")["paused"] != true {
		t.Errorf("lost the schedule, cron or paused flag: %v", out)
	}
	if out.Str("spec", "template", "storageLocation") != "default" {
		t.Errorf("lost the template: %v", out.Map("spec", "template"))
	}
	if got := out.Map("spec", "template")["includedNamespaces"]; got == nil {
		t.Errorf("the template's namespaces were dropped")
	}
	if out.Str("status", "phase") != "Enabled" {
		t.Errorf("lost the phase: %v", out.Map("status"))
	}
	if strings.Contains(jsonString(out), "SECRET") {
		t.Errorf("a hook survived: %v", out)
	}
}

func jsonString(o snapshot.Object) string {
	b, _ := json.Marshal(o)
	return string(b)
}
