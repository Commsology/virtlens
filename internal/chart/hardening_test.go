package chart_test

import (
	"fmt"
	"strings"
	"testing"
)

// Every pod the chart makes, not only the main Deployment, runs locked down: the plugin's web server, the scheduled
// export's Job and the Job that registers the plugin with the console are checked here with every feature on.

// podSpecs returns each pod template the objects hold, named kind/name.
func podSpecs(docs []obj) map[string]any {
	out := map[string]any{}
	for _, o := range docs {
		name := str(get(o, "kind")) + "/" + str(get(o, "metadata", "name"))
		switch str(get(o, "kind")) {
		case "Deployment", "Job", "StatefulSet", "DaemonSet":
			out[name] = get(o, "spec", "template", "spec")
		case "CronJob":
			out[name] = get(o, "spec", "jobTemplate", "spec", "template", "spec")
		}
	}
	return out
}

// hardeningProblems lists what a pod spec lacks: every container must be non-root, refuse privilege escalation, have
// a read-only root file system, drop ALL capabilities and use the RuntimeDefault seccomp profile (set on the pod or
// on the container).
func hardeningProblems(pod any) []string {
	var problems []string
	podSec := get(pod, "securityContext")
	var all []any
	all = append(all, list(get(pod, "containers"))...)
	all = append(all, list(get(pod, "initContainers"))...)
	if len(all) == 0 {
		return []string{"the pod has no containers"}
	}
	if get(pod, "hostNetwork") == true || get(pod, "hostPID") == true || get(pod, "hostIPC") == true {
		problems = append(problems, "the pod shares a host namespace")
	}
	for _, c := range all {
		n := str(get(c, "name"))
		sc := get(c, "securityContext")
		if get(sc, "runAsNonRoot") != true && get(podSec, "runAsNonRoot") != true {
			problems = append(problems, n+": runAsNonRoot is not true")
		}
		if get(sc, "runAsUser") == 0 || get(podSec, "runAsUser") == 0 {
			problems = append(problems, n+": runs as user 0")
		}
		if get(sc, "readOnlyRootFilesystem") != true {
			problems = append(problems, n+": the root file system is not read-only")
		}
		if get(sc, "allowPrivilegeEscalation") != false {
			problems = append(problems, n+": privilege escalation is not refused")
		}
		if get(sc, "privileged") == true {
			problems = append(problems, n+": privileged")
		}
		if !strings.Contains(fmt.Sprint(get(sc, "capabilities", "drop")), "ALL") {
			problems = append(problems, n+": does not drop ALL capabilities")
		}
		if str(get(sc, "seccompProfile", "type")) != "RuntimeDefault" && str(get(podSec, "seccompProfile", "type")) != "RuntimeDefault" {
			problems = append(problems, n+": the seccomp profile is not RuntimeDefault")
		}
		if add := get(sc, "capabilities", "add"); add != nil {
			problems = append(problems, fmt.Sprintf("%s: adds capabilities %v", n, add))
		}
	}
	return problems
}

func TestAPodWithAnyHardeningMissingIsReported(t *testing.T) {
	good := map[string]any{
		"securityContext": map[string]any{"runAsNonRoot": true, "seccompProfile": map[string]any{"type": "RuntimeDefault"}},
		"containers": []any{map[string]any{"name": "c", "securityContext": map[string]any{
			"allowPrivilegeEscalation": false, "readOnlyRootFilesystem": true,
			"capabilities": map[string]any{"drop": []any{"ALL"}},
		}}},
	}
	if p := hardeningProblems(good); len(p) != 0 {
		t.Fatalf("a hardened pod was reported: %v", p)
	}
	mutations := map[string]func(c, podSec map[string]any){
		"no read-only root":  func(c, _ map[string]any) { c["readOnlyRootFilesystem"] = false },
		"escalation allowed": func(c, _ map[string]any) { delete(c, "allowPrivilegeEscalation") },
		"capabilities kept":  func(c, _ map[string]any) { c["capabilities"] = map[string]any{"drop": []any{"NET_RAW"}} },
		"capability added": func(c, _ map[string]any) {
			c["capabilities"] = map[string]any{"drop": []any{"ALL"}, "add": []any{"NET_ADMIN"}}
		},
		"privileged":  func(c, _ map[string]any) { c["privileged"] = true },
		"may be root": func(_, p map[string]any) { delete(p, "runAsNonRoot") },
		"user zero":   func(c, _ map[string]any) { c["runAsUser"] = 0 },
		"no seccomp":  func(_, p map[string]any) { delete(p, "seccompProfile") },
		"unconfined":  func(_, p map[string]any) { p["seccompProfile"] = map[string]any{"type": "Unconfined"} },
	}
	for name, mutate := range mutations {
		pod := map[string]any{
			"securityContext": map[string]any{"runAsNonRoot": true, "seccompProfile": map[string]any{"type": "RuntimeDefault"}},
			"containers": []any{map[string]any{"name": "c", "securityContext": map[string]any{
				"allowPrivilegeEscalation": false, "readOnlyRootFilesystem": true,
				"capabilities": map[string]any{"drop": []any{"ALL"}},
			}}},
		}
		mutate(pod["containers"].([]any)[0].(map[string]any)["securityContext"].(map[string]any), pod["securityContext"].(map[string]any))
		if p := hardeningProblems(pod); len(p) == 0 {
			t.Errorf("%s: not reported", name)
		}
	}
	if p := hardeningProblems(map[string]any{"hostNetwork": true, "containers": good["containers"], "securityContext": good["securityContext"]}); len(p) == 0 {
		t.Error("hostNetwork: not reported")
	}
}

func TestEveryPodTheChartMakesIsLockedDownWithEveryFeatureOn(t *testing.T) {
	for label, extra := range map[string][]string{"every feature": everythingOn, "several clusters": severalClusters, "defaults": nil} {
		args := append([]string{"template", "virtlens", chartDir, "--namespace", "virtlens"}, extra...)
		out, err := helm(t, args...)
		if err != nil {
			t.Fatal(err)
		}
		pods := podSpecs(parse(t, out))
		if label == "every feature" {
			for _, want := range []string{"CronJob/", "Job/", "Deployment/"} {
				found := false
				for n := range pods {
					found = found || strings.HasPrefix(n, want)
				}
				if !found {
					t.Fatalf("no %s workload rendered with every feature on: %v", want, pods)
				}
			}
			if len(pods) < 4 {
				t.Fatalf("expected the VirtLens pod, the plugin pod, the export CronJob and the hook Job, got %d pods", len(pods))
			}
		}
		for name, pod := range pods {
			for _, p := range hardeningProblems(pod) {
				t.Errorf("%s: %s: %s", label, name, p)
			}
		}
	}
}
