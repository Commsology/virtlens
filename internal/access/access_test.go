package access_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/neil1taylor/virtlens/internal/access"
)

// fakeAPI is a stand-in for a cluster's API server. Each token belongs to one
// user; every request is recorded so tests can see which token was used.
type fakeAPI struct {
	*httptest.Server
	mu    sync.Mutex
	seen  []string // "METHOD path token"
	users map[string]map[string]any
}

func newFakeAPI(t *testing.T) *fakeAPI {
	t.Helper()
	f := &fakeAPI{users: map[string]map[string]any{
		"tok-admin": {"username": "kube:admin", "groups": []string{"system:cluster-admins", "system:authenticated"}},
		"tok-alice": {"username": "alice@example.com", "groups": []string{"system:authenticated"}},
	}}
	f.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		f.mu.Lock()
		f.seen = append(f.seen, r.Method+" "+r.URL.Path+" "+token)
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		user, ok := f.users[token]
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"kind": "Status", "apiVersion": "v1", "status": "Failure",
				"message": "Unauthorized", "reason": "Unauthorized", "code": 401,
			})
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != "/apis/authentication.k8s.io/v1/selfsubjectreviews" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"kind": "SelfSubjectReview", "apiVersion": "authentication.k8s.io/v1",
			"status": map[string]any{"userInfo": user},
		})
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeAPI) caPEM() []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: f.Certificate().Raw})
}

func TestTokenLoginLearnsTheUserFromSelfSubjectReview(t *testing.T) {
	api := newFakeAPI(t)
	for _, c := range [][2]string{{"tok-alice", "alice@example.com"}, {"tok-admin", "kube:admin"}} {
		token, want := c[0], c[1]
		cfg, _, err := access.TokenConfig(api.URL, token, api.caPEM())
		if err != nil {
			t.Fatal(err)
		}
		u, err := access.Identify(context.Background(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		if u.Name != want {
			t.Errorf("token %s: user %q, want %q", token, u.Name, want)
		}
	}
	api.mu.Lock()
	defer api.mu.Unlock()
	if len(api.seen) != 2 || !strings.HasSuffix(api.seen[0], " tok-alice") || !strings.HasSuffix(api.seen[1], " tok-admin") {
		t.Fatalf("the user's own token was not the one sent: %v", api.seen)
	}
}

func TestGroupsComeBackWithTheUser(t *testing.T) {
	api := newFakeAPI(t)
	cfg, _, _ := access.TokenConfig(api.URL, "tok-admin", api.caPEM())
	u, err := access.Identify(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(u.Groups) != "[system:cluster-admins system:authenticated]" {
		t.Fatalf("groups %v", u.Groups)
	}
}

func userMessage(t *testing.T, err error) string {
	t.Helper()
	var ue *access.UserError
	if !errors.As(err, &ue) {
		t.Fatalf("want a UserError, got %T %v", err, err)
	}
	return ue.Error()
}

func TestAnInvalidTokenIsAPlainMessage(t *testing.T) {
	api := newFakeAPI(t)
	cfg, _, _ := access.TokenConfig(api.URL, "tok-wrong-secret", api.caPEM())
	_, err := access.Identify(context.Background(), cfg)
	msg := userMessage(t, err)
	if !strings.Contains(msg, "rejected") || strings.Contains(msg, "tok-wrong-secret") || strings.Contains(msg, "goroutine") {
		t.Fatalf("message %q", msg)
	}
}

const unreachable = "VirtLens could not sign in to that address. Check the address and that the cluster's certificate is trusted."

// A person who can type addresses must not be able to tell a closed port from
// an untrusted certificate from a web server that is not Kubernetes.
func TestEveryFailureToReachOrTrustTheAddressReadsTheSame(t *testing.T) {
	api := newFakeAPI(t)
	closed := newFakeAPI(t)
	closedURL := closed.URL
	closed.Close()
	plain := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(plain.Close)
	for name, c := range map[string]struct {
		url string
		ca  []byte
	}{
		"closed port":       {closedURL, nil},
		"untrusted cert":    {api.URL, nil},
		"plain HTTP server": {strings.Replace(plain.URL, "http://", "https://", 1), nil},
	} {
		cfg, _, err := access.TokenConfig(c.url, "tok-alice", c.ca)
		if err != nil {
			t.Fatal(err)
		}
		_, err = access.Identify(context.Background(), cfg)
		var ue *access.UserError
		if !errors.As(err, &ue) || ue.Msg != unreachable {
			t.Errorf("%s: message %v", name, err)
			continue
		}
		if ue.Detail == "" || strings.Contains(ue.Detail, "tok-alice") {
			t.Errorf("%s: detail for the log is %q", name, ue.Detail)
		}
	}
}

func TestARejectedTokenStaysDistinctFromAnUnreachableAddress(t *testing.T) {
	api := newFakeAPI(t)
	cfg, _, _ := access.TokenConfig(api.URL, "tok-wrong-secret", api.caPEM())
	_, err := access.Identify(context.Background(), cfg)
	if msg := userMessage(t, err); msg == unreachable || !strings.Contains(msg, "rejected") {
		t.Fatalf("message %q", msg)
	}
}

func TestAPastedKubeconfigMayNotRouteThroughAProxyOrRenameTheServer(t *testing.T) {
	for field, want := range map[string]string{
		"proxy-url: http://attacker.example:3128": "proxy-url",
		"tls-server-name: other.example.com":      "tls-server-name",
	} {
		kc, err := access.ParseKubeconfig([]byte(kubeconfig("https://api.example.com:6443", field, "- name: u1\n  user: {token: x}\n- name: u2\n  user: {token: x}")), access.PastedKubeconfig)
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = kc.Config("lab")
		if msg := userMessage(t, err); !strings.Contains(msg, want) {
			t.Errorf("%s: message %q", field, msg)
		}
		for _, c := range kc.Contexts() {
			if c.Name == "lab" && c.Refused == "" {
				t.Errorf("%s: context list does not mark it refused", field)
			}
		}
	}
	own, _ := access.ParseKubeconfig([]byte(kubeconfig("https://api.example.com:6443", "proxy-url: http://corp-proxy:3128", "- name: u1\n  user: {token: x}\n- name: u2\n  user: {token: x}")), access.OwnKubeconfig)
	if _, _, err := own.Config("lab"); err != nil {
		t.Errorf("your own kubeconfig may use your own proxy: %v", err)
	}
}

func TestTokenConfigRefusesWhatIsNotAnHTTPSAPIAddress(t *testing.T) {
	for _, u := range []string{"", "api.example.com:6443", "http://api.example.com:6443", "ftp://x", "https://", "file:///etc/passwd"} {
		_, _, err := access.TokenConfig(u, "tok", nil)
		userMessage(t, err)
	}
	if _, _, err := access.TokenConfig("https://api.example.com:6443", "", nil); err == nil {
		t.Error("an empty token was accepted")
	}
	if _, _, err := access.TokenConfig("https://api.example.com:6443", "tok", []byte("not a certificate")); err == nil {
		t.Error("a bad CA was accepted")
	}
}

func TestTheClusterIsNamedByItsAddressInTokenLogin(t *testing.T) {
	_, name, err := access.TokenConfig("https://api.lab.example.com:6443", "tok", nil)
	if err != nil || name != "api.lab.example.com:6443" {
		t.Fatalf("%q %v", name, err)
	}
}

// ---- kubeconfig ----

const certData = "LS0tLS1CRUdJTiBDRVJUSUZJQ0FURS0tLS0tCg==" // placeholder, never used to connect

func kubeconfig(server, ca string, users string) string {
	return fmt.Sprintf(`apiVersion: v1
kind: Config
current-context: lab
clusters:
- name: lab-cluster
  cluster:
    server: %s
    %s
contexts:
- name: lab
  context: {cluster: lab-cluster, user: u1}
- name: other
  context: {cluster: lab-cluster, user: u2}
users:
%s
`, server, ca, users)
}

func TestAKubeconfigWithATokenSignsIn(t *testing.T) {
	api := newFakeAPI(t)
	ca := "certificate-authority-data: " + base64.StdEncoding.EncodeToString(api.caPEM())
	kc, err := access.ParseKubeconfig([]byte(kubeconfig(api.URL, ca, "- name: u1\n  user: {token: tok-alice}\n- name: u2\n  user: {token: tok-admin}")), access.PastedKubeconfig)
	if err != nil {
		t.Fatal(err)
	}
	cfg, cluster, err := kc.Config("lab")
	if err != nil {
		t.Fatal(err)
	}
	if cluster != "lab-cluster" {
		t.Errorf("cluster %q", cluster)
	}
	u, err := access.Identify(context.Background(), cfg)
	if err != nil || u.Name != "alice@example.com" {
		t.Fatalf("%+v %v", u, err)
	}
}

func TestAKubeconfigWithAClientCertificateIsAllowed(t *testing.T) {
	ca := "certificate-authority-data: " + certData
	users := "- name: u1\n  user: {client-certificate-data: " + certData + ", client-key-data: " + certData + "}\n- name: u2\n  user: {token: x}"
	kc, err := access.ParseKubeconfig([]byte(kubeconfig("https://api.example.com:6443", ca, users)), access.PastedKubeconfig)
	if err != nil {
		t.Fatal(err)
	}
	cfg, _, err := kc.Config("lab")
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.CertData) == 0 || len(cfg.KeyData) == 0 {
		t.Fatal("client certificate was dropped")
	}
}

func TestAKubeconfigWithAnExecPluginIsRefused(t *testing.T) {
	users := "- name: u1\n  user:\n    exec:\n      apiVersion: client.authentication.k8s.io/v1\n      command: /bin/sh\n      args: [-c, 'touch /tmp/pwned']\n- name: u2\n  user: {token: x}"
	kc, err := access.ParseKubeconfig([]byte(kubeconfig("https://api.example.com:6443", "", users)), access.PastedKubeconfig)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = kc.Config("lab")
	msg := userMessage(t, err)
	if !strings.Contains(msg, "exec") || !strings.Contains(msg, "runs a program") || !strings.Contains(msg, "token") {
		t.Fatalf("message should say why and what to use instead: %q", msg)
	}
	for _, c := range kc.Contexts() {
		if c.Name == "lab" && c.Refused == "" {
			t.Error("the context list does not mark the exec context as refused")
		}
		if c.Name == "other" && c.Refused != "" {
			t.Errorf("the token context is wrongly refused: %s", c.Refused)
		}
	}
}

func TestAKubeconfigWithAnAuthProviderIsRefused(t *testing.T) {
	users := "- name: u1\n  user:\n    auth-provider:\n      name: oidc\n      config: {client-id: x}\n- name: u2\n  user: {token: x}"
	kc, err := access.ParseKubeconfig([]byte(kubeconfig("https://api.example.com:6443", "", users)), access.PastedKubeconfig)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = kc.Config("lab")
	if msg := userMessage(t, err); !strings.Contains(msg, "auth-provider") {
		t.Fatalf("message %q", msg)
	}
}

func TestAPastedKubeconfigMayNotNameFilesOnTheServer(t *testing.T) {
	for _, user := range []string{
		"{tokenFile: /var/run/secrets/kubernetes.io/serviceaccount/token}",
		"{client-certificate: /etc/ssl/a.crt, client-key: /etc/ssl/a.key}",
	} {
		kc, err := access.ParseKubeconfig([]byte(kubeconfig("https://api.example.com:6443", "", "- name: u1\n  user: "+user+"\n- name: u2\n  user: {token: x}")), access.PastedKubeconfig)
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = kc.Config("lab")
		if msg := userMessage(t, err); !strings.Contains(msg, "file") {
			t.Errorf("%s: message %q", user, msg)
		}
	}
	kc, _ := access.ParseKubeconfig([]byte(kubeconfig("https://api.example.com:6443", "certificate-authority: /etc/ca.crt", "- name: u1\n  user: {token: x}\n- name: u2\n  user: {token: x}")), access.PastedKubeconfig)
	if _, _, err := kc.Config("lab"); err == nil {
		t.Error("a CA file path on the server was accepted")
	}
}

func TestAPastedKubeconfigMustVerifyTheClusterCertificate(t *testing.T) {
	kc, _ := access.ParseKubeconfig([]byte(kubeconfig("https://api.example.com:6443", "insecure-skip-tls-verify: true", "- name: u1\n  user: {token: x}\n- name: u2\n  user: {token: x}")), access.PastedKubeconfig)
	_, _, err := kc.Config("lab")
	if msg := userMessage(t, err); !strings.Contains(msg, "insecure-skip-tls-verify") {
		t.Fatalf("message %q", msg)
	}
}

func TestYourOwnKubeconfigFileMayUseFilesAndExecIsStillRefused(t *testing.T) {
	dir := t.TempDir()
	caFile, tokenFile := filepath.Join(dir, "ca.crt"), filepath.Join(dir, "token")
	if err := os.WriteFile(caFile, []byte(certData), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tokenFile, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	own := kubeconfig("https://api.example.com:6443", "certificate-authority: "+caFile, "- name: u1\n  user: {tokenFile: "+tokenFile+"}\n- name: u2\n  user: {token: x}")
	kc, err := access.ParseKubeconfig([]byte(own), access.OwnKubeconfig)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := kc.Config("lab"); err != nil {
		t.Fatal(err)
	}
	execCfg := kubeconfig("https://api.example.com:6443", "", "- name: u1\n  user:\n    exec: {apiVersion: client.authentication.k8s.io/v1, command: x}\n- name: u2\n  user: {token: x}")
	kc, _ = access.ParseKubeconfig([]byte(execCfg), access.OwnKubeconfig)
	if _, _, err := kc.Config("lab"); err == nil {
		t.Fatal("exec accepted in single-user mode")
	}
}

func TestKubeconfigThatIsNotAKubeconfigIsAPlainMessage(t *testing.T) {
	for _, in := range []string{"", "hello", "{{{", "apiVersion: v1\nkind: Config\n"} {
		kc, err := access.ParseKubeconfig([]byte(in), access.PastedKubeconfig)
		if err == nil {
			if len(kc.Contexts()) != 0 {
				t.Errorf("%q: found contexts", in)
			}
			continue
		}
		userMessage(t, err)
	}
}

func TestContextsAreListedWithTheCurrentOne(t *testing.T) {
	kc, _ := access.ParseKubeconfig([]byte(kubeconfig("https://api.example.com:6443", "", "- name: u1\n  user: {token: x}\n- name: u2\n  user: {token: x}")), access.PastedKubeconfig)
	if kc.Current() != "lab" {
		t.Errorf("current %q", kc.Current())
	}
	got := kc.Contexts()
	if len(got) != 2 || got[0].Name != "lab" || got[1].Name != "other" || got[0].Cluster != "lab-cluster" {
		t.Fatalf("%+v", got)
	}
	if _, _, err := kc.Config("nope"); err == nil {
		t.Error("an unknown context was accepted")
	}
}

// ---- read-only ----

func TestSessionClientsCanOnlyReadAndAskWhoTheyAre(t *testing.T) {
	api := newFakeAPI(t)
	cfg, _, _ := access.TokenConfig(api.URL, "tok-alice", api.caPEM())
	rt, err := access.HTTPClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		method, path string
		ok           bool
	}{
		{"GET", "/apis/kubevirt.io/v1/virtualmachines", true},
		{"HEAD", "/version", true},
		{"POST", "/apis/authentication.k8s.io/v1/selfsubjectreviews", true},
		{"POST", "/apis/kubevirt.io/v1/namespaces/a/virtualmachines", false},
		{"PUT", "/api/v1/namespaces/a/configmaps/x", false},
		{"PATCH", "/api/v1/namespaces/a/configmaps/x", false},
		{"DELETE", "/api/v1/namespaces/a/configmaps/x", false},
		{"POST", "/apis/authorization.k8s.io/v1/selfsubjectaccessreviews", false},
	} {
		req, _ := http.NewRequest(c.method, api.URL+c.path, nil)
		res, err := rt.Do(req)
		if res != nil {
			_ = res.Body.Close()
		}
		if c.ok && err != nil && strings.Contains(err.Error(), "read-only") {
			t.Errorf("%s %s was refused: %v", c.method, c.path, err)
		}
		if !c.ok && (err == nil || !strings.Contains(err.Error(), "read-only")) {
			t.Errorf("%s %s was not refused (err %v)", c.method, c.path, err)
		}
	}
}

func TestAKubeconfigThatImpersonatesIsRefusedFieldByField(t *testing.T) {
	cases := map[string]string{
		"as":            "    as: system:admin\n    as-groups: [system:masters]",
		"as-groups":     "    as-groups: [system:masters]",
		"as-uid":        "    as-uid: '1234'",
		"as-user-extra": "    as-user-extra:\n      scopes: [a]",
	}
	for field, extra := range cases {
		for name, mode := range map[string]access.Mode{"pasted": access.PastedKubeconfig, "own file": access.OwnKubeconfig} {
			t.Run(field+" "+name, func(t *testing.T) {
				users := "- name: u1\n  user:\n    token: x\n" + extra + "\n- name: u2\n  user: {token: x}"
				kc, err := access.ParseKubeconfig([]byte(kubeconfig("https://api.example.com:6443", "", users)), mode)
				if err != nil {
					t.Fatal(err)
				}
				_, _, err = kc.Config("lab")
				msg := userMessage(t, err)
				if !strings.Contains(msg, "\""+field+"\"") || !strings.Contains(msg, "impersonat") {
					t.Fatalf("the message should name %q and say it is impersonation: %q", field, msg)
				}
				for _, c := range kc.Contexts() {
					if c.Name == "lab" && c.Refused == "" {
						t.Error("the context list does not mark the impersonating context as refused")
					}
					if c.Name == "other" && c.Refused != "" {
						t.Errorf("the plain context is wrongly refused: %s", c.Refused)
					}
				}
			})
		}
	}
}
