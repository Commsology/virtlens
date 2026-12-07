package main

import (
	"bytes"
	"flag"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/checkups"
)

func serveErr(args ...string) error {
	return run(append([]string{"serve"}, args...), &bytes.Buffer{}, &bytes.Buffer{})
}

func TestTheCheckupFlagsAreInTheHelp(t *testing.T) {
	var out bytes.Buffer
	_ = run([]string{"serve", "--help"}, &out, &out)
	for _, want := range []string{"-enable-checkups", "-checkup-image-network-latency", "-checkup-image-storage", "-checkup-max-active", "-checkup-starts-per-minute"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the help lacks %s:\n%s", want, out.String())
		}
	}
}

func TestCheckupsAreOffUnlessAskedForAndWhenOffTheImageFlagsAreRefused(t *testing.T) {
	var o serveOptions
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	checkupFlags(fs, &o)
	if err := fs.Parse(nil); err != nil {
		t.Fatal(err)
	}
	if r, err := checkupRunner(o, nil); r != nil || err != nil {
		t.Errorf("off by default: %v %v", r, err)
	}
	for _, args := range [][]string{{"--checkup-image-storage", "registry.example/x:1"}, {"--checkup-image-network-latency", "registry.example/x:1"}, {"--checkup-max-active", "9"}, {"--checkup-starts-per-minute", "9"}} {
		var o serveOptions
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		checkupFlags(fs, &o)
		if err := fs.Parse(args); err != nil {
			t.Fatal(err)
		}
		if _, err := checkupRunner(o, nil); err == nil || !strings.Contains(err.Error(), "--enable-checkups") {
			t.Errorf("%v without the flag: %v", args, err)
		}
	}
}

func TestWithTheFlagTheRunnerHasTheDefaultImagesOrTheOnesGiven(t *testing.T) {
	var o serveOptions
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	checkupFlags(fs, &o)
	if err := fs.Parse([]string{"--enable-checkups", "--checkup-image-storage", "registry.example/storage:v9"}); err != nil {
		t.Fatal(err)
	}
	r, err := checkupRunner(o, nil)
	if err != nil || r == nil {
		t.Fatalf("%v %v", r, err)
	}
	if got := r.Images(); got[checkups.Storage] != "registry.example/storage:v9" || got[checkups.NetworkLatency] != checkups.DefaultImages()[checkups.NetworkLatency] {
		t.Errorf("images %v", got)
	}
}

func TestAnImageThatIsNotAReferenceACapOfZeroAndACheckupsModeWithoutAClusterAreRefused(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--login", "--enable-checkups", "--checkup-image-storage", "bad image"}, "--checkup-image-storage"},
		{[]string{"--login", "--enable-checkups", "--checkup-image-network-latency", "x:1\nimage: y"}, "--checkup-image-network-latency"},
		{[]string{"--login", "--enable-checkups", "--checkup-max-active", "0"}, "--checkup-max-active"},
		{[]string{"--login", "--enable-checkups", "--checkup-starts-per-minute", "0"}, "--checkup-starts-per-minute"},
		{[]string{"--demo", "--enable-checkups"}, "--enable-checkups"},
		{[]string{"--fixture", "x.tar.gz", "--enable-checkups"}, "--enable-checkups"},
	} {
		if err := serveErr(tc.args...); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v: %v", tc.args, err)
		}
	}
}

func TestTheAllowedNamespacesFlagIsRefusedWithoutCheckupsAndChecksEachName(t *testing.T) {
	var o serveOptions
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	checkupFlags(fs, &o)
	if err := fs.Parse([]string{"--checkup-namespaces", "team-a, team-b"}); err != nil {
		t.Fatal(err)
	}
	if _, err := checkupRunner(o, nil); err == nil || !strings.Contains(err.Error(), "--enable-checkups") {
		t.Errorf("without the flag: %v", err)
	}
	o, fs = serveOptions{}, flag.NewFlagSet("t", flag.ContinueOnError)
	checkupFlags(fs, &o)
	if err := fs.Parse([]string{"--enable-checkups", "--checkup-namespaces", "team-a, team-b"}); err != nil {
		t.Fatal(err)
	}
	r, err := checkupRunner(o, nil)
	if err != nil || r == nil {
		t.Fatalf("%v %v", r, err)
	}
	if got := r.Namespaces(); len(got) != 2 || got[0] != "team-a" || got[1] != "team-b" {
		t.Errorf("namespaces %v", got)
	}
	for _, bad := range []string{"kube-system", "openshift-cnv", "Team A", "team-a,,", "a/b"} {
		if err := serveErr("--login", "--enable-checkups", "--checkup-namespaces", bad); err == nil || !strings.Contains(err.Error(), "--checkup-namespaces") {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestVirtLensRBACLeavesOutTheOptionalKindsUnlessAskedAndCanPrintThemAlone(t *testing.T) {
	run1 := func(args ...string) string {
		var out bytes.Buffer
		if err := run(append([]string{"rbac"}, args...), &out, &out); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	if got := run1(); strings.Contains(got, "configmaps") || strings.Contains(got, "- jobs") || !strings.Contains(got, "virtualmachines") {
		t.Errorf("the default role:\n%s", got)
	}
	if got := run1("--include-checkups"); !strings.Contains(got, "configmaps") || !strings.Contains(got, "jobs") || !strings.Contains(got, "virtualmachines") {
		t.Errorf("with checkups:\n%s", got)
	}
	only := run1("--rules-only", "--checkups-only")
	if !strings.Contains(only, "configmaps") || !strings.Contains(only, "jobs") || strings.Contains(only, "virtualmachines") {
		t.Errorf("checkups alone:\n%s", only)
	}
}

// A server of several clusters needs a cluster named on every route and each user signs in to each; the checkup routes
// are for one cluster, so the two are not combined.
func TestCheckupsAreRefusedWithSeveralClusters(t *testing.T) {
	for _, args := range [][]string{
		{"--login", "--clusters-file", "clusters.yaml", "--enable-checkups"},
		{"--kubeconfig", "kube.yaml", "--all-contexts", "--enable-checkups"},
	} {
		if err := serveErr(args...); err == nil || !strings.Contains(err.Error(), "--enable-checkups") || !strings.Contains(err.Error(), "one cluster") {
			t.Errorf("%v: %v", args, err)
		}
	}
}
