package testcluster_test

import (
	"crypto/tls"
	"net/http"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/testcluster"
)

// The fake cluster is the transport the "never write" rule is tested against,
// so it has its own test: exactly the three self-reviews may be POSTed; every
// other write from any client is recorded and fails the test that caused it.
func TestOnlyTheThreeSelfReviewsMayBePosted(t *testing.T) {
	c := testcluster.New(t)
	c.RecordViolationsOnly()
	c.AddUser("tok", testcluster.User{Name: "alice", All: true})
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}} //nolint:gosec // a test double
	do := func(method, path string) {
		req, _ := http.NewRequest(method, c.URL+path, strings.NewReader("{}"))
		req.Header.Set("Authorization", "Bearer tok")
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
	}
	for _, p := range []string{
		"/apis/authentication.k8s.io/v1/selfsubjectreviews",
		"/apis/authorization.k8s.io/v1/selfsubjectaccessreviews",
		"/apis/authorization.k8s.io/v1/selfsubjectrulesreviews",
	} {
		do("POST", p)
	}
	if v := c.Violations(); len(v) != 0 {
		t.Fatalf("the three self-reviews were refused: %v", v)
	}
	bad := []struct{ method, path string }{
		{"POST", "/apis/kubevirt.io/v1/namespaces/a/virtualmachines"},
		{"POST", "/apis/authorization.k8s.io/v1/subjectaccessreviews"},
		{"POST", "/apis/authorization.k8s.io/v1/localsubjectaccessreviews"},
		{"PUT", "/api/v1/namespaces/a/configmaps/x"},
		{"PATCH", "/apis/kubevirt.io/v1/namespaces/a/virtualmachines/x"},
		{"DELETE", "/apis/kubevirt.io/v1/namespaces/a/virtualmachines/x"},
	}
	for _, b := range bad {
		do(b.method, b.path)
	}
	if v := c.Violations(); len(v) != len(bad) {
		t.Fatalf("%d forbidden writes, %d recorded: %v", len(bad), len(v), v)
	}
}
