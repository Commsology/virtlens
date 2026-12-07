package chart_test

import (
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	rbacv1 "k8s.io/api/rbac/v1"
	"sigs.k8s.io/yaml"

	"github.com/neil1taylor/virtlens/internal/rbacrole"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

var (
	toPVC = []string{"--set", "scheduledExport.enabled=true", "--set", "scheduledExport.pvc.claimName=reports"}
	toS3  = []string{
		"--set", "scheduledExport.enabled=true", "--set", "scheduledExport.layout=rvtools", "--set", "scheduledExport.keep=6",
		"--set", "scheduledExport.s3.url=s3://bucket/virtlens", "--set", "scheduledExport.s3.endpoint=https://s3.eu-de.cloud-object-storage.appdomain.cloud",
		"--set", "scheduledExport.s3.region=eu-de", "--set", "scheduledExport.s3.existingSecret=cos-hmac",
	}
)

func scheduled(t *testing.T, sets ...[]string) []obj {
	t.Helper()
	var extra []string
	for _, s := range sets {
		extra = append(extra, s...)
	}
	return render(t, "defaults", extra...)
}

func podSpec(cj obj) obj {
	return get(cj, "spec", "jobTemplate", "spec", "template", "spec").(obj)
}

func exportContainer(t *testing.T, cj obj) obj {
	t.Helper()
	cs := list(get(podSpec(cj), "containers"))
	if len(cs) != 1 {
		t.Fatalf("want one container, got %d", len(cs))
	}
	return cs[0].(obj)
}

func args(c obj) []string {
	var out []string
	for _, a := range list(get(c, "args")) {
		out = append(out, str(a))
	}
	return out
}

func hasArg(c obj, want string) bool {
	for _, a := range args(c) {
		if a == want {
			return true
		}
	}
	return false
}

func TestWithoutScheduledExportNothingForItIsRendered(t *testing.T) {
	docs := render(t, "defaults")
	for _, kind := range []string{"CronJob", "ClusterRole"} {
		if n := len(ofKind(docs, kind)); n != 0 {
			t.Errorf("%d %s rendered by default", n, kind)
		}
	}
	for _, sa := range ofKind(docs, "ServiceAccount") {
		if str(get(sa, "metadata", "name")) != "virtlens" {
			t.Errorf("an extra service account by default: %v", get(sa, "metadata", "name"))
		}
	}
	docs = scheduled(t, []string{"--set", "scheduledExport.createReadRole=true", "--set", "scheduledExport.enabled=false"})
	if len(ofKind(docs, "ClusterRole"))+len(ofKind(docs, "ClusterRoleBinding")) != 0 {
		t.Error("a role was created although the export is off")
	}
}

func TestTheCronJobWritesToAnExistingClaimWithItsOwnServiceAccount(t *testing.T) {
	docs := scheduled(t, toPVC, []string{"--set", "scheduledExport.schedule=15 3 * * 1"})
	cj := one(t, docs, "CronJob")
	if str(get(cj, "spec", "schedule")) != "15 3 * * 1" || str(get(cj, "spec", "concurrencyPolicy")) != "Forbid" {
		t.Errorf("%v", get(cj, "spec"))
	}
	c := exportContainer(t, cj)
	for _, want := range []string{"export", "--in-cluster", "--layout=native", "--keep=12", "--pvc-dir=/export"} {
		if !hasArg(c, want) {
			t.Errorf("args lack %q: %v", want, args(c))
		}
	}
	for _, a := range args(c) {
		if strings.HasPrefix(a, "--s3") {
			t.Errorf("an S3 flag with a claim target: %s", a)
		}
	}
	spec := podSpec(cj)
	if str(get(spec, "serviceAccountName")) != "virtlens-export" || get(spec, "automountServiceAccountToken") != true {
		t.Errorf("service account %v automount %v", get(spec, "serviceAccountName"), get(spec, "automountServiceAccountToken"))
	}
	if r := str(get(spec, "restartPolicy")); r != "Never" && r != "OnFailure" {
		t.Errorf("restartPolicy %q", r)
	}
	vols := list(get(spec, "volumes"))
	found := false
	for _, v := range vols {
		if str(get(v, "persistentVolumeClaim", "claimName")) == "reports" {
			found = true
		}
	}
	if !found {
		t.Errorf("the claim is not mounted: %v", vols)
	}
	var sa obj
	for _, s := range ofKind(docs, "ServiceAccount") {
		if str(get(s, "metadata", "name")) == "virtlens-export" {
			sa = s
		}
	}
	if sa == nil {
		t.Fatal("no virtlens-export service account")
	}
	if len(ofKind(docs, "ClusterRole"))+len(ofKind(docs, "ClusterRoleBinding"))+len(ofKind(docs, "Role"))+len(ofKind(docs, "RoleBinding")) != 0 {
		t.Error("the chart bound a role without being asked: the operator chooses the read role")
	}
}

func TestTheCronJobCarriesOnlyTheNameOfTheSecretForS3(t *testing.T) {
	docs := scheduled(t, toS3)
	c := exportContainer(t, one(t, docs, "CronJob"))
	for _, want := range []string{
		"--layout=rvtools", "--keep=6", "--s3-url=s3://bucket/virtlens", "--s3-region=eu-de",
		"--s3-endpoint=https://s3.eu-de.cloud-object-storage.appdomain.cloud", "--s3-credentials-dir=/etc/virtlens/s3",
	} {
		if !hasArg(c, want) {
			t.Errorf("args lack %q: %v", want, args(c))
		}
	}
	if hasArg(c, "--pvc-dir=/export") {
		t.Error("a claim directory with an S3 target")
	}
	spec := podSpec(one(t, docs, "CronJob"))
	found := false
	for _, v := range list(get(spec, "volumes")) {
		if str(get(v, "secret", "secretName")) == "cos-hmac" {
			found = true
		}
	}
	if !found {
		t.Errorf("the secret is not mounted: %v", get(spec, "volumes"))
	}
	for _, m := range list(get(c, "volumeMounts")) {
		if str(get(m, "mountPath")) == "/etc/virtlens/s3" && get(m, "readOnly") != true {
			t.Error("the secret is mounted writable")
		}
	}
	for _, e := range list(get(c, "env")) {
		if get(e, "value") != nil && regexp.MustCompile(`(?i)key|secret|token|password`).MatchString(str(get(e, "name"))) {
			t.Errorf("a credential-like variable holds a value: %v", e)
		}
	}
}

func TestNoCredentialAppearsInTheRenderedManifestsOrTheValues(t *testing.T) {
	sentinel := "SENTINEL-DO-NOT-RENDER"
	out, err := helm(t, append(append([]string{"template", "virtlens", chartDir, "-n", "virtlens"}, toS3...),
		"--set", "scheduledExport.s3.accessKey="+sentinel, "--set", "scheduledExport.s3.secretKey="+sentinel,
		"--set", "scheduledExport.s3.secretAccessKey="+sentinel, "--set", "scheduledExport.createReadRole=true")...)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, sentinel) {
		t.Error("a credential given as a value reached the manifests")
	}
	docs := parse(t, out)
	if n := len(ofKind(docs, "Secret")); n != 0 {
		t.Errorf("%d Secret objects rendered with scheduled export on", n)
	}
	values, _ := os.ReadFile(chartDir + "/values.yaml")
	_, block, found := strings.Cut(string(values), "\nscheduledExport:")
	if !found {
		t.Fatal("values.yaml has no scheduledExport block")
	}
	for _, line := range strings.Split(block, "\n") {
		key := strings.ToLower(strings.TrimSpace(strings.SplitN(line, ":", 2)[0]))
		if strings.HasPrefix(key, "#") || key == "existingsecret" {
			continue
		}
		if regexp.MustCompile(`access|secret|password|token|hmac|credential`).MatchString(key) {
			t.Errorf("scheduledExport in values.yaml has a key that could hold a credential: %q", key)
		}
	}
}

func TestTheCronJobPodIsHardenedAndBounded(t *testing.T) {
	for name, set := range map[string][]string{"pvc": toPVC, "s3": toS3} {
		t.Run(name, func(t *testing.T) {
			cj := one(t, scheduled(t, set), "CronJob")
			spec := podSpec(cj)
			ps := get(spec, "securityContext")
			if get(ps, "runAsNonRoot") != true || str(get(ps, "seccompProfile", "type")) != "RuntimeDefault" {
				t.Errorf("pod security %v", ps)
			}
			c := exportContainer(t, cj)
			sc := get(c, "securityContext")
			if get(sc, "readOnlyRootFilesystem") != true || get(sc, "allowPrivilegeEscalation") != false || get(sc, "runAsNonRoot") != true {
				t.Errorf("container security %v", sc)
			}
			if d := list(get(sc, "capabilities", "drop")); len(d) != 1 || d[0] != "ALL" {
				t.Errorf("capabilities %v", get(sc, "capabilities"))
			}
			if get(c, "resources", "limits", "memory") == nil || get(c, "resources", "requests", "memory") == nil {
				t.Error("no memory request and limit")
			}
			img := str(get(c, "image"))
			if !regexp.MustCompile(`:[A-Za-z0-9._-]+$`).MatchString(img) || strings.HasSuffix(img, ":latest") {
				t.Errorf("image %q is not pinned", img)
			}
			if get(cj, "spec", "suspend") == true {
				t.Error("suspended")
			}
		})
	}
}

func TestScheduledExportNeedsExactlyOneTargetAndTheSettingsThatTargetNeeds(t *testing.T) {
	enable := []string{"--set", "scheduledExport.enabled=true"}
	for name, tc := range map[string]struct {
		set  []string
		want string
	}{
		"no target":           {enable, "pvc.claimName or scheduledExport.s3"},
		"both targets":        {append(append([]string{}, toS3...), "--set", "scheduledExport.pvc.claimName=reports"), "only one"},
		"s3 without secret":   {[]string{"--set", "scheduledExport.enabled=true", "--set", "scheduledExport.s3.url=s3://b/p", "--set", "scheduledExport.s3.endpoint=https://x"}, "existingSecret"},
		"s3 without endpoint": {[]string{"--set", "scheduledExport.enabled=true", "--set", "scheduledExport.s3.url=s3://b/p", "--set", "scheduledExport.s3.existingSecret=s"}, "endpoint"},
		"bad layout":          {append(append([]string{}, toPVC...), "--set", "scheduledExport.layout=csv"), "native or rvtools"},
		"keep zero":           {append(append([]string{}, toPVC...), "--set", "scheduledExport.keep=0"), "keep"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := helm(t, append([]string{"template", "virtlens", chartDir, "-n", "virtlens"}, tc.set...)...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want a render failure naming %q, got %v", tc.want, err)
			}
		})
	}
}

func TestTheReadRoleIsCreatedOnlyWhenAskedAndHoldsExactlyWhatVirtLensReads(t *testing.T) {
	docs := scheduled(t, toPVC, []string{"--set", "scheduledExport.createReadRole=true"})
	role := one(t, docs, "ClusterRole")
	b, _ := yaml.Marshal(get(role, "rules"))
	var got []rbacv1.PolicyRule
	if err := yaml.UnmarshalStrict(b, &got); err != nil {
		t.Fatal(err)
	}
	if want := rbacrole.Rules(snapshot.Kinds()); !reflect.DeepEqual(got, want) {
		t.Errorf("the role's rules are not the kind registry's:\n got %v\nwant %v", got, want)
	}
	for _, r := range got {
		verbs := append([]string(nil), r.Verbs...)
		sort.Strings(verbs)
		if strings.Join(verbs, ",") != "get,list,watch" {
			t.Errorf("verbs %v", r.Verbs)
		}
	}
	rb := one(t, docs, "ClusterRoleBinding")
	if str(get(rb, "roleRef", "name")) != str(get(role, "metadata", "name")) || str(get(rb, "roleRef", "kind")) != "ClusterRole" {
		t.Errorf("roleRef %v", get(rb, "roleRef"))
	}
	subjects := list(get(rb, "subjects"))
	if len(subjects) != 1 || str(get(subjects[0], "name")) != "virtlens-export" || str(get(subjects[0], "namespace")) != "virtlens" || str(get(subjects[0], "kind")) != "ServiceAccount" {
		t.Errorf("subjects %v", subjects)
	}
	for _, o := range []obj{role, rb} {
		if !strings.Contains(str(get(o, "metadata", "name")), "virtlens") {
			t.Errorf("%v has no virtlens in its name", get(o, "metadata", "name"))
		}
	}
	if !strings.Contains(str(get(role, "metadata", "name")), "-virtlens-") && !strings.Contains(str(get(role, "metadata", "name")), "virtlens-virtlens") {
		t.Errorf("a cluster role name that does not carry the namespace could collide: %v", get(role, "metadata", "name"))
	}
}

func TestTheChartsRoleRulesAreTheGeneratedOnes(t *testing.T) {
	b, err := os.ReadFile(chartDir + "/files/report-role-rules.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var got []rbacv1.PolicyRule
	if err := yaml.UnmarshalStrict(b, &got); err != nil {
		t.Fatal(err)
	}
	if want := rbacrole.Rules(snapshot.Kinds()); !reflect.DeepEqual(got, want) {
		t.Fatal("deploy/helm/virtlens/files/report-role-rules.yaml is out of step with the kind registry; regenerate it: go run ./cmd/virtlens rbac --rules-only > deploy/helm/virtlens/files/report-role-rules.yaml")
	}
}

func TestHelmLintPassesWithScheduledExportOn(t *testing.T) {
	for name, set := range map[string][]string{"pvc": toPVC, "s3": toS3, "role": append(append([]string{}, toPVC...), "--set", "scheduledExport.createReadRole=true")} {
		t.Run(name, func(t *testing.T) {
			if _, err := helm(t, append([]string{"lint", chartDir, "--strict"}, set...)...); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestChartREADMEExplainsTheReadRole(t *testing.T) {
	b, err := os.ReadFile(chartDir + "/README.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"createReadRole", "virtlens rbac", "least privilege", "existingSecret", "get, list and watch"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("the chart README does not mention %q", want)
		}
	}
}

func TestArgumentsWithSpaceAndHashSurviveIntact(t *testing.T) {
	set := append(append([]string{}, toS3...), "--set-string", "scheduledExport.s3.url=s3://bucket/a #b", "--set-string", "scheduledExport.s3.region=eu de #x")
	c := exportContainer(t, one(t, scheduled(t, set), "CronJob"))
	for _, want := range []string{"--s3-url=s3://bucket/a #b", "--s3-region=eu de #x"} {
		if !hasArg(c, want) {
			t.Errorf("lost %q: %v", want, args(c))
		}
	}
}

func TestFsGroupIsSetOnlyWhenAsked(t *testing.T) {
	spec := podSpec(one(t, scheduled(t, toPVC), "CronJob"))
	if get(spec, "securityContext", "fsGroup") != nil {
		t.Error("fsGroup set by default")
	}
	spec = podSpec(one(t, scheduled(t, toPVC, []string{"--set", "scheduledExport.fsGroup=1001"}), "CronJob"))
	if v, _ := get(spec, "securityContext", "fsGroup").(float64); v != 1001 {
		t.Errorf("fsGroup %v", get(spec, "securityContext"))
	}
}

func TestTwoReleasesDoNotShareNames(t *testing.T) {
	var names [2]map[string]bool
	for i, release := range []string{"alpha", "beta"} {
		out, err := helm(t, append([]string{"template", release, chartDir, "-n", "virtlens"}, append(append([]string{}, toPVC...), "--set", "scheduledExport.createReadRole=true")...)...)
		if err != nil {
			t.Fatal(err)
		}
		names[i] = map[string]bool{}
		for _, d := range parse(t, out) {
			k := str(d["kind"])
			if k == "ServiceAccount" || k == "CronJob" || k == "ClusterRole" || k == "ClusterRoleBinding" {
				n := k + "/" + str(get(d, "metadata", "name"))
				if !strings.Contains(n, release) && (k != "ServiceAccount" || !strings.HasSuffix(n, "/virtlens")) {
					t.Errorf("%s does not carry the release name", n)
				}
				names[i][n] = true
			}
		}
	}
	for n := range names[0] {
		// The VirtLens service account itself is not new in this ticket.
		if names[1][n] && n != "ServiceAccount/virtlens" {
			t.Errorf("%s collides between releases", n)
		}
	}
}

func TestChartREADMEExplainsVersionedBucketsAndFsGroup(t *testing.T) {
	b, _ := os.ReadFile(chartDir + "/README.md")
	for _, want := range []string{"delete marker", "fsGroup"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("the chart README does not mention %q", want)
		}
	}
}

func TestTheCronJobSoftMemoryLimitIsBelowItsOwnMemoryLimit(t *testing.T) {
	c := exportContainer(t, one(t, scheduled(t, toPVC), "CronJob"))
	var lim string
	for _, e := range list(get(c, "env")) {
		if str(get(e, "name")) == "GOMEMLIMIT" {
			lim = str(get(e, "value"))
		}
	}
	limit := bytesOf(str(get(c, "resources", "limits", "memory")))
	if g := bytesOf(lim); g <= 0 || limit <= 0 || g >= limit {
		t.Errorf("GOMEMLIMIT %q must be a size below the job's memory limit %v: the web server's larger limit was shared with it", lim, get(c, "resources", "limits", "memory"))
	}
}
