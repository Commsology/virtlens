package tables_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// The lookup follows KubeVirt's own (pkg/instancetype/find/spec.go and
// revision.go, v1.6.0): the kind is compared without regard to case and may be
// singular or plural, the revision the VM names wins over the live object, and
// a kind KubeVirt does not know finds nothing.

const (
	liveCluster = `{"metadata":{"name":"u1.small"},"spec":{"cpu":{"guest":2},"memory":{"guest":"2Gi"}}}`
	liveNS      = `{"metadata":{"name":"u1.small","namespace":"n"},"spec":{"cpu":{"guest":3},"memory":{"guest":"3Gi"}}}`
	revision    = `{"metadata":{"name":"rev1","namespace":"n","labels":{"instancetype.kubevirt.io/object-name":"u1.small"}},"data":{"spec":{"cpu":{"guest":8},"memory":{"guest":"8Gi"}}}}`
)

func itCells(t *testing.T, vmSpec, status string, revisions ...string) map[string]tables.Cell {
	t.Helper()
	vm := `{"metadata":{"name":"a","namespace":"n"},"spec":` + vmSpec + `,"status":` + status + `}`
	s := &snapshot.Snapshot{Objects: map[string][]snapshot.Object{
		snapshot.ResVMs:                  objs(t, vm),
		snapshot.ResClusterInstancetypes: objs(t, liveCluster),
		snapshot.ResInstancetypes:        objs(t, liveNS),
		"controllerrevisions.apps":       objs(t, revisions...),
	}}
	tbl, _ := tables.Get("vms")
	return tbl.Rows(s)[0].Cells
}

func TestTheInstanceTypeKindIsMatchedLikeKubeVirtDoes(t *testing.T) {
	for kind, want := range map[string]int64{
		`"VirtualMachineInstancetype"`:         3,
		`"virtualmachineinstancetype"`:         3,
		`"VirtualMachineInstancetypes"`:        3,
		`"virtualmachineinstancetypes"`:        3,
		`"VirtualMachineClusterInstancetype"`:  2,
		`"virtualmachineclusterinstancetype"`:  2,
		`"virtualmachineclusterinstancetypes"`: 2,
		`""`:                                   2,
	} {
		c := itCells(t, `{"instancetype":{"name":"u1.small","kind":`+kind+`}}`, `{}`)
		if c["vcpus"] != want || c["vcpusConfigured"] != want {
			t.Errorf("kind %s: vcpus %v, want %d", kind, c["vcpus"], want)
		}
	}
	absent := itCells(t, `{"instancetype":{"name":"u1.small"}}`, `{}`)
	if absent["vcpus"] != int64(2) {
		t.Errorf("no kind means a cluster-wide type: %v", absent["vcpus"])
	}
	unknown := itCells(t, `{"instancetype":{"name":"u1.small","kind":"Surprise"}}`, `{}`)
	if unknown["vcpus"] != nil || unknown["memory"] != nil {
		t.Errorf("a kind KubeVirt does not know finds nothing, got %v and %v", unknown["vcpus"], unknown["memory"])
	}
}

func TestTheRevisionTheVMNamesWinsOverTheLiveInstanceType(t *testing.T) {
	c := itCells(t, `{"instancetype":{"name":"u1.small","revisionName":"rev1"}}`, `{}`, revision)
	if c["vcpus"] != int64(8) || c["memory"] != 8*GiB {
		t.Errorf("revision named in the spec: vcpus %v memory %v, want 8 and 8 GiB", c["vcpus"], c["memory"])
	}
	// Named in the spec, the revision is used whatever its labels say (KubeVirt does).
	c = itCells(t, `{"instancetype":{"name":"other","revisionName":"rev1"}}`, `{}`, revision)
	if c["vcpus"] != int64(8) {
		t.Errorf("revisionName is used without a label check: %v", c["vcpus"])
	}
}

func TestTheRevisionInTheStatusIsUsedOnlyWhenItIsForThisInstanceType(t *testing.T) {
	status := `{"instancetypeRef":{"name":"u1.small","controllerRevisionRef":{"name":"rev1"}}}`
	c := itCells(t, `{"instancetype":{"name":"u1.small"}}`, status, revision)
	if c["vcpus"] != int64(8) {
		t.Errorf("status revision for this type: %v, want 8", c["vcpus"])
	}
	c = itCells(t, `{"instancetype":{"name":"u1.large"}}`, status, revision)
	if c["vcpus"] != nil {
		t.Errorf("a revision labelled for another type must not be used and u1.large does not exist: %v", c["vcpus"])
	}
}

func TestAnUnreadableRevisionFallsBackToTheLiveInstanceType(t *testing.T) {
	c := itCells(t, `{"instancetype":{"name":"u1.small","revisionName":"rev1"}}`, `{}`) // no revisions in the snapshot
	if c["vcpus"] != int64(2) || c["memory"] != 2*GiB {
		t.Errorf("fallback to the live object: vcpus %v memory %v, want 2 and 2 GiB", c["vcpus"], c["memory"])
	}
	tbl, _ := tables.Get("vms")
	col, _ := tbl.Column("vcpusConfigured")
	for _, want := range []string{"revision", "live"} {
		if !strings.Contains(col.Help, want) {
			t.Errorf("the column's help must say the fallback exists (%q): %s", want, col.Help)
		}
	}
}

func TestOnlyAPreferenceCanLeaveFirmwareAndVTPMNotKnown(t *testing.T) {
	c := itCells(t, `{"instancetype":{"name":"u1.small"}}`, `{}`)
	if c["firmware"] != "bios" || c["tpm"] != "No" {
		t.Errorf("an instance type sets neither, so a stopped VM with one is BIOS without a vTPM, got %v and %v", c["firmware"], c["tpm"])
	}
	c = itCells(t, `{"instancetype":{"name":"u1.small"},"preference":{"name":"fedora"}}`, `{}`)
	if c["firmware"] != nil || c["tpm"] != nil {
		t.Errorf("a preference may set both, got %v and %v", c["firmware"], c["tpm"])
	}
}

func TestTheConsoleLinkEscapesOddNamesAndKeepsOneSlash(t *testing.T) {
	vm := `{"metadata":{"name":"a b?c#d%e/f","namespace":"n s/x"}}`
	s := &snapshot.Snapshot{Objects: map[string][]snapshot.Object{
		snapshot.ResVMs:      objs(t, vm),
		snapshot.ResConsoles: objs(t, `{"metadata":{"name":"cluster"},"status":{"consoleURL":"https://console.example.test//"}}`),
	}}
	tbl, _ := tables.Get("vms")
	want := "https://console.example.test/k8s/ns/n%20s%2Fx/kubevirt.io~v1~VirtualMachine/a%20b%3Fc%23d%25e%2Ff"
	if got := tbl.Rows(s)[0].Cells["console"]; got != want {
		t.Errorf("console = %v\nwant      %s", got, want)
	}
}
