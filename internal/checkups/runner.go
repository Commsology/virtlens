package checkups

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"
)

// Code says why a run or a delete was refused.
type Code string

// The reasons.
const (
	CodePermissions Code = "permissions-missing" // the service account, a role or a binding is not there
	CodeBusy        Code = "busy"                // a run is already going in the namespace
	CodeLimit       Code = "limit"               // the server's or the user's limit
	CodeForbidden   Code = "forbidden"           // the cluster refused the user
	CodeNotFound    Code = "not-found"           // no run of VirtLens's with that id
	CodeRunning     Code = "running"             // the run has not finished
	CodeFailed      Code = "failed"              // the cluster failed
	CodeInvalid     Code = "invalid"             // the namespace or the run id is not one VirtLens will act on
)

// Refusal is an error a person can act on. YAML, when set, is what to apply.
type Refusal struct {
	Code    Code
	Message string
	YAML    string
}

func (r *Refusal) Error() string { return r.Message }

// RunnerOptions are what a runner is made of. A zero field takes its default.
type RunnerOptions struct {
	Images          Images
	Log             *slog.Logger
	Now             func() time.Time
	NewRunID        func() string // ten lower-case hex digits
	MaxActive       int           // runs at once across the server [4]
	StartsPerMinute int           // runs one user may start in a minute [3]
	// Namespaces, when not empty, is the only namespaces a checkup may run or be deleted in.
	Namespaces []string
}

// Runner makes and deletes the objects of checkup runs, with the caller's credentials. It holds none of its own.
type Runner struct {
	images    Images
	log       *slog.Logger
	now       func() time.Time
	newID     func() string
	limits    *Limits
	perMinute int
	allowed   []string
	mu        sync.Mutex
	starts    map[string][]time.Time
}

// NewRunner builds a runner. It panics on an image that is not a plain reference: that is a mistake in how VirtLens
// was started, found when it starts.
func NewRunner(o RunnerOptions) *Runner {
	if o.Images == nil {
		o.Images = DefaultImages()
	}
	if err := o.Images.Validate(); err != nil {
		panic("checkups: " + err.Error())
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.NewRunID == nil {
		o.NewRunID = randomRunID
	}
	if o.MaxActive == 0 {
		o.MaxActive = 4
	}
	if o.StartsPerMinute == 0 {
		o.StartsPerMinute = 3
	}
	for _, ns := range o.Namespaces {
		if err := ValidateNamespace(ns); err != nil {
			panic("checkups: the allowed namespace " + ns + ": " + err.Error())
		}
	}
	return &Runner{allowed: slices.Clone(o.Namespaces), images: o.Images, log: o.Log, now: o.Now, newID: o.NewRunID, limits: NewLimits(o.MaxActive, o.Now), perMinute: o.StartsPerMinute, starts: map[string][]time.Time{}}
}

// Namespaces is the allow-list of namespaces, empty when a checkup may run in any the caller can read.
func (r *Runner) Namespaces() []string { return slices.Clone(r.allowed) }

// allows says whether the namespace is on the allow-list, or there is none.
func (r *Runner) allows(ns string) bool { return len(r.allowed) == 0 || slices.Contains(r.allowed, ns) }

// Images are the images this runner runs.
func (r *Runner) Images() Images { return r.images }

func randomRunID() string {
	b := make([]byte, 5)
	if _, err := rand.Read(b); err != nil {
		panic("no secure random source: " + err.Error())
	}
	return hex.EncodeToString(b)
}

var (
	configMapsGVR      = schema.GroupVersionResource{Version: "v1", Resource: "configmaps"}
	jobsGVR            = schema.GroupVersionResource{Group: "batch", Version: "v1", Resource: "jobs"}
	serviceAccountsGVR = schema.GroupVersionResource{Version: "v1", Resource: "serviceaccounts"}
	rolesGVR           = schema.GroupVersionResource{Group: "rbac.authorization.k8s.io", Version: "v1", Resource: "roles"}
	roleBindingsGVR    = schema.GroupVersionResource{Group: "rbac.authorization.k8s.io", Version: "v1", Resource: "rolebindings"}
)

func gvrOf(resource string) schema.GroupVersionResource {
	switch resource {
	case "serviceaccounts":
		return serviceAccountsGVR
	case "roles":
		return rolesGVR
	}
	return roleBindingsGVR
}

// Permissions states of one object.
const (
	permPresent = "present"
	permMissing = "missing"
	permUnknown = "not known"
)

// PermissionObject is one object a run depends on and whether the user's token finds it.
type PermissionObject struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	State  string `json:"state"`
	Detail string `json:"detail,omitempty"`
}

// Permissions is what the namespace has of what a run needs.
type Permissions struct {
	Namespace  string             `json:"namespace"`
	Objects    []PermissionObject `json:"objects"`
	AllPresent bool               `json:"allPresent"` // every object was found
	AnyMissing bool               `json:"anyMissing"` // at least one was looked for and is not there
	YAML       string             `json:"yaml"`
}

// Permissions looks, with the caller's own token, for each object a run's service account depends on. An object the
// caller may not read is "not known", never "missing": the run is not stopped for what nobody could check.
func (r *Runner) Permissions(ctx context.Context, cfg *rest.Config, kind Kind, namespace string) (Permissions, error) {
	out := Permissions{Namespace: namespace, AllPresent: true, YAML: PermissionsYAML(kind, namespace)}
	dc, err := dynamic.NewForConfig(cfg)
	if err != nil {
		return out, err
	}
	for _, n := range needed(kind) {
		o := PermissionObject{Kind: n.kind, Name: n.name}
		_, err := dc.Resource(gvrOf(n.resource)).Namespace(namespace).Get(ctx, n.name, metav1.GetOptions{})
		switch {
		case err == nil:
			o.State = permPresent
		case apierrors.IsNotFound(err):
			o.State, out.AnyMissing = permMissing, true
		case apierrors.IsForbidden(err), apierrors.IsUnauthorized(err):
			o.State, o.Detail = permUnknown, "your rights do not allow reading it"
		default:
			return out, err
		}
		if o.State != permPresent {
			out.AllPresent = false
		}
		out.Objects = append(out.Objects, o)
	}
	return out, nil
}

// Started is a run that was made.
type Started struct{ RunID, Namespace, ConfigMap, Job, Image string }

func (r *Runner) refuse(who string, ns string, c Code, msg, yaml string) *Refusal {
	r.log.Warn("checkup refused", "user", who, "namespace", ns, "reason", string(c))
	return &Refusal{Code: c, Message: msg, YAML: yaml}
}

func (r *Runner) startAllowed(who string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	recent := r.starts[who][:0]
	for _, t := range r.starts[who] {
		if now.Sub(t) < time.Minute {
			recent = append(recent, t)
		}
	}
	r.starts[who] = recent
	return len(recent) < r.perMinute
}

func (r *Runner) recordStart(who string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.starts[who] = append(r.starts[who], r.now())
}

// active says whether a Job is still going: it has no Complete or Failed condition that is true.
func active(job unstructured.Unstructured) bool {
	conds, _, _ := unstructured.NestedSlice(job.Object, "status", "conditions")
	for _, c := range conds {
		m, _ := c.(map[string]any)
		if (m["type"] == "Complete" || m["type"] == "Failed") && m["status"] == "True" {
			return false
		}
	}
	return true
}

// Start makes the ConfigMap and the Job of one run, with the caller's token, in the plan's namespace, after checking
// that nothing already runs there, that the service account, roles and bindings exist and that no limit is hit.
func (r *Runner) Start(ctx context.Context, cfg *rest.Config, who string, plan *Plan) (Started, error) {
	ns := plan.Namespace
	if err := ValidateNamespace(ns); err != nil {
		return Started{}, r.refuse(who, ns, CodeInvalid, err.Error(), "")
	}
	if !r.allows(ns) {
		return Started{}, r.refuse(who, ns, CodeInvalid, "Checkups on this VirtLens are limited to the namespaces its administrator named.", "")
	}
	if !r.startAllowed(who) {
		return Started{}, r.refuse(who, ns, CodeLimit, "You have started as many checkups as are allowed in a minute. Wait a minute and try again.", "")
	}
	dc, err := dynamic.NewForConfig(cfg)
	if err != nil {
		return Started{}, err
	}
	jobs, err := dc.Resource(jobsGVR).Namespace(ns).List(ctx, metav1.ListOptions{LabelSelector: ManagedByLabel + "=" + ManagedByValue})
	switch {
	case err == nil:
		running := false
		for _, j := range jobs.Items {
			running = running || active(j)
		}
		if running {
			return Started{}, r.refuse(who, ns, CodeBusy, "A checkup started by VirtLens is still running in "+ns+". Wait for it to finish.", "")
		}
		r.limits.ReleaseStale(ns, 20*time.Second)
	case apierrors.IsForbidden(err):
		// The user may not list Jobs: the in-memory reservation is then the only check.
	default:
		return Started{}, r.failed(who, ns, err)
	}
	perms, err := r.Permissions(ctx, cfg, plan.Kind, ns)
	if err != nil {
		return Started{}, r.failed(who, ns, err)
	}
	if perms.AnyMissing {
		return Started{}, r.refuse(who, ns, CodePermissions, "The namespace "+ns+" lacks what the checkup runs with: "+missingNames(perms.Objects)+". Apply the permissions shown, or ask an administrator to. VirtLens never makes service accounts, roles or role bindings.", perms.YAML)
	}
	runID := r.newID()
	until := r.now().Add(time.Duration(plan.TimeoutMinutes)*time.Minute + (jobGraceSeconds+60)*time.Second)
	err = r.limits.Reserve(ns, runID, until)
	if errors.Is(err, ErrServerBusy) {
		// A finished run gives its place back at once: look, with the caller's token, at the runs that hold one.
		r.freeFinished(ctx, dc)
		err = r.limits.Reserve(ns, runID, until)
	}
	if err != nil {
		code, msg := CodeLimit, ""
		switch {
		case errors.Is(err, ErrNamespaceBusy):
			code, msg = CodeBusy, err.Error()+". Wait for it to finish."
		default:
			n := len(r.limits.Held())
			msg = fmt.Sprintf("VirtLens is already running %d %s of the %d it is set to run at once. Try again when one has finished.", n, map[bool]string{true: "checkup", false: "checkups"}[n == 1], r.limits.Max())
		}
		return Started{}, r.refuse(who, ns, code, msg, "")
	}
	r.recordStart(who)
	cmObj, jobObj := plan.Build(runID)
	w, err := dynamic.NewForConfig(WriteConfig(cfg, ns))
	if err != nil {
		r.limits.Release(ns, runID)
		return Started{}, err
	}
	cm, err := w.Resource(configMapsGVR).Namespace(ns).Create(ctx, &unstructured.Unstructured{Object: cmObj}, metav1.CreateOptions{})
	if err != nil {
		r.limits.Release(ns, runID)
		return Started{}, r.failed(who, ns, err)
	}
	if _, err := w.Resource(jobsGVR).Namespace(ns).Create(ctx, &unstructured.Unstructured{Object: jobObj}, metav1.CreateOptions{}); err != nil {
		r.limits.Release(ns, runID)
		uid := cm.GetUID()
		if derr := w.Resource(configMapsGVR).Namespace(ns).Delete(ctx, cm.GetName(), metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid}}); derr != nil {
			r.log.Error("checkup input could not be removed after its Job failed", "namespace", ns, "run", runID, "error_type", fmt.Sprintf("%T", derr))
		}
		return Started{}, r.failed(who, ns, err)
	}
	name := plan.Name(runID)
	r.log.Info("checkup started", "user", who, "namespace", ns, "run", runID, "kind", string(plan.Kind), "image", plan.Image)
	return Started{RunID: runID, Namespace: ns, ConfigMap: name, Job: name, Image: plan.Image}, nil
}

// freeFinished gives back the place of each held run whose Job the caller can see has finished. A run whose Job cannot be
// listed by the caller is left alone, and so is one made less than 20 seconds ago whose Job may not be there yet.
func (r *Runner) freeFinished(ctx context.Context, dc dynamic.Interface) {
	for _, h := range r.limits.Held() {
		jobs, err := dc.Resource(jobsGVR).Namespace(h.Namespace).List(ctx, metav1.ListOptions{LabelSelector: RunLabel + "=" + h.RunID})
		if err != nil {
			continue
		}
		if len(jobs.Items) == 0 {
			if r.now().Sub(h.Since) >= 20*time.Second {
				r.limits.Release(h.Namespace, h.RunID)
			}
			continue
		}
		running := false
		for _, j := range jobs.Items {
			running = running || active(j)
		}
		if !running {
			r.limits.Release(h.Namespace, h.RunID)
		}
	}
}

// failed turns what the cluster said into a refusal: the cluster's own refusal of the user is shown as it is, because
// it names the right that is missing; anything else is logged by type and shown plainly.
func (r *Runner) failed(who, ns string, err error) error {
	if apierrors.IsForbidden(err) {
		return r.refuse(who, ns, CodeForbidden, "The cluster refused: "+err.Error(), "")
	}
	r.log.Error("checkup failed", "user", who, "namespace", ns, "error_type", fmt.Sprintf("%T", err))
	return &Refusal{Code: CodeFailed, Message: "The cluster could not do that. Nothing was left behind. Try again, or look at VirtLens's log."}
}

// Deleted is what Delete removed.
type Deleted struct{ Objects []string }

// Delete removes the Job and the ConfigMap of one run VirtLens made. It lists them by the run id, keeps only those that
// carry the managed-by label and that id, refuses a run that is still going, and deletes each with its uid as a
// precondition. The write guard lets through only a name VirtLens made.
func (r *Runner) Delete(ctx context.Context, cfg *rest.Config, who, namespace, runID string) (Deleted, error) {
	if err := ValidateNamespace(namespace); err != nil {
		return Deleted{}, r.refuse(who, namespace, CodeInvalid, err.Error(), "")
	}
	if !r.allows(namespace) {
		return Deleted{}, r.refuse(who, namespace, CodeInvalid, "Checkups on this VirtLens are limited to the namespaces its administrator named.", "")
	}
	if !runIDRE.MatchString(runID) {
		return Deleted{}, r.refuse(who, namespace, CodeInvalid, "A run id is ten lower-case hexadecimal digits.", "")
	}
	dc, err := dynamic.NewForConfig(cfg)
	if err != nil {
		return Deleted{}, err
	}
	own := func(res schema.GroupVersionResource) ([]unstructured.Unstructured, error) {
		list, err := dc.Resource(res).Namespace(namespace).List(ctx, metav1.ListOptions{LabelSelector: RunLabel + "=" + runID})
		if err != nil {
			return nil, err
		}
		var kept []unstructured.Unstructured
		for _, o := range list.Items {
			if l := o.GetLabels(); l[ManagedByLabel] == ManagedByValue && l[RunLabel] == runID {
				kept = append(kept, o)
			}
		}
		return kept, nil
	}
	cms, err := own(configMapsGVR)
	if err != nil {
		return Deleted{}, r.failed(who, namespace, err)
	}
	jobs, err := own(jobsGVR)
	if err != nil {
		return Deleted{}, r.failed(who, namespace, err)
	}
	if len(cms)+len(jobs) == 0 {
		return Deleted{}, r.refuse(who, namespace, CodeNotFound, "VirtLens started no run with that id in "+namespace+".", "")
	}
	started := false
	for _, c := range cms {
		d, _ := c.Object["data"].(map[string]any)
		started = started || d["status.startTimestamp"] != nil && d["status.completionTimestamp"] == nil
	}
	for _, j := range jobs {
		if started && active(j) {
			return Deleted{}, r.refuse(who, namespace, CodeRunning, "That checkup is still running. Deleting it now would stop it before it removes the VMs it made. Wait for it to finish or time out.", "")
		}
	}
	w, err := dynamic.NewForConfig(WriteConfig(cfg, namespace))
	if err != nil {
		return Deleted{}, err
	}
	var out Deleted
	background := metav1.DeletePropagationBackground
	remove := func(res schema.GroupVersionResource, kind string, o unstructured.Unstructured) error {
		uid := o.GetUID()
		err := w.Resource(res).Namespace(namespace).Delete(ctx, o.GetName(), metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid}, PropagationPolicy: &background})
		if err == nil {
			out.Objects = append(out.Objects, kind+"/"+o.GetName())
		}
		return err
	}
	for _, j := range jobs {
		if err := remove(jobsGVR, "Job", j); err != nil {
			return out, r.failed(who, namespace, err)
		}
	}
	for _, c := range cms {
		if err := remove(configMapsGVR, "ConfigMap", c); err != nil {
			return out, r.failed(who, namespace, err)
		}
	}
	r.limits.Release(namespace, runID)
	r.log.Info("checkup deleted", "user", who, "namespace", namespace, "run", runID, "objects", strings.Join(out.Objects, ","))
	return out, nil
}
