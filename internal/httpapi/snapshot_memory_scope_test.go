package httpapi_test

import (
	"encoding/json"
	"testing"

	"github.com/neil1taylor/virtlens/internal/httpapi"
)

// A server of one cluster (--login) and a pod behind the sign-in proxy keep the session
// counts only: the snapshot memory limit is for a server of several clusters, so the
// status shows the estimate with no limit and nobody is refused for memory.
func TestOneClusterLoginKeepsTheOldBehaviourEvenWithATinyMemoryLimit(t *testing.T) {
	e := newInvEnv(t, func(o *invOpts) { o.snapshotBytes = 1 })
	alice, _ := e.signIn(t, "tok-alice")
	if r := e.do(t, "GET", "/api/v1/tables/vms", nil, withCookies(alice)); r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	admin, _ := e.signIn(t, "tok-admin2") // would be refused under a limit of 1 byte
	if r := e.do(t, "GET", "/api/v1/tables/vms", nil, withCookies(admin)); r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	r := e.do(t, "GET", "/api/v1/status", nil, withCookies(admin))
	var st struct {
		SnapshotMemory struct {
			EstimatedBytes *int64 `json:"estimatedBytes"`
			LimitBytes     *int64 `json:"limitBytes"`
		} `json:"snapshotMemory"`
	}
	if err := json.Unmarshal(r.Body, &st); err != nil {
		t.Fatal(err)
	}
	if st.SnapshotMemory.LimitBytes != nil || st.SnapshotMemory.EstimatedBytes == nil || *st.SnapshotMemory.EstimatedBytes <= 0 {
		t.Errorf("the estimate is shown and no limit applies: %+v", st.SnapshotMemory)
	}
}

func TestAnInClusterServerKeepsTheOldBehaviourEvenWithATinyMemoryLimit(t *testing.T) {
	e := newICEnvWith(t, false, func(a *httpapi.Auth) { a.MaxSnapshotBytes = 1 })
	for _, tok := range []string{"tok-alice", "tok-admin", "tok-admin2"} {
		if rec := e.do(viaSidecar(tok, "/api/v1/tables/vms")); rec.Code != 200 {
			t.Fatalf("%s: %d %s", tok, rec.Code, rec.Body)
		}
	}
	rec := e.do(viaSidecar("tok-admin", "/api/v1/status"))
	var st struct {
		SnapshotMemory struct {
			LimitBytes *int64 `json:"limitBytes"`
		} `json:"snapshotMemory"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.SnapshotMemory.LimitBytes != nil {
		t.Errorf("a pod has no sign-in to refuse, so no limit: %+v", st.SnapshotMemory)
	}
}
