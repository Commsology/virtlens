package tables_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/tables"
)

func dv(name, spec, status string) string {
	return `{"metadata":{"name":"` + name + `","namespace":"n","creationTimestamp":"2026-11-01T08:00:00Z"},"spec":{` + spec + `},"status":{` + status + `}}`
}

func TestDataVolumesTableColumns(t *testing.T) {
	tbl := storTable(t, "dataVolumes")
	all, defaults := storeColumnKeys(tbl)
	want := []string{"namespace", "name", "phase", "progress", "source", "storageClass", "size", "ownerVM", "conditions", "restarts", "created", "console"}
	if !sameList(all, want) {
		t.Fatalf("columns %v, want %v", all, want)
	}
	if !sameList(defaults, []string{"namespace", "name", "phase", "progress", "source", "storageClass", "size", "ownerVM", "restarts"}) {
		t.Errorf("visible by default: %v", defaults)
	}
	if tbl.Needs != resDV {
		t.Errorf("needs %q", tbl.Needs)
	}
}

func TestADataVolumesSourceIsOneOfTheTypesTheDataModelNames(t *testing.T) {
	for source, want := range map[string]tables.Cell{
		`"http":{"url":"https://x"}`:              "http",
		`"registry":{"url":"docker://x"}`:         "registry",
		`"pvc":{"name":"a","namespace":"b"}`:      "pvc",
		`"snapshot":{"name":"a","namespace":"b"}`: "snapshot",
		`"upload":{}`:                    "upload",
		`"blank":{}`:                     "blank",
		`"vddk":{"url":"https://v"}`:     "vddk",
		`"imageio":{"url":"https://o"}`:  "imageio",
		`"s3":{"url":"https://o"}`:       "s3",
		`"gcs":{"url":"https://o"}`:      "gcs",
		`"blank":{}, "pvc":{"name":"a"}`: nil, // two sources is not a valid object: not known, not a guess
	} {
		s := storeSnap{objs: map[string][]string{resDV: {dv("d", `"source":{`+source+`}`, "")}}}.snap(t)
		if got := storeCells(t, "dataVolumes", s, "n/d")["source"]; got != want {
			t.Errorf("source %s shown as %v, want %v", source, got, want)
		}
	}
	s := storeSnap{objs: map[string][]string{resDV: {
		dv("viaref", `"sourceRef":{"kind":"DataSource","name":"rhel9","namespace":"openshift-virtualization-os-images"}`, ""),
		dv("nosource", `"storage":{}`, ""),
	}}}.snap(t)
	if got := storeCells(t, "dataVolumes", s, "n/viaref")["source"]; got != "dataSource" {
		t.Errorf("a data volume made from a DataSource shows %v", got)
	}
	if got := storeCells(t, "dataVolumes", s, "n/nosource")["source"]; got != nil {
		t.Errorf("no source: %v", got)
	}
}

func TestPhaseProgressRestartsConditionsSizeAndClass(t *testing.T) {
	s := storeSnap{objs: map[string][]string{resDV: {
		dv("failed", `"source":{"registry":{}},"storage":{"storageClassName":"ceph","resources":{"requests":{"storage":"30Gi"}}}`,
			`"phase":"Failed","progress":"N/A","restartCount":3,"conditions":[{"type":"Bound","status":"True"},{"type":"Running","status":"False","reason":"Error","message":"connection refused"}]`),
		dv("ok", `"source":{"blank":{}},"pvc":{"storageClassName":"ibm","resources":{"requests":{"storage":"5Gi"}}}`, `"phase":"Succeeded","progress":"100.0%"`),
		dv("bare", "", ""),
	}}}.snap(t)
	wantCells(t, "failed", storeCells(t, "dataVolumes", s, "n/failed"), map[string]tables.Cell{
		"phase": "Failed", "progress": "N/A", "restarts": int64(3), "storageClass": "ceph", "size": int64(30) << 30,
		"conditions": "Bound=True, Running=False (Error: connection refused)", "created": "2026-11-01T08:00:00Z"})
	wantCells(t, "ok", storeCells(t, "dataVolumes", s, "n/ok"), map[string]tables.Cell{"phase": "Succeeded", "progress": "100.0%", "storageClass": "ibm", "size": int64(5) << 30})
	b := storeCells(t, "dataVolumes", s, "n/bare")
	for _, k := range []string{"phase", "progress", "restarts", "storageClass", "size", "conditions", "source"} {
		if b[k] != nil {
			t.Errorf("bare %s = %#v: not reported, so not known (a restart count of 0 is only known when the status says it)", k, b[k])
		}
	}
}

func TestOwnerVMIsTheOwnerReferenceElseTheVMThatListsTheDataVolume(t *testing.T) {
	s := storeSnap{objs: map[string][]string{
		resDV: {
			`{"metadata":{"name":"owned","namespace":"n","ownerReferences":[{"kind":"VirtualMachine","name":"a","uid":"u","controller":true}]}}`,
			`{"metadata":{"name":"template","namespace":"n"}}`,
			`{"metadata":{"name":"volume","namespace":"n"}}`,
			`{"metadata":{"name":"nobody","namespace":"n"}}`,
		},
		snapshotResVMs: {
			`{"metadata":{"name":"b","namespace":"n"},"spec":{"dataVolumeTemplates":[{"metadata":{"name":"template"}}]}}`,
			storeVM("n", "c", `{"name":"v","dataVolume":{"name":"volume"}}`),
		},
	}}.snap(t)
	for row, want := range map[string]tables.Cell{"n/owned": "a", "n/template": "b", "n/volume": "c", "n/nobody": nil} {
		if got := storeCells(t, "dataVolumes", s, row)["ownerVM"]; got != want {
			t.Errorf("%s: %v, want %v", row, got, want)
		}
	}
}

func TestOwnerVMIsNotKnownWhenTheVMsWereNotRead(t *testing.T) {
	s := storeSnap{objs: map[string][]string{resDV: {`{"metadata":{"name":"d","namespace":"n"}}`}}, refused: []string{snapshotResVMs}}.snap(t)
	if got := storeCells(t, "dataVolumes", s, "n/d")["ownerVM"]; got != nil {
		t.Errorf("%v: a VM that was not listed cannot be said not to exist", got)
	}
}

func TestDataVolumesAreNotInstalledWhenCDIIsNotServed(t *testing.T) {
	st := storTable(t, "dataVolumes").State(storeSnap{missing: []string{resDV}}.snap(t))
	if st.Kind != tables.StateNotInstalled {
		t.Errorf("%+v", st)
	}
}
