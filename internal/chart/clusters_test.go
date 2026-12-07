package chart_test

import (
	"strings"
	"testing"
)

const twoClusters = `[{"name":"east","apiUrl":"https://api.east.example.com:6443","ca":"-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----\n"},{"name":"west","apiUrl":"https://api.west.example.com:6443","prometheusUrl":"https://thanos.west.example.com:9091"}]`

func renderClusters(t *testing.T, extra ...string) []obj {
	t.Helper()
	return render(t, "defaults", append([]string{"--set-json", "clusters=" + twoClusters}, extra...)...)
}

func TestSeveralClustersRunTheSignInPageNotThePodsOwnSingleCluster(t *testing.T) {
	docs := renderClusters(t)
	var args []string
	for _, a := range list(get(one(t, docs, "Deployment"), "spec", "template", "spec", "containers", "0", "args")) {
		args = append(args, str(a))
	}
	joined := strings.Join(args, " ")
	for _, want := range []string{"--login", "--clusters-file=/etc/virtlens/clusters/clusters.yaml", "--bind=0.0.0.0"} {
		if !strings.Contains(joined, want) {
			t.Errorf("args %q lack %s", joined, want)
		}
	}
	for _, bad := range []string{"--in-cluster", "--ca-file", "--prometheus-ca-file", "--prometheus-url"} {
		if strings.Contains(joined, bad) {
			t.Errorf("args %q hold %s, which is for one cluster", joined, bad)
		}
	}
	spec := get(one(t, docs, "Deployment"), "spec", "template", "spec")
	if get(spec, "automountServiceAccountToken") != false {
		t.Error("the pod mounts the service account token: with several clusters VirtLens needs none")
	}
	checkRBAC(t, docs)
	if len(ofKind(docs, "Route")) != 0 {
		t.Error("a route was created")
	}
}

func TestTheClustersFileIsAConfigMapHoldingNamesAddressesAndCAsOnly(t *testing.T) {
	cm := one(t, renderClusters(t), "ConfigMap")
	if str(get(cm, "metadata", "name")) != "virtlens-clusters" {
		t.Fatalf("config map %v", get(cm, "metadata", "name"))
	}
	text := str(get(cm, "data", "clusters.yaml"))
	for _, want := range []string{"name: east", "apiUrl: https://api.east.example.com:6443", "name: west", "prometheusUrl: https://thanos.west.example.com:9091", "BEGIN CERTIFICATE"} {
		if !strings.Contains(text, want) {
			t.Errorf("clusters.yaml lacks %q:\n%s", want, text)
		}
	}
	for _, secret := range []string{"token", "password", "kubeconfig", "secret"} {
		if strings.Contains(strings.ToLower(text), secret) {
			t.Errorf("clusters.yaml mentions %q", secret)
		}
	}
}

func TestTheClustersFileIsMountedReadOnly(t *testing.T) {
	spec := get(one(t, renderClusters(t), "Deployment"), "spec", "template", "spec")
	var mounted bool
	for _, m := range list(get(spec, "containers", "0", "volumeMounts")) {
		if str(get(m, "mountPath")) == "/etc/virtlens/clusters" && get(m, "readOnly") == true {
			mounted = true
		}
	}
	if !mounted {
		t.Error("the clusters file is not mounted at /etc/virtlens/clusters, read-only")
	}
}

func TestAClusterEntryWithAnythingButTheKnownFieldsIsRefusedAtRender(t *testing.T) {
	for _, field := range []string{"token", "password", "kubeconfig", "bearerToken"} {
		_, err := helm(t, "template", "virtlens", chartDir, "-n", "virtlens", "--set-json", `clusters=[{"name":"a","apiUrl":"https://a.example.com","`+field+`":"x"}]`)
		if err == nil || !strings.Contains(err.Error(), "credentials") {
			t.Errorf("%s: %v", field, err)
		}
	}
}

func TestSeveralClustersAreNotCombinedWithTheRouteOrTheScheduledExport(t *testing.T) {
	_, err := helm(t, "template", "virtlens", chartDir, "-n", "virtlens", "--set-json", "clusters="+twoClusters, "--set", "route.enabled=true", "--set", "route.host=v.example.com")
	if err == nil || !strings.Contains(err.Error(), "one token") {
		t.Errorf("route with clusters: %v", err)
	}
	_, err = helm(t, "template", "virtlens", chartDir, "-n", "virtlens", "--set-json", "clusters="+twoClusters, "--set", "scheduledExport.enabled=true", "--set", "scheduledExport.pvc.claimName=x")
	if err == nil || !strings.Contains(err.Error(), "scheduledExport") {
		t.Errorf("scheduled export with clusters: %v", err)
	}
}

func TestHelmLintPassesWithSeveralClusters(t *testing.T) {
	if _, err := helm(t, "lint", chartDir, "--strict", "--set-json", "clusters="+twoClusters); err != nil {
		t.Fatal(err)
	}
}

func TestWithoutClustersTheDeploymentIsUnchanged(t *testing.T) {
	var args []string
	for _, a := range list(get(one(t, render(t, "defaults"), "Deployment"), "spec", "template", "spec", "containers", "0", "args")) {
		args = append(args, str(a))
	}
	if !strings.Contains(strings.Join(args, " "), "--in-cluster") || strings.Contains(strings.Join(args, " "), "--clusters-file") {
		t.Errorf("args %v", args)
	}
	if len(ofKind(render(t, "defaults"), "ConfigMap")) != 0 {
		t.Error("a config map appears with no clusters")
	}
}

func TestTheSnapshotMemoryLimitOfEachClusterIsAFlagWithASafeDefaultAndAValue(t *testing.T) {
	args := func(extra ...string) string {
		var out []string
		for _, a := range list(get(one(t, renderClusters(t, extra...), "Deployment"), "spec", "template", "spec", "containers", "0", "args")) {
			out = append(out, str(a))
		}
		return strings.Join(out, " ")
	}
	if got := args(); !strings.Contains(got, "--max-snapshot-memory=256 ") && !strings.HasSuffix(got, "--max-snapshot-memory=256") {
		t.Errorf("the default is 256 MiB for each cluster: %s", got)
	}
	if got := args("--set", "maxSnapshotMemoryMiB=64"); !strings.Contains(got, "--max-snapshot-memory=64") {
		t.Errorf("the value is the administrator's: %s", got)
	}
}
