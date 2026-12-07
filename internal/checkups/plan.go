package checkups

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Request is everything a caller may say about a run. It has no image, command, service account or environment: those
// are fixed here, and a field that is not in this struct cannot reach the objects a run makes (the HTTP layer refuses
// unknown fields). Every text field is checked as a Kubernetes name and against what the caller can read.
type Request struct {
	Kind           Kind   `json:"kind"`
	Namespace      string `json:"namespace"`
	TimeoutMinutes int    `json:"timeoutMinutes,omitempty"`
	// Network latency.
	NetworkAttachmentDefinition   string `json:"networkAttachmentDefinition,omitempty"`
	SampleDurationSeconds         int    `json:"sampleDurationSeconds,omitempty"`
	MaxDesiredLatencyMilliseconds int    `json:"maxDesiredLatencyMilliseconds,omitempty"`
	SourceNode                    string `json:"sourceNode,omitempty"`
	TargetNode                    string `json:"targetNode,omitempty"`
	// Storage.
	StorageClass string `json:"storageClass,omitempty"`
}

// Problem is one reason a request cannot run, for the field it is about.
type Problem struct{ Field, Message string }

// Names is a list of names the caller may use. Read is false when VirtLens could not list them with the caller's
// rights, and Reason says why. All is true for a namespace list of a user who may read every namespace.
type Names struct {
	Read, All bool
	Names     []string
	Reason    string
}

func (n Names) has(v string) bool { return n.All || slices.Contains(n.Names, v) }

// Inputs is what the caller can read, from their own snapshot: where a check is validated against.
type Inputs struct {
	Namespaces, Nodes, StorageClasses Names
	// NADs holds "<namespace>/<name>".
	NADs Names
	// Allowed, when not empty, is the only namespaces a checkup may run in, set by whoever started VirtLens.
	Allowed []string
}

// InputsFrom reads the names a user may choose from out of their snapshot. A kind they cannot list, that the
// cluster does not serve or that a recording never listed is not an empty list: it is Read false, with the reason.
func InputsFrom(s *snapshot.Snapshot) Inputs {
	if s == nil {
		none := Names{Reason: "no inventory was read"}
		return Inputs{Namespaces: none, Nodes: none, StorageClasses: none, NADs: none}
	}
	list := func(id string, name func(snapshot.Object) string) Names {
		switch {
		case s.IsMissing(id):
			return Names{Reason: "the cluster does not serve " + id}
		case s.IsUnread(id):
			return Names{Reason: "the inventory never listed " + id}
		case s.Refused(id):
			return Names{Reason: s.NotListedBecause(id, "your rights do not allow listing "+id)}
		}
		out := Names{Read: true}
		for _, o := range s.Of(id) {
			out.Names = append(out.Names, name(o))
		}
		slices.Sort(out.Names)
		return out
	}
	plain := func(o snapshot.Object) string { return o.Str("metadata", "name") }
	in := Inputs{
		Nodes:          list(snapshot.ResNodes, plain),
		StorageClasses: list(snapshot.ResStorageClasses, plain),
		NADs: list(snapshot.ResNADs, func(o snapshot.Object) string {
			return o.Str("metadata", "namespace") + "/" + o.Str("metadata", "name")
		}),
	}
	if s.Scope.FullRead {
		in.Namespaces = Names{Read: true, All: true}
	} else {
		in.Namespaces = Names{Read: true, Names: slices.Clone(s.Scope.Namespaces)}
	}
	return in
}

var (
	labelRE     = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)
	subdomainRE = regexp.MustCompile(`^[a-z0-9]([-a-z0-9.]*[a-z0-9])?$`)
	runIDRE     = regexp.MustCompile(`^[0-9a-f]{10}$`)
)

// ValidateNamespace refuses anything that is not a Kubernetes namespace name, and every namespace the platform owns
// (kube-*, openshift and openshift-*) and default: a checkup makes VMs, and none belongs there.
func ValidateNamespace(ns string) error {
	switch {
	case ns == "":
		return errors.New("name a namespace")
	case len(ns) > 63 || !labelRE.MatchString(ns):
		return errors.New("a namespace name has 63 or fewer lower-case letters, digits and hyphens, and starts and ends with a letter or digit")
	case strings.HasPrefix(ns, "kube-") || ns == "openshift" || strings.HasPrefix(ns, "openshift-") || ns == "default":
		return fmt.Errorf("%s is a platform namespace; run checkups in a namespace of your own", ns)
	}
	return nil
}

const (
	defaultLatencyMinutes, maxLatencyMinutes = 5, 30
	defaultStorageMinutes, maxStorageMinutes = 10, 60
	maxSampleSeconds                         = 300
	maxLatencyMilliseconds                   = 60000
	jobGraceSeconds                          = 300
	jobTTLSeconds                            = 86400
)

// Plan is a request that passed every check, ready to be built into objects.
type Plan struct {
	Kind           Kind
	Title          string
	Namespace      string
	Image          string
	TimeoutMinutes int
	Request        Request
	info           info
}

// NewPlan checks the request against the caller's inputs and the images, and returns either a plan or every problem.
func NewPlan(req Request, in Inputs, images Images) (*Plan, []Problem) {
	var ps []Problem
	bad := func(field, format string, a ...any) { ps = append(ps, Problem{field, fmt.Sprintf(format, a...)}) }
	i, ok := infoFor(req.Kind)
	if !ok {
		bad("kind", "choose one of %s or %s", NetworkLatency, Storage)
		return nil, ps
	}
	if err := ValidateNamespace(req.Namespace); err != nil {
		bad("namespace", "%v", err)
	} else if len(in.Allowed) > 0 && !slices.Contains(in.Allowed, req.Namespace) {
		// The same answer for every other namespace, readable by the caller or not.
		bad("namespace", "checkups on this VirtLens are limited to the namespaces its administrator named")
	} else if !in.Namespaces.Read {
		bad("namespace", "VirtLens could not tell which namespaces you may use: %s", in.Namespaces.Reason)
	} else if !in.Namespaces.has(req.Namespace) {
		bad("namespace", "%s is not a namespace you can read", req.Namespace)
	}
	if req.TimeoutMinutes < 0 {
		bad("timeoutMinutes", "the timeout cannot be negative")
	}
	timeout, maxTimeout := defaultLatencyMinutes, maxLatencyMinutes
	if req.Kind == Storage {
		timeout, maxTimeout = defaultStorageMinutes, maxStorageMinutes
	}
	if req.TimeoutMinutes > maxTimeout {
		bad("timeoutMinutes", "the timeout is at most %d minutes", maxTimeout)
	}
	if req.TimeoutMinutes > 0 {
		timeout = req.TimeoutMinutes
	}
	switch req.Kind {
	case NetworkLatency:
		ps = append(ps, checkLatency(req, in, timeout)...)
		if req.StorageClass != "" {
			bad("storageClass", "the network latency checkup takes no storage class")
		}
	case Storage:
		ps = append(ps, checkStorage(req, in)...)
		for field, set := range map[string]bool{"networkAttachmentDefinition": req.NetworkAttachmentDefinition != "", "sampleDurationSeconds": req.SampleDurationSeconds != 0,
			"maxDesiredLatencyMilliseconds": req.MaxDesiredLatencyMilliseconds != 0, "sourceNode": req.SourceNode != "", "targetNode": req.TargetNode != ""} {
			if set {
				bad(field, "the storage checkup takes no network latency setting")
			}
		}
	}
	if len(ps) > 0 {
		return nil, ps
	}
	img := images[req.Kind]
	return &Plan{Kind: req.Kind, Title: i.title, Namespace: req.Namespace, Image: img, TimeoutMinutes: timeout, Request: req, info: i}, nil
}

func checkLatency(req Request, in Inputs, timeout int) []Problem {
	var ps []Problem
	bad := func(field, format string, a ...any) { ps = append(ps, Problem{field, fmt.Sprintf(format, a...)}) }
	switch {
	case req.NetworkAttachmentDefinition == "":
		bad("networkAttachmentDefinition", "choose the network the two VMs are attached to")
	case len(req.NetworkAttachmentDefinition) > 253 || !subdomainRE.MatchString(req.NetworkAttachmentDefinition):
		bad("networkAttachmentDefinition", "that is not a Kubernetes name")
	case !in.NADs.Read:
		bad("networkAttachmentDefinition", "VirtLens could not check this name against the networks you can read: %s", in.NADs.Reason)
	case !in.NADs.has(req.Namespace + "/" + req.NetworkAttachmentDefinition):
		bad("networkAttachmentDefinition", "%s is not a network attachment definition in %s that you can read; the checkup reads it from the namespace it runs in", req.NetworkAttachmentDefinition, req.Namespace)
	}
	if req.SampleDurationSeconds < 0 || req.SampleDurationSeconds > maxSampleSeconds {
		bad("sampleDurationSeconds", "the sample is between 1 and %d seconds", maxSampleSeconds)
	} else if req.SampleDurationSeconds > 0 && timeout*60 < req.SampleDurationSeconds+60 {
		bad("timeoutMinutes", "the timeout must be at least a minute longer than the sample of %d seconds", req.SampleDurationSeconds)
	}
	if req.MaxDesiredLatencyMilliseconds < 0 || req.MaxDesiredLatencyMilliseconds > maxLatencyMilliseconds {
		bad("maxDesiredLatencyMilliseconds", "the greatest latency you will accept is between 1 and %d milliseconds", maxLatencyMilliseconds)
	}
	switch {
	case req.SourceNode == "" && req.TargetNode == "":
	case req.SourceNode == "":
		bad("sourceNode", "name the source node as well as the target")
	case req.TargetNode == "":
		bad("targetNode", "name the target node as well as the source")
	default:
		node := func(field, v string) {
			switch {
			case len(v) > 253 || !subdomainRE.MatchString(v):
				bad(field, "that is not a Kubernetes name")
			case !in.Nodes.Read:
				bad(field, "VirtLens could not check this name against the nodes you can read: %s", in.Nodes.Reason)
			case !slices.Contains(in.Nodes.Names, v):
				bad(field, "%s is not a node you can read", v)
			}
		}
		node("sourceNode", req.SourceNode)
		node("targetNode", req.TargetNode)
		if req.SourceNode == req.TargetNode {
			bad("targetNode", "the source and the target are the same node")
		}
	}
	return ps
}

func checkStorage(req Request, in Inputs) []Problem {
	var ps []Problem
	bad := func(field, format string, a ...any) { ps = append(ps, Problem{field, fmt.Sprintf(format, a...)}) }
	switch c := req.StorageClass; {
	case c == "":
	case len(c) > 253 || !subdomainRE.MatchString(c):
		bad("storageClass", "that is not a Kubernetes name")
	case !in.StorageClasses.Read:
		bad("storageClass", "VirtLens could not check this name against the storage classes you can read: %s", in.StorageClasses.Reason)
	case !slices.Contains(in.StorageClasses.Names, c):
		bad("storageClass", "%s is not a storage class you can read", c)
	}
	return ps
}

// Name is the name of the ConfigMap and the Job of a run.
func (p *Plan) Name(runID string) string { return "virtlens-" + p.info.short + "-" + runID }

func (p *Plan) labels(runID string, withManager bool) map[string]any {
	l := map[string]any{TypeLabel: p.info.typeLabel}
	if withManager {
		l[ManagedByLabel], l[RunLabel] = ManagedByValue, runID
	}
	return l
}

// Build is the ConfigMap and the Job of a run, as the cluster takes them. Every value that came from the request
// has been checked as a name or a number; the image, service account, command and environment are fixed.
func (p *Plan) Build(runID string) (configMap, job map[string]any) {
	name := p.Name(runID)
	data := map[string]any{"spec.timeout": strconv.Itoa(p.TimeoutMinutes) + "m"}
	r := p.Request
	param := func(k, v string) { data["spec.param."+k] = v }
	switch p.Kind {
	case NetworkLatency:
		param("networkAttachmentDefinitionNamespace", p.Namespace)
		param("networkAttachmentDefinitionName", r.NetworkAttachmentDefinition)
		if r.SampleDurationSeconds > 0 {
			param("sampleDurationSeconds", strconv.Itoa(r.SampleDurationSeconds))
		}
		if r.MaxDesiredLatencyMilliseconds > 0 {
			param("maxDesiredLatencyMilliseconds", strconv.Itoa(r.MaxDesiredLatencyMilliseconds))
		}
		if r.SourceNode != "" {
			param("sourceNode", r.SourceNode)
			param("targetNode", r.TargetNode)
		}
	case Storage:
		if r.StorageClass != "" {
			param("storageClass", r.StorageClass)
		}
	}
	configMap = map[string]any{
		"apiVersion": "v1", "kind": "ConfigMap",
		"metadata": map[string]any{"name": name, "namespace": p.Namespace, "labels": p.labels(runID, true), "annotations": map[string]any{ImageAnnotation: p.Image}},
		"data":     data,
	}
	job = map[string]any{
		"apiVersion": "batch/v1", "kind": "Job",
		"metadata": map[string]any{"name": name, "namespace": p.Namespace, "labels": p.labels(runID, true)},
		"spec": map[string]any{
			"backoffLimit": int64(0), "ttlSecondsAfterFinished": int64(jobTTLSeconds), "activeDeadlineSeconds": int64(p.TimeoutMinutes*60 + jobGraceSeconds),
			"template": map[string]any{"spec": map[string]any{
				"serviceAccountName": p.info.serviceAccount, "restartPolicy": "Never",
				"containers": []any{map[string]any{
					"name": p.info.container, "image": p.Image, "imagePullPolicy": "IfNotPresent",
					"securityContext": map[string]any{
						"allowPrivilegeEscalation": false, "capabilities": map[string]any{"drop": []any{"ALL"}},
						"runAsNonRoot": true, "seccompProfile": map[string]any{"type": "RuntimeDefault"},
					},
					"env": []any{
						map[string]any{"name": "CONFIGMAP_NAMESPACE", "value": p.Namespace},
						map[string]any{"name": "CONFIGMAP_NAME", "value": name},
						map[string]any{"name": "POD_UID", "valueFrom": map[string]any{"fieldRef": map[string]any{"fieldPath": "metadata.uid"}}},
					},
				}},
			}},
		},
	}
	return configMap, job
}

// Canonical is the request in one form, so a confirmation of it cannot be used for another.
func (r Request) canonical() string {
	b, _ := json.Marshal(r)
	return string(b)
}

// PlannedObject is one object a run makes, named as it will be, except for the run id, which is chosen at the start.
type PlannedObject struct{ Kind, Name, Purpose string }

// Objects are the two objects a run makes. The name carries "<run id>" until the run starts.
func (p *Plan) Objects() []PlannedObject {
	name := p.Name("<run id>")
	return []PlannedObject{
		{"ConfigMap", name, "holds the checkup's input, and is where the checkup writes its result"},
		{"Job", name, "runs the checkup image once, as the service account " + p.info.serviceAccount},
	}
}

// ServiceAccount is the account the Job runs as.
func (p *Plan) ServiceAccount() string { return p.info.serviceAccount }

// Notes say, in plain words, what running this checkup does, for the confirmation a person reads.
func (p *Plan) Notes() []string {
	what := "two small virtual machines, which it removes again"
	if p.Kind == Storage {
		what = "virtual machines, data volumes, claims and snapshots, moves one VM between nodes, and removes them again"
	}
	return []string{
		fmt.Sprintf("VirtLens makes one ConfigMap and one Job in %s, with your own token. The Job runs the image shown, as the service account %s, and that service account makes %s in %s.", p.Namespace, p.info.serviceAccount, what, p.Namespace),
		"The Job stops after its timeout and the cluster removes it a day after it finishes. The ConfigMap holds the result and stays until you delete the run here. VirtLens deletes only a run it started, and only the ConfigMap and the Job of that run.",
		"VirtLens never makes the service account, roles or role bindings the checkup needs. If they are missing it shows what to apply.",
	}
}
