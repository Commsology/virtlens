package tables

import (
	"net"
	"net/url"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// ClusterInfo says which cluster a snapshot was read from. A field the snapshot
// does not hold is empty, never a placeholder.
type ClusterInfo struct {
	Name                  string // never "cluster" and never an address
	UID                   string // the ClusterVersion's spec.clusterID
	APIURL                string
	Platform              string // the infrastructure's platform type, such as IBMCloud
	OpenShiftVersion      string
	VirtualizationVersion string
}

// UsableClusterName reports whether a name tells one cluster from another: it is
// not empty, not the word "cluster" (the name of the singleton objects, not of
// the cluster), not "localhost", not an IP address, not an in-cluster service
// name (ending in .svc, or .svc.<domain>, with or without a port) and not a URL
// or a path.
func UsableClusterName(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" || strings.EqualFold(name, "cluster") || strings.ContainsAny(name, "/\\ ") || strings.Contains(name, "://") {
		return false
	}
	host := strings.Trim(name, "[]")
	if h, _, err := net.SplitHostPort(name); err == nil {
		host = h
	}
	host = strings.ToLower(host)
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".svc") || strings.Contains(host, ".svc.") {
		return false
	}
	return net.ParseIP(host) == nil
}

// ClusterOf names the cluster by the name the operator configured when the
// snapshot carries one (the several-cluster server does), and otherwise from the Infrastructure and ClusterVersion
// objects, and from the console address when the infrastructure name is not
// readable or not usable. A nil snapshot gives the zero value.
func ClusterOf(s *snapshot.Snapshot) ClusterInfo {
	if s == nil {
		return ClusterInfo{}
	}
	c := clusterOf(s)
	if s.ClusterName != "" {
		c.Name = s.ClusterName
	}
	return c
}

func clusterOf(s *snapshot.Snapshot) ClusterInfo {
	var c ClusterInfo
	if infra := s.Of(snapshot.ResInfrastructures); len(infra) > 0 {
		o := infra[0]
		c.APIURL = o.Str("status", "apiServerURL")
		c.Platform = o.Str("status", "platformStatus", "type")
		if n := o.Str("status", "infrastructureName"); UsableClusterName(n) {
			c.Name = n
		}
	}
	if c.Name == "" {
		c.Name = consoleHost(s)
	}
	if cv := s.Of(snapshot.ResClusterVersions); len(cv) > 0 {
		o := cv[0]
		c.UID = o.Str("spec", "clusterID")
		c.OpenShiftVersion = o.Str("status", "desired", "version")
		for _, h := range o.List("status", "history") {
			if h.Str("state") == "Completed" && h.Str("version") != "" {
				c.OpenShiftVersion = h.Str("version")
				break
			}
		}
	}
	for _, r := range operatorRows(s) {
		if r.Cells["kind"] == "HyperConverged" && r.Cells["installed"] == "Installed" {
			if v, ok := r.Cells["version"].(string); ok {
				c.VirtualizationVersion = v
			}
		}
	}
	return c
}

// consoleHost is the web console's host without its "console-openshift-console."
// first label, which names the cluster's apps domain, or "" when there is no
// console address or its host is an IP address.
func consoleHost(s *snapshot.Snapshot) string {
	for _, o := range s.Of(snapshot.ResConsoles) {
		u, err := url.Parse(strings.TrimSpace(o.Str("status", "consoleURL")))
		if err != nil || u.Hostname() == "" {
			continue
		}
		host := strings.TrimPrefix(u.Hostname(), "console-openshift-console.")
		if UsableClusterName(host) {
			return host
		}
	}
	return ""
}

// ClusterTable is the Cluster sheet of the workbook: one row about the cluster.
// It is not in the registry because no screen shows it; the Summary and the
// cluster name on every row say the rest.
func ClusterTable() Table {
	return Table{
		ID:    "cluster",
		Title: "Cluster",
		About: "One row about the cluster: its API address, platform and versions, and its number of nodes. It is the Cluster sheet of the workbook.",
		Columns: []Column{
			{Key: "apiUrl", Label: "API URL", Type: TypeURL, Default: true, Filter: FilterNone,
				Help:    "The address of the cluster's API.",
				Source:  "Infrastructure status.apiServerURL (the first Infrastructure object read).",
				Unknown: "When the Infrastructure object was not read, or reports no address."},
			{Key: "platform", Label: "Platform", Type: TypeString, Default: true, Filter: FilterNone,
				Help:    "The platform type the Infrastructure object reports, such as IBMCloud.",
				Source:  "Infrastructure status.platformStatus.type (the first Infrastructure object read).",
				Unknown: "When the Infrastructure object was not read, or reports no platform."},
			{Key: "openshiftVersion", Label: "OpenShift version", Type: TypeString, Default: true, Filter: FilterNone,
				Help:    "The OpenShift version of the cluster.",
				Source:  "ClusterVersion status.desired.version; replaced by the version of the first status.history entry whose state is Completed.",
				Unknown: "When the ClusterVersion object was not read, or reports no version."},
			{Key: "virtualizationVersion", Label: "Virtualization version", Type: TypeString, Default: true, Filter: FilterNone,
				Help:    "The version the installed OpenShift Virtualization operator reports.",
				Source:  "The Version cell of the Installed HyperConverged row of the Platform operators table.",
				Unknown: "When OpenShift Virtualization is not installed, or its version could not be read."},
			{Key: "nodes", Label: "Nodes", Type: TypeInt, Default: true, Filter: FilterNone,
				Help:    "The number of nodes in the cluster.",
				Source:  "The number of Node objects read.",
				Unknown: "When you may not list nodes, or the cluster does not serve them."},
		},
		Rows: func(s *snapshot.Snapshot) []Row {
			c := ClusterOf(s)
			cells := map[string]Cell{}
			for key, v := range map[string]string{"apiUrl": c.APIURL, "platform": c.Platform, "openshiftVersion": c.OpenShiftVersion, "virtualizationVersion": c.VirtualizationVersion} {
				if v != "" {
					cells[key] = v
				}
			}
			if s != nil && !s.Refused(snapshot.ResNodes) && !s.IsMissing(snapshot.ResNodes) {
				cells["nodes"] = int64(len(s.Nodes()))
			}
			return []Row{{ID: "cluster", Cells: cells}}
		},
	}
}
