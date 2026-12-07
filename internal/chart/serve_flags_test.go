package chart_test

import (
	"strings"
	"testing"
)

// argList is the arguments of the virtlens container, one entry each.
func argList(t *testing.T, docs []obj) []string {
	t.Helper()
	for _, c := range containers(one(t, docs, "Deployment")) {
		if str(get(c, "name")) == "virtlens" {
			return strs(get(c, "args"))
		}
	}
	t.Fatal("no virtlens container")
	return nil
}

func hasExactArg(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

func hasFlag(args []string, name string) bool {
	for _, a := range args {
		if a == name || strings.HasPrefix(a, name+"=") {
			return true
		}
	}
	return false
}

// valueFlags are the settings an administrator may need, with the flag each one sets and a value to try.
var valueFlags = []struct{ value, flag, try string }{
	{"prometheus.url", "--prometheus-url", "https://thanos.example.com:9091"},
	{"prometheus.tenancyUrl", "--prometheus-tenancy-url", "https://thanos.example.com:9092"},
	{"loki.url", "--loki-url", "https://loki-gateway.example.com:8080"},
	{"alertmanager.url", "--alertmanager-url", "https://alertmanager.example.com:9094"},
	{"showback.currency", "--showback-currency", "EUR"},
	{"showback.vcpuRate", "--showback-vcpu-rate", "12.5"},
	{"showback.memoryRate", "--showback-memory-rate", "3"},
	{"showback.storageRate", "--showback-storage-rate", "0"},
}

func TestTheAddressesAndRatesAreNotPassedWhenTheyAreUnset(t *testing.T) {
	args := argList(t, render(t, "defaults"))
	for _, v := range valueFlags {
		if hasFlag(args, v.flag) {
			t.Errorf("%s is passed with %s unset: %v", v.flag, v.value, args)
		}
	}
	if hasFlag(args, "--rules-file") {
		t.Errorf("--rules-file is passed with siteRules.configMap unset: %v", args)
	}
}

func TestEachAddressAndRateIsPassedAsItsFlagWhenSet(t *testing.T) {
	for _, v := range valueFlags {
		args := argList(t, render(t, "defaults", "--set-string", v.value+"="+v.try))
		if want := v.flag + "=" + v.try; !hasExactArg(args, want) {
			t.Errorf("with %s set, args lack %s: %v", v.value, want, args)
		}
	}
}

func TestAShowbackRateWrittenAsANumberKeepsItsValueIncludingZero(t *testing.T) {
	args := argList(t, render(t, "defaults", "--set", "showback.storageRate=0", "--set", "showback.vcpuRate=12.5"))
	for _, want := range []string{"--showback-storage-rate=0", "--showback-vcpu-rate=12.5"} {
		if !hasExactArg(args, want) {
			t.Errorf("args lack %s: %v", want, args)
		}
	}
}

func TestAnAddressWithAShellOrYamlSpecialIsOneArgument(t *testing.T) {
	hostile := "https://x.example.com: --enable-checkups\n- --bind=0.0.0.0"
	args := argList(t, render(t, "defaults", "--set-string", "prometheus.url="+hostile))
	if !hasExactArg(args, "--prometheus-url="+hostile) || hasFlag(args, "--enable-checkups") {
		t.Errorf("the value split into more arguments: %q", args)
	}
}

func TestTheDefaultsPassTheBinarysOwnDefaultsForTheTuningFlags(t *testing.T) {
	args := argList(t, render(t, "defaults"))
	for _, want := range []string{
		"--metrics-timeout=30s", "--metrics-namespaces=50", "--usage-ttl=30m", "--usage-timeout=2m",
		"--migration-check-memory=256",
		"--rightsize-cpu-percent=20", "--rightsize-memory-percent=40", "--rightsize-stopped-days=30",
		"--rightsize-window-days=7", "--rightsize-min-days=7",
		"--capacity-cpu-ratio=1", "--capacity-vcpus=2", "--capacity-memory-gib=8",
	} {
		if !hasExactArg(args, want) {
			t.Errorf("args lack %s: %v", want, args)
		}
	}
}

func TestTheTuningValuesReachTheBackEnd(t *testing.T) {
	args := argList(t, render(t, "defaults",
		"--set", "prometheus.metricsTimeout=45s", "--set", "prometheus.metricsNamespaces=80", "--set", "prometheus.usageTtl=1h", "--set", "prometheus.usageTimeout=5m",
		"--set", "migrationCheckMemoryMiB=512",
		"--set", "rightSizing.cpuPercent=30", "--set", "rightSizing.memoryPercent=50", "--set", "rightSizing.stoppedDays=60",
		"--set", "rightSizing.windowDays=14", "--set", "rightSizing.minDataDays=3",
		"--set", "capacity.cpuRatio=2.5", "--set", "capacity.vcpus=4", "--set", "capacity.memoryGiB=16"))
	for _, want := range []string{
		"--metrics-timeout=45s", "--metrics-namespaces=80", "--usage-ttl=1h", "--usage-timeout=5m", "--migration-check-memory=512",
		"--rightsize-cpu-percent=30", "--rightsize-memory-percent=50", "--rightsize-stopped-days=60", "--rightsize-window-days=14", "--rightsize-min-days=3",
		"--capacity-cpu-ratio=2.5", "--capacity-vcpus=4", "--capacity-memory-gib=16",
	} {
		if !hasExactArg(args, want) {
			t.Errorf("args lack %s: %v", want, args)
		}
	}
}

func TestSiteRulesFromAnExistingConfigMapAreMountedAndNamedByTheFlag(t *testing.T) {
	docs := render(t, "defaults", "--set", "siteRules.configMap=virtlens-rules")
	if !hasExactArg(argList(t, docs), "--rules-file=/etc/virtlens/rules/rules.yaml") {
		t.Errorf("args: %v", argList(t, docs))
	}
	spec := get(one(t, docs, "Deployment"), "spec", "template", "spec")
	var volume bool
	for _, v := range list(get(spec, "volumes")) {
		if cm := str(get(v, "configMap", "name")); cm == "virtlens-rules" && str(get(v, "name")) == "site-rules" {
			volume = true
		}
	}
	if !volume {
		t.Errorf("no volume for the ConfigMap: %v", get(spec, "volumes"))
	}
	var mounted bool
	for _, m := range list(get(containers(one(t, docs, "Deployment"))[0], "volumeMounts")) {
		if str(get(m, "name")) == "site-rules" && str(get(m, "mountPath")) == "/etc/virtlens/rules" && get(m, "readOnly") == true {
			mounted = true
		}
	}
	if !mounted {
		t.Error("the ConfigMap is not mounted read-only at /etc/virtlens/rules")
	}
	other := argList(t, render(t, "defaults", "--set", "siteRules.configMap=r", "--set", "siteRules.key=checks.yaml"))
	if !hasExactArg(other, "--rules-file=/etc/virtlens/rules/checks.yaml") {
		t.Errorf("the key is not used: %v", other)
	}
}

func TestAddressesForOneClusterAreRefusedWithSeveralClusters(t *testing.T) {
	for _, set := range []struct{ value, say string }{
		{"prometheus.url=https://t.example.com", "prometheusUrl"},
		{"prometheus.tenancyUrl=https://t.example.com", "prometheusUrl"},
		{"loki.url=https://l.example.com", "loki"},
		{"alertmanager.url=https://a.example.com", "alertmanagerUrl"},
	} {
		_, err := helm(t, "template", "virtlens", chartDir, "-n", "virtlens", "--set-json", "clusters="+twoClusters, "--set", set.value)
		if err == nil || !strings.Contains(err.Error(), set.say) {
			t.Errorf("%s with clusters: %v", set.value, err)
		}
	}
}

func TestHelmLintPassesWithTheNewValuesSet(t *testing.T) {
	if _, err := helm(t, "lint", chartDir, "--strict", "--set", "prometheus.url=https://t.example.com", "--set", "loki.url=https://l.example.com",
		"--set", "showback.vcpuRate=1", "--set", "siteRules.configMap=r"); err != nil {
		t.Fatal(err)
	}
}

func TestSiteRulesWithAnEmptyKeyAreRefusedAtRender(t *testing.T) {
	_, err := helm(t, "template", "virtlens", chartDir, "-n", "virtlens", "--set", "siteRules.configMap=virtlens-rules", "--set-string", "siteRules.key=")
	if err == nil || !strings.Contains(err.Error(), "siteRules.key") {
		t.Errorf("an empty key: %v", err)
	}
	if _, err := helm(t, "template", "virtlens", chartDir, "-n", "virtlens", "--set-string", "siteRules.key="); err != nil {
		t.Errorf("an empty key with no ConfigMap is not used, so it must not fail: %v", err)
	}
}
