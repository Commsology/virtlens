package snapshot_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// A container killed for memory shows in its pod's container status as terminated
// with reason OOMKilled, in state or in lastState (the kubelet records only a
// system-wide OOM as an event, SystemOOM on the node: pkg/kubelet/oom in
// kubernetes/kubernetes). The check VM003 reads that, so the projection keeps the
// reason of a terminated container, with its name, and nothing else of the status.
func TestAPodKeepsTheReasonAContainerTerminatedAndNothingElseOfItsContainerStatus(t *testing.T) {
	k, _ := find(snapshot.ResPods)
	in := snapshot.Object{
		"metadata": map[string]any{"name": "virt-launcher-web-abcde", "namespace": "prod"},
		"status": map[string]any{"phase": "Failed", "containerStatuses": []any{
			map[string]any{"name": "compute", "image": "quay.io/x", "containerID": "cri-o://abc",
				"state":     map[string]any{"terminated": map[string]any{"reason": "OOMKilled", "exitCode": 137, "message": "free text", "containerID": "cri-o://abc"}},
				"lastState": map[string]any{"terminated": map[string]any{"reason": "Error", "exitCode": 1}}},
			map[string]any{"name": "guest-console-log", "state": map[string]any{"running": map[string]any{"startedAt": "2026-11-20T00:00:00Z"}}},
		}},
	}
	out := k.Project(in)
	cs := out.List("status", "containerStatuses")
	if len(cs) != 1 || cs[0].Str("name") != "compute" || cs[0].Str("state", "terminated", "reason") != "OOMKilled" || cs[0].Str("lastState", "terminated", "reason") != "Error" {
		t.Fatalf("container statuses: %v", cs)
	}
	for _, gone := range [][]string{{"image"}, {"containerID"}, {"state", "terminated", "message"}, {"state", "terminated", "exitCode"}, {"state", "running"}} {
		if cs[0].Has(gone...) {
			t.Errorf("%v survived the projection", gone)
		}
	}
}
