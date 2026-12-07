package health

import (
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// DR001 and DR002 read what Regional DR leaves on this cluster. The kind ids are written out.
const (
	idVRG  = "volumereplicationgroups.ramendr.openshift.io"
	idVR   = "volumereplications.replication.storage.openshift.io"
	idVRC  = "volumereplicationclasses.replication.storage.openshift.io"
	idPVC  = "persistentvolumeclaims"
	idSC   = "storageclasses.storage.k8s.io"
	rbdCSI = "openshift-storage.rbd.csi.ceph.com"
)

func claims(names ...string) func(w *world) {
	return func(w *world) {
		var vols L
		for _, n := range names {
			vols = append(vols, M{"name": n, "persistentVolumeClaim": M{"claimName": n}})
		}
		w.vm["spec"].(M)["template"].(M)["spec"].(M)["volumes"] = vols
	}
}

func listed(name, protected string, syncAgo time.Duration) M {
	c := M{"namespace": "prod", "name": name, "lastSyncTime": ago(syncAgo)}
	if protected != "" {
		c["conditions"] = L{M{"type": "DataProtected", "status": protected, "reason": "Progressing"}}
	}
	return c
}

func group(role, interval string, pvcs ...M) func(w *world) {
	return func(w *world) {
		var l L
		for _, p := range pvcs {
			l = append(l, p)
		}
		spec := M{"replicationState": "primary"}
		if interval != "" {
			spec["async"] = M{"schedulingInterval": interval}
		}
		w.extra[idVRG] = append(w.extra[idVRG], snapshot.Object{"metadata": M{"namespace": "prod", "name": "acme-app"}, "spec": spec, "status": M{"state": role, "protectedPVCs": l}})
	}
}

func cloneOf(class string, params M) func(w *world) {
	return func(w *world) {
		w.extra[idSC] = []snapshot.Object{{"metadata": M{"name": "rbd"}, "provisioner": rbdCSI}}
		w.extra[idPVC] = []snapshot.Object{{"metadata": M{"namespace": "prod", "name": "disk"}, "spec": M{"storageClassName": "rbd", "dataSourceRef": M{"kind": "VolumeSnapshot", "name": "gold"}}}}
		w.extra[idVR] = []snapshot.Object{{"metadata": M{"namespace": "prod", "name": "disk"}, "spec": M{"volumeReplicationClass": class, "dataSource": M{"kind": "PersistentVolumeClaim", "name": "disk"}}}}
		w.extra[idVRC] = []snapshot.Object{{"metadata": M{"name": class}, "spec": M{"provisioner": rbdCSI, "parameters": params}}}
	}
}

var dr001Cases = []tcase{
	{name: "a disk in a group, synced a minute ago, reported protected", id: "DR001", edit: both(claims("disk"), group("Primary", "5m", listed("disk", "True", time.Minute))), findings: 0},
	{name: "no Regional DR on the cluster", id: "DR001", edit: both(claims("disk"), func(w *world) { w.missing = []string{idVRG} }), findings: 0},
	{name: "a VM no group lists is not a finding about the VM", id: "DR001", edit: claims("disk"), findings: 0},
	{name: "a disk the group reports not protected", id: "DR001", edit: both(claims("disk"), group("Primary", "5m", listed("disk", "False", time.Minute))), findings: 1,
		in: said("prod/web", "disk", "DataProtected", "Progressing")},
	{name: "a last sync older than twice the schedule", id: "DR001", edit: both(claims("disk"), group("Primary", "5m", listed("disk", "True", 11*time.Minute))), findings: 1,
		in: said("prod/web", "disk", "5m", "11 minutes")},
	{name: "twice the schedule is not stale", id: "DR001", edit: both(claims("disk"), group("Primary", "5m", listed("disk", "True", 10*time.Minute))), findings: 0},
	{name: "a VM with one disk listed and one not", id: "DR001", edit: both(claims("disk", "data"), group("Primary", "5m", listed("disk", "True", time.Minute))), findings: 1, in: said("data")},
	{name: "the secondary copy is not judged", id: "DR001", edit: both(claims("disk"), group("Secondary", "5m", listed("disk", "False", time.Hour))), findings: 0},
	{name: "no sync time is not a finding", id: "DR001", edit: both(claims("disk"), group("Primary", "5m", M{"namespace": "prod", "name": "disk"})), findings: 0},
	{name: "cannot tell: volume replication groups refused", id: "DR001", edit: both(claims("disk"), refuse(idVRG)), findings: 0, notice: true},
}

func TestDR001ReadsTheVolumeReplicationGroups(t *testing.T) { runT22(t, dr001Cases) }

var dr002Cases = []tcase{
	{name: "a snapshot clone in a group whose class does not force flattening", id: "DR002", edit: both(claims("disk"), group("Primary", "5m", listed("disk", "False", time.Minute)), cloneOf("c", M{})), findings: 1,
		in: said("prod/web", "disk", "flattenMode", "force", "c")},
	{name: "never is the same as unset", id: "DR002", edit: both(claims("disk"), group("Primary", "5m", listed("disk", "False", time.Minute)), cloneOf("c", M{"flattenMode": "never"})), findings: 1},
	{name: "a class that forces flattening", id: "DR002", edit: both(claims("disk"), group("Primary", "5m", listed("disk", "False", time.Minute)), cloneOf("c", M{"flattenMode": "force"})), findings: 0},
	{name: "a clone outside a protected namespace", id: "DR002", edit: both(claims("disk"), cloneOf("c", M{})), findings: 0},
	{name: "the class cannot be found: not known, not a finding", id: "DR002", edit: both(claims("disk"), group("Primary", "5m", listed("disk", "False", time.Minute)), cloneOf("c", M{}),
		func(w *world) { delete(w.extra, idVRC) }), findings: 0, notice: true},
}

func TestDR002ReadsTheReplicationClassOfADiskMadeFromASnapshot(t *testing.T) { runT22(t, dr002Cases) }

func TestTheDRChecksAreRegisteredWithAGuidePage(t *testing.T) {
	for _, id := range []string{"DR001", "DR002"} {
		if docURL(id) == "" {
			t.Errorf("%s has no documentation page", id)
		}
	}
}

func TestDR001NeverSaysARecoveryPointObjective(t *testing.T) {
	findings, _ := func() ([]Finding, []string) {
		w := healthy()
		both(claims("disk"), group("Primary", "5m", listed("disk", "True", time.Hour)))(w)
		return w.run(t, "DR001")
	}()
	if len(findings) != 1 {
		t.Fatalf("%+v", findings)
	}
	for _, text := range []string{findings[0].Message, findings[0].Impact, findings[0].Fix} {
		if contains(text, "RPO") || contains(text, "recovery point objective") && !contains(text, "never states a recovery point objective") {
			t.Errorf("claims an objective: %q", text)
		}
	}
	if !contains(findings[0].Fix, "does not show whether the peer can start") {
		t.Errorf("the fix does not say a sync is not proof of recovery: %q", findings[0].Fix)
	}
}

func TestDR001AndDR002AreNotKnownForAKindTheBundleNeverCaptured(t *testing.T) {
	w := healthy()
	both(claims("disk"), group("Primary", "5m", listed("disk", "False", time.Hour)), cloneOf("c", M{}))(w)
	s := w.snap()
	s.Unread = []string{idVRG}
	res := Run(s)
	for _, f := range res.Findings {
		if f.CheckID == "DR001" || f.CheckID == "DR002" {
			t.Fatalf("a finding from a list that was never read: %s", f.Message)
		}
	}
	for _, id := range []string{"DR001", "DR002"} {
		found := false
		for _, n := range res.Notices {
			if contains(n, id) && contains(n, "not captured in this bundle") {
				found = true
			}
		}
		if !found {
			t.Errorf("no notice says the groups were not captured for %s: %v", id, res.Notices)
		}
	}
}

// A check that cannot see a tool's whole state must not conclude "protected" or "not protected" in a title or a
// message: it says what the group reports.
func TestNoDRTitleOrFindingSaysProtectedOrNotProtected(t *testing.T) {
	for _, c := range Checks() {
		if c.ID != "DR001" && c.ID != "DR002" {
			continue
		}
		for _, bad := range []string{"protected", "unprotected"} {
			if contains(lower(c.Title), bad) {
				t.Errorf("%s's title says %q: %q", c.ID, bad, c.Title)
			}
		}
	}
	w := healthy()
	both(claims("disk", "data"), group("Primary", "5m", listed("disk", "False", time.Minute)), cloneOf("c", M{}))(w)
	res := Run(w.snap())
	n := 0
	for _, f := range res.Findings {
		if f.CheckID != "DR001" && f.CheckID != "DR002" {
			continue
		}
		n++
		text := lower(f.Message + " " + f.Impact + " " + f.Fix)
		if contains(text, "not protected") || contains(text, "unprotected") {
			t.Errorf("%s says protected or not: %q", f.CheckID, f.Message)
		}
	}
	if n == 0 {
		t.Fatal("no DR finding to read")
	}
	f, _ := w.run(t, "DR001")
	if len(f) == 0 || !contains(f[0].Message, "not in sync") || !contains(f[0].Message, "DataProtected") {
		t.Errorf("%+v", f)
	}
}

func lower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

func TestDR002SkipsADiskTheGroupReportsInSync(t *testing.T) {
	w := healthy()
	both(claims("disk"), group("Primary", "5m", listed("disk", "True", time.Minute)), cloneOf("c", M{}))(w)
	if f, _ := w.run(t, "DR002"); len(f) != 0 {
		t.Errorf("a disk the group says is in sync, with a recent sync, was flagged: %+v", f)
	}
}
