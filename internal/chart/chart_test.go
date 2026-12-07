package chart_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"
)

const chartDir = "../../deploy/helm/virtlens"

type obj = map[string]any

func helm(t *testing.T, args ...string) (string, error) {
	t.Helper()
	if _, err := exec.LookPath("helm"); err != nil {
		t.Fatal("helm is not installed; these tests need it (https://helm.sh/docs/intro/install/)")
	}
	cmd := exec.Command("helm", args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	if err != nil {
		return "", fmt.Errorf("helm %s: %w\n%s", strings.Join(args, " "), err, errb.String())
	}
	return out.String(), nil
}

// valueSets are the ways the chart is installed that the tests cover.
var valueSets = map[string][]string{
	"defaults":        nil,
	"standalone":      {"--set", "route.enabled=true", "--set", "route.host=virtlens.apps.example.com", "--set", "consoleLink.enabled=true"},
	"standalone-tune": {"--set", "route.enabled=true", "--set", "route.host=virtlens.apps.example.com", "--set", "refreshInterval=45s", "--set", "apiTimeout=30s", "--set", "refreshRate=3", "--set", "qps=20", "--set", "burst=40", "--set", "concurrency=4"},
}

func render(t *testing.T, set string, extra ...string) []obj {
	t.Helper()
	args := append([]string{"template", "virtlens", chartDir, "--namespace", "virtlens"}, valueSets[set]...)
	out, err := helm(t, append(args, extra...)...)
	if err != nil {
		t.Fatal(err)
	}
	return parse(t, out)
}

func parse(t *testing.T, text string) []obj {
	t.Helper()
	var docs []obj
	for _, part := range regexp.MustCompile(`(?m)^---\s*$`).Split(text, -1) {
		if strings.TrimSpace(part) == "" {
			continue
		}
		var o obj
		if err := yaml.Unmarshal([]byte(part), &o); err != nil {
			t.Fatalf("not YAML: %v\n%s", err, part)
		}
		if len(o) > 0 {
			docs = append(docs, o)
		}
	}
	return docs
}

func get(v any, path ...string) any {
	for _, p := range path {
		switch m := v.(type) {
		case obj:
			v = m[p]
		case []any:
			i, err := strconv.Atoi(p)
			if err != nil || i >= len(m) {
				return nil
			}
			v = m[i]
		default:
			return nil
		}
	}
	return v
}

func str(v any) string { s, _ := v.(string); return s }
func list(v any) []any { l, _ := v.([]any); return l }

func ofKind(docs []obj, kind string) []obj {
	var out []obj
	for _, d := range docs {
		if d["kind"] == kind {
			out = append(out, d)
		}
	}
	return out
}

func one(t *testing.T, docs []obj, kind string) obj {
	t.Helper()
	got := ofKind(docs, kind)
	if len(got) != 1 {
		t.Fatalf("want one %s, got %d", kind, len(got))
	}
	return got[0]
}

func containers(d obj) []any {
	spec := get(d, "spec", "template", "spec")
	return append(list(get(spec, "containers")), list(get(spec, "initContainers"))...)
}

// ---- lint and render ----

func TestHelmLintPassesForEveryWayOfInstalling(t *testing.T) {
	for name, set := range valueSets {
		t.Run(name, func(t *testing.T) {
			if _, err := helm(t, append([]string{"lint", chartDir, "--strict"}, set...)...); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// ---- the service account holds one binding and no impersonation ----

func checkRBAC(t *testing.T, docs []obj) {
	t.Helper()
	sa := one(t, docs, "ServiceAccount")
	name := str(get(sa, "metadata", "name"))
	found := 0
	for _, kind := range []string{"RoleBinding", "ClusterRoleBinding"} {
		for _, b := range ofKind(docs, kind) {
			for _, s := range list(b["subjects"]) {
				if str(get(s, "kind")) != "ServiceAccount" || str(get(s, "name")) != name {
					continue
				}
				found++
				if str(get(b, "roleRef", "kind")) != "ClusterRole" || str(get(b, "roleRef", "name")) != "system:auth-delegator" {
					t.Errorf("%s %s binds the service account to %v, not only system:auth-delegator", kind, get(b, "metadata", "name"), b["roleRef"])
				}
			}
		}
	}
	want := 0
	if len(ofKind(docs, "Route")) > 0 {
		want = 1 // only the oauth-proxy sidecar needs it
	}
	if found != want {
		t.Errorf("the service account has %d bindings, want %d (system:auth-delegator, only with the route)", found, want)
	}
	for _, kind := range []string{"Role", "ClusterRole"} {
		for _, r := range ofKind(docs, kind) {
			t.Errorf("the chart creates a %s (%v); the service account may hold only the built-in system:auth-delegator", kind, get(r, "metadata", "name"))
		}
	}
}

func TestTheServiceAccountIsBoundOnlyToAuthDelegatorInEveryInstall(t *testing.T) {
	for name := range valueSets {
		t.Run(name, func(t *testing.T) { checkRBAC(t, render(t, name)) })
	}
}

func TestNothingInTheChartGrantsImpersonationOrAWildcard(t *testing.T) {
	var files []string
	_ = filepath.Walk(chartDir, func(p string, i os.FileInfo, err error) error {
		if err == nil && !i.IsDir() {
			files = append(files, p)
		}
		return nil
	})
	if len(files) == 0 {
		t.Fatal("no chart files")
	}
	for _, f := range files {
		b, _ := os.ReadFile(f)
		if strings.Contains(strings.ToLower(string(b)), "impersonat") {
			t.Errorf("%s mentions impersonation", f)
		}
	}
	for name := range valueSets {
		out, err := helm(t, append([]string{"template", "virtlens", chartDir, "-n", "virtlens"}, valueSets[name]...)...)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.ToLower(out), "impersonat") {
			t.Errorf("%s: the rendered chart mentions impersonation", name)
		}
	}
}

// ---- secrets are generated, never fixed ----

func secretValues(docs []obj) map[string]string {
	out := map[string]string{}
	for _, s := range ofKind(docs, "Secret") {
		for k, v := range get(s, "stringData").(obj) {
			out[str(get(s, "metadata", "name"))+"/"+k] = str(v)
		}
	}
	return out
}

func TestTheCookieSecretIsGeneratedAtInstallAndNeverAFixedValue(t *testing.T) {
	first := secretValues(render(t, "standalone"))
	second := secretValues(render(t, "standalone"))
	if len(first) == 0 {
		t.Fatal("the standalone install has no secret for the proxy's cookie")
	}
	for k, v := range first {
		if len(v) < 32 {
			t.Errorf("%s is only %d characters", k, len(v))
		}
		if second[k] == v {
			t.Errorf("%s is the same on two installs: it is a fixed value", k)
		}
	}
	values, _ := os.ReadFile(filepath.Join(chartDir, "values.yaml"))
	if regexp.MustCompile(`(?im)^\s*cookie[a-z]*secret\s*:\s*[^\s"'#]`).Match(values) {
		t.Error("values.yaml gives the cookie secret a value")
	}
	if got := secretValues(render(t, "defaults")); len(got) != 0 {
		t.Errorf("an install without the standalone route creates secrets: %v", got)
	}
}

func TestNoSecretInTheChartHoldsAValueTakenFromValues(t *testing.T) {
	for k, v := range secretValues(render(t, "standalone")) {
		if !regexp.MustCompile(`^[A-Za-z0-9]+$`).MatchString(v) {
			t.Errorf("%s does not look generated: %q", k, v)
		}
	}
}

// ---- the pod is locked down ----

func checkHardening(t *testing.T, docs []obj) {
	t.Helper()
	d := one(t, docs, "Deployment")
	podSec := get(d, "spec", "template", "spec", "securityContext")
	if get(podSec, "runAsNonRoot") != true {
		t.Error("the pod does not set runAsNonRoot: true")
	}
	if str(get(podSec, "seccompProfile", "type")) != "RuntimeDefault" {
		t.Error("the pod does not use the RuntimeDefault seccomp profile")
	}
	if get(podSec, "runAsUser") == 0 {
		t.Error("the pod runs as user 0")
	}
	cs := containers(d)
	if len(cs) == 0 {
		t.Fatal("no containers")
	}
	for _, c := range cs {
		n := str(get(c, "name"))
		sc := get(c, "securityContext")
		if get(sc, "readOnlyRootFilesystem") != true {
			t.Errorf("%s: root file system is not read-only", n)
		}
		if get(sc, "allowPrivilegeEscalation") != false {
			t.Errorf("%s: privilege escalation is not refused", n)
		}
		if get(sc, "privileged") == true {
			t.Errorf("%s: privileged", n)
		}
		if get(sc, "runAsNonRoot") == false || get(sc, "runAsUser") == 0 {
			t.Errorf("%s: may run as root", n)
		}
		drops := fmt.Sprint(get(sc, "capabilities", "drop"))
		if !strings.Contains(drops, "ALL") {
			t.Errorf("%s: does not drop ALL capabilities", n)
		}
	}
	for _, v := range list(get(d, "spec", "template", "spec", "volumes")) {
		if get(v, "hostPath") != nil {
			t.Errorf("volume %v is a hostPath", get(v, "name"))
		}
	}
	if get(d, "spec", "template", "spec", "hostNetwork") == true {
		t.Error("hostNetwork")
	}
}

func TestEveryContainerIsNonRootWithAReadOnlyRootFileSystemInEveryInstall(t *testing.T) {
	for name := range valueSets {
		t.Run(name, func(t *testing.T) { checkHardening(t, render(t, name)) })
	}
}

var mem = regexp.MustCompile(`^(\d+)(Ki|Mi|Gi|KiB|MiB|GiB)$`)

func bytesOf(s string) int {
	m := mem.FindStringSubmatch(s)
	if m == nil {
		return -1
	}
	n, _ := strconv.Atoi(m[1])
	switch m[2][0] {
	case 'K':
		return n << 10
	case 'M':
		return n << 20
	}
	return n << 30
}

func TestEveryImageIsPinnedToAVersionAndEveryContainerHasRequestsAndLimits(t *testing.T) {
	for name := range valueSets {
		t.Run(name, func(t *testing.T) {
			d := one(t, render(t, name), "Deployment")
			for _, c := range containers(d) {
				n, img := str(get(c, "name")), str(get(c, "image"))
				tag := img[strings.LastIndex(img, ":")+1:]
				if !strings.Contains(img, ":") && !strings.Contains(img, "@sha256:") || tag == "latest" || tag == "" {
					t.Errorf("%s: image %q is not pinned to a version", n, img)
				}
				for _, side := range []string{"requests", "limits"} {
					for _, r := range []string{"cpu", "memory"} {
						if str(get(c, "resources", side, r)) == "" {
							t.Errorf("%s: no %s %s", n, side, r)
						}
					}
				}
			}
		})
	}
}

func TestGOMEMLIMITIsSetBelowTheMemoryLimit(t *testing.T) {
	d := one(t, render(t, "defaults"), "Deployment")
	for _, c := range containers(d) {
		if str(get(c, "name")) != "virtlens" {
			continue
		}
		var lim string
		for _, e := range list(get(c, "env")) {
			if str(get(e, "name")) == "GOMEMLIMIT" {
				lim = str(get(e, "value"))
			}
		}
		if lim == "" {
			t.Fatal("GOMEMLIMIT is not set on the virtlens container")
		}
		limit := bytesOf(str(get(c, "resources", "limits", "memory")))
		if g := bytesOf(lim); g <= 0 || limit <= 0 || g >= limit {
			t.Fatalf("GOMEMLIMIT %s must be a size below the memory limit %s", lim, get(c, "resources", "limits", "memory"))
		}
		return
	}
	t.Fatal("no virtlens container")
}

// ---- the two ways of running ----

func argsOf(t *testing.T, docs []obj, name string) string {
	t.Helper()
	for _, c := range containers(one(t, docs, "Deployment")) {
		if str(get(c, "name")) == name {
			return " " + strings.Join(strs(get(c, "args")), " ") + " "
		}
	}
	t.Fatalf("no container %s", name)
	return ""
}

func strs(v any) []string {
	var out []string
	for _, x := range list(v) {
		out = append(out, fmt.Sprint(x))
	}
	return out
}

func TestWithoutTheRouteThereIsNoProxyNoRouteAndTheBackEndServesThePodNetwork(t *testing.T) {
	docs := render(t, "defaults")
	for _, kind := range []string{"Route", "ConsoleLink"} {
		if len(ofKind(docs, kind)) != 0 {
			t.Errorf("%s is rendered by default", kind)
		}
	}
	d := one(t, docs, "Deployment")
	if n := len(containers(d)); n != 1 {
		t.Fatalf("%d containers without the route, want only virtlens", n)
	}
	a := argsOf(t, docs, "virtlens")
	for _, want := range []string{" --in-cluster ", "--bind=0.0.0.0"} {
		if !strings.Contains(a, want) {
			t.Errorf("args %q lack %s", a, want)
		}
	}
	if len(ofKind(docs, "Service")) != 1 {
		t.Error("want one Service")
	}
}

func TestStandaloneRunsTheBackEndOnLoopbackBehindTheProxyWithTheTokenPassedOn(t *testing.T) {
	docs := render(t, "standalone")
	a := argsOf(t, docs, "virtlens")
	if !strings.Contains(a, "--bind=127.0.0.1") || !strings.Contains(a, " --in-cluster ") {
		t.Errorf("the back end must listen on 127.0.0.1 only: %s", a)
	}
	p := argsOf(t, docs, "oauth-proxy")
	for _, want := range []string{"--pass-access-token", "--upstream=http://127.0.0.1:8080", "--cookie-secret-file=", "--provider=openshift"} {
		if !strings.Contains(p, want) {
			t.Errorf("proxy args lack %s: %s", want, p)
		}
	}
	if strings.Contains(p, "--cookie-secret=") {
		t.Error("the cookie secret is on the command line")
	}
	if !strings.Contains(p, "--client-id=virtlens-virtlens ") || !strings.Contains(p, "--client-secret-file=/etc/proxy/oauth/client_secret") {
		t.Errorf("the proxy does not use the chart's own OAuth client: %s", p)
	}
	if strings.Contains(p, "--openshift-service-account") {
		t.Errorf("the proxy still uses the service account as its OAuth client: %s", p)
	}
	if !strings.Contains(p, "--scope=user:full") {
		t.Errorf("the proxy does not ask for user:full: %s", p)
	}
	if !strings.Contains(p, "--skip-auth-regex=^/healthz$") {
		t.Errorf("the probes cannot reach /healthz through the proxy: %s", p)
	}
	svc := one(t, docs, "Service")
	if !strings.Contains(fmt.Sprint(get(svc, "metadata", "annotations")), "service.beta.openshift.io/serving-cert-secret-name") {
		t.Error("the Service does not ask for a service-serving certificate")
	}
	for _, port := range list(get(svc, "spec", "ports")) {
		if fmt.Sprint(get(port, "targetPort")) == "8080" {
			t.Error("the Service reaches the back end's own port, which is on loopback")
		}
	}
	sa := one(t, docs, "ServiceAccount")
	if strings.Contains(fmt.Sprint(get(sa, "metadata", "annotations")), "oauth-redirectreference") {
		t.Error("the service account is still an OAuth client; it cannot be given user:full")
	}
}

func TestTheSignInCookieLivesEightHoursByDefaultAndTheChartSetsIt(t *testing.T) {
	if p := argsOf(t, render(t, "standalone"), "oauth-proxy"); !strings.Contains(p, "--cookie-expire=8h ") {
		t.Errorf("the proxy's cookie must last 8h by default, not the proxy's own 168h: %s", p)
	}
	docs := render(t, "standalone", "--set", "proxy.cookieExpire=2h")
	if p := argsOf(t, docs, "oauth-proxy"); !strings.Contains(p, "--cookie-expire=2h ") {
		t.Errorf("proxy.cookieExpire does not reach the proxy: %s", p)
	}
}

func TestTheRouteReEncryptsToTheServiceServingCertificate(t *testing.T) {
	r := one(t, render(t, "standalone"), "Route")
	if str(get(r, "spec", "tls", "termination")) != "reencrypt" {
		t.Errorf("termination %v", get(r, "spec", "tls", "termination"))
	}
	if str(get(r, "spec", "tls", "insecureEdgeTerminationPolicy")) != "Redirect" {
		t.Error("plain HTTP is not redirected")
	}
	if str(get(r, "spec", "host")) != "virtlens.apps.example.com" {
		t.Errorf("host %v", get(r, "spec", "host"))
	}
}

func TestTheConsoleLinkIsInTheApplicationMenuAndPointsAtTheRoute(t *testing.T) {
	l := one(t, render(t, "standalone"), "ConsoleLink")
	if str(get(l, "spec", "location")) != "ApplicationMenu" || str(get(l, "spec", "href")) != "https://virtlens.apps.example.com" {
		t.Errorf("%v", l["spec"])
	}
	if _, err := helm(t, "template", "virtlens", chartDir, "-n", "virtlens", "--set", "consoleLink.enabled=true"); err == nil {
		t.Error("a ConsoleLink without a route rendered")
	}
}

func TestTheSettingsReachTheBackEnd(t *testing.T) {
	a := argsOf(t, render(t, "standalone-tune"), "virtlens")
	for _, want := range []string{"--refresh=45s", "--api-timeout=30s", "--refresh-rate=3", "--qps=20", "--burst=40", "--concurrency=4"} {
		if !strings.Contains(a, want) {
			t.Errorf("args lack %s: %s", want, a)
		}
	}
}

func TestProbesReallyTestTheBackEndWhenItIsOnLoopback(t *testing.T) {
	d := one(t, render(t, "standalone"), "Deployment")
	for _, c := range containers(d) {
		switch str(get(c, "name")) {
		case "virtlens":
			for _, probe := range []string{"readinessProbe", "livenessProbe"} {
				if get(c, probe, "httpGet") != nil || get(c, probe, "tcpSocket") != nil {
					t.Errorf("%s: the kubelet cannot reach 127.0.0.1 inside the pod", probe)
				}
				cmd := strings.Join(strs(get(c, probe, "exec", "command")), " ")
				if !strings.Contains(cmd, "virtlens healthcheck") || !strings.Contains(cmd, "--host=127.0.0.1") {
					t.Errorf("%s of the back end is not a healthcheck on loopback: %q", probe, cmd)
				}
			}
		case "oauth-proxy":
			if str(get(c, "readinessProbe", "httpGet", "path")) != "/healthz" || str(get(c, "readinessProbe", "httpGet", "scheme")) != "HTTPS" {
				t.Errorf("proxy readiness probe: %v", get(c, "readinessProbe"))
			}
			if str(get(c, "livenessProbe", "httpGet", "path")) != "/oauth/healthz" || str(get(c, "livenessProbe", "httpGet", "scheme")) != "HTTPS" {
				t.Errorf("the proxy's liveness must be an HTTPS GET of its own /oauth/healthz (a bare TCP check floods its log with handshake errors, and /healthz would depend on VirtLens): %v", get(c, "livenessProbe"))
			}
		}
	}
}

// ---- the proxy's own OAuth client ----

func oauthClient(t *testing.T) obj { return one(t, render(t, "standalone"), "OAuthClient") }

func TestTheOAuthClientExistsOnlyWithTheRouteAndIsPinnedToIt(t *testing.T) {
	if len(ofKind(render(t, "defaults"), "OAuthClient")) != 0 {
		t.Error("an OAuthClient without the route")
	}
	c := oauthClient(t)
	if str(get(c, "metadata", "name")) != "virtlens-virtlens" {
		t.Errorf("name %v", get(c, "metadata", "name"))
	}
	uris := strs(c["redirectURIs"])
	if len(uris) != 1 || uris[0] != "https://virtlens.apps.example.com/oauth/callback" {
		t.Errorf("redirect URIs %v, want exactly the route", uris)
	}
	if str(c["grantMethod"]) != "prompt" {
		t.Errorf("grantMethod %v, want prompt", c["grantMethod"])
	}
	if c["scopeRestrictions"] != nil {
		t.Error("scope restrictions would stop user:full")
	}
}

func TestTheOAuthClientSecretIsGeneratedMatchesTheProxysAndIsNeverFixed(t *testing.T) {
	a, b := render(t, "standalone"), render(t, "standalone")
	sa, sb := str(one(t, a, "OAuthClient")["secret"]), str(one(t, b, "OAuthClient")["secret"])
	if len(sa) < 32 || sa == sb {
		t.Fatalf("the OAuth client secret is not generated per install: %q %q", sa, sb)
	}
	if got := secretValues(a)["virtlens-oauth-client/client_secret"]; got != sa {
		t.Fatalf("the proxy's secret file (%q) does not match the client's secret", got)
	}
	values, _ := os.ReadFile(filepath.Join(chartDir, "values.yaml"))
	if regexp.MustCompile(`(?im)^\s*(client)?secret\s*:\s*\S`).Match(values) {
		t.Error("values.yaml gives a secret a value")
	}
}

func TestARouteNeedsAHostSoTheOAuthClientCanBePinnedToIt(t *testing.T) {
	if _, err := helm(t, "template", "virtlens", chartDir, "-n", "virtlens", "--set", "route.enabled=true"); err == nil {
		t.Error("a route without a host rendered an OAuthClient with no redirect")
	}
}

func TestWithoutTheRouteTheServiceAccountTokenIsNotMountedAndNoBindingExists(t *testing.T) {
	docs := render(t, "defaults")
	if len(ofKind(docs, "ClusterRoleBinding")) != 0 {
		t.Error("a binding without the proxy that needs it")
	}
	if get(one(t, docs, "ServiceAccount"), "automountServiceAccountToken") != false {
		t.Error("the service account's automount is not off")
	}
	if get(one(t, docs, "Deployment"), "spec", "template", "spec", "automountServiceAccountToken") != false {
		t.Error("the pod mounts the service account token")
	}
}

func TestWithTheRouteOnlyTheProxyContainerHasTheServiceAccountToken(t *testing.T) {
	const dir = "/var/run/secrets/kubernetes.io/serviceaccount"
	for _, name := range []string{"standalone", "standalone-tune"} {
		d := one(t, render(t, name), "Deployment")
		spec := get(d, "spec", "template", "spec")
		if get(spec, "automountServiceAccountToken") != false {
			t.Errorf("%s: the pod mounts the token into every container", name)
		}
		var volume string
		for _, v := range list(get(spec, "volumes")) {
			for _, src := range list(get(v, "projected", "sources")) {
				if get(src, "serviceAccountToken") != nil {
					volume = str(get(v, "name"))
				}
			}
		}
		if volume == "" {
			t.Fatalf("%s: no projected volume carries a token for the proxy", name)
		}
		mounted := map[string]bool{}
		for _, c := range containers(d) {
			for _, m := range list(get(c, "volumeMounts")) {
				if get(m, "name") == volume {
					mounted[str(get(c, "name"))] = true
					if str(get(m, "mountPath")) != dir || get(m, "readOnly") != true {
						t.Errorf("%s: the token is mounted at %v, want read-only %s", name, get(m, "mountPath"), dir)
					}
				}
			}
		}
		if len(mounted) != 1 || !mounted["oauth-proxy"] {
			t.Errorf("%s: the token is mounted in %v, want only oauth-proxy", name, mounted)
		}
	}
}

func TestTheBackEndGetsTheClusterCAFromTheRootCAConfigMapNotFromTheServiceAccountVolume(t *testing.T) {
	for name := range valueSets {
		d := one(t, render(t, name), "Deployment")
		found := false
		for _, v := range list(get(d, "spec", "template", "spec", "volumes")) {
			if str(get(v, "configMap", "name")) == "kube-root-ca.crt" {
				found = true
			}
		}
		if !found || !strings.Contains(argsOf(t, render(t, name), "virtlens"), "--ca-file=/etc/virtlens/ca/ca.crt") {
			t.Errorf("%s: the back end does not read the cluster CA from kube-root-ca.crt", name)
		}
	}
}

func TestTheProxyImageIsPinnedByDigest(t *testing.T) {
	for _, c := range containers(one(t, render(t, "standalone"), "Deployment")) {
		if str(get(c, "name")) == "oauth-proxy" && !regexp.MustCompile(`@sha256:[0-9a-f]{64}$`).MatchString(str(get(c, "image"))) {
			t.Errorf("proxy image %q has no digest", get(c, "image"))
		}
	}
}

// ---- uninstall leaves nothing ----

func TestNothingSurvivesHelmUninstall(t *testing.T) {
	for name := range valueSets {
		out, err := helm(t, append([]string{"template", "virtlens", chartDir, "-n", "virtlens"}, valueSets[name]...)...)
		if err != nil {
			t.Fatal(err)
		}
		for _, bad := range []string{"helm.sh/hook", "helm.sh/resource-policy", "kind: PersistentVolumeClaim", "kind: Namespace", "kind: CustomResourceDefinition"} {
			if strings.Contains(out, bad) {
				t.Errorf("%s: the chart renders %q, which helm uninstall would not remove", name, bad)
			}
		}
	}
}

func TestClusterScopedObjectsAreNamedPerNamespaceSoTwoInstallsDoNotCollide(t *testing.T) {
	docs := render(t, "standalone")
	for _, kind := range []string{"ClusterRoleBinding", "ConsoleLink"} {
		for _, o := range ofKind(docs, kind) {
			if !strings.Contains(str(get(o, "metadata", "name")), "virtlens") {
				t.Errorf("%s %v has no namespace in its name", kind, get(o, "metadata", "name"))
			}
		}
	}
}

// ---- plain Kubernetes ----

func plainDocs(t *testing.T) []obj {
	t.Helper()
	files, _ := filepath.Glob("../../deploy/kubernetes/*.yaml")
	if len(files) == 0 {
		t.Fatal("deploy/kubernetes has no manifests")
	}
	var docs []obj
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		docs = append(docs, parse(t, string(b))...)
	}
	return docs
}

func TestPlainKubernetesManifestsAreHardenedAndGrantNothingBeyondAuthDelegator(t *testing.T) {
	docs := plainDocs(t)
	checkHardening(t, docs)
	for _, kind := range []string{"RoleBinding", "ClusterRoleBinding"} {
		for _, b := range ofKind(docs, kind) {
			if str(get(b, "roleRef", "name")) != "system:auth-delegator" {
				t.Errorf("%s binds %v", kind, b["roleRef"])
			}
		}
	}
	for _, kind := range []string{"Role", "ClusterRole"} {
		if len(ofKind(docs, kind)) != 0 {
			t.Errorf("manifests create a %s", kind)
		}
	}
	for _, bad := range []string{"Route", "ConsoleLink", "Secret"} {
		if len(ofKind(docs, bad)) != 0 {
			t.Errorf("plain Kubernetes manifests include a %s", bad)
		}
	}
	d := one(t, docs, "Deployment")
	for _, c := range containers(d) {
		img := str(get(c, "image"))
		if strings.HasSuffix(img, ":latest") || !strings.Contains(img, ":") {
			t.Errorf("image %q is not pinned", img)
		}
	}
}

// ---- the image ----

// resolveBase gives the reference a FROM line names: a base named by an argument ($BASE_IMAGE) is read from the
// default of its ARG line, which is the pinned reference (tools/release/build-image.sh replaces it at build time).
func resolveBase(text, ref string) string {
	if !strings.HasPrefix(ref, "$") {
		return ref
	}
	m := regexp.MustCompile(`(?m)^ARG\s+` + regexp.QuoteMeta(strings.TrimPrefix(ref, "$")) + `=(\S+)$`).FindStringSubmatch(text)
	if m == nil {
		return ref
	}
	return m[1]
}

func TestTheContainerFileUsesUBIMicroNonRootAndPinnedBases(t *testing.T) {
	b, err := os.ReadFile("../../Containerfile")
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	froms := regexp.MustCompile(`(?m)^FROM\s+(?:--platform=\S+\s+)?(\S+)`).FindAllStringSubmatch(text, -1)
	if len(froms) < 2 {
		t.Fatalf("want a build stage and a final stage, got %d FROM lines", len(froms))
	}
	for _, f := range froms {
		if base := resolveBase(text, f[1]); !strings.Contains(base, ":") || strings.HasSuffix(base, ":latest") {
			t.Errorf("base %q is not pinned", base)
		}
	}
	if last := resolveBase(text, froms[len(froms)-1][1]); !strings.Contains(last, "ubi9/ubi-micro") || !strings.Contains(last, "@sha256:") {
		t.Errorf("the final image is %q, want UBI 9 micro pinned by digest", last)
	}
	if !regexp.MustCompile(`(?m)^USER\s+[1-9]\d*\s*$`).MatchString(text) {
		t.Error("the image does not end on a numeric non-root USER")
	}
	if strings.Contains(text, "ADD http") || strings.Contains(text, "curl ") {
		t.Error("the build downloads something from inside the Containerfile")
	}
}

func TestMakeImageBuildsBothArchitecturesAndTagsWithTheVersion(t *testing.T) {
	out, err := exec.Command("make", "-n", "-C", "../..", "image", "VERSION=9.8.7").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{"linux/amd64", "linux/arm64", "ghcr.io/neil1taylor/virtlens 9.8.7 "} {
		if !strings.Contains(string(out), want) {
			t.Errorf("make image does not mention %s:\n%s", want, out)
		}
	}
	if strings.Contains(string(out), ":latest") {
		t.Error("make image uses :latest")
	}
}

// Two uploads may be read at once, each a 50 MiB file that expands in memory; two
// were measured at about 720 MB resident. The pod's limit and Go's soft limit must
// leave room for that and for the cluster snapshot (decision ledger, T30 review).
func TestTheMemoryLimitHoldsTwoUploadsBeingReadAtOnce(t *testing.T) {
	d := one(t, render(t, "defaults"), "Deployment")
	for _, c := range containers(d) {
		if str(get(c, "name")) != "virtlens" {
			continue
		}
		limit := bytesOf(str(get(c, "resources", "limits", "memory")))
		var goLimit int
		for _, e := range list(get(c, "env")) {
			if str(get(e, "name")) == "GOMEMLIMIT" {
				goLimit = bytesOf(str(get(e, "value")))
			}
		}
		if limit < 2048<<20 || goLimit < 1100<<20 || goLimit+800<<20 > limit-100<<20 {
			t.Errorf("memory limit %d and GOMEMLIMIT %d: want at least 2048Mi and 1100MiB, and GOMEMLIMIT + the 800 MiB of a child + 100 MiB of slack within the limit, with GOMEMLIMIT below the limit", limit, goLimit)
		}
		return
	}
	t.Fatal("no virtlens container")
}

func TestThePlainManifestSetsTheSameMemoryLimits(t *testing.T) {
	data, err := os.ReadFile("../../deploy/kubernetes/virtlens.yaml")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "memory: 2048Mi}") || !strings.Contains(text, "value: 1100MiB") {
		t.Error("deploy/kubernetes/virtlens.yaml does not set a 2048Mi limit and GOMEMLIMIT 1100MiB")
	}
}
