package main

import (
	"bytes"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"sigs.k8s.io/yaml"
)

// An administrator sets VirtLens through the Helm chart. A flag of `virtlens serve` that the chart cannot set leaves a
// cluster whose monitoring sits at another address with no way to configure the pod. So every flag of serve is in one
// of three lists: a Helm value that sets it, set by the chart's own logic with no value for it, or not exposed with the
// reason. A new flag must be put in a list, so the choice is made when the flag is added.

const (
	chartValuesFile    = "../../deploy/helm/virtlens/values.yaml"
	chartDeploymentTpl = "../../deploy/helm/virtlens/templates/deployment.yaml"
)

// exposedBy maps a flag to the Helm value that sets it. The value's default must equal the flag's default.
var exposedBy = map[string]string{
	"refresh": "refreshInterval", "api-timeout": "apiTimeout", "refresh-rate": "refreshRate", "login-rate": "rejectedTokenRate",
	"max-sessions": "maxUsers", "login-rate-total": "loginRateTotal", "max-objects-per-kind": "maxObjectsPerKind", "max-objects": "maxObjects", "max-event-objects": "maxEventObjects", "max-snapshot-size": "maxSnapshotSizeMiB", "max-tokens-per-user": "maxTokensPerUser", "token-lookups-per-minute": "tokenLookupsPerMinute", "token-lookups-per-address": "tokenLookupsPerAddress", "concurrency": "concurrency", "qps": "qps", "burst": "burst",
	"cluster-timeout": "clusterTimeout", "max-sessions-per-cluster": "maxUsersPerCluster", "max-snapshot-memory": "maxSnapshotMemoryMiB",
	"enable-checkups": "checkups.enabled", "checkup-image-network-latency": "checkups.images.networkLatency",
	"checkup-image-storage": "checkups.images.storage", "checkup-namespaces": "checkups.namespaces",
	"checkup-max-active": "checkups.maxActive", "checkup-starts-per-minute": "checkups.startsPerMinute",
	"prometheus-url": "prometheus.url", "prometheus-tenancy-url": "prometheus.tenancyUrl",
	"metrics-timeout": "prometheus.metricsTimeout", "metrics-namespaces": "prometheus.metricsNamespaces",
	"usage-ttl": "prometheus.usageTtl", "usage-timeout": "prometheus.usageTimeout",
	"loki-url":           "loki.url",
	"alertmanager-url":   "alertmanager.url",
	"prometheus-ca-file": "prometheus.caConfigMap", "loki-ca-file": "loki.caConfigMap",
	"migration-check-memory": "migrationCheckMemoryMiB", "update-check": "updateCheck.enabled",
	"rightsize-cpu-percent":  "rightSizing.cpuPercent", "rightsize-memory-percent": "rightSizing.memoryPercent",
	"rightsize-stopped-days": "rightSizing.stoppedDays", "rightsize-window-days": "rightSizing.windowDays",
	"rightsize-min-days": "rightSizing.minDataDays",
	"capacity-cpu-ratio": "capacity.cpuRatio", "capacity-vcpus": "capacity.vcpus", "capacity-memory-gib": "capacity.memoryGiB",
	"showback-currency": "showback.currency", "showback-vcpu-rate": "showback.vcpuRate",
	"showback-memory-rate": "showback.memoryRate", "showback-storage-rate": "showback.storageRate",
	"rules-file": "siteRules.configMap",
}

// setByChart are flags the chart passes from its own logic (the install's mode), not from a value.
var setByChart = map[string]string{
	"bind":          "the chart picks it: loopback behind the sign-in proxy, the pod network otherwise",
	"port":          "fixed at 8080, which the Service and the probes use",
	"in-cluster":    "the chart's mode for one cluster",
	"login":         "the chart's mode for several clusters (the clusters value)",
	"clusters-file": "built from the clusters value",
	"ca-file":       "the chart mounts the cluster CA at a fixed path",
}

// notExposed are flags the chart deliberately has no value for, each with the reason.
var notExposed = map[string]string{
	"demo":              "serves a sample cluster for a trial on a workstation; a pod reads a real cluster",
	"fixture":           "serves a captured bundle for tests and demos, on loopback only; a pod reads a real cluster",
	"kubeconfig":        "single-user mode on a workstation, loopback only; the pod signs people in with their own token",
	"context":           "belongs to --kubeconfig, which the pod does not use",
	"all-contexts":      "belongs to --kubeconfig, which the pod does not use; the clusters value lists several clusters",
	"allowed-api-hosts": "belongs to plain --login, which the chart does not use: several clusters sign in to the addresses in the clusters file, and one cluster is served in a pod",
	"namespaces":        "for plain Kubernetes, where there are no OpenShift projects; the chart needs OpenShift (it mounts the service CA ConfigMap that only OpenShift makes)",
}

// serveFlag is one flag of `virtlens serve` as the program lists it for -h.
type serveFlag struct{ name, def string }

var helpFlag = regexp.MustCompile(`(?m)^\s+-([A-Za-z0-9][A-Za-z0-9-]*)[^\n]*\n((?:\s+\t[^\n]*\n?)+)`)
var helpDefault = regexp.MustCompile(`(?:\(default ("?)([^")]*)("?)\)|\[([0-9]+)\])\s*$`)

func serveFlags(t *testing.T) []serveFlag {
	t.Helper()
	var out bytes.Buffer
	_ = run([]string{"serve", "-h"}, &out, &out)
	var flags []serveFlag
	for _, m := range helpFlag.FindAllStringSubmatch(out.String(), -1) {
		f := serveFlag{name: m[1]}
		if d := helpDefault.FindStringSubmatch(strings.TrimSpace(m[2])); d != nil {
			f.def = d[2] + d[4] // the help gives a default as "(default x)", or as "[4]" for the checkup counts
		}
		flags = append(flags, f)
	}
	if len(flags) < 30 {
		t.Fatalf("serve -h listed %d flags:\n%s", len(flags), out.String())
	}
	return flags
}

// unplaced lists the flags that are in no list or in more than one, and the list entries that name no flag.
func unplaced(flags []string, lists ...map[string]string) []string {
	have := map[string]bool{}
	var problems []string
	for _, f := range flags {
		have[f] = true
		n := 0
		for _, l := range lists {
			if _, ok := l[f]; ok {
				n++
			}
		}
		switch {
		case n == 0:
			problems = append(problems, "--"+f+" is not in exposedBy, setByChart or notExposed: give it a chart value or say why not")
		case n > 1:
			problems = append(problems, "--"+f+" is in more than one list")
		}
	}
	for _, l := range lists {
		for f := range l {
			if !have[f] {
				problems = append(problems, "--"+f+" is listed but virtlens serve has no such flag")
			}
		}
	}
	sort.Strings(problems)
	return problems
}

func TestAServeFlagInNoListIsReportedAndSoIsAStaleEntry(t *testing.T) {
	exposed := map[string]string{"qps": "qps"}
	chart := map[string]string{"bind": "x"}
	not := map[string]string{"demo": "x"}
	if got := unplaced([]string{"qps", "bind", "demo"}, exposed, chart, not); len(got) != 0 {
		t.Errorf("a full listing gave %v", got)
	}
	if got := unplaced([]string{"qps", "bind", "demo", "brand-new"}, exposed, chart, not); len(got) != 1 || !strings.Contains(got[0], "--brand-new") {
		t.Errorf("a new flag gave %v", got)
	}
	if got := unplaced([]string{"qps", "bind"}, exposed, chart, not); len(got) != 1 || !strings.Contains(got[0], "--demo") {
		t.Errorf("a removed flag gave %v", got)
	}
	if got := unplaced([]string{"qps", "bind", "demo"}, exposed, chart, map[string]string{"demo": "x", "qps": "y"}); len(got) != 1 {
		t.Errorf("a flag in two lists gave %v", got)
	}
}

func TestEveryServeFlagHasAChartValueOrIsListedAsNotExposed(t *testing.T) {
	var names []string
	for _, f := range serveFlags(t) {
		names = append(names, f.name)
	}
	if got := unplaced(names, exposedBy, setByChart, notExposed); len(got) != 0 {
		t.Error(strings.Join(got, "\n"))
	}
	for f, why := range notExposed {
		if strings.TrimSpace(why) == "" {
			t.Errorf("--%s is not exposed and gives no reason", f)
		}
	}
}

func lookup(tree map[string]any, path string) (any, bool) {
	var cur any = tree
	for _, part := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		if cur, ok = m[part]; !ok {
			return nil, false
		}
	}
	return cur, true
}

// sameDefault says whether a chart default and a flag's default mean the same: durations by length, numbers by
// value, anything else as text. An empty flag default (no "(default ...)" in the help) is an empty chart value.
func sameDefault(chart any, flagDefault string) bool {
	switch c := chart.(type) {
	case nil:
		return flagDefault == ""
	case bool:
		return flagDefault == "" && !c || flagDefault == strconv.FormatBool(c)
	case []any:
		return flagDefault == "" && len(c) == 0
	}
	text := fmt.Sprint(chart)
	if text == flagDefault {
		return true
	}
	if a, err := time.ParseDuration(text); err == nil {
		b, err := time.ParseDuration(flagDefault)
		return err == nil && a == b
	}
	if a, err := strconv.ParseFloat(text, 64); err == nil {
		b, err := strconv.ParseFloat(flagDefault, 64)
		return err == nil && a == b
	}
	return false
}

// uncommented drops the Helm comments and the YAML comment lines of a template, so a flag named only in a comment is not
// taken for one the chart passes.
func uncommented(tpl string) string {
	tpl = regexp.MustCompile(`(?s)\{\{-?\s*/\*.*?\*/\s*-?\}\}`).ReplaceAllString(tpl, "")
	var keep []string
	for _, line := range strings.Split(tpl, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			keep = append(keep, line)
		}
	}
	return strings.Join(keep, "\n")
}

func TestAFlagNamedOnlyInACommentIsNotPassedByTheTemplate(t *testing.T) {
	tpl := "# --loki-url is set below\n{{- /* --burst too */}}\n  - --qps={{ .Values.qps }}\n"
	got := uncommented(tpl)
	if strings.Contains(got, "--loki-url") || strings.Contains(got, "--burst") || !strings.Contains(got, "--qps") {
		t.Errorf("uncommented gave %q", got)
	}
}

func TestAChartValueHasTheDefaultOfItsFlagAndTheDeploymentNamesTheFlag(t *testing.T) {
	raw, err := os.ReadFile(chartValuesFile)
	if err != nil {
		t.Fatal(err)
	}
	var values map[string]any
	if err := yaml.Unmarshal(raw, &values); err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(chartDeploymentTpl)
	if err != nil {
		t.Fatal(err)
	}
	tpl := uncommented(string(raw))
	for _, f := range serveFlags(t) {
		path, ok := exposedBy[f.name]
		if !ok {
			continue
		}
		got, found := lookup(values, path)
		if !found {
			t.Errorf("--%s: values.yaml has no value %s", f.name, path)
			continue
		}
		if f.name != "enable-checkups" && !sameDefault(got, f.def) {
			t.Errorf("--%s: the chart default of %s is %v, the flag's default is %q; the chart must not change behaviour", f.name, path, got, f.def)
		}
		if !strings.Contains(tpl, "--"+f.name) {
			t.Errorf("--%s: the deployment template never passes it", f.name)
		}
	}
	for f := range setByChart {
		if !strings.Contains(tpl, "--"+f) {
			t.Errorf("--%s is listed as set by the chart, and the deployment template never passes it", f)
		}
	}
	for f := range notExposed {
		if strings.Contains(tpl, "--"+f) {
			t.Errorf("--%s is listed as not exposed, and the deployment template passes it", f)
		}
	}
}
