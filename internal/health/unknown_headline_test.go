package health

import (
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// a second running VM, in namespace ops, next to the healthy world's prod/web.
func withOpsVM(w *world) {
	w.extra[snapshot.ResVMs] = append(w.extra[snapshot.ResVMs], snapshot.Object{
		"metadata": M{"namespace": "ops", "name": "db"}, "spec": M{"runStrategy": "Always"}, "status": M{"printableStatus": "Running"}})
	w.extra[snapshot.ResVMIs] = append(w.extra[snapshot.ResVMIs], snapshot.Object{
		"metadata": M{"namespace": "ops", "name": "db"}, "status": M{"phase": "Running", "nodeName": "node-1"}})
}

func TestBK001SaysInTheSameSentenceHowManyMoreVMsCouldNotBeChecked(t *testing.T) {
	w := healthy()
	noSnapshots(w)
	withOpsVM(w)
	// a completed backup of ops that has no time: ops/db cannot be aged, so it is not known; prod/web has none.
	w.extra[idVeleroBackups] = []snapshot.Object{{"metadata": M{"namespace": "openshift-adp", "name": "b"}, "spec": M{"includedNamespaces": L{"ops"}}, "status": M{"phase": "Completed"}}}
	findings, notices := w.run(t, "BK001")
	if len(findings) != 1 || len(notices) != 1 {
		t.Fatalf("%d findings, %d notices: %+v %v", len(findings), len(notices), findings, notices)
	}
	if !contains(findings[0].Message, "1 more running VM could not be checked, so this may not be all of them.") {
		t.Errorf("the finding does not say that another VM could not be checked: %q", findings[0].Message)
	}
}

func TestBK001SaysNothingExtraWhenEveryRunningVMWasChecked(t *testing.T) {
	w := healthy()
	noSnapshots(w)
	dpa(w)
	findings, _ := w.run(t, "BK001")
	if len(findings) != 1 || contains(findings[0].Message, "could not be checked") {
		t.Errorf("%+v", findings)
	}
}

func TestNW001SaysHowManyMoreInterfacesCouldNotBeCheckedInEachFindingThatCountsVMs(t *testing.T) {
	fakeTables = map[string]Table{}
	old := TableSource
	TableSource = func(_ *snapshot.Snapshot, id string) Table { return fakeTables[id] }
	defer func() { TableSource = old }()
	w := healthy()
	withTable("netPolicies", TableOK,
		nwRow("prod", "web", "default", "Pod network", "No policy VirtLens can see", ""),
		nwRow("prod", "db", "default", "Secondary network", "Not enforceable here", ""),
		nwDirs(nwRow("prod", "app", "default", "Pod network", "Policy selects it", ""), dirNone, dirSel),
		nwRow("prod", "odd", "default", "Pod network", "Not known", "A reason."))(w)
	findings, _ := w.run(t, "NW001")
	if len(findings) != 3 {
		t.Fatalf("%d findings: %+v", len(findings), findings)
	}
	for _, f := range findings {
		if !contains(f.Message, "1 more VM interface could not be checked, so this may not be all of them.") {
			t.Errorf("%s: %q", f.Variant, f.Message)
		}
	}
}

func TestNR003SaysHowManyMoreDisksCouldNotBeChecked(t *testing.T) {
	runT22(t, []tcase{{name: "a host disk beside a disk whose class is not among those read", id: "NR003",
		edit:     withTable("disks", TableOK, diskRow("web", "", "", "hostDisk", "node-1"), diskRow("web", "ghost", "ReadWriteOnce", "persistentVolumeClaim", "node-1")),
		findings: 1, notice: true, in: said("1 more disk of a running VM could not be checked, so this may not be all of them.")}})
}

const stillCouldNot = "could not be checked, so this may not be all of them."

func TestNR001SaysHowManyMoreWorkersCouldNotBeChecked(t *testing.T) {
	runT22(t, []tcase{{name: "one worker is covered by a check with no phase, the other by none", id: "NR001",
		edit: both(workers(2), func(w *world) {
			set(w.nodes[0], "node-1", "metadata", "labels", "kubernetes.io/hostname")
			set(w.nodes[1], "node-2", "metadata", "labels", "kubernetes.io/hostname")
			onlyCheck(nhcObject("quiet", "", M{"matchLabels": M{"kubernetes.io/hostname": "node-1"}}))(w)
			w.addVM(w.clone("prod", "web2", func(vm, vmi map[string]any) { set(vmi, "node-2", "status", "nodeName") }))
		}),
		findings: 1, notice: true, in: said("1 more worker that runs VMs " + stillCouldNot)}})
}

func TestNR002SaysHowManyMoreRunningVMsCouldNotBeChecked(t *testing.T) {
	runT22(t, []tcase{{name: "a Manual VM beside one with no run strategy", id: "NR002",
		edit: both(runStrategy("Manual"), func(w *world) {
			w.addVM(w.clone("prod", "web2", func(vm, vmi map[string]any) { del(vm, "spec", "runStrategy") }))
		}),
		findings: 1, notice: true, in: said("1 more running VM " + stillCouldNot)}})
}

func TestVM006SaysHowManyMoreRunningVMsCouldNotBeChecked(t *testing.T) {
	runT22(t, []tcase{{name: "a VM with more vCPUs than its node has cores beside one whose node is not read", id: "VM006",
		edit: both(func(w *world) { w.nodes[0]["status"] = M{"allocatable": M{"cpu": "1"}} }, func(w *world) {
			w.addVM(w.clone("prod", "web2", func(vm, vmi map[string]any) { set(vmi, "ghost", "status", "nodeName") }))
		}),
		findings: 1, notice: true, in: said("1 more running VM " + stillCouldNot)}})
}

// two VMs of a limited user: prod/web is in a group that reports its disk not protected, ops/db has a disk no group of theirs lists.
func opsVMWithADisk(w *world) {
	w.addVM(w.clone("ops", "db", nil))
	set(w.extra[snapshot.ResVMs][len(w.extra[snapshot.ResVMs])-1], L{M{"name": "db-disk", "persistentVolumeClaim": M{"claimName": "db-disk"}}}, "spec", "template", "spec", "volumes")
	w.scope = snapshot.Scope{Namespaces: []string{"prod", "ops"}}
}

func TestDR001SaysHowManyMoreVMsCouldNotBeChecked(t *testing.T) {
	runT22(t, []tcase{{name: "a disk reported not protected beside a VM whose group may be outside the user's namespaces", id: "DR001",
		edit:     both(claims("disk"), group("Primary", "5m", listed("disk", "False", time.Minute)), opsVMWithADisk),
		findings: 1, notice: true, in: said("1 more VM " + stillCouldNot)}})
}

func TestDR002SaysHowManyMoreDisksCouldNotBeChecked(t *testing.T) {
	runT22(t, []tcase{{name: "a clone whose class does not force flattening beside one whose class is not found", id: "DR002",
		edit: both(claims("disk", "d2"), group("Primary", "5m", listed("disk", "False", time.Minute), listed("d2", "False", time.Minute)), cloneOf("c", M{}), func(w *world) {
			w.extra[idPVC] = append(w.extra[idPVC], snapshot.Object{"metadata": M{"namespace": "prod", "name": "d2"}, "spec": M{"storageClassName": "rbd", "dataSourceRef": M{"kind": "VolumeSnapshot", "name": "gold"}}})
			w.extra[idVR] = append(w.extra[idVR], snapshot.Object{"metadata": M{"namespace": "prod", "name": "d2"}, "spec": M{"volumeReplicationClass": "ghost", "dataSource": M{"kind": "PersistentVolumeClaim", "name": "d2"}}})
		}),
		findings: 1, notice: true, in: said("1 more disk " + stillCouldNot)}})
}
