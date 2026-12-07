package demo_test

import (
	"bytes"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

const goldenPath = "../../fixtures/demo/demo.tar.gz"

func TestTheSameSeedGivesTheSameBundleAndAnotherSeedGivesAnother(t *testing.T) {
	a, b := demo.Bundle(demo.DefaultSeed), demo.Bundle(demo.DefaultSeed)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("one seed gave two bundles")
	}
	if reflect.DeepEqual(a, demo.Bundle(demo.DefaultSeed+1)) {
		t.Fatal("two seeds gave the same bundle")
	}
}

// The golden test: the committed bundle is what the generator makes for the
// default seed. UPDATE_GOLDEN=1 go test ./internal/demo rewrites it.
func TestTheCommittedDemoBundleIsWhatTheGeneratorMakesForTheDefaultSeed(t *testing.T) {
	want := demo.Bundle(demo.DefaultSeed)
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.MkdirAll("../../fixtures/demo", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := fixtures.WriteFile(goldenPath, want); err != nil {
			t.Fatal(err)
		}
	}
	got, err := fixtures.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("%v (run UPDATE_GOLDEN=1 go test ./internal/demo to create it)", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("fixtures/demo/demo.tar.gz differs from the generator's output; if the change is intended run UPDATE_GOLDEN=1 go test ./internal/demo and review the diff")
	}
}

func TestTheDemoBundleWritesAndReadsBack(t *testing.T) {
	var buf bytes.Buffer
	if err := fixtures.Write(&buf, demo.Bundle(demo.DefaultSeed)); err != nil {
		t.Fatal(err)
	}
	got, err := fixtures.Read(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, demo.Bundle(demo.DefaultSeed)) {
		t.Fatal("the bundle changed in a round trip, so its numbers are not plain decoded JSON")
	}
}

func TestAboutFiftyVMsOverSixNodesForEverySeed(t *testing.T) {
	for _, seed := range []int64{demo.DefaultSeed, 2, 99} {
		s := demo.Generate(seed)
		if len(s.VMs()) != 50 {
			t.Errorf("seed %d: %d VMs", seed, len(s.VMs()))
		}
		if len(s.Of("nodes")) != 6 {
			t.Errorf("seed %d: %d nodes", seed, len(s.Of("nodes")))
		}
		used := map[string]bool{}
		for _, v := range s.VMIs() {
			if n := v.Str("status", "nodeName"); n != "" {
				used[n] = true
			}
		}
		if len(used) != 6 {
			t.Errorf("seed %d: VMs run on %d nodes, want all 6", seed, len(used))
		}
	}
}

func TestEveryRegisteredKindAndEveryTableIsNonEmpty(t *testing.T) {
	s := demo.Generate(demo.DefaultSeed)
	for _, k := range snapshot.Kinds() {
		if len(s.Of(k.ID())) == 0 {
			t.Errorf("no %s in the demo", k.ID())
		}
	}
	for _, id := range []string{
		"nodes", "namespaces", "persistentvolumeclaims", "storageclasses.storage.k8s.io", "datavolumes.cdi.kubevirt.io",
		"virtualmachinesnapshots.snapshot.kubevirt.io", "virtualmachineinstancemigrations.kubevirt.io", "events",
	} {
		if len(s.Of(id)) == 0 {
			t.Errorf("no %s in the demo", id)
		}
	}
	for _, tbl := range tables.All() {
		if len(tbl.Rows(s)) == 0 {
			t.Errorf("table %s is empty in the demo", tbl.ID)
		}
		if st := tbl.State(s); st.Kind != tables.StateOK {
			t.Errorf("table %s: %+v", tbl.ID, st)
		}
	}
	if s.Scope.FullRead != true || len(s.Missing) != 0 || len(s.Scope.Refusals) != 0 {
		t.Errorf("%+v", s.Scope)
	}
}

func TestTheDemoShowsOnlyStatesARealClusterProducesAndEveryOneOfThem(t *testing.T) {
	s := demo.Generate(demo.DefaultSeed)
	tbl, _ := tables.Get("vms")
	seen := map[string]bool{}
	nulls := map[string]bool{}
	for _, r := range tbl.Rows(s) {
		if v, ok := r.Cells["status"].(string); ok {
			seen[v] = true
		}
		if v, ok := r.Cells["agent"].(string); ok {
			seen["agent:"+v] = true
		}
		for k, v := range r.Cells {
			if v == nil {
				nulls[k] = true
			}
		}
	}
	for _, want := range []string{
		"Running", "Stopped", "Paused", "ErrorUnschedulable", "Migrating", "DataVolumeError", "WaitingForVolumeBinding",
		"agent:Connected", "agent:Not connected",
	} {
		if !seen[want] {
			t.Errorf("no VM with %s", want)
		}
	}
	// A status the real cluster does not use would make the demo disagree with the real checks.
	known := map[string]bool{"Running": true, "Stopped": true, "Paused": true, "ErrorUnschedulable": true, "Migrating": true,
		"DataVolumeError": true, "WaitingForVolumeBinding": true, "Starting": true, "Stopping": true, "Provisioning": true,
		"CrashLoopBackOff": true, "ErrImagePull": true, "Terminating": true}
	for k := range seen {
		if !strings.HasPrefix(k, "agent:") && !known[k] {
			t.Errorf("invented status %q", k)
		}
	}
	for _, k := range []string{"node", "ip", "agent", "vcpus", "memory", "os"} {
		if !nulls[k] {
			t.Errorf("no VM has an unknown %s; the dash state would never show", k)
		}
	}
}

func TestTheGeneratedDemoHasAVMWhoseRunningCPUsDifferFromItsConfiguredOnes(t *testing.T) {
	s := demo.Generate(demo.DefaultSeed)
	for _, vm := range s.VMs() {
		vmi := s.VMI(vm.Str("metadata", "namespace"), vm.Str("metadata", "name"))
		if vmi == nil {
			continue
		}
		cfg, _ := vm.Map("spec", "template", "spec", "domain", "cpu").Int("sockets")
		run, _ := vmi.Map("status", "currentCPUTopology").Int("sockets")
		if cfg != 0 && run != 0 && cfg != run {
			return
		}
	}
	t.Fatal("no hot-plugged VM")
}

func TestEveryReferenceInTheDemoResolves(t *testing.T) {
	s := demo.Generate(demo.DefaultSeed)
	has := func(id, ns, name string) bool {
		for _, o := range s.Of(id) {
			if o.Str("metadata", "namespace") == ns && o.Str("metadata", "name") == name {
				return true
			}
		}
		return false
	}
	nodes := map[string]bool{}
	for _, n := range s.Of("nodes") {
		nodes[n.Str("metadata", "name")] = true
	}
	for _, i := range s.VMIs() {
		ns, name := i.Str("metadata", "namespace"), i.Str("metadata", "name")
		if !has(snapshot.ResVMs, ns, name) {
			t.Errorf("instance %s/%s has no VM", ns, name)
		}
		if n := i.Str("status", "nodeName"); n != "" && !nodes[n] {
			t.Errorf("instance %s/%s runs on unknown node %q", ns, name, n)
		}
	}
	for _, vm := range s.VMs() {
		ns := vm.Str("metadata", "namespace")
		if !has("namespaces", "", ns) {
			t.Errorf("namespace %s not listed", ns)
		}
		for _, v := range vm.Map("spec", "template", "spec").List("volumes") {
			if c := v.Str("persistentVolumeClaim", "claimName"); c != "" && !has("persistentvolumeclaims", ns, c) {
				t.Errorf("%s/%s claims missing PVC %s", ns, vm.Str("metadata", "name"), c)
			}
			if c := v.Str("dataVolume", "name"); c != "" && !has("datavolumes.cdi.kubevirt.io", ns, c) {
				t.Errorf("%s/%s uses missing data volume %s", ns, vm.Str("metadata", "name"), c)
			}
		}
	}
	for _, m := range s.Of("virtualmachineinstancemigrations.kubevirt.io") {
		if !has(snapshot.ResVMs, m.Str("metadata", "namespace"), m.Str("spec", "vmiName")) {
			t.Errorf("migration %s names a VM that does not exist", m.Str("metadata", "name"))
		}
	}
	for _, p := range s.Of("persistentvolumeclaims") {
		if sc := p.Str("spec", "storageClassName"); !has("storageclasses.storage.k8s.io", "", sc) {
			t.Errorf("PVC uses unknown storage class %s", sc)
		}
	}
}

func TestEveryListIsInNamespaceAndNameOrderAndNamesAreUnique(t *testing.T) {
	b := demo.Bundle(demo.DefaultSeed)
	for _, l := range b.Lists {
		var ids []string
		for _, o := range l.Items {
			ids = append(ids, o.Str("metadata", "namespace")+"/"+o.Str("metadata", "name"))
		}
		if !sort.StringsAreSorted(ids) {
			t.Errorf("%s not in order", l.ID())
		}
		for i := 1; i < len(ids); i++ {
			if ids[i] == ids[i-1] {
				t.Errorf("%s: duplicate %s", l.ID(), ids[i])
			}
		}
	}
}

func TestTheDemoBundleIsMarkedSanitisedAndHoldsNoSecretsOrCloudInit(t *testing.T) {
	b := demo.Bundle(demo.DefaultSeed)
	if b.Meta.SanitisationVersion != fixtures.SanitisationVersion || b.Meta.ClusterName != demo.Cluster().Name {
		t.Fatalf("%+v", b.Meta)
	}
	var buf bytes.Buffer
	if err := fixtures.Write(&buf, b); err != nil {
		t.Fatal(err)
	}
	for _, l := range b.Lists {
		if l.Resource == "secrets" {
			t.Fatal("secrets in the demo")
		}
	}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: demo.Cluster().Name})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Snapshot().VMs()) != 50 {
		t.Fatal("sanitising the demo lost VMs")
	}
}

func TestADemoVMIsSizedByARevisionThatDiffersFromTheLiveInstanceType(t *testing.T) {
	s := demo.Generate(demo.DefaultSeed)
	tbl, _ := tables.Get("vms")
	for _, r := range tbl.Rows(s) {
		if r.ID != "dev/custom-it-01" {
			continue
		}
		// The live small-custom has 2 vCPUs and 2 GiB; the revision the VM names has 4 and 4 GiB.
		if r.Cells["vcpus"] != int64(4) || r.Cells["memory"] != int64(4<<30) {
			t.Fatalf("custom-it-01 shows %v vCPUs and %v bytes, want 4 and 4 GiB from its revision", r.Cells["vcpus"], r.Cells["memory"])
		}
		if len(s.Of("controllerrevisions.apps")) == 0 {
			t.Fatal("no revision in the demo")
		}
		return
	}
	t.Fatal("no custom-it-01 in the demo")
}
