// Package auditlog reads the cluster's audit log from a LokiStack, for the
// activity of one VM (docs/architecture.md, Activity, source 6). It asks the
// stack's gateway for the audit tenant with the signed-in user's own token, so a
// user who may not read the audit log learns nothing from it. Every query is made
// here from one template with names that are checked to be Kubernetes names; a
// query is a GET of the gateway's query_range, which cannot change anything.
//
// The layout of a line is reported, not tested: it is read as the ViaQ form (the API
// server's audit event with flat fields such as objectRef and auditID, and the label
// log_type). The OpenTelemetry storage form (fields such as k8s.audit.event.object_ref.*)
// is NOT handled. It is unconfirmed whether the default of OpenShift Logging 6 stores the
// ViaQ or the OpenTelemetry form, so on a cluster that stores the other the reader finds no
// entries. Nothing has been seen on the lab.
package auditlog

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Window is how far back the audit log is read, and Limit how many lines.
const (
	WindowDays = 30
	Limit      = 200
)

// resources are the kinds whose requests are read.
var resources = []string{"virtualmachines", "virtualmachineinstances", "virtualmachineinstancemigrations", "virtualmachinesnapshots"}

var dnsName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9.]*[a-z0-9])?$`)

func validName(n string) bool { return len(n) <= 253 && dnsName.MatchString(n) }

// Scope says whose requests are wanted: the namespace, the VM, and the names of the
// VM's live migrations and snapshots, which are named by the cluster or the user and
// not after the VM.
type Scope struct {
	Namespace, VM         string
	Migrations, Snapshots []string
}

// ProbeLogQL asks for any one audit line, to tell an audit tenant that holds
// nothing from a VM that nothing was done to.
const ProbeLogQL = `{log_type="audit"}`

// LogQL is the one query template. Names are checked, then written into a regular
// expression with their dots escaped, then into the query's string with its
// backslashes escaped.
func (s Scope) LogQL() (string, error) {
	if !validName(s.Namespace) || len(s.Namespace) > 63 || strings.Contains(s.Namespace, ".") {
		return "", fmt.Errorf("%q is not a namespace name", s.Namespace)
	}
	names := []string{s.VM}
	names = append(names, s.Migrations...)
	names = append(names, s.Snapshots...)
	alts := make([]string, len(names))
	for i, n := range names {
		if !validName(n) {
			return "", errors.New("a name in the query is not a Kubernetes name")
		}
		alts[i] = strings.ReplaceAll(n, ".", `\\.`)
	}
	return `{log_type="audit"} | json | stage="ResponseComplete" | objectRef_namespace="` + s.Namespace + `"` +
		` | objectRef_resource=~"` + strings.Join(resources, "|") + `"` +
		` | objectRef_subresource!="status" | verb=~"create|update|patch|delete"` +
		` | objectRef_name=~"` + strings.Join(alts, "|") + `"`, nil
}

// Wants says whether an entry is a request about one of this VM's own objects. The
// query is wide on names (a name can belong to two kinds), this is exact.
func (s Scope) Wants(e Entry) bool {
	if e.Namespace != s.Namespace {
		return false
	}
	switch e.Resource {
	case "virtualmachines", "virtualmachineinstances":
		return e.Name == s.VM
	case "virtualmachineinstancemigrations":
		return contains(s.Migrations, e.Name)
	case "virtualmachinesnapshots":
		return contains(s.Snapshots, e.Name)
	}
	return false
}

func contains(l []string, n string) bool {
	for _, x := range l {
		if x == n {
			return true
		}
	}
	return false
}
