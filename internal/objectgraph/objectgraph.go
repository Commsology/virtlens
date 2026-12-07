// Package objectgraph reads the object graph KubeVirt returns for one VM (GET on
// the VM's objectgraph subresource) with one user's own credentials. The cluster
// serves it only when its ObjectGraph feature gate is on; every other answer is a
// state with the cluster's reason, never an empty graph. Every call is a GET.
//
// Cited from KubeVirt's source (ObjectGraphNode in
// staging/src/kubevirt.io/api/core/v1/types.go, handler in
// pkg/virt-api/rest/objectgraph.go, main branch, read 21 November 2026): the route,
// the ObjectGraph gate (alpha; off answers 400), the node fields (objectReference
// with apiGroup, kind, name and namespace, labels, optional, children), the options
// includeOptionalNodes and labelSelector, the right (get on virtualmachines/objectgraph).
// UNPROVEN: a real answer (the lab has the gate off); that a 404 means the route is
// absent (it can also mean the VM is gone); that OpenShift Virtualization (ROVS) ships the gate
// and the role as KubeVirt main does. KubeVirt sends apiGroup and namespace as empty
// strings for core and cluster-wide objects; the parser reads those and missing ones the same.
// See research/2026-11-21-objectgraph.md.
package objectgraph

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/rest"
)

// State says how a read ended.
type State string

// States of a read.
const (
	// OK: the cluster returned a graph.
	OK State = "ok"
	// Off: the cluster's ObjectGraph feature gate is not enabled (400, seen on the lab).
	Off State = "off"
	// Absent: the cluster does not serve the subresource (404).
	Absent State = "absent"
	// Refused: the cluster refused this user the subresource.
	Refused State = "refused"
	// Failed: any other failure, with the reason.
	Failed State = "failed"
)

// gateOffMessage is KubeVirt's text for a cluster whose gate is off (handleObjectGraph;
// the same words came back from the lab).
const gateOffMessage = "ObjectGraph feature gate not enabled"

// Object is one node of the graph: a Kubernetes object the VM depends on. An
// optional node is one the cluster marks as not required by the VM.
type Object struct {
	Group     string
	Kind      string
	Namespace string
	Name      string
	Optional  bool
	Children  []Object
}

// Result is the outcome of reading one VM's graph. Root is set only when State is OK.
type Result struct {
	State  State
	Reason string
	Root   *Object
	// Raw is the answer as the cluster sent it, kept so a capture can record it.
	Raw json.RawMessage
}

// Set holds recorded results by "<namespace>/<vm>".
type Set struct {
	results map[string]*Result
}

// Of returns the result recorded for a VM, nil when none was read.
func (s *Set) Of(namespace, name string) *Result {
	if s == nil {
		return nil
	}
	return s.results[namespace+"/"+name]
}

// Reader reads graphs. It holds no credentials.
type Reader struct{}

const subresourcePath = "/apis/subresources.kubevirt.io/v1/namespaces/%s/virtualmachines/%s/objectgraph"

// Read reads the graph of one VM with cfg's credentials. The namespace and name
// are validated as Kubernetes names before they reach a path. An answer other than
// a graph is a state, not an error; the error is for a call that could not be made.
func (Reader) Read(ctx context.Context, cfg *rest.Config, namespace, name string) (*Result, error) {
	if errs := validation.IsDNS1123Label(namespace); len(errs) > 0 {
		return nil, fmt.Errorf("%q is not a namespace name", namespace)
	}
	if errs := validation.IsDNS1123Subdomain(name); len(errs) > 0 {
		return nil, fmt.Errorf("%q is not a VM name", name)
	}
	disc, err := discovery.NewDiscoveryClientForConfig(cfg)
	if err != nil {
		return nil, err
	}
	raw, err := disc.RESTClient().Get().AbsPath(fmt.Sprintf(subresourcePath, namespace, name)).Do(ctx).Raw()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		state, why := classify(raw, err)
		return &Result{State: state, Reason: why}, nil
	}
	return recorded(raw), nil
}

// classify turns a failed call into a state. With no decoder the client keeps
// the cluster's Status in the body, not in err.
func classify(body []byte, err error) (State, string) {
	why := err.Error()
	var st struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &st) == nil && st.Message != "" {
		why = st.Message
	}
	switch {
	case apierrors.IsUnauthorized(err):
		return Refused, "the cluster did not accept your sign-in when reading virtualmachines/objectgraph (it may have expired)"
	case apierrors.IsForbidden(err):
		return Refused, "your rights do not allow reading virtualmachines/objectgraph (subresources.kubevirt.io, verb get)"
	case apierrors.IsBadRequest(err) && strings.Contains(why, gateOffMessage):
		return Off, why
	case apierrors.IsNotFound(err):
		return Absent, why
	}
	return Failed, why
}

func recorded(raw []byte) *Result {
	root, err := Parse(raw)
	if err != nil {
		return &Result{State: Failed, Reason: "the object graph was an answer VirtLens could not read: " + err.Error()}
	}
	return &Result{State: OK, Root: root, Raw: append(json.RawMessage(nil), raw...)}
}

// FromRecorded builds a set from the subresource answers of a fixture bundle,
// keyed "<namespace>/<vm>/objectgraph". An answer that cannot be read is Failed;
// a VM with no answer is not in the set.
func FromRecorded(raw map[string]json.RawMessage) *Set {
	set := &Set{results: map[string]*Result{}}
	for key, body := range raw {
		if id, ok := strings.CutSuffix(key, "/objectgraph"); ok {
			set.results[id] = recorded(body)
		}
	}
	return set
}

type nodeJSON struct {
	ObjectReference *struct {
		APIGroup  *string `json:"apiGroup"`
		Kind      string  `json:"kind"`
		Name      string  `json:"name"`
		Namespace *string `json:"namespace"`
	} `json:"objectReference"`
	Optional *bool      `json:"optional"`
	Children []nodeJSON `json:"children"`
}

// Parse reads one answer. A node with no kind or name is an error: a graph with
// a hole in it is not drawn as if it were whole.
func Parse(raw []byte) (*Object, error) {
	var in nodeJSON
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, err
	}
	return convert(in)
}

func convert(in nodeJSON) (*Object, error) {
	ref := in.ObjectReference
	if ref == nil || ref.Kind == "" || ref.Name == "" {
		return nil, errors.New("a node names no object (no objectReference kind and name)")
	}
	o := &Object{Kind: ref.Kind, Name: ref.Name, Optional: in.Optional != nil && *in.Optional}
	if ref.APIGroup != nil {
		o.Group = *ref.APIGroup
	}
	if ref.Namespace != nil {
		o.Namespace = *ref.Namespace
	}
	for _, c := range in.Children {
		child, err := convert(c)
		if err != nil {
			return nil, err
		}
		o.Children = append(o.Children, *child)
	}
	return o, nil
}
