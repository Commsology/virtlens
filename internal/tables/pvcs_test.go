package tables_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/tables"
)

func TestPVCsTableColumns(t *testing.T) {
	all, defaults := storeColumnKeys(storTable(t, "pvcs"))
	want := []string{"namespace", "name", "status", "capacity", "requested", "used", "usedReason", "storageClass", "volumeMode", "accessModes", "category", "vm", "dataVolume", "orphan", "orphanReason", "freesSpaceOnDelete", "pv", "created", "console"}
	if !sameList(all, want) {
		t.Fatalf("columns %v, want %v", all, want)
	}
	if !sameList(defaults, []string{"namespace", "name", "status", "capacity", "storageClass", "category", "vm", "orphan", "created"}) {
		t.Errorf("visible by default: %v", defaults)
	}
	for _, c := range storTable(t, "pvcs").Columns {
		if c.Key == "storageClass" && (c.Type != tables.TypeLink || c.LinkTable != "storageClasses" || c.LinkColumn != "name") {
			t.Errorf("storageClass should open the class: %+v", c)
		}
	}
	if storTable(t, "pvcs").Needs != resPVC {
		t.Errorf("needs %q", storTable(t, "pvcs").Needs)
	}
}

func TestACapacityAndRequestAreTheirOwnValuesAndAPendingClaimIsNeverZeroBytes(t *testing.T) {
	s := storeSnap{objs: map[string][]string{resPVC: {
		jsonPVC("n", "bound", "", `"storageClassName":"ceph","volumeMode":"Block","accessModes":["ReadWriteMany","ReadWriteOnce"],"volumeName":"pv-1"`, `"phase":"Bound","capacity":{"storage":"32Gi"}`),
		jsonPVC("n", "waiting", "", `"storageClassName":"ibm"`, `"phase":"Pending"`),
		`{"metadata":{"name":"bare","namespace":"n"}}`,
	}}}.snap(t)
	wantCells(t, "bound", storeCells(t, "pvcs", s, "n/bound"), map[string]tables.Cell{
		"status": "Bound", "capacity": int64(32) << 30, "requested": int64(10) << 30, "storageClass": "ceph", "volumeMode": "Block",
		"accessModes": "ReadWriteMany, ReadWriteOnce", "pv": "pv-1"})
	w := storeCells(t, "pvcs", s, "n/waiting")
	if w["capacity"] != nil || w["requested"] != int64(10)<<30 || w["status"] != "Pending" {
		t.Errorf("a claim waiting to bind has a request and no capacity: %v", w)
	}
	b := storeCells(t, "pvcs", s, "n/bare")
	for _, k := range []string{"status", "capacity", "requested", "storageClass", "volumeMode", "accessModes", "pv", "created"} {
		if b[k] != nil {
			t.Errorf("bare %s = %#v, want not known", k, b[k])
		}
	}
}

func TestCategoryFollowsTheRuleOrderStateExportGoldenHotplugVMDiskAppData(t *testing.T) {
	const gold = "openshift-virtualization-os-images"
	for _, c := range []struct {
		name, want     string
		pvc            string
		vms, dss, dics []string
	}{
		{"vm state by label", "VM state", jsonPVC("n", "persistent-state-for-a-x1y2z", `"labels":{"persistent-state-for":"a"}`, "", `"phase":"Bound"`), []string{storeVM("n", "a", "")}, nil, nil},
		{"vm state by name when the label is missing", "VM state", jsonPVC("n", "persistent-state-for-a-x1y2z", "", "", ""), nil, nil, nil},
		{"export by owner", "Export", jsonPVC("n", "exp-disk", `"ownerReferences":[{"apiVersion":"export.kubevirt.io/v1beta1","kind":"VirtualMachineExport","name":"exp","uid":"u"}]`, "", ""), nil, nil, nil},
		{"golden by data source", "Golden image", jsonPVC(gold, "rhel9-aaa", "", "", ""), nil,
			[]string{`{"metadata":{"name":"rhel9","namespace":"` + gold + `"},"spec":{"source":{"pvc":{"name":"rhel9-aaa","namespace":"` + gold + `"}}}}`}, nil},
		{"golden by the cron's last import", "Golden image", jsonPVC(gold, "fedora-bbb", "", "", ""), nil, nil,
			[]string{`{"metadata":{"name":"fedora-cron","namespace":"` + gold + `"},"status":{"lastImportedPVC":{"name":"fedora-bbb","namespace":"` + gold + `"}}}`}},
		{"golden by the cron's label", "Golden image", jsonPVC(gold, "old-ccc", `"labels":{"cdi.kubevirt.io/dataImportCron":"fedora-cron"}`, "", ""), nil, nil, nil},
		{"hotplug", "Hotplug", jsonPVC("n", "extra", "", "", ""), []string{storeVM("n", "a", `{"name":"extra","persistentVolumeClaim":{"claimName":"extra","hotpluggable":true}}`)}, nil, nil},
		{"hotplug through a data volume", "Hotplug", jsonPVC("n", "extra", "", "", ""), []string{storeVM("n", "a", `{"name":"extra","dataVolume":{"name":"extra","hotpluggable":true}}`)}, nil, nil},
		{"vm disk by claim", "VM disk", jsonPVC("n", "root", "", "", ""), []string{storeVM("n", "a", `{"name":"r","persistentVolumeClaim":{"claimName":"root"}}`)}, nil, nil},
		{"vm disk by data volume name", "VM disk", jsonPVC("n", "root", cdiMeta, "", ""), []string{storeVM("n", "a", `{"name":"r","dataVolume":{"name":"root"}}`)}, nil, nil},
		{"vm disk by owner VM", "VM disk", jsonPVC("n", "root", `"ownerReferences":[{"kind":"VirtualMachine","name":"a","uid":"u"}]`, "", ""), []string{storeVM("n", "a", "")}, nil, nil},
		{"a claim only another namespace's VM names is not that VM's disk", "App data", jsonPVC("n", "root", "", "", ""), []string{storeVM("other", "a", `{"name":"r","persistentVolumeClaim":{"claimName":"root"}}`)}, nil, nil},
		{"app data", "App data", jsonPVC("n", "db-data", "", "", ""), nil, nil, nil},
		// Rule order: state beats export beats golden beats hotplug beats disk.
		{"state beats a VM that uses it", "VM state", jsonPVC("n", "persistent-state-for-a-x", `"labels":{"persistent-state-for":"a"}`, "", ""), []string{storeVM("n", "a", `{"name":"s","persistentVolumeClaim":{"claimName":"persistent-state-for-a-x"}}`)}, nil, nil},
		{"golden beats a VM that uses it", "Golden image", jsonPVC(gold, "rhel9-aaa", "", "", ""), []string{storeVM(gold, "a", `{"name":"r","persistentVolumeClaim":{"claimName":"rhel9-aaa"}}`)},
			[]string{`{"metadata":{"name":"rhel9","namespace":"` + gold + `"},"spec":{"source":{"pvc":{"name":"rhel9-aaa"}}}}`}, nil},
		{"hotplug beats disk", "Hotplug", jsonPVC("n", "x", "", "", ""), []string{storeVM("n", "a", `{"name":"x","persistentVolumeClaim":{"claimName":"x","hotpluggable":true}}`), storeVM("n", "b", `{"name":"x","persistentVolumeClaim":{"claimName":"x"}}`)}, nil, nil},
		{"a claim CDI made and nothing uses is still a VM disk", "VM disk", jsonPVC("n", "leftover", cdiMeta, "", ""), nil, nil, nil},
	} {
		s := storeSnap{objs: map[string][]string{resPVC: {c.pvc}, snapshotResVMs: c.vms, resDS: c.dss, resDIC: c.dics}}.snap(t)
		var row string
		for id := range storeRows(t, "pvcs", s) {
			row = id
		}
		if got := storeCells(t, "pvcs", s, row)["category"]; got != c.want {
			t.Errorf("%s: category %v, want %s", c.name, got, c.want)
		}
	}
}

func TestTheVMColumnNamesTheVMsThatOwnOrUseTheClaim(t *testing.T) {
	s := storeSnap{objs: map[string][]string{
		resPVC: {jsonPVC("n", "shared", "", "", ""), jsonPVC("n", "owned", `"ownerReferences":[{"kind":"VirtualMachine","name":"c","uid":"u"}]`, "", ""), jsonPVC("n", "alone", "", "", "")},
		snapshotResVMs: {
			storeVM("n", "a", `{"name":"s","persistentVolumeClaim":{"claimName":"shared"}}`),
			storeVM("n", "b", `{"name":"s","persistentVolumeClaim":{"claimName":"shared"}}`),
			storeVM("n", "c", ""),
		},
	}}.snap(t)
	if got := storeCells(t, "pvcs", s, "n/shared")["vm"]; got != "a, b" {
		t.Errorf("shared: %v", got)
	}
	if got := storeCells(t, "pvcs", s, "n/owned")["vm"]; got != "c" {
		t.Errorf("owned: %v", got)
	}
	if got := storeCells(t, "pvcs", s, "n/alone")["vm"]; got != nil {
		t.Errorf("alone: %v, want not known / none as a dash", got)
	}
}

func TestTheDataVolumeColumnIsTheDataVolumeOfTheSameNameOrTheOneThatOwnsTheClaim(t *testing.T) {
	s := storeSnap{objs: map[string][]string{
		resPVC: {jsonPVC("n", "same", "", "", ""), jsonPVC("n", "owned", `"ownerReferences":[{"kind":"DataVolume","name":"the-dv","uid":"u","controller":true}]`, "", ""), jsonPVC("n", "none", "", "", "")},
		resDV:  {`{"metadata":{"name":"same","namespace":"n"}}`, `{"metadata":{"name":"the-dv","namespace":"n"}}`},
	}}.snap(t)
	for row, want := range map[string]tables.Cell{"n/same": "same", "n/owned": "the-dv", "n/none": nil} {
		if got := storeCells(t, "pvcs", s, row)["dataVolume"]; got != want {
			t.Errorf("%s: %v, want %v", row, got, want)
		}
	}
}

// The orphan rule. A claim is "Yes" only when it was made for a VM or a data
// volume and nothing reads it now; "Review" when it may belong to a migration
// that is not finished or a VM that may come back; not known when only a pod
// could tell, because pods are not read.
const (
	planLabels  = `"labels":{"plan":"plan-uid-1","vmID":"vm-7","migration":"mig-uid-1","plan-name":"move-a"},` + cdiMetaBody
	cdiMetaBody = `"annotations":{"cdi.kubevirt.io/storage.contentType":"kubevirt"}`
)

func plan(uid, conds string) string {
	return `{"metadata":{"name":"move-a","namespace":"openshift-mtv","uid":"` + uid + `"},"status":{"conditions":[` + conds + `]}}`
}
func mtvCond(typ, status string) string { return `{"type":"` + typ + `","status":"` + status + `"}` }
func migration(uid, planUID, conds string) string {
	return `{"metadata":{"name":"m1","namespace":"openshift-mtv","uid":"` + uid + `"},"spec":{"plan":{"name":"move-a","namespace":"openshift-mtv","uid":"` + planUID + `"}},"status":{"conditions":[` + conds + `]}}`
}

func TestOrphanRule(t *testing.T) {
	leftover := jsonPVC("n", "leftover", cdiMeta, "", "")
	mtvPVC := jsonPVC("n", "disk-0", planLabels, "", "")
	for _, c := range []struct {
		name   string
		store  storeSnap
		row    string
		want   tables.Cell
		reason string // a word the reason must contain
	}{
		{"made by CDI, no DV, no VM", storeSnap{objs: map[string][]string{resPVC: {leftover}}}, "n/leftover", "Yes", "nothing"},
		{"used by a VM", storeSnap{objs: map[string][]string{resPVC: {jsonPVC("n", "root", cdiMeta, "", "")}, snapshotResVMs: {storeVM("n", "a", `{"name":"r","persistentVolumeClaim":{"claimName":"root"}}`)}}}, "n/root", "No", "VM"},
		{"its data volume still exists", storeSnap{objs: map[string][]string{resPVC: {leftover}, resDV: {`{"metadata":{"name":"leftover","namespace":"n"}}`}}}, "n/leftover", "No", "data volume"},
		{"owned by a data volume that exists", storeSnap{objs: map[string][]string{resPVC: {jsonPVC("n", "c", `"ownerReferences":[{"kind":"DataVolume","name":"dv","uid":"u"}],`+cdiMetaBody, "", "")}, resDV: {`{"metadata":{"name":"dv","namespace":"n"}}`}}}, "n/c", "No", "data volume"},
		{"a golden image", storeSnap{objs: map[string][]string{resPVC: {jsonPVC("n", "g", `"labels":{"cdi.kubevirt.io/dataImportCron":"c"},`+cdiMetaBody, "", "")}}}, "n/g", "No", "golden"},
		{"an export", storeSnap{objs: map[string][]string{resPVC: {jsonPVC("n", "e", `"ownerReferences":[{"kind":"VirtualMachineExport","name":"x","uid":"u"}]`, "", "")}}}, "n/e", "No", "export"},
		{"app data no pod mounts is for review", storeSnap{objs: map[string][]string{resPVC: {jsonPVC("n", "app", "", "", "")}}}, "n/app", "Review", "scaled to zero"},
		{"a VM state claim whose VM is there", storeSnap{objs: map[string][]string{resPVC: {jsonPVC("n", "persistent-state-for-a-x", `"labels":{"persistent-state-for":"a"}`, "", "")}, snapshotResVMs: {storeVM("n", "a", "")}}}, "n/persistent-state-for-a-x", "No", "VM"},
		{"a VM state claim whose VM is gone is for review, never orphan: it may hold the TPM keys", storeSnap{objs: map[string][]string{resPVC: {jsonPVC("n", "persistent-state-for-a-x", `"labels":{"persistent-state-for":"a"}`, "", "")}, snapshotResVMs: {}}}, "n/persistent-state-for-a-x", "Review", "TPM"},
		// MTV: the critical cases.
		{"MTV plan executing", storeSnap{objs: map[string][]string{resPVC: {mtvPVC}, resPlans: {plan("plan-uid-1", mtvCond("Executing", "True"))}}}, "n/disk-0", "Review", "move-a"},
		{"MTV plan failed may be resumed", storeSnap{objs: map[string][]string{resPVC: {mtvPVC}, resPlans: {plan("plan-uid-1", mtvCond("Failed", "True"))}}}, "n/disk-0", "Review", "move-a"},
		{"MTV plan not started", storeSnap{objs: map[string][]string{resPVC: {mtvPVC}, resPlans: {plan("plan-uid-1", mtvCond("Ready", "True"))}}}, "n/disk-0", "Review", "move-a"},
		{"MTV plans not served", storeSnap{objs: map[string][]string{resPVC: {mtvPVC}}, missing: []string{resPlans, resMigs}}, "n/disk-0", "Review", "cannot tell"},
		{"MTV plans refused", storeSnap{objs: map[string][]string{resPVC: {mtvPVC}}, refused: []string{resPlans}}, "n/disk-0", "Review", "cannot tell"},
		{"MTV plan found, migration running", storeSnap{objs: map[string][]string{resPVC: {mtvPVC}, resPlans: {plan("plan-uid-1", mtvCond("Succeeded", "True"))}, resMigs: {migration("mig-uid-1", "plan-uid-1", mtvCond("Running", "True"))}}}, "n/disk-0", "Review", "running"},
		{"MTV plan succeeded", storeSnap{objs: map[string][]string{resPVC: {mtvPVC}, resPlans: {plan("plan-uid-1", mtvCond("Succeeded", "True"))}, resMigs: {migration("mig-uid-1", "plan-uid-1", mtvCond("Succeeded", "True"))}}}, "n/disk-0", "Yes", "finished"},
		{"MTV plan canceled", storeSnap{objs: map[string][]string{resPVC: {mtvPVC}, resPlans: {plan("plan-uid-1", mtvCond("Canceled", "True"))}}}, "n/disk-0", "Yes", "finished"},
		{"MTV plan gone", storeSnap{objs: map[string][]string{resPVC: {mtvPVC}, resPlans: {plan("some-other", mtvCond("Executing", "True"))}}}, "n/disk-0", "Yes", "no longer exists"},
		{"MTV plan gone but migrations unreadable is still decided by the plan list", storeSnap{objs: map[string][]string{resPVC: {mtvPVC}, resPlans: {}}, refused: []string{resMigs}}, "n/disk-0", "Yes", "no longer exists"},
		{"MTV plan executing and migrations unreadable", storeSnap{objs: map[string][]string{resPVC: {mtvPVC}, resPlans: {plan("plan-uid-1", mtvCond("Executing", "True"))}}, refused: []string{resMigs}}, "n/disk-0", "Review", "move-a"},
		{"MTV plan finished but the migration list is unreadable: a newer migration cannot be ruled out", storeSnap{objs: map[string][]string{resPVC: {mtvPVC}, resPlans: {plan("plan-uid-1", mtvCond("Succeeded", "True"))}}, refused: []string{resMigs}}, "n/disk-0", "Review", "cannot tell"},
		// VMs unreadable: nothing can be called unreferenced.
		{"VMs refused", storeSnap{objs: map[string][]string{resPVC: {leftover}}, refused: []string{snapshotResVMs}}, "n/leftover", nil, "VMs"},
		{"VMs refused still keeps MTV claims for review", storeSnap{objs: map[string][]string{resPVC: {mtvPVC}, resPlans: {plan("plan-uid-1", mtvCond("Executing", "True"))}}, refused: []string{snapshotResVMs}}, "n/disk-0", "Review", "move-a"},
		{"data volumes refused", storeSnap{objs: map[string][]string{resPVC: {leftover}}, refused: []string{resDV}}, "n/leftover", nil, "data volumes"},
		{"data volumes not served is fine: there are none", storeSnap{objs: map[string][]string{resPVC: {leftover}}, missing: []string{resDV, resDS, resDIC}}, "n/leftover", "Yes", "nothing"},
	} {
		s := c.store.snap(t)
		if _, ok := s.Objects[snapshotResVMs]; !ok && !contains(c.store.refused, snapshotResVMs) {
			s.Objects[snapshotResVMs] = nil // read, and there are none
		}
		cells := storeCells(t, "pvcs", s, c.row)
		if cells["orphan"] != c.want {
			t.Errorf("%s: orphan = %#v, want %#v (reason %v)", c.name, cells["orphan"], c.want, cells["orphanReason"])
		}
		if r, _ := cells["orphanReason"].(string); !strings.Contains(strings.ToLower(r), strings.ToLower(c.reason)) {
			t.Errorf("%s: reason %q does not say %q", c.name, r, c.reason)
		}
	}
}

func contains(l []string, v string) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

// However the plan and migration objects are, and whether they can be read, a
// claim a plan labelled is never called an orphan unless the plan is shown to
// be finished or gone.
func TestAnMTVClaimIsNeverAnOrphanWhileItsPlanIsNotShownFinishedOrGone(t *testing.T) {
	mtvPVC := jsonPVC("n", "disk-0", planLabels, "", "")
	finished := map[string]bool{"Succeeded": true, "Canceled": true}
	for _, planCond := range []string{"Executing", "Failed", "Ready", "Running", "Archived", ""} {
		for _, migCond := range []string{"Running", "Failed", "Ready", ""} {
			for _, readable := range []string{"both", "plans only", "migrations only", "neither"} {
				store := storeSnap{objs: map[string][]string{resPVC: {mtvPVC}}}
				var plans, migs []string
				if planCond != "" {
					plans = []string{plan("plan-uid-1", mtvCond(planCond, "True"))}
				} else {
					plans = []string{plan("plan-uid-1", "")}
				}
				migs = []string{migration("mig-uid-1", "plan-uid-1", func() string {
					if migCond == "" {
						return ""
					}
					return mtvCond(migCond, "True")
				}())}
				switch readable {
				case "both":
					store.objs[resPlans], store.objs[resMigs] = plans, migs
				case "plans only":
					store.objs[resPlans], store.refused = plans, []string{resMigs}
				case "migrations only":
					store.objs[resMigs], store.refused = migs, []string{resPlans}
				case "neither":
					store.refused = []string{resPlans, resMigs}
				}
				s := store.snap(t)
				s.Objects[snapshotResVMs] = nil
				got := storeCells(t, "pvcs", s, "n/disk-0")["orphan"]
				if got == "Yes" || got == nil {
					t.Errorf("plan %q, migration %q, readable %s: orphan = %v, want Review", planCond, migCond, readable, got)
				}
			}
		}
	}
	_ = finished
}

func TestFreesSpaceOnDeleteFollowsTheVolumesReclaimPolicy(t *testing.T) {
	pv := func(name, policy string) string {
		return `{"metadata":{"name":"` + name + `"},"spec":{"persistentVolumeReclaimPolicy":"` + policy + `","storageClassName":"keep"}}`
	}
	s := storeSnap{objs: map[string][]string{
		resPVC: {
			jsonPVC("n", "del", "", `"volumeName":"pv-del","storageClassName":"keep"`, `"phase":"Bound"`),
			jsonPVC("n", "ret", "", `"volumeName":"pv-ret","storageClassName":"keep"`, `"phase":"Bound"`),
			jsonPVC("n", "nopv", "", `"volumeName":"pv-unread","storageClassName":"keep"`, `"phase":"Bound"`),
			jsonPVC("n", "nopvnoclass", "", `"volumeName":"pv-unread","storageClassName":"gone"`, `"phase":"Bound"`),
			jsonPVC("n", "pending", "", `"storageClassName":"keep"`, `"phase":"Pending"`),
		},
		resPV: {pv("pv-del", "Delete"), pv("pv-ret", "Retain")},
		resSC: {`{"metadata":{"name":"keep"},"reclaimPolicy":"Retain"}`},
	}}.snap(t)
	for row, want := range map[string]tables.Cell{"n/del": "Yes", "n/ret": "No", "n/nopv": "No", "n/nopvnoclass": nil, "n/pending": "No"} {
		if got := storeCells(t, "pvcs", s, row)["freesSpaceOnDelete"]; got != want {
			t.Errorf("%s: %v, want %v", row, got, want)
		}
	}
}

func TestAClaimsStorageClassComesFromItsSpecAndAnEmptyClassIsNotKnown(t *testing.T) {
	s := storeSnap{objs: map[string][]string{resPVC: {jsonPVC("n", "a", "", `"storageClassName":""`, "")}}}.snap(t)
	if got := storeCells(t, "pvcs", s, "n/a")["storageClass"]; got != nil {
		t.Errorf("an empty class name is no class: %v", got)
	}
}

func TestPVCsAreNotInstalledOrRefusedLikeAnyTable(t *testing.T) {
	tbl := storTable(t, "pvcs")
	if st := tbl.State(storeSnap{refused: []string{resPVC}}.snap(t)); st.Kind != tables.StateRefused {
		t.Errorf("%+v", st)
	}
}
