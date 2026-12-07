package health

import (
	"strings"
	"testing"
)

func noLimits(vm, vmi map[string]any) {
	del(vm, "spec", "template", "spec", "domain", "resources")
	del(vmi, "spec", "domain", "resources")
}

// VM017 is one finding for each namespace, so a namespace of 40 VMs without a
// limit is one line and not 40 that bury the errors and warnings.
func TestVM017IsOneFindingForEachNamespaceAndListsItsVMs(t *testing.T) {
	w := healthy()
	noLimits(w.vm, w.vmi)
	for _, n := range []struct{ ns, name string }{{"prod", "db"}, {"prod", "api"}, {"dev", "build"}} {
		w.addVM(w.clone(n.ns, n.name, noLimits))
	}
	w.addVM(w.clone("dev", "limited", func(vm, vmi map[string]any) {
		set(vm, M{"limits": M{"cpu": "2"}}, "spec", "template", "spec", "domain", "resources")
		set(vmi, M{"limits": M{"cpu": "2"}}, "spec", "domain", "resources")
	}))
	findings, _ := w.run(t, "VM017")
	if len(findings) != 2 {
		t.Fatalf("%d findings, want 2 (prod and dev): %+v", len(findings), findings)
	}
	got := map[string]Finding{}
	for _, f := range findings {
		got[f.Object.Namespace] = f
		if f.Object.Name != "" || f.Severity != SevInfo {
			t.Errorf("object %+v, severity %s: want a set of VMs and info", f.Object, f.Severity)
		}
	}
	prod, dev := got["prod"], got["dev"]
	if len(prod.Related) != 3 || len(dev.Related) != 1 {
		t.Fatalf("related: prod %d, dev %d, want 3 and 1", len(prod.Related), len(dev.Related))
	}
	for _, want := range []string{"3 VMs", "prod/api", "prod/db", "prod/web"} {
		if !strings.Contains(prod.Message, want) {
			t.Errorf("prod message %q does not say %q", prod.Message, want)
		}
	}
	if prod.ID() == dev.ID() || !strings.HasPrefix(prod.ID(), "VM017/") {
		t.Errorf("ids %q and %q must differ", prod.ID(), dev.ID())
	}
}

func TestAVMWithNoLimitIsStillFoundOnItsOwnPageThroughTheNamespaceFinding(t *testing.T) {
	w := healthy()
	noLimits(w.vm, w.vmi)
	res := Run(w.snap())
	var n int
	for _, f := range res.About(kindVM, "prod", "web") {
		if f.CheckID == "VM017" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("the VM's page gets %d VM017 findings, want 1", n)
	}
}
