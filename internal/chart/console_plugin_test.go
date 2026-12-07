package chart_test

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The console plugin (T42) is a second set of objects, so these tests render it
// on their own: the older tests assume one Deployment and one ServiceAccount.

var pluginOn = []string{"--set", "consolePlugin.enabled=true"}

// registerOn asks for the hook Jobs that edit the console operator's plugin list. The chart does
// not do it unless the installer asks.
var registerOn = []string{"--set", "consolePlugin.registerWithConsole=true"}

func renderPlugin(t *testing.T, extra ...string) []obj {
	t.Helper()
	return render(t, "defaults", append(append([]string{}, pluginOn...), extra...)...)
}

func named(t *testing.T, docs []obj, kind, name string) obj {
	t.Helper()
	for _, d := range ofKind(docs, kind) {
		if str(get(d, "metadata", "name")) == name {
			return d
		}
	}
	t.Fatalf("no %s named %s", kind, name)
	return nil
}

func TestTheConsolePluginIsOffByDefaultAndTheDefaultRenderHasNoPartOfIt(t *testing.T) {
	for _, set := range []string{"defaults", "standalone"} {
		docs := render(t, set)
		if got := ofKind(docs, "ConsolePlugin"); len(got) != 0 {
			t.Errorf("%s: a ConsolePlugin is rendered without consolePlugin.enabled", set)
		}
		for _, d := range docs {
			if strings.Contains(str(get(d, "metadata", "name")), "console-plugin") || strings.Contains(str(get(d, "metadata", "name")), "console-api") {
				t.Errorf("%s: %s %v belongs to the console plugin", set, d["kind"], get(d, "metadata", "name"))
			}
		}
		if len(ofKind(docs, "Job")) != 0 {
			t.Errorf("%s: a Job is rendered", set)
		}
	}
}

func TestEnablingThePluginCreatesTheConsolePluginWithAUserTokenProxyToItsOwnService(t *testing.T) {
	docs := renderPlugin(t)
	cp := one(t, docs, "ConsolePlugin")
	if str(get(cp, "metadata", "name")) != "virtlens" {
		t.Errorf("the ConsolePlugin is named %v; the plugin's bundle is built for the name virtlens", get(cp, "metadata", "name"))
	}
	if str(get(cp, "apiVersion")) != "console.openshift.io/v1" {
		t.Errorf("apiVersion %v", get(cp, "apiVersion"))
	}
	svc := get(cp, "spec", "backend", "service")
	if str(get(svc, "name")) != "virtlens-console-plugin" || str(get(svc, "namespace")) != "virtlens" || str(get(svc, "basePath")) != "/" {
		t.Errorf("backend service %v", svc)
	}
	if str(get(cp, "spec", "i18n", "loadType")) != "Preload" {
		t.Error("the messages are not preloaded")
	}
	proxies := list(get(cp, "spec", "proxy"))
	if len(proxies) != 1 {
		t.Fatalf("%d proxies, want one", len(proxies))
	}
	p := proxies[0]
	if str(get(p, "alias")) != "backend" {
		t.Errorf("alias %v: the bundle calls /api/proxy/plugin/virtlens/backend", get(p, "alias"))
	}
	if str(get(p, "authorization")) != "UserToken" {
		t.Errorf("authorization %v, want UserToken", get(p, "authorization"))
	}
	e := get(p, "endpoint")
	if str(get(e, "type")) != "Service" || str(get(e, "service", "name")) != "virtlens-console-plugin" || str(get(e, "service", "namespace")) != "virtlens" {
		t.Errorf("endpoint %v", e)
	}
	if get(e, "service", "port") != get(svc, "port") {
		t.Errorf("the proxy port %v differs from the plugin port %v", get(e, "service", "port"), get(svc, "port"))
	}
}

func TestThePluginPodServesTLSFromTheServingCertAndIsLockedDown(t *testing.T) {
	docs := renderPlugin(t)
	d := named(t, docs, "Deployment", "virtlens-console-plugin")
	checkHardening(t, []obj{d})
	svc := named(t, docs, "Service", "virtlens-console-plugin")
	secret := str(get(svc, "metadata", "annotations", "service.beta.openshift.io/serving-cert-secret-name"))
	if secret == "" {
		t.Fatal("the Service does not ask for a serving certificate")
	}
	found := false
	for _, v := range list(get(d, "spec", "template", "spec", "volumes")) {
		if str(get(v, "secret", "secretName")) == secret {
			found = true
		}
	}
	if !found {
		t.Errorf("the pod does not mount the secret %s", secret)
	}
	c := containers(d)[0]
	img := str(get(c, "image"))
	if !strings.HasPrefix(img, "ghcr.io/neil1taylor/virtlens-console-plugin:") || strings.HasSuffix(img, ":latest") {
		t.Errorf("image %q", img)
	}
	for _, side := range []string{"requests", "limits"} {
		for _, r := range []string{"cpu", "memory"} {
			if str(get(c, "resources", side, r)) == "" {
				t.Errorf("no %s %s", side, r)
			}
		}
	}
	if len(list(get(svc, "spec", "ports"))) != 1 {
		t.Error("the plugin Service has more than one port")
	}
}

func nginxConf(t *testing.T, docs []obj) string {
	t.Helper()
	cm := named(t, docs, "ConfigMap", "virtlens-console-plugin")
	return str(get(cm, "data", "nginx.conf"))
}

func TestTheProxyInsideThePluginPodForwardsOnlyReadsOfTheAPIAndTheCallersOwnHeader(t *testing.T) {
	conf := nginxConf(t, renderPlugin(t))
	for _, want := range []string{
		"proxy_pass http://virtlens-console-api.virtlens.svc:8080",
		"limit_except GET",
		`proxy_set_header X-Forwarded-Access-Token ""`,
		`proxy_set_header Cookie ""`,
		`proxy_set_header X-Forwarded-For ""`,
		"proxy_hide_header Set-Cookie",
		"location /api/ {",
	} {
		if !strings.Contains(conf, want) {
			t.Errorf("nginx.conf lacks %q:\n%s", want, conf)
		}
	}
	if strings.Contains(conf, "/mcp") {
		t.Error("nginx.conf forwards the MCP endpoint")
	}
	// Only the manual's location may touch it, and only to clear it (the next test); a value would replace the user's own.
	for _, m := range regexp.MustCompile(`(?i)proxy_set_header\s+Authorization\s+([^;]*);`).FindAllStringSubmatch(conf, -1) {
		if strings.TrimSpace(m[1]) != `""` {
			t.Errorf("nginx.conf sets the Authorization header to %s: the console's proxy sets it, and the plugin pod must pass it on unchanged", m[1])
		}
	}
	if !strings.Contains(conf, "ssl_certificate /var/cert/tls.crt") {
		t.Error("nginx.conf does not serve TLS from the serving certificate")
	}
}

// allowedPath is the regular expression of the one nginx location that forwards to the
// back end, read back out of the generated configuration.
func allowedPath(t *testing.T) *regexp.Regexp {
	t.Helper()
	m := regexp.MustCompile(`(?m)^\s*location ~ (\S+) \{`).FindStringSubmatch(nginxConf(t, renderPlugin(t)))
	if m == nil {
		t.Fatal("nginx.conf has no location with a path pattern for the API")
	}
	return regexp.MustCompile(m[1])
}

func TestOnlyTheRoutesThePluginNeedsAreForwardedToTheBackEnd(t *testing.T) {
	re := allowedPath(t)
	for _, p := range []string{
		"/api/v1/tables", "/api/v1/tables/vms", "/api/v1/tables/netPolicies", "/api/v1/status", "/api/v1/health", "/api/v1/dashboard",
		"/api/v1/reports/capacity", "/api/v1/vms/prod/web-01", "/api/v1/vms/prod/web-01/findings", "/api/v1/vms/prod/web-01/activity",
		"/api/v1/vms/prod/web-01/guest", "/api/v1/vms/prod/web-01/metrics",
		// T44: the list of reports, a table as CSV and the workbook.
		"/api/v1/reports", "/api/v1/tables/vms.csv", "/api/v1/tables/netPolicies.csv", "/api/v1/export.xlsx",
		// #228: the report export (HTML, JSON, Ansible, PDF), the diagnostics bundles, search and the check of a saved view.
		"/api/v1/export", "/api/v1/vms/prod/web-01/diagnostics", "/api/v1/nodes/node-1/diagnostics", "/api/v1/search", "/api/v1/views/check",
	} {
		if !re.MatchString(p) {
			t.Errorf("%s is not forwarded; the plugin needs it", p)
		}
	}
	for _, p := range []string{
		"/api/v1/refresh", "/api/v1/session", "/api/v1/topology/vm", "/api/v1/tables/../export.xlsx",
		// #228: the new routes are forwarded exactly and no further.
		"/api/v1/export/x", "/api/v1/exports", "/api/v1/vms/prod/web-01/diagnostics/x", "/api/v1/nodes/node-1/diagnostics/x", "/api/v1/nodes//diagnostics",
		"/api/v1/search/x", "/api/v1/searches", "/api/v1/views", "/api/v1/views/check/x", "/api/v1/views/other",
		"/api/v1/tables/", "/api/v1/vms/prod", "/api/v1/vms/prod/web-01/other", "/mcp", "/api/v1/tablesx", "/api/v1/tables/a/b",
		"/api/v1/", "/api/v1/migration-check", "/api/v1/workbook-diff",
		// T44: only the two export routes the plugin uses, and only exactly.
		"/api/v1/tables/vms.csv/x", "/api/v1/tables/.csv", "/api/v1/tables/vms.csv.bak", "/api/v1/tables/vms.xlsx", "/api/v1/tables/a/b.csv",
		"/api/v1/export.xlsx/x", "/api/v1/export.xls", "/api/v1/export.xlsx.bak", "/api/v1/reports/", "/api/v1/reports/a/b",
	} {
		if re.MatchString(p) {
			t.Errorf("%s is forwarded to the back end; the plugin does not need it yet", p)
		}
	}
}

// The VM and node tabs (T43) read these routes and no others. The table pages, the health list
// and the drain report were already forwarded for the inventory page; the tabs add no route, so
// the list is the one in the chart and this test names each path a tab asks for.
func TestTheVMAndNodeTabsReadOnlyRoutesThePodForwards(t *testing.T) {
	re := allowedPath(t)
	for _, p := range []string{
		"/api/v1/vms/prod/web-01/findings", "/api/v1/vms/prod/web-01/activity", "/api/v1/vms/prod/web-01/metrics", "/api/v1/vms/prod/web-01/guest",
		"/api/v1/nodes/node-1/findings", "/api/v1/health", "/api/v1/reports/drain", "/api/v1/tables", "/api/v1/tables/drain", "/api/v1/tables/drainVMs", "/api/v1/tables/vms",
		// #228: each tab also offers its diagnostics bundle.
		"/api/v1/vms/prod/web-01/diagnostics", "/api/v1/nodes/node-1/diagnostics",
	} {
		if !re.MatchString(p) {
			t.Errorf("%s is not forwarded; a tab needs it", p)
		}
	}
	for _, p := range []string{
		"/api/v1/nodes/node-1", "/api/v1/nodes/node-1/findings/extra", "/api/v1/nodes/findings", "/api/v1/nodes/node-1/other",
		"/api/v1/vms/prod/web-01/guest/extra", "/api/v1/health/node",
		"/api/v1/reports/drain/extra", "/api/v1/topology/vm",
	} {
		if re.MatchString(p) {
			t.Errorf("%s is forwarded to the back end; no tab uses it", p)
		}
	}
}

func TestThePluginPodRestartsWhenItsNginxConfigurationChanges(t *testing.T) {
	annotation := func(extra ...string) string {
		d := named(t, renderPlugin(t, extra...), "Deployment", "virtlens-console-plugin")
		return str(get(d, "spec", "template", "metadata", "annotations", "checksum/nginx-conf"))
	}
	a, b := annotation(), annotation("--set", "consolePlugin.port=9444")
	if a == "" || b == "" {
		t.Fatal("the Deployment has no checksum/nginx-conf annotation")
	}
	if a == b {
		t.Error("a changed nginx.conf leaves the annotation as it was, so the pod would not restart")
	}
	if annotation() != a {
		t.Error("the annotation changes between two renders of the same values")
	}
}

var routeOn = []string{"--set", "route.enabled=true", "--set", "route.host=virtlens.apps.example.com"}

// policyFor renders the chart with the console plugin and the route set as asked and returns the policy that
// guards the back end, or nil when none is rendered.
func policyFor(t *testing.T, plugin, route bool, extra ...string) obj {
	t.Helper()
	args := append([]string{}, extra...)
	if plugin {
		args = append(args, pluginOn...)
	}
	if route {
		args = append(args, routeOn...)
	}
	for _, d := range ofKind(render(t, "defaults", args...), "NetworkPolicy") {
		if str(get(d, "metadata", "name")) == "virtlens-console-api" {
			return d
		}
	}
	return nil
}

func TestTheNetworkPolicyIsOnByDefaultWithThePluginAndAdmitsOnlyThePluginPodAndTheRouter(t *testing.T) {
	cases := []struct {
		name          string
		plugin, route bool
		wantPolicy    bool
	}{
		{"plugin only", true, false, true},
		{"plugin and route", true, true, true},
		// Without the plugin the back end listens on loopback only, so there is nothing to guard.
		{"route only", false, true, false},
		{"neither", false, false, false},
	}
	for _, c := range cases {
		np := policyFor(t, c.plugin, c.route)
		if (np != nil) != c.wantPolicy {
			t.Errorf("%s: policy rendered %v, want %v", c.name, np != nil, c.wantPolicy)
			continue
		}
		if np == nil {
			continue
		}
		var args []string
		if c.plugin {
			args = append(args, pluginOn...)
		}
		if c.route {
			args = append(args, routeOn...)
		}
		docs := render(t, "defaults", args...)
		dep := named(t, docs, "Deployment", "virtlens")
		if fmt.Sprint(get(np, "spec", "podSelector", "matchLabels")) != fmt.Sprint(get(dep, "spec", "selector", "matchLabels")) {
			t.Errorf("%s: the policy selects %v, not the back end's pods", c.name, get(np, "spec", "podSelector"))
		}
		plug := named(t, docs, "Deployment", "virtlens-console-plugin")
		if str(get(plug, "spec", "template", "metadata", "labels", "app.kubernetes.io/name")) != "virtlens-console-plugin" {
			t.Fatalf("%s: the plugin pod's labels changed: %v", c.name, get(plug, "spec", "template", "metadata", "labels"))
		}
		if types := strings.Join(strs(get(np, "spec", "policyTypes")), ","); types != "Ingress" {
			t.Errorf("%s: policyTypes %s, egress is not limited by this policy", c.name, types)
		}
		rules := list(get(np, "spec", "ingress"))
		want := 1
		if c.route {
			want = 2
		}
		if len(rules) != want {
			t.Fatalf("%s: %d ingress rules, want %d", c.name, len(rules), want)
		}
		from := list(get(rules[0], "from"))
		if len(from) != 1 || str(get(from[0], "podSelector", "matchLabels", "app.kubernetes.io/name")) != "virtlens-console-plugin" ||
			str(get(from[0], "podSelector", "matchLabels", "app.kubernetes.io/instance")) != str(get(plug, "spec", "template", "metadata", "labels", "app.kubernetes.io/instance")) {
			t.Errorf("%s: the first rule admits %v, not the plugin pod of this release", c.name, from)
		}
		if p := list(get(rules[0], "ports")); len(p) != 1 || get(p[0], "port") != float64(8080) {
			t.Errorf("%s: ports %v", c.name, p)
		}
		if c.route {
			router := rules[1]
			if str(get(list(get(router, "from"))[0], "namespaceSelector", "matchLabels", "network.openshift.io/policy-group")) != "ingress" {
				t.Errorf("%s: the second rule admits %v, not the ingress controller's namespaces", c.name, get(router, "from"))
			}
			if p := list(get(router, "ports")); len(p) != 1 || get(p[0], "port") != float64(8443) {
				t.Errorf("%s: router ports %v", c.name, p)
			}
			proxy := false
			for _, ct := range list(get(dep, "spec", "template", "spec", "containers")) {
				if str(get(ct, "name")) == "oauth-proxy" {
					proxy = true
				}
			}
			if !proxy {
				t.Errorf("%s: the router rule admits port 8443 but the pod has no sign-in proxy", c.name)
			}
		}
	}
}

// notesFor returns the install notes the chart prints, which helm template leaves out.
func notesFor(t *testing.T, extra ...string) string {
	t.Helper()
	out, err := helm(t, append([]string{"install", "virtlens", chartDir, "-n", "virtlens", "--dry-run=client"}, extra...)...)
	if err != nil {
		t.Fatal(err)
	}
	_, notes, _ := strings.Cut(out, "NOTES:")
	return notes
}

// The policy is on by default since the plugin was first released without it, so an upgrade can block a caller that
// worked before, such as Prometheus scraping the back end.
func TestTheInstallNotesWarnThatTheNetworkPolicyNowLimitsPort8080(t *testing.T) {
	const line = "A NetworkPolicy now allows port 8080 only from the plugin pod; add a rule for Prometheus or any other caller"
	if n := notesFor(t, pluginOn...); !strings.Contains(n, line) {
		t.Errorf("the notes do not warn about the policy with the plugin on:\n%s", n)
	}
	if n := notesFor(t, append([]string{"--set", "consolePlugin.networkPolicy.enabled=false"}, pluginOn...)...); strings.Contains(n, line) {
		t.Error("the notes warn about a policy that is not rendered")
	}
	if n := notesFor(t); strings.Contains(n, line) {
		t.Error("the notes warn about a policy without the plugin")
	}
}

// A hook object stays when its Job fails, so no page may say it exists only while the Job runs without saying so.
func TestNoPageSaysTheRegistrationAccountExistsOnlyWhileAJobRunsWithoutSayingAFailedJobLeavesIt(t *testing.T) {
	for _, f := range []string{"deploy/helm/virtlens/README.md", "deploy/helm/virtlens/values.yaml", "deploy/helm/virtlens/templates/console-plugin-register.yaml", "docs/manual/console-plugin.md", "docs/manual/chart-permissions.md"} {
		b, err := os.ReadFile("../../" + f)
		if err != nil {
			t.Fatal(err)
		}
		for _, para := range regexp.MustCompile(`\n\s*\n`).Split(string(b), -1) {
			if strings.Contains(para, "while a Job runs") && !strings.Contains(para, "a failed Job leaves") && !strings.Contains(para, "Job fails") && !strings.Contains(para, "Job that fails") {
				t.Errorf("%s: %.80q says the objects exist while a Job runs and not that a failed Job leaves them", f, para)
			}
		}
	}
}

func TestTheNetworkPolicyCanBeTurnedOffAndIsNotRenderedWithoutThePlugin(t *testing.T) {
	if np := policyFor(t, true, false, "--set", "consolePlugin.networkPolicy.enabled=false"); np != nil {
		t.Error("the policy is rendered although consolePlugin.networkPolicy.enabled=false")
	}
	if np := policyFor(t, false, false, "--set", "consolePlugin.networkPolicy.enabled=true"); np != nil {
		t.Error("the policy is rendered without the plugin")
	}
}

func TestTheBackEndIsReachableByThePluginPodWhateverTheRouteSetting(t *testing.T) {
	for _, extra := range [][]string{nil, {"--set", "route.enabled=true", "--set", "route.host=virtlens.apps.example.com"}} {
		docs := renderPlugin(t, extra...)
		a := argsOf2(t, docs, "virtlens")
		if !strings.Contains(a, "--bind=0.0.0.0") {
			t.Errorf("with %v the back end args %q do not listen on the pod network", extra, a)
		}
		api := named(t, docs, "Service", "virtlens-console-api")
		sel := get(api, "spec", "selector")
		dep := named(t, docs, "Deployment", "virtlens")
		want := get(dep, "spec", "selector", "matchLabels")
		if strings.TrimSpace(strings.Join(strs([]any{sel}), "")) != strings.TrimSpace(strings.Join(strs([]any{want}), "")) {
			t.Errorf("the API Service selects %v, not the back end's pods %v", sel, want)
		}
		ports := list(get(api, "spec", "ports"))
		if len(ports) != 1 || get(ports[0], "port") != float64(8080) || get(ports[0], "targetPort") != float64(8080) {
			t.Errorf("API Service ports %v", ports)
		}
	}
}

func argsOf2(t *testing.T, docs []obj, name string) string {
	t.Helper()
	for _, c := range containers(named(t, docs, "Deployment", "virtlens")) {
		if str(get(c, "name")) == name {
			return " " + strings.Join(strs(get(c, "args")), " ") + " "
		}
	}
	t.Fatalf("no container %s", name)
	return ""
}

func TestWithTheRouteOnAndNoPluginTheBackEndStillListensOnLoopbackOnly(t *testing.T) {
	docs := render(t, "standalone")
	if a := argsOf(t, docs, "virtlens"); !strings.Contains(a, "--bind=127.0.0.1") {
		t.Errorf("args %q", a)
	}
}

func TestAskingForRegistrationAddsItToTheConsolesPluginListWithAJobThatTouchesOnlyItsOwnName(t *testing.T) {
	docs := renderPlugin(t, registerOn...)
	role := named(t, docs, "ClusterRole", "virtlens-virtlens-console-plugin-register")
	rules := list(get(role, "rules"))
	if len(rules) != 1 {
		t.Fatalf("the register role has %d rules, want one", len(rules))
	}
	r := rules[0]
	if got := strs(get(r, "resources")); len(got) != 1 || got[0] != "consoles" {
		t.Errorf("resources %v", got)
	}
	if got := strs(get(r, "apiGroups")); len(got) != 1 || got[0] != "operator.openshift.io" {
		t.Errorf("apiGroups %v", got)
	}
	if got := strs(get(r, "resourceNames")); len(got) != 1 || got[0] != "cluster" {
		t.Errorf("resourceNames %v", got)
	}
	verbs := strings.Join(strs(get(r, "verbs")), ",")
	if verbs != "get,patch" {
		t.Errorf("verbs %s, want get,patch", verbs)
	}
	reg := named(t, docs, "Job", "virtlens-console-plugin-register")
	unreg := named(t, docs, "Job", "virtlens-console-plugin-unregister")
	if h := str(get(reg, "metadata", "annotations", "helm.sh/hook")); h != "post-install,post-upgrade" {
		t.Errorf("register hook %q", h)
	}
	if h := str(get(unreg, "metadata", "annotations", "helm.sh/hook")); h != "pre-delete" {
		t.Errorf("unregister hook %q", h)
	}
	for _, j := range []obj{reg, unreg} {
		spec := get(j, "spec", "template", "spec")
		if get(spec, "securityContext", "runAsNonRoot") != true {
			t.Error("a job pod may run as root")
		}
		c := list(get(spec, "containers"))[0]
		img := str(get(c, "image"))
		if !strings.Contains(img, "ose-cli-rhel9:v4.21@sha256:") {
			t.Errorf("job image %q is not pinned by digest", img)
		}
		if get(c, "securityContext", "allowPrivilegeEscalation") != false || get(c, "securityContext", "readOnlyRootFilesystem") != true {
			t.Error("a job container is not locked down")
		}
	}
	script := func(j obj) string {
		c := list(get(j, "spec", "template", "spec", "containers"))[0]
		return strings.Join(strs(get(c, "command")), "\n") + strings.Join(strs(get(c, "args")), "\n")
	}
	if s := script(reg); !strings.Contains(s, `"op":"add"`) || !strings.Contains(s, "/spec/plugins/-") || strings.Contains(s, "--type=merge") || strings.Contains(s, `"op":"replace"`) {
		t.Errorf("the register script must add its own name to the list and never replace the list:\n%s", s)
	}
	if s := script(unreg); !strings.Contains(s, `"op":"test"`) || !strings.Contains(s, `"op":"remove"`) || strings.Contains(s, "--type=merge") {
		t.Errorf("the unregister script must remove only its own entry, guarded by a test of it:\n%s", s)
	}
	for _, j := range []obj{reg, unreg} {
		if !strings.Contains(script(j), "virtlens") {
			t.Error("a job does not name the plugin")
		}
	}
}

// The ServiceAccount, ClusterRole and ClusterRoleBinding may patch the cluster's Console object, so they exist only
// while a registration or removal Job runs: Helm creates them before the Job and deletes them when the Job succeeds.
func TestTheRegistrationAccountAndItsRightsExistOnlyWhileAJobRuns(t *testing.T) {
	docs := renderPlugin(t, registerOn...)
	const name = "virtlens-virtlens-console-plugin-register"
	objs := map[string]obj{
		"ServiceAccount":     named(t, docs, "ServiceAccount", name),
		"ClusterRole":        named(t, docs, "ClusterRole", name),
		"ClusterRoleBinding": named(t, docs, "ClusterRoleBinding", name),
	}
	job := named(t, docs, "Job", "virtlens-console-plugin-register")
	jobWeight := fmt.Sprint(get(job, "metadata", "annotations", "helm.sh/hook-weight"))
	if jobWeight != "<nil>" && jobWeight != "0" {
		t.Errorf("the register Job has hook weight %s; the account must come before it", jobWeight)
	}
	for kind, o := range objs {
		hooks := strings.Split(str(get(o, "metadata", "annotations", "helm.sh/hook")), ",")
		if strings.Join(hooks, ",") != "post-install,post-upgrade,pre-delete" {
			t.Errorf("%s: hook %v, want it to exist for the register Job (post-install, post-upgrade) and the removal Job (pre-delete)", kind, hooks)
		}
		pol := str(get(o, "metadata", "annotations", "helm.sh/hook-delete-policy"))
		for _, want := range []string{"hook-succeeded", "before-hook-creation"} {
			if !strings.Contains(pol, want) {
				t.Errorf("%s: hook-delete-policy %q lacks %s", kind, pol, want)
			}
		}
		w, err := strconv.Atoi(str(get(o, "metadata", "annotations", "helm.sh/hook-weight")))
		if err != nil || w >= 0 {
			t.Errorf("%s: hook-weight %q must be a negative number so it is created before the Jobs", kind, get(o, "metadata", "annotations", "helm.sh/hook-weight"))
		}
	}
	rules := list(get(objs["ClusterRole"], "rules"))
	if len(rules) != 1 || strings.Join(strs(get(rules[0], "resourceNames")), ",") != "cluster" || strings.Join(strs(get(rules[0], "resources")), ",") != "consoles" {
		t.Errorf("the role is not narrowed to the one Console object named cluster: %v", rules)
	}
	crb := objs["ClusterRoleBinding"]
	subj := list(get(crb, "subjects"))
	if len(subj) != 1 || str(get(subj[0], "name")) != name || str(get(crb, "roleRef", "name")) != name {
		t.Errorf("the binding does not tie the account to the role: %v", crb)
	}
	for _, j := range []string{"virtlens-console-plugin-register", "virtlens-console-plugin-unregister"} {
		sa := str(get(named(t, docs, "Job", j), "spec", "template", "spec", "serviceAccountName"))
		if sa != name {
			t.Errorf("%s runs as %q, not the hook account", j, sa)
		}
	}
}

func TestTheConsoleOperatorIsLeftAloneUnlessTheInstallerAsksByName(t *testing.T) {
	for name, extra := range map[string][]string{"by default": nil, "when the value is false": {"--set", "consolePlugin.registerWithConsole=false"}} {
		docs := renderPlugin(t, extra...)
		if len(ofKind(docs, "ConsolePlugin")) != 1 {
			t.Errorf("%s: the ConsolePlugin must still be created", name)
		}
		for _, kind := range []string{"Job", "ClusterRole", "ClusterRoleBinding"} {
			if got := ofKind(docs, kind); len(got) != 0 {
				t.Errorf("%s: %d %s rendered although consolePlugin.registerWithConsole is not true", name, len(got), kind)
			}
		}
		for _, d := range ofKind(docs, "ServiceAccount") {
			if strings.Contains(str(get(d, "metadata", "name")), "register") {
				t.Errorf("%s: a register service account is rendered", name)
			}
		}
	}
	notes := strings.Join(noteLines(t), "\n")
	for _, want := range []string{"if .Values.consolePlugin.registerWithConsole", "oc patch consoles.operator.openshift.io cluster", `"value":"virtlens"`} {
		if !strings.Contains(notes, want) {
			t.Errorf("NOTES.txt lacks %q", want)
		}
	}
}

func TestTheRegistrationJobsAreShortLivedPinnedAndMayReachOnlyTheAPI(t *testing.T) {
	docs := renderPlugin(t, registerOn...)
	for _, name := range []string{"virtlens-console-plugin-register", "virtlens-console-plugin-unregister"} {
		j := named(t, docs, "Job", name)
		if ttl := get(j, "spec", "ttlSecondsAfterFinished"); ttl == nil || ttl.(float64) <= 0 || ttl.(float64) > 3600 {
			t.Errorf("%s: ttlSecondsAfterFinished is %v", name, ttl)
		}
		img := str(get(list(get(j, "spec", "template", "spec", "containers"))[0], "image"))
		if !regexp.MustCompile(`:v4\.21@sha256:[0-9a-f]{64}$`).MatchString(img) {
			t.Errorf("%s: image %q is not pinned by tag and digest", name, img)
		}
		if str(get(j, "spec", "template", "metadata", "labels", "app.kubernetes.io/component")) != "console-plugin-register" {
			t.Errorf("%s: the pod does not carry the component label the network policy selects", name)
		}
	}
	np := named(t, docs, "NetworkPolicy", "virtlens-virtlens-console-plugin-register")
	if str(get(np, "spec", "podSelector", "matchLabels", "app.kubernetes.io/component")) != "console-plugin-register" {
		t.Errorf("the network policy selects %v", get(np, "spec", "podSelector"))
	}
	if types := strings.Join(strs(get(np, "spec", "policyTypes")), ","); types != "Ingress,Egress" {
		t.Errorf("policyTypes %s", types)
	}
	if len(list(get(np, "spec", "ingress"))) != 0 {
		t.Error("the Jobs accept connections")
	}
	ports := map[string]bool{}
	for _, rule := range list(get(np, "spec", "egress")) {
		if len(list(get(rule, "ports"))) == 0 {
			t.Errorf("an egress rule with no ports allows everything: %v", rule)
		}
		for _, p := range list(get(rule, "ports")) {
			ports[fmt.Sprintf("%v/%v", str(get(p, "protocol")), get(p, "port"))] = true
		}
	}
	for _, want := range []string{"TCP/443", "TCP/6443"} {
		if !ports[want] {
			t.Errorf("egress does not allow the API server's port %s", want)
		}
	}
	for p := range ports {
		switch p {
		case "TCP/443", "TCP/6443", "UDP/53", "TCP/53", "UDP/5353", "TCP/5353":
		default:
			t.Errorf("egress allows %s, which is not the API or DNS", p)
		}
	}
}

func noteLines(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(chartDir + "/templates/NOTES.txt")
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(string(b), "\n")
}

func TestNothingElseInTheChartTouchesClusterWideObjectsForThePlugin(t *testing.T) {
	if got := len(ofKind(renderPlugin(t), "ClusterRole")); got != 0 {
		t.Errorf("%d cluster roles by default, want none", got)
	}
	docs := renderPlugin(t, registerOn...)
	for _, d := range docs {
		switch str(d["kind"]) {
		case "ClusterRole", "ClusterRoleBinding", "ConsolePlugin", "Job", "ServiceAccount", "Deployment", "Service", "ConfigMap", "NetworkPolicy":
		default:
			t.Errorf("an unexpected %s %v", d["kind"], get(d, "metadata", "name"))
		}
	}
	if got := len(ofKind(docs, "ClusterRole")); got != 1 {
		t.Errorf("%d cluster roles, want the one register role", got)
	}
	for _, b := range ofKind(docs, "ClusterRoleBinding") {
		for _, s := range list(b["subjects"]) {
			if str(get(s, "name")) == "virtlens" {
				if str(get(b, "roleRef", "name")) != "system:auth-delegator" {
					t.Errorf("the back end's service account is bound to %v", b["roleRef"])
				}
			}
		}
	}
}

func TestHelmLintPassesWithThePluginOn(t *testing.T) {
	for _, extra := range [][]string{pluginOn, append(append([]string{}, pluginOn...), registerOn...), append(append([]string{}, pluginOn...), "--set", "route.enabled=true", "--set", "route.host=virtlens.apps.example.com")} {
		if _, err := helm(t, append([]string{"lint", chartDir, "--strict"}, extra...)...); err != nil {
			t.Error(err)
		}
	}
}

func TestThePluginImageIsBuiltFromPinnedBasesAndRunsAsANonRootNginx(t *testing.T) {
	b, err := os.ReadFile("../../console-plugin/Containerfile")
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	froms := regexp.MustCompile(`(?m)^FROM\s+(?:--platform=\S+\s+)?(\S+)`).FindAllStringSubmatch(text, -1)
	if len(froms) != 2 {
		t.Fatalf("want a build stage and a final stage, got %d", len(froms))
	}
	for _, f := range froms {
		if base := resolveBase(text, f[1]); !strings.Contains(base, ":") || strings.HasSuffix(base, ":latest") {
			t.Errorf("base %q is not pinned", base)
		}
	}
	if last := resolveBase(text, froms[1][1]); !strings.Contains(last, "/nginx-") || !strings.Contains(last, "@sha256:") {
		t.Errorf("the final image is %q, want UBI nginx pinned by digest", last)
	}
	if !regexp.MustCompile(`(?m)^USER\s+[1-9]\d*\s*$`).MatchString(text) {
		t.Error("the image does not end on a numeric non-root USER")
	}
	if !strings.Contains(text, "npm ci") {
		t.Error("the build does not install from the lock file with npm ci")
	}
}

func TestMakeHasTheConsolePluginTargetsAndTheMainChainsRunThem(t *testing.T) {
	run := func(args ...string) string {
		out, err := exec.Command("make", append([]string{"-n", "-C", "../.."}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("make %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	for target, want := range map[string]string{
		"console-plugin-build": "console-plugin && npm run build",
		"console-plugin-test":  "console-plugin && npm test",
		"console-plugin-lint":  "console-plugin && npm run lint",
		"console-plugin-image": "console-plugin/Containerfile",
	} {
		if out := run(target, "VERSION=9.8.7"); !strings.Contains(out, want) {
			t.Errorf("make %s does not run %q:\n%s", target, want, out)
		}
	}
	if out := run("console-plugin-image", "VERSION=9.8.7"); !strings.Contains(out, "linux/amd64") || !strings.Contains(out, "linux/arm64") || !strings.Contains(out, "ghcr.io/neil1taylor/virtlens-console-plugin 9.8.7 ") {
		t.Errorf("the plugin image is not built for both architectures and tagged with the version:\n%s", out)
	}
	for chain, want := range map[string]string{"test": "npm test", "lint": "npm run lint"} {
		out := run(chain)
		if strings.Count(out, "console-plugin") < 1 || !strings.Contains(out, "cd console-plugin") || !strings.Contains(out, want) {
			t.Errorf("make %s does not run the plugin's checks:\n%s", chain, out)
		}
	}
	if out := run("vuln"); !strings.Contains(out, "cd console-plugin && npm audit") {
		t.Errorf("make vuln does not audit the plugin's packages:\n%s", out)
	}
}

// The Jobs' scripts run here against a stand-in for oc, which answers what the console
// operator's plugin list would, records the patch it is given, and can fail.
func runJobScript(t *testing.T, docs []obj, job, listJSON, names string, fail bool) (string, error) {
	t.Helper()
	c := list(get(named(t, docs, "Job", job), "spec", "template", "spec", "containers"))[0]
	script := strs(get(c, "args"))[0]
	dir := t.TempDir()
	fake := `#!/bin/bash
if [ -n "$FAKE_FAIL" ]; then echo "oc: the server is not reachable" >&2; exit 1; fi
case "$*" in
  *"jsonpath={range"*) printf '%s' "$FAKE_NAMES" ;;
  *"get consoles"*) printf '%s\n%s' "42" "$FAKE_JSON" ;;
  *"patch consoles"*) printf '%s\n' "$*" >> "$OC_LOG" ;;
  *) echo "unexpected oc call: $*" >&2; exit 9 ;;
esac
`
	if err := os.WriteFile(dir+"/oc", []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", "-c", script)
	cmd.Env = []string{"PATH=" + dir + ":/usr/bin:/bin", "FAKE_JSON=" + listJSON, "FAKE_NAMES=" + names, "OC_LOG=" + dir + "/log"}
	if fail {
		cmd.Env = append(cmd.Env, "FAKE_FAIL=1")
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		err = fmt.Errorf("%v: %s", err, out)
	}
	b, _ := os.ReadFile(dir + "/log")
	return strings.TrimSpace(string(b)), err
}

func mustRun(t *testing.T, docs []obj, job, listJSON, names string) string {
	t.Helper()
	got, err := runJobScript(t, docs, job, listJSON, names, false)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestTheRegisterJobAddsOnlyItsOwnNameAndNeverTwice(t *testing.T) {
	docs := renderPlugin(t, registerOn...)
	const job = "virtlens-console-plugin-register"
	cases := []struct{ name, json, want string }{
		{"empty list, guarded by the object's version so a list made in between is not overwritten", "", `patch consoles.operator.openshift.io cluster --type=json -p [{"op":"test","path":"/metadata/resourceVersion","value":"42"},{"op":"add","path":"/spec/plugins","value":["virtlens"]}]`},
		{"other plugins", `["kubevirt-plugin","odf-console"]`, `patch consoles.operator.openshift.io cluster --type=json -p [{"op":"add","path":"/spec/plugins/-","value":"virtlens"}]`},
		{"already there", `["a","virtlens"]`, ""},
		{"a longer name is not ours", `["virtlens-other"]`, `patch consoles.operator.openshift.io cluster --type=json -p [{"op":"add","path":"/spec/plugins/-","value":"virtlens"}]`},
	}
	for _, c := range cases {
		if got := mustRun(t, docs, job, c.json, ""); got != c.want {
			t.Errorf("%s: patch %q, want %q", c.name, got, c.want)
		}
	}
}

func TestAJobFailsWhenItCannotReadTheListSoTheHookDoesNotReportSuccess(t *testing.T) {
	docs := renderPlugin(t, registerOn...)
	for _, job := range []string{"virtlens-console-plugin-register", "virtlens-console-plugin-unregister"} {
		patch, err := runJobScript(t, docs, job, `["virtlens"]`, "virtlens\n", true)
		if err == nil {
			t.Errorf("%s exits 0 when oc cannot read the list: the hook would succeed and leave the entry", job)
		}
		if patch != "" {
			t.Errorf("%s patched after a failed read: %s", job, patch)
		}
	}
}

func TestTheUnregisterJobRemovesOnlyItsOwnEntryByPosition(t *testing.T) {
	docs := renderPlugin(t, registerOn...)
	const job = "virtlens-console-plugin-unregister"
	cases := []struct{ name, names, want string }{
		{"in the middle", "a\nvirtlens\nb\n", `patch consoles.operator.openshift.io cluster --type=json -p [{"op":"test","path":"/spec/plugins/1","value":"virtlens"},{"op":"remove","path":"/spec/plugins/1"}]`},
		{"first", "virtlens\n", `patch consoles.operator.openshift.io cluster --type=json -p [{"op":"test","path":"/spec/plugins/0","value":"virtlens"},{"op":"remove","path":"/spec/plugins/0"}]`},
		{"not in the list", "a\nb\n", ""},
		{"empty list", "", ""},
		{"a longer name is not ours", "virtlens-other\n", ""},
	}
	for _, c := range cases {
		if got := mustRun(t, docs, job, "", c.names); got != c.want {
			t.Errorf("%s: patch %q, want %q", c.name, got, c.want)
		}
	}
}

func TestThePluginCannotBeCombinedWithSeveralClusters(t *testing.T) {
	// With several clusters people sign in on VirtLens's own page and the back end takes no
	// bearer token, so the console's calls would all be refused. The plugin leaves multi-cluster out.
	_, err := helm(t, "template", "virtlens", chartDir, "-n", "virtlens", "--set", "consolePlugin.enabled=true", "--set-json", "clusters="+twoClusters)
	if err == nil || !strings.Contains(err.Error(), "consolePlugin") {
		t.Fatalf("want a refusal that names consolePlugin, got %v", err)
	}
}

// block returns the text of the nginx block that starts with header, braces included.
func block(t *testing.T, conf, header string) string {
	t.Helper()
	start := strings.Index(conf, header)
	if start < 0 {
		t.Fatalf("nginx.conf has no %q:\n%s", header, conf)
	}
	depth := 0
	for i := start; i < len(conf); i++ {
		switch conf[i] {
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				return conf[start : i+1]
			}
		}
	}
	t.Fatalf("the block %q is not closed", header)
	return ""
}

// The Help links of the plugin open the manual and read the help map through the console's proxy, which reaches
// this pod. The pod must forward the map's route and the manual's folder, reads only, and nothing else beside the
// existing API list.
func TestThePodForwardsTheHelpMapAndTheManualReadsOnly(t *testing.T) {
	if re := allowedPath(t); !re.MatchString("/api/v1/help") || re.MatchString("/api/v1/help/x") || re.MatchString("/api/v1/helpme") {
		t.Error("/api/v1/help must be forwarded, exactly")
	}
	docs := block(t, nginxConf(t, renderPlugin(t)), "location ^~ /docs/ {")
	for _, want := range []string{
		"limit_except GET", "proxy_pass http://virtlens-console-api.virtlens.svc:8080",
		`proxy_set_header X-Forwarded-Access-Token ""`, `proxy_set_header Cookie ""`, `proxy_set_header X-Forwarded-For ""`,
		"proxy_hide_header Set-Cookie",
	} {
		if !strings.Contains(docs, want) {
			t.Errorf("the manual's location lacks %q:\n%s", want, docs)
		}
	}
	if regexp.MustCompile(`proxy_pass\s+https?://[^/\s;]+/`).MatchString(docs) {
		t.Error("proxy_pass has a path, so nginx would rewrite the address of the manual")
	}
	// The manual needs no credential, so the console proxy's token for the user stops at this pod.
	if !regexp.MustCompile(`proxy_set_header\s+Authorization\s+"";`).MatchString(docs) {
		t.Errorf("the manual's location does not clear the Authorization header:\n%s", docs)
	}
}
