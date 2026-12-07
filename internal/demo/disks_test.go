package demo_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func TestTheDemoHasHotPlugVolumesAClaimStillBindingAndTheHyperConvergedSetting(t *testing.T) {
	for _, seed := range []int64{demo.DefaultSeed, 2, 99} {
		s := demo.Generate(seed)
		hot := 0
		for _, vmi := range s.VMIs() {
			for _, st := range vmi.List("status", "volumeStatus") {
				if st.Has("hotplugVolume") {
					hot++
					if vmi.Str("status", "phase") != "Running" {
						t.Errorf("seed %d: a hot-plug volume on %s, which is not running", seed, vmi.Str("metadata", "name"))
					}
				}
			}
		}
		if hot == 0 {
			t.Errorf("seed %d: no hot-plug volume in the demo", seed)
		}
		binding := 0
		for _, pvc := range s.Of("persistentvolumeclaims") {
			if pvc.Str("status", "phase") == "Pending" && !pvc.Has("status", "capacity") {
				binding++
			}
		}
		if binding == 0 {
			t.Errorf("seed %d: no claim waiting to bind", seed)
		}
		if kv := s.Of("kubevirts.kubevirt.io"); len(kv) != 1 || kv[0].Str("spec", "configuration", "cpuModel") == "" {
			t.Errorf("seed %d: KubeVirt objects %v", seed, kv)
		}
		h := s.Of("hyperconvergeds.hco.kubevirt.io")
		if len(h) != 1 || h[0].Str("metadata", "namespace") != "openshift-cnv" {
			t.Fatalf("seed %d: HyperConverged objects %v", seed, h)
		}
		if n, ok := h[0].Int("spec", "higherWorkloadDensity", "memoryOvercommitPercentage"); !ok || n < 100 {
			t.Errorf("seed %d: overcommit %d %v", seed, n, ok)
		}
	}
}

func TestEveryDemoVolumeTheVMsNameHasItsClaimSoNoRowIsOrphanedByTheGenerator(t *testing.T) {
	s := demo.Generate(demo.DefaultSeed)
	claims := map[string]bool{}
	for _, c := range s.Of("persistentvolumeclaims") {
		claims[c.Str("metadata", "namespace")+"/"+c.Str("metadata", "name")] = true
	}
	for _, vm := range s.VMs() {
		for _, v := range vm.List("spec", "template", "spec", "volumes") {
			name := v.Str("persistentVolumeClaim", "claimName")
			if name == "" {
				name = v.Str("dataVolume", "name")
			}
			if name != "" && !claims[vm.Str("metadata", "namespace")+"/"+name] {
				t.Errorf("%s/%s: volume %s names claim %s, which the demo does not hold", vm.Str("metadata", "namespace"), vm.Str("metadata", "name"), v.Str("name"), name)
			}
		}
	}
}

func TestTheVolumesAndTuningEdgeCasesExist(t *testing.T) {
	edge := demo.EdgeBundles()
	vols, tune := edge["volumes"], edge["tuning"]
	if vols == nil || tune == nil {
		t.Fatalf("edge cases volumes %v tuning %v", vols != nil, tune != nil)
	}
	s := vols.Snapshot()
	if len(s.VMs()) < 4 || len(s.Of("persistentvolumeclaims")) < 3 || len(s.Of("datavolumes.cdi.kubevirt.io")) < 1 {
		t.Errorf("volumes: %d VMs, %d claims, %d data volumes", len(s.VMs()), len(s.Of("persistentvolumeclaims")), len(s.Of("datavolumes.cdi.kubevirt.io")))
	}
	ts := tune.Snapshot()
	if len(ts.VMs()) < 3 || len(ts.Of(snapshot.ResClusterInstancetypes)) < 1 || len(ts.Of("hyperconvergeds.hco.kubevirt.io")) != 1 {
		t.Errorf("tuning: %d VMs, %d instance types, %d HyperConverged", len(ts.VMs()), len(ts.Of(snapshot.ResClusterInstancetypes)), len(ts.Of("hyperconvergeds.hco.kubevirt.io")))
	}
}

func TestEveryDemoInstanceCarriesTheCPUModelAndMemoryRequestAClusterWritesIntoIt(t *testing.T) {
	s := demo.Generate(demo.DefaultSeed)
	for _, vmi := range s.VMIs() {
		name := vmi.Str("metadata", "name")
		if vmi.Str("spec", "domain", "cpu", "model") == "" {
			t.Errorf("%s: no spec.domain.cpu.model; KubeVirt writes one into every instance", name)
		}
		if vmi.Str("status", "nodeName") != "" && vmi.Str("status", "memory", "guestRequested") == "" {
			t.Errorf("%s: a running instance with no status.memory.guestRequested", name)
		}
	}
}
