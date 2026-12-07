package drcover_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/drcover"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Kind ids are written out, so a test does not depend on the constants it tests.
const (
	idVRG     = "volumereplicationgroups.ramendr.openshift.io"
	idVR      = "volumereplications.replication.storage.openshift.io"
	idVRC     = "volumereplicationclasses.replication.storage.openshift.io"
	idVGR     = "volumegroupreplications.replication.storage.openshift.io"
	idVGRC    = "volumegroupreplicationclasses.replication.storage.openshift.io"
	idPolicy  = "policies.config.kio.kasten.io"
	idRP      = "restorepoints.apps.kio.kasten.io"
	idPVC     = "persistentvolumeclaims"
	idDV      = "datavolumes.cdi.kubevirt.io"
	idDS      = "datasources.cdi.kubevirt.io"
	idSC      = "storageclasses.storage.k8s.io"
	idPods    = "pods"
	idDPA     = "dataprotectionapplications.oadp.openshift.io"
	idBackups = "backups.velero.io"
)

var now = time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)

func ago(d time.Duration) string { return now.Add(-d).Format(time.RFC3339) }

func parse(t *testing.T, items ...string) []snapshot.Object {
	t.Helper()
	var out []snapshot.Object
	for _, s := range items {
		var o snapshot.Object
		if err := json.Unmarshal([]byte(s), &o); err != nil {
			t.Fatalf("%v: %s", err, s)
		}
		out = append(out, o)
	}
	return out
}

// world is a snapshot made of JSON objects, by kind id.
type world struct {
	objs    map[string][]string
	missing []string
	unread  []string
	scope   snapshot.Scope
	noTime  bool
}

func newWorld(vms ...string) *world {
	w := &world{objs: map[string][]string{}, scope: snapshot.Scope{FullRead: true}}
	w.objs["virtualmachines.kubevirt.io"] = vms
	return w
}

func (w *world) add(id string, items ...string) *world {
	w.objs[id] = append(w.objs[id], items...)
	return w
}

func (w *world) snap(t *testing.T) *snapshot.Snapshot {
	t.Helper()
	s := &snapshot.Snapshot{TakenAt: now, Scope: w.scope, Missing: w.missing, Unread: w.unread, Objects: map[string][]snapshot.Object{}}
	if w.noTime {
		s.TakenAt = time.Time{}
	}
	for id, items := range w.objs {
		s.Objects[id] = parse(t, items...)
	}
	return s
}

func (w *world) of(t *testing.T, ns, name string) drcover.Result {
	t.Helper()
	s := w.snap(t)
	vm := s.VM(ns, name)
	if vm == nil {
		t.Fatalf("no VM %s/%s", ns, name)
	}
	return drcover.Assess(s).Of(vm)
}

func (w *world) assess(t *testing.T) *drcover.Assessment { return drcover.Assess(w.snap(t)) }

// vm is a VM with the named claim volumes (a plain claim, or "dv:<name>" for a data volume volume).
func vm(ns, name, labels string, volumes ...string) string {
	var vols []string
	for _, v := range volumes {
		if dv, ok := strings.CutPrefix(v, "dv:"); ok {
			vols = append(vols, fmt.Sprintf(`{"name":%q,"dataVolume":{"name":%q}}`, dv, dv))
		} else if v == "containerdisk" {
			vols = append(vols, `{"name":"cd","containerDisk":{"image":"quay.io/containerdisks/fedora"}}`)
		} else {
			vols = append(vols, fmt.Sprintf(`{"name":%q,"persistentVolumeClaim":{"claimName":%q}}`, v, v))
		}
	}
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":%q,"labels":{%s}},"spec":{"runStrategy":"Always","template":{"spec":{"volumes":[%s]}}},"status":{"printableStatus":"Running"}}`,
		name, ns, labels, strings.Join(vols, ","))
}

func pvc(ns, name, class, extra string) string {
	if extra != "" {
		extra = "," + extra
	}
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":%q},"spec":{"storageClassName":%q%s}}`, name, ns, class, extra)
}

func sc(name, provisioner string) string {
	return fmt.Sprintf(`{"metadata":{"name":%q},"provisioner":%q}`, name, provisioner)
}

const rbd = "openshift-storage.rbd.csi.ceph.com"

// protectedPVC is a claim a VRG lists.
func protectedPVC(ns, name, protected string, syncAgo time.Duration) string {
	sync := ""
	if syncAgo > 0 {
		sync = fmt.Sprintf(`,"lastSyncTime":%q`, ago(syncAgo))
	}
	cond := ""
	if protected != "" {
		cond = fmt.Sprintf(`,"conditions":[{"type":"DataProtected","status":%q,"reason":%q}]`, protected, map[string]string{"True": "Replicated", "False": "Progressing"}[protected])
	}
	return fmt.Sprintf(`{"namespace":%q,"name":%q%s%s}`, ns, name, sync, cond)
}

// vrg is a volume replication group in ns with the interval and role, listing the claims.
func vrg(ns, name, role, interval string, pvcs ...string) string {
	iv := ""
	if interval != "" {
		iv = fmt.Sprintf(`,"async":{"schedulingInterval":%q}`, interval)
	}
	state := ""
	if role != "" {
		state = fmt.Sprintf(`"state":%q,`, role)
	}
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":%q},"spec":{"replicationState":"primary"%s},"status":{%s"protectedPVCs":[%s]}}`,
		name, ns, iv, state, strings.Join(pvcs, ","))
}

func vrgProtecting(ns, name, protectedNS string) string {
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":%q},"spec":{"replicationState":"primary","protectedNamespaces":[%q],"async":{"schedulingInterval":"5m"}},"status":{"state":"Primary"}}`, name, ns, protectedNS)
}

func vr(ns, claim, class string) string {
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":%q},"spec":{"volumeReplicationClass":%q,"dataSource":{"kind":"PersistentVolumeClaim","name":%q}}}`, claim, ns, class, claim)
}

func vrc(name string, params string) string {
	return fmt.Sprintf(`{"metadata":{"name":%q},"spec":{"provisioner":%q,"parameters":{%s}}}`, name, rbd, params)
}

func podIn(ns, name string) string {
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":%q},"status":{"phase":"Running"}}`, name, ns)
}

func refuse(w *world, id string) {
	w.scope.Refusals = append(w.scope.Refusals, snapshot.Refusal{Resource: id, Verb: "list"})
}

func has(t *testing.T, what, got string, want ...string) {
	t.Helper()
	for _, x := range want {
		if !strings.Contains(got, x) {
			t.Errorf("%s = %q, want it to say %q", what, got, x)
		}
	}
}
