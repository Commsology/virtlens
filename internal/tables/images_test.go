package tables_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/tables"
)

const goldNS = "openshift-virtualization-os-images"

func ds(name, spec, status string) string {
	return `{"metadata":{"name":"` + name + `","namespace":"` + goldNS + `","creationTimestamp":"2026-10-01T00:00:00Z"},"spec":{` + spec + `},"status":{` + status + `}}`
}

func dic(name, managed, spec, status string) string {
	return `{"metadata":{"name":"` + name + `","namespace":"` + goldNS + `"},"spec":{"managedDataSource":"` + managed + `"` + prefixComma(spec) + `},"status":{` + status + `}}`
}

func TestImagesTableColumns(t *testing.T) {
	tbl := storTable(t, "images")
	all, defaults := storeColumnKeys(tbl)
	want := []string{"namespace", "name", "ready", "sourceKind", "source", "size", "schedule", "importsToKeep", "lastImport", "usedBy", "importSource", "cron", "created", "console"}
	if !sameList(all, want) {
		t.Fatalf("columns %v, want %v", all, want)
	}
	if !sameList(defaults, []string{"namespace", "name", "ready", "sourceKind", "source", "size", "schedule", "lastImport", "usedBy"}) {
		t.Errorf("visible by default: %v", defaults)
	}
	if tbl.Needs != resDS {
		t.Errorf("needs %q", tbl.Needs)
	}
}

func TestADataSourceRowJoinsItsCronItsSourceClaimAndTheVMsThatUseIt(t *testing.T) {
	s := storeSnap{objs: map[string][]string{
		resDS: {ds("rhel9", `"source":{"pvc":{"name":"rhel9-aaa","namespace":"`+goldNS+`"}}`, `"conditions":[{"type":"Ready","status":"True"}]`)},
		resDIC: {dic("rhel9-image-cron", "rhel9", `"schedule":"0 */12 * * *","importsToKeep":3,"template":{"spec":{"source":{"registry":{"url":"docker://registry.redhat.io/rhel9/rhel-guest-image:latest"}}}}`,
			`"lastImportTimestamp":"2026-11-18T12:00:00Z","lastImportedPVC":{"name":"rhel9-aaa","namespace":"`+goldNS+`"}`)},
		resPVC: {`{"metadata":{"name":"rhel9-aaa","namespace":"` + goldNS + `"},"status":{"capacity":{"storage":"30Gi"}}}`},
		snapshotResVMs: {
			`{"metadata":{"name":"a","namespace":"n"},"spec":{"dataVolumeTemplates":[{"metadata":{"name":"a-root"},"spec":{"sourceRef":{"kind":"DataSource","name":"rhel9","namespace":"` + goldNS + `"}}}]}}`,
			`{"metadata":{"name":"b","namespace":"m"},"spec":{"dataVolumeTemplates":[{"metadata":{"name":"b-root"},"spec":{"sourceRef":{"kind":"DataSource","name":"rhel9","namespace":"` + goldNS + `"}}}]}}`,
			`{"metadata":{"name":"c","namespace":"m"},"spec":{"dataVolumeTemplates":[{"metadata":{"name":"c-root"},"spec":{"sourceRef":{"kind":"DataSource","name":"fedora","namespace":"` + goldNS + `"}}}]}}`,
			`{"metadata":{"name":"d","namespace":"m"},"spec":{"dataVolumeTemplates":[{"metadata":{"name":"d-root"},"spec":{"sourceRef":{"kind":"DataSource","name":"rhel9"}}}]}}`,
		},
	}}.snap(t)
	wantCells(t, "rhel9", storeCells(t, "images", s, goldNS+"/rhel9"), map[string]tables.Cell{
		"ready": "Ready", "sourceKind": "pvc", "source": "rhel9-aaa", "size": int64(30) << 30, "schedule": "0 */12 * * *", "importsToKeep": int64(3),
		"lastImport": "2026-11-18T12:00:00Z", "usedBy": int64(2), "cron": "rhel9-image-cron", "importSource": "docker://registry.redhat.io/rhel9/rhel-guest-image:latest"})
}

func TestUsedByCountsVMsThatNameTheDataSourceInTheirOwnNamespaceWhenNoneIsGiven(t *testing.T) {
	s := storeSnap{objs: map[string][]string{
		resDS: {`{"metadata":{"name":"local","namespace":"n"},"status":{}}`},
		snapshotResVMs: {
			`{"metadata":{"name":"a","namespace":"n"},"spec":{"dataVolumeTemplates":[{"metadata":{"name":"r"},"spec":{"sourceRef":{"kind":"DataSource","name":"local"}}}]}}`,
			`{"metadata":{"name":"b","namespace":"other"},"spec":{"dataVolumeTemplates":[{"metadata":{"name":"r"},"spec":{"sourceRef":{"kind":"DataSource","name":"local"}}}]}}`,
		},
	}}.snap(t)
	if got := storeCells(t, "images", s, "n/local")["usedBy"]; got != int64(1) {
		t.Errorf("usedBy = %v, want 1: a sourceRef with no namespace means the VM's own", got)
	}
}

func TestReadyIsNotReadyWhenTheConditionIsFalseAndNotKnownWhenAbsent(t *testing.T) {
	s := storeSnap{objs: map[string][]string{resDS: {
		ds("ok", "", `"conditions":[{"type":"Ready","status":"True"}]`),
		ds("bad", "", `"conditions":[{"type":"Ready","status":"False","reason":"NoSource"}]`),
		ds("none", "", ""),
	}}}.snap(t)
	for name, want := range map[string]tables.Cell{"ok": "Ready", "bad": "Not ready", "none": nil} {
		if got := storeCells(t, "images", s, goldNS+"/"+name)["ready"]; got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
}

func TestADataSourceFromASnapshotNamesTheSnapshot(t *testing.T) {
	s := storeSnap{objs: map[string][]string{resDS: {ds("snap", `"source":{"snapshot":{"name":"s1","namespace":"x"}}`, "")}}}.snap(t)
	c := storeCells(t, "images", s, goldNS+"/snap")
	if c["sourceKind"] != "snapshot" || c["source"] != "s1" || c["size"] != nil {
		t.Errorf("%v", c)
	}
}

func TestACronWhoseDataSourceIsMissingStillGetsARow(t *testing.T) {
	s := storeSnap{objs: map[string][]string{
		resDS:  {ds("rhel9", "", "")},
		resDIC: {dic("lonely-cron", "fedora", `"schedule":"0 0 * * *"`, "")},
	}}.snap(t)
	rows := storeRows(t, "images", s)
	if len(rows) != 2 {
		t.Fatalf("rows %v", keysOf(rows))
	}
	c := rows[goldNS+"/fedora"]
	if c == nil || c["ready"] != nil || c["schedule"] != "0 0 * * *" || c["cron"] != "lonely-cron" {
		t.Errorf("a cron with no data source: %v", c)
	}
}

func TestUsedByAndSizeAreNotKnownWhenTheVMsOrClaimsWereNotRead(t *testing.T) {
	s := storeSnap{objs: map[string][]string{resDS: {ds("rhel9", `"source":{"pvc":{"name":"x"}}`, "")}}, refused: []string{snapshotResVMs, resPVC}}.snap(t)
	c := storeCells(t, "images", s, goldNS+"/rhel9")
	if c["usedBy"] != nil || c["size"] != nil {
		t.Errorf("usedBy %v size %v: unread is not zero", c["usedBy"], c["size"])
	}
}

func TestImagesAreNotInstalledWhenCDIIsNotServed(t *testing.T) {
	if st := storTable(t, "images").State(storeSnap{missing: []string{resDS, resDIC}}.snap(t)); st.Kind != tables.StateNotInstalled {
		t.Errorf("%+v", st)
	}
}
