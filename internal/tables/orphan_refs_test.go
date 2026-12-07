package tables_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/tables"
)

// Kind ids of KubeVirt's snapshot, restore and export objects.
const (
	resVMSnaps    = "virtualmachinesnapshots.snapshot.kubevirt.io"
	resVMContents = "virtualmachinesnapshotcontents.snapshot.kubevirt.io"
	resVMRestores = "virtualmachinerestores.snapshot.kubevirt.io"
	resVMExports  = "virtualmachineexports.export.kubevirt.io"
)

// A claim CDI made and nothing the earlier rules see uses: an orphan unless one
// of these references says otherwise. A false Yes is the worst answer this table
// can give, so every reference that a copy, a restore or a dump makes counts.
func orphanOf(t *testing.T, claim string, st storeSnap) (tables.Cell, string) {
	t.Helper()
	s := st.snap(t)
	if _, ok := s.Objects[snapshotResVMs]; !ok {
		s.Objects[snapshotResVMs] = nil
	}
	c := storeCells(t, "pvcs", s, "n/claim")
	r, _ := c["orphanReason"].(string)
	return c["orphan"], r
}

func TestAClaimIsInUseWhileADataVolumeCopiesFromIt(t *testing.T) {
	claim := jsonPVC("n", "claim", cdiMeta, "", "")
	for name, dv := range map[string]string{
		"same namespace":  `{"metadata":{"name":"copy","namespace":"n"},"spec":{"source":{"pvc":{"namespace":"n","name":"claim"}}}}`,
		"other namespace": `{"metadata":{"name":"copy","namespace":"other"},"spec":{"source":{"pvc":{"namespace":"n","name":"claim"}}}}`,
	} {
		got, reason := orphanOf(t, "claim", storeSnap{objs: map[string][]string{resPVC: {claim}, resDV: {dv}}})
		if got != "No" || !strings.Contains(reason, "copies") {
			t.Errorf("%s: orphan %v (%s), want No and a reason that says a data volume copies from it", name, got, reason)
		}
	}
}

func TestAClaimIsInUseWhenADataVolumeSaysItIsItsClaim(t *testing.T) {
	got, reason := orphanOf(t, "claim", storeSnap{objs: map[string][]string{
		resPVC: {jsonPVC("n", "claim", cdiMeta, "", "")},
		resDV:  {`{"metadata":{"name":"renamed-dv","namespace":"n"},"status":{"claimName":"claim"}}`},
	}})
	if got != "No" || !strings.Contains(reason, "data volume") {
		t.Errorf("orphan %v (%s)", got, reason)
	}
}

func TestAClaimAGoldenImageDataSourcePointsAtIsInUseWhenADataVolumeCopiesThroughIt(t *testing.T) {
	got, _ := orphanOf(t, "claim", storeSnap{objs: map[string][]string{
		resPVC: {jsonPVC("n", "claim", cdiMeta, "", "")},
		resDS:  {`{"metadata":{"name":"base","namespace":"n"},"spec":{"source":{"pvc":{"name":"claim"}}}}`},
		resDV:  {`{"metadata":{"name":"vm-root","namespace":"n"},"spec":{"sourceRef":{"kind":"DataSource","name":"base"}}}`},
	}})
	if got != "No" {
		t.Errorf("orphan %v", got)
	}
}

func TestAClaimAKubeVirtSnapshotRestoreExportOrMemoryDumpNamesIsInUse(t *testing.T) {
	claim := jsonPVC("n", "claim", cdiMeta, "", "")
	for name, st := range map[string]storeSnap{
		"snapshot content": {objs: map[string][]string{resPVC: {claim}, resVMContents: {
			`{"metadata":{"name":"c1","namespace":"n"},"spec":{"volumeBackups":[{"volumeName":"root","persistentVolumeClaim":{"metadata":{"name":"claim"}}}]}}`}}},
		"restore": {objs: map[string][]string{resPVC: {claim}, resVMRestores: {
			`{"metadata":{"name":"r1","namespace":"n"},"status":{"restores":[{"volumeName":"root","persistentVolumeClaim":"claim","volumeSnapshotName":"s"}]}}`}}},
		"export of the claim": {objs: map[string][]string{resPVC: {claim}, resVMExports: {
			`{"metadata":{"name":"e1","namespace":"n"},"spec":{"source":{"apiGroup":"","kind":"PersistentVolumeClaim","name":"claim"}}}`}}},
		"memory dump volume": {objs: map[string][]string{resPVC: {claim}, snapshotResVMs: {
			storeVM("n", "a", `{"name":"dump","memoryDump":{"claimName":"claim","hotpluggable":true}}`)}}},
		"memory dump request": {objs: map[string][]string{resPVC: {claim}, snapshotResVMs: {
			`{"metadata":{"name":"a","namespace":"n"},"status":{"memoryDumpRequest":{"claimName":"claim","phase":"Completed"}}}`}}},
	} {
		if got, reason := orphanOf(t, "claim", st); got != "No" {
			t.Errorf("%s: orphan %v (%s), want No", name, got, reason)
		}
	}
}

func TestAClaimOfARestoreIsForReviewNeverYes(t *testing.T) {
	for name, meta := range map[string]string{
		"annotation": `"annotations":{"cdi.kubevirt.io/storage.contentType":"kubevirt","restore.kubevirt.io/name":"r1"}`,
		"label":      `"labels":{"restore.kubevirt.io/owned-by-vm":"a"},` + cdiMetaBody,
	} {
		got, reason := orphanOf(t, "claim", storeSnap{objs: map[string][]string{resPVC: {jsonPVC("n", "claim", meta, "", "")}}})
		if got != "Review" || !strings.Contains(reason, "restore") {
			t.Errorf("%s: orphan %v (%s), want Review that names the restore", name, got, reason)
		}
	}
}

func TestWhenTheSnapshotRestoreOrExportKindsCannotBeReadAnUnreferencedClaimIsNotKnown(t *testing.T) {
	claim := jsonPVC("n", "claim", cdiMeta, "", "")
	for _, kind := range []string{resVMSnaps, resVMContents, resVMRestores, resVMExports} {
		got, reason := orphanOf(t, "claim", storeSnap{objs: map[string][]string{resPVC: {claim}}, refused: []string{kind}})
		if got != nil || !strings.Contains(reason, "Not known") {
			t.Errorf("%s refused: orphan %v (%s), want not known", kind, got, reason)
		}
	}
	got, _ := orphanOf(t, "claim", storeSnap{objs: map[string][]string{resPVC: {claim}}, missing: []string{resVMSnaps, resVMContents, resVMRestores, resVMExports}})
	if got != "Yes" {
		t.Errorf("kinds the cluster does not serve hold nothing: orphan %v, want Yes", got)
	}
}

func TestTheHelpForTheOrphanColumnDoesNotSayPodsAreUnread(t *testing.T) {
	c, _ := storTable(t, "pvcs").Column("orphan")
	if strings.Contains(c.Help, "does not read pods") {
		t.Errorf("stale help: %s", c.Help)
	}
}

// CDI's temporary "prime" claims are owned by the claim being filled, and
// populators name a data source that is not a claim or a snapshot; during an
// import neither is an orphan.
func TestATemporaryClaimIsInUseWhileItsTargetClaimExistsAndForReviewWhenItDoesNot(t *testing.T) {
	prime := jsonPVC("n", "claim", `"ownerReferences":[{"kind":"PersistentVolumeClaim","name":"target","uid":"u","controller":true}],`+cdiMetaBody, "", "")
	got, reason := orphanOf(t, "claim", storeSnap{objs: map[string][]string{resPVC: {prime, jsonPVC("n", "target", cdiMeta, "", "")}}})
	if got != "No" || !strings.Contains(reason, "Temporary claim for target") || !strings.Contains(reason, "still exists") {
		t.Errorf("target there: orphan %v (%s)", got, reason)
	}
	got, reason = orphanOf(t, "claim", storeSnap{objs: map[string][]string{resPVC: {prime}}})
	if got != "Review" || !strings.Contains(reason, "target") {
		t.Errorf("target gone: orphan %v (%s)", got, reason)
	}
}

func TestAnUnboundClaimWithAPopulatorDataSourceIsForReview(t *testing.T) {
	for name, ref := range map[string]string{
		"cdi populator":      `"dataSourceRef":{"apiGroup":"cdi.kubevirt.io","kind":"VolumeImportSource","name":"imp"}`,
		"forklift populator": `"dataSourceRef":{"apiGroup":"forklift.konveyor.io","kind":"OvirtVolumePopulator","name":"p"}`,
	} {
		got, reason := orphanOf(t, "claim", storeSnap{objs: map[string][]string{resPVC: {jsonPVC("n", "claim", cdiMeta, ref, `"phase":"Pending"`)}}})
		if got != "Review" || !strings.Contains(reason, "populator") {
			t.Errorf("%s: orphan %v (%s)", name, got, reason)
		}
	}
	// A bound claim made by a populator is finished; a claim filled from a claim or snapshot is not a populator's.
	for name, c := range map[string]string{
		"bound":    jsonPVC("n", "claim", cdiMeta, `"volumeName":"pv-1","dataSourceRef":{"apiGroup":"cdi.kubevirt.io","kind":"VolumeImportSource","name":"imp"}`, `"phase":"Bound"`),
		"snapshot": jsonPVC("n", "claim", cdiMeta, `"dataSourceRef":{"apiGroup":"snapshot.storage.k8s.io","kind":"VolumeSnapshot","name":"s"}`, `"phase":"Pending"`),
	} {
		if got, _ := orphanOf(t, "claim", storeSnap{objs: map[string][]string{resPVC: {c}}}); got != "Yes" {
			t.Errorf("%s: orphan %v, want Yes (nothing else uses it)", name, got)
		}
	}
}
