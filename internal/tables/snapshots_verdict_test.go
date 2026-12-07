package tables_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// A content nothing refers to is one of four things, and only the first is an orphan.
const (
	verdictOrphan  = "Orphan"
	verdictWaiting = "Waiting to be bound"
	verdictDeleted = "Being deleted"
	verdictUnknown = "Not known"
)

func vscMeta(name, extra, spec, status string) string {
	return `{"metadata":{"name":"` + name + `","creationTimestamp":"2026-11-10T01:00:00Z"` + extra + `},"spec":` + spec + `,"status":` + status + `}`
}

const refGone = `"volumeSnapshotRef":{"name":"gone","namespace":"team"}`

func contentRow(t *testing.T, s snapSnap, name string) map[string]tables.Cell {
	t.Helper()
	return s.rows(t, "snapshotContents")[name]
}

// External-snapshotter requires a pre-provisioned content to name its VolumeSnapshot
// before that exists, so a missing one is a snapshot not made yet.
func TestAPreProvisionedContentWhoseVolumeSnapshotDoesNotExistYetIsWaitingNotOrphaned(t *testing.T) {
	s := snapSnap{vsc: []string{
		vscMeta("pre", "", `{"deletionPolicy":"Delete","driver":"d","source":{"snapshotHandle":"pre-1"},`+refGone+`}`, `{}`),
		vscMeta("dynamic", "", `{"deletionPolicy":"Delete","driver":"d","volumeSnapshotRef":{"name":"gone-2","namespace":"team"}}`, `{"restoreSize":1073741824}`),
	}}
	pre := contentRow(t, s, "pre")
	if pre == nil || pre["status"] != verdictWaiting || pre["freesSpace"] != nil || !strings.Contains(pre["reason"].(string), "team/gone") {
		t.Fatalf("pre-provisioned: %v", pre)
	}
	if d := contentRow(t, s, "dynamic"); d["status"] != verdictOrphan || d["freesSpace"] != "Yes" {
		t.Errorf("a dynamic content with no VolumeSnapshot is an orphan: %v", d)
	}
	res := runContents(t, s, "")
	if g, _ := totalOf(res, "driver", "d"); g.Rows != 1 {
		t.Errorf("the totals count %d rows; only the orphan is counted", g.Rows)
	}
	if res.Total != 2 {
		t.Errorf("both are listed: %d", res.Total)
	}
}

func TestAContentBeingDeletedIsNotListedAsOneThatFreesSpace(t *testing.T) {
	s := snapSnap{vsc: []string{
		vscMeta("dying", `,"deletionTimestamp":"2026-11-19T00:00:00Z"`, `{"deletionPolicy":"Delete","driver":"d",`+refGone+`}`, `{"restoreSize":1073741824}`),
		vscMeta("orphan", "", `{"deletionPolicy":"Delete","driver":"d","volumeSnapshotRef":{"name":"gone-2","namespace":"team"}}`, `{"restoreSize":1073741824}`),
	}}
	d := contentRow(t, s, "dying")
	if d == nil || d["status"] != verdictDeleted || d["freesSpace"] != nil {
		t.Fatalf("being deleted: %v", d)
	}
	res := runContents(t, s, "")
	g, _ := totalOf(res, "driver", "d")
	if g.Rows != 1 || g.Bytes == nil || *g.Bytes != 1<<30 || g.FreesBytes == nil || *g.FreesBytes != 1<<30 {
		t.Errorf("the totals include a content that is being deleted: %+v", g)
	}
	// A content being deleted that is bound to a live VolumeSnapshot is not listed at all.
	bound := snapSnap{
		vs:  []string{vsObj("team", "alive", "", `{"source":{"persistentVolumeClaimName":"x"}}`, `{"boundVolumeSnapshotContentName":"c"}`)},
		vsc: []string{vscMeta("c", `,"deletionTimestamp":"2026-11-19T00:00:00Z"`, `{"deletionPolicy":"Delete","driver":"d","volumeSnapshotRef":{"name":"alive","namespace":"team"}}`, `{}`)},
	}
	if rows := bound.rows(t, "snapshotContents"); len(rows) != 0 {
		t.Errorf("%v", keys(rows))
	}
}

// KubeVirt names the volume snapshots of a VM snapshot in its content before it
// makes them, and again while it recreates one.
func TestAContentTheVolumeBackupsOfAVMSnapshotNameIsInUse(t *testing.T) {
	for name, vmContent := range map[string]string{
		"volume backups": `{"metadata":{"name":"vmc","namespace":"team"},"spec":{"virtualMachineSnapshotName":"s","volumeBackups":[{"volumeName":"r","volumeSnapshotName":"gone"}]}}`,
		"status":         `{"metadata":{"name":"vmc","namespace":"team"},"spec":{"virtualMachineSnapshotName":"s"},"status":{"volumeSnapshotStatus":[{"volumeSnapshotName":"gone"}]}}`,
	} {
		s := snapSnap{vmContents: []string{vmContent}, vsc: []string{vscMeta("c", "", `{"deletionPolicy":"Retain","driver":"d",`+refGone+`}`, `{}`)}}
		if rows := s.rows(t, "snapshotContents"); len(rows) != 0 {
			t.Errorf("%s: listed %v", name, keys(rows))
		}
	}
	// The same name in another namespace does not make it so.
	other := snapSnap{
		vmContents: []string{`{"metadata":{"name":"vmc","namespace":"elsewhere"},"spec":{"volumeBackups":[{"volumeSnapshotName":"gone"}]}}`},
		vsc:        []string{vscMeta("c", "", `{"deletionPolicy":"Retain","driver":"d",`+refGone+`}`, `{}`)},
	}
	if c := contentRow(t, other, "c"); c == nil || c["status"] != verdictOrphan {
		t.Errorf("another namespace's VM snapshot content: %v", c)
	}
}

func TestAContentThatBelongsToAGroupSnapshotIsNotAnOrphan(t *testing.T) {
	content := func(handle string) string {
		return vscMeta("member", "", `{"deletionPolicy":"Retain","driver":"d",`+refGone+`}`, `{"snapshotHandle":"`+handle+`"}`)
	}
	for name, s := range map[string]snapSnap{
		"k8s pair list":         {vsc: []string{content("h-1")}, groupContents: []string{`{"metadata":{"name":"g"},"status":{"volumeSnapshotHandlePairList":[{"volumeHandle":"v","snapshotHandle":"h-1"}]}}`}},
		"openshift pair list":   {vsc: []string{content("h-1")}, groupContentsOS: []string{`{"metadata":{"name":"g"},"status":{"volumeSnapshotHandlePairList":[{"snapshotHandle":"h-1"}]}}`}},
		"v1beta2 info list":     {vsc: []string{content("h-1")}, groupContents: []string{`{"metadata":{"name":"g"},"status":{"volumeSnapshotInfoList":[{"snapshotHandle":"h-1"}]}}`}},
		"pre-provisioned group": {vsc: []string{content("h-1")}, groupContents: []string{`{"metadata":{"name":"g"},"spec":{"source":{"groupSnapshotHandles":{"volumeSnapshotHandles":["h-1"]}}}}`}},
	} {
		if rows := s.rows(t, "snapshotContents"); len(rows) != 0 {
			t.Errorf("%s: listed %v", name, keys(rows))
		}
	}
	other := snapSnap{vsc: []string{content("h-1")}, groupContents: []string{`{"metadata":{"name":"g"},"status":{"volumeSnapshotHandlePairList":[{"snapshotHandle":"h-9"}]}}`}}
	if c := contentRow(t, other, "member"); c == nil || c["status"] != verdictOrphan {
		t.Errorf("a group with other handles: %v", c)
	}
}

// A kind the user may not read could hold the reference that makes a content
// not an orphan: the verdict is not known, and nothing is counted as an orphan.
func TestWhenAKindThatCouldNameTheContentIsRefusedTheVerdictIsNotKnown(t *testing.T) {
	for _, id := range []string{idVMSC, idVGC, idVGCOS} {
		s := snapSnap{
			scope: snapshot.Scope{FullRead: true, Refusals: []snapshot.Refusal{{Resource: id}}},
			vsc:   []string{vscMeta("c", "", `{"deletionPolicy":"Delete","driver":"d",`+refGone+`}`, `{"restoreSize":1073741824}`)},
		}
		c := contentRow(t, s, "c")
		if c == nil || c["status"] != verdictUnknown || c["freesSpace"] != nil {
			t.Errorf("%s refused: %v", id, c)
			continue
		}
		res := runContents(t, s, "")
		if _, ok := totalOf(res, "driver", "d"); ok {
			t.Errorf("%s refused: a content whose verdict is not known is in the totals", id)
		}
		if st := netTable(t, "snapshotContents").State(s.snapshot(t)); st.Kind != tables.StateOK || !strings.Contains(st.Message, "not known") {
			t.Errorf("%s refused: state %+v", id, st)
		}
	}
}

func TestTheStatusColumnTakesFourValuesAndFilters(t *testing.T) {
	c, ok := netTable(t, "snapshotContents").Column("status")
	if !ok || c.Filter != tables.FilterEnum || !c.Default || c.Type != tables.TypeBadge {
		t.Fatalf("status column %+v", c)
	}
}

func TestADeleteOrphanSaysTheControllerWouldHaveDeletedItAndRetainDoesNot(t *testing.T) {
	s := snapSnap{vsc: []string{
		vscMeta("d", "", `{"deletionPolicy":"Delete","driver":"d",`+refGone+`}`, `{}`),
		vscMeta("r", "", `{"deletionPolicy":"Retain","driver":"d","volumeSnapshotRef":{"name":"gone-2","namespace":"team"}}`, `{}`),
	}}
	if got := contentRow(t, s, "d")["reason"].(string); !strings.Contains(got, "would normally have deleted it already") || !strings.Contains(got, "check the driver") {
		t.Errorf("Delete reason %q", got)
	}
	if got := contentRow(t, s, "r")["reason"].(string); strings.Contains(got, "check the driver") {
		t.Errorf("Retain reason %q", got)
	}
}

func TestSizeAndFreesSpaceSayTheyAreTheVolumeSizeAndAtMost(t *testing.T) {
	tbl := netTable(t, "snapshotContents")
	for _, key := range []string{"size", "freesSpace"} {
		c, _ := tbl.Column(key)
		if !strings.Contains(c.Help, "can be smaller") {
			t.Errorf("%s help does not say the space really freed can be smaller than the size: %q", key, c.Help)
		}
	}
}

// A group in which every content is Retain frees nothing, and that is known. A
// group with a content whose policy is not known, or a Delete content with no size,
// may free something: not known unless a known part already frees some.
func TestAGroupOfRetainContentsFreesZeroNotUnknown(t *testing.T) {
	c := func(name, policy, size string) string {
		spec := `{"driver":"d","volumeSnapshotRef":{"name":"gone-` + name + `","namespace":"team"}`
		if policy != "" {
			spec += `,"deletionPolicy":"` + policy + `"`
		}
		return vscMeta(name, "", spec+`}`, `{`+size+`}`)
	}
	gib := `"restoreSize":1073741824`
	zero := func(s snapSnap, driver string) *int64 {
		g, _ := totalOf(runContents(t, s, ""), "driver", driver)
		return g.FreesBytes
	}
	if f := zero(snapSnap{vsc: []string{c("a", "Retain", gib), c("b", "Retain", "")}}, "d"); f == nil || *f != 0 {
		t.Errorf("all Retain: %v", f)
	}
	if f := zero(snapSnap{vsc: []string{c("a", "Retain", gib), c("b", "", gib)}}, "d"); f != nil {
		t.Errorf("a policy that is not known: %v", f)
	}
	if f := zero(snapSnap{vsc: []string{c("a", "Delete", "")}}, "d"); f != nil {
		t.Errorf("a Delete content with no size: %v", f)
	}
}
