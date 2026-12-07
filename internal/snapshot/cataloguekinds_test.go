package snapshot_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The ids are written out, not taken from constants, so a test fails on a
// misspelt plural or group as well as on a missing kind.
func TestTheCatalogueKindsAreRegisteredWithTheirGroupsVersionsAndScopes(t *testing.T) {
	for _, want := range []struct {
		id, group, version, resource string
		namespaced                   bool
	}{
		{"templates.template.openshift.io", "template.openshift.io", "v1", "templates", true},
		{"virtualmachinepreferences.instancetype.kubevirt.io", "instancetype.kubevirt.io", "v1beta1", "virtualmachinepreferences", true},
		{"virtualmachineclusterpreferences.instancetype.kubevirt.io", "instancetype.kubevirt.io", "v1beta1", "virtualmachineclusterpreferences", false},
		{"resourcequotas", "", "v1", "resourcequotas", true},
		{"limitranges", "", "v1", "limitranges", true},
		{"events", "", "v1", "events", true},
		{"virtualmachineinstancemigrations.kubevirt.io", "kubevirt.io", "v1", "virtualmachineinstancemigrations", true},
		{"plans.forklift.konveyor.io", "forklift.konveyor.io", "v1beta1", "plans", true},
		{"migrations.forklift.konveyor.io", "forklift.konveyor.io", "v1beta1", "migrations", true},
		{"providers.forklift.konveyor.io", "forklift.konveyor.io", "v1beta1", "providers", true},
		{"hyperconvergeds.hco.kubevirt.io", "hco.kubevirt.io", "v1beta1", "hyperconvergeds", true},
		{"kubevirts.kubevirt.io", "kubevirt.io", "v1", "kubevirts", true},
		{"cdis.cdi.kubevirt.io", "cdi.kubevirt.io", "v1beta1", "cdis", false},
		{"ssps.ssp.kubevirt.io", "ssp.kubevirt.io", "v1beta2", "ssps", true},
		{"networkaddonsconfigs.networkaddonsoperator.network.kubevirt.io", "networkaddonsoperator.network.kubevirt.io", "v1", "networkaddonsconfigs", false},
		{"hostpathprovisioners.hostpathprovisioner.kubevirt.io", "hostpathprovisioner.kubevirt.io", "v1beta1", "hostpathprovisioners", false},
		{"forkliftcontrollers.forklift.konveyor.io", "forklift.konveyor.io", "v1beta1", "forkliftcontrollers", true},
		{"dataprotectionapplications.oadp.openshift.io", "oadp.openshift.io", "v1alpha1", "dataprotectionapplications", true},
		{"nmstates.nmstate.io", "nmstate.io", "v1", "nmstates", false},
		{"kubedeschedulers.operator.openshift.io", "operator.openshift.io", "v1", "kubedeschedulers", true},
		{"clusterserviceversions.operators.coreos.com", "operators.coreos.com", "v1alpha1", "clusterserviceversions", true},
	} {
		k, ok := find(want.id)
		if !ok {
			t.Errorf("%s is not registered", want.id)
			continue
		}
		if k.Group != want.group || k.Version != want.version || k.Resource != want.resource || k.Namespaced != want.namespaced {
			t.Errorf("%s registered as %+v", want.id, k)
		}
		// HyperConverged and KubeVirt are registered by the CPU and Memory tables, which
		// read the one object of each in openshift-cnv; the operators table reads them there too.
		wantNS := ""
		if want.id == "hyperconvergeds.hco.kubevirt.io" || want.id == "kubevirts.kubevirt.io" {
			wantNS = "openshift-cnv"
		}
		if k.Namespace != wantNS {
			t.Errorf("%s is read in %q, want %q", want.id, k.Namespace, wantNS)
		}
	}
}

func TestEachKindIsRegisteredOnceSoTheInstanceTypeKindsOfTheVMsTableAreReused(t *testing.T) {
	seen := map[string]int{}
	for _, k := range snapshot.Kinds() {
		seen[k.ID()]++
	}
	for id, n := range seen {
		if n != 1 {
			t.Errorf("%s registered %d times", id, n)
		}
	}
	for _, id := range []string{snapshot.ResInstancetypes, snapshot.ResClusterInstancetypes} {
		if seen[id] != 1 {
			t.Errorf("%s registered %d times", id, seen[id])
		}
	}
}

func TestOnlyVMTemplatesAndNotCopiedClusterServiceVersionsAreListed(t *testing.T) {
	if k, _ := find("templates.template.openshift.io"); k.LabelSelector != "template.kubevirt.io/type" {
		t.Errorf("templates are listed with selector %q: every OpenShift Template on the cluster would be read, not the VM templates", k.LabelSelector)
	}
	// OLM copies a global operator's CSV into every namespace; the copies carry olm.copiedFrom.
	if k, _ := find("clusterserviceversions.operators.coreos.com"); k.LabelSelector != "!olm.copiedFrom" {
		t.Errorf("CSVs are listed with selector %q: one copy per namespace would be read", k.LabelSelector)
	}
}

func TestATemplateIsKeptAsItsLabelsParametersAndTheSizeOfItsVM(t *testing.T) {
	k, ok := find("templates.template.openshift.io")
	if !ok || k.Project == nil {
		t.Fatal("templates have no projection, so the whole VM spec of every template would be stored and captured")
	}
	in := snapshot.Object{
		"metadata": map[string]any{
			"name": "rhel9-server-small", "namespace": "openshift", "uid": "u-1", "creationTimestamp": "2026-10-01T10:00:00Z",
			"labels": map[string]any{
				"os.template.kubevirt.io/rhel9.6": "true", "workload.template.kubevirt.io/server": "true",
				"flavor.template.kubevirt.io/small": "true", "template.kubevirt.io/type": "base", "team": "payroll"},
			"annotations": map[string]any{
				"name.os.template.kubevirt.io/rhel9.6": "Red Hat Enterprise Linux 9.0 or higher", "template.kubevirt.io/deprecated": "true",
				"description": "free text", "template.kubevirt.io/editable": "/objects[0].spec"},
		},
		"parameters": []any{map[string]any{"name": "NAME", "value": "x", "description": "d"}, map[string]any{"name": "MEMORY", "value": "4Gi", "generate": "expression"}},
		"objects": []any{
			map[string]any{"kind": "VirtualMachine", "metadata": map[string]any{"name": "${NAME}"}, "spec": map[string]any{
				"dataVolumeTemplates": []any{map[string]any{"x": "y"}},
				"template": map[string]any{"spec": map[string]any{"domain": map[string]any{
					"cpu": map[string]any{"sockets": float64(1), "cores": float64(2), "threads": float64(1)}, "memory": map[string]any{"guest": "${MEMORY}"},
					"devices": map[string]any{"rng": map[string]any{}}}, "volumes": []any{map[string]any{"name": "root"}}}}}},
			map[string]any{"kind": "Service", "metadata": map[string]any{"name": "svc"}},
		},
	}
	out := k.Project(in)
	if out.Str("metadata", "name") != "rhel9-server-small" || out.Str("metadata", "namespace") != "openshift" {
		t.Fatalf("lost the name: %v", out)
	}
	for _, key := range []string{"os.template.kubevirt.io/rhel9.6", "workload.template.kubevirt.io/server", "flavor.template.kubevirt.io/small", "template.kubevirt.io/type"} {
		if !out.Has("metadata", "labels", key) {
			t.Errorf("label %s was dropped", key)
		}
	}
	if out.Has("metadata", "labels", "team") || out.Has("metadata", "annotations", "description") || out.Has("metadata", "uid") {
		t.Errorf("free text or an id survived: %v", out["metadata"])
	}
	if out.Str("metadata", "annotations", "name.os.template.kubevirt.io/rhel9.6") == "" || out.Str("metadata", "annotations", "template.kubevirt.io/deprecated") != "true" {
		t.Errorf("annotations: %v", out["metadata"])
	}
	if p := out.List("parameters"); len(p) != 2 || p[1].Str("name") != "MEMORY" || p[1].Str("value") != "4Gi" || p[0].Has("description") {
		t.Errorf("parameters: %v", p)
	}
	objs := out.List("objects")
	if len(objs) != 1 || objs[0].Str("kind") != "VirtualMachine" {
		t.Fatalf("objects: %v", objs)
	}
	dom := objs[0].Map("spec", "template", "spec", "domain")
	if cores, _ := dom.Int("cpu", "cores"); cores != 2 || dom.Str("memory", "guest") != "${MEMORY}" {
		t.Errorf("the VM's size: %v", dom)
	}
	if dom.Has("devices") || objs[0].Has("spec", "dataVolumeTemplates") || objs[0].Has("spec", "template", "spec", "volumes") {
		t.Errorf("more of the VM than its size was kept: %v", objs[0])
	}
}

func TestAnEventIsKeptAsWhatTheEventsTableReads(t *testing.T) {
	k, ok := find("events")
	if !ok || k.Project == nil {
		t.Fatal("events have no projection")
	}
	in := snapshot.Object{
		"metadata": map[string]any{"name": "vm1.abc", "namespace": "prod", "uid": "u-1", "resourceVersion": "5", "creationTimestamp": "2026-11-19T08:00:00Z", "managedFields": []any{}},
		"type":     "Warning", "reason": "FailedScheduling", "message": "0/6 nodes are available", "count": float64(3),
		"firstTimestamp": "2026-11-19T07:00:00Z", "lastTimestamp": "2026-11-19T08:00:00Z", "eventTime": nil,
		"involvedObject":     map[string]any{"kind": "VirtualMachineInstance", "name": "vm1", "namespace": "prod", "uid": "u-2", "resourceVersion": "9", "fieldPath": "spec"},
		"source":             map[string]any{"component": "virt-controller", "host": "node-1"},
		"reportingComponent": "x", "reportingInstance": "node-1", "action": "a", "related": map[string]any{"name": "r"},
		"series": map[string]any{"count": float64(7), "lastObservedTime": "2026-11-19T08:30:00.000000Z"},
	}
	out := k.Project(in)
	for path, want := range map[string]string{
		"metadata/name": "vm1.abc", "metadata/namespace": "prod", "type": "Warning", "reason": "FailedScheduling", "message": "0/6 nodes are available",
		"lastTimestamp": "2026-11-19T08:00:00Z", "firstTimestamp": "2026-11-19T07:00:00Z",
		"involvedObject/kind": "VirtualMachineInstance", "involvedObject/name": "vm1", "source/component": "virt-controller", "source/host": "node-1",
		"series/lastObservedTime": "2026-11-19T08:30:00.000000Z",
	} {
		if got := out.Str(splitPath(path)...); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
	if n, _ := out.Int("count"); n != 3 {
		t.Errorf("count %v", out["count"])
	}
	if n, _ := out.Int("series", "count"); n != 7 {
		t.Errorf("series count %v", out["series"])
	}
	for _, gone := range [][]string{{"metadata", "uid"}, {"metadata", "resourceVersion"}, {"involvedObject", "uid"}, {"involvedObject", "fieldPath"}, {"related"}, {"action"}} {
		if out.Has(gone...) {
			t.Errorf("%v survived the projection", gone)
		}
	}
}

func splitPath(p string) []string {
	var out []string
	cur := ""
	for _, c := range p {
		if c == '/' {
			out = append(out, cur)
			cur = ""
			continue
		}
		cur += string(c)
	}
	return append(out, cur)
}

func ev(name, kind, objName string, at time.Time) snapshot.Object {
	return snapshot.Object{
		"metadata":      map[string]any{"name": name, "namespace": "prod"},
		"lastTimestamp": at.UTC().Format(time.RFC3339), "involvedObject": map[string]any{"kind": kind, "name": objName},
	}
}

func evNames(objs []snapshot.Object) map[string]bool {
	out := map[string]bool{}
	for _, o := range objs {
		out[o.Str("metadata", "name")] = true
	}
	return out
}

func TestEventsAreKeptForTheSixObjectKindsAndOnlyTheLast24Hours(t *testing.T) {
	k, ok := find("events")
	if !ok || k.Select == nil {
		t.Fatal("events have no Select, so every event of every kind in every namespace would be stored")
	}
	now := time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)
	in := []snapshot.Object{
		ev("vm-new", "VirtualMachine", "vm1", now.Add(-time.Hour)),
		ev("vmi-new", "VirtualMachineInstance", "vm1", now.Add(-23*time.Hour)),
		ev("vmim-new", "VirtualMachineInstanceMigration", "kubevirt-migrate-vm-x", now.Add(-time.Minute)),
		ev("dv-new", "DataVolume", "vm1-root", now.Add(-time.Hour)),
		ev("pvc-new", "PersistentVolumeClaim", "vm1-root", now.Add(-time.Hour)),
		ev("pod-launcher", "Pod", "virt-launcher-vm1-abcde", now.Add(-time.Hour)),
		ev("pod-other", "Pod", "web-5f7c", now.Add(-time.Hour)),
		ev("node", "Node", "node-1", now.Add(-time.Hour)),
		ev("vm-old", "VirtualMachine", "vm1", now.Add(-25*time.Hour)),
		ev("vm-exactly", "VirtualMachine", "vm1", now.Add(-24*time.Hour)),
		{"metadata": map[string]any{"name": "no-time", "namespace": "prod"}, "involvedObject": map[string]any{"kind": "VirtualMachine", "name": "vm1"}},
	}
	got := evNames(k.Select(in, now))
	for _, want := range []string{"vm-new", "vmi-new", "vmim-new", "dv-new", "pvc-new", "pod-launcher", "vm-exactly", "no-time"} {
		if !got[want] {
			t.Errorf("%s was dropped", want)
		}
	}
	for _, gone := range []string{"pod-other", "node", "vm-old"} {
		if got[gone] {
			t.Errorf("%s was kept", gone)
		}
	}
}

func TestAtMost5000EventsAreKeptAndTheNewestWin(t *testing.T) {
	k, _ := find("events")
	if k.Select == nil {
		t.Fatal("events have no Select")
	}
	if snapshot.MaxEvents != 5000 {
		t.Fatalf("MaxEvents %d", snapshot.MaxEvents)
	}
	now := time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)
	var in []snapshot.Object
	for i := range 5003 {
		in = append(in, ev(fmt.Sprintf("e%04d", i), "VirtualMachine", "vm1", now.Add(-time.Duration(i)*time.Second)))
	}
	out := k.Select(in, now)
	if len(out) != 5000 {
		t.Fatalf("%d events kept", len(out))
	}
	got := evNames(out)
	if !got["e0000"] || !got["e4999"] || got["e5000"] || got["e5002"] {
		t.Errorf("the newest 5000 were not the ones kept")
	}
}

func TestEventTimeIsTheLastTimeTheEventHappened(t *testing.T) {
	for name, tc := range map[string]struct {
		o    snapshot.Object
		want string
	}{
		"series":    {snapshot.Object{"series": map[string]any{"lastObservedTime": "2026-11-19T08:30:00.123456Z"}, "lastTimestamp": "2026-11-19T07:00:00Z"}, "2026-11-19T08:30:00.123456Z"},
		"last":      {snapshot.Object{"lastTimestamp": "2026-11-19T07:00:00Z", "firstTimestamp": "2026-11-19T06:00:00Z"}, "2026-11-19T07:00:00Z"},
		"eventTime": {snapshot.Object{"eventTime": "2026-11-19T07:10:00.000000Z", "firstTimestamp": "2026-11-19T06:00:00Z"}, "2026-11-19T07:10:00Z"},
		"first":     {snapshot.Object{"firstTimestamp": "2026-11-19T06:00:00Z"}, "2026-11-19T06:00:00Z"},
		"created":   {snapshot.Object{"metadata": map[string]any{"creationTimestamp": "2026-11-19T05:00:00Z"}}, "2026-11-19T05:00:00Z"},
	} {
		got, ok := snapshot.EventTime(tc.o)
		want, _ := time.Parse(time.RFC3339Nano, tc.want)
		if !ok || !got.Equal(want) {
			t.Errorf("%s: %v %v, want %v", name, got, ok, want)
		}
	}
	if _, ok := snapshot.EventTime(snapshot.Object{"lastTimestamp": "yesterday"}); ok {
		t.Error("a time that does not parse is a time")
	}
}
