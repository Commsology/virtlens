package drcover_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/drcover"
)

func policy(name, validation, spec string) string {
	v := ""
	if validation != "" {
		v = fmt.Sprintf(`,"status":{"validation":%q}`, validation)
	}
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":"kasten-io"},"spec":{%s}%s}`, name, spec, v)
}

const backupAction = `"actions":[{"action":"backup"}]`

func nsLabel(ns string) string {
	return fmt.Sprintf(`"selector":{"matchLabels":{"k10.kasten.io/appNamespace":%q}},`, ns)
}

func expr(key, op string, values ...string) string {
	q := make([]string, len(values))
	for i, v := range values {
		q[i] = fmt.Sprintf("%q", v)
	}
	return fmt.Sprintf(`{"key":%q,"operator":%q,"values":[%s]}`, key, op, strings.Join(q, ","))
}

func exprs(ex ...string) string {
	return `"selector":{"matchExpressions":[` + strings.Join(ex, ",") + `]},`
}

func rp(name, ns, appName, appType string, actionAgo time.Duration, state string) string {
	typ := ""
	if appType != "" {
		typ = fmt.Sprintf(`,"k10.kasten.io/appType":%q`, appType)
	}
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":%q,"labels":{"k10.kasten.io/appName":%q,"k10.kasten.io/appNamespace":%q%s}},"status":{"state":%q,"actionTime":%q}}`,
		name, ns, appName, ns, typ, state, ago(actionAgo))
}

func kastenOf(t *testing.T, w *world) drcover.Kasten {
	t.Helper()
	return w.of(t, "prod", "web").Kasten
}

func TestKastenIsNotInstalledWhenTheClusterDoesNotServeItsPolicies(t *testing.T) {
	w := newWorld(vm("prod", "web", "")).add(idPods, podIn("kube-system", "p"))
	w.missing = []string{idPolicy, idRP}
	a := w.assess(t)
	if a.Kasten.State != drcover.ProdNotInstalled {
		t.Errorf("product %q", a.Kasten.State)
	}
	has(t, "why", a.Kasten.Why, "policies.config.kio.kasten.io", "does not serve")
	if got := kastenOf(t, w); got.State != drcover.KNotInstalled {
		t.Errorf("VM %q", got.State)
	}
}

func TestKastenIsNotKnownWhenPoliciesWereNeverCapturedOrRefusedOrAUserIsLimited(t *testing.T) {
	for name, edit := range map[string]func(*world){
		"never captured": func(w *world) { w.unread = []string{idPolicy} },
		"refused":        func(w *world) { refuse(w, idPolicy) },
		"limited":        func(w *world) { w.scope.FullRead, w.scope.Namespaces = false, []string{"prod"} },
	} {
		w := newWorld(vm("prod", "web", ""))
		edit(w)
		got := kastenOf(t, w)
		if got.State != drcover.KUnknown || got.Why == "" {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestAPolicyThatSelectsTheVMsNamespaceCoversIt(t *testing.T) {
	for name, sel := range map[string]string{
		"a label":          nsLabel("prod"),
		"an In expression": exprs(expr("k10.kasten.io/appNamespace", "In", "prod")),
		"a star pattern":   exprs(expr("k10.kasten.io/appNamespace", "In", "pr*")),
		"a pattern and an exclusion that is another namespace": exprs(expr("k10.kasten.io/appNamespace", "In", "*"), expr("k10.kasten.io/appNamespace", "NotIn", "dev")),
		"the VM by name": exprs(expr("k10.kasten.io/virtualMachineRef", "In", "prod/web")),
		"a name pattern": exprs(expr("k10.kasten.io/virtualMachineRef", "In", "prod/w*")),
	} {
		w := newWorld(vm("prod", "web", "")).add(idPolicy, policy("daily", "Success", sel+backupAction+`,"frequency":"@daily"`))
		got := kastenOf(t, w)
		if got.State != drcover.KPolicy || len(got.Policies) != 1 || got.Policies[0] != "daily" {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestAPolicyThatDoesNotSelectTheVMLeavesItWithNoPolicy(t *testing.T) {
	for name, sel := range map[string]string{
		"another namespace":         nsLabel("dev"),
		"an excluded namespace":     exprs(expr("k10.kasten.io/appNamespace", "In", "*"), expr("k10.kasten.io/appNamespace", "NotIn", "prod")),
		"another VM":                exprs(expr("k10.kasten.io/virtualMachineRef", "In", "prod/db")),
		"a VM of another namespace": exprs(expr("k10.kasten.io/virtualMachineRef", "In", "dev/web")),
		"the cluster-scoped one":    exprs(expr("k10.kasten.io/appNamespace", "In", "kasten-io-cluster")),
	} {
		w := newWorld(vm("prod", "web", "")).add(idPolicy, policy("daily", "Success", sel+backupAction))
		if got := kastenOf(t, w); got.State != drcover.KNone || len(got.Policies) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestAPolicySelectsVMsByLabelsInNamespaces(t *testing.T) {
	sel := `"selector":{"matchExpressions":[` + expr("k10.kasten.io/virtualMachineNamespace", "In", "prod", "dev") + `],"matchLabels":{"tier":"gold"}},`
	w := newWorld(vm("prod", "web", `"tier":"gold","x":"y"`), vm("prod", "db", `"tier":"silver"`)).add(idPolicy, policy("gold", "Success", sel+backupAction))
	if got := w.of(t, "prod", "web").Kasten; got.State != drcover.KPolicy {
		t.Errorf("web: %+v", got)
	}
	if got := w.of(t, "prod", "db").Kasten; got.State != drcover.KNone {
		t.Errorf("db: %+v", got)
	}
}

func TestASelectorVirtLensCannotDecideLeavesTheVMNotKnownAndNamesThePolicy(t *testing.T) {
	for name, sel := range map[string]string{
		"a key it does not know":         exprs(expr("k10.kasten.io/something", "In", "x")),
		"labels on top of a namespace":   `"selector":{"matchLabels":{"k10.kasten.io/appNamespace":"prod","team":"a"}},`,
		"a pattern with a question mark": exprs(expr("k10.kasten.io/appNamespace", "In", "pro?")),
		"no selector":                    ``,
		"an operator it does not know":   exprs(expr("k10.kasten.io/appNamespace", "Exists", "prod")),
	} {
		w := newWorld(vm("prod", "web", "")).add(idPolicy, policy("odd", "Success", sel+backupAction))
		got := kastenOf(t, w)
		if got.State != drcover.KUnknown || !strings.Contains(got.Why, "odd") {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestADecidedPolicyStandsEvenWhenAnotherCannotBeDecided(t *testing.T) {
	w := newWorld(vm("prod", "web", "")).add(idPolicy, policy("ok", "Success", nsLabel("prod")+backupAction), policy("odd", "Success", exprs(expr("k10.kasten.io/something", "In", "x"))+backupAction))
	if got := kastenOf(t, w); got.State != drcover.KPolicy || got.Policies[0] != "ok" {
		t.Errorf("%+v", got)
	}
}

func TestOnlyAPolicyWithABackupActionAndAPassedValidationProtects(t *testing.T) {
	w := newWorld(vm("prod", "web", "")).add(idPolicy,
		policy("report-only", "Success", nsLabel("prod")+`"actions":[{"action":"report"}]`),
		policy("failed", "Failed", nsLabel("prod")+backupAction),
		policy("pending", "Pending", nsLabel("prod")+backupAction),
		policy("unvalidated", "", nsLabel("prod")+backupAction))
	got := kastenOf(t, w)
	if got.State != drcover.KNone || len(got.Policies) != 0 {
		t.Fatalf("%+v", got)
	}
	has(t, "why", got.Why, "failed", "Kasten does not use")
	for _, n := range []string{"pending", "unvalidated"} {
		has(t, "why", got.Why, n)
	}
	if strings.Contains(got.Why, "report-only") {
		t.Errorf("a policy with no backup action was named: %q", got.Why)
	}
}

func TestAPausedPolicySaysSoAndTheExportProfileIsNamed(t *testing.T) {
	w := newWorld(vm("prod", "web", "")).add(idPolicy,
		policy("daily", "Success", nsLabel("prod")+`"paused":true,"actions":[{"action":"backup"},{"action":"export","exportParameters":{"profile":{"name":"cos","namespace":"kasten-io"}}}]`))
	got := kastenOf(t, w)
	if len(got.Policies) != 1 || got.Policies[0] != "daily (paused)" || got.State != drcover.KInactive {
		t.Errorf("%+v", got)
	}
	if got.Export != "cos" {
		t.Errorf("export %q", got.Export)
	}
	w2 := newWorld(vm("prod", "web", "")).add(idPolicy, policy("local", "Success", nsLabel("prod")+backupAction))
	if got := kastenOf(t, w2); got.Export != "" {
		t.Errorf("export %q for a policy with no export action", got.Export)
	}
}

func TestTheNewestRestorePointOfTheVMOrItsNamespaceIsShown(t *testing.T) {
	w := newWorld(vm("prod", "web", "")).add(idPolicy, policy("daily", "Success", nsLabel("prod")+backupAction)).add(idRP,
		rp("old", "prod", "web", "virtualMachine", 30*time.Hour, "Bound"),
		rp("new", "prod", "web", "virtualMachine", 5*time.Hour, "Unbound"),
		rp("other-vm", "prod", "db", "virtualMachine", time.Hour, "Bound"),
		rp("other-ns", "dev", "web", "virtualMachine", time.Hour, "Bound"))
	got := kastenOf(t, w)
	if !got.HasRestore || !got.LastRestore.Equal(now.Add(-5*time.Hour)) || got.RestoreState != "Unbound" {
		t.Errorf("%+v", got)
	}
	w.add(idRP, rp("ns-wide", "prod", "prod", "namespace", time.Hour, "Bound"))
	if got := kastenOf(t, w); !got.LastRestore.Equal(now.Add(-time.Hour)) {
		t.Errorf("a namespace restore point holds the VM: %+v", got)
	}
}

func TestARestorePointWithNoApplicationTypeCannotBeAttributedAndSays(t *testing.T) {
	w := newWorld(vm("prod", "web", "")).add(idPolicy, policy("daily", "Success", nsLabel("prod")+backupAction)).add(idRP, rp("x", "prod", "web", "", time.Hour, "Bound"))
	got := kastenOf(t, w)
	if got.HasRestore {
		t.Errorf("attributed: %+v", got)
	}
	has(t, "why", got.Why, "x", "appType")
}

func TestARestorePointAloneIsReportedAsSuchAndNeverAsProtection(t *testing.T) {
	w := newWorld(vm("prod", "web", "")).add(idPolicy, policy("other", "Success", nsLabel("dev")+backupAction)).add(idRP, rp("x", "prod", "web", "virtualMachine", time.Hour, "Bound"))
	got := kastenOf(t, w)
	if got.State != drcover.KRestoreOnly || !got.HasRestore {
		t.Errorf("%+v", got)
	}
}

func TestRestorePointsThatCannotBeReadMakeThePolicyAnswerStandButSayThePointIsNotKnown(t *testing.T) {
	w := newWorld(vm("prod", "web", "")).add(idPolicy, policy("daily", "Success", nsLabel("prod")+backupAction))
	w.unread = []string{idRP}
	got := kastenOf(t, w)
	if got.State != drcover.KPolicy || got.HasRestore {
		t.Fatalf("%+v", got)
	}
	has(t, "why", got.Why, "restore points")
}

func TestAVMNamespaceSelectorWithNoLabelsAndANamespacePatternInAVMRefCannotBeDecided(t *testing.T) {
	for name, sel := range map[string]string{
		"virtualMachineNamespace with no labels": exprs(expr("k10.kasten.io/virtualMachineNamespace", "In", "prod")),
		"a pattern in the namespace of a VM ref": exprs(expr("k10.kasten.io/virtualMachineRef", "In", "pr*/web")),
	} {
		w := newWorld(vm("prod", "web", `"tier":"gold"`)).add(idPolicy, policy("odd", "Success", sel+backupAction))
		if got := kastenOf(t, w); got.State != drcover.KUnknown || !strings.Contains(got.Why, "odd") {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestOnlyAnActiveScheduledPolicyMakesAPolicySelectIt(t *testing.T) {
	for name, c := range map[string]struct{ spec, state, label string }{
		"paused":               {`"paused":true,"frequency":"@daily",`, drcover.KInactive, "(paused)"},
		"on demand":            {`"frequency":"@onDemand",`, drcover.KInactive, "(on demand)"},
		"daily":                {`"frequency":"@daily",`, drcover.KPolicy, ""},
		"no frequency written": {``, drcover.KPolicy, ""},
	} {
		w := newWorld(vm("prod", "web", "")).add(idPolicy, policy("p", "Success", nsLabel("prod")+c.spec+backupAction))
		got := kastenOf(t, w)
		if got.State != c.state || len(got.Policies) != 1 || (c.label != "" && !strings.Contains(got.Policies[0], c.label)) {
			t.Errorf("%s: %+v", name, got)
		}
	}
	// An active policy and a paused one: the active one decides.
	w := newWorld(vm("prod", "web", "")).add(idPolicy, policy("a", "Success", nsLabel("prod")+`"frequency":"@daily",`+backupAction), policy("b", "Success", nsLabel("prod")+`"paused":true,`+backupAction))
	if got := kastenOf(t, w); got.State != drcover.KPolicy || len(got.Policies) != 2 {
		t.Errorf("%+v", got)
	}
}
