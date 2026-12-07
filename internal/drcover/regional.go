package drcover

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// What Regional DR says of one VM.
const (
	RDNotInstalled = "Not installed"
	RDNoDisks      = "No persistent disk"
	RDNone         = "No replication group lists its disks"
	RDInGroup      = "In a replication group"
	RDPartly       = "Some disks in a replication group"
	RDNotListed    = "Group covers its namespace but does not list its disks"
	RDUnknown      = "Not known"
)

// What a Regional DR issue is.
const (
	IssueNotProtected = "not in sync"
	IssuePartly       = "partly listed"
	IssueStale        = "stale"
)

// Issue is one reason DR001 names a VM.
type Issue struct{ Kind, Detail string }

// Regional is what the volume replication groups say of one VM.
type Regional struct {
	State, Why  string
	Role, Group string
	// Group names every group that lists one of the VM's disks (sorted, joined by a comma); Role and Interval are the groups' common
	// role and schedule, "" when they differ or are not given.
	// Interval is the group's schedule as written ("5m"); "" when it has none.
	Interval string
	// LastSync is the oldest last-sync time of the VM's listed disks, or the group's own when no disk has one.
	LastSync time.Time
	HasSync  bool
	// Protected is the group's DataProtected condition for the VM's disks: "True", "False", or "" when it says nothing.
	Protected    string
	ProtectedWhy string
	// Unlisted are the VM's disks the group does not list, when it lists others.
	Unlisted []string
	Issues   []Issue
}

// Whether the replication class a cloned disk is protected through sets flattenMode to force.
const (
	FlattenForce   = "force"
	FlattenNever   = "not force"
	FlattenUnknown = "not known"
)

// Clone is a disk made from a snapshot, in a namespace Regional DR covers.
type Clone struct {
	Claim, Flatten, Why string
	Classes             []string
	Protected           string
}

type listedClaim struct {
	group      *group
	conditions map[string][2]string // type -> status, reason
	lastSync   time.Time
	hasSync    bool
}

// effective is the claim's own last sync, or its group's when the claim has none: the group's time is the last sync of all its claims.
func (c *listedClaim) effective() (time.Time, bool) {
	if c.hasSync {
		return c.lastSync, true
	}
	return c.group.lastGroupSync, c.group.hasGroupSync
}

type group struct {
	name, ns, role, interval string
	protectedNamespaces      []string
	lastGroupSync            time.Time
	hasGroupSync             bool
	conditions               map[string][2]string
}

type regionalIndex struct {
	claims map[string]*listedClaim // by namespace/name
	groups []*group
}

func conditionsOf(list []snapshot.Object) map[string][2]string {
	out := map[string][2]string{}
	for _, c := range list {
		out[c.Str("type")] = [2]string{c.Str("status"), c.Str("reason")}
	}
	return out
}

func (a *Assessment) assessRegional(s *snapshot.Snapshot) {
	id := snapshot.ResVolumeReplicationGroups
	switch availability(s, id) {
	case neverListed:
		a.Regional = Product{State: ProdNotKnown, Why: "Regional DR's volume replication groups were not captured in this bundle, so Regional DR is not known."}
		return
	case notServed:
		a.Regional = Product{State: ProdNotInstalled, Why: "Regional DR is not installed: the cluster does not serve " + id + "."}
		return
	case refused:
		a.Regional = Product{State: ProdNotKnown, Why: s.NotListedBecause(id, "Your rights do not allow listing volume replication groups") + ", so Regional DR is not known."}
		return
	}
	a.Regional = Product{State: ProdRead}
	idx := &regionalIndex{claims: map[string]*listedClaim{}}
	for _, o := range s.Of(id) {
		g := &group{name: o.Str("metadata", "name"), ns: o.Str("metadata", "namespace"), role: o.Str("status", "state"),
			interval: o.Str("spec", "async", "schedulingInterval"), conditions: conditionsOf(o.List("status", "conditions"))}
		if l, ok := o.Map("spec")["protectedNamespaces"].([]any); ok {
			for _, n := range l {
				if str, ok := n.(string); ok {
					g.protectedNamespaces = append(g.protectedNamespaces, str)
				}
			}
		}
		g.lastGroupSync, g.hasGroupSync = parseTime(o.Str("status", "lastGroupSyncTime"))
		idx.groups = append(idx.groups, g)
		for _, p := range o.List("status", "protectedPVCs") {
			k := key(p.Str("namespace"), p.Str("name"))
			if _, dup := idx.claims[k]; dup {
				continue
			}
			c := &listedClaim{group: g, conditions: conditionsOf(p.List("conditions"))}
			c.lastSync, c.hasSync = parseTime(p.Str("lastSyncTime"))
			idx.claims[k] = c
		}
	}
	a.regional = idx
	a.clones = newCloneIndex(s)
}

var intervalRE = regexp.MustCompile(`^(\d+)([mhd])$`)

// parseInterval reads a schedule written <number><m, h or d>.
func parseInterval(v string) (time.Duration, bool) {
	m := intervalRE.FindStringSubmatch(v)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil || n <= 0 {
		return 0, false
	}
	unit := map[string]time.Duration{"m": time.Minute, "h": time.Hour, "d": 24 * time.Hour}[m[2]]
	return time.Duration(n) * unit, true
}

// ago says how long ago in the words a person reads.
func ago(d time.Duration) string {
	switch {
	case d < 120*time.Minute:
		return fmt.Sprintf("%d minutes", int(d/time.Minute))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d hours", int(d/time.Hour))
	}
	return fmt.Sprintf("%d days", int(d/(24*time.Hour)))
}

func (a *Assessment) regionalOf(vm snapshot.Object) (Regional, []Clone) {
	switch a.Regional.State {
	case ProdNotInstalled:
		return Regional{State: RDNotInstalled, Why: a.Regional.Why}, nil
	case ProdNotKnown:
		return Regional{State: RDUnknown, Why: a.Regional.Why}, nil
	}
	ns := vm.Str("metadata", "namespace")
	claims := vmClaims(vm)
	if len(claims) == 0 {
		return Regional{State: RDNoDisks}, nil
	}
	var listed []string
	var entries []*listedClaim
	var unlisted []string
	for _, c := range claims {
		if e := a.regional.claims[key(ns, c)]; e != nil {
			listed = append(listed, c)
			entries = append(entries, e)
		} else {
			unlisted = append(unlisted, c)
		}
	}
	var r Regional
	if len(listed) == 0 {
		g := a.regional.covering(ns)
		switch {
		case g != nil:
			r = Regional{State: RDNotListed, Group: g.name, Role: g.role, Interval: g.interval}
			return r, a.clonesOf(ns, claims, nil)
		case a.limited:
			return Regional{State: RDUnknown, Why: "A volume replication group may lie in a namespace outside your namespaces, so it is not known whether one lists this VM's disks."}, nil
		}
		return Regional{State: RDNone}, nil
	}
	groups, role, interval := groupsOf(entries)
	r = Regional{State: RDInGroup, Group: groups, Role: role, Interval: interval}
	if len(unlisted) > 0 {
		r.State, r.Unlisted = RDPartly, unlisted
	}
	r.Protected, r.ProtectedWhy = protectedOf(entries)
	r.LastSync, r.HasSync = oldestSync(entries)
	r.Issues = a.issues(r, listed, entries)
	return r, a.clonesOf(ns, claims, listed)
}

// groupsOf names the groups that list the VM's disks, and their common role and schedule ("" when they differ or are not given).
func groupsOf(entries []*listedClaim) (names, role, interval string) {
	var list []string
	for i, e := range entries {
		list = append(list, e.group.name)
		if i == 0 {
			role, interval = e.group.role, e.group.interval
			continue
		}
		if e.group.role != role {
			role = ""
		}
		if e.group.interval != interval {
			interval = ""
		}
	}
	return joinNames(sortedUnique(list)), role, interval
}

// covering is a group in the namespace, or one that names it among the namespaces it protects.
func (x *regionalIndex) covering(ns string) *group {
	for _, g := range x.groups {
		if g.ns == ns {
			return g
		}
	}
	for _, g := range x.groups {
		for _, p := range g.protectedNamespaces {
			if p == ns {
				return g
			}
		}
	}
	return nil
}

// protectedOf is what DataProtected says of the VM's listed disks: False if any says so, True when every one says True, and nothing
// otherwise. Groups that say nothing of their disks are asked for their own condition.
func protectedOf(entries []*listedClaim) (status, why string) {
	trues, saying := 0, 0
	for _, e := range entries {
		c, ok := e.conditions["DataProtected"]
		if !ok {
			continue
		}
		saying++
		if c[0] == "False" && status != "False" {
			status, why = "False", c[1]
		}
		if c[0] == "True" {
			trues++
		}
	}
	switch {
	case status == "False":
		return status, why
	case saying > 0 && trues == len(entries):
		return "True", ""
	case saying == 0:
		gTrues, gSaying := 0, 0
		seen := map[*group]bool{}
		for _, e := range entries {
			if seen[e.group] {
				continue
			}
			seen[e.group] = true
			if c, ok := e.group.conditions["DataProtected"]; ok && (c[0] == "True" || c[0] == "False") {
				gSaying++
				if c[0] == "False" {
					return "False", c[1]
				}
				gTrues++
			}
		}
		if gSaying == len(seen) && gTrues > 0 {
			return "True", ""
		}
	}
	return "", ""
}

// oldestSync is the oldest of the disks' last syncs.
func oldestSync(entries []*listedClaim) (time.Time, bool) {
	var oldest time.Time
	found := false
	for _, e := range entries {
		if t, ok := e.effective(); ok && (!found || t.Before(oldest)) {
			oldest, found = t, true
		}
	}
	return oldest, found
}

// issues judges each listed disk by its own group: a Secondary group's disks are not judged, a Primary group's are checked against its schedule.
func (a *Assessment) issues(r Regional, listed []string, entries []*listedClaim) []Issue {
	var out []Issue
	active := 0
	notInSync, stale := false, false
	for i, e := range entries {
		g := e.group
		if g.role == "Secondary" {
			continue
		}
		active++
		if c, ok := e.conditions["DataProtected"]; ok && c[0] == "False" && !notInSync {
			notInSync = true
			out = append(out, Issue{IssueNotProtected, fmt.Sprintf("Regional DR reports the data of %s not in sync (the group's DataProtected condition is False, reason %s).", listed[i], orNone(c[1]))})
		}
		if t, ok := e.effective(); ok && g.role == "Primary" && a.timeKnown && !stale {
			if iv, ok := parseInterval(g.interval); ok && a.now.Sub(t) > 2*iv {
				stale = true
				out = append(out, Issue{IssueStale, fmt.Sprintf("%s last synced %s ago, more than twice the %s schedule.", listed[i], ago(a.now.Sub(t)), g.interval)})
			}
		}
	}
	if active > 0 && len(r.Unlisted) > 0 {
		out = append([]Issue{{IssuePartly, fmt.Sprintf("The replication group %s lists %s but not %s.", r.Group, joinNames(listed), joinNames(r.Unlisted))}}, out...)
		sort.SliceStable(out, func(i, j int) bool { return issueOrder(out[i].Kind) < issueOrder(out[j].Kind) })
	}
	return out
}

func issueOrder(kind string) int {
	switch kind {
	case IssueNotProtected:
		return 0
	case IssuePartly:
		return 1
	}
	return 2
}

func orNone(s string) string {
	if s == "" {
		return "not given"
	}
	return s
}

// ---- disks made from a snapshot ----------------------------------------------------------------

// A disk made from a snapshot has an RBD parent, and ceph-csi refuses to enable mirroring on it unless the class
// sets flattenMode to force (research/2026-11-20-t49-dr-and-backup-sources.md). VirtLens cannot read the parent, so it
// reads what makes one.
type cloneIndex struct {
	pvcs                  map[string]snapshot.Object
	dvs                   map[string]snapshot.Object
	dataSources           map[string]snapshot.Object
	storageClasses        map[string]string // name -> provisioner
	vrByClaim             map[string]string // namespace/claim -> class
	vgrByClaim            map[string][2]string
	vrClasses, vgrClasses map[string]snapshot.Object
	classesWhy            string
}

func newCloneIndex(s *snapshot.Snapshot) *cloneIndex {
	x := &cloneIndex{pvcs: map[string]snapshot.Object{}, dvs: map[string]snapshot.Object{}, dataSources: map[string]snapshot.Object{}, storageClasses: map[string]string{},
		vrByClaim: map[string]string{}, vgrByClaim: map[string][2]string{}, vrClasses: map[string]snapshot.Object{}, vgrClasses: map[string]snapshot.Object{}}
	for _, p := range s.Of(snapshot.ResPVCs) {
		x.pvcs[key(p.Str("metadata", "namespace"), p.Str("metadata", "name"))] = p
	}
	for _, d := range s.Of(snapshot.ResDataVolumes) {
		x.dvs[key(d.Str("metadata", "namespace"), d.Str("metadata", "name"))] = d
	}
	for _, d := range s.Of(snapshot.ResDataSources) {
		x.dataSources[key(d.Str("metadata", "namespace"), d.Str("metadata", "name"))] = d
	}
	for _, c := range s.Of(snapshot.ResStorageClasses) {
		x.storageClasses[c.Str("metadata", "name")] = c.Str("provisioner")
	}
	for _, v := range s.Of(snapshot.ResVolumeReplications) {
		if v.Str("spec", "dataSource", "kind") == "PersistentVolumeClaim" {
			x.vrByClaim[key(v.Str("metadata", "namespace"), v.Str("spec", "dataSource", "name"))] = v.Str("spec", "volumeReplicationClass")
		}
	}
	for _, g := range s.Of(snapshot.ResVolumeGroupReplications) {
		pair := [2]string{g.Str("spec", "volumeGroupReplicationClassName"), g.Str("spec", "volumeReplicationClassName")}
		for _, r := range g.List("status", "persistentVolumeClaimsRefList") {
			x.vgrByClaim[key(g.Str("metadata", "namespace"), r.Str("name"))] = pair
		}
	}
	for _, c := range s.Of(snapshot.ResVolumeReplicationClasses) {
		x.vrClasses[c.Str("metadata", "name")] = c
	}
	for _, c := range s.Of(snapshot.ResVolumeGroupReplicationClasses) {
		x.vgrClasses[c.Str("metadata", "name")] = c
	}
	for _, id := range []string{snapshot.ResVolumeReplications, snapshot.ResVolumeReplicationClasses} {
		if availability(s, id) != readable {
			x.classesWhy = "The replication classes could not be read (" + id + "), so the class a disk is protected through is not known."
		}
	}
	return x
}

// snapshotClone says a claim was made from a snapshot: its data source is a volume snapshot, or the data volume
// that made it has a snapshot source, directly or through the data source it names.
func (x *cloneIndex) snapshotClone(ns, claim string) bool {
	if p := x.pvcs[key(ns, claim)]; p != nil && p.Str("spec", "dataSourceRef", "kind") == "VolumeSnapshot" {
		return true
	}
	dv := x.dvs[key(ns, claim)]
	if dv == nil {
		return false
	}
	if dv.Has("spec", "source", "snapshot") {
		return true
	}
	if dv.Str("spec", "sourceRef", "kind") == "DataSource" {
		dsNS := dv.Str("spec", "sourceRef", "namespace")
		if dsNS == "" {
			dsNS = ns
		}
		if ds := x.dataSources[key(dsNS, dv.Str("spec", "sourceRef", "name"))]; ds != nil {
			return ds.Has("status", "source", "snapshot") || ds.Has("spec", "source", "snapshot")
		}
	}
	return false
}

// onRBD says the claim's storage class is provisioned by ceph-csi's RBD driver, the one that mirrors.
func (x *cloneIndex) onRBD(ns, claim string) bool {
	p := x.pvcs[key(ns, claim)]
	if p == nil {
		return false
	}
	prov := x.storageClasses[p.Str("spec", "storageClassName")]
	return prov == "rbd.csi.ceph.com" || strings.HasSuffix(prov, ".rbd.csi.ceph.com")
}

// clonesOf lists the disks of the VM that are made from a snapshot, on RBD, and covered by Regional DR: the
// ones a group lists (or, when it lists none, every disk of a VM in a namespace a group covers).
func (a *Assessment) clonesOf(ns string, claims, listed []string) []Clone {
	scope := claims
	if listed != nil {
		scope = listed
	}
	var out []Clone
	for _, c := range scope {
		if !a.clones.snapshotClone(ns, c) || !a.clones.onRBD(ns, c) {
			continue
		}
		cl := a.clones.classOf(ns, c)
		if e := a.regional.claims[key(ns, c)]; e != nil {
			cl.Protected = e.conditions["DataProtected"][0]
		}
		out = append(out, cl)
	}
	return out
}

func (x *cloneIndex) classOf(ns, claim string) Clone {
	cl := Clone{Claim: claim}
	var vrNames, vgrNames []string
	if c := x.vrByClaim[key(ns, claim)]; c != "" {
		vrNames = append(vrNames, c)
	}
	if pair, ok := x.vgrByClaim[key(ns, claim)]; ok {
		if pair[0] != "" {
			vgrNames = append(vgrNames, pair[0])
		}
		if pair[1] != "" {
			vrNames = append(vrNames, pair[1])
		}
	}
	vrNames, vgrNames = sortedUnique(vrNames), sortedUnique(vgrNames)
	cl.Classes = append(append([]string{}, vgrNames...), vrNames...)
	if len(cl.Classes) == 0 {
		cl.Flatten = FlattenUnknown
		cl.Why = firstNonEmpty(x.classesWhy, "No volume replication or group replication names this disk, so the class it is protected through is not known.")
		return cl
	}
	forced, missing := false, []string{}
	judge := func(names []string, set map[string]snapshot.Object) {
		for _, n := range names {
			obj := set[n]
			if obj == nil {
				missing = append(missing, n)
				continue
			}
			if obj.Str("spec", "parameters", "flattenMode") == "force" {
				forced = true
			}
		}
	}
	judge(vrNames, x.vrClasses)
	judge(vgrNames, x.vgrClasses)
	switch {
	case forced:
		cl.Flatten = FlattenForce
	case len(missing) > 0:
		cl.Flatten = FlattenUnknown
		cl.Why = "The class " + joinNames(missing) + " could not be read, so whether it forces flattening is not known."
	default:
		cl.Flatten = FlattenNever
	}
	return cl
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
