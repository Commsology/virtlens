package health

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func TestSiteChecksRunWithTheBuiltInOnes(t *testing.T) {
	SetSite(staticSite{{ID: "SITE-A", Kind: KindVM, Run: func(Input) Output {
		return Output{Findings: []Finding{{CheckID: "SITE-A", Severity: SevInfo, Kind: KindVM}}, Notices: []string{"site notice"}}
	}}})
	t.Cleanup(func() { SetSite(nil) })
	res := Run(&snapshot.Snapshot{})
	if len(res.Findings) == 0 || res.Findings[len(res.Findings)-1].CheckID != "SITE-A" {
		t.Errorf("findings = %+v", res.Findings)
	}
	if !strings.Contains(strings.Join(res.Notices, "|"), "site notice") {
		t.Errorf("notices = %v", res.Notices)
	}
	for _, c := range Checks() {
		if c.ID == "SITE-A" {
			t.Errorf("a site check is listed among the built-in checks")
		}
	}
}

func TestASiteCheckThatPanicsIsANoticeAndTheEngineGoesOn(t *testing.T) {
	SetSite(staticSite{
		{ID: "SITE-BAD", Kind: KindVM, Run: func(Input) Output { panic("boom") }},
		{ID: "SITE-OK", Kind: KindVM, Run: func(Input) Output {
			return Output{Findings: []Finding{{CheckID: "SITE-OK", Severity: SevInfo, Kind: KindVM}}}
		}},
	})
	t.Cleanup(func() { SetSite(nil) })
	res := Run(&snapshot.Snapshot{})
	ok := false
	for _, f := range res.Findings {
		ok = ok || f.CheckID == "SITE-OK"
	}
	if !ok {
		t.Errorf("the check after the one that panicked did not run")
	}
	if n := strings.Join(res.Notices, "|"); !strings.Contains(n, "SITE-BAD") || !strings.Contains(n, "not shown as healthy") {
		t.Errorf("notices = %v", res.Notices)
	}
}

func TestASiteCheckWhoseResourceIsNotServedIsSkippedAndSaid(t *testing.T) {
	SetSite(staticSite{{ID: "SITE-A", Kind: KindVM, Needs: []string{"things.example.com"}, Run: func(Input) Output {
		return Output{Findings: []Finding{{CheckID: "SITE-A"}}}
	}}})
	t.Cleanup(func() { SetSite(nil) })
	s := &snapshot.Snapshot{Missing: []string{"things.example.com"}}
	res := Run(s)
	for _, f := range res.Findings {
		if f.CheckID == "SITE-A" {
			t.Errorf("a check ran although its resource is not served")
		}
	}
	if !strings.Contains(strings.Join(res.Notices, "|"), "SITE-A") {
		t.Errorf("notices = %v", res.Notices)
	}
}

type fakeSite struct {
	begins int
	notice string
}

func (f *fakeSite) Begin() ([]Check, func() []string) {
	f.begins++
	return []Check{{ID: "SITE-A", Kind: KindVM, Run: func(Input) Output { return Output{} }}}, func() []string { return []string{f.notice} }
}

func TestASiteSetIsBegunOncePerRunAndItsEndNoticeIsAdded(t *testing.T) {
	f := &fakeSite{notice: "3 site rules were not evaluated"}
	SetSite(f)
	t.Cleanup(func() { SetSite(nil) })
	res := Run(&snapshot.Snapshot{})
	if f.begins != 1 {
		t.Errorf("Begin called %d times", f.begins)
	}
	if !strings.Contains(strings.Join(res.Notices, "|"), "3 site rules were not evaluated") {
		t.Errorf("notices = %v", res.Notices)
	}
}

type staticSite []Check

func (s staticSite) Begin() ([]Check, func() []string) { return s, func() []string { return nil } }
