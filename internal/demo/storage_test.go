package demo_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
)

func TestTheStorageEdgeCasesExist(t *testing.T) {
	cases := demo.EdgeBundles()
	for _, name := range []string{"storage-shared-pool", "mtv-orphan"} {
		if cases[name] == nil {
			t.Errorf("no edge case %q", name)
		}
	}
}

func TestTheDemoHoldsEveryStorageKindAndEveryStorageReferenceResolves(t *testing.T) {
	s := demo.Generate(demo.DefaultSeed)
	for _, id := range []string{"persistentvolumeclaims", "persistentvolumes", "storageclasses.storage.k8s.io", "storageprofiles.cdi.kubevirt.io", "datavolumes.cdi.kubevirt.io",
		"datasources.cdi.kubevirt.io", "dataimportcrons.cdi.kubevirt.io", "plans.forklift.konveyor.io", "migrations.forklift.konveyor.io"} {
		if len(s.Of(id)) == 0 {
			t.Errorf("no %s in the demo", id)
		}
	}
	has := func(id, ns, name string) bool {
		for _, o := range s.Of(id) {
			if o.Str("metadata", "namespace") == ns && o.Str("metadata", "name") == name {
				return true
			}
		}
		return false
	}
	for _, pv := range s.Of("persistentvolumes") {
		if c := pv.Str("spec", "claimRef", "name"); !has("persistentvolumeclaims", pv.Str("spec", "claimRef", "namespace"), c) {
			t.Errorf("volume %s names claim %s, which does not exist", pv.Str("metadata", "name"), c)
		}
	}
	for _, p := range s.Of("persistentvolumeclaims") {
		if v := p.Str("spec", "volumeName"); v != "" && !has("persistentvolumes", "", v) {
			t.Errorf("claim %s names volume %s, which does not exist", p.Str("metadata", "name"), v)
		}
	}
	for _, c := range s.Of("storageclasses.storage.k8s.io") {
		if !has("storageprofiles.cdi.kubevirt.io", "", c.Str("metadata", "name")) {
			t.Errorf("class %s has no storage profile", c.Str("metadata", "name"))
		}
	}
	for _, d := range s.Of("datasources.cdi.kubevirt.io") {
		if n := d.Str("spec", "source", "pvc", "name"); n != "" && !has("persistentvolumeclaims", d.Str("spec", "source", "pvc", "namespace"), n) {
			t.Errorf("data source %s names claim %s, which does not exist", d.Str("metadata", "name"), n)
		}
	}
	for _, c := range s.Of("dataimportcrons.cdi.kubevirt.io") {
		ns := c.Str("metadata", "namespace")
		if !has("datasources.cdi.kubevirt.io", ns, c.Str("spec", "managedDataSource")) {
			t.Errorf("cron %s manages a data source that does not exist", c.Str("metadata", "name"))
		}
		if !has("persistentvolumeclaims", c.Str("status", "lastImportedPVC", "namespace"), c.Str("status", "lastImportedPVC", "name")) {
			t.Errorf("cron %s last imported a claim that does not exist", c.Str("metadata", "name"))
		}
		if !has("namespaces", "", ns) {
			t.Errorf("namespace %s is not listed", ns)
		}
	}
	// The demo's MTV objects are a plan that is executing and its running migration.
	var executing bool
	for _, p := range s.Of("plans.forklift.konveyor.io") {
		for _, c := range p.List("status", "conditions") {
			executing = executing || c.Str("type") == "Executing" && c.Str("status") == "True"
		}
	}
	if !executing {
		t.Error("no migration in flight in the demo")
	}
}
