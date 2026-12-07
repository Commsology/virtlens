package chart_test

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// The administrator's page "See what the VirtLens chart can read and change in a cluster" lists every kind of
// object the chart can create. It is checked against what `helm template` renders with every feature on, and with
// several clusters (which cannot be combined with the rest), so a template that adds a kind fails here until the
// page names it.

var everythingOn = []string{
	"--set", "route.enabled=true", "--set", "route.host=virtlens.apps.example.com", "--set", "consoleLink.enabled=true",
	"--set", "consolePlugin.enabled=true", "--set", "consolePlugin.registerWithConsole=true", "--set", "consolePlugin.networkPolicy.enabled=true",
	"--set", "scheduledExport.enabled=true", "--set", "scheduledExport.pvc.claimName=reports", "--set", "scheduledExport.createReadRole=true",
	"--set", "checkups.enabled=true",
}

var severalClusters = []string{"--set", "clusters[0].name=east", "--set", "clusters[0].apiUrl=https://api.east.example.com:6443"}

// kindsMissing lists the kinds that the page does not name in a code span.
func kindsMissing(page string, kinds []string) []string {
	var missing []string
	for _, k := range kinds {
		if !strings.Contains(page, "`"+k+"`") {
			missing = append(missing, k)
		}
	}
	return missing
}

func TestAPageThatDoesNotNameAKindIsReported(t *testing.T) {
	page := "| x | A `Route`, a `ConfigMap` and a `Deployment`. |"
	if got := kindsMissing(page, []string{"Route", "ConfigMap", "Deployment"}); len(got) != 0 {
		t.Errorf("a complete page gave %v", got)
	}
	if got := kindsMissing(page, []string{"Route", "PodDisruptionBudget"}); len(got) != 1 || got[0] != "PodDisruptionBudget" {
		t.Errorf("got %v", got)
	}
	if got := kindsMissing("A Route and a ConfigMap, not in code spans.", []string{"Route"}); len(got) != 1 {
		t.Errorf("a kind written outside a code span counts: %v", got)
	}
}

func TestTheAdminPageNamesEveryKindTheChartCanCreate(t *testing.T) {
	seen := map[string]bool{}
	for _, extra := range [][]string{everythingOn, severalClusters} {
		args := append([]string{"template", "virtlens", chartDir, "--namespace", "virtlens"}, extra...)
		out, err := helm(t, args...)
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range parse(t, out) {
			if k, ok := o["kind"].(string); ok {
				seen[k] = true
			}
		}
	}
	var kinds []string
	for k := range seen {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	if len(kinds) < 12 {
		t.Fatalf("the chart rendered only %v", kinds)
	}
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "manual", "chart-permissions.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range kindsMissing(string(b), kinds) {
		t.Errorf("chart-permissions.md does not name the kind %s, which the chart can create", k)
	}
}
