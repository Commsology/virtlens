package reports_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func labSnapshot(t *testing.T) *snapshot.Snapshot {
	t.Helper()
	b, err := fixtures.ReadFile(filepath.Join("..", "..", "fixtures", "lab-2026-11-21.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	return b.Snapshot()
}

func first(t *testing.T, r reports.Report) string {
	t.Helper()
	if len(r.Sentences) == 0 {
		t.Fatal("the report has no sentences")
	}
	return r.Sentences[0]
}

// wantNoZeroLead fails when a headline opens with a count that reads as good news while the answer is not known.
func wantNoZeroLead(t *testing.T, s string) {
	t.Helper()
	if strings.HasPrefix(s, "0 of") {
		t.Errorf("the headline leads with a zero: %q", s)
	}
}

func TestTheLabBackupsHeadlineSaysNoVMCouldBeCheckedAndWhyNotZeroOf44(t *testing.T) {
	r, _ := reports.Build(labSnapshot(t), "backups", reports.Rates{})
	h := first(t, r)
	wantNoZeroLead(t, h)
	if !strings.HasPrefix(h, "No VM could be checked for a recent backup: ") || !strings.Contains(h, "does not serve backups.velero.io") {
		t.Errorf("headline %q", h)
	}
	if card := cardOf(t, r, "none"); card.Value != nil || card.Reason == "" {
		t.Errorf("the none card is %v (%q), want not known with a reason", card.Value, card.Reason)
	}
}

func TestTheLabDRHeadlineSaysNoVMCouldBeCheckedAndWhyNotZeroOf44(t *testing.T) {
	r, _ := reports.Build(labSnapshot(t), "drStatus", reports.Rates{})
	var line string
	for _, s := range r.Sentences {
		if strings.Contains(s, "no DR or backup") || strings.Contains(s, "could be checked") {
			line = s
		}
	}
	wantNoZeroLead(t, line)
	if !strings.HasPrefix(line, "No VM could be checked for DR or a backup: ") || !strings.Contains(line, "does not serve backups.velero.io") {
		t.Errorf("headline %q in %q", line, r.Sentences)
	}
	if card := cardOf(t, r, "none"); card.Value != nil || card.Reason == "" {
		t.Errorf("the none card is %v (%q), want not known with a reason", card.Value, card.Reason)
	}
}

const timelessProdBackup = `{"metadata":{"name":"b","namespace":"openshift-adp"},"spec":{"includedNamespaces":["prod"]},"status":{"phase":"Completed"}}`

func mixedBackups() bkWorld {
	return bkWorld{
		vms:     []string{vmObj("prod", "web", ``, "Running"), vmObj("prod", "db", ``, "Running"), vmObj("dev", "x", ``, "Running")},
		backups: []string{timelessProdBackup},
	}
}

func TestAMixedBackupsHeadlineGivesTheKnownCountAndTheUnknownCountInOneSentence(t *testing.T) {
	r := reportOf(t, mixedBackups().snap(t))
	want := "Of the 1 VM that could be checked, 1 has no recent backup VirtLens can see (none in the last 48 hours), and 2 more VMs are not known."
	if h := first(t, r); !strings.HasPrefix(h, want+" That does not mean no tool protects them.") {
		t.Errorf("headline %q, want %q", h, want)
	}
	c := cardOf(t, r, "none")
	if c.Value == nil || *c.Value != 1 || !strings.Contains(c.Note, "2 VMs could not be checked") {
		t.Errorf("none card %v note %q", c.Value, c.Note)
	}
}

func TestABackupsHeadlineWithEveryVMKnownIsUnchanged(t *testing.T) {
	w := bkWorld{vms: []string{vmObj("dev", "x", ``, "Running")}, dpa: nil, missing: []string{idBackups, idSchedules}}
	r := reportOf(t, w.snap(t))
	if h := first(t, r); !strings.HasPrefix(h, "1 of 1 VM has no recent backup VirtLens can see (none in the last 48 hours). That does not mean no tool protects them.") {
		t.Errorf("headline %q", h)
	}
	if c := cardOf(t, r, "none"); c.Value == nil || c.Note != "" {
		t.Errorf("none card %v note %q", c.Value, c.Note)
	}
}

func TestAMixedDRHeadlineGivesTheKnownCountAndTheUnknownCountInOneSentence(t *testing.T) {
	w := newDR(drVM("prod", "web"), drVM("prod", "db"), drVM("dev", "x"))
	w.add(idBackups, timelessProdBackup)
	r := w.report(t)
	want := "Of the 1 VM that could be checked, 1 has no DR or backup VirtLens can see, and 2 more VMs are not known."
	var got string
	for _, s := range r.Sentences {
		if strings.Contains(s, "that could be checked") {
			got = s
		}
	}
	if !strings.HasPrefix(got, want) {
		t.Errorf("headline %q, want it to start %q (all: %q)", got, want, r.Sentences)
	}
}

func TestTheAccessHeadlineSaysInTheSameSentenceThatSomeBindingsCouldNotBeRead(t *testing.T) {
	s := accessSnap(t, snapshot.Scope{Namespaces: []string{"prod"}, Refusals: []snapshot.Refusal{{Resource: idCRoles, Verb: "list", Role: "r"}}},
		nil, []string{rb("prod", "ops", "edit", "User", "alice")}, nil, nil)
	s.Objects[idCRBs] = nil
	r, _ := reports.Build(s, "access", reports.Rates{})
	h := first(t, r)
	if strings.HasPrefix(h, "0 ") || !strings.Contains(h, "could not be fully read: 1 binding have roles that could not be read") {
		t.Errorf("headline %q", h)
	}
}

func TestTheAccessHeadlineIsUnchangedWhenEveryBindingWasRead(t *testing.T) {
	s := accessSnap(t, snapshot.Scope{}, nil, nil, []string{cr("viewer-role", viewerOnly)}, []string{crb("viewers", "viewer-role", "User", "alice")})
	r, _ := reports.Build(s, "access", reports.Rates{})
	if h, want := first(t, r), "1 subject hold rights over VMs through the 1 binding VirtLens could read."; h != want {
		t.Errorf("headline %q, want %q", h, want)
	}
}

func TestTheRightsizeCardOfVMsWithFewerVCPUsSaysHowManyRunningVMsHadNoCPUFigure(t *testing.T) {
	r := rightsizeWorld(t).report(t, "rightsize")
	c := cardOf(t, r, "fewer-vcpus")
	if c.Value == nil || *c.Value != 2 || !strings.HasPrefix(c.Note, "1 VM could not be checked and is not counted.") {
		t.Errorf("fewer-vcpus %v note %q", c.Value, c.Note)
	}
}

func TestTheDrainHeadlineSaysNoNodeCouldBeCheckedWhenInstancesCannotBeRead(t *testing.T) {
	limited := snapshot.Scope{Namespaces: []string{"team"}, Refusals: []snapshot.Refusal{{Resource: snapshot.ResVMIs, Verb: "list"}}}
	c := cluster{nodes: []string{node("n1", "8", "32Gi")}, scope: &limited}
	r := c.report(t, "drain")
	h := first(t, r)
	wantNoZeroLead(t, h)
	if !strings.HasPrefix(h, "No node could be checked for a drain: ") || !strings.Contains(h, "could not be read") {
		t.Errorf("headline %q", h)
	}
	if card := cardOf(t, r, "ready"); card.Value != nil || card.Reason == "" {
		t.Errorf("ready card %v (%q), want not known with a reason", card.Value, card.Reason)
	}
}

func TestTheDrainHeadlineGivesTheReadyCountAndTheNotKnownCountInOneSentence(t *testing.T) {
	c := cluster{nodes: []string{node("n1", "8", "32Gi"), node("n2", "8", "32Gi")}, vmis: []string{
		vmi("fine", "n1", 1, "1Gi", "LiveMigrate", "True"), vmi("odd", "n1", 1, "1Gi", "LiveMigrate", "")}}
	h := first(t, c.report(t, "drain"))
	if !strings.HasPrefix(h, "Of the 1 node that could be checked, 1 is ready to drain: ") || !strings.Contains(h, ", and 1 more node is not known.") {
		t.Errorf("headline %q", h)
	}
}

func TestTheDrainCardsOtherThanReadyAreNotKnownWhenEveryNodeIsNotKnown(t *testing.T) {
	limited := snapshot.Scope{Namespaces: []string{"team"}, Refusals: []snapshot.Refusal{{Resource: snapshot.ResVMIs, Verb: "list"}}}
	c := cluster{nodes: []string{node("n1", "8", "32Gi"), node("n2", "8", "32Gi")}, scope: &limited}
	r := c.report(t, "drain")
	for _, id := range []string{"shuts", "blocked", "noroom"} {
		wantUnknownCard(t, r, id, "could not be read")
	}
	wantCard(t, r, "notknown", 2)
}

func TestTheDrainCardsOtherThanReadyKeepTheirCountAndSayHowManyNodesAreLeftOutWhenSomeAreNotKnown(t *testing.T) {
	c := cluster{nodes: []string{node("n1", "8", "32Gi"), node("n2", "8", "32Gi")}, vmis: []string{
		vmi("fine", "n1", 1, "1Gi", "LiveMigrate", "True"), vmi("odd", "n1", 1, "1Gi", "LiveMigrate", "")}}
	r := c.report(t, "drain")
	for _, id := range []string{"shuts", "blocked", "noroom"} {
		if card := cardOf(t, r, id); card.Value == nil || *card.Value != 0 || !strings.HasPrefix(card.Note, "1 node could not be checked and is not counted.") {
			t.Errorf("card %s: %v note %q", id, card.Value, card.Note)
		}
	}
}

func TestTheAllUnknownNetworkPolicyReportDoesNotSayThatNoPolicyMeansUnrestricted(t *testing.T) {
	s := netEdgeSnapshot(t, "netpolicy-pod-network")
	s.Unread = []string{"networkpolicies.networking.k8s.io"}
	r, _ := reports.Build(s, "netPolicies", reports.Rates{})
	if h := first(t, r); strings.Contains(h, "does not mean they are unrestricted") || !strings.Contains(h, "AdminNetworkPolicy") {
		t.Errorf("headline %q", h)
	}
}

// A limited user reads two namespaces. A replication group and a Kasten policy are visible in prod: prod/web is listed by the
// group and selected by the policy; dev/db is neither, and as the user is limited, whether something outside lists it is not known.
func mixedLimitedDR() *drWorld {
	w := newDR(drVM("prod", "web", "web-disk"), drVM("dev", "db", "db-disk"))
	w.scope = snapshot.Scope{Namespaces: []string{"prod", "dev"}}
	return w.add(idVRG, drVRG("prod", 3*time.Minute, "True", "web-disk")).
		add(idPolicy, `{"metadata":{"name":"daily","namespace":"kasten-io"},"spec":{"selector":{"matchLabels":{"k10.kasten.io/appNamespace":"prod"}},"actions":[{"action":"backup"}]},"status":{"validation":"Success"}}`)
}

func TestTheRegionalDRAndKastenLinesAndCardsSayHowManyVMsCouldNotBeChecked(t *testing.T) {
	r := mixedLimitedDR().report(t)
	want := map[string]string{
		"Regional DR: ": "Of the 1 VM that could be checked, 1 has disks a replication group on this cluster lists, and 1 more VM is not known.",
		"Kasten: ":      "Of the 1 VM that could be checked, 1 is selected by a policy that Kasten uses, and 1 more VM is not known.",
	}
	for prefix, line := range want {
		found := false
		for _, s := range r.Sentences {
			if s == prefix+line {
				found = true
			}
		}
		if !found {
			t.Errorf("no line %q in %q", prefix+line, r.Sentences)
		}
	}
	for _, id := range []string{"regional", "kasten"} {
		if c := cardOf(t, r, id); c.Value == nil || *c.Value != 1 || !strings.HasPrefix(c.Note, "1 VM could not be checked and is not counted.") {
			t.Errorf("card %s: %v note %q", id, c.Value, c.Note)
		}
	}
}

func TestTheRightsizeCardOfVMsWithLessMemorySaysHowManyRunningVMsHadNoMemoryFigure(t *testing.T) {
	r := rightsizeWorld(t).report(t, "rightsize")
	c := cardOf(t, r, "less-memory")
	// young has no samples at all and nomem has no memory counters.
	if c.Value == nil || *c.Value != 1 || !strings.HasPrefix(c.Note, "2 VMs could not be checked and are not counted.") {
		t.Errorf("less-memory %v note %q", c.Value, c.Note)
	}
}

func TestTheStoppedPastTheThresholdCardSaysHowManyStoppedVMsHadNoTimeForWhenTheyStopped(t *testing.T) {
	w := world{vms: []string{
		stoppedVM("a", "old", "2026-01-01T00:00:00Z", "2026-10-20T12:00:00Z"),
		stoppedVM("a", "untimed", "2026-01-01T00:00:00Z", ""),
	}}
	c := cardOf(t, w.report(t, "rightsize"), "stopped-long")
	if c.Value == nil || *c.Value != 1 || !strings.HasPrefix(c.Note, "1 VM could not be checked and is not counted.") {
		t.Errorf("stopped-long %v note %q", c.Value, c.Note)
	}
}

func TestTheLicenceGuestCardsSayHowManyVMsHadNoKnownGuestOSInTheCountsOwnNote(t *testing.T) {
	r := unknownWorld(t).report(t, "licence")
	for _, id := range []string{"windows-vms", "rhel-vms"} {
		c := cardOf(t, r, id)
		if c.Value == nil || !strings.HasPrefix(c.Note, "1 VM could not be checked and is not counted. 1 VM has no known guest OS") {
			t.Errorf("card %s: %v note %q", id, c.Value, c.Note)
		}
	}
}
