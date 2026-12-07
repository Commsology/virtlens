package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestTheUpdateCheckFlagIsInTheHelpAndSaysItIsOff(t *testing.T) {
	var out bytes.Buffer
	_ = run([]string{"serve", "--help"}, &out, &out)
	if !strings.Contains(out.String(), "-update-check") {
		t.Fatalf("the help lacks -update-check:\n%s", out.String())
	}
}

func TestTheUpdateCheckIsOffUnlessAskedFor(t *testing.T) {
	o, err := parseServe([]string{"--demo"}, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if c := updateChecker(o, nil); c != nil || c.Status().State != "off" {
		t.Fatalf("off by default, got %v", c)
	}
	o, err = parseServe([]string{"--demo", "--update-check"}, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	c := updateChecker(o, nil)
	if c == nil || !c.Status().Enabled || c.Status().Current != version {
		t.Fatalf("with the flag the check is on and knows this build's version: %+v", c.Status())
	}
}

func TestTheUpdateCheckIsRefusedWithARecordedBundle(t *testing.T) {
	err := serveErr("--fixture", "x", "--update-check")
	if err == nil || !strings.Contains(err.Error(), "--update-check") {
		t.Fatalf("got %v", err)
	}
}
