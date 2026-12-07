package chart_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// otherKinds are the kinds, besides the core ones, that the chart renders. A server-side dry run maps each to a resource.
var otherKinds = []struct {
	group, version, resource, kind string
	namespaced                     bool
}{
	{"rbac.authorization.k8s.io", "v1", "clusterrolebindings", "ClusterRoleBinding", false},
	{"apps", "v1", "deployments", "Deployment", true},
	{"console.openshift.io", "v1", "consolelinks", "ConsoleLink", false},
	{"oauth.openshift.io", "v1", "oauthclients", "OAuthClient", false},
	{"route.openshift.io", "v1", "routes", "Route", true},
}

// fakeAPIServer answers what helm asks of a cluster when a chart calls lookup:
// the version, the discovery documents and a read of one Secret. It records the
// paths it was asked for so a test can see that the chart did ask. stored is the
// Secret's data, or nil when the cluster has none.
func fakeAPIServer(t *testing.T, stored map[string]string) (kubeconfig string, asked *[]string) {
	t.Helper()
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/version":
			fmt.Fprint(w, `{"major":"1","minor":"31","gitVersion":"v1.31.0"}`)
		case "/api":
			fmt.Fprint(w, `{"kind":"APIVersions","versions":["v1"]}`)
		case "/apis":
			var groups []string
			for _, g := range otherKinds {
				groups = append(groups, fmt.Sprintf(`{"name":%q,"versions":[{"groupVersion":"%s/%s","version":%q}],"preferredVersion":{"groupVersion":"%s/%s","version":%q}}`, g.group, g.group, g.version, g.version, g.group, g.version, g.version))
			}
			fmt.Fprintf(w, `{"kind":"APIGroupList","apiVersion":"v1","groups":[%s]}`, strings.Join(groups, ","))
		case "/api/v1":
			fmt.Fprint(w, `{"kind":"APIResourceList","groupVersion":"v1","resources":[{"name":"secrets","namespaced":true,"kind":"Secret","verbs":["get","list","create"]},{"name":"serviceaccounts","namespaced":true,"kind":"ServiceAccount","verbs":["get","create"]},{"name":"services","namespaced":true,"kind":"Service","verbs":["get","create"]}]}`)
		case "/api/v1/namespaces/virtlens/secrets/virtlens-proxy-cookie":
			if stored == nil {
				w.WriteHeader(http.StatusNotFound)
				fmt.Fprint(w, `{"kind":"Status","apiVersion":"v1","status":"Failure","reason":"NotFound","code":404}`)
				return
			}
			data := map[string]string{}
			for k, v := range stored {
				data[k] = base64.StdEncoding.EncodeToString([]byte(v))
			}
			json.NewEncoder(w).Encode(map[string]any{"kind": "Secret", "apiVersion": "v1", "metadata": map[string]any{"name": "virtlens-proxy-cookie", "namespace": "virtlens", "labels": map[string]string{"app.kubernetes.io/managed-by": "Helm"}, "annotations": map[string]string{"meta.helm.sh/release-name": "virtlens", "meta.helm.sh/release-namespace": "virtlens"}}, "data": data})
		default:
			for _, g := range otherKinds {
				if r.URL.Path == "/apis/"+g.group+"/"+g.version {
					fmt.Fprintf(w, `{"kind":"APIResourceList","groupVersion":"%s/%s","resources":[{"name":%q,"namespaced":%t,"kind":%q,"verbs":["get","create"]}]}`, g.group, g.version, g.resource, g.namespaced, g.kind)
					return
				}
			}
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"kind":"Status","apiVersion":"v1","status":"Failure","reason":"NotFound","code":404}`)
		}
	}))
	t.Cleanup(srv.Close)
	kc := fmt.Sprintf("apiVersion: v1\nkind: Config\nclusters:\n- name: c\n  cluster: {server: %q}\ncontexts:\n- name: c\n  context: {cluster: c, user: u}\ncurrent-context: c\nusers:\n- name: u\n  user: {token: t}\n", srv.URL)
	path := filepath.Join(t.TempDir(), "kubeconfig")
	if err := os.WriteFile(path, []byte(kc), 0o600); err != nil {
		t.Fatal(err)
	}
	return path, &paths
}

// renderAgainst renders the standalone install as helm upgrade would see it: with the cluster's state readable.
func renderAgainst(t *testing.T, kubeconfig string, extra ...string) []obj {
	t.Helper()
	return render(t, "standalone", append([]string{"--dry-run=server", "--disable-openapi-validation", "--kubeconfig", kubeconfig}, extra...)...)
}

func cookieSecret(t *testing.T, docs []obj) string {
	t.Helper()
	v, ok := secretValues(docs)["virtlens-proxy-cookie/session_secret"]
	if !ok {
		t.Fatal("the chart renders no cookie secret")
	}
	return v
}

func TestTheCookieSecretIsKeptWhenTheClusterAlreadyHoldsOne(t *testing.T) {
	const kept = "kept-from-the-first-install-0123456789"
	kubeconfig, asked := fakeAPIServer(t, map[string]string{"session_secret": kept})
	first, second := cookieSecret(t, renderAgainst(t, kubeconfig)), cookieSecret(t, renderAgainst(t, kubeconfig))
	if first != kept || second != kept {
		t.Errorf("an upgrade changed the cookie secret, which signs every open session out: first %q, second %q, in the cluster %q", first, second, kept)
	}
	if !strings.Contains(strings.Join(*asked, "\n"), "GET /api/v1/namespaces/virtlens/secrets/virtlens-proxy-cookie") {
		t.Errorf("the chart never read the cluster's Secret; it asked for %v", *asked)
	}
}

func TestTheCookieSecretIsNewAtFirstInstallWhenTheClusterHoldsNone(t *testing.T) {
	kubeconfig, _ := fakeAPIServer(t, nil)
	if a, b := cookieSecret(t, renderAgainst(t, kubeconfig)), cookieSecret(t, renderAgainst(t, kubeconfig)); a == b {
		t.Error("two first installs share one cookie secret")
	}
}

func TestAnOwnerSetCookieSecretWinsOverTheClustersAndOverAGeneratedOne(t *testing.T) {
	const owner = "owner-chosen-cookie-secret-0123456789"
	kubeconfig, _ := fakeAPIServer(t, map[string]string{"session_secret": "kept-from-the-first-install-0123456789"})
	if got := cookieSecret(t, renderAgainst(t, kubeconfig, "--set", "proxy.cookieSecret="+owner)); got != owner {
		t.Errorf("proxy.cookieSecret was not used: got %q", got)
	}
	if got := cookieSecret(t, render(t, "standalone", "--set", "proxy.cookieSecret="+owner)); got != owner {
		t.Errorf("proxy.cookieSecret was not used on a first install: got %q", got)
	}
}
