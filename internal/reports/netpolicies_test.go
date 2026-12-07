package reports_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func netEdgeSnapshot(t *testing.T, name string) *snapshot.Snapshot {
	t.Helper()
	b, ok := demo.EdgeBundles()[name]
	if !ok {
		t.Fatalf("no edge bundle %q", name)
	}
	return b.Snapshot()
}

func cardValues(r reports.Report) map[string]int64 {
	out := map[string]int64{}
	for _, c := range r.Summary.Cards {
		if c.Value != nil {
			out[c.ID] = *c.Value
		}
	}
	return out
}

// The secondary-on edge case: s1/default is selected, s1/vlan is selected by a MultiNetworkPolicy, s2/vlan has no policy
// VirtLens can see, and s3/legacy is a bridge network, which is not known. Four interfaces of three VMs.
func TestTheNetworkPolicyReportCountsInterfacesByWhatVirtLensCanSee(t *testing.T) {
	r, ok := reports.Build(netEdgeSnapshot(t, "netpolicy-secondary-on"), "netPolicies", reports.Rates{})
	if !ok || r.ID != "netPolicies" || r.Title != "Network policy coverage" {
		t.Fatalf("%v %+v", ok, r)
	}
	want := map[string]int64{"vms": 3, "interfaces": 4, "selected": 2, "none": 1, "notenforceable": 0, "notknown": 1}
	got := cardValues(r)
	for k, v := range want {
		if got[k] != v {
			t.Errorf("card %s: %d, want %d (%v)", k, got[k], v, got)
		}
	}
}

func TestTheNetworkPolicyReportCountsSecondaryInterfacesThatCannotBeEnforced(t *testing.T) {
	r, _ := reports.Build(netEdgeSnapshot(t, "netpolicy-secondary-off"), "netPolicies", reports.Rates{})
	got := cardValues(r)
	if got["interfaces"] != 4 || got["selected"] != 1 || got["notenforceable"] != 3 || got["none"] != 0 {
		t.Errorf("%v", got)
	}
	text := strings.Join(r.Sentences, " ")
	if !strings.Contains(text, "3 interfaces on a secondary network") || !strings.Contains(text, "NetworkPolicy does not") {
		t.Errorf("the summary does not say what a secondary interface is: %q", text)
	}
}

func TestTheNetworkPolicyReportNeverSaysAVMIsUnprotectedOrOpenAndSaysWhatItDoesNotRead(t *testing.T) {
	for _, name := range []string{"netpolicy-pod-network", "netpolicy-secondary-on", "netpolicy-secondary-off", "netpolicy-primary-udn"} {
		r, _ := reports.Build(netEdgeSnapshot(t, name), "netPolicies", reports.Rates{})
		b, _ := json.Marshal(r)
		text := strings.ToLower(string(b))
		for _, bad := range []string{"unprotected", "not protected", "is open", "are open", "open to everything", "no firewall", "insecure"} {
			if strings.Contains(text, bad) {
				t.Errorf("%s: the report says %q", name, bad)
			}
		}
		all := strings.Join(append(r.Sentences, r.Notes...), " ")
		for _, w := range []string{"AdminNetworkPolicy", "BaselineAdminNetworkPolicy", "EgressFirewall", "security groups"} {
			if !strings.Contains(all, w) {
				t.Errorf("%s: the report does not name %s", name, w)
			}
		}
	}
	r, _ := reports.Build(netEdgeSnapshot(t, "netpolicy-pod-network"), "netPolicies", reports.Rates{})
	if len(r.Sentences) == 0 {
		t.Fatal("no summary")
	}
	// batch-1 and cache-1 have none; web-1, legacy-1 and db-1 are selected; look-1 is not known: 2 of the 5 that could be checked.
	for _, w := range []string{"no policy VirtLens can see", "does not mean", "Of the 5 VM interfaces that could be checked, 2 have no policy", "1 more VM interface is not known"} {
		if !strings.Contains(r.Sentences[0], w) {
			t.Errorf("the first sentence %q does not say %q", r.Sentences[0], w)
		}
	}
}

func TestACardWhoseAnswerRestsOnAKindThatCouldNotBeReadIsNotKnownNotZero(t *testing.T) {
	s := netEdgeSnapshot(t, "netpolicy-pod-network")
	s.Unread = []string{"networkpolicies.networking.k8s.io"}
	r, _ := reports.Build(s, "netPolicies", reports.Rates{})
	for _, c := range r.Summary.Cards {
		switch c.ID {
		case "selected", "none":
			if c.Value != nil || !strings.Contains(c.Reason, "not captured") {
				t.Errorf("card %s: %+v", c.ID, c)
			}
		case "notknown":
			if c.Value == nil || *c.Value != 6 {
				t.Errorf("card %s: %+v", c.ID, c)
			}
		}
	}
	if !strings.Contains(strings.Join(r.Notes, " "), "NetworkPolicy objects were not captured") {
		t.Errorf("%v", r.Notes)
	}
	// "0 of 6 have no policy" would read as a clean answer when nothing could be judged.
	if len(r.Sentences) == 0 || strings.Contains(r.Sentences[0], "0 of") || !strings.Contains(r.Sentences[0], "No VM interface could be checked") || !strings.Contains(r.Sentences[0], "not captured") {
		t.Errorf("%v", r.Sentences)
	}
}

func TestTheNetworkPolicyReportOfAnEstateWithNoInterfacesSaysSo(t *testing.T) {
	r, ok := reports.Build(&snapshot.Snapshot{}, "netPolicies", reports.Rates{})
	if !ok || len(r.Sentences) != 1 || !strings.Contains(r.Sentences[0], "no VM interfaces") {
		t.Errorf("%v %+v", ok, r)
	}
	// With nothing to judge a count is a known zero, not a count that is not known.
	if got := cardValues(r); got["selected"] != 0 || got["none"] != 0 || len(got) != 6 {
		t.Errorf("%v", got)
	}
}

func TestTheNetworkPolicyTableIsRegisteredWithTheReportsAndTheIdIsExact(t *testing.T) {
	if _, ok := tables.Get("netPolicies"); !ok {
		t.Fatal("no netPolicies table is registered")
	}
	if _, ok := reports.Build(&snapshot.Snapshot{}, "netpolicies", reports.Rates{}); ok {
		t.Error("the id is netPolicies, with a capital P")
	}
}

func TestGoldenNetworkPolicyReportOfTheDemoAndLabBundles(t *testing.T) {
	out := func(name string, s *snapshot.Snapshot) {
		tbl, ok := tables.Get("netPolicies")
		if !ok {
			t.Fatal("no netPolicies table is registered")
		}
		rep, _ := reports.Build(s, "netPolicies", reports.Rates{})
		got, err := json.MarshalIndent(map[string]any{"report": rep, "state": tbl.State(s)}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, '\n')
		path := filepath.Join("testdata", "golden", name+".json")
		if os.Getenv("UPDATE_GOLDEN") != "" {
			if err := os.WriteFile(path, got, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%v (run UPDATE_GOLDEN=1 go test ./internal/reports to create it)", err)
		}
		if string(want) != string(got) {
			t.Errorf("%s differs; if the change is intended run UPDATE_GOLDEN=1 go test ./internal/reports and review the diff", path)
		}
	}
	out("netPolicies-demo", demo.Snapshot())
	lab, err := fixtures.ReadFile(filepath.Join("..", "..", "fixtures", "lab-2026-11-21.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	out("netPolicies-lab", lab.Snapshot())
}
