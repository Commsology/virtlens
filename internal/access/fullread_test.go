package access_test

import (
	"context"
	"encoding/pem"
	"net/http"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/access"
	"github.com/neil1taylor/virtlens/internal/testcluster"
)

var kubevirtKinds = []access.Resource{
	{Group: "kubevirt.io", Name: "virtualmachines"},
	{Group: "kubevirt.io", Name: "virtualmachineinstances"},
}

func clusterWithUsers(t *testing.T) *testcluster.Cluster {
	t.Helper()
	c := testcluster.New(t)
	c.AddUser("tok-admin", testcluster.User{Name: "kube:admin", All: true})
	c.AddUser("tok-alice", testcluster.User{Name: "alice", Namespaces: []string{"a"}})
	c.AddUser("tok-partial", testcluster.User{Name: "pat", All: true, Forbidden: []string{"virtualmachineinstances"}})
	return c
}

func TestFullReadMeansTheClusterSaysTheUserMayListEveryKindInEveryNamespace(t *testing.T) {
	c := clusterWithUsers(t)
	ca := pemOf(c)
	for token, want := range map[string]bool{"tok-admin": true, "tok-alice": false, "tok-partial": false} {
		cfg, _, err := access.TokenConfig(c.URL, token, ca)
		if err != nil {
			t.Fatal(err)
		}
		got, err := access.CanListEverything(context.Background(), cfg, kubevirtKinds)
		if err != nil {
			t.Fatalf("%s: %v", token, err)
		}
		if got != want {
			t.Errorf("%s: full-read %v, want %v", token, got, want)
		}
	}
}

func TestTheFullReadCheckUsesTheUsersOwnTokenAndOnlyPostsReviews(t *testing.T) {
	c := clusterWithUsers(t)
	cfg, _, _ := access.TokenConfig(c.URL, "tok-alice", pemOf(c))
	if _, err := access.CanListEverything(context.Background(), cfg, kubevirtKinds); err != nil {
		t.Fatal(err)
	}
	calls := c.Calls()
	if len(calls) == 0 {
		t.Fatal("the check asked the cluster nothing")
	}
	for _, call := range calls {
		if call.Token != "tok-alice" || call.Method != http.MethodPost || !strings.HasSuffix(call.Path, "/selfsubjectaccessreviews") {
			t.Errorf("unexpected call %+v", call)
		}
	}
	if v := c.Violations(); len(v) != 0 {
		t.Fatalf("writes: %v", v)
	}
}

func TestAnUnreachableClusterIsAnErrorNotFullRead(t *testing.T) {
	cfg, _, _ := access.TokenConfig("https://127.0.0.1:9", "tok", nil)
	got, err := access.CanListEverything(context.Background(), cfg, kubevirtKinds)
	if err == nil || got {
		t.Fatalf("got %v, %v", got, err)
	}
}

// The session client refuses every write but SelfSubjectReview. A
// SelfSubjectAccessReview is allowed only for the full-read check, which says
// so on its own requests; anything else made with the same client is refused.
func TestOnlyTheFullReadCheckMayPostASelfSubjectAccessReview(t *testing.T) {
	c := clusterWithUsers(t)
	cfg, _, _ := access.TokenConfig(c.URL, "tok-admin", pemOf(c))
	hc, err := access.HTTPClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("POST", c.URL+"/apis/authorization.k8s.io/v1/selfsubjectaccessreviews", strings.NewReader("{}"))
	if res, err := hc.Do(req); err == nil || !strings.Contains(err.Error(), "read-only") {
		if res != nil {
			_ = res.Body.Close()
		}
		t.Fatalf("a bare SelfSubjectAccessReview was not refused: %v", err)
	}
	for _, p := range []string{"/apis/authorization.k8s.io/v1/subjectaccessreviews", "/apis/kubevirt.io/v1/namespaces/a/virtualmachines"} {
		req, _ := http.NewRequest("POST", c.URL+p, strings.NewReader("{}"))
		req = req.WithContext(access.AllowReviews(context.Background()))
		if res, err := hc.Do(req); err == nil || !strings.Contains(err.Error(), "read-only") {
			if res != nil {
				_ = res.Body.Close()
			}
			t.Errorf("POST %s was allowed under the review marker: %v", p, err)
		}
	}
	if v := c.Violations(); len(v) != 0 {
		t.Fatalf("the fake cluster saw writes: %v", v)
	}
}

func pemOf(c *testcluster.Cluster) []byte {
	return pemEncode(c.Certificate().Raw)
}

func pemEncode(der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}
