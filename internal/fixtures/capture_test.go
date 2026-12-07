package fixtures_test

import (
	"bytes"
	"context"
	"encoding/pem"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/access"
	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/fixtures"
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

func lab(t *testing.T) *testcluster.Cluster {
	c := testcluster.New(t)
	c.AddUser("tok-admin", testcluster.User{Name: "jsmith", All: true})
	c.AddVM("payroll-prod", "payroll-db-01", "acme-wkr-7")
	c.AddVM("finance-eu", "hr-web-02", "")
	return c
}

func TestCaptureReadsEveryRegisteredKindButNeverSecrets(t *testing.T) {
	t.Cleanup(snapshot.Register(snapshot.Kind{Group: "example.com", Version: "v1", Resource: "widgets", Namespaced: true}))
	t.Cleanup(snapshot.Register(snapshot.Kind{Version: "v1", Resource: "secrets", Namespaced: true}))
	c := lab(t)
	c.Define("example.com", "v1", "widgets", "Widget", true)
	c.Add("widgets", "payroll-prod", "w1", map[string]any{"apiVersion": "example.com/v1", "kind": "Widget"})
	c.Define("", "v1", "secrets", "Secret", true)
	c.Add("secrets", "payroll-prod", "payroll-db-credentials", map[string]any{"apiVersion": "v1", "kind": "Secret", "data": map[string]any{"password": "s3cr3t-T0ken-value"}})

	raw, id, err := fixtures.Capture(context.Background(), collector.New(collector.Options{}), cfgFor(t, c, "tok-admin"),
		fixtures.CaptureInfo{ClusterName: "acme-prod-cluster", VirtLensVersion: "v-test"})
	if err != nil {
		t.Fatal(err)
	}
	if raw.Meta.ClusterName != "acme-prod-cluster" || raw.Meta.VirtLensVersion != "v-test" || !raw.Meta.FullRead || raw.Meta.SanitisationVersion != 0 {
		t.Fatalf("%+v", raw.Meta)
	}
	if !contains(id.Users, "jsmith") || id.APIHost == "" || id.ClusterName != "acme-prod-cluster" {
		t.Fatalf("the sanitiser was not told what to hide: %+v", id)
	}
	san, err := fixtures.Sanitise(raw, id)
	if err != nil {
		t.Fatal(err)
	}
	s := san.Snapshot()
	if len(s.VMs()) != 2 || len(s.VMIs()) != 1 || len(s.Of("widgets.example.com")) != 1 {
		t.Fatalf("%d VMs %d VMIs %d widgets: a registered kind was not captured", len(s.VMs()), len(s.VMIs()), len(s.Of("widgets.example.com")))
	}
	if len(s.Of("secrets")) != 0 {
		t.Fatal("secrets were captured")
	}
	_, content := written(t, san)
	for _, real := range []string{"payroll", "finance-eu", "hr-web-02", "acme", "jsmith", "s3cr3t", c.URL, "127.0.0.1"} {
		if strings.Contains(strings.ToLower(content), strings.ToLower(real)) {
			t.Errorf("%q survived capture and sanitising", real)
		}
	}
	for _, call := range c.Calls() {
		if call.Method != http.MethodGet && !strings.Contains(call.Path, "selfsubject") {
			t.Errorf("capture sent %s %s", call.Method, call.Path)
		}
	}
	if v := c.Violations(); len(v) != 0 {
		t.Fatalf("capture wrote to the cluster: %v", v)
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func TestCaptureTheUsersOwnRightsDecideWhatIsInTheBundle(t *testing.T) {
	c := testcluster.New(t)
	c.AddUser("tok-alice", testcluster.User{Name: "alice", Namespaces: []string{"payroll-prod"}, ListNamespaces: true})
	c.AddVM("payroll-prod", "payroll-db-01", "")
	c.AddVM("finance-eu", "hr-web-02", "")
	raw, _, err := fixtures.Capture(context.Background(), collector.New(collector.Options{}), cfgFor(t, c, "tok-alice"), fixtures.CaptureInfo{ClusterName: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if raw.Meta.FullRead || len(raw.Snapshot().VMs()) != 1 {
		t.Fatalf("a limited user's bundle must hold only their own VM and say it is not a full read: %+v", raw.Meta)
	}
}

// Round trip: capture, sanitise, write, read, load: the loaded snapshot is the
// sanitised source snapshot.
func TestCaptureWriteReadLoadEqualsTheSanitisedSourceSnapshot(t *testing.T) {
	c := lab(t)
	raw, id, err := fixtures.Capture(context.Background(), collector.New(collector.Options{}), cfgFor(t, c, "tok-admin"), fixtures.CaptureInfo{ClusterName: "acme-prod-cluster"})
	if err != nil {
		t.Fatal(err)
	}
	san, err := fixtures.Sanitise(raw, id)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := fixtures.Write(&buf, san); err != nil {
		t.Fatal(err)
	}
	back, err := fixtures.Read(&buf)
	if err != nil {
		t.Fatal(err)
	}
	want, got := san.Snapshot(), back.Snapshot()
	if !reflect.DeepEqual(want.Objects, got.Objects) || !reflect.DeepEqual(want.Scope, got.Scope) ||
		!reflect.DeepEqual(want.Missing, got.Missing) || !want.TakenAt.Equal(got.TakenAt) {
		t.Fatalf("loaded snapshot differs from the sanitised source:\nwant %+v\ngot  %+v", want, got)
	}
	if len(got.VMs()) != 2 {
		t.Fatalf("%d VMs", len(got.VMs()))
	}
}
