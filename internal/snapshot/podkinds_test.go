package snapshot_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Pods are read in every namespace the user may read, so the PVC tables can see
// which claims a pod mounts, and the virt-handler pods are found among them.
func TestPodsAreReadInEveryNamespaceNotOnlyOpenshiftCNV(t *testing.T) {
	k, ok := find(snapshot.ResPods)
	if !ok || !k.Namespaced || k.Namespace != "" || k.LabelSelector != "" {
		t.Fatalf("%+v registered %v: one pods kind, all namespaces, no label selector", k, ok)
	}
	if k.Project == nil {
		t.Fatal("pods have no projection")
	}
}

func TestAPodIsKeptAsNamespaceNameNodePhaseReadyAndTheClaimsItMountsAndNothingElse(t *testing.T) {
	k, _ := find(snapshot.ResPods)
	in := snapshot.Object{
		"metadata": map[string]any{"name": "db-0", "namespace": "acme", "uid": "u-1", "labels": map[string]any{"kubevirt.io": "virt-handler", "app": "db", "pod-template-hash": "x"},
			"annotations": map[string]any{"k8s.v1.cni.cncf.io/network-status": "[{\"ip\":\"10.1.1.1\"}]"}, "ownerReferences": []any{map[string]any{"name": "db"}}},
		"spec": map[string]any{"nodeName": "10.243.0.5", "serviceAccountName": "x",
			"containers": []any{map[string]any{"name": "c", "image": "quay.io/x/y:1", "args": []any{"--password=hunter2"}, "env": []any{map[string]any{"name": "TOKEN", "value": "s3cret"}}}},
			"volumes": []any{
				map[string]any{"name": "data", "persistentVolumeClaim": map[string]any{"claimName": "db-data", "readOnly": false}},
				map[string]any{"name": "cfg", "configMap": map[string]any{"name": "app-config"}},
				map[string]any{"name": "tok", "secret": map[string]any{"secretName": "app-secret"}},
				map[string]any{"name": "scratch", "persistentVolumeClaim": map[string]any{"claimName": "db-scratch"}},
			}},
		"status": map[string]any{"phase": "Running", "podIP": "10.128.0.9", "hostIP": "10.243.0.5",
			"conditions":        []any{map[string]any{"type": "Ready", "status": "True", "message": "free"}, map[string]any{"type": "PodScheduled", "status": "True"}},
			"containerStatuses": []any{map[string]any{"image": "quay.io/x/y:1", "containerID": "cri-o://abc"}}},
	}
	out := k.Project(in)
	if out.Str("metadata", "name") != "db-0" || out.Str("metadata", "namespace") != "acme" || out.Str("spec", "nodeName") != "10.243.0.5" ||
		out.Str("status", "phase") != "Running" || out.Str("metadata", "labels", "kubevirt.io") != "virt-handler" {
		t.Fatalf("lost what the tables read: %v", out)
	}
	if c := out.List("status", "conditions"); len(c) != 1 || c[0].Str("type") != "Ready" || c[0].Str("status") != "True" || c[0].Has("message") {
		t.Fatalf("conditions: %v", out)
	}
	vols := out.List("spec", "volumes")
	var claims []string
	for _, v := range vols {
		claims = append(claims, v.Str("persistentVolumeClaim", "claimName"))
		if len(v) != 1 {
			t.Errorf("a volume keeps only its claim name: %v", v)
		}
	}
	if len(claims) != 2 || claims[0] != "db-data" || claims[1] != "db-scratch" {
		t.Errorf("claim names %v: a config map or secret volume is not a claim", claims)
	}
	for _, gone := range [][]string{{"metadata", "uid"}, {"metadata", "annotations"}, {"metadata", "ownerReferences"}, {"metadata", "labels", "app"}, {"spec", "containers"},
		{"spec", "serviceAccountName"}, {"status", "podIP"}, {"status", "hostIP"}, {"status", "containerStatuses"}} {
		if out.Has(gone...) {
			t.Errorf("%v survived the projection: no env, args, images or addresses are stored", gone)
		}
	}
}
