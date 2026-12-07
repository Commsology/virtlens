package drcover_test

import (
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/drcover"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func TestRegionalDRIsNotInstalledWhenTheClusterDoesNotServeTheGroupKind(t *testing.T) {
	w := newWorld(vm("prod", "web", "", "web-disk"))
	w.missing = []string{idVRG}
	a := w.assess(t)
	if a.Regional.State != drcover.ProdNotInstalled {
		t.Errorf("product state %q", a.Regional.State)
	}
	has(t, "why", a.Regional.Why, "volumereplicationgroups.ramendr.openshift.io", "does not serve")
	r := w.of(t, "prod", "web")
	if r.Regional.State != drcover.RDNotInstalled {
		t.Errorf("VM state %q", r.Regional.State)
	}
}

func TestRegionalDRIsNotKnownWhenTheKindWasNeverCapturedOrRefused(t *testing.T) {
	for name, edit := range map[string]func(*world){
		"never captured": func(w *world) { w.unread = []string{idVRG} },
		"refused":        func(w *world) { refuse(w, idVRG) },
	} {
		w := newWorld(vm("prod", "web", "", "web-disk"))
		edit(w)
		r := w.of(t, "prod", "web")
		if r.Regional.State != drcover.RDUnknown || r.Regional.Why == "" {
			t.Errorf("%s: %q, %q", name, r.Regional.State, r.Regional.Why)
		}
		if strings.Contains(strings.ToLower(r.Regional.State+r.Regional.Why), "not protected") {
			t.Errorf("%s: said not protected: %q", name, r.Regional.Why)
		}
	}
}

func TestALimitedUserWhoSeesNoGroupDoesNotKnowThereIsNone(t *testing.T) {
	w := newWorld(vm("prod", "web", "", "web-disk"))
	w.scope.FullRead = false
	w.scope.Namespaces = []string{"prod"}
	r := w.of(t, "prod", "web")
	if r.Regional.State != drcover.RDUnknown {
		t.Fatalf("state %q", r.Regional.State)
	}
	has(t, "why", r.Regional.Why, "outside your namespaces")
}

func TestALimitedUserWhoSeesAGroupListingTheDiskKnowsIt(t *testing.T) {
	w := newWorld(vm("prod", "web", "", "web-disk")).add(idVRG, vrg("prod", "g", "Primary", "5m", protectedPVC("prod", "web-disk", "True", time.Minute)))
	w.scope.FullRead = false
	w.scope.Namespaces = []string{"prod"}
	if r := w.of(t, "prod", "web"); r.Regional.State != drcover.RDInGroup {
		t.Errorf("state %q", r.Regional.State)
	}
}

func TestAFullReadUserWithNoGroupForTheVMSeesNoGroupListsItsDisks(t *testing.T) {
	w := newWorld(vm("prod", "web", "", "web-disk"), vm("prod", "cd", "", "containerdisk")).
		add(idVRG, vrg("other", "g", "Primary", "5m", protectedPVC("other", "x", "True", time.Minute)))
	r := w.of(t, "prod", "web")
	if r.Regional.State != drcover.RDNone {
		t.Errorf("state %q", r.Regional.State)
	}
	if got := w.of(t, "prod", "cd").Regional.State; got != drcover.RDNoDisks {
		t.Errorf("a VM with no persistent disk is %q", got)
	}
}

func TestADiskTheGroupListsIsInTheGroupWithItsRoleIntervalLastSyncAndHealth(t *testing.T) {
	w := newWorld(vm("prod", "web", "", "web-disk")).
		add(idVRG, vrg("prod", "acme-app", "Primary", "5m", protectedPVC("prod", "web-disk", "True", 3*time.Minute)))
	r := w.of(t, "prod", "web").Regional
	if r.State != drcover.RDInGroup || r.Role != "Primary" || r.Group != "acme-app" || r.Interval != "5m" || r.Protected != "True" {
		t.Fatalf("%+v", r)
	}
	if !r.HasSync || !r.LastSync.Equal(now.Add(-3*time.Minute)) {
		t.Errorf("last sync %v %v", r.LastSync, r.HasSync)
	}
	if len(r.Issues) != 0 {
		t.Errorf("issues %v", r.Issues)
	}
}

func TestADataVolumeVolumeNamesItsClaimByTheDataVolumesName(t *testing.T) {
	w := newWorld(vm("prod", "web", "", "dv:web-root")).
		add(idVRG, vrg("prod", "g", "Primary", "5m", protectedPVC("prod", "web-root", "True", time.Minute)))
	if got := w.of(t, "prod", "web").Regional.State; got != drcover.RDInGroup {
		t.Errorf("state %q", got)
	}
}

func TestADataVolumeTemplateNamesItsClaimToo(t *testing.T) {
	v := `{"metadata":{"name":"web","namespace":"prod"},"spec":{"runStrategy":"Always","dataVolumeTemplates":[{"metadata":{"name":"web-data"}}],"template":{"spec":{"volumes":[]}}},"status":{"printableStatus":"Running"}}`
	w := newWorld(v).add(idVRG, vrg("prod", "g", "Primary", "5m", protectedPVC("prod", "web-data", "True", time.Minute)))
	if got := w.of(t, "prod", "web").Regional.State; got != drcover.RDInGroup {
		t.Errorf("state %q", got)
	}
}

func TestAVMWithADiskTheGroupDoesNotListIsPartlyInTheGroupAndTheDiskIsNamed(t *testing.T) {
	w := newWorld(vm("prod", "web", "", "web-disk", "web-data")).
		add(idVRG, vrg("prod", "g", "Primary", "5m", protectedPVC("prod", "web-disk", "True", time.Minute)))
	r := w.of(t, "prod", "web").Regional
	if r.State != drcover.RDPartly || len(r.Unlisted) != 1 || r.Unlisted[0] != "web-data" {
		t.Fatalf("%+v", r)
	}
	if len(r.Issues) != 1 || r.Issues[0].Kind != drcover.IssuePartly || !strings.Contains(r.Issues[0].Detail, "web-data") {
		t.Errorf("issues %v", r.Issues)
	}
}

func TestAGroupInTheNamespaceThatListsNoDiskOfTheVMIsNotAFindingAboutTheVM(t *testing.T) {
	w := newWorld(vm("prod", "web", "", "web-disk")).add(idVRG, vrg("prod", "g", "Primary", "5m", protectedPVC("prod", "db-disk", "True", time.Minute)))
	r := w.of(t, "prod", "web").Regional
	if r.State != drcover.RDNotListed || len(r.Issues) != 0 {
		t.Errorf("%+v", r)
	}
}

func TestAGroupInAnotherNamespaceThatProtectsTheVMsNamespaceCoversItButListsNoDisk(t *testing.T) {
	w := newWorld(vm("prod", "web", "", "web-disk")).add(idVRG, vrgProtecting("openshift-dr-ops", "g", "prod"))
	if got := w.of(t, "prod", "web").Regional; got.State != drcover.RDNotListed || got.Group != "g" {
		t.Errorf("%+v", got)
	}
}

func TestAClaimThatIsNotProtectedIsReportedWithTheReasonTheGroupGives(t *testing.T) {
	w := newWorld(vm("prod", "web", "", "web-disk")).
		add(idVRG, vrg("prod", "g", "Primary", "5m", protectedPVC("prod", "web-disk", "False", time.Minute)))
	r := w.of(t, "prod", "web").Regional
	if r.Protected != "False" || r.ProtectedWhy != "Progressing" {
		t.Errorf("%+v", r)
	}
	if len(r.Issues) != 1 || r.Issues[0].Kind != drcover.IssueNotProtected || !strings.Contains(r.Issues[0].Detail, "web-disk") || !strings.Contains(r.Issues[0].Detail, "Progressing") {
		t.Errorf("issues %v", r.Issues)
	}
}

func TestALastSyncOlderThanTwiceTheIntervalIsStaleAndTwiceTheIntervalIsNot(t *testing.T) {
	for _, c := range []struct {
		interval string
		ago      time.Duration
		stale    bool
	}{
		{"5m", 10 * time.Minute, false}, {"5m", 10*time.Minute + time.Second, true}, {"5m", 3 * time.Minute, false},
		{"1h", 2*time.Hour + time.Minute, true}, {"1h", 119 * time.Minute, false},
		{"1d", 49 * time.Hour, true}, {"1d", 47 * time.Hour, false},
	} {
		w := newWorld(vm("prod", "web", "", "web-disk")).
			add(idVRG, vrg("prod", "g", "Primary", c.interval, protectedPVC("prod", "web-disk", "True", c.ago)))
		r := w.of(t, "prod", "web").Regional
		stale := len(r.Issues) == 1 && r.Issues[0].Kind == drcover.IssueStale
		if stale != c.stale {
			t.Errorf("interval %s, last sync %v ago: stale=%v, issues %v", c.interval, c.ago, stale, r.Issues)
		}
		if stale {
			has(t, "detail", r.Issues[0].Detail, "web-disk", c.interval)
		}
	}
}

func TestTheOldestDisksSyncDecidesWhetherTheVMIsStale(t *testing.T) {
	w := newWorld(vm("prod", "web", "", "a", "b")).add(idVRG, vrg("prod", "g", "Primary", "5m",
		protectedPVC("prod", "a", "True", time.Minute), protectedPVC("prod", "b", "True", 20*time.Minute)))
	r := w.of(t, "prod", "web").Regional
	if !r.HasSync || !r.LastSync.Equal(now.Add(-20*time.Minute)) {
		t.Errorf("last sync %v", r.LastSync)
	}
	if len(r.Issues) != 1 || r.Issues[0].Kind != drcover.IssueStale || !strings.Contains(r.Issues[0].Detail, "b") {
		t.Errorf("issues %v", r.Issues)
	}
}

func TestTheGroupsSyncTimeStandsInWhenTheClaimHasNone(t *testing.T) {
	g := `{"metadata":{"name":"g","namespace":"prod"},"spec":{"replicationState":"primary","async":{"schedulingInterval":"5m"}},"status":{"state":"Primary","lastGroupSyncTime":"` + ago(30*time.Minute) + `","protectedPVCs":[{"namespace":"prod","name":"web-disk"}]}}`
	r := newWorld(vm("prod", "web", "", "web-disk")).add(idVRG, g).of(t, "prod", "web").Regional
	if !r.HasSync || !r.LastSync.Equal(now.Add(-30*time.Minute)) || len(r.Issues) != 1 || r.Issues[0].Kind != drcover.IssueStale {
		t.Errorf("%+v", r)
	}
}

func TestNoSyncTimeNoIntervalOrASecondaryRoleIsNeverStale(t *testing.T) {
	for name, g := range map[string]string{
		"no sync time":   vrg("prod", "g", "Primary", "5m", protectedPVC("prod", "web-disk", "True", 0)),
		"no interval":    vrg("prod", "g", "Primary", "", protectedPVC("prod", "web-disk", "True", 5*time.Hour)),
		"a bad interval": vrg("prod", "g", "Primary", "soon", protectedPVC("prod", "web-disk", "True", 5*time.Hour)),
		"secondary":      vrg("prod", "g", "Secondary", "5m", protectedPVC("prod", "web-disk", "False", 5*time.Hour)),
	} {
		r := newWorld(vm("prod", "web", "", "web-disk")).add(idVRG, g).of(t, "prod", "web").Regional
		if len(r.Issues) != 0 {
			t.Errorf("%s: issues %v", name, r.Issues)
		}
	}
	r := newWorld(vm("prod", "web", "", "web-disk")).add(idVRG, vrg("prod", "g", "Primary", "5m", protectedPVC("prod", "web-disk", "True", 0))).of(t, "prod", "web").Regional
	if r.HasSync {
		t.Errorf("a sync time was made up: %v", r.LastSync)
	}
}

func TestAnInventoryWithNoTimeCannotSayStale(t *testing.T) {
	w := newWorld(vm("prod", "web", "", "web-disk")).add(idVRG, vrg("prod", "g", "Primary", "5m", protectedPVC("prod", "web-disk", "True", 5*time.Hour)))
	w.noTime = true
	if r := w.of(t, "prod", "web").Regional; len(r.Issues) != 0 {
		t.Errorf("issues %v", r.Issues)
	}
}

func TestARoleThatIsAbsentIsLeftEmptyNotGuessed(t *testing.T) {
	w := newWorld(vm("prod", "web", "", "web-disk")).add(idVRG, vrg("prod", "g", "", "5m", protectedPVC("prod", "web-disk", "True", time.Minute)))
	if r := w.of(t, "prod", "web").Regional; r.Role != "" || r.State != drcover.RDInGroup {
		t.Errorf("%+v", r)
	}
}

func TestAGroupThatGivesNoRoleIsNeverCalledStaleHoweverOldItsSync(t *testing.T) {
	w := newWorld(vm("prod", "web", "", "web-disk")).add(idVRG, vrg("prod", "g", "", "5m", protectedPVC("prod", "web-disk", "True", 5*time.Hour)))
	r := w.of(t, "prod", "web").Regional
	if len(r.Issues) != 0 || !r.HasSync {
		t.Errorf("%+v", r)
	}
}

func TestProtectedIsTrueOnlyWhenEveryListedDiskSaysSo(t *testing.T) {
	// One disk says True and the other says nothing: the group has not said the VM's data is in sync.
	w := newWorld(vm("prod", "web", "", "a", "b")).add(idVRG, vrg("prod", "g", "Primary", "5m", protectedPVC("prod", "a", "True", time.Minute), protectedPVC("prod", "b", "", time.Minute)))
	if got := w.of(t, "prod", "web").Regional.Protected; got != "" {
		t.Errorf("protected %q, want nothing", got)
	}
	w2 := newWorld(vm("prod", "web", "", "a", "b")).add(idVRG, vrg("prod", "g", "Primary", "5m", protectedPVC("prod", "a", "True", time.Minute), protectedPVC("prod", "b", "True", time.Minute)))
	if got := w2.of(t, "prod", "web").Regional.Protected; got != "True" {
		t.Errorf("protected %q, want True", got)
	}
}

func TestTheGroupsOwnConditionAnswersOnlyWhenNoListedDiskSaysAnything(t *testing.T) {
	g := `{"metadata":{"name":"g","namespace":"prod"},"spec":{"replicationState":"primary"},"status":{"state":"Primary","conditions":[{"type":"DataProtected","status":"True","reason":"Replicated"}],"protectedPVCs":[{"namespace":"prod","name":"web-disk"}]}}`
	if got := newWorld(vm("prod", "web", "", "web-disk")).add(idVRG, g).of(t, "prod", "web").Regional.Protected; got != "True" {
		t.Errorf("protected %q, want the group's True", got)
	}
}

func TestADiskInEachOfTwoGroupsShowsBothAndEachIsJudgedByItsOwnGroup(t *testing.T) {
	w := newWorld(vm("prod", "web", "", "a", "b")).
		add(idVRG, vrg("prod", "g1", "Primary", "5m", protectedPVC("prod", "a", "True", time.Minute)),
			vrg("prod", "g2", "Primary", "1h", protectedPVC("prod", "b", "True", 90*time.Minute)),
			vrg("prod", "g3", "Primary", "5m", protectedPVC("prod", "zzz", "True", time.Minute)))
	r := w.of(t, "prod", "web").Regional
	if r.Group != "g1, g2" || r.State != drcover.RDInGroup {
		t.Fatalf("%+v", r)
	}
	if len(r.Issues) != 0 {
		t.Errorf("b synced 90 minutes ago in an hourly group, which is inside twice the schedule: %v", r.Issues)
	}
	// The same disk in the five minute group would be stale; in its own group it is judged by its own schedule.
	w2 := newWorld(vm("prod", "web", "", "a", "b")).add(idVRG, vrg("prod", "g1", "Primary", "5m", protectedPVC("prod", "a", "True", time.Minute)),
		vrg("prod", "g2", "Primary", "1h", protectedPVC("prod", "b", "False", 3*time.Hour)))
	r2 := w2.of(t, "prod", "web").Regional
	if len(r2.Issues) != 2 || r2.Role != "Primary" || r2.Interval != "" {
		t.Errorf("%+v", r2)
	}
}

func TestGroupsThatDisagreeOnRoleLeaveTheRoleEmpty(t *testing.T) {
	w := newWorld(vm("prod", "web", "", "a", "b")).add(idVRG, vrg("prod", "g1", "Primary", "5m", protectedPVC("prod", "a", "True", time.Minute)),
		vrg("prod", "g2", "Secondary", "5m", protectedPVC("prod", "b", "False", time.Minute)))
	r := w.of(t, "prod", "web").Regional
	if r.Role != "" || len(r.Issues) != 0 {
		t.Errorf("a secondary group's disk was judged, or a role was made up: %+v", r)
	}
}

func TestRegionalDRSaysTheGroupsWereCappedNotThatRightsAreMissing(t *testing.T) {
	w := newWorld(vm("prod", "web", "", "web-disk"))
	w.scope.Refusals = append(w.scope.Refusals, snapshot.Refusal{Resource: idVRG, Verb: "list", Capped: 50000})
	why := w.assess(t).Regional.Why
	has(t, "why", why, "more than 50000 objects, so VirtLens stopped reading it")
	if strings.Contains(why, "rights") {
		t.Errorf("a cap blamed on rights: %q", why)
	}
}
