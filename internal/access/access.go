// Package access turns what a user gives VirtLens (an API address and a token,
// or a kubeconfig) into credentials for the cluster, and asks the cluster who
// the user is. Every credential here is the user's own; nothing impersonates.
package access

import (
	"context"
	"crypto/x509"
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	authv1 "k8s.io/api/authentication/v1"
	authzv1 "k8s.io/api/authorization/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"

	"github.com/neil1taylor/virtlens/internal/session"
)

const (
	identifyTimeout = 15 * time.Second
	requestTimeout  = 60 * time.Second
)

// UserError is a message that is safe and useful to show the person signing
// in: it names the problem and what to do, and never contains a credential.
type UserError struct{ Msg, Detail string }

func (e *UserError) Error() string { return e.Msg }

func refuse(msg string) error { return &UserError{Msg: msg} }

// TokenConfig builds credentials from an API address and a bearer token. caPEM
// is the cluster's CA certificate; without it the system's roots are used.
// The second result names the cluster (its address).
func TokenConfig(apiURL, token string, caPEM []byte) (*rest.Config, string, error) {
	u, err := url.Parse(strings.TrimSpace(apiURL))
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, "", refuse("The API address must start with https:// and name the cluster, for example https://api.example.com:6443.")
	}
	if strings.TrimSpace(token) == "" {
		return nil, "", refuse("Enter a token. On a machine signed in with oc, run: oc whoami -t")
	}
	cfg := &rest.Config{Host: u.Scheme + "://" + u.Host, BearerToken: strings.TrimSpace(token)}
	if len(caPEM) > 0 {
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(caPEM) {
			return nil, "", refuse("The CA certificate is not a PEM certificate. It starts with -----BEGIN CERTIFICATE-----.")
		}
		cfg.CAData = caPEM
	}
	return finish(cfg), u.Host, nil
}

// finish applies what every session client has: a read-only transport,
// a timeout and a user agent.
func finish(cfg *rest.Config) *rest.Config {
	cfg.Timeout = requestTimeout
	cfg.UserAgent = "virtlens"
	cfg.Wrap(func(rt http.RoundTripper) http.RoundTripper { return readOnly{rt} })
	return cfg
}

// UserConfig is the connection for one user of a pod: the pod's cluster address
// and trust root with the user's own token, and nothing else. The pod's own
// service account token, client certificate and password are never carried
// over, so no read made with this config can run as the service account.
func UserConfig(pod *rest.Config, token string) *rest.Config {
	cfg := &rest.Config{Host: pod.Host, BearerToken: token}
	cfg.CAData = append([]byte(nil), pod.CAData...)
	return finish(cfg)
}

// BindToCluster returns cfg's credentials aimed at the configured cluster: its
// address and CA are the ones given, and nothing of the address, trust or proxy
// that came with the credentials is kept. The several-cluster server uses it so
// a kubeconfig or a token signs in to the cluster the administrator named and no
// other. A nil or empty ca means the system's roots. Credentials that impersonate
// another user are refused, with a message that names the field.
func BindToCluster(cfg *rest.Config, host string, ca []byte) (*rest.Config, error) {
	if field := impersonationField(cfg.Impersonate.UserName != "", len(cfg.Impersonate.Groups) > 0, cfg.Impersonate.UID != "", len(cfg.Impersonate.Extra) > 0); field != "" {
		return nil, refuseImpersonation(field)
	}
	cfg.Host = host
	cfg.CAData = append([]byte(nil), ca...)
	if len(cfg.CAData) == 0 {
		cfg.CAData = nil
	}
	cfg.CAFile = ""
	cfg.Insecure = false
	cfg.ServerName = ""
	cfg.Proxy = nil
	return cfg, nil
}

// impersonationField names the first impersonation field that is set, in the
// words of a kubeconfig, or is empty when none is.
func impersonationField(as, groups, uid, extra bool) string {
	switch {
	case as:
		return "as"
	case groups:
		return "as-groups"
	case uid:
		return "as-uid"
	case extra:
		return "as-user-extra"
	}
	return ""
}

func refuseImpersonation(field string) error {
	return refuse("These credentials set \"" + field + "\", which makes requests as another user. VirtLens reads with the signed-in person's own rights and never impersonates, so it refuses it. Remove it, or use a token or a client certificate of the person who is signing in.")
}

// Mode says where a kubeconfig came from, which decides what it may refer to.
type Mode int

const (
	// PastedKubeconfig arrived from a browser. It may not point at files on the
	// server or turn off certificate checks.
	PastedKubeconfig Mode = iota
	// OwnKubeconfig is the file the person who started the process chose; it
	// behaves as it would for oc.
	OwnKubeconfig
)

// Kubeconfig is a parsed kubeconfig, held in memory only.
type Kubeconfig struct {
	cfg  *clientcmdapi.Config
	mode Mode
}

// ParseKubeconfig reads kubeconfig YAML without touching the disk or the network.
func ParseKubeconfig(data []byte, mode Mode) (*Kubeconfig, error) {
	cfg, err := clientcmd.Load(data)
	if err != nil {
		return nil, refuse("This is not a kubeconfig file that VirtLens can read. Paste the whole file, for example the output of: oc config view --raw --minify")
	}
	return &Kubeconfig{cfg: cfg, mode: mode}, nil
}

// LoadKubeconfigFile reads the kubeconfig a person started the process with.
func LoadKubeconfigFile(path string) (*Kubeconfig, error) {
	cfg, err := clientcmd.LoadFromFile(path)
	if err != nil {
		return nil, refuse("Cannot read the kubeconfig " + path + ".")
	}
	return &Kubeconfig{cfg: cfg, mode: OwnKubeconfig}, nil
}

// Context is one entry of a kubeconfig's context list. Refused is empty when
// the context can be used, and otherwise says why not.
type Context struct {
	Name, Cluster, User, Refused string
}

// Current is the kubeconfig's current context, which may be empty.
func (k *Kubeconfig) Current() string { return k.cfg.CurrentContext }

// Contexts lists the contexts by name, each marked if it cannot be used.
func (k *Kubeconfig) Contexts() []Context {
	out := make([]Context, 0, len(k.cfg.Contexts))
	for name, c := range k.cfg.Contexts {
		entry := Context{Name: name, Cluster: c.Cluster, User: c.AuthInfo}
		if err := k.check(c); err != nil {
			entry.Refused = err.Error()
		}
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Config builds credentials from one context, or refuses with a plain message.
// The second result names the cluster.
func (k *Kubeconfig) Config(contextName string) (*rest.Config, string, error) {
	c, ok := k.cfg.Contexts[contextName]
	if !ok {
		return nil, "", refuse("The kubeconfig has no context named \"" + contextName + "\".")
	}
	if err := k.check(c); err != nil {
		return nil, "", err
	}
	rc, err := clientcmd.NewNonInteractiveClientConfig(*k.cfg, contextName, &clientcmd.ConfigOverrides{}, nil).ClientConfig()
	if err != nil {
		return nil, "", refuse("VirtLens cannot build a connection from this context.")
	}
	return finish(rc), c.Cluster, nil
}

// check refuses anything that would run a program on the server, read a file
// from it, make requests as another user, or send credentials without checking
// who receives them.
func (k *Kubeconfig) check(c *clientcmdapi.Context) error {
	user := k.cfg.AuthInfos[c.AuthInfo]
	cluster := k.cfg.Clusters[c.Cluster]
	if user == nil {
		return refuse("This context names a user that is not in the kubeconfig.")
	}
	if cluster == nil {
		return refuse("This context names a cluster that is not in the kubeconfig.")
	}
	if user.Exec != nil {
		return refuse("This context signs in with an exec plugin, which runs a program on the VirtLens server, so VirtLens refuses it. Use a context with a token or a client certificate, or paste the token from: oc whoami -t")
	}
	if user.AuthProvider != nil {
		return refuse("This context signs in with an auth-provider plugin, which runs code on the VirtLens server, so VirtLens refuses it. Use a context with a token or a client certificate, or paste the token from: oc whoami -t")
	}
	if field := impersonationField(user.Impersonate != "", len(user.ImpersonateGroups) > 0, user.ImpersonateUID != "", len(user.ImpersonateUserExtra) > 0); field != "" {
		return refuseImpersonation(field)
	}
	if k.mode == OwnKubeconfig {
		return nil
	}
	if user.TokenFile != "" || user.ClientCertificate != "" || user.ClientKey != "" || cluster.CertificateAuthority != "" {
		return refuse("This context refers to a file on the VirtLens server (tokenFile, client-certificate, client-key or certificate-authority). A pasted kubeconfig must hold its credentials inline: use token, client-certificate-data, client-key-data and certificate-authority-data.")
	}
	if cluster.ProxyURL != "" || cluster.TLSServerName != "" {
		return refuse("This context sets proxy-url or tls-server-name, which would make the VirtLens server connect somewhere other than the cluster address. Remove them.")
	}
	if cluster.InsecureSkipTLSVerify {
		return refuse("This context sets insecure-skip-tls-verify, so VirtLens could not check who it is talking to. Remove it and add certificate-authority-data.")
	}
	if u, err := url.Parse(cluster.Server); err != nil || u.Scheme != "https" || u.Host == "" {
		return refuse("The cluster address in this context must start with https://.")
	}
	return nil
}

// HTTPClient returns an HTTP client that carries the credentials in cfg and
// refuses to write.
func HTTPClient(cfg *rest.Config) (*http.Client, error) { return rest.HTTPClientFor(cfg) }

// Identify asks the cluster who the credentials belong to, with a
// SelfSubjectReview. The cluster, not VirtLens, decides the name and groups.
func Identify(ctx context.Context, cfg *rest.Config) (session.User, error) {
	client, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return session.User{}, refuse("VirtLens cannot build a connection from these details.")
	}
	ctx, cancel := context.WithTimeout(ctx, identifyTimeout)
	defer cancel()
	res, err := client.AuthenticationV1().SelfSubjectReviews().Create(ctx, &authv1.SelfSubjectReview{}, metav1.CreateOptions{})
	if err != nil {
		return session.User{}, explain(cfg.BearerToken, err)
	}
	if res.Status.UserInfo.Username == "" {
		// A reply with no user is not an answer from a Kubernetes API server, however it was dressed.
		return session.User{}, unreachable(cfg.BearerToken, "the address answered the SelfSubjectReview without naming a user")
	}
	return session.User{Name: res.Status.UserInfo.Username, Groups: res.Status.UserInfo.Groups}, nil
}

// Unreachable is the one message for every sign-in reply that does not come from
// a Kubernetes API server: a closed port, a slow host, a bad certificate, a page
// from a web server, JSON that is not a Kubernetes answer. Telling them apart
// would let a person use VirtLens to probe what the server can reach.
const Unreachable = "VirtLens could not sign in to that address. Check the address and that the cluster's certificate is trusted."

// IsUnreachable says whether err is the Unreachable message.
func IsUnreachable(err error) bool {
	var ue *UserError
	return errors.As(err, &ue) && ue.Msg == Unreachable
}

func unreachable(token, detail string) error {
	if token != "" {
		detail = strings.ReplaceAll(detail, token, "[token]")
	}
	return &UserError{Msg: Unreachable, Detail: detail}
}

// explain turns a failed call into a message that carries no credential and no
// raw error text. The raw text goes in Detail for the server's log, with the
// token removed. The specific messages for a rejected token or a missing
// SelfSubjectReview are given only when the address answered with a Kubernetes
// Status object: a 401 or 404 from any other web server says nothing about the
// token and must not look different from a closed port.
func explain(token string, err error) error {
	if apierrors.IsUnexpectedServerError(err) {
		return unreachable(token, err.Error())
	}
	switch {
	case apierrors.IsUnauthorized(err):
		return refuse("The cluster rejected this token. Check that it is current: tokens from oc whoami -t stop working after you sign out of the cluster or they expire.")
	case apierrors.IsForbidden(err):
		return refuse("The cluster would not tell VirtLens who this token belongs to (it refused a SelfSubjectReview). Ask the cluster's administrator whether signed-in users may create SelfSubjectReviews.")
	case apierrors.IsNotFound(err) || apierrors.IsMethodNotSupported(err):
		return refuse("This cluster does not offer SelfSubjectReview, which VirtLens needs to learn who you are. It needs Kubernetes 1.28 or later.")
	}
	return unreachable(token, err.Error())
}

// Resource is a kind of object the collector reads: its API group and its
// plural resource name, for example kubevirt.io and virtualmachines. Namespace
// is set for a kind that is read in one namespace only; it is then asked about
// in that namespace and not cluster-wide. ObjectName is set for a kind that is one named
// object, which VirtLens reads with a GET: the right asked about is then get on that
// object, not list.
type Resource struct{ Group, Name, Namespace, ObjectName string }

type reviewKey struct{}

// AllowReviews marks a request context as one that may make a
// SelfSubjectAccessReview. Only the full-read check does; every other request
// made with a session client is refused if it is a SelfSubjectAccessReview.
func AllowReviews(ctx context.Context) context.Context {
	return context.WithValue(ctx, reviewKey{}, true)
}

// CanListEverything asks the cluster, with the user's own credentials and a
// SelfSubjectAccessReview per kind, whether the user may list every kind in
// every namespace. That is the full-read check: users who pass it share one
// cluster snapshot. A kind that is one named object is asked about by get on it. A failed check is an error, never "yes".
func CanListEverything(ctx context.Context, cfg *rest.Config, kinds []Resource) (bool, error) {
	jsonCfg := rest.CopyConfig(cfg)
	jsonCfg.ContentType = "application/json"
	client, err := kubernetes.NewForConfig(jsonCfg)
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(AllowReviews(ctx), identifyTimeout)
	defer cancel()
	for _, k := range kinds {
		review := &authzv1.SelfSubjectAccessReview{Spec: authzv1.SelfSubjectAccessReviewSpec{
			ResourceAttributes: &authzv1.ResourceAttributes{Verb: verbFor(k), Group: k.Group, Resource: k.Name, Namespace: k.Namespace, Name: k.ObjectName},
		}}
		res, err := client.AuthorizationV1().SelfSubjectAccessReviews().Create(ctx, review, metav1.CreateOptions{})
		if err != nil {
			return false, err
		}
		if !res.Status.Allowed {
			return false, nil
		}
	}
	return true, nil
}

func verbFor(k Resource) string {
	if k.ObjectName != "" {
		return "get"
	}
	return "list"
}

// CanReadClusterMetrics asks the cluster, with the user's own credentials, whether
// they may read cluster-wide metrics: a SelfSubjectAccessReview for get on
// monitoring.coreos.com prometheuses/api (named k8s) in openshift-monitoring.
// That is what the Thanos querier's web port (9091) checks for each request
// (cluster-monitoring-operator, assets/thanos-querier/kube-rbac-proxy-web-secret.yaml),
// and what the cluster-monitoring-view role grants. A failed check is an error,
// never "yes".
func CanReadClusterMetrics(ctx context.Context, cfg *rest.Config) (bool, error) {
	return canGetMonitoringAPI(ctx, cfg, "prometheuses", "k8s")
}

// CanReadAlertmanager asks the cluster, with the user's own credentials, whether
// they may read Alertmanager: a SelfSubjectAccessReview for get on
// monitoring.coreos.com alertmanagers/api (named main) in openshift-monitoring,
// which is what Alertmanager's web port (9094) checks for each request
// (cluster-monitoring-operator, the alertmanager-main kube-rbac-proxy-web
// configuration) and what the monitoring-alertmanager-view role grants. A failed
// check is an error, never "yes".
func CanReadAlertmanager(ctx context.Context, cfg *rest.Config) (bool, error) {
	return canGetMonitoringAPI(ctx, cfg, "alertmanagers", "main")
}

func canGetMonitoringAPI(ctx context.Context, cfg *rest.Config, resource, name string) (bool, error) {
	jsonCfg := rest.CopyConfig(cfg)
	jsonCfg.ContentType = "application/json"
	client, err := kubernetes.NewForConfig(jsonCfg)
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(AllowReviews(ctx), identifyTimeout)
	defer cancel()
	review := &authzv1.SelfSubjectAccessReview{Spec: authzv1.SelfSubjectAccessReviewSpec{
		ResourceAttributes: &authzv1.ResourceAttributes{
			Verb: "get", Group: "monitoring.coreos.com", Resource: resource, Subresource: "api", Name: name, Namespace: "openshift-monitoring",
		},
	}}
	res, err := client.AuthorizationV1().SelfSubjectAccessReviews().Create(ctx, review, metav1.CreateOptions{})
	if err != nil {
		return false, err
	}
	return res.Status.Allowed, nil
}

// readOnly also refuses to follow a redirect. It lets a session client read, ask who the user is (SelfSubjectReview)
// and, when the request context carries AllowReviews, ask what the user may do
// (SelfSubjectAccessReview). It is the code-level form of "VirtLens never
// changes the cluster".
type readOnly struct{ next http.RoundTripper }

const (
	selfSubjectReviews       = "/apis/authentication.k8s.io/v1/selfsubjectreviews"
	selfSubjectAccessReviews = "/apis/authorization.k8s.io/v1/selfsubjectaccessreviews"
)

// WrappedRoundTripper lets client-go cancel a request through this wrapper.
func (r readOnly) WrappedRoundTripper() http.RoundTripper { return r.next }

func (r readOnly) RoundTrip(req *http.Request) (*http.Response, error) {
	switch {
	case req.Method == http.MethodGet || req.Method == http.MethodHead:
	case req.Method == http.MethodPost && req.URL.Path == selfSubjectReviews:
	case req.Method == http.MethodPost && req.URL.Path == selfSubjectAccessReviews && req.Context().Value(reviewKey{}) != nil:
	default:
		return nil, errors.New("virtlens is read-only: refused " + req.Method + " " + req.URL.Path)
	}
	// A request that is the follow-up to a redirect would carry the token to the address the redirect names.
	if req.Response != nil {
		return nil, errRedirect
	}
	res, err := r.next.RoundTrip(req)
	if err == nil && isRedirect(res.StatusCode) {
		_ = res.Body.Close()
		return nil, errRedirect
	}
	return res, err
}

// errRedirect is what a session client answers when the cluster's API replies with a redirect. VirtLens does not
// follow one, because the client would send the user's token to the address it names.
var errRedirect = errors.New("the cluster API answered with a redirect, which VirtLens does not follow because it would send your token to another address; give the address the API answers at")

func isRedirect(code int) bool {
	switch code {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	}
	return false
}
