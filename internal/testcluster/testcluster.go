// Package testcluster is a fake Kubernetes API server for tests. It speaks
// just enough of the real protocol for VirtLens: discovery, paged lists of
// VMs and VMIs, the OpenShift projects list, and the three self-review POSTs.
// It records every request and fails the test on any other write, which is how
// the "VirtLens never changes a cluster" rule is enforced from the outside.
package testcluster

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Resource names of the kinds the fake serves.
const (
	VMs  = "virtualmachines"
	VMIs = "virtualmachineinstances"
)

// User is one person the fake cluster knows, by bearer token.
type User struct {
	Name   string
	Groups []string
	// All lets the user list VMs and VMIs in every namespace. Otherwise they may
	// list them only in Namespaces.
	All        bool
	Namespaces []string
	// Forbidden names resources ("virtualmachineinstances") the user may never list.
	Forbidden []string
	// ListNamespaces lets a user who is not All list namespaces (plain Kubernetes).
	ListNamespaces bool
	// ClusterMetrics lets the user read cluster-wide metrics: get on
	// monitoring.coreos.com prometheuses/api in openshift-monitoring.
	ClusterMetrics bool
	// ClusterWide names cluster-scoped or all-namespace resources the user may
	// list although they are not All.
	ClusterWide []string
	// Create names the namespaces where the user may create and delete the two kinds
	// a checkup run makes, ConfigMaps and Jobs. It has an effect only on a cluster that
	// was told AllowCheckupWrites.
	Create []string
}

// Review is one SelfSubjectAccessReview the fake received: the right a user's token was checked for.
type Review struct{ Token, Verb, Group, Resource, Namespace, Name string }

// Reviews returns the access reviews received, in order of arrival.
func (c *Cluster) Reviews() []Review {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Review(nil), c.reviews...)
}

// FailPath makes every GET of path answer with the HTTP status code, or, with code 0, never answer (until the
// request is given up).
func (c *Cluster) FailPath(path string, code int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.failing == nil {
		c.failing = map[string]int{}
	}
	c.failing[path] = code
}

// kindDef is a resource the fake serves.
type kindDef struct {
	group, version, plural, kind string
	namespaced                   bool
}

// Call is one request the fake received.
type Call struct {
	Method, Path, Query, Token string
	At                         time.Time
}

// Cluster is the fake API server.
type Cluster struct {
	*httptest.Server
	t *testing.T

	mu          sync.Mutex
	users       map[string]User
	vms         map[string]map[string]map[string]map[string]any // resource -> ns -> name -> object
	kubevirt    bool
	defs        []kindDef
	expire      int
	blackhole   bool
	stop        chan struct{}
	openshift   bool
	delay       time.Duration
	calls       []Call
	violations  []string
	guests      map[string]string // "<ns>/<name>/<subresource>" -> the JSON the guest agent's answer holds
	graphs      map[string]string // "<ns>/<name>" -> the JSON the VM's objectgraph subresource holds; nil: the feature gate is off
	podLogs     map[string]string // "<ns>/<pod>" -> the log the pod's log subresource serves
	quiet       bool
	inflight    int
	maxInflight int

	reviews []Review
	failing map[string]int // path -> status; 0 hangs until the request ends

	checkupWrites bool
	failJobs      bool
	nextUID       int
	deleteUIDs    map[string]string // path of a delete -> the uid its options required
}

// New starts a fake cluster with KubeVirt installed and no users or VMs.
func New(t *testing.T) *Cluster {
	t.Helper()
	c := &Cluster{t: t, users: map[string]User{}, kubevirt: true, stop: make(chan struct{}), vms: map[string]map[string]map[string]map[string]any{VMs: {}, VMIs: {}}}
	c.Server = httptest.NewTLSServer(http.HandlerFunc(c.serve))
	t.Cleanup(c.Close)
	t.Cleanup(func() { close(c.stop) }) // runs before Close, so a held request cannot block it
	return c
}

// AddUser registers a bearer token.
func (c *Cluster) AddUser(token string, u User) *Cluster {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.users[token] = u
	return c
}

// Define makes the cluster serve another resource (served as kind, in group/version).
// Objects are added with Add.
func (c *Cluster) Define(group, version, plural, kind string, namespaced bool) *Cluster {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.defs = append(c.defs, kindDef{group, version, plural, kind, namespaced})
	if c.vms[plural] == nil {
		c.vms[plural] = map[string]map[string]map[string]any{}
	}
	return c
}

// Add stores an object of a defined resource (ns is empty for a cluster-scoped one).
func (c *Cluster) Add(plural, ns, name string, obj map[string]any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	md, _ := obj["metadata"].(map[string]any)
	if md == nil {
		md = map[string]any{}
		obj["metadata"] = md
	}
	md["name"], md["namespace"] = name, ns
	c.put(plural, ns, name, obj)
}

// ExpireContinue makes the next n requests that carry a continue token answer
// 410 Gone, as the API server does when a paged list outlives its snapshot.
func (c *Cluster) ExpireContinue(n int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.expire = n
}

// Blackhole makes the cluster accept requests and never answer them.
func (c *Cluster) Blackhole() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.blackhole = true
}

// WithoutKubeVirt makes the cluster stop serving kubevirt.io/v1.
func (c *Cluster) WithoutKubeVirt() *Cluster {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.kubevirt = false
	return c
}

// AsOpenShift makes the cluster serve the projects API.
func (c *Cluster) AsOpenShift() *Cluster {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.openshift = true
	return c
}

// SetDelay makes every list answer take d (or until the caller gives up).
func (c *Cluster) SetDelay(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.delay = d
}

// AddVM adds a VM, and a running instance on node when node is not empty. The
// stored VM carries the bulk a real one does (managedFields, the last-applied
// annotation) so tests can see it trimmed.
func (c *Cluster) AddVM(ns, name, node string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	vm := map[string]any{
		"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachine",
		"metadata": map[string]any{
			"name": name, "namespace": ns,
			"managedFields": []any{map[string]any{"manager": "kubectl", "operation": "Update"}},
			"annotations": map[string]any{
				"kubectl.kubernetes.io/last-applied-configuration": strings.Repeat("{}", 100),
				"example.com/keep": "yes",
			},
		},
		"spec":   map[string]any{"runStrategy": "Always"},
		"status": map[string]any{"printableStatus": "Running"},
	}
	c.put(VMs, ns, name, vm)
	if node != "" {
		c.put(VMIs, ns, name, map[string]any{
			"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachineInstance",
			"metadata": map[string]any{"name": name, "namespace": ns, "managedFields": []any{map[string]any{"manager": "virt-controller"}}},
			"status":   map[string]any{"nodeName": node},
		})
	}
}

// LabelVM sets the labels of a VM that AddVM made.
func (c *Cluster) LabelVM(ns, name string, labels map[string]any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	vm := c.vms[VMs][ns][name]
	if vm == nil {
		c.t.Fatalf("testcluster: no VM %s/%s to label", ns, name)
	}
	vm["metadata"].(map[string]any)["labels"] = labels
}

// AddGuest makes the instance's guest agent connected and gives it the three
// answers the guest subresources serve (filesystemlist, userlist, guestosinfo),
// as JSON. The instance must exist.
func (c *Cluster) AddGuest(ns, name, fileSystems, users, osInfo string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.guests == nil {
		c.guests = map[string]string{}
	}
	id := ns + "/" + name + "/"
	c.guests[id+"filesystemlist"], c.guests[id+"userlist"], c.guests[id+"guestosinfo"] = fileSystems, users, osInfo
	vmi := c.vms[VMIs][ns][name]
	if vmi == nil {
		c.t.Fatalf("testcluster: no instance %s/%s to give a guest agent", ns, name)
	}
	vmi["status"].(map[string]any)["conditions"] = []any{map[string]any{"type": "AgentConnected", "status": "True"}}
}

// AddObjectGraph turns the cluster's ObjectGraph feature gate on and gives one
// VM's objectgraph subresource its answer, as JSON. With no call the gate is off
// and the subresource answers 400, as the lab does. The VM must exist.
func (c *Cluster) AddObjectGraph(ns, name, graph string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.vms[VMs][ns][name] == nil {
		c.t.Fatalf("testcluster: no VM %s/%s to give an object graph", ns, name)
	}
	if c.graphs == nil {
		c.graphs = map[string]string{}
	}
	c.graphs[ns+"/"+name] = graph
}

// objectGraph serves virtualmachines/<name>/objectgraph: 400 with KubeVirt's
// message while the gate is off, 403 to a user forbidden "virtualmachines/objectgraph".
func (c *Cluster) objectGraph(w http.ResponseWriter, user User, ns, name string) {
	if !user.mayGet(VMs+"/objectgraph", ns) {
		status(w, http.StatusForbidden, "Forbidden", fmt.Sprintf("User %q cannot get virtualmachines/objectgraph in namespace %q", user.Name, ns))
		return
	}
	c.mu.Lock()
	gateOn := c.graphs != nil
	body, ok := c.graphs[ns+"/"+name]
	c.mu.Unlock()
	switch {
	case !gateOn:
		status(w, http.StatusBadRequest, "BadRequest", "ObjectGraph feature gate not enabled: Unable to return object graph.")
	case !ok:
		status(w, http.StatusNotFound, "NotFound", fmt.Sprintf("virtualmachine.kubevirt.io %q not found", name))
	default:
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}
}

// guest serves one guest subresource of an instance, in the namespace the path
// names, to a user who may read that namespace and is not forbidden the
// subresource (as "virtualmachineinstances/<subresource>" in Forbidden).
func (c *Cluster) guest(w http.ResponseWriter, r *http.Request, user User) {
	rest := strings.TrimPrefix(r.URL.Path, "/apis/subresources.kubevirt.io/v1/namespaces/")
	parts := strings.Split(rest, "/")
	if len(parts) == 4 && parts[1] == VMs && parts[3] == "objectgraph" {
		c.objectGraph(w, user, parts[0], parts[2])
		return
	}
	if len(parts) != 4 || parts[1] != VMIs {
		status(w, http.StatusNotFound, "NotFound", "not found")
		return
	}
	ns, name, sub := parts[0], parts[2], parts[3]
	if !user.mayGet(VMIs+"/"+sub, ns) {
		status(w, http.StatusForbidden, "Forbidden", fmt.Sprintf("User %q cannot get virtualmachineinstances/%s in namespace %q", user.Name, sub, ns))
		return
	}
	c.mu.Lock()
	body, ok := c.guests[ns+"/"+name+"/"+sub]
	c.mu.Unlock()
	if !ok {
		status(w, http.StatusConflict, "Conflict", "VMI does not have guest agent connected")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(body))
}

// AddPodLog gives a pod the log its log subresource serves, as text. A read
// with tailLines gets that many of the last lines, as the real API gives.
func (c *Cluster) AddPodLog(ns, pod, text string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.podLogs == nil {
		c.podLogs = map[string]string{}
	}
	c.podLogs[ns+"/"+pod] = text
}

// podLog serves one pod's log to a user who may read that namespace and is not
// forbidden "pods/log".
func (c *Cluster) podLog(w http.ResponseWriter, r *http.Request, user User, ns, pod string) {
	if !user.mayGet("pods/log", ns) {
		status(w, http.StatusForbidden, "Forbidden", fmt.Sprintf("User %q cannot get pods/log in namespace %q", user.Name, ns))
		return
	}
	c.mu.Lock()
	text, ok := c.podLogs[ns+"/"+pod]
	c.mu.Unlock()
	if !ok {
		status(w, http.StatusNotFound, "NotFound", fmt.Sprintf("pods %q not found", pod))
		return
	}
	if n, err := strconv.Atoi(r.URL.Query().Get("tailLines")); err == nil && n >= 0 {
		lines := strings.SplitAfter(text, "\n")
		if len(lines) > 0 && lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
		if len(lines) > n {
			lines = lines[len(lines)-n:]
		}
		text = strings.Join(lines, "")
	}
	w.Header().Set("Content-Type", "text/plain")
	_, _ = w.Write([]byte(text))
}

func (c *Cluster) put(res, ns, name string, obj map[string]any) {
	if c.vms[res][ns] == nil {
		c.vms[res][ns] = map[string]map[string]any{}
	}
	c.vms[res][ns][name] = obj
}

// Calls returns every request received so far.
func (c *Cluster) Calls() []Call {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Call(nil), c.calls...)
}

// Lists counts the list requests for a resource ("virtualmachines"), pages included.
func (c *Cluster) Lists(resource string) int {
	n := 0
	for _, call := range c.Calls() {
		if call.Method == http.MethodGet && strings.HasSuffix(call.Path, "/"+resource) {
			n++
		}
	}
	return n
}

// RecordViolationsOnly stops a refused write from failing the test. Only the
// test of the fake itself, which sends forbidden writes on purpose, uses it.
func (c *Cluster) RecordViolationsOnly() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.quiet = true
}

// MaxInFlight is the most list requests the cluster ever served at once.
func (c *Cluster) MaxInFlight() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.maxInflight
}

// AddVMs adds n VMs named prefix-0000... in a namespace, each with an instance.
func (c *Cluster) AddVMs(ns, prefix string, n int) {
	for i := range n {
		c.AddVM(ns, fmt.Sprintf("%s-%04d", prefix, i), "node-1")
	}
}

// Violations lists every write the cluster refused.
func (c *Cluster) Violations() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.violations...)
}

// Fingerprint is a short hash of the cluster's certificate, for tests that
// need two different trust roots.
func (c *Cluster) Fingerprint() string {
	return fmt.Sprintf("%x", sha256.Sum256(c.Certificate().Raw))[:8]
}

func status(w http.ResponseWriter, code int, reason, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"kind": "Status", "apiVersion": "v1", "status": "Failure", "message": msg, "reason": reason, "code": code,
	})
}

func send(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (c *Cluster) serve(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	c.mu.Lock()
	c.calls = append(c.calls, Call{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Token: token, At: time.Now()})
	user, known := c.users[token]
	delay, hole := c.delay, c.blackhole
	c.mu.Unlock()
	if hole {
		select {
		case <-r.Context().Done():
		case <-c.stop:
		}
		return
	}
	if !known {
		status(w, http.StatusUnauthorized, "Unauthorized", "Unauthorized")
		return
	}
	if r.Method != http.MethodGet {
		c.write(w, r, user)
		return
	}
	c.mu.Lock()
	code, failing := c.failing[r.URL.Path]
	c.mu.Unlock()
	if failing {
		if code == 0 {
			select {
			case <-r.Context().Done():
			case <-c.stop:
			}
			return
		}
		status(w, code, "InternalError", "failed on purpose")
		return
	}
	if strings.HasPrefix(r.URL.Path, "/apis/subresources.kubevirt.io/v1/namespaces/") {
		c.guest(w, r, user)
		return
	}
	if rest, ok := strings.CutPrefix(r.URL.Path, "/api/v1/namespaces/"); ok {
		if parts := strings.Split(rest, "/"); len(parts) == 4 && parts[1] == "pods" && parts[3] == "log" {
			c.podLog(w, r, user, parts[0], parts[2])
			return
		}
	}
	switch r.URL.Path {
	case "/apis/project.openshift.io/v1":
		c.discovery(w, "project.openshift.io/v1", c.openshift, []map[string]any{
			{"name": "projects", "namespaced": false, "kind": "Project", "verbs": []string{"list"}},
		})
	case "/apis/project.openshift.io/v1/projects":
		c.names(w, r, user, "ProjectList", "project.openshift.io/v1", "Project", true)
	case "/api/v1/namespaces":
		c.names(w, r, user, "NamespaceList", "v1", "Namespace", user.ListNamespaces)
	default:
		if r.URL.Path == "/api/v1" {
			var res []map[string]any
			for _, d := range c.allDefs() {
				if d.group == "" && d.version == "v1" {
					res = append(res, map[string]any{"name": d.plural, "namespaced": d.namespaced, "kind": d.kind, "verbs": []string{"get", "list"}})
				}
			}
			c.discovery(w, "v1", len(res) > 0, res)
			return
		}
		if gv, ok := strings.CutPrefix(r.URL.Path, "/apis/"); ok && strings.Count(gv, "/") == 1 {
			var res []map[string]any
			for _, d := range c.allDefs() {
				if d.group+"/"+d.version == gv {
					res = append(res, map[string]any{"name": d.plural, "namespaced": d.namespaced, "kind": d.kind, "verbs": []string{"get", "list"}})
				}
			}
			c.discovery(w, gv, len(res) > 0, res)
			return
		}
		c.list(w, r, user, delay)
	}
}

// allDefs is every resource the cluster serves now: KubeVirt's two (unless
// switched off) and any defined by a test.
func (c *Cluster) allDefs() []kindDef {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []kindDef
	if c.kubevirt {
		out = append(out,
			kindDef{"kubevirt.io", "v1", VMs, "VirtualMachine", true},
			kindDef{"kubevirt.io", "v1", VMIs, "VirtualMachineInstance", true})
	}
	return append(out, c.defs...)
}

func (c *Cluster) discovery(w http.ResponseWriter, gv string, served bool, res []map[string]any) {
	if !served {
		status(w, http.StatusNotFound, "NotFound", "the server could not find the requested resource")
		return
	}
	send(w, map[string]any{"kind": "APIResourceList", "apiVersion": "v1", "groupVersion": gv, "resources": res})
}

// write handles every non-GET. Exactly three POSTs are allowed: the reviews a
// user may make about themselves. Anything else is a violation of "VirtLens
// never changes a cluster" and fails the test.
func (c *Cluster) write(w http.ResponseWriter, r *http.Request, user User) {
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/apis/authentication.k8s.io/v1/selfsubjectreviews":
		send(w, map[string]any{
			"kind": "SelfSubjectReview", "apiVersion": "authentication.k8s.io/v1",
			"status": map[string]any{"userInfo": map[string]any{"username": user.Name, "groups": user.Groups}},
		})
	case r.Method == http.MethodPost && r.URL.Path == "/apis/authorization.k8s.io/v1/selfsubjectaccessreviews":
		var in struct {
			Spec struct {
				ResourceAttributes struct{ Verb, Group, Resource, Subresource, Namespace, Name string }
			} `json:"spec"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		ra := in.Spec.ResourceAttributes
		c.mu.Lock()
		c.reviews = append(c.reviews, Review{Token: strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), Verb: ra.Verb, Group: ra.Group, Resource: ra.Resource, Namespace: ra.Namespace, Name: ra.Name})
		c.mu.Unlock()
		send(w, map[string]any{
			"kind": "SelfSubjectAccessReview", "apiVersion": "authorization.k8s.io/v1",
			"spec":   map[string]any{"resourceAttributes": map[string]any{"verb": ra.Verb, "group": ra.Group, "resource": ra.Resource, "namespace": ra.Namespace, "name": ra.Name}},
			"status": map[string]any{"allowed": allowedBy(user, ra.Verb, ra.Group, ra.Resource, ra.Subresource, ra.Namespace, ra.Name)},
		})
	case r.Method == http.MethodPost && r.URL.Path == "/apis/authorization.k8s.io/v1/selfsubjectrulesreviews":
		send(w, map[string]any{
			"kind": "SelfSubjectRulesReview", "apiVersion": "authorization.k8s.io/v1",
			"status": map[string]any{"resourceRules": []any{}, "nonResourceRules": []any{}, "incomplete": false},
		})
	case c.checkupWrite(w, r, user):
	default:
		msg := r.Method + " " + r.URL.Path
		c.mu.Lock()
		c.violations = append(c.violations, msg)
		quiet := c.quiet
		c.mu.Unlock()
		if !quiet {
			c.t.Errorf("the fake cluster received a write VirtLens must never make: %s", msg)
		}
		status(w, http.StatusMethodNotAllowed, "MethodNotAllowed", "writes are not allowed")
	}
}

// allowedBy answers a SelfSubjectAccessReview: the list right of the full-read
// check, and the cluster metrics right.
func allowedBy(u User, verb, group, resource, subresource, ns, name string) bool {
	if verb == "get" && group == "monitoring.coreos.com" && resource == "prometheuses" && subresource == "api" {
		return u.ClusterMetrics
	}
	if verb == "get" && name != "" && resource == "configmaps" {
		return u.mayGet(resource, ns)
	}
	return verb == "list" && u.mayList(resource, ns)
}

// mayGet is the right to read one resource (or "resource/subresource") in a namespace.
func (u User) mayGet(resource, ns string) bool { return u.mayList(resource, ns) }

func (u User) mayList(resource, ns string) bool {
	for _, f := range u.Forbidden {
		if f == resource {
			return false
		}
	}
	if u.All {
		return true
	}
	if ns == "" {
		for _, r := range u.ClusterWide {
			if r == resource {
				return true
			}
		}
		return false
	}
	for _, n := range u.Namespaces {
		if n == ns {
			return true
		}
	}
	return false
}

func (c *Cluster) allNamespaces() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	seen := map[string]bool{}
	for _, byNS := range c.vms {
		for ns := range byNS {
			seen[ns] = true
		}
	}
	var out []string
	for ns := range seen {
		out = append(out, ns)
	}
	sort.Strings(out)
	return out
}

func (c *Cluster) names(w http.ResponseWriter, _ *http.Request, user User, listKind, apiVersion, kind string, allowed bool) {
	if !allowed && !user.All {
		status(w, http.StatusForbidden, "Forbidden", kind+"s are forbidden")
		return
	}
	items := []any{}
	visible := user.Namespaces
	if user.All {
		visible = c.allNamespaces()
	}
	for _, ns := range visible {
		items = append(items, map[string]any{"apiVersion": apiVersion, "kind": kind, "metadata": map[string]any{"name": ns}})
	}
	send(w, map[string]any{"apiVersion": apiVersion, "kind": listKind, "metadata": map[string]any{"resourceVersion": "1"}, "items": items})
}

// list answers GET /apis/{group}/{version}[/namespaces/{ns}]/{plural}, paged by limit and continue.
func (c *Cluster) list(w http.ResponseWriter, r *http.Request, user User, delay time.Duration) {
	rest, ok := strings.CutPrefix(r.URL.Path, "/apis/")
	if core, isCore := strings.CutPrefix(r.URL.Path, "/api/"); !ok && isCore {
		rest, ok = "/"+core, true // the core group has no name: "/v1/..."
	}
	if !ok {
		status(w, http.StatusNotFound, "NotFound", "not found")
		return
	}
	parts := strings.Split(rest, "/") // group, version, [namespaces, ns,] plural [, name]
	ns := ""
	if (len(parts) == 5 || len(parts) == 6) && parts[2] == "namespaces" {
		ns, parts = parts[3], []string{parts[0], parts[1], parts[4]}
	}
	var def *kindDef
	if len(parts) == 3 {
		for _, d := range c.allDefs() {
			if d.group == parts[0] && d.version == parts[1] && d.plural == parts[2] {
				def = &d
				break
			}
		}
	}
	if def == nil {
		status(w, http.StatusNotFound, "NotFound", "not found")
		return
	}
	res := def.plural
	if !user.mayList(res, ns) {
		status(w, http.StatusForbidden, "Forbidden", fmt.Sprintf("%s.%s is forbidden: User %q cannot list resource %q", res, def.group, user.Name, res))
		return
	}
	c.mu.Lock()
	c.inflight++
	c.maxInflight = max(c.maxInflight, c.inflight)
	expire := r.URL.Query().Get("continue") != "" && c.expire > 0
	if expire {
		c.expire--
	}
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.inflight--
		c.mu.Unlock()
	}()
	if expire {
		status(w, http.StatusGone, "Expired", "The provided continue parameter is too old to display a consistent list result.")
		return
	}
	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-r.Context().Done():
			return
		}
	}
	if len(strings.Split(rest, "/")) == 6 && strings.Split(rest, "/")[2] == "namespaces" {
		c.getOne(w, def, ns, strings.Split(rest, "/")[5])
		return
	}
	selector := r.URL.Query().Get("labelSelector")
	c.mu.Lock()
	var all []map[string]any
	for n, objs := range c.vms[res] {
		if ns != "" && n != ns {
			continue
		}
		for _, o := range objs {
			if matchesSelector(o, selector) {
				all = append(all, o)
			}
		}
	}
	c.mu.Unlock()
	sort.Slice(all, func(i, j int) bool { return key(all[i]) < key(all[j]) })
	start, _ := strconv.Atoi(r.URL.Query().Get("continue"))
	end := len(all)
	if limit, _ := strconv.Atoi(r.URL.Query().Get("limit")); limit > 0 && start+limit < end {
		end = start + limit
	}
	meta := map[string]any{"resourceVersion": "1"}
	if end < len(all) {
		meta["continue"] = strconv.Itoa(end)
	}
	items := make([]any, 0, end-start)
	for _, o := range all[min(start, len(all)):end] {
		items = append(items, o)
	}
	send(w, map[string]any{"apiVersion": def.group + "/" + def.version, "kind": def.kind + "List", "metadata": meta, "items": items})
}

// matchesSelector understands the three forms VirtLens sends: "key=value", "key"
// alone, which matches any object that has the label, and "!key", which matches
// any object that does not.
func matchesSelector(o map[string]any, selector string) bool {
	if selector == "" {
		return true
	}
	if absent, negated := strings.CutPrefix(selector, "!"); negated {
		md, _ := o["metadata"].(map[string]any)
		labels, _ := md["labels"].(map[string]any)
		_, has := labels[absent]
		return !has
	}
	k, v, equals := strings.Cut(selector, "=")
	md, _ := o["metadata"].(map[string]any)
	labels, _ := md["labels"].(map[string]any)
	got, has := labels[k].(string)
	if !equals {
		return has
	}
	return got == v
}

func key(o map[string]any) string {
	m := o["metadata"].(map[string]any)
	return m["namespace"].(string) + "/" + m["name"].(string)
}

// SetPrintableStatus changes the status the VM reports, for a test that needs a
// VM in a state the health checks report.
func (c *Cluster) SetPrintableStatus(ns, name, status string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	vm := c.vms[VMs][ns][name]
	vm["status"] = map[string]any{"printableStatus": status}
}
