package fixtures_test

import (
	"bytes"
	"path/filepath"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

const veleroBackups = "backups.velero.io"

func bundleOf(meta fixtures.Meta, lists ...fixtures.List) *fixtures.Bundle {
	meta.BundleVersion = fixtures.BundleVersion
	meta.CapturedAt = time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)
	meta.FullRead = true
	return &fixtures.Bundle{Meta: meta, Lists: lists}
}

var dpaList = fixtures.List{Group: "oadp.openshift.io", Version: "v1alpha1", Resource: "dataprotectionapplications",
	Items: []snapshot.Object{{"metadata": map[string]any{"name": "dpa", "namespace": "openshift-adp"}}}}

// The lab bundle recaptured on 21 November 2026 lists the 70 kinds it read, and the lab has the OADP
// DataProtectionApplication but does not serve backups.velero.io or schedules.velero.io. So its backups are
// missing (the cluster has no such kind), not unread. The earlier lab bundle had no read list and no Velero
// list, which made them unread; the test below holds the rule for such a bundle.
func TestTheLabBundleListsItsReadKindsAndTheLabDoesNotServeVelero(t *testing.T) {
	b, err := fixtures.ReadFile(filepath.Join("..", "..", "fixtures", "lab-2026-11-21.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Meta.Read) != 70 {
		t.Errorf("the lab bundle lists %d read kinds, want 70", len(b.Meta.Read))
	}
	snap := b.Snapshot()
	if snap.IsUnread(veleroBackups) {
		t.Error("the lab does not serve backups.velero.io: it is missing, not unread")
	}
	missing := map[string]bool{}
	for _, m := range b.Meta.Missing {
		missing[m] = true
	}
	if !missing[veleroBackups] || !missing["schedules.velero.io"] {
		t.Errorf("missing kinds %v, want the two Velero kinds among them", b.Meta.Missing)
	}
}

func TestABundleThatListsItsReadKindsSaysWhichWereNotRead(t *testing.T) {
	read := bundleOf(fixtures.Meta{Read: []string{veleroBackups, "schedules.velero.io"}}, dpaList)
	if read.Snapshot().IsUnread(veleroBackups) {
		t.Error("a kind in the read list, with no objects, was read and found empty")
	}
	other := bundleOf(fixtures.Meta{Read: []string{"nodes"}}, dpaList)
	if !other.Snapshot().IsUnread(veleroBackups) {
		t.Error("a kind absent from the read list was not read")
	}
	missing := bundleOf(fixtures.Meta{Read: []string{"nodes"}, Missing: []string{veleroBackups}}, dpaList)
	if missing.Snapshot().IsUnread(veleroBackups) {
		t.Error("a kind the cluster does not serve is missing, not unread")
	}
}

func TestABundleWithoutAReadListReadsVeleroOnlyWhereOADPIsInstalledAndNoVeleroListWasKept(t *testing.T) {
	if bundleOf(fixtures.Meta{}).Snapshot().IsUnread(veleroBackups) {
		t.Error("no OADP and no Velero list: nothing says it was not read")
	}
	withList := bundleOf(fixtures.Meta{}, dpaList, fixtures.List{Group: "velero.io", Version: "v1", Resource: "backups", Items: []snapshot.Object{{"metadata": map[string]any{"name": "b"}}}})
	if withList.Snapshot().IsUnread(veleroBackups) {
		t.Error("a Velero list was kept, so it was read")
	}
}

func TestACaptureRecordsEveryKindItListedAndTheListSurvivesAFileRoundTrip(t *testing.T) {
	s := &snapshot.Snapshot{TakenAt: time.Now(), Scope: snapshot.Scope{FullRead: true}, Missing: []string{"kubedeschedulers.operator.openshift.io"},
		Objects: map[string][]snapshot.Object{}}
	b, err := fixtures.FromSnapshot(s, fixtures.Meta{})
	if err != nil {
		t.Fatal(err)
	}
	has := func(id string) bool {
		for _, r := range b.Meta.Read {
			if r == id {
				return true
			}
		}
		return false
	}
	if !has(veleroBackups) || !has(snapshot.ResVMs) {
		t.Errorf("the read list lacks a kind that was listed: %v", b.Meta.Read)
	}
	if has("kubedeschedulers.operator.openshift.io") {
		t.Error("a kind the cluster does not serve was listed as read")
	}
	var buf bytes.Buffer
	if err := fixtures.Write(&buf, b); err != nil {
		t.Fatal(err)
	}
	back, err := fixtures.Read(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Meta.Read) != len(b.Meta.Read) {
		t.Errorf("the read list did not survive: %d of %d", len(back.Meta.Read), len(b.Meta.Read))
	}
}

// A bundle made before VirtLens read network policies has no list of them, and a list with no objects has no
// file, so it cannot say whether the cluster had none or the capture never asked. Where the bundle keeps no
// read list, a policy kind it holds no list of is read as not captured. (A hand-written bundle that means
// "there are no policies" holds one, or lists the kinds it read.)
func TestABundleWithoutAReadListHasNotCapturedAPolicyKindItHoldsNoListOf(t *testing.T) {
	kinds := []string{"networkpolicies.networking.k8s.io", "multi-networkpolicies.k8s.cni.cncf.io", "networks.operator.openshift.io"}
	bare := bundleOf(fixtures.Meta{}).Snapshot()
	for _, id := range kinds {
		if !bare.IsUnread(id) {
			t.Errorf("%s has no list in a bundle with no read list: it was not captured", id)
		}
	}
	np := fixtures.List{Group: "networking.k8s.io", Version: "v1", Resource: "networkpolicies", Items: []snapshot.Object{{"metadata": map[string]any{"name": "p", "namespace": "a"}}}}
	one := bundleOf(fixtures.Meta{}, np).Snapshot()
	if one.IsUnread(kinds[0]) || !one.IsUnread(kinds[1]) || !one.IsUnread(kinds[2]) {
		t.Errorf("a list of NetworkPolicies makes only that kind read: %v", one.Unread)
	}
	missing := bundleOf(fixtures.Meta{Missing: []string{kinds[1]}}).Snapshot()
	if missing.IsUnread(kinds[1]) {
		t.Error("a kind the cluster does not serve is missing, not unread")
	}
	exact := bundleOf(fixtures.Meta{Read: kinds}).Snapshot()
	for _, id := range kinds {
		if exact.IsUnread(id) {
			t.Errorf("%s is in the read list with no objects: read, and none", id)
		}
	}
	if !bundleOf(fixtures.Meta{Read: []string{"nodes"}}).Snapshot().IsUnread(kinds[0]) {
		t.Error("a kind absent from a read list was not read")
	}
}

// The lab bundle (21 November 2026) lists the 70 kinds it read, the three policy kinds among them: the lab
// holds no objects of some of them, which is read and none, not unread.
func TestTheLabBundleCapturedTheNetworkPolicyKinds(t *testing.T) {
	b, err := fixtures.ReadFile(filepath.Join("..", "..", "fixtures", "lab-2026-11-21.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	snap := b.Snapshot()
	for _, id := range []string{"networkpolicies.networking.k8s.io", "multi-networkpolicies.k8s.cni.cncf.io", "networks.operator.openshift.io"} {
		if snap.IsUnread(id) {
			t.Errorf("%s: the lab bundle lists it as read, so it is not unread", id)
		}
	}
}
