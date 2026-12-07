package testcluster

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// AllowCheckupWrites makes the cluster accept the writes of a checkup run, and only those: creating a ConfigMap or a
// Job in a namespace named in the user's Create, and deleting one of them by name, with the uid in the delete
// options checked. It also serves the kinds a run reads (ConfigMaps, Jobs, ServiceAccounts, Roles and RoleBindings).
// Every other write still fails the test, as before: this is the one door, and a test that never calls it never opens it.
func (c *Cluster) AllowCheckupWrites() *Cluster {
	c.Define("", "v1", "configmaps", "ConfigMap", true)
	c.Define("batch", "v1", "jobs", "Job", true)
	c.Define("", "v1", "serviceaccounts", "ServiceAccount", true)
	c.Define("rbac.authorization.k8s.io", "v1", "roles", "Role", true)
	c.Define("rbac.authorization.k8s.io", "v1", "rolebindings", "RoleBinding", true)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.checkupWrites = true
	return c
}

// FailJobCreates makes every create of a Job answer 500, after the ConfigMap was made.
func (c *Cluster) FailJobCreates() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.failJobs = true
}

// Objects lists "<namespace>/<name>" of every stored object of a defined resource.
func (c *Cluster) Objects(resource string) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []string
	for ns, byName := range c.vms[resource] {
		for name := range byName {
			out = append(out, ns+"/"+name)
		}
	}
	sort.Strings(out)
	return out
}

// SetJobStatus replaces the status of a stored Job.
func (c *Cluster) SetJobStatus(ns, name string, status map[string]any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if job := c.vms["jobs"][ns][name]; job != nil {
		job["status"] = status
	}
}

// DeleteUIDs is, for each path a delete was sent to, the uid its options required of the object ("" when none).
func (c *Cluster) DeleteUIDs() map[string]string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := map[string]string{}
	for k, v := range c.deleteUIDs {
		out[k] = v
	}
	return out
}

func (u User) mayCreate(ns string) bool { return slices.Contains(u.Create, ns) }

var checkupPath = regexp.MustCompile(`^/(?:api/v1|apis/batch/v1)/namespaces/([^/]+)/(configmaps|jobs)(?:/([^/]+))?$`)

// checkupWrite handles a create or a delete of a ConfigMap or Job, and says whether it was one.
func (c *Cluster) checkupWrite(w http.ResponseWriter, r *http.Request, user User) bool {
	c.mu.Lock()
	on, failJobs := c.checkupWrites, c.failJobs
	c.mu.Unlock()
	m := checkupPath.FindStringSubmatch(r.URL.Path)
	if !on || m == nil {
		return false
	}
	ns, res, name := m[1], m[2], m[3]
	group := map[string]string{"configmaps": "", "jobs": "batch"}[res]
	kind := map[string]string{"configmaps": "ConfigMap", "jobs": "Job"}[res]
	verb := map[string]string{http.MethodPost: "create", http.MethodDelete: "delete"}[r.Method]
	switch {
	case r.Method == http.MethodPost && name == "", r.Method == http.MethodDelete && name != "":
	default:
		return false
	}
	if !user.mayCreate(ns) {
		status(w, http.StatusForbidden, "Forbidden", fmt.Sprintf("%s is forbidden: User %q cannot %s resource %q in API group %q in the namespace %q", res, user.Name, verb, res, group, ns))
		return true
	}
	if r.Method == http.MethodPost {
		var obj map[string]any
		if err := json.NewDecoder(r.Body).Decode(&obj); err != nil {
			status(w, http.StatusBadRequest, "BadRequest", "bad body")
			return true
		}
		md, _ := obj["metadata"].(map[string]any)
		n, _ := md["name"].(string)
		if n == "" || md["namespace"] != nil && md["namespace"] != ns {
			status(w, http.StatusBadRequest, "BadRequest", "bad metadata")
			return true
		}
		if res == "jobs" && failJobs {
			status(w, http.StatusInternalServerError, "InternalError", "the job could not be made")
			return true
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.vms[res][ns][n] != nil {
			status(w, http.StatusConflict, "AlreadyExists", fmt.Sprintf("%s %q already exists", res, n))
			return true
		}
		c.nextUID++
		md["uid"], md["namespace"], md["creationTimestamp"] = fmt.Sprintf("uid-%d", c.nextUID), ns, time.Now().UTC().Format(time.RFC3339)
		obj["apiVersion"], obj["kind"] = strings.TrimPrefix(group+"/v1", "/"), kind
		c.put(res, ns, n, obj)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(obj)
		return true
	}
	var opts struct {
		Preconditions struct {
			UID string `json:"uid"`
		} `json:"preconditions"`
	}
	_ = json.NewDecoder(r.Body).Decode(&opts)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.deleteUIDs == nil {
		c.deleteUIDs = map[string]string{}
	}
	c.deleteUIDs[r.URL.Path] = opts.Preconditions.UID
	obj := c.vms[res][ns][name]
	if obj == nil {
		status(w, http.StatusNotFound, "NotFound", fmt.Sprintf("%s %q not found", res, name))
		return true
	}
	if uid, _ := obj["metadata"].(map[string]any)["uid"].(string); opts.Preconditions.UID != "" && opts.Preconditions.UID != uid {
		status(w, http.StatusConflict, "Conflict", "the uid precondition failed")
		return true
	}
	delete(c.vms[res][ns], name)
	send(w, map[string]any{"kind": "Status", "apiVersion": "v1", "status": "Success"})
	return true
}

// getOne answers a read of one named object.
func (c *Cluster) getOne(w http.ResponseWriter, def *kindDef, ns, name string) {
	c.mu.Lock()
	obj := c.vms[def.plural][ns][name]
	c.mu.Unlock()
	if obj == nil {
		status(w, http.StatusNotFound, "NotFound", fmt.Sprintf("%s %q not found", def.plural, name))
		return
	}
	out := map[string]any{}
	for k, v := range obj {
		out[k] = v
	}
	out["apiVersion"], out["kind"] = strings.TrimPrefix(def.group+"/"+def.version, "/"), def.kind
	send(w, out)
}
