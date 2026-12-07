package drcover_test

import (
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/drcover"
)

// A disk made from a snapshot has an RBD parent; ceph-csi refuses to enable mirroring on it unless the
// class sets flattenMode to force (research/2026-11-20-t49-dr-and-backup-sources.md). VirtLens cannot read
// the parent, so it reads what makes one.
func cloneWorld(extra ...string) *world {
	w := newWorld(vm("prod", "web", "", "web-disk")).
		add(idSC, sc("ceph-rbd", rbd)).
		add(idVRG, vrg("prod", "g", "Primary", "5m", protectedPVC("prod", "web-disk", "False", time.Minute)))
	w.add(idPVC, pvc("prod", "web-disk", "ceph-rbd", `"dataSourceRef":{"apiGroup":"snapshot.storage.k8s.io","kind":"VolumeSnapshot","name":"gold"}`))
	for _, e := range extra {
		w.add(idVR, e)
	}
	return w
}

func TestADiskMadeFromASnapshotWhoseClassDoesNotForceFlatteningIsFlagged(t *testing.T) {
	for name, class := range map[string]string{"unset": vrc("c", ""), "never": vrc("c", `"flattenMode":"never"`)} {
		w := cloneWorld(vr("prod", "web-disk", "c")).add(idVRC, class)
		cl := w.of(t, "prod", "web").Clones
		if len(cl) != 1 || cl[0].Claim != "web-disk" || cl[0].Flatten != drcover.FlattenNever || len(cl[0].Classes) != 1 || cl[0].Classes[0] != "c" {
			t.Errorf("%s: %+v", name, cl)
		}
	}
}

func TestAClassThatForcesFlatteningClearsIt(t *testing.T) {
	w := cloneWorld(vr("prod", "web-disk", "c")).add(idVRC, vrc("c", `"flattenMode":"force"`))
	cl := w.of(t, "prod", "web").Clones
	if len(cl) != 1 || cl[0].Flatten != drcover.FlattenForce {
		t.Errorf("%+v", cl)
	}
}

func TestWhenTheClassCannotBeFoundTheAnswerIsNotKnownAndSaysWhy(t *testing.T) {
	for name, w := range map[string]*world{
		"no replication object for the claim": cloneWorld().add(idVRC, vrc("c", `"flattenMode":"force"`)),
		"the class is not readable":           cloneWorld(vr("prod", "web-disk", "c")),
	} {
		cl := w.of(t, "prod", "web").Clones
		if len(cl) != 1 || cl[0].Flatten != drcover.FlattenUnknown || cl[0].Why == "" {
			t.Errorf("%s: %+v", name, cl)
		}
	}
}

func TestAGroupReplicationNamesBothClassesAndEitherForcingFlatteningClearsIt(t *testing.T) {
	grp := `{"metadata":{"name":"grp","namespace":"prod"},"spec":{"volumeGroupReplicationClassName":"vgrc","volumeReplicationClassName":"vrc1"},"status":{"persistentVolumeClaimsRefList":[{"name":"web-disk"}]}}`
	for name, c := range map[string]struct {
		vrcParams, vgrcParams, want string
	}{
		"neither": {``, ``, drcover.FlattenNever}, "the volume class": {`"flattenMode":"force"`, ``, drcover.FlattenForce},
		"the group class": {``, `"flattenMode":"force"`, drcover.FlattenForce},
	} {
		w := cloneWorld().add(idVGR, grp).add(idVRC, vrc("vrc1", c.vrcParams)).add(idVGRC, vrc("vgrc", c.vgrcParams))
		cl := w.of(t, "prod", "web").Clones
		if len(cl) != 1 || cl[0].Flatten != c.want || len(cl[0].Classes) != 2 {
			t.Errorf("%s: %+v", name, cl)
		}
	}
}

func TestADataVolumeWithASnapshotSourceMakesACloneAndSoDoesOneThatNamesADataSourceOnASnapshot(t *testing.T) {
	for name, edit := range map[string]func(*world){
		"a source snapshot": func(w *world) {
			w.add(idDV, `{"metadata":{"name":"web-disk","namespace":"prod"},"spec":{"source":{"snapshot":{"name":"gold","namespace":"os"}}}}`)
		},
		"a data source on a snapshot": func(w *world) {
			w.add(idDV, `{"metadata":{"name":"web-disk","namespace":"prod"},"spec":{"sourceRef":{"kind":"DataSource","name":"fedora","namespace":"os"}}}`)
			w.add(idDS, `{"metadata":{"name":"fedora","namespace":"os"},"status":{"source":{"snapshot":{"name":"gold","namespace":"os"}}}}`)
		},
	} {
		w := newWorld(vm("prod", "web", "", "dv:web-disk")).add(idSC, sc("ceph-rbd", rbd)).
			add(idVRG, vrg("prod", "g", "Primary", "5m", protectedPVC("prod", "web-disk", "False", time.Minute))).
			add(idPVC, pvc("prod", "web-disk", "ceph-rbd", "")).add(idVR, vr("prod", "web-disk", "c")).add(idVRC, vrc("c", ""))
		edit(w)
		if cl := w.of(t, "prod", "web").Clones; len(cl) != 1 || cl[0].Flatten != drcover.FlattenNever {
			t.Errorf("%s: %+v", name, cl)
		}
	}
}

func TestADiskThatIsNotMadeFromASnapshotOrIsNotOnRBDIsNoCloneConcern(t *testing.T) {
	for name, edit := range map[string]func(*world){
		"imported from a registry": func(w *world) {
			w.objs[idPVC] = []string{pvc("prod", "web-disk", "ceph-rbd", `"dataSourceRef":{"apiGroup":"cdi.kubevirt.io","kind":"VolumeImportSource","name":"x"}`)}
		},
		"not an RBD class":        func(w *world) { w.objs[idSC] = []string{sc("ceph-rbd", "openshift-storage.cephfs.csi.ceph.com")} },
		"no storage class object": func(w *world) { w.objs[idSC] = nil },
	} {
		w := cloneWorld(vr("prod", "web-disk", "c")).add(idVRC, vrc("c", ""))
		edit(w)
		if cl := w.of(t, "prod", "web").Clones; len(cl) != 0 {
			t.Errorf("%s: %+v", name, cl)
		}
	}
}

func TestACloneOutsideAProtectedNamespaceIsNotFlagged(t *testing.T) {
	w := cloneWorld(vr("prod", "web-disk", "c")).add(idVRC, vrc("c", ""))
	w.objs[idVRG] = []string{vrg("other", "g", "Primary", "5m", protectedPVC("other", "x", "True", time.Minute))}
	if cl := w.of(t, "prod", "web").Clones; len(cl) != 0 {
		t.Errorf("%+v", cl)
	}
}

func TestACloneInANamespaceAGroupCoversButDoesNotListIsFlagged(t *testing.T) {
	w := cloneWorld(vr("prod", "web-disk", "c")).add(idVRC, vrc("c", ""))
	w.objs[idVRG] = []string{vrg("prod", "g", "Primary", "5m")}
	if cl := w.of(t, "prod", "web").Clones; len(cl) != 1 {
		t.Errorf("%+v", cl)
	}
}

func TestADataSourceThatIsNotASnapshotMakesNoClone(t *testing.T) {
	w := newWorld(vm("prod", "web", "", "dv:web-disk")).add(idSC, sc("ceph-rbd", rbd)).
		add(idVRG, vrg("prod", "g", "Primary", "5m", protectedPVC("prod", "web-disk", "True", time.Minute))).
		add(idPVC, pvc("prod", "web-disk", "ceph-rbd", "")).add(idVR, vr("prod", "web-disk", "c")).add(idVRC, vrc("c", "")).
		add(idDV, `{"metadata":{"name":"web-disk","namespace":"prod"},"spec":{"sourceRef":{"kind":"DataSource","name":"fedora","namespace":"os"}}}`).
		add(idDS, `{"metadata":{"name":"fedora","namespace":"os"},"status":{"source":{"pvc":{"name":"gold","namespace":"os"}}}}`)
	if cl := w.of(t, "prod", "web").Clones; len(cl) != 0 {
		t.Errorf("%+v", cl)
	}
}

func TestOnlyTheDisksAGroupListsAreJudgedWhenItListsSomeOfTheVMsDisks(t *testing.T) {
	// data is a clone the group does not list; disk is listed and is not a clone.
	w := newWorld(vm("prod", "web", "", "disk", "data")).add(idSC, sc("ceph-rbd", rbd)).
		add(idVRG, vrg("prod", "g", "Primary", "5m", protectedPVC("prod", "disk", "True", time.Minute))).
		add(idPVC, pvc("prod", "disk", "ceph-rbd", ""), pvc("prod", "data", "ceph-rbd", `"dataSourceRef":{"kind":"VolumeSnapshot","name":"gold"}`)).
		add(idVR, vr("prod", "data", "c")).add(idVRC, vrc("c", ""))
	if cl := w.of(t, "prod", "web").Clones; len(cl) != 0 {
		t.Errorf("a disk no group lists was judged: %+v", cl)
	}
}

func TestACloneTheGroupReportsInSyncSaysSo(t *testing.T) {
	w := cloneWorld(vr("prod", "web-disk", "c")).add(idVRC, vrc("c", ""))
	w.objs[idVRG] = []string{vrg("prod", "g", "Primary", "5m", protectedPVC("prod", "web-disk", "True", time.Minute))}
	cl := w.of(t, "prod", "web").Clones
	if len(cl) != 1 || cl[0].Protected != "True" {
		t.Errorf("%+v", cl)
	}
}
