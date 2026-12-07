package netpolcover

import (
	"encoding/json"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func sel(t *testing.T, js string) snapshot.Object {
	t.Helper()
	if js == "" {
		return nil
	}
	var o snapshot.Object
	if err := json.Unmarshal([]byte(js), &o); err != nil {
		t.Fatal(err)
	}
	return o
}

func labelsOf(kv ...string) PodLabels {
	m := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return PodLabels{Known: m}
}

// Every case of a label selector, written out. The expected answers are the Kubernetes rules
// (apimachinery's LabelSelector): an empty selector selects everything; In needs the key; NotIn and
// DoesNotExist accept a pod without the key; every requirement must hold. The "maybe" cases are
// selectors that name a label KubeVirt may put on the launcher pod and that the VM does not carry,
// or that cannot be valid: VirtLens does not know.
func TestALabelSelectorSelectsAPodExactlyAsKubernetesDoes(t *testing.T) {
	web := labelsOf("app", "web", "tier", "front", "empty", "")
	for _, c := range []struct {
		name   string
		labels PodLabels
		sel    string
		want   match
	}{
		{"no selector at all selects every pod", web, ``, yes},
		{"an empty selector selects every pod", web, `{}`, yes},
		{"an empty selector selects a pod with no labels", labelsOf(), `{}`, yes},
		{"empty matchLabels and empty matchExpressions select every pod", web, `{"matchLabels":{},"matchExpressions":[]}`, yes},
		{"matchLabels that agree select", web, `{"matchLabels":{"app":"web"}}`, yes},
		{"matchLabels with another value do not", web, `{"matchLabels":{"app":"db"}}`, no},
		{"matchLabels with a key the pod lacks do not", web, `{"matchLabels":{"zone":"a"}}`, no},
		{"every key of matchLabels must agree", web, `{"matchLabels":{"app":"web","tier":"back"}}`, no},
		{"two keys that both agree select", web, `{"matchLabels":{"app":"web","tier":"front"}}`, yes},
		{"a label whose value is empty matches an empty value", web, `{"matchLabels":{"empty":""}}`, yes},
		{"a pod with no labels is not selected by matchLabels", labelsOf(), `{"matchLabels":{"app":"web"}}`, no},

		{"In: the value is listed", web, `{"matchExpressions":[{"key":"app","operator":"In","values":["db","web"]}]}`, yes},
		{"In: the value is not listed", web, `{"matchExpressions":[{"key":"app","operator":"In","values":["db"]}]}`, no},
		{"In: the key is absent", web, `{"matchExpressions":[{"key":"zone","operator":"In","values":["a"]}]}`, no},
		{"NotIn: the value is listed", web, `{"matchExpressions":[{"key":"app","operator":"NotIn","values":["web"]}]}`, no},
		{"NotIn: the value is not listed", web, `{"matchExpressions":[{"key":"app","operator":"NotIn","values":["db"]}]}`, yes},
		{"NotIn: the key is absent, which counts as not in", web, `{"matchExpressions":[{"key":"zone","operator":"NotIn","values":["a"]}]}`, yes},
		{"Exists: the key is there", web, `{"matchExpressions":[{"key":"app","operator":"Exists"}]}`, yes},
		{"Exists: the key is there with an empty value", web, `{"matchExpressions":[{"key":"empty","operator":"Exists"}]}`, yes},
		{"Exists: the key is absent", web, `{"matchExpressions":[{"key":"zone","operator":"Exists"}]}`, no},
		{"DoesNotExist: the key is there", web, `{"matchExpressions":[{"key":"app","operator":"DoesNotExist"}]}`, no},
		{"DoesNotExist: the key is absent", web, `{"matchExpressions":[{"key":"zone","operator":"DoesNotExist"}]}`, yes},

		{"matchLabels and matchExpressions must both hold", web, `{"matchLabels":{"app":"web"},"matchExpressions":[{"key":"tier","operator":"In","values":["front"]}]}`, yes},
		{"one failing expression fails the selector", web, `{"matchLabels":{"app":"web"},"matchExpressions":[{"key":"tier","operator":"In","values":["front"]},{"key":"zone","operator":"Exists"}]}`, no},

		{"In with no values cannot be valid", web, `{"matchExpressions":[{"key":"app","operator":"In","values":[]}]}`, maybe},
		{"NotIn with no values cannot be valid", web, `{"matchExpressions":[{"key":"app","operator":"NotIn"}]}`, maybe},
		{"an operator Kubernetes does not have", web, `{"matchExpressions":[{"key":"app","operator":"Gt","values":["1"]}]}`, maybe},
		{"a matchLabels value that is not a string", web, `{"matchLabels":{"app":5}}`, maybe},
		{"an expression with no key", web, `{"matchExpressions":[{"operator":"Exists"}]}`, maybe},
		{"a mismatch outranks something that cannot be told", web, `{"matchLabels":{"app":"db"},"matchExpressions":[{"key":"app","operator":"Gt"}]}`, no},

		{"the launcher pod's own label is known", LauncherLabels(nil), `{"matchLabels":{"kubevirt.io":"virt-launcher"}}`, yes},
		{"a label KubeVirt puts on the pod and the VM lacks: not known", web, `{"matchLabels":{"vm.kubevirt.io/name":"web-1"}}`, maybe},
		{"kubevirt.io/created-by on a VM that lacks it: not known", web, `{"matchLabels":{"kubevirt.io/created-by":"x"}}`, maybe},
		{"a label in another kubevirt.io subdomain: not known", web, `{"matchLabels":{"special.kubevirt.io/x":"y"}}`, maybe},
		{"In on such a label: not known", web, `{"matchExpressions":[{"key":"vm.kubevirt.io/name","operator":"In","values":["a"]}]}`, maybe},
		{"NotIn on such a label: not known, not yes", web, `{"matchExpressions":[{"key":"vm.kubevirt.io/name","operator":"NotIn","values":["a"]}]}`, maybe},
		{"DoesNotExist on such a label: not known, not yes", web, `{"matchExpressions":[{"key":"vm.kubevirt.io/name","operator":"DoesNotExist"}]}`, maybe},
		{"Exists on such a label: not known", web, `{"matchExpressions":[{"key":"vm.kubevirt.io/name","operator":"Exists"}]}`, maybe},
		{"such a label that the VM does carry is decided", labelsOf("vm.kubevirt.io/name", "web-1"), `{"matchLabels":{"vm.kubevirt.io/name":"web-1"}}`, yes},
		{"and decided against when its value differs", labelsOf("vm.kubevirt.io/name", "web-1"), `{"matchLabels":{"vm.kubevirt.io/name":"web-2"}}`, no},
		{"a plain mismatch outranks a label that cannot be told", web, `{"matchLabels":{"app":"db","vm.kubevirt.io/name":"x"}}`, no},
		{"a label of another domain that is absent is simply absent", web, `{"matchLabels":{"example.com/kubevirt.io":"x"}}`, no},
	} {
		if got := selects(sel(t, c.sel), c.labels); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestTheLauncherPodCarriesTheVMsLabelsAndItsOwnKubevirtLabel(t *testing.T) {
	p := LauncherLabels(map[string]string{"app": "web", "kubevirt.io/nodeName": "n1"})
	if p.Known["app"] != "web" || p.Known["kubevirt.io"] != "virt-launcher" || p.Known["kubevirt.io/nodeName"] != "n1" {
		t.Errorf("%v", p.Known)
	}
	if p := LauncherLabels(map[string]string{"kubevirt.io": "something-else"}); p.Known["kubevirt.io"] != "virt-launcher" {
		t.Errorf("a VM cannot change what KubeVirt labels its pod: %v", p.Known)
	}
}
