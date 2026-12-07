package chart_test

import (
	"strings"
	"testing"
)

// A Prometheus, Thanos, Loki or S3 address whose certificate is signed by a private authority needs that authority in the
// pod. The CA bundle is public, so the chart takes it from a ConfigMap, mounts it read-only at a fixed path and passes the
// flag that adds it to the system's authorities. Nothing is verified less: no value turns checking off.

const (
	promCAPath = "/etc/virtlens/prometheus-ca/ca.crt"
	lokiCAPath = "/etc/virtlens/loki-ca/ca.crt"
	s3CAPath   = "/etc/virtlens/s3-ca/ca.crt"
)

var caValues = []struct{ name, set, flag, path, mount string }{
	{"prometheus", "prometheus", "--prometheus-ca-file", promCAPath, "/etc/virtlens/prometheus-ca"},
	{"loki", "loki", "--loki-ca-file", lokiCAPath, "/etc/virtlens/loki-ca"},
}

func volumeByConfigMap(spec any, name string) obj {
	for _, v := range list(get(spec, "volumes")) {
		if str(get(v, "configMap", "name")) == name {
			return v.(obj)
		}
	}
	return nil
}

func mountAt(c obj, path string) obj {
	for _, m := range list(get(c, "volumeMounts")) {
		if str(get(m, "mountPath")) == path {
			return m.(obj)
		}
	}
	return nil
}

func TestWithNoCABundleTheServiceCAIsPassedAndNothingElseIsMounted(t *testing.T) {
	docs := render(t, "defaults")
	d := one(t, docs, "Deployment")
	given := argList(t, docs)
	for _, v := range caValues {
		if !hasExactArg(given, v.flag+"=/etc/virtlens/service-ca/service-ca.crt") {
			t.Errorf("%s: the service CA is not passed: %v", v.flag, given)
		}
	}
	spec := get(d, "spec", "template", "spec")
	for _, vol := range list(get(spec, "volumes")) {
		if n := str(get(vol, "name")); n == "prometheus-ca" || n == "loki-ca" || n == "s3-ca" {
			t.Errorf("a CA volume %q with no bundle set", n)
		}
	}
	cron := exportContainer(t, one(t, scheduled(t, toS3), "CronJob"))
	if hasFlag(args(cron), "--s3-ca-file") || mountAt(cron, "/etc/virtlens/s3-ca") != nil {
		t.Errorf("an S3 CA with no bundle set: %v", args(cron))
	}
}

func TestACABundleFromAConfigMapIsMountedReadOnlyAtAFixedPathAndPassedAsTheFlag(t *testing.T) {
	for _, v := range caValues {
		docs := render(t, "defaults", "--set", v.set+".caConfigMap=corp-ca")
		if !hasExactArg(argList(t, docs), v.flag+"="+v.path) {
			t.Errorf("%s: not passed with the bundle: %v", v.flag, argList(t, docs))
		}
		spec := get(one(t, docs, "Deployment"), "spec", "template", "spec")
		vol := volumeByConfigMap(spec, "corp-ca")
		if vol == nil {
			t.Fatalf("%s: the ConfigMap is not a volume: %v", v.set, get(spec, "volumes"))
		}
		items := list(get(vol, "configMap", "items"))
		if len(items) != 1 || str(get(items[0], "key")) != "ca.crt" || str(get(items[0], "path")) != "ca.crt" {
			t.Errorf("%s: want only the key ca.crt: %v", v.set, items)
		}
		var c obj
		for _, x := range containers(one(t, docs, "Deployment")) {
			if str(get(x, "name")) == "virtlens" {
				c = x.(obj)
			}
		}
		m := mountAt(c, v.mount)
		if m == nil || m["readOnly"] != true || str(m["name"]) != str(get(vol, "name")) {
			t.Errorf("%s: not mounted read-only at %s: %v", v.set, v.mount, m)
		}
	}
}

func TestTheKeyOfTheBundleIsChosenButTheMountedPathStaysFixed(t *testing.T) {
	for _, v := range caValues {
		docs := render(t, "defaults", "--set", v.set+".caConfigMap=corp-ca", "--set", v.set+".caKey=bundle.pem")
		vol := volumeByConfigMap(get(one(t, docs, "Deployment"), "spec", "template", "spec"), "corp-ca")
		items := list(get(vol, "configMap", "items"))
		if len(items) != 1 || str(get(items[0], "key")) != "bundle.pem" || str(get(items[0], "path")) != "ca.crt" {
			t.Errorf("%s: %v", v.set, items)
		}
		if !hasExactArg(argList(t, docs), v.flag+"="+v.path) {
			t.Errorf("%s: %v", v.set, argList(t, docs))
		}
	}
}

func TestEachBundleChangesOnlyItsOwnFlag(t *testing.T) {
	args := argList(t, render(t, "defaults", "--set", "prometheus.caConfigMap=corp-ca"))
	if !hasExactArg(args, "--loki-ca-file=/etc/virtlens/service-ca/service-ca.crt") {
		t.Errorf("the logging flag changed with the monitoring bundle: %v", args)
	}
	args = argList(t, render(t, "defaults", "--set", "loki.caConfigMap=corp-ca"))
	if !hasExactArg(args, "--prometheus-ca-file=/etc/virtlens/service-ca/service-ca.crt") {
		t.Errorf("the monitoring flag changed with the logging bundle: %v", args)
	}
}

func TestABundleNamedWithoutAKeyFailsTheRender(t *testing.T) {
	for _, set := range []string{"prometheus", "loki", "scheduledExport.s3"} {
		extra := []string{"--set", set + ".caConfigMap=corp-ca", "--set-string", set + ".caKey="}
		if set == "scheduledExport.s3" {
			extra = append(toS3, extra...)
		}
		_, err := helm(t, append([]string{"template", "virtlens", chartDir, "-n", "virtlens"}, extra...)...)
		if err == nil || !strings.Contains(err.Error(), set+".caKey") {
			t.Errorf("%s: an empty key: %v", set, err)
		}
	}
}

func TestAnEmptyKeyWithNoBundleIsNotUsedSoItDoesNotFail(t *testing.T) {
	if _, err := helm(t, "template", "virtlens", chartDir, "-n", "virtlens", "--set-string", "prometheus.caKey=", "--set-string", "loki.caKey="); err != nil {
		t.Error(err)
	}
}

func TestABundleForOneClusterIsRefusedWithSeveralClusters(t *testing.T) {
	for _, set := range []string{"prometheus", "loki"} {
		_, err := helm(t, "template", "virtlens", chartDir, "-n", "virtlens", "--set-json", "clusters="+twoClusters, "--set", set+".caConfigMap=corp-ca")
		if err == nil || !strings.Contains(err.Error(), set+".caConfigMap") {
			t.Errorf("%s: %v", set, err)
		}
	}
}

func TestTheS3BundleIsMountedReadOnlyInTheCronJobAndPassedAsTheFlag(t *testing.T) {
	docs := scheduled(t, toS3, []string{"--set", "scheduledExport.s3.caConfigMap=corp-ca", "--set", "scheduledExport.s3.caKey=bundle.pem"})
	cj := one(t, docs, "CronJob")
	c := exportContainer(t, cj)
	if !hasArg(c, "--s3-ca-file="+s3CAPath) {
		t.Errorf("args: %v", args(c))
	}
	vol := volumeByConfigMap(podSpec(cj), "corp-ca")
	items := list(get(vol, "configMap", "items"))
	if vol == nil || len(items) != 1 || str(get(items[0], "key")) != "bundle.pem" || str(get(items[0], "path")) != "ca.crt" {
		t.Fatalf("volume %v", vol)
	}
	m := mountAt(c, "/etc/virtlens/s3-ca")
	if m == nil || m["readOnly"] != true || str(m["name"]) != str(get(vol, "name")) {
		t.Errorf("mount %v", m)
	}
	if mountAt(c, "/etc/virtlens/s3") == nil {
		t.Error("the credentials mount went")
	}
}

func TestTheS3BundleWithAClaimTargetIsRefused(t *testing.T) {
	_, err := helm(t, append(append([]string{"template", "virtlens", chartDir, "-n", "virtlens"}, toPVC...), "--set", "scheduledExport.s3.caConfigMap=corp-ca")...)
	if err == nil || !strings.Contains(err.Error(), "scheduledExport.s3.caConfigMap") {
		t.Errorf("a bundle with no S3 target: %v", err)
	}
}

func TestABundleGivesNoNewRightAndNoSecret(t *testing.T) {
	plain := render(t, "defaults")
	with := render(t, "defaults", "--set", "prometheus.caConfigMap=a", "--set", "loki.caConfigMap=b")
	for _, kind := range []string{"ClusterRole", "ClusterRoleBinding", "Role", "RoleBinding", "ServiceAccount", "Secret", "ConfigMap"} {
		if len(ofKind(plain, kind)) != len(ofKind(with, kind)) {
			t.Errorf("%s: %d without a bundle, %d with", kind, len(ofKind(plain, kind)), len(ofKind(with, kind)))
		}
	}
}

func TestANameWithYamlSpecialsIsOneConfigMapNameAndNoOtherArgument(t *testing.T) {
	hostile := "x\n- --enable-checkups"
	docs := render(t, "defaults", "--set-string", "prometheus.caConfigMap="+hostile)
	if hasFlag(argList(t, docs), "--enable-checkups") {
		t.Errorf("the name became an argument: %v", argList(t, docs))
	}
	if volumeByConfigMap(get(one(t, docs, "Deployment"), "spec", "template", "spec"), hostile) == nil {
		t.Error("the name is not one ConfigMap name")
	}
}

func TestHelmLintPassesWithEveryBundleSet(t *testing.T) {
	args := append([]string{"lint", chartDir, "--strict"}, append(toS3, "--set", "prometheus.caConfigMap=a", "--set", "loki.caConfigMap=b", "--set", "scheduledExport.s3.caConfigMap=c")...)
	if _, err := helm(t, args...); err != nil {
		t.Fatal(err)
	}
}
