package collector_test

import (
	"context"
	"encoding/pem"
	"net/http"
	"strings"
	"testing"
	"time"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/access"
	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/testcluster"
)

func cfgFor(t *testing.T, c *testcluster.Cluster, token string) *rest.Config {
	t.Helper()
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.Certificate().Raw})
	cfg, _, err := access.TokenConfig(c.URL, token, ca)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func newCluster(t *testing.T) *testcluster.Cluster {
	c := testcluster.New(t)
	c.AddUser("tok-admin", testcluster.User{Name: "kube:admin", All: true})
	c.AddUser("tok-alice", testcluster.User{Name: "alice", Namespaces: []string{"a", "b"}, ListNamespaces: true})
	return c
}

func names(objs []snapshot.Object) []string {
	var out []string
	for _, o := range objs {
		out = append(out, o.Str("metadata", "namespace")+"/"+o.Str("metadata", "name"))
	}
	return out
}

func TestTheDefaultsAreTheArchitectures(t *testing.T) {
	d := collector.Defaults()
	if d.Concurrency != 8 || d.QPS != 50 || d.Burst != 100 || d.PageSize != 500 {
		t.Fatalf("%+v", d)
	}
}

func TestEverythingIsPagedAtFiveHundredWithContinue(t *testing.T) {
	c := newCluster(t)
	c.AddVMs("a", "vm", 1200)
	snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-admin"), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.VMs()) != 1200 || len(snap.VMIs()) != 1200 {
		t.Fatalf("read %d VMs and %d instances, want 1200 each", len(snap.VMs()), len(snap.VMIs()))
	}
	pages := 0
	for _, call := range c.Calls() {
		if strings.HasSuffix(call.Path, "/virtualmachines") {
			pages++
			if !strings.Contains(call.Query, "limit=500") {
				t.Errorf("a page was asked for without limit=500: %s", call.Query)
			}
		}
	}
	if pages != 3 {
		t.Fatalf("1200 VMs took %d pages, want 3", pages)
	}
	if got := snap.VMs()[0].Str("metadata", "name"); got != "vm-0000" || snap.VMs()[1199].Str("metadata", "name") != "vm-1199" {
		t.Fatalf("not in a stable order: %s", got)
	}
}

func TestAFullReadUserListsEachKindOnceClusterWide(t *testing.T) {
	c := newCluster(t)
	c.AddVM("a", "x", "n1")
	c.AddVM("b", "y", "")
	snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-admin"), true)
	if err != nil {
		t.Fatal(err)
	}
	if c.Lists("virtualmachines") != 1 || c.Lists("virtualmachineinstances") != 1 {
		t.Fatalf("lists: vms %d, vmis %d", c.Lists("virtualmachines"), c.Lists("virtualmachineinstances"))
	}
	for _, call := range c.Calls() {
		if strings.Contains(call.Path, "/namespaces/") {
			t.Errorf("a full-read user made a per-namespace call: %s", call.Path)
		}
		if call.Token != "tok-admin" {
			t.Errorf("a call used a token that is not the user's: %+v", call)
		}
	}
	if !snap.Scope.FullRead || len(snap.Scope.Namespaces) != 0 || len(snap.VMs()) != 2 {
		t.Fatalf("scope %+v, %d VMs", snap.Scope, len(snap.VMs()))
	}
	if snap.APICalls != len(c.Calls()) {
		t.Fatalf("snapshot says %d API calls, the cluster saw %d", snap.APICalls, len(c.Calls()))
	}
}

func TestStoredObjectsDropManagedFieldsAndTheLastAppliedAnnotation(t *testing.T) {
	c := newCluster(t)
	c.AddVM("a", "x", "n1")
	snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-admin"), true)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range append(append([]snapshot.Object{}, snap.VMs()...), snap.VMIs()...) {
		if o.Has("metadata", "managedFields") {
			t.Errorf("%s keeps managedFields", o.Str("metadata", "name"))
		}
		if o.Has("metadata", "annotations", "kubectl.kubernetes.io/last-applied-configuration") {
			t.Error("an object keeps the last-applied-configuration annotation")
		}
	}
	if snap.VMs()[0].Str("metadata", "annotations", "example.com/keep") != "yes" || snap.VMs()[0].Str("status", "printableStatus") != "Running" {
		t.Fatal("trimming removed something it should have kept")
	}
}

func TestDiscoveryComesFirstAndAKindTheClusterDoesNotServeIsMissingNotAnError(t *testing.T) {
	c := newCluster(t).WithoutKubeVirt()
	snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-admin"), true)
	if err != nil {
		t.Fatalf("a cluster without KubeVirt is not an error: %v", err)
	}
	if !snap.IsMissing(snapshot.ResVMs) || !snap.IsMissing(snapshot.ResVMIs) || len(snap.VMs()) != 0 {
		t.Fatalf("missing %v", snap.Missing)
	}
	if c.Lists("virtualmachines")+c.Lists("virtualmachineinstances") != 0 {
		t.Fatal("it listed kinds that discovery said are not served")
	}
	if len(snap.Scope.Refusals) != 0 {
		t.Fatalf("a missing kind became a refusal: %+v", snap.Scope.Refusals)
	}
}

func TestALimitedUserOnPlainKubernetesIsReadNamespaceByNamespaceFromTheNamespaceList(t *testing.T) {
	c := newCluster(t)
	c.AddVM("a", "mine", "n1")
	c.AddVM("b", "mine-too", "")
	c.AddVM("secret", "theirs", "n2")
	snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-alice"), false)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(names(snap.VMs()), ","); got != "a/mine,b/mine-too" {
		t.Fatalf("VMs %s", got)
	}
	if got := strings.Join(snap.Scope.Namespaces, ","); got != "a,b" || snap.Scope.FullRead {
		t.Fatalf("scope %+v", snap.Scope)
	}
	for _, call := range c.Calls() {
		if strings.HasSuffix(call.Path, "/virtualmachines") || strings.HasSuffix(call.Path, "/virtualmachineinstances") {
			if !strings.Contains(call.Path, "/namespaces/") {
				t.Errorf("a limited user's read was cluster-wide: %s", call.Path)
			}
			if strings.Contains(call.Path, "/secret/") {
				t.Errorf("read a namespace the user was not given: %s", call.Path)
			}
		}
	}
}

func TestOnPlainKubernetesTheNamespacesFlagReplacesTheNamespaceList(t *testing.T) {
	c := newCluster(t)
	c.AddUser("tok-bob", testcluster.User{Name: "bob", Namespaces: []string{"a", "b"}}) // may not list namespaces
	c.AddVM("a", "x", "")
	c.AddVM("b", "y", "")
	snap, err := collector.New(collector.Options{Namespaces: []string{"b"}}).Collect(context.Background(), cfgFor(t, c, "tok-bob"), false)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(names(snap.VMs()), ","); got != "b/y" {
		t.Fatalf("VMs %s", got)
	}
	for _, call := range c.Calls() {
		if call.Path == "/api/v1/namespaces" {
			t.Error("listed namespaces although --namespaces was given")
		}
	}
}

func TestWithoutAnyWayToKnowTheNamespacesTheRefusalNamesTheNamespaceList(t *testing.T) {
	c := newCluster(t)
	c.AddUser("tok-bob", testcluster.User{Name: "bob", Namespaces: []string{"a"}}) // may not list namespaces
	c.AddVM("a", "x", "")
	snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-bob"), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.VMs()) != 0 || len(snap.Scope.Refusals) != 1 || snap.Scope.Refusals[0].Resource != "namespaces" {
		t.Fatalf("VMs %d refusals %+v", len(snap.VMs()), snap.Scope.Refusals)
	}
	if !strings.Contains(snap.Scope.Refusals[0].Role, "--namespaces") {
		t.Fatalf("the refusal does not say how to get past it: %s", snap.Scope.Refusals[0].Role)
	}
}

func TestOnOpenShiftALimitedUsersNamespacesComeFromTheProjectsAPI(t *testing.T) {
	c := newCluster(t).AsOpenShift()
	c.AddUser("tok-carol", testcluster.User{Name: "carol", Namespaces: []string{"b"}}) // no namespace-list right
	c.AddVM("a", "x", "")
	c.AddVM("b", "y", "")
	snap, err := collector.New(collector.Options{Namespaces: []string{"a"}}).Collect(context.Background(), cfgFor(t, c, "tok-carol"), false)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(names(snap.VMs()), ","); got != "b/y" {
		t.Fatalf("VMs %s (--namespaces must not override the projects the user can see)", got)
	}
	sawProjects := false
	for _, call := range c.Calls() {
		sawProjects = sawProjects || call.Path == "/apis/project.openshift.io/v1/projects"
		if call.Path == "/api/v1/namespaces" {
			t.Error("listed namespaces on OpenShift")
		}
	}
	if !sawProjects {
		t.Fatal("never listed projects")
	}
}

func TestA403GivesARefusalNamingThatOneResourceAndARoleForItAlone(t *testing.T) {
	c := newCluster(t)
	c.AddUser("tok-dan", testcluster.User{Name: "dan", Namespaces: []string{"a"}, ListNamespaces: true, Forbidden: []string{"virtualmachineinstances"}})
	c.AddVM("a", "x", "n1")
	snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-dan"), false)
	if err != nil {
		t.Fatalf("a refused kind is not a failed refresh: %v", err)
	}
	if len(snap.VMs()) != 1 || len(snap.VMIs()) != 0 {
		t.Fatalf("VMs %d, instances %d", len(snap.VMs()), len(snap.VMIs()))
	}
	if len(snap.Scope.Refusals) != 1 {
		t.Fatalf("refusals %+v", snap.Scope.Refusals)
	}
	r := snap.Scope.Refusals[0]
	if r.Resource != snapshot.ResVMIs || r.Namespace != "a" || r.Verb != "list" {
		t.Fatalf("refusal %+v", r)
	}
	if !strings.Contains(r.Role, "virtualmachineinstances") || !strings.Contains(r.Role, "-n a") {
		t.Errorf("the role does not name the resource and namespace: %s", r.Role)
	}
	for _, wide := range []string{"virtualmachines.", "cluster-admin", "cluster-reader", "admin", "view", "*"} {
		if strings.Contains(r.Role, wide) {
			t.Errorf("the role names more than the one resource (%q): %s", wide, r.Role)
		}
	}
	if !snap.Refused(snapshot.ResVMIs) || snap.Refused(snapshot.ResVMs) {
		t.Fatal("Refused does not match")
	}
}

func TestARefusedClusterWideListIsOneRefusalWithNoNamespace(t *testing.T) {
	c := newCluster(t)
	c.AddUser("tok-eve", testcluster.User{Name: "eve", All: true, Forbidden: []string{"virtualmachines"}})
	snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-eve"), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Scope.Refusals) != 1 || snap.Scope.Refusals[0].Namespace != "" || !snap.Refused(snapshot.ResVMs) {
		t.Fatalf("%+v", snap.Scope.Refusals)
	}
	if !strings.Contains(snap.Scope.Refusals[0].Role, "clusterrole") {
		t.Fatalf("a cluster-wide refusal should suggest a cluster-wide role: %s", snap.Scope.Refusals[0].Role)
	}
}

func TestListsRunAtMostTheConfiguredNumberAtOnce(t *testing.T) {
	c := newCluster(t)
	c.AddUser("tok-many", testcluster.User{Name: "many", Namespaces: []string{"n1", "n2", "n3", "n4", "n5", "n6", "n7", "n8"}, ListNamespaces: true})
	for _, ns := range []string{"n1", "n2", "n3", "n4", "n5", "n6", "n7", "n8"} {
		c.AddVM(ns, "x", "n")
	}
	c.SetDelay(60 * time.Millisecond)
	if _, err := collector.New(collector.Options{Concurrency: 3}).Collect(context.Background(), cfgFor(t, c, "tok-many"), false); err != nil {
		t.Fatal(err)
	}
	if got := c.MaxInFlight(); got < 2 || got > 3 {
		t.Fatalf("at most 3 lists at once were allowed; the cluster saw %d", got)
	}
}

func TestTheClientIsRateLimitedAsConfigured(t *testing.T) {
	cfg := collector.New(collector.Options{QPS: 7, Burst: 9}).Configure(&rest.Config{Host: "https://x"})
	if cfg.QPS != 7 || cfg.Burst != 9 {
		t.Fatalf("QPS %v burst %d", cfg.QPS, cfg.Burst)
	}
	def := collector.New(collector.Options{}).Configure(&rest.Config{Host: "https://x"})
	if def.QPS != 50 || def.Burst != 100 {
		t.Fatalf("defaults QPS %v burst %d", def.QPS, def.Burst)
	}
}

func TestAReadStopsWhenItsContextEnds(t *testing.T) {
	c := newCluster(t)
	c.AddVM("a", "x", "n")
	c.SetDelay(5 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := collector.New(collector.Options{}).Collect(ctx, cfgFor(t, c, "tok-admin"), true)
	if err == nil || time.Since(start) > 2*time.Second {
		t.Fatalf("err %v after %v", err, time.Since(start))
	}
}

func TestAWriteIsNeverMade(t *testing.T) {
	c := newCluster(t)
	c.AddVM("a", "x", "n")
	for _, token := range []string{"tok-admin", "tok-alice"} {
		_, _ = collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, token), token == "tok-admin")
	}
	for _, call := range c.Calls() {
		if call.Method != http.MethodGet {
			t.Errorf("the collector sent %s %s", call.Method, call.Path)
		}
	}
}
