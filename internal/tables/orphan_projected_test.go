package tables_test

import (
	"encoding/json"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func projected(t *testing.T, kind string, raw string) string {
	t.Helper()
	var o snapshot.Object
	if err := json.Unmarshal([]byte(raw), &o); err != nil {
		t.Fatal(err)
	}
	for _, k := range snapshot.Kinds() {
		if k.ID() == kind {
			b, err := json.Marshal(k.Project(o))
			if err != nil {
				t.Fatal(err)
			}
			return string(b)
		}
	}
	t.Fatalf("%s is not registered", kind)
	return ""
}

// The restore and export projections once wrote name and namespace one level too
// deep, so a claim a real restore or export named never matched and read as unused.
// The older tests above hand the table objects that were never projected.
func TestAClaimARestoreOrExportNamesIsInUseAfterTheKindsAreProjected(t *testing.T) {
	claim := jsonPVC("n", "claim", cdiMeta, "", "")
	for name, st := range map[string]storeSnap{
		"restore": {objs: map[string][]string{resPVC: {claim}, resVMRestores: {projected(t, resVMRestores,
			`{"metadata":{"name":"r1","namespace":"n","uid":"u"},"spec":{"target":{"name":"vm"}},"status":{"restores":[{"volumeName":"root","persistentVolumeClaim":"claim"}]}}`)}}},
		"export": {objs: map[string][]string{resPVC: {claim}, resVMExports: {projected(t, resVMExports,
			`{"metadata":{"name":"e1","namespace":"n","uid":"u"},"spec":{"source":{"apiGroup":"","kind":"PersistentVolumeClaim","name":"claim"}}}`)}}},
	} {
		if got, reason := orphanOf(t, "claim", st); got != "No" {
			t.Errorf("%s: orphan %v (%s), want No", name, got, reason)
		}
	}
}
