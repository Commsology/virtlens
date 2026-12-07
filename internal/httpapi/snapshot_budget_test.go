package httpapi_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapcache"
)

func TestInAPodAUserOverThePodWideSnapshotLimitIsToldToTryAgainNeverGivenAnEmptyTable(t *testing.T) {
	e := newICEnvBudget(t, false, nil, snapcache.NewBudget(1)) // any second snapshot passes it
	if rec := e.do(viaSidecar("tok-alice", "/api/v1/tables/vms")); rec.Code != 200 {
		t.Fatalf("the first person is served: %d %s", rec.Code, rec.Body)
	}
	rec := e.do(viaSidecar("tok-admin", "/api/v1/tables/vms"))
	if rec.Code != 503 || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("the second person is told it is busy with a Retry-After: %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	if body := rec.Body.String(); !strings.Contains(body, "busy") || strings.Contains(body, `"rows"`) {
		t.Errorf("a plain busy answer, with no rows: %s", body)
	}
	if rec := e.do(viaSidecar("tok-alice", "/api/v1/tables/vms")); rec.Code != 200 {
		t.Errorf("the first person keeps being served: %d %s", rec.Code, rec.Body)
	}
}
