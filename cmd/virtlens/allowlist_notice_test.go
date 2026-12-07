package main

import (
	"strings"
	"testing"
)

func TestStartUpNamesTheAPIHostsPeopleMaySignInTo(t *testing.T) {
	lines := apiHostNotices(serveOptions{login: true, bind: "0.0.0.0", allowedAPIHosts: "api.east.corp:6443, api.west.corp"})
	if len(lines) != 1 || !strings.Contains(lines[0], "api.east.corp:6443") || !strings.Contains(lines[0], "api.west.corp") {
		t.Fatalf("the start-up line must name each allowed host: %q", lines)
	}
	if strings.Contains(lines[0], "WARNING") {
		t.Errorf("a real host must not warn: %q", lines)
	}
}

func TestStartUpWarnsWhenTheAllowListStillHoldsThePlaceholderOfThePlainManifest(t *testing.T) {
	lines := apiHostNotices(serveOptions{login: true, bind: "0.0.0.0", allowedAPIHosts: "api.example.com:6443"})
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "WARNING") || !strings.Contains(joined, "api.example.com:6443") || !strings.Contains(joined, "no one can sign in") {
		t.Errorf("the placeholder must be named in a warning that says what follows from it: %q", lines)
	}
}

func TestStartUpSaysAnyAddressIsAllowedOnlyWhereThatIsSo(t *testing.T) {
	if got := apiHostNotices(serveOptions{login: true, bind: "127.0.0.1"}); len(got) != 1 || !strings.Contains(got[0], "any") {
		t.Errorf("plain --login on loopback allows any address and must say so: %q", got)
	}
	for name, o := range map[string]serveOptions{
		"clusters file": {login: true, bind: "0.0.0.0", clustersFile: "c.yaml"},
		"no sign-in":    {bind: "0.0.0.0"},
	} {
		if got := apiHostNotices(o); len(got) != 0 {
			t.Errorf("%s has no typed address, so no line: %q", name, got)
		}
	}
}

func TestListenPrintsTheAPIHostLinesBeforeItListens(t *testing.T) {
	var out strings.Builder
	printStartUp(&out, serveOptions{login: true, bind: "0.0.0.0", allowedAPIHosts: "api.example.com:6443"})
	if !strings.Contains(out.String(), "WARNING") {
		t.Errorf("start-up output lacks the warning: %q", out.String())
	}
}
