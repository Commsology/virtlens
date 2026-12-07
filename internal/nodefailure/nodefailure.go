// Package nodefailure works out whether the cluster is configured to recover VMs when a node
// fails: which workers a NodeHealthCheck selects and acts on, and which checks exist. The node
// failure table and the checks NR001 to NR003 both read it, so they cannot disagree.
//
// It judges configuration, never outcome. A worker is "covered" when a NodeHealthCheck that the
// operator reports as acting selects it; whether remediation then works (the operator's pods run,
// a watchdog or a fence agent can reach the machine, the volumes can be released) is not read.
package nodefailure

import (
	"fmt"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Source says whether a kind could be read.
type Source string

// The states of a source.
const (
	Read      Source = "read"
	NotServed Source = "not served"
	Refused   Source = "refused"
	// Unread is a recorded bundle made before VirtLens read the kind: its empty list says nothing.
	Unread Source = "unread"
)

// Coverage says whether a check that acts selects a worker.
type Coverage string

// The coverages of a worker.
const (
	Covered    Coverage = "covered"
	NotCovered Coverage = "not covered"
	NotKnown   Coverage = "not known"
)

// The kinds of check, as the table shows them.
const (
	KindNHC = "NodeHealthCheck"
	KindMHC = "MachineHealthCheck"
)

// VMRef names a VM.
type VMRef struct{ Namespace, Name string }

// Worker is one worker node and what is known of the checks that cover it.
type Worker struct {
	Name string
	// VMs are the VMs running on it now.
	VMs      []VMRef
	Coverage Coverage
	// By names the checks that cover it.
	By []string
	// Reason says why it is not covered or not known, in a sentence.
	Reason string
}

// Check is one NodeHealthCheck or MachineHealthCheck.
type Check struct {
	Kind, Name, Namespace string
	// State is a NodeHealthCheck's phase: Enabled, Remediating, Paused or Disabled; empty when it
	// reports none, and for a MachineHealthCheck, which has none.
	State string
	// Why is what the operator says about a check that is not acting.
	Why      string
	Selector string
	// Workers are the workers a NodeHealthCheck selects; nil for a MachineHealthCheck, whose
	// selector is over Machines.
	Workers              []string
	VMs                  int
	Unhealthy, Threshold string
	Remediator           string
	Observed, Healthy    *int64
	Remediating          int
}

// Assessment is the result of Assess.
type Assessment struct {
	NodeHealthChecks, MachineHealthChecks Source
	// NodeHealthChecksWhy and MachineHealthChecksWhy say why the kind was refused: the rights, or a cap.
	NodeHealthChecksWhy, MachineHealthChecksWhy string
	// VMsKnown is false when the VMs or their instances could not be read, so that a worker's VMs
	// and a check's count of them are not known.
	VMsKnown bool
	Checks   []Check
	Workers  []Worker
}

// IsWorker says a node runs workloads: it has the worker role, or no control-plane or master role.
func IsWorker(n snapshot.Object) bool {
	l := n.Map("metadata", "labels")
	_, worker := l["node-role.kubernetes.io/worker"]
	_, cp := l["node-role.kubernetes.io/control-plane"]
	_, master := l["node-role.kubernetes.io/master"]
	return worker || !cp && !master
}

func sourceOf(s *snapshot.Snapshot, id string) Source {
	switch {
	case s.IsMissing(id):
		return NotServed
	case s.IsUnread(id):
		return Unread
	case s.Refused(id):
		return Refused
	}
	return Read
}

// Assess judges a snapshot.
func Assess(s *snapshot.Snapshot) Assessment {
	a := Assessment{NodeHealthChecks: sourceOf(s, snapshot.ResNodeHealthChecks), MachineHealthChecks: sourceOf(s, snapshot.ResMachineHealthChecks),
		NodeHealthChecksWhy:    s.NotListedBecause(snapshot.ResNodeHealthChecks, "your rights do not allow listing NodeHealthChecks"),
		MachineHealthChecksWhy: s.NotListedBecause(snapshot.ResMachineHealthChecks, "your rights do not allow listing MachineHealthChecks")}
	a.VMsKnown = sourceOf(s, snapshot.ResVMs) == Read && sourceOf(s, snapshot.ResVMIs) == Read

	on := map[string][]VMRef{}
	for _, vm := range s.VMs() {
		ns, name := vm.Str("metadata", "namespace"), vm.Str("metadata", "name")
		if node := s.VMI(ns, name).Str("status", "nodeName"); node != "" {
			on[node] = append(on[node], VMRef{ns, name})
		}
	}
	for _, v := range on {
		sort.Slice(v, func(i, j int) bool {
			return v[i].Namespace+"/"+v[i].Name < v[j].Namespace+"/"+v[j].Name
		})
	}

	var nodes []snapshot.Object
	for _, n := range s.Nodes() {
		if IsWorker(n) {
			nodes = append(nodes, n)
		}
	}
	sort.SliceStable(nodes, func(i, j int) bool { return nodes[i].Str("metadata", "name") < nodes[j].Str("metadata", "name") })

	var nhcs []nhcView
	if a.NodeHealthChecks == Read {
		for _, o := range s.Of(snapshot.ResNodeHealthChecks) {
			nhcs = append(nhcs, newNHC(o, nodes, on))
		}
		sort.SliceStable(nhcs, func(i, j int) bool { return nhcs[i].check.Name < nhcs[j].check.Name })
		for _, v := range nhcs {
			a.Checks = append(a.Checks, v.check)
		}
	}
	mhcs := 0
	if a.MachineHealthChecks == Read {
		for _, o := range s.Of(snapshot.ResMachineHealthChecks) {
			a.Checks = append(a.Checks, machineCheck(o))
			// A check whose status says it selects no Machine covers nothing. One that selects some,
			// or says nothing, may cover a worker: its selector is over Machines, which are not read.
			if n, ok := o.Int("status", "expectedMachines"); !ok || n > 0 {
				mhcs++
			}
		}
	}
	if !a.VMsKnown {
		for i := range a.Checks {
			a.Checks[i].VMs = -1
		}
	}

	for _, n := range nodes {
		name := n.Str("metadata", "name")
		w := Worker{Name: name, VMs: on[name]}
		w.Coverage, w.By, w.Reason = coverage(name, nhcs, a, mhcs)
		a.Workers = append(a.Workers, w)
	}
	return a
}

// coverage judges one worker.
func coverage(name string, nhcs []nhcView, a Assessment, mhcs int) (Coverage, []string, string) {
	var by, unknown, notActing []string
	for _, v := range nhcs {
		if v.err != "" {
			unknown = append(unknown, fmt.Sprintf("NodeHealthCheck %s has a selector VirtLens does not understand (%s), so it cannot tell whether it selects this worker", v.check.Name, v.err))
			continue
		}
		if !v.selects(name) {
			continue
		}
		switch v.check.State {
		case "Enabled", "Remediating":
			by = append(by, v.check.Name)
		case "":
			unknown = append(unknown, fmt.Sprintf("NodeHealthCheck %s selects it but reports no phase, so whether it acts is not known", v.check.Name))
		default:
			s := fmt.Sprintf("NodeHealthCheck %s is %s", v.check.Name, strings.ToLower(v.check.State))
			if v.check.Why != "" {
				s += ": " + v.check.Why
			}
			notActing = append(notActing, s)
		}
	}
	if len(by) > 0 {
		sort.Strings(by)
		return Covered, by, ""
	}
	switch a.NodeHealthChecks {
	case Refused:
		unknown = append(unknown, a.NodeHealthChecksWhy)
	case Unread:
		unknown = append(unknown, "this bundle was captured before VirtLens read NodeHealthChecks")
	}
	switch {
	case a.MachineHealthChecks == Refused:
		unknown = append(unknown, a.MachineHealthChecksWhy)
	case a.MachineHealthChecks == Unread:
		unknown = append(unknown, "this bundle was captured before VirtLens read MachineHealthChecks")
	case mhcs > 0:
		unknown = append(unknown, "a MachineHealthCheck exists and its selector is over Machines, which VirtLens does not read, so it cannot tell whether one covers this worker")
	}
	if len(unknown) > 0 {
		return NotKnown, nil, strings.Join(append(notActing, unknown...), "; ") + "."
	}
	parts := notActing
	switch {
	case a.NodeHealthChecks == NotServed && a.MachineHealthChecks == NotServed:
		parts = append(parts, "NodeHealthCheck is not served by this cluster and neither is MachineHealthCheck")
	case a.NodeHealthChecks == NotServed:
		parts = append(parts, "NodeHealthCheck is not served by this cluster, so no NodeHealthCheck selects it")
	case len(notActing) == 0:
		parts = append(parts, "no NodeHealthCheck selects it")
	}
	if a.NodeHealthChecks != NotServed || a.MachineHealthChecks != NotServed {
		if a.MachineHealthChecks == NotServed {
			parts = append(parts, "MachineHealthCheck is not served by this cluster")
		} else {
			parts = append(parts, "no MachineHealthCheck selects a Machine")
		}
	}
	return NotCovered, nil, strings.Join(parts, "; ") + "."
}
