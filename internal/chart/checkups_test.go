package chart_test

import (
	"os"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"
)

func TestCheckupsAreOffByDefaultInTheValuesAndTheDeploymentHasNoFlagForThem(t *testing.T) {
	raw, err := os.ReadFile(chartDir + "/values.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var v obj
	if err := yaml.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if got := get(v, "checkups", "enabled"); got != false {
		t.Errorf("checkups.enabled defaults to %v", got)
	}
	for _, set := range []string{"defaults", "standalone", "standalone-tune"} {
		if a := argsOf(t, render(t, set), "virtlens"); strings.Contains(a, "checkup") {
			t.Errorf("%s: the deployment's arguments mention checkups: %s", set, a)
		}
	}
}

func TestSwitchingCheckupsOnAddsTheFlagAndOnlyTheImagesAndLimitsThatWereSet(t *testing.T) {
	on := argsOf(t, render(t, "standalone", "--set", "checkups.enabled=true"), "virtlens")
	if !strings.Contains(on, " --enable-checkups ") {
		t.Errorf("args %s", on)
	}
	for _, not := range []string{"--checkup-image-network-latency", "--checkup-image-storage"} {
		if strings.Contains(on, not) {
			t.Errorf("an image flag with no image set: %s", on)
		}
	}
	tuned := argsOf(t, render(t, "standalone", "--set", "checkups.enabled=true",
		"--set", "checkups.images.networkLatency=registry.example/lat:v1", "--set", "checkups.images.storage=registry.example/sto:v1",
		"--set", "checkups.maxActive=2", "--set", "checkups.startsPerMinute=5"), "virtlens")
	for _, want := range []string{" --enable-checkups ", " --checkup-image-network-latency=registry.example/lat:v1 ", " --checkup-image-storage=registry.example/sto:v1 ", " --checkup-max-active=2 ", " --checkup-starts-per-minute=5 "} {
		if !strings.Contains(tuned, want) {
			t.Errorf("args lack %q: %s", want, tuned)
		}
	}
	off := argsOf(t, render(t, "standalone", "--set", "checkups.images.storage=registry.example/sto:v1"), "virtlens")
	if strings.Contains(off, "checkup") {
		t.Errorf("an image set while checkups are off must not switch anything on: %s", off)
	}
}

func TestSwitchingCheckupsOnGivesTheServiceAccountNoRight(t *testing.T) {
	docs := render(t, "standalone", "--set", "checkups.enabled=true")
	checkRBAC(t, docs)
	for _, kind := range []string{"Role", "ClusterRole", "RoleBinding"} {
		for _, d := range ofKind(docs, kind) {
			if name := str(get(d, "metadata", "name")); strings.Contains(name, "checkup") {
				t.Errorf("%s %s: the chart makes RBAC for checkups, but they run with the user's own rights", kind, name)
			}
		}
	}
	if n := len(ofKind(docs, "ServiceAccount")); n != len(ofKind(render(t, "standalone"), "ServiceAccount")) {
		t.Errorf("checkups add %d service accounts", n)
	}
}

func TestTheAllowedNamespacesReachTheBackEndOnlyWhenSetAndOnlyWithCheckupsOn(t *testing.T) {
	on := argsOf(t, render(t, "standalone", "--set", "checkups.enabled=true", "--set", "checkups.namespaces={team-a,team-b}"), "virtlens")
	if !strings.Contains(on, " --checkup-namespaces=team-a,team-b ") {
		t.Errorf("args %s", on)
	}
	if none := argsOf(t, render(t, "standalone", "--set", "checkups.enabled=true"), "virtlens"); strings.Contains(none, "--checkup-namespaces") {
		t.Errorf("a flag with no namespaces: %s", none)
	}
	if off := argsOf(t, render(t, "standalone", "--set", "checkups.namespaces={team-a}"), "virtlens"); strings.Contains(off, "checkup") {
		t.Errorf("namespaces set while checkups are off must not switch anything on: %s", off)
	}
}
