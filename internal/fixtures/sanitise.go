package fixtures

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/netip"
	"regexp"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/platformns"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Identity is what the sanitiser must hide that it cannot find in the objects.
type Identity struct {
	ClusterName string   // the cluster's name as the caller knows it
	APIHost     string   // the API server's address, with or without scheme and port
	Users       []string // user names, such as the person capturing
	Extra       []string // any other word that must not survive
}

// Sanitise returns a sanitised copy of b and leaves b as it was.
//
// It hides cluster name, domains, IP and MAC addresses, user names, namespace,
// VM, node and other object names, UIDs and e-mail addresses, replacing each
// real value with one stable fake, the same fake wherever the value appears.
// It drops Secrets, ConfigMap data (but for a checkup's result, whose data is kept with its names replaced), cloud-init and sysprep content, access
// credentials and managed fields, and redacts any label or annotation value
// that could hold a host or an address. The rules are SanitisationVersion 25:
// change them and raise the version.
//
// Names are found by collecting them from the objects first and then matching
// whole words, so a name that only appears in text no field names (a person
// typing a node's name into an annotation) is found only if the same name is
// used somewhere a field names it. tools/check-fixture.sh is the second check.
func Sanitise(b *Bundle, id Identity) (*Bundle, error) {
	s := &sanitiser{
		ips: map[string]string{}, macs: map[string]string{}, uids: map[string]string{},
		hosts: map[string]string{}, emails: map[string]string{}, ids: map[string]string{}, orgs: map[string]string{}, repos: map[string]string{},
		workers: map[string]string{}, pools: map[string]string{}, nets: map[string]string{},
	}
	out := &Bundle{Meta: b.Meta}
	for _, l := range b.Lists {
		if l.Resource == "secrets" && l.Group == "" {
			continue
		}
		items, err := deepCopyItems(l.Items)
		if err != nil {
			return nil, err
		}
		out.Lists = append(out.Lists, List{Group: l.Group, Version: l.Version, Resource: l.Resource, Name: l.Name, Items: items})
	}
	sortLists(out.Lists)
	subs, err := decodeRaw(b.Subresources)
	if err != nil {
		return nil, err
	}
	proms, err := decodeRaw(b.Prometheus)
	if err != nil {
		return nil, err
	}

	s.collect(b, out, subs, proms, id)
	s.build()

	for i := range out.Lists {
		l := &out.Lists[i]
		var kept []snapshot.Object
		for _, o := range l.Items {
			if o.Str("kind") == "Secret" {
				continue
			}
			kept = append(kept, s.object(l.Resource, o))
		}
		sort.SliceStable(kept, func(i, j int) bool { return objectID(kept[i]) < objectID(kept[j]) })
		l.Items = kept
	}
	out.Subresources = map[string]json.RawMessage{}
	for _, key := range sortedKeys(subs) {
		raw, err := encode(s.value(subs[key], "", ""))
		if err != nil {
			return nil, err
		}
		out.Subresources[s.str(key)] = raw
	}
	out.Prometheus = map[string]json.RawMessage{}
	for _, key := range sortedKeys(proms) {
		raw, err := encode(s.value(proms[key], "", ""))
		if err != nil {
			return nil, err
		}
		out.Prometheus[s.str(key)] = raw
	}
	if len(out.Subresources) == 0 {
		out.Subresources = nil
	}
	if len(out.Prometheus) == 0 {
		out.Prometheus = nil
	}
	out.Meta = s.meta(b.Meta)
	if err := checkIdentity(out, IdentityFragments(b, id)); err != nil {
		return nil, err
	}
	return out, nil
}

func objectID(o snapshot.Object) string {
	return o.Str("metadata", "namespace") + "/" + o.Str("metadata", "name")
}

func deepCopyItems(items []snapshot.Object) ([]snapshot.Object, error) {
	if len(items) == 0 {
		return nil, nil
	}
	raw, err := json.Marshal(items)
	if err != nil {
		return nil, err
	}
	var out []snapshot.Object
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func decodeRaw(in map[string]json.RawMessage) (map[string]any, error) {
	out := map[string]any{}
	for k, raw := range in {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		var v any
		if err := dec.Decode(&v); err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
		out[k] = v
	}
	return out, nil
}

func encode(v any) (json.RawMessage, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return json.RawMessage(bytes.TrimSpace(buf.Bytes())), nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

type sanitiser struct {
	// Names to hide, by class, lower-cased. Allocated into names (real -> fake)
	// by build, in a fixed order, so the same bundle always gets the same fakes.
	cluster, extra, users, namespaces, nodes, vms, objs, hostnames, handles, volumeHandles, classes map[string]bool
	// agents are the namespaces IBM Cloud Backup and Recovery's agent runs in, brs-backup-agent-<guid>. The
	// fake keeps the prefix, which is how the DR status report finds the agent.
	agents  map[string]bool
	apiHost string
	names   map[string]string
	trie    *trieNode
	// platformTrie holds the platform namespace names, which are kept wherever they appear; keptTokens are the
	// whole names of the storage classes, operators and definitions the platform created, kept when a string is
	// exactly one of them. See keptSpans.
	platformTrie *trieNode
	keptTokens   map[string]bool
	csvNames     map[string]bool // the operator versions in platform namespaces: the platform's operators

	ips, macs, uids, hosts, emails, ids, orgs, repos, workers, pools map[string]string
	repositories                                                     []string          // repository names found in maintenance pods' names
	domainFakes                                                      map[string]string // the fake of each customer label key domain no name rule found
	labelFakes                                                       map[string]string // the fake of each label value no name rule found
	inSystem                                                         bool              // collecting from an object in a system namespace
	platformRoleRef                                                  bool              // the role reference being collected is a Role of a system namespace
	platformObject                                                   bool              // rewriting an object in a system namespace
	rbacObject                                                       bool              // rewriting an RBAC object
	resource                                                         string            // the resource of the object being collected
	group                                                            string            // its API group
	nets                                                             map[string]string // fake network addresses, by real network and prefix
}

func (s *sanitiser) meta(m Meta) Meta {
	m.SanitisationVersion = SanitisationVersion
	m.ClusterName = s.str(m.ClusterName)
	m.Namespaces = s.strs(m.Namespaces)
	var refusals []snapshot.Refusal
	for _, r := range m.Refusals {
		r.Namespace, r.Role = s.str(r.Namespace), s.refusalText(r.Role, r.Resource)
		refusals = append(refusals, r)
	}
	m.Refusals = refusals
	return m
}

// refusalText sanitises a refusal's suggestion. The resource it names, with its
// API group, is public and stays; a domain rule would take it for a host name.
func (s *sanitiser) refusalText(text, resource string) string {
	if resource == "" {
		return s.str(text)
	}
	parts := strings.Split(text, resource)
	for i := range parts {
		parts[i] = s.str(parts[i])
	}
	return strings.Join(parts, resource)
}

func (s *sanitiser) strs(in []string) []string {
	var out []string
	for _, v := range in {
		out = append(out, s.str(v))
	}
	return out
}

// ---- collecting names -------------------------------------------------------

// systemNamespace says nothing in a namespace is a customer's name: a platform namespace except the two where a
// product keeps the customer's names (see publicNamespace).
func systemNamespace(ns string) bool { return platformns.Is(ns) && !publicNamespace(ns) }

// addNamespace hides a namespace name that is not a platform's. It does not apply the filters add does for
// operating-system and storage names, because a customer can give a namespace any name, including ibm-vpc-file-foo.
func addNamespace(set *map[string]bool, v string) {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" || len(v) > 253 || platformns.Is(v) {
		return
	}
	if *set == nil {
		*set = map[string]bool{}
	}
	(*set)[v] = true
}

func add(set *map[string]bool, v string) {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" || v == "*" || len(v) > 253 || wellKnownName(v) || platformStorageName(v) {
		return // "*" is the wildcard of a rule or a list, not a name
	}
	if *set == nil {
		*set = map[string]bool{}
	}
	(*set)[v] = true
}

// wellKnownRE matches names the platform and the operating systems use, which
// say nothing about a customer: OS identifiers (fedora, rhel9, windows2k22,
// centos-stream9, ubuntu), the preferences and data sources named after them
// (rhel.9, fedora), and instance types (u1.medium, cx1.2xlarge).
var wellKnownRE = regexp.MustCompile(`^(?:(?:fedora|centos|rhel|ubuntu|debian|windows|win|opensuse|sles|alpine|rocky|almalinux|rhcos|linux)(?:[.-]?[0-9][0-9a-z.]*)?(?:-stream[0-9]*)?(?:\.[a-z0-9]+)?|[a-z]{1,3}[0-9]\.[a-z0-9]+|kubevirt-(?:migrate-vm|evacuation|workload-update)-[a-z0-9]+)$`)

// platformStorageName reports a storage class, pool or Ceph cluster name that the
// platform or a provider sets (ODF's ocs-storagecluster-* and openshift-storage,
// IBM's ibmc-*, the default classes of the common platforms): the same list that
// keeps a storage class name, so a pool and a class are judged alike.
func platformStorageName(v string) bool { return wellKnownStorageClass(v) || cephBuiltinPool(v) }

// cephBuiltinPoolRE matches the pools Ceph creates itself: the manager's (.mgr,
// device_health_metrics before Quincy), the NFS module's, and the object gateway's
// root and default-zone pools. They are the same on every cluster.
var cephBuiltinPoolRE = regexp.MustCompile(`^(?:\.mgr|\.nfs|\.rgw\.root|device_health_metrics|default\.rgw\.(?:control|meta|log|buckets\.index|buckets\.data|buckets\.non-ec))$`)

func cephBuiltinPool(v string) bool { return cephBuiltinPoolRE.MatchString(strings.ToLower(v)) }

func wellKnownName(v string) bool { return wellKnownRE.MatchString(v) }

func ipLike(v string) bool {
	if _, err := netip.ParseAddr(v); err == nil {
		return true
	}
	host := v
	if i := strings.LastIndex(v, ":"); i > 0 {
		host = v[:i]
	}
	_, err := netip.ParseAddr(host)
	return err == nil
}

func (s *sanitiser) collect(b *Bundle, out *Bundle, subs, proms map[string]any, id Identity) {
	add(&s.cluster, id.ClusterName)
	add(&s.cluster, b.Meta.ClusterName)
	for _, u := range id.Users {
		add(&s.users, u)
	}
	for _, e := range id.Extra {
		add(&s.extra, e)
	}
	host := strings.TrimPrefix(strings.TrimPrefix(id.APIHost, "https://"), "http://")
	host, _, _ = strings.Cut(host, "/")
	if i := strings.LastIndex(host, ":"); i > 0 && !strings.Contains(host[i:], "]") && strings.Count(host, ":") == 1 {
		host = host[:i]
	}
	if host != "" && !ipLike(host) {
		s.apiHost = strings.ToLower(host)
	}
	for _, ns := range b.Meta.Namespaces {
		if !systemNamespace(ns) {
			addNamespace(&s.namespaces, ns)
		}
	}
	for _, r := range b.Meta.Refusals {
		if r.Namespace != "" && !systemNamespace(r.Namespace) {
			addNamespace(&s.namespaces, r.Namespace)
		}
	}
	for _, l := range out.Lists {
		s.group = l.Group
		for _, o := range l.Items {
			s.collectObject(l.Resource, o)
		}
	}
	s.group = ""
	s.collectRepositories()
	for _, key := range sortedKeys(subs) {
		parts := strings.SplitN(key, "/", 3)
		if len(parts) == 3 {
			if !systemNamespace(parts[0]) {
				addNamespace(&s.namespaces, parts[0])
			}
			add(&s.vms, parts[1])
		}
		s.collectValue(subs[key], "", "")
	}
	for _, key := range sortedKeys(proms) {
		s.collectValue(proms[key], "", "")
		s.collectMetricLabels(key, proms[key])
	}
}

// collectMetricLabels finds the names that only the metrics hold: the VM a
// series is about may have been deleted since, its launcher pod and claim are
// named after it, and a node may be named by its host name.
func (s *sanitiser) collectMetricLabels(queryID string, answer any) {
	body, ok := answer.(map[string]any)
	if !ok {
		return // Alertmanager's list of alerts: labels of alerts, no VM, pod or node names
	}
	data, _ := body["data"].(map[string]any)
	results, _ := data["result"].([]any)
	for _, r := range results {
		metric, _ := r.(map[string]any)["metric"].(map[string]any)
		series, _ := metric["namespace"].(string)
		platformSeries := systemNamespace(series)
		for k, v := range metric {
			val, _ := v.(string)
			if platformSeries && (k == "name" || k == "pod" || k == "persistentvolumeclaim") {
				continue // an object of a platform namespace has the platform's name
			}
			switch k {
			case "name":
				if cephCheckName(queryID, metric) {
					continue // Ceph's own vocabulary, which no customer chose
				}
				if _, isPool := metric["pool_id"]; isPool {
					add(&s.objs, val) // a Ceph pool, named as the storage classes' parameters name it
				} else {
					add(&s.vms, val)
				}
			case "pod", "persistentvolumeclaim":
				add(&s.objs, val)
			case "instance":
				host := val
				if i := strings.LastIndex(host, ":"); i > 0 && strings.Count(host, ":") == 1 {
					host = host[:i]
				}
				if !ipLike(host) {
					add(&s.nodes, host)
					if short, _, dotted := strings.Cut(host, "."); dotted && len(short) >= 3 {
						add(&s.hostnames, host)
						add(&s.hostnames, short)
					}
				}
			}
		}
	}
}

// cephCheckNameRE is the shape of a Ceph health check name: AUTH_INSECURE_KEYS_ALLOWED, OSD_DOWN.
var cephCheckNameRE = regexp.MustCompile(`^[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)*$`)

// cephHealthDetailQuery is the query id of the series that lists Ceph's raised and cleared
// health checks, one series for each, labelled with the check's name.
const cephHealthDetailQuery = "m15-ceph-health-detail"

// cephCheckName says the `name` label of a series is a Ceph health check's name: the series is the
// health detail answer (by query id, or by its metric name when the query kept it) and the value is
// shaped like one. A check's name is fixed Ceph vocabulary and is kept; a `name` label of any other series
// is an object's or a pool's.
func cephCheckName(queryID string, metric map[string]any) bool {
	name, _ := metric["name"].(string)
	detail := queryID == cephHealthDetailQuery || metric["__name__"] == "ceph_health_detail"
	return detail && cephCheckNameRE.MatchString(name)
}

func (s *sanitiser) collectObject(resource string, o snapshot.Object) {
	ns, name := o.Str("metadata", "namespace"), o.Str("metadata", "name")
	switch {
	case (resource == "nodes" || resource == "nodenetworkstates") && !ipLike(name):
		// A node network state is named for its node.
		add(&s.nodes, name)
	case clusterNetworkKinds[resource], s.group == mtvGroup && mtvNamedKinds[resource] && name != mtvLocalProvider,
		(s.group == veleroGroup || s.group == oadpGroup) && !veleroPlatformName(name),
		remediationGroups[s.group],
		s.group == rbacGroup && (resource == "clusterroles" || resource == "clusterrolebindings") && !rbacPlatformName(name),
		drNamedGroups[s.group],
		s.group == certManagerGroup:
		add(&s.objs, name)
	case (resource == "namespaces" || resource == "projects") && !systemNamespace(name):
		addNamespace(&s.namespaces, name)
	case ns != "" && !systemNamespace(ns):
		if vm, ok := launcherVM(o.Str("kind"), name); ok {
			add(&s.vms, vm) // the pod's name is virt-launcher-<VM>-<suffix>: hide the VM and keep the platform's prefix
		} else if resource == "virtualmachines" || resource == "virtualmachineinstances" {
			add(&s.vms, name)
		} else {
			add(&s.objs, name)
		}
	}
	if resource == "configmaps" && o.Map("metadata", "labels")[snapshot.CheckupTypeLabel] != nil {
		s.collectCheckupData(o.Map("data"))
	}
	if resource == "infrastructures" {
		// The infrastructure name is the cluster's name plus a suffix, so it is a name to hide.
		add(&s.cluster, o.Str("status", "infrastructureName"))
	}
	s.inSystem = ns != "" && systemNamespace(ns)
	if (resource == "clusterserviceversions" && s.inSystem) || ((resource == "storageclasses" || resource == "storageprofiles") && wellKnownStorageClass(name)) {
		if s.keptTokens == nil {
			s.keptTokens = map[string]bool{}
		}
		s.keptTokens[strings.ToLower(name)] = true
		if resource == "clusterserviceversions" {
			if s.csvNames == nil {
				s.csvNames = map[string]bool{}
			}
			s.csvNames[strings.ToLower(name)] = true
		}
	}
	if (resource == "storageclasses" || resource == "storageprofiles") && !wellKnownStorageClass(name) {
		addClass(&s.classes, name)
	}
	s.resource = resource
	if m := repositoryPodRE.FindStringSubmatch(name); resource == "pods" && s.inSystem && m != nil {
		s.repositories = append(s.repositories, m[1])
	}
	s.collectValue(map[string]any(o), "", "")
	s.inSystem, s.resource = false, ""
}

// collectRepositories finds the volume namespace in the name of a repository maintenance pod: the
// head of its repository name, before a name already known to be OADP's or Velero's. A repository
// name that holds none of them is hidden whole.
func (s *sanitiser) collectRepositories() {
	known := sortedKeys(s.objs)
	for _, repo := range s.repositories {
		repo = strings.ToLower(repo)
		hidden := false
		for _, n := range known {
			if i := strings.Index(repo, "-"+n); i > 0 && (i+1+len(n) == len(repo) || repo[i+1+len(n)] == '-') {
				if ns := repo[:i]; !systemNamespace(ns) {
					addNamespace(&s.namespaces, ns)
				}
				hidden = true
				break
			}
		}
		if !hidden {
			add(&s.objs, repo)
		}
	}
}

// wellKnownStorageClassRE matches storage class names a platform or storage
// product creates, which say nothing about a customer.
var wellKnownStorageClassRE = regexp.MustCompile(`^(?:ocs-storagecluster-[a-z0-9-]+|ibmc-[a-z0-9-]+|ibm-[a-z0-9-]+|openshift-storage[a-z0-9.-]*|gp[23](?:-csi)?|thin(?:-csi)?|standard(?:-csi|-rwo)?|managed-csi(?:-premium)?|premium-[a-z0-9-]+|nfs-csi|lvms-[a-z0-9-]+|topolvm-[a-z0-9-]+|local-storage|hostpath-[a-z0-9-]+|rook-[a-z0-9-]+|px-[a-z0-9-]+)$`)

func wellKnownStorageClass(v string) bool {
	return wellKnownStorageClassRE.MatchString(strings.ToLower(v))
}

// addClass records a storage class name a customer chose. add() would skip an
// operating system word; a storage class is never one.
func addClass(set *map[string]bool, v string) {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" || len(v) > 253 {
		return
	}
	if *set == nil {
		*set = map[string]bool{}
	}
	(*set)[v] = true
}

// clusterNetworkKinds are the network kinds that have no namespace, so their
// names are the customer's own and nothing else says so. An enactment is left
// out: its name is <node>.<policy>, and the labels it carries name both.
var clusterNetworkKinds = map[string]bool{"clusteruserdefinednetworks": true, "nodenetworkconfigurationpolicies": true}

// An MTV plan, run and provider are named by the customer wherever they live,
// including openshift-mtv, a system namespace where no other name is hidden. The
// provider called host is the cluster itself, which MTV creates, and says nothing.
const (
	mtvGroup         = "forklift.konveyor.io"
	mtvLocalProvider = "host"
)

var mtvNamedKinds = map[string]bool{"plans": true, "migrations": true, "providers": true}

// Every object of OADP's and Velero's API groups (a DataProtectionApplication, a backup, a
// schedule, a storage location, a repository) is named by the customer, or by OADP from the
// customer's DataProtectionApplication's name, in the namespace OADP runs in, a system
// namespace where no other name is hidden. A backup also names its schedule and its storage
// location, which may be one that was not read.
const (
	veleroGroup = "velero.io"
	oadpGroup   = "oadp.openshift.io"
)

// The objects that say how the cluster recovers from a node failure (T50): the Node Health Check
// operator's checks, the Machine API's health checks, the Self Node Remediation and Fence Agents
// Remediation templates and the Node Maintenance operator's requests. A check and a template are
// named by the customer, a check names the template it uses, the nodes it remediates and, in its
// selector, a label value the customer chose.
var remediationGroups = map[string]bool{
	"remediation.medik8s.io": true, "machine.openshift.io": true, "self-node-remediation.medik8s.io": true,
	"fence-agents-remediation.medik8s.io": true, "nodemaintenance.medik8s.io": true,
}

// platformLabelKey says a label key is the platform's: its domain, matched as a domain and not as text, is one
// of the well-known API domains (kubernetes.io and what is under it, k8s.io, openshift.io, kubevirt.io and the
// like). The value of such a label (a zone, a role) names no one. A key with no domain, or with the customer's, is
// the customer's, and so is its value.
func platformLabelKey(k string) bool {
	prefix, _, found := strings.Cut(k, "/")
	if !found {
		return k == "kubevirt.io" // KubeVirt's own label on a launcher pod: its key is its domain
	}
	return keptKeyDomain(prefix)
}

// platformValueKey says the value of a label with this key is the platform's too: the key is, and it is not one
// that names the customer's application (app.kubernetes.io/part-of) or a VM (vm.kubevirt.io/name).
func platformValueKey(k string) bool { return platformLabelKey(k) && !appLabels[k] }

// hideCustomDomain makes the domain of a customer's label key a name to hide, so that the key is rewritten the
// same way wherever it is written.
func (s *sanitiser) hideCustomDomain(k string) {
	if prefix, _, found := strings.Cut(k, "/"); found && !keptKeyDomain(prefix) && len(prefix) >= 4 {
		add(&s.objs, prefix)
	}
}

// collectExpression finds the customer's names in one matchExpressions entry of a selector: its key, and each
// of its values, unless the key is the platform's.
func (s *sanitiser) collectExpression(e map[string]any) {
	k, _ := e["key"].(string)
	if k == "" || platformLabelKey(k) {
		return
	}
	s.hideCustomDomain(k)
	if !strings.Contains(k, "/") && len(k) >= 4 && hasNonLetter(k) && !appLabels[k] {
		add(&s.objs, k)
	}
	vals, _ := e["values"].([]any)
	for _, v := range vals {
		if str, ok := v.(string); ok && len(str) >= 3 {
			add(&s.objs, str)
		}
	}
}

// A cert-manager Certificate is named by the customer, and so is the issuer it names, wherever they
// live (cert-manager's own objects are in a namespace the sanitiser does not call a system one).
const certManagerGroup = "cert-manager.io"

// veleroPlatformName reports a name OADP and Velero give to their own objects whatever the
// customer does: the storage location a customer who made none gets, and Velero's deployment
// and node agent.
func veleroPlatformName(v string) bool {
	switch strings.ToLower(v) {
	case "default", "velero", "node-agent":
		return true
	}
	return false
}

// veleroNameKeys hold a name the customer or OADP chose, in a Velero or OADP object: the
// bucket and prefix a storage location writes to, and the objects a backup, restore or
// repository names. A list of names (volumeSnapshotLocations) is read the same way.
var veleroNameKeys = map[string]bool{
	"bucket": true, "prefix": true, "storageLocation": true, "backupStorageLocation": true, "volumeSnapshotLocation": true,
	"volumeSnapshotLocations": true, "backupName": true, "scheduleName": true, "restoreName": true, "repositoryName": true,
}

// veleroLabelNames says a label Velero puts on the objects it makes holds the name of
// an object of the customer's: velero.io/backup-name, /schedule-name, /storage-location,
// /pvc-name and the like. They are on pods and claims, which are in no Velero group.
func veleroLabelNames(key string) bool {
	return strings.HasPrefix(key, "velero.io/") && (strings.HasSuffix(key, "-name") || strings.HasSuffix(key, "-location"))
}

// repositoryPodRE matches the pod of one of Velero's repository maintenance jobs, which the DPA's
// storage location names: <volume namespace>-<storage location>-<kopia|restic>-maintain-job-<time>-<suffix>.
var repositoryPodRE = regexp.MustCompile(`^(.+)-(?:kopia|restic)-maintain-job-[0-9]+-[a-z0-9]{5}$`)

var (
	nodeKeys = map[string]bool{"nodeName": true, "sourceNode": true, "targetNode": true, "node": true, "reportingInstance": true}
	userKeys = map[string]bool{"userName": true, "username": true, "requester": true, "createdBy": true}
	refKeys  = map[string]bool{"secretName": true, "claimName": true, "serviceAccountName": true, "secretRef": true, "certConfigMap": true, "managedDataSource": true, "DataVolumeName": true,
		// The image stream of a cron.
		"imageStream": true,
		// A snapshot's source claim, and the volume snapshot and VM snapshot a content names.
		"persistentVolumeClaimName": true, "volumeSnapshotName": true, "virtualMachineSnapshotName": true}
	// A storage driver's handle for one real snapshot, and for one real volume.
	// Each gets a fake that says which it is.
	snapshotHandleKey = "snapshotHandle"
	volumeHandleKey   = "volumeHandle"
	vmKeys            = map[string]bool{"vmiName": true, "vmName": true, "vmi": true, "vm": true}
	// snapshot, lastImportedPVC, source, destination and vms name a volume snapshot,
	// a cron's last claim, an MTV provider and the VMs of an MTV plan; volumeSnapshotRef
	// is a content's reference to its VolumeSnapshot.
	refParents = map[string]bool{"configMap": true, "secret": true, "dataVolume": true, "persistentVolumeClaim": true, "secretRef": true, "claimRef": true, "pvc": true, "imagePullSecrets": true,
		"credential": true, "snapshot": true, "lastImportedPVC": true, "source": true, "destination": true, "vms": true, "volumeSnapshotRef": true}
	hostKeys     = map[string]bool{"hostname": true, "hostName": true, "fqdn": true, "dnsName": true}
	appLabels    = map[string]bool{"app": true, "name": true, "vm": true, "vmi": true, "instance": true, "app.kubernetes.io/name": true, "app.kubernetes.io/instance": true, "app.kubernetes.io/part-of": true, "app.kubernetes.io/component": true, "kubevirt.io/domain": true, "kubevirt.io/vm": true, "vm.kubevirt.io/name": true, "plan-name": true}
	objectParent = map[string]bool{"involvedObject": true, "regarding": true, "related": true}
)

// collectValue finds the names a field says are names. parent is the key of the
// enclosing map; key the key of v.
func (s *sanitiser) collectValue(v any, key, parent string) {
	switch x := v.(type) {
	case map[string]any:
		if key == "roleRef" {
			s.platformRoleRef = s.inSystem && x["kind"] == "Role"
		}
		for _, k := range sortedKeys(x) {
			s.collectValue(x[k], k, key)
		}
		s.collectSecretParameters(x, key)
		if key == "subjects" && s.group == rbacGroup {
			s.collectSubject(x)
		}
		s.collectKasten(x, key)
		s.collectExpressionValues(x)
		if remediationGroups[s.group] {
			switch key {
			case "matchLabels":
				for k := range x {
					s.hideCustomDomain(k)
				}
			case "matchExpressions":
				s.collectExpression(x)
			}
		}
		if key == "matchLabels" || key == "nodeSelector" {
			// A label a customer made up to pick nodes names their setup; the
			// platform's own keys have a domain or are the structural "app".
			for k := range x {
				if !strings.Contains(k, "/") && len(k) >= 4 && hasNonLetter(k) && !appLabels[k] && k != "kubevirt.io" {
					add(&s.objs, k)
				}
			}
		}
		// A snapshot names the VM it was taken of, in a VM snapshot's source and in
		// the content's copy of the VM's metadata.
		if n, _ := x["name"].(string); n != "" && key == "source" && x["kind"] == "VirtualMachine" {
			add(&s.vms, n)
		}
		if key == "virtualMachine" && parent == "source" {
			if n := snapshot.Object(x).Str("metadata", "name"); n != "" {
				add(&s.vms, n)
			}
		}
		if key == "objectReference" {
			s.collectGraphReference(x)
		}
		if parent == "ownerReferences" || (key == "ownerReferences" && !s.inSystem) || objectParent[key] || objectParent[parent] {
			if n, _ := x["name"].(string); n != "" && !s.namesAPlatformObject(parent, key, x) {
				kind, _ := x["kind"].(string)
				if vm, ok := launcherVM(kind, n); ok {
					add(&s.vms, vm) // the pod is named after its VM; hiding the VM hides it from the pod's name too
				} else if strings.Contains(kind, "VirtualMachine") {
					add(&s.vms, n)
				} else {
					add(&s.objs, n)
				}
			}
		}
	case []any:
		for _, e := range x {
			s.collectValue(e, key, parent)
		}
		if key == "namespaces" || key == "matchNames" || key == "includedNamespaces" || key == "excludedNamespaces" || key == "protectedNamespaces" {
			for _, e := range x {
				if n, ok := e.(string); ok && !systemNamespace(n) && n != "*" {
					addNamespace(&s.namespaces, n)
				}
			}
		}
	case string:
		switch {
		case key == "namespace" && brsAgentNamespace(x):
			add(&s.agents, x)
		case key == "namespace" && !systemNamespace(x) && !publicNamespace(x):
			addNamespace(&s.namespaces, x)
		case drNamedGroups[s.group] && drRefKeys[key]:
			add(&s.objs, x)
		case drNamedGroups[s.group] && key == "name" && drRefParents[parent]:
			add(&s.objs, x)
		case key == "physicalNetworkName" && !s.inSystem:
			add(&s.objs, x)
		case key == "config" && parent == "spec" && s.resource == "network-attachment-definitions" && !s.inSystem:
			s.collectNADConfig(x)
		case s.isNMState() && networkNameKey(key, parent) && x != "lo":
			// lo is the loopback every Linux host has; it names nothing of the customer's.
			add(&s.objs, x)
		case nodeKeys[key] && !ipLike(x):
			add(&s.nodes, x)
		case userKeys[key]:
			add(&s.users, x)
		case refKeys[key]:
			add(&s.objs, x)
		case key == snapshotHandleKey:
			add(&s.handles, x)
		case key == volumeHandleKey:
			add(&s.volumeHandles, x)
		case vmKeys[key]:
			add(&s.vms, x)
		case key == "name" && refParents[parent]:
			add(&s.objs, x)
		case key == "host" && parent == "source" && !ipLike(x):
			add(&s.nodes, x) // an event's source: the node it came from
		case s.group == rbacGroup && (key == "resourceNames" || (key == "name" && parent == "roleRef" && !s.platformRoleRef)) && !rbacPlatformName(x):
			add(&s.objs, x)
		case key == "name" && s.group == mtvGroup && (parent == "source" || parent == "destination" || parent == "plan") && x != mtvLocalProvider:
			add(&s.objs, x) // the provider or plan a plan or a run names, which may be one that was not read
		case (s.group == veleroGroup || s.group == oadpGroup) && veleroNameKeys[key] && len(x) >= 3 && !veleroPlatformName(x):
			add(&s.objs, x)
		case remediationGroups[s.group] && key == "name" && parent == "remediationTemplate" && len(x) >= 3:
			add(&s.objs, x)
		case remediationGroups[s.group] && key == "name" && parent == "unhealthyNodes" && !ipLike(x):
			add(&s.nodes, x) // a node under remediation: the node it is, whether or not the Nodes list holds it
		case remediationGroups[s.group] && parent == "matchLabels" && !platformLabelKey(key) && len(x) >= 3:
			add(&s.objs, x) // the value of a label the customer made up to pick nodes or machines by; a platform label's value (linux) is not a name

		case s.group == certManagerGroup && key == "name" && parent == "issuerRef":
			add(&s.objs, x) // the issuer a certificate names, which may be a cluster-scoped one nobody listed
		case s.group == oadpGroup && key == "name" && (parent == "backupLocations" || parent == "snapshotLocations") && len(x) >= 3:
			add(&s.objs, x)
		case parent == "labels" && veleroLabelNames(key) && len(x) >= 3 && !veleroPlatformName(x):
			add(&s.objs, x)
		case (key == "storageClassName" || key == "storageClass") && !wellKnownStorageClass(x):
			addClass(&s.classes, x)
		case key == "network" && (parent == "migrations" || parent == "liveMigrationConfig") && len(x) >= 3:
			add(&s.objs, x)
		case parent == "volumeAttributes" && len(x) >= 3:
			add(&s.objs, x)
		case parent == "annotations" && strings.HasSuffix(key, "selected-node") && !ipLike(x):
			add(&s.nodes, x)
		case (hostKeys[key] || (parent == "hostname" && (key == "running" || key == "config"))) && !ipLike(x):
			add(&s.hostnames, x)
			if short, _, dotted := strings.Cut(x, "."); dotted && len(short) >= 3 {
				add(&s.hostnames, short)
			}
		case (parent == "labels" || parent == "matchLabels") && appLabels[key] && !s.inSystem && !keptDomain(x) && len(x) >= 3:
			add(&s.objs, x)
		case parent == "annotations" && key == policyForAnnotation:
			s.collectPolicyFor(x)
		case parent == "labels" && (key == "kubernetes.io/hostname" || strings.HasSuffix(key, "/hostname") || key == enactmentNodeLabel) && !ipLike(x):
			add(&s.nodes, x)
		case parent == "labels" && key == enactmentPolicyLabel:
			add(&s.objs, x)
		case parent == "labels" && customerIBMName(key, x):
			add(&s.objs, x)
		case parent == "labels" && key == "plan-namespace" && !systemNamespace(x):
			addNamespace(&s.namespaces, x)
		case parent == "annotations" && key == "volume.kubernetes.io/selected-node" && !ipLike(x):
			add(&s.nodes, x)
		case parent == "parameters" && key == "resourceGroup":
			add(&s.objs, x)
		case (parent == "parameters" || parent == "volumeAttributes") && storageParameters[key]:
			add(&s.objs, x)
		case (parent == "annotations" || parent == "labels") && userAnnotation(key):
			add(&s.users, x)
		}
	}
}

// collectGraphReference finds the name an object graph's node gives: the node of a
// VM or instance is a VM name, a launcher pod is named after its VM, and any other
// namespaced object is an object name, which is the same name the lists and the VM's
// own spec give it. A node of no namespace (an instance type of the whole cluster) or of
// a platform namespace is left as the other places leave it. Not keyed by kind alone:
// an instance type's kind has "VirtualMachine" in it, and hiding its name as a VM's would
// rewrite the name the VM's spec gives it.
func (s *sanitiser) collectGraphReference(ref map[string]any) {
	name, _ := ref["name"].(string)
	ns, _ := ref["namespace"].(string)
	kind, _ := ref["kind"].(string)
	if name == "" || ns == "" || systemNamespace(ns) {
		return
	}
	switch vm, isLauncher := launcherVM(kind, name); {
	case isLauncher:
		add(&s.vms, vm)
	case kind == "VirtualMachine" || kind == "VirtualMachineInstance":
		add(&s.vms, name)
	default:
		add(&s.objs, name)
	}
}

// launcherVM is the VM a virt-launcher pod runs, from the pod's name:
// virt-launcher-<VM>-<five characters>.
func launcherVM(kind, name string) (string, bool) {
	rest, ok := strings.CutPrefix(name, "virt-launcher-")
	if kind != "Pod" || !ok {
		return "", false
	}
	i := strings.LastIndex(rest, "-")
	if i <= 0 {
		return "", false
	}
	return rest[:i], true
}

// collectSecretParameters finds the secret and namespace names a StorageClass's
// parameters give (csi.storage.k8s.io/<role>-secret-name and -secret-namespace).
// A secret in a platform namespace (openshift-storage) is the platform's and is
// kept; one in a customer namespace, or with no namespace given, is the customer's.
func (s *sanitiser) collectSecretParameters(m map[string]any, key string) {
	if key != "parameters" {
		return
	}
	for _, k := range sortedKeys(m) {
		role, ok := strings.CutSuffix(k, "-secret-name")
		if !ok {
			continue
		}
		name, _ := m[k].(string)
		ns, _ := m[role+"-secret-namespace"].(string)
		if ns == "" || !systemNamespace(ns) {
			add(&s.objs, name)
		}
	}
}

// storageParameters are the CSI parameters (of a storage class, or the attributes
// of a volume) whose value a customer chooses: the Ceph cluster, pool, file system,
// RADOS namespace and the like. A value that is ODF's own (ocs-storagecluster-*,
// openshift-storage) is public and is kept by add.
var storageParameters = map[string]bool{
	"clusterID": true, "pool": true, "fsName": true, "dataPool": true, "radosNamespace": true, "journalPool": true,
	"subvolumeGroup": true, "volumeNamePrefix": true,
}

func (s *sanitiser) isNMState() bool {
	return s.resource == "nodenetworkconfigurationpolicies" || s.resource == "nodenetworkconfigurationenactments" || s.resource == "nodenetworkstates"
}

// networkNameKey says a string in an NMState desired state is the name of an
// interface, bridge, port or physical network: an interface or port entry's name,
// a bond's port, the interface a VLAN sits on, the interface that contains another,
// the interface a route leaves by, or the localnet and bridge of an OVN bridge mapping.
func networkNameKey(key, parent string) bool {
	switch {
	case key == "name" && (parent == "interfaces" || parent == "port" || parent == "ports"):
		return true
	case key == "port" || key == "base-iface" || key == "controller" || key == "next-hop-interface":
		return true
	case parent == "bridge-mappings" && (key == "localnet" || key == "bridge"):
		return true
	}
	return false
}

// collectNADConfig finds the names a CNI config holds that the customer chose: the
// network's own name, its bridge or parent interface and its physical network.
// The config is JSON inside a string, so no field walk reaches it.
func (s *sanitiser) collectNADConfig(config string) {
	var cfg any
	if json.Unmarshal([]byte(config), &cfg) != nil {
		return
	}
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for _, k := range sortedKeys(x) {
				if str, ok := x[k].(string); ok && (k == "name" || k == "bridge" || k == "master" || k == "physicalNetworkName") && !ipLike(str) {
					add(&s.objs, str)
				}
				walk(x[k])
			}
		case []any:
			for _, e := range x {
				walk(e)
			}
		}
	}
	walk(cfg)
}

// customerIBMName reports an IBM Cloud label whose value a customer chose: the
// worker pool name and any other ibm-cloud.kubernetes.io label ending in -name.
// The pool every cluster starts with is called default and says nothing.
func customerIBMName(key, value string) bool {
	return strings.HasPrefix(key, "ibm-cloud.kubernetes.io/") && strings.HasSuffix(key, "-name") && value != "default"
}

func userAnnotation(key string) bool {
	k := strings.ToLower(key)
	return strings.HasSuffix(k, "requester") || strings.HasSuffix(k, "created-by") || strings.HasSuffix(k, "createdby") || strings.HasSuffix(k, "/owner-email")
}

// build allocates the fakes, class by class, each in sorted order. A name in
// two classes keeps the first.
func (s *sanitiser) build() {
	s.names = map[string]string{}
	give := func(set map[string]bool, format string) {
		n := 0
		for _, name := range sortedKeys(set) {
			if _, taken := s.names[name]; taken {
				continue
			}
			n++
			s.names[name] = fmt.Sprintf(format, n)
		}
	}
	// OLM copies an operator's version into every namespace that can use it, so a copy in a customer's namespace
	// names the platform's operator, not the customer's: the operators table finds a version by its name.
	for name := range s.keptTokens {
		if s.csvNames[name] {
			delete(s.objs, name)
		}
	}
	give(s.cluster, "cluster-%d")
	if s.apiHost != "" {
		s.names[s.apiHost] = "api.example.test"
	}
	give(s.extra, "redacted-%02d")
	give(s.users, "user-%02d")
	give(s.agents, brsAgentPrefix+"%03d")
	give(s.namespaces, "ns-%02d")
	give(s.nodes, "node-%d")
	give(s.vms, "vm-%03d")
	give(s.objs, "obj-%03d")
	give(s.hostnames, "hostname-%03d")
	give(s.handles, "snapshot-handle-%03d")
	give(s.volumeHandles, "volume-handle-%03d")
	give(s.classes, "sc-%02d")
	s.trie = &trieNode{}
	for name, fake := range s.names {
		s.trie.insert(name, fake)
	}
	s.platformTrie = &trieNode{}
	for _, ns := range platformns.Names() {
		s.platformTrie.insert(ns, ns)
	}
}

// ---- rewriting --------------------------------------------------------------

// keptDriver says a CSI driver name is a public one and stays, because the
// snapshot tables group by it. Rook and OpenShift Data Foundation name a driver
// <operator namespace>.<rbd|cephfs|nfs>.csi.ceph.com, and a customer chose that
// namespace unless it is a system one; such a name is replaced like any host name.
func keptDriver(v string) bool {
	prefix, _, ok := strings.Cut(v, ".")
	if !ok {
		return false
	}
	for _, kind := range []string{".rbd.", ".cephfs.", ".nfs."} {
		if strings.Contains(v, kind) {
			return systemNamespace(prefix)
		}
	}
	return true
}

// dropKeys are removed wherever they appear.
var dropKeys = map[string]bool{
	"userData": true, "userDataBase64": true, "networkData": true, "networkDataBase64": true,
	"userDataSecretRef": true, "networkDataSecretRef": true, "accessCredentials": true,
	"managedFields": true, "generateName": true,
	// A data volume source's request headers can hold a token or a password.
	"extraHeaders": true, "secretExtraHeaders": true,
}

// emptiedKeys keep the key, so the volume or setting is still seen to exist,
// and lose everything under it.
var emptiedKeys = map[string]bool{"cloudInitNoCloud": true, "cloudInitConfigDrive": true, "sysprep": true}

// plainValueKeys hold fixed words, never customer text.
var plainValueKeys = map[string]bool{
	"apiVersion": true, "kind": true, "type": true, "status": true, "phase": true,
	"printableStatus": true, "runStrategy": true, "operation": true,
}

// vocabularyKeys hold words the platform defines, which a customer's name can only equal by chance: the verbs,
// resources and API groups of an RBAC rule, a URL it covers, and the sources a VMI's address was learned from. A
// customer name is never looked for inside them; only an address, a host name or another pattern is replaced, so the
// domain of a customer's own API group still goes.
var vocabularyKeys = map[string]bool{"verbs": true, "resources": true, "apiGroups": true, "nonResourceURLs": true, "infoSource": true}

// nadVocabularyKeys are the keys of a network attachment definition's JSON config whose value is the plugin's or the
// topology's own word.
var nadVocabularyKeys = map[string]bool{"type": true, "cniVersion": true, "topology": true, "role": true}

// redactedValueKeys hold what no table reads and that names a customer's
// vCenter inventory or a certificate: a vddk backing file path
// ("[datastore1] vm/vm.vmdk") and the certificate thumbprint.
var redactedValueKeys = map[string]bool{"backingFile": true, "thumbprint": true}

// urlKeys hold an address or a registry path.
var urlKeys = map[string]bool{"url": true, "initImageURL": true}

// keyedMaps are maps whose keys are label or selector names.
var keyedMaps = map[string]bool{"labels": true, "annotations": true, "nodeSelector": true, "matchLabels": true, "selector": true}

func (s *sanitiser) object(resource string, o snapshot.Object) snapshot.Object {
	m := map[string]any(o)
	if resource == "configmaps" || o.Str("kind") == "ConfigMap" {
		data := m["data"]
		delete(m, "data")
		delete(m, "binaryData")
		if o.Map("metadata", "labels")[snapshot.CheckupTypeLabel] != nil {
			m["data"] = s.checkupData(data)
		}
	}
	ns := o.Str("metadata", "namespace")
	s.platformObject = ns != "" && systemNamespace(ns)
	s.rbacObject = strings.HasPrefix(o.Str("apiVersion"), rbacGroup+"/")
	defer func() { s.platformObject, s.rbacObject = false, false }()
	return snapshot.Object(s.value(m, "", "").(map[string]any))
}

// collectCheckupData finds the names a checkup's parameters and results say: the network attachment definition, the
// storage class and the two nodes, which may be objects nobody listed.
func (s *sanitiser) collectCheckupData(data map[string]any) {
	for k, v := range data {
		val, _ := v.(string)
		switch strings.TrimPrefix(strings.TrimPrefix(k, "spec.param."), "status.result.") {
		case "networkAttachmentDefinitionName":
			add(&s.objs, val)
		case "storageClass":
			addClass(&s.classes, val)
		case "sourceNode", "targetNode":
			if !ipLike(val) {
				add(&s.nodes, val)
			}
		}
	}
}

// checkupData keeps the keys of a checkup's ConfigMap that the checkups table reads and drops any other. The values name
// nodes, VMs, networks and storage classes of the customer; the replacement of names and addresses that runs over the
// whole object afterwards (value) is what hides them.
func (s *sanitiser) checkupData(data any) map[string]any {
	in, _ := data.(map[string]any)
	out := map[string]any{}
	for _, k := range sortedKeys(in) {
		if v, ok := in[k].(string); ok && snapshot.CheckupDataKeyKept(k) {
			out[k] = v
		}
	}
	return out
}

func (s *sanitiser) value(v any, key, parent string) any {
	switch x := v.(type) {
	case map[string]any:
		if emptiedKeys[key] {
			return map[string]any{}
		}
		switch key {
		case "lldp":
			return s.lldp(x, "")
		case "ovs-db":
			return s.redactStrings(x)
		}
		if entryKeys[key] {
			return s.expression(x)
		}
		out := make(map[string]any, len(x))
		for _, k := range sortedKeys(x) {
			if dropKeys[k] {
				continue
			}
			if keyedMaps[key] {
				if k == lastApplied {
					continue
				}
				switch x[k].(type) {
				case map[string]any, []any:
					out[s.keyStr(k, true)] = s.value(x[k], k, key) // a selector's matchLabels
				default:
					out[s.keyStr(k, true)] = s.keyedValue(k, x[k], key != "annotations")
				}
				continue
			}
			out[s.keyStr(k, false)] = s.value(x[k], k, key)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = s.value(e, key, parent)
		}
		return out
	case string:
		if plainValueKeys[key] {
			return x
		}
		if redactedValueKeys[key] || parent == "parameters" && key == "tags" {
			return "redacted"
		}
		if parent == "metric" && strings.HasPrefix(key, "kubevirt_vmi_label_") {
			return "redacted" // a label the VM's owner chose, copied onto its series
		}
		if urlKeys[key] {
			return s.url(x)
		}
		if vocabularyKeys[key] || key == "__name__" && parent == "metric" {
			return s.replace(x, s.patterns(x)) // a metric's name is the platform's
		}
		if key == "name" && s.rbacObject && (parent == "metadata" || parent == "roleRef" || parent == "subjects") && rbacPlatformName(x) {
			return s.replace(x, s.patterns(x)) // a role the platform installs, or a subject it names, is read by name
		}
		if key == "config" && parent == "spec" && json.Valid([]byte(x)) {
			return s.jsonConfig(x)
		}
		if (key == "port" || key == "targetPort") && parent == "ports" && !allDigits(x) {
			return s.labelValue(x) // a port named by the customer
		}
		if key == "selector" && parent == "status" {
			return s.selectorString(x)
		}
		if key == "driver" && keptDriver(x) {
			return x
		}
		if parent == "interfaces" && (key == "description" || key == "profile-name") {
			return "redacted" // an NMState interface's free text
		}
		return s.str(x)
	}
	return v
}

var macWhole = regexp.MustCompile(`^(?i)[0-9a-f]{2}(?::[0-9a-f]{2}){5}$`)

// lldp rewrites what the switch at the other end of a cable says about itself.
// Its names and descriptions are free text the switch's owner wrote, which no
// name found elsewhere in the bundle catches, so they are replaced by the word
// "redacted", as is every other string under lldp (a VLAN name, a subtype). A chassis id or management address that is a MAC or an IP address
// becomes the same fake as that address anywhere else; one that is not is
// redacted too, since it can be a host name.
func (s *sanitiser) lldp(v any, key string) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for _, k := range sortedKeys(x) {
			out[s.keyStr(k, false)] = s.lldp(x[k], k)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = s.lldp(e, key)
		}
		return out
	case string:
		switch key {
		case "chassis-id", "address":
			if macWhole.MatchString(x) || ipLike(x) {
				return s.str(x)
			}
			return "redacted"
		}
		return "redacted"
	}
	return v
}

// redactStrings keeps the shape of a value and replaces every string in it with
// the word "redacted", for a part of an object that holds only free text and
// identifiers: the OVS database of a node.
func (s *sanitiser) redactStrings(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for _, k := range sortedKeys(x) {
			out[s.keyStr(k, false)] = s.redactStrings(x[k])
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = s.redactStrings(e)
		}
		return out
	case string:
		return "redacted"
	}
	return v
}

// The labels an NMState enactment carries to name its node and its policy.
const (
	enactmentNodeLabel   = "nmstate.io/node"
	enactmentPolicyLabel = "nmstate.io/policy"
)

const lastApplied = "kubectl.kubernetes.io/last-applied-configuration"

// policyForAnnotation names the networks a multi-network policy covers: a comma-separated list of
// network names, each "name" (in the policy's namespace) or "namespace/name".
const policyForAnnotation = "k8s.v1.cni.cncf.io/policy-for"

// collectPolicyFor finds the namespaces and network names a multi-network policy names, which may be
// ones no object of the bundle carries (a network of a namespace that was not read).
func (s *sanitiser) collectPolicyFor(v string) {
	for _, entry := range strings.Split(v, ",") {
		entry = strings.TrimSpace(entry)
		ns, name, qualified := strings.Cut(entry, "/")
		if !qualified {
			ns, name = "", entry
		}
		if ns != "" && !systemNamespace(ns) {
			addNamespace(&s.namespaces, ns)
		}
		if name != "" && !s.inSystem {
			add(&s.objs, name)
		}
	}
}

// policyFor rewrites the list entry by entry, so each entry keeps the shape the policy reader splits
// on and still names the same network as the network's own sanitised name.
func (s *sanitiser) policyFor(v string) string {
	parts := strings.Split(v, ",")
	for i, p := range parts {
		parts[i] = s.str(strings.TrimSpace(p))
	}
	return strings.Join(parts, ", ")
}

// collectExpressionValues finds the label values a selector expression names: {key, operator, values}
// on an app label (app, name, vm.kubevirt.io/name ...) names the same VMs the label does.
func (s *sanitiser) collectExpressionValues(x map[string]any) {
	k, _ := x["key"].(string)
	if !appLabels[k] || s.inSystem {
		return
	}
	values, _ := x["values"].([]any)
	for _, v := range values {
		if str, ok := v.(string); ok && !keptDomain(str) && len(str) >= 3 {
			add(&s.objs, str)
		}
	}
}

// keyedValue is a label or annotation value. One that could hold a host, an
// address, an e-mail, a URL, a JSON document or free text is replaced by the
// word "redacted"; any other is kept with its names replaced.
//
// The exception is a label that names a node by its address (the hostname
// label, an enactment's node label): the address is replaced like any other, so
// the label and the node's own name stay equal.
func (s *sanitiser) keyedValue(key string, v any, label bool) any {
	str, ok := v.(string)
	if !ok {
		return s.value(v, "", "")
	}
	if _, err := netip.ParseAddr(str); err == nil && (key == "kubernetes.io/hostname" || key == enactmentNodeLabel) {
		return s.str(str)
	}
	if key == policyForAnnotation {
		return s.policyFor(str)
	}
	if strings.ContainsAny(str, " \t\r\n{}[]@") || strings.Contains(str, "://") || len(str) > 253 {
		return "redacted"
	}
	for _, m := range s.patterns(str) {
		switch {
		case m.keep, m.class == classUID, m.class == classHex, m.class == classIBM, m.class == classIBMWorker, m.class == classIBMPool, m.class == classImage:
		default:
			return "redacted"
		}
	}
	if label && !platformValueKey(key) && !wholeIdentifier(str, s.patterns(str)) {
		return s.labelValue(str)
	}
	if label && platformValueKey(key) {
		// The value of a platform label is the platform's (kubevirt.io=virt-handler): a name hidden as a customer's is
		// replaced only when it is the whole value, as a node's or a VM's name is.
		if fake, hidden := s.names[strings.ToLower(str)]; hidden {
			return fake
		}
		return s.replace(str, s.patterns(str))
	}
	return s.str(str)
}

// wholeIdentifier says a value is, from end to end, one identifier the pattern rules give a fake to (a UID, a hex id,
// an IBM Cloud id). Such a value is replaced by that fake wherever it is written, which a label that says "this is the
// claim of that plan" depends on.
func wholeIdentifier(v string, ms []match) bool {
	return len(ms) == 1 && ms[0].start == 0 && ms[0].end == len(v)
}

// labelValue replaces the value of a label whose key is the customer's, or has no domain: one rule for every
// label and selector in every kind. A value that is, whole, a name already hidden takes that name's fake, so a
// selector still matches the object it matched; any other value gets a fake of its own, one per real value. Nothing
// of the customer's survives, however short or ordinary the value looks.
func (s *sanitiser) labelValue(v string) string {
	if v == "" {
		return v
	}
	if _, hidden := s.names[strings.ToLower(v)]; hidden {
		return s.str(v)
	}
	if fake, ok := s.labelFakes[v]; ok {
		return fake
	}
	if s.labelFakes == nil {
		s.labelFakes = map[string]string{}
	}
	fake := fmt.Sprintf("label-value-%03d", len(s.labelFakes)+1)
	s.labelFakes[v] = fake
	return fake
}

// entryKeys are the lists whose entries say {key, operator, values} or {key, value}: the expressions of a selector,
// the field matches of a node selector term, and a node's taints and a pod's tolerations. Each value is a label
// value the customer chose.
var entryKeys = map[string]bool{"matchExpressions": true, "matchFields": true, "taints": true, "tolerations": true}

// expression rewrites one such entry. The key is rewritten like a label key. The values of an entry whose key is the
// platform's (a zone, an operating system) are kept, with names replaced, except those of a host name label, which
// name a node and may name one that was not read. The values of any other key go through the label rule, as do the
// values of a scope selector, which names priority classes (the platform's, which start "system-", stay).
func (s *sanitiser) expression(x map[string]any) any {
	out := make(map[string]any, len(x))
	key, _ := x["key"].(string)
	platform := key != "" && platformValueKey(key)
	value := func(v any, k string) any {
		str, ok := v.(string)
		switch {
		case !ok || strings.HasPrefix(str, "system-"):
			return s.value(v, k, "matchExpressions")
		case platform && !strings.HasSuffix(key, "/hostname"):
			return s.value(v, k, "matchExpressions")
		case platform && ipLike(str):
			return s.str(str)
		}
		return s.labelValue(str)
	}
	for _, k := range sortedKeys(x) {
		switch vals, _ := x[k].([]any); {
		case k == "key" && key != "" && !platform:
			out[k] = s.keyStr(key, true)
		case k == "values" && vals != nil:
			ns := make([]any, len(vals))
			for i, e := range vals {
				ns[i] = value(e, k)
			}
			out[k] = ns
		case k == "value":
			out[k] = value(x[k], k)
		default:
			out[s.keyStr(k, false)] = s.value(x[k], k, "matchExpressions")
		}
	}
	return out
}

// selectorString rewrites a selector written as text (a status's "team=a,app=b"): each requirement is a key, an
// operator and a value, rewritten as a label is; text that is any other shape (a set expression) is redacted.
func (s *sanitiser) selectorString(v string) string {
	parts := strings.Split(v, ",")
	for i, p := range parts {
		k, val, op, ok := splitRequirement(strings.TrimSpace(p))
		if !ok {
			return "redacted"
		}
		if !platformValueKey(k) {
			val = s.labelValue(val)
		}
		parts[i] = s.keyStr(k, true) + op + val
	}
	return strings.Join(parts, ",")
}

func splitRequirement(p string) (key, val, op string, ok bool) {
	for _, op = range []string{"!=", "==", "="} {
		if k, v, found := strings.Cut(p, op); found && k != "" && !strings.ContainsAny(p, " ()") {
			return k, v, op, true
		}
	}
	return "", "", "", false
}

// keyStr rewrites a map key. The prefix before a "/" (a domain) is matched for
// addresses and domains only, so a namespace called "app" cannot damage
// app.kubernetes.io/name. The name part is matched for names when it is not
// plain letters (a structural key such as "resources" or "cpu" is plain
// letters, and a name that equals one is not worth breaking the data for), or
// when it is the key of a label or selector and is, whole, a name to hide.
func (s *sanitiser) keyStr(k string, labels bool) string {
	prefix, name, found := strings.Cut(k, "/")
	if !found {
		prefix, name = "", k
	}
	fake, whole := s.names[strings.ToLower(name)]
	// A key the platform writes (known, or in a family whose suffix it chooses) is left whole: a customer name that
	// equals a word of it changes nothing. Any other key, under a platform domain or not, may be one a customer made
	// up (kubevirt.io/<vm>, <vm>-owner), so a customer name in it is hidden. The keys of any other map (a metric's
	// or an alert's labels, a field) are the platform's vocabulary: they are matched whole only.
	platformKey := found && keptKeyDomain(prefix) && knownPlatformKey(prefix, name)
	switch {
	case whole && !platformKey && (labels || hasNonLetter(name)):
		name = fake
	case labels && !platformKey && hasNonLetter(name):
		name = s.replace(name, s.matches(name))
	default:
		name = s.replace(name, s.patterns(name))
	}
	if !found {
		return name
	}
	if keptKeyDomain(prefix) {
		return prefix + "/" + name
	}
	if fake, hidden := s.names[strings.ToLower(prefix)]; hidden {
		return fake + "/" + name // the domain of a customer's own label key, found in a selector
	}
	if labels && strings.Contains(prefix, ".") {
		return s.domainFake(prefix) + "/" + name
	}
	return s.replace(prefix, s.patterns(prefix)) + "/" + name
}

// jsonConfig sanitises a JSON document held in a string (a network attachment definition's config). Its keys and the
// platform's own words in it (the plugin's type, its version, the topology and the role) are not looked at for names;
// every other string is, as it was when the document was one text. The layout is kept. One in a platform namespace
// is the platform's whole, so only its addresses are looked for.
func (s *sanitiser) jsonConfig(doc string) string {
	if s.platformObject {
		return s.replace(doc, s.patterns(doc))
	}
	var out strings.Builder
	pos, key := 0, ""
	for _, loc := range jsonStringRE.FindAllStringSubmatchIndex(doc, -1) {
		out.WriteString(doc[pos:loc[0]])
		text := doc[loc[2]:loc[3]]
		switch {
		case loc[4] >= 0: // followed by a colon: a key
			key = text
			out.WriteString(`"` + s.replace(text, s.patterns(text)) + `"`)
			out.WriteString(doc[loc[4]:loc[5]])
		case nadVocabularyKeys[key]:
			out.WriteString(`"` + s.replace(text, s.patterns(text)) + `"`)
		default:
			out.WriteString(`"` + s.str(text) + `"`)
		}
		pos = loc[1]
	}
	out.WriteString(doc[pos:])
	return out.String()
}

var jsonStringRE = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"(\s*:)?`)

// domainFake is the stable fake of a customer's own domain, on the key of a label or annotation whose domain no rule
// found: one per real domain, so a key is rewritten the same way wherever it is written.
func (s *sanitiser) domainFake(d string) string {
	d = strings.ToLower(d)
	if fake, ok := s.domainFakes[d]; ok {
		return fake
	}
	if s.domainFakes == nil {
		s.domainFakes = map[string]string{}
	}
	fake := fmt.Sprintf("domain-%03d.example.test", len(s.domainFakes)+1)
	s.domainFakes[d] = fake
	return fake
}

func hasNonLetter(v string) bool {
	for i := 0; i < len(v); i++ {
		if c := v[i]; (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') {
			return true
		}
	}
	return false
}

// url keeps a URL's scheme and last path segment and hides the rest: the host,
// any user name and password, the query and the other path segments. A host the
// name and domain rules did not change is still replaced unless it is a public
// one, so a host with a top-level domain no rule lists does not survive. A
// registry path (docker:// or oci://) is rewritten by image.
func (s *sanitiser) url(v string) string {
	scheme, rest, ok := strings.Cut(v, "://")
	if !ok {
		return s.str(v)
	}
	if scheme == "docker" || scheme == "oci" {
		return scheme + "://" + s.registryPath(rest)
	}
	if scheme != "http" && scheme != "https" {
		return s.str(v)
	}
	host, path, _ := strings.Cut(rest, "/")
	if i := strings.LastIndex(host, "@"); i >= 0 {
		host = host[i+1:]
	}
	host, _, _ = strings.Cut(host, ":")
	path, _, _ = strings.Cut(path, "?")
	last := path[strings.LastIndex(path, "/")+1:]
	return scheme + "://" + s.hostName(host) + "/" + s.str(last)
}

// hostName replaces a host that no rule changed, unless it is an address (which
// str already replaces) or a public host.
func (s *sanitiser) hostName(host string) string {
	if out := s.str(host); out != host || ipLike(host) || keptDomain(host) {
		return out
	}
	return remember(s.hosts, strings.ToLower(host), func(n int) string { return fmt.Sprintf("host-%03d.example.test", n) })
}

// registryPath rewrites host/org/repo:tag. A shared registry's path is handled
// by image; any other host is replaced and each path segment becomes a fake,
// keeping the tag or digest, which names no one.
func (s *sanitiser) registryPath(ref string) string {
	host, path, found := strings.Cut(ref, "/")
	if !found || imageRE.MatchString(host+"/x") || keptDomain(host) {
		return s.str(ref)
	}
	segs := strings.Split(path, "/")
	last := segs[len(segs)-1]
	tag := ""
	if i := strings.IndexAny(last, ":@"); i >= 0 {
		last, tag = last[:i], last[i:]
	}
	segs[len(segs)-1] = last
	host, _, _ = strings.Cut(host, ":") // a port names no one, and one host must give one fake
	out := []string{s.hostName(host)}
	for i, seg := range segs {
		fake := "repo-%02d"
		store := s.repos
		if i == 0 && len(segs) > 1 {
			fake, store = "org-%02d", s.orgs
		}
		out = append(out, remember(store, strings.ToLower(seg), func(n int) string { return fmt.Sprintf(fake, n) }))
	}
	return strings.Join(out, "/") + tag
}

// str replaces everything in v that is a name, address or identifier to hide.
func (s *sanitiser) str(v string) string {
	if v == "" {
		return v
	}
	return s.replace(v, s.matches(v))
}

// ---- finding things in a string ---------------------------------------------

type class int

// Classes in tie-break order: when two matches start at the same place and are
// as long as each other, the lower class wins.
const (
	classKept class = iota
	classEmail
	classMAC
	classUID
	classHex
	classIPv6
	classIPv4
	classIBM
	classIBMWorker
	classIBMPool
	classImage
	className
	classDomain
)

type match struct {
	start, end int
	class      class
	fake       string // set for className only
	keep       bool   // a domain that is kept: it still wins its span, so no name replaces part of it
	prefix     int    // for an address written as a subnet (a.b.c.d/N), N; else 0
}

var (
	emailRE = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`)
	macRE   = regexp.MustCompile(`(?i)[0-9a-f]{2}(?:[:-][0-9a-f]{2}){5}`)
	uidRE   = regexp.MustCompile(`(?i)[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	hexRE   = regexp.MustCompile(`(?i)[0-9a-f]{32}`)
	ipv6RE  = regexp.MustCompile(`(?i)(?:[0-9a-f]{0,4}:){2,7}[0-9a-f]{0,4}(?:%[A-Za-z0-9_.-]+)?`)
	ipv4RE  = regexp.MustCompile(`[0-9]{1,3}(?:\.[0-9]{1,3}){3}`)
	// IBM Cloud Kubernetes cluster and worker ids: 20 to 22 lower-case letters and digits.
	ibmRE = regexp.MustCompile(`[a-z0-9]{20,22}`)
	// An IBM Cloud worker id is kube-<cluster id>-<pool name>-<8 hex>; a worker pool
	// id is described below. Each names one real worker or pool, and the pool
	// name inside the first is the customer's own, so each is replaced whole.
	ibmWorkerRE = regexp.MustCompile(`kube-[a-z0-9]{20,22}-(?:[a-z0-9]+-)*[0-9a-f]{8}`)
	// A worker pool id is <cluster id>-<7 or 8 hex>; a node pool name is a pool id
	// plus one more hex part. Every part names the real pool, so all are replaced.
	ibmPoolRE = regexp.MustCompile(`[a-z0-9]{20,22}-[0-9a-f]{7,8}(?:-[0-9a-f]{7,8})*`)
	// hostRE finds dotted names; labels may hold underscores (SRV records, odd host names).
	hostRE  = regexp.MustCompile(`[A-Za-z0-9_](?:[A-Za-z0-9_-]*[A-Za-z0-9_])?(?:\.[A-Za-z0-9_](?:[A-Za-z0-9_-]*[A-Za-z0-9_])?)+`)
	imageRE = regexp.MustCompile(`(?i)(?:[a-z0-9-]+\.)*(?:icr\.io|quay\.io|docker\.io|ghcr\.io|gcr\.io)/[a-z0-9._/-]+`)
)

// tlds are the top-level domains a customer's own host names end in, matched
// against the whole last label, so "corp" is never read as "co". A word like
// disk.img or app.yaml is not a host name and is left alone.
var tlds = setOf(`com net org io cloud edu gov mil info biz co app dev ai xyz online site tech local internal lan corp intranet home test ` +
	`ltd inc group systems global network services solutions zone host email ` +
	`uk de fr nl se no dk fi es it pl ch at be ie pt cz jp cn in au nz br ca us eu ru mx za kr sg hk tw il ae ar cl tr ua ro hu gr sk bg hr lt lv ee is lu id my th vn ph pk ng ke eg sa`)

func setOf(words string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(words) {
		m[w] = true
	}
	return m
}

// keptDomains are API groups and public registries that name no one.
var keptDomains = []string{"kubevirt.io", "openshift.io", "k8s.io", "kubernetes.io", "cncf.io", "redhat.com", "icr.io",
	// Kasten's API groups and the keys of its labels and selectors (k10.kasten.io/appNamespace).
	"kasten.io",
	// Forklift (MTV) API group and label, and the CSI driver names a storage class's provisioner uses.
	"konveyor.io", "forklift.app",
	"csi.ceph.com", "csi.ibm.io", "csi.aws.com", "csi.storage.gke.io", "csi.azure.com", "csi.vsphere.vmware.com", "csi.trident.netapp.io",
	"csi.hpe.com", "csi.purestorage.com", "csi.linbit.com", "csi.openebs.io", "topolvm.io", "driver.longhorn.io"}

// keptKeyDomains are well-known API domains that stay as the prefix of a label or
// annotation key, where they say which component wrote it. A domain in a value is
// still replaced.
var keptKeyDomains = []string{"ovn.org", "konveyor.io", "ibm.com", "coreos.com", "containerd.io", "nmstate.io", "velero.io"}

func keptKeyDomain(d string) bool {
	if keptDomain(d) {
		return true
	}
	d = strings.ToLower(d)
	for _, k := range keptKeyDomains {
		if d == k || strings.HasSuffix(d, "."+k) {
			return true
		}
	}
	return false
}

var keptHosts = map[string]bool{"quay.io": true, "registry.redhat.io": true, "docker.io": true, "ghcr.io": true, "gcr.io": true, "registry.k8s.io": true, "example.test": true}

func keptDomain(d string) bool {
	d = strings.ToLower(d)
	if keptHosts[d] || strings.HasSuffix(d, ".example.test") {
		return true
	}
	for _, k := range keptDomains {
		if d == k || strings.HasSuffix(d, "."+k) {
			return true
		}
	}
	return false
}

// keepOrgs are the organisations in a shared registry that belong to the
// platform or the distributions, not to a customer; their images are kept whole.
var keepOrgs = map[string]map[string]bool{
	"icr.io":    setOf("ext armada-master armada-worker obs ibm cp cpopen"),
	"quay.io":   setOf("containerdisks kubevirt openshift openshift-release-dev openshift-virtualization ceph cephcsi centos fedora"),
	"docker.io": setOf("library"),
	"gcr.io":    setOf("distroless google-containers"),
}

func isAlnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// bounded reports whether v[start:end] is not part of a longer word.
func bounded(v string, start, end int, extra string) bool {
	if start > 0 && (isAlnum(v[start-1]) || strings.IndexByte(extra, v[start-1]) >= 0) {
		return false
	}
	if end < len(v) && (isAlnum(v[end]) || strings.IndexByte(extra, v[end]) >= 0) {
		return false
	}
	return true
}

// ipv4Bounded reports whether v[start:end] is a whole address: not inside a
// longer word or longer run of numbers. An address followed by a dot and then
// something that is not a number is whole: an enactment is named <node>.<policy>,
// and IBM Cloud names a node by its address.
func ipv4Bounded(v string, start, end int) bool {
	if !bounded(v, start, end, ".") {
		if start > 0 && (isAlnum(v[start-1]) || v[start-1] == '.') {
			return false
		}
		if end >= len(v) || isAlnum(v[end]) || v[end] != '.' {
			return false
		}
		return end+1 >= len(v) || v[end+1] < '0' || v[end+1] > '9'
	}
	return true
}

// patterns finds the addresses, identifiers and host names in v, not names.
func (s *sanitiser) patterns(v string) []match {
	var out []match
	each := func(re *regexp.Regexp, c class, extra string, ok func(string) bool) {
		for _, loc := range re.FindAllStringIndex(v, -1) {
			if !bounded(v, loc[0], loc[1], extra) {
				continue
			}
			if ok != nil && !ok(v[loc[0]:loc[1]]) {
				continue
			}
			out = append(out, match{start: loc[0], end: loc[1], class: c})
		}
	}
	each(emailRE, classEmail, "", nil)
	each(macRE, classMAC, ":", nil)
	each(uidRE, classUID, "", nil)
	each(hexRE, classHex, "", nil)
	each(ipv6RE, classIPv6, ":.", func(t string) bool {
		a, err := netip.ParseAddr(t)
		return err == nil && a.Is6() && strings.Trim(t, ":") != ""
	})
	for _, loc := range ipv4RE.FindAllStringIndex(v, -1) {
		t := v[loc[0]:loc[1]]
		if a, err := netip.ParseAddr(t); err == nil && a.Is4() && ipv4Bounded(v, loc[0], loc[1]) {
			out = append(out, match{start: loc[0], end: loc[1], class: classIPv4})
		}
	}
	each(ibmRE, classIBM, "", func(t string) bool {
		return strings.IndexFunc(t, func(r rune) bool { return r >= '0' && r <= '9' }) >= 0 &&
			strings.IndexFunc(t, func(r rune) bool { return r >= 'a' && r <= 'z' }) >= 0
	})
	each(ibmWorkerRE, classIBMWorker, "", nil)
	each(ibmPoolRE, classIBMPool, "", func(t string) bool { return ibmRE.MatchString(t[:strings.IndexByte(t, '-')]) })
	each(imageRE, classImage, "", nil)
	for _, loc := range hostRE.FindAllStringIndex(v, -1) {
		t := v[loc[0]:loc[1]]
		if tlds[strings.ToLower(t[strings.LastIndex(t, ".")+1:])] {
			out = append(out, match{start: loc[0], end: loc[1], class: classDomain, keep: keptDomain(t)})
		}
	}
	for i, m := range out {
		if (m.class == classIPv4 || m.class == classIPv6) && m.end < len(v) && v[m.end] == '/' {
			n, digits := 0, 0
			for j := m.end + 1; j < len(v) && v[j] >= '0' && v[j] <= '9' && digits < 3; j++ {
				n, digits = n*10+int(v[j]-'0'), digits+1
			}
			if digits > 0 && n > 0 && n <= map[class]int{classIPv4: 32, classIPv6: 128}[m.class] {
				out[i].prefix = n
			}
		}
	}
	return out
}

// matches is patterns plus the names to hide, found by walking the trie from
// each word boundary.
func (s *sanitiser) matches(v string) []match {
	out := s.patterns(v)
	low := strings.ToLower(v)
	out = append(out, s.keptSpans(low)...)
	for i := 0; i < len(low); i++ {
		if i > 0 && isAlnum(low[i-1]) {
			continue
		}
		if end, fake := s.trie.longest(low, i); end > i && (end == len(low) || !isAlnum(low[end])) {
			out = append(out, match{start: i, end: end, class: className, fake: fake})
		}
	}
	return out
}

// namesAPlatformObject says a reference (an event's involvedObject, its regarding or related) is to an object in a
// platform namespace, whose name is the platform's. An owner reference carries no namespace and is not judged here.
func (s *sanitiser) namesAPlatformObject(parent, key string, ref map[string]any) bool {
	if parent == "ownerReferences" || key == "ownerReferences" {
		return false
	}
	ns, _ := ref["namespace"].(string)
	return systemNamespace(ns)
}

// keptSpans are the places in low that hold a name the sanitiser keeps verbatim. A name that is only a part of one
// of them is not a customer's, so it is not replaced: a customer's VM called "storage" must not turn
// openshift-local-storage into openshift-local-obj-001, which no check can read.
//
// A platform namespace's name is kept wherever it is found at a word boundary, so the names of the objects and
// events named after it keep it too. A storage class or a Ceph pool of the platform, and an operator version
// found in a platform namespace, is kept only when a token (a run of letters, digits, dots, hyphens and underscores)
// is exactly that name and no customer's name is the same: a name is not kept on the strength of its shape
// alone, because "ibmc-" or "rook-" in front of a customer's name does not make it the platform's.
func (s *sanitiser) keptSpans(low string) []match {
	var out []match
	for i := 0; i < len(low); i++ {
		if i > 0 && isAlnum(low[i-1]) {
			continue
		}
		if end, _ := s.platformTrie.longest(low, i); end > i {
			out = append(out, match{start: i, end: end, class: classKept, keep: true})
		}
	}
	for _, loc := range platformPrefixRE.FindAllStringIndex(low, -1) {
		if (loc[0] == 0 || !isAlnum(low[loc[0]-1])) && (loc[1] == len(low) || !isAlnum(low[loc[1]])) {
			out = append(out, match{start: loc[0], end: loc[1], class: classKept, keep: true})
		}
	}
	for i := 0; i < len(low); {
		if !isTokenByte(low[i]) {
			i++
			continue
		}
		j := i
		for j < len(low) && isTokenByte(low[j]) {
			j++
		}
		tok := strings.TrimRight(low[i:j], ".-_")
		if _, customer := s.names[tok]; !customer && tok != "" && (s.keptTokens[tok] || cephBuiltinPool(tok)) {
			out = append(out, match{start: i, end: i + len(tok), class: classKept, keep: true})
		}
		i = j
	}
	return out
}

// platformPrefixRE finds the names VirtLens's own reads look for at the start of a name the platform made: KubeVirt's
// pods (virt-launcher-<vm>-x7k2p, virt-handler-x7k2p) and the migrations it creates (kubevirt-evacuation-x7k2p). The
// words are kept; whatever follows them is still looked at, so the VM in a launcher pod's name is hidden.
var platformPrefixRE = regexp.MustCompile(`virt-(?:launcher|handler|controller|api|operator|exportproxy|exportserver)|kubevirt-(?:evacuation|migrate-vm|workload-update)`)

func isTokenByte(c byte) bool { return isAlnum(c) || c == '.' || c == '-' || c == '_' }

// replace applies the matches left to right: earliest start, then longest,
// then lowest class; a match inside an earlier one is dropped.
func (s *sanitiser) replace(v string, ms []match) string {
	if len(ms) == 0 {
		return v
	}
	sort.SliceStable(ms, func(i, j int) bool {
		a, b := ms[i], ms[j]
		if a.start != b.start {
			return a.start < b.start
		}
		if a.end != b.end {
			return a.end > b.end
		}
		return a.class < b.class
	})
	var sb strings.Builder
	pos := 0
	for _, m := range ms {
		if m.start < pos {
			continue
		}
		sb.WriteString(v[pos:m.start])
		if m.keep {
			sb.WriteString(v[m.start:m.end])
		} else {
			sb.WriteString(s.fake(m, v[m.start:m.end]))
		}
		pos = m.end
	}
	sb.WriteString(v[pos:])
	return sb.String()
}

func (s *sanitiser) fake(m match, real string) string {
	key := strings.ToLower(real)
	switch m.class {
	case className:
		return m.fake
	case classEmail:
		return remember(s.emails, key, func(n int) string { return fmt.Sprintf("user-%03d@example.test", n) })
	case classMAC:
		return remember(s.macs, strings.ReplaceAll(key, "-", ":"), func(n int) string {
			return fmt.Sprintf("02:00:00:%02x:%02x:%02x", n>>16&255, n>>8&255, n&255)
		})
	case classUID:
		return remember(s.uids, key, func(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012x", n) })
	case classHex:
		return remember(s.uids, key, func(n int) string { return fmt.Sprintf("%032x", n) })
	case classIBM:
		return remember(s.ids, key, func(n int) string { return fmt.Sprintf("ibm-id-%03d", n) })
	case classIBMWorker:
		return remember(s.workers, key, func(n int) string { return fmt.Sprintf("ibm-worker-%03d", n) })
	case classIBMPool:
		return remember(s.pools, key, func(n int) string { return fmt.Sprintf("ibm-pool-%03d", n) })
	case classImage:
		return s.image(real)
	case classIPv6:
		a, _ := netip.ParseAddr(key)
		if m.prefix > 0 {
			return s.fakeSubnet(a, m.prefix)
		}
		return remember(s.ips, a.WithZone("").String(), func(n int) string { return fmt.Sprintf("2001:db8::%x", n) })
	case classIPv4:
		a, _ := netip.ParseAddr(key)
		if m.prefix > 0 {
			return s.fakeSubnet(a, m.prefix)
		}
		return remember(s.ips, a.String(), func(n int) string {
			// 198.18.0.0/15 is reserved for benchmarking: no real cluster uses it.
			return fmt.Sprintf("198.%d.%d.%d", 18+n>>16&1, n>>8&255, n&255)
		})
	default:
		return remember(s.hosts, key, func(n int) string { return fmt.Sprintf("host-%03d.example.test", n) })
	}
}

// fakeSubnet is the fake of a subnet written a.b.c.d/N: a network address (its
// host bits are zero) of its own, so two subnets stay two and a subnet still
// reads as one. The real address is cut to its network first, so every spelling of
// a subnet gets the same fake. IPv4 networks are laid end to end from 198.18.0.0,
// each on its own boundary; IPv6 ones are 2001:db8:<n>::.
func (s *sanitiser) fakeSubnet(a netip.Addr, bits int) string {
	real := netip.PrefixFrom(a.WithZone(""), bits).Masked()
	return remember(s.nets, real.String(), func(n int) string {
		if a.Is4() {
			const base = uint32(198)<<24 | uint32(18)<<16
			v := base + (uint32(n-1)<<(32-bits))&0x1ffff
			addr := netip.AddrFrom4([4]byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)})
			return netip.PrefixFrom(addr, bits).Masked().Addr().String()
		}
		b := [16]byte{0x20, 0x01, 0x0d, 0xb8}
		at := 4
		if bits > 64 {
			at = 6
		}
		b[at], b[at+1] = byte(n>>8), byte(n)
		return netip.PrefixFrom(netip.AddrFrom16(b), bits).Masked().Addr().String()
	})
}

// image keeps a shared registry's host and the tag or digest, and replaces a
// customer's organisation and repository with fakes, unless the organisation is
// one of the platform's (keepOrgs).
func (s *sanitiser) image(ref string) string {
	host, path, _ := strings.Cut(ref, "/")
	base := strings.ToLower(host)
	for _, b := range []string{"icr.io", "quay.io", "docker.io", "ghcr.io", "gcr.io"} {
		if base == b || strings.HasSuffix(base, "."+b) {
			base = b
		}
	}
	segs := strings.Split(path, "/")
	if len(segs) < 2 || keepOrgs[base][strings.ToLower(segs[0])] {
		return ref
	}
	out := []string{host, remember(s.orgs, strings.ToLower(segs[0]), func(n int) string { return fmt.Sprintf("org-%02d", n) })}
	for _, seg := range segs[1:] {
		out = append(out, remember(s.repos, strings.ToLower(seg), func(n int) string { return fmt.Sprintf("repo-%02d", n) }))
	}
	return strings.Join(out, "/")
}

// remember gives each real value the next fake the first time it is seen.
func remember(m map[string]string, key string, next func(n int) string) string {
	if f, ok := m[key]; ok {
		return f
	}
	f := next(len(m) + 1)
	m[key] = f
	return f
}

// ---- name trie --------------------------------------------------------------

type trieNode struct {
	next map[byte]*trieNode
	fake string
	end  bool
}

func (t *trieNode) insert(name, fake string) {
	n := t
	for i := 0; i < len(name); i++ {
		if n.next == nil {
			n.next = map[byte]*trieNode{}
		}
		c := n.next[name[i]]
		if c == nil {
			c = &trieNode{}
			n.next[name[i]] = c
		}
		n = c
	}
	n.end, n.fake = true, fake
}

// longest returns the end of the longest name in the trie that starts at
// v[i] and is followed by a word boundary, and its fake.
func (t *trieNode) longest(v string, i int) (int, string) {
	best, fake := -1, ""
	n := t
	for j := i; j < len(v); j++ {
		n = n.next[v[j]]
		if n == nil {
			break
		}
		if n.end && (j+1 == len(v) || !isAlnum(v[j+1])) {
			best, fake = j+1, n.fake
		}
	}
	return best, fake
}

// What Regional DR and Kasten name. Every object of the Ramen, csi-addons and Kasten groups is named by the
// customer (a group takes its application's name, a replication its claim's, a policy and a profile the
// customer's own), wherever it lives, including openshift-dr-ops, a system namespace where no other name is hidden.
const (
	kastenConfigGroup = "config.kio.kasten.io"
	kastenAppsGroup   = "apps.kio.kasten.io"
	// brsAgentPrefix and brsConnectorNamespace are where IBM Cloud Backup and Recovery runs: the agent in a namespace the service
	// names with a guid, the connector in the one IBM's install command names.
	brsAgentPrefix        = "brs-backup-agent-"
	brsConnectorNamespace = "ibm-brs-data-source-connector"
	kastenNamespace       = "kasten-io"
)

var drNamedGroups = map[string]bool{"ramendr.openshift.io": true, "replication.storage.openshift.io": true, kastenConfigGroup: true, kastenAppsGroup: true}

// drRefKeys hold the name of a class or replication another object names.
var drRefKeys = map[string]bool{"volumeReplicationClass": true, "volumeReplicationClassName": true, "volumeGroupReplicationClassName": true}

// drRefParents are the maps whose name is the claim a group, a replication or a group replication names, or the
// profile an export names.
var drRefParents = map[string]bool{"dataSource": true, "protectedPVCs": true, "persistentVolumeClaimsRefList": true, "profile": true}

func brsAgentNamespace(ns string) bool {
	return strings.HasPrefix(ns, brsAgentPrefix) && len(ns) > len(brsAgentPrefix)
}

// publicNamespace says a namespace is the one a product installs itself in by default, and says nothing of a customer.
func publicNamespace(ns string) bool { return ns == kastenNamespace || ns == brsConnectorNamespace }

// kastenSelectorKeys are the keys of Kasten's selectors whose values are namespaces or VMs.
const (
	kastenAppNamespace = "k10.kasten.io/appNamespace"
	kastenVMNamespace  = "k10.kasten.io/virtualMachineNamespace"
	kastenVMRef        = "k10.kasten.io/virtualMachineRef"
	kastenAppName      = "k10.kasten.io/appName"
	kastenAppType      = "k10.kasten.io/appType"
)

// collectKasten finds the namespaces and VMs Kasten's selectors and restore point labels name. A selector's match
// labels name a namespace under appNamespace; an expression names namespaces (appNamespace, virtualMachineNamespace)
// or namespace/name pairs (virtualMachineRef); a restore point's labels name its namespace and its application, a
// VM or a namespace by appType.
func (s *sanitiser) collectKasten(m map[string]any, key string) {
	switch {
	case s.group == kastenConfigGroup && key == "matchLabels":
		if v, ok := m[kastenAppNamespace].(string); ok {
			s.addPattern(&s.namespaces, v)
		}
	case s.group == kastenConfigGroup && key == "matchExpressions", s.group == kastenConfigGroup && m["key"] != nil && m["values"] != nil:
		s.collectKastenExpression(m)
	case s.group == kastenAppsGroup && key == "labels":
		if v, ok := m[kastenAppNamespace].(string); ok {
			s.addPattern(&s.namespaces, v)
		}
		if v, ok := m[kastenAppName].(string); ok {
			if m[kastenAppType] == "virtualMachine" {
				s.addPattern(&s.vms, v)
			} else {
				s.addPattern(&s.namespaces, v)
			}
		}
	}
}

func (s *sanitiser) collectKastenExpression(e map[string]any) {
	k, _ := e["key"].(string)
	values, _ := e["values"].([]any)
	for _, v := range values {
		str, ok := v.(string)
		if !ok {
			continue
		}
		switch k {
		case kastenAppNamespace, kastenVMNamespace:
			s.addPattern(&s.namespaces, str)
		case kastenVMRef:
			ns, name, found := strings.Cut(str, "/")
			if !found {
				continue
			}
			s.addPattern(&s.namespaces, ns)
			s.addPattern(&s.vms, name)
		}
	}
}

// addPattern adds a name or a pattern of one. A lone star and the cluster-scoped marker name no one.
func (s *sanitiser) addPattern(set *map[string]bool, v string) {
	if v == "" || v == "*" || v == "kasten-io-cluster" || systemNamespace(v) || publicNamespace(v) {
		return
	}
	addNamespace(set, v)
}

func allDigits(v string) bool {
	return v != "" && strings.Trim(v, "0123456789") == ""
}
