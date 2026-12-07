package httpapi_test

import (
	"encoding/csv"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/testcluster"
)

// broken adds a VM that cannot run, which the health check VM001 reports as an error.
func broken(c *testcluster.Cluster, ns, name string) {
	c.Add(testcluster.VMs, ns, name, map[string]any{
		"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachine",
		"spec":   map[string]any{"runStrategy": "Always"},
		"status": map[string]any{"printableStatus": "ErrorUnschedulable"},
	})
}

// newHealthEnv is the two fake clusters with broken VMs:
//
//	cluster a: team-a/a-broken, team-b/a-broken-hidden    (alice limited to team-a, bob an administrator)
//	cluster b: team-a/b-broken, team-x/b-broken-secret    (alice an administrator, bob limited to team-x)
func newHealthEnv(t *testing.T, tune func(*mOpts)) *mEnv {
	t.Helper()
	e := newMEnv(t, tune)
	broken(e.a, "team-a", "a-broken")
	broken(e.a, "team-b", "a-broken-hidden")
	broken(e.b, "team-a", "b-broken")
	broken(e.b, "team-x", "b-broken-secret")
	e.start(t)
	return e
}

type healthCluster struct {
	Name    string `json:"name"`
	State   string `json:"state"`
	Message string `json:"message"`
	Health  *struct {
		Counts   map[string]int `json:"counts"`
		Total    int            `json:"total"`
		Findings []struct {
			Check     string  `json:"check"`
			Severity  string  `json:"severity"`
			Namespace *string `json:"namespace"`
			Object    *string `json:"object"`
		} `json:"findings"`
	} `json:"health"`
}

type healthAcross struct {
	Clusters      []healthCluster `json:"clusters"`
	Answered      int             `json:"answered"`
	ClustersTotal int             `json:"clustersTotal"`
	NotAnswered   int             `json:"notAnswered"`
	Counts        map[string]int  `json:"counts"`
	Findings      *int            `json:"findings"`
	Covers        string          `json:"covers"`
}

func (h healthAcross) cluster(name string) healthCluster {
	for _, c := range h.Clusters {
		if c.Name == name {
			return c
		}
	}
	return healthCluster{}
}

func (c healthCluster) objects() []string {
	var out []string
	if c.Health != nil {
		for _, f := range c.Health.Findings {
			out = append(out, *f.Namespace+"/"+*f.Object)
		}
	}
	return out
}

func TestHealthAcrossClustersListsEachClusterWithItsOwnFindingsAndSumsTheOnesThatAnswered(t *testing.T) {
	e := newHealthEnv(t, nil)
	sa, sb := e.signIn(t, "a", "tok-a-admin"), e.signIn(t, "b", "tok-b-admin")
	r := e.get(t, "/api/v1/clusters/health", sa, sb)
	if r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	h := decode[healthAcross](t, r)
	if len(h.Clusters) != 2 || h.Clusters[0].Name != "a" || h.Clusters[1].Name != "b" {
		t.Fatalf("each cluster is listed by name, in the configured order: %+v", h.Clusters)
	}
	if got := h.cluster("a").objects(); strings.Join(got, ",") != "team-a/a-broken,team-b/a-broken-hidden" {
		t.Errorf("cluster a: %v", got)
	}
	if got := h.cluster("b").objects(); strings.Join(got, ",") != "team-a/b-broken,team-x/b-broken-secret" {
		t.Errorf("cluster b: %v", got)
	}
	if h.Answered != 2 || h.ClustersTotal != 2 || h.NotAnswered != 0 {
		t.Errorf("both answered: %+v", h)
	}
	if h.Counts["error"] != 4 || h.Findings == nil || *h.Findings != 4 {
		t.Errorf("the sum is 2 + 2 errors over the two that answered: %+v", h)
	}
	if !strings.Contains(h.Covers, "2 of 2 clusters") {
		t.Errorf("the sum says which clusters it covers: %q", h.Covers)
	}
}

func TestHealthAcrossClustersSumsOnlyTheAnsweredAndSaysHowManyDidNotAndWhy(t *testing.T) {
	e := newHealthEnv(t, nil)
	sa := e.signIn(t, "a", "tok-a-admin") // not signed in to b
	h := decode[healthAcross](t, e.get(t, "/api/v1/clusters/health", sa))
	b := h.cluster("b")
	if b.State != "not_signed_in" || b.Health != nil || b.Message == "" {
		t.Errorf("b is a state with a reason and no results, not an empty result: %+v", b)
	}
	if h.Answered != 1 || h.ClustersTotal != 2 || h.NotAnswered != 1 || h.Counts["error"] != 2 || *h.Findings != 2 {
		t.Errorf("the sum covers a alone and says so: %+v", h)
	}
	if !strings.Contains(h.Covers, "1 of 2 clusters") || !strings.Contains(h.Covers, "Not covered: b (not signed in).") {
		t.Errorf("the sentence names the cluster left out and why: %q", h.Covers)
	}
}

func TestHealthAcrossClustersNeverShowsAClusterTheUserIsNotSignedInTo(t *testing.T) {
	e := newHealthEnv(t, nil)
	sa := e.signIn(t, "a", "tok-a-admin")
	r := e.get(t, "/api/v1/clusters/health", sa)
	if strings.Contains(string(r.Body), "b-broken") {
		t.Errorf("cluster b's findings reached a user who is signed in to a only: %s", r.Body)
	}
	for _, call := range e.b.Calls() {
		if call.Token == "tok-a-admin" {
			t.Errorf("a's token was sent to cluster b: %+v", call)
		}
	}
	if r := e.get(t, "/api/v1/clusters/health"); r.StatusCode != 401 {
		t.Errorf("signed in to no cluster: %d, want 401", r.StatusCode)
	}
}

func TestHealthAcrossClustersReadsEachClusterWithTheUsersOwnTokenForThatCluster(t *testing.T) {
	e := newHealthEnv(t, nil)
	alice := map[string]signedIn{"a": e.signIn(t, "a", "tok-alice-a"), "b": e.signIn(t, "b", "tok-alice-b")}
	h := decode[healthAcross](t, e.get(t, "/api/v1/clusters/health", alice["a"], alice["b"]))
	if got := h.cluster("a").objects(); strings.Join(got, ",") != "team-a/a-broken" {
		t.Errorf("alice may read team-a on a only: %v", got)
	}
	if got := h.cluster("b").objects(); len(got) != 2 {
		t.Errorf("alice administers b: %v", got)
	}
	for _, call := range e.a.Calls() {
		if call.Token == "tok-alice-b" || call.Token == "tok-b-admin" {
			t.Errorf("cluster a received a token of cluster b: %+v", call)
		}
	}
	for _, call := range e.b.Calls() {
		if call.Token == "tok-alice-a" {
			t.Errorf("cluster b received a token of cluster a: %+v", call)
		}
	}
}

func TestOneSlowOrRefusedClusterNeverBlocksOrEmptiesTheOthersInHealth(t *testing.T) {
	e := newHealthEnv(t, func(o *mOpts) { o.timeout = 300 * time.Millisecond })
	sa, sb := e.signIn(t, "a", "tok-a-admin"), e.signIn(t, "b", "tok-b-admin")
	e.b.SetDelay(5 * time.Second)
	start := time.Now()
	h := decode[healthAcross](t, e.get(t, "/api/v1/clusters/health", sa, sb))
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("one slow cluster held the answer for %s", took)
	}
	if b := h.cluster("b"); b.State != "slow" || b.Health != nil || b.Message == "" {
		t.Errorf("b: %+v", b)
	}
	if h.cluster("a").State != "ok" || len(h.cluster("a").objects()) != 2 || h.Counts["error"] != 2 || h.NotAnswered != 1 {
		t.Errorf("a must be whole and the sum must cover a alone: %+v", h)
	}

	e2 := newHealthEnv(t, nil)
	sa2, sb2 := e2.signIn(t, "a", "tok-a-admin"), e2.signIn(t, "b", "tok-b-admin")
	e2.b.Close() // a cluster that refuses the connection
	h = decode[healthAcross](t, e2.get(t, "/api/v1/clusters/health", sa2, sb2))
	if b := h.cluster("b"); b.State != "unreachable" || b.Health != nil || strings.Contains(b.Message, "127.0.0.1") {
		t.Errorf("b: %+v", b)
	}
	if len(h.cluster("a").objects()) != 2 || h.Answered != 1 || h.NotAnswered != 1 {
		t.Errorf("a is not emptied by b's failure: %+v", h)
	}
}

func TestEveryClusterFailingGivesNoSumNotAZero(t *testing.T) {
	e := newHealthEnv(t, nil)
	sa, sb := e.signIn(t, "a", "tok-a-admin"), e.signIn(t, "b", "tok-b-admin")
	e.a.Close()
	e.b.Close()
	h := decode[healthAcross](t, e.get(t, "/api/v1/clusters/health", sa, sb))
	if h.Answered != 0 || h.NotAnswered != 2 || h.Counts != nil || h.Findings != nil {
		t.Errorf("with no cluster answering there is no count at all, not 0 errors: %+v", h)
	}
}

func TestHealthAcrossClustersAppliesTheFiltersToEachClusterAndRefusesAnUnknownOne(t *testing.T) {
	e := newHealthEnv(t, nil)
	sa, sb := e.signIn(t, "a", "tok-a-admin"), e.signIn(t, "b", "tok-b-admin")
	h := decode[healthAcross](t, e.get(t, "/api/v1/clusters/health?ns=team-a", sa, sb))
	if strings.Join(h.cluster("a").objects(), ",") != "team-a/a-broken" || strings.Join(h.cluster("b").objects(), ",") != "team-a/b-broken" || h.Counts["error"] != 2 {
		t.Errorf("ns=team-a on each cluster: %+v", h)
	}
	h = decode[healthAcross](t, e.get(t, "/api/v1/clusters/health?severity=warning", sa, sb))
	if *h.Findings != 0 || h.Counts["error"] != 4 {
		t.Errorf("the counts ignore the severity filter, as for one cluster: %+v", h)
	}
	if r := e.get(t, "/api/v1/clusters/health?severity=bogus", sa, sb); r.StatusCode != 400 {
		t.Errorf("unknown severity: %d", r.StatusCode)
	}
}

// ---- reports ----

type reportAcross struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Clusters []struct {
		Name    string `json:"name"`
		State   string `json:"state"`
		Message string `json:"message"`
		Report  *struct {
			ID      string `json:"id"`
			Summary struct {
				Cards []struct {
					ID    string `json:"id"`
					Value *int64 `json:"value"`
				} `json:"cards"`
			} `json:"summary"`
		} `json:"report"`
	} `json:"clusters"`
	Answered      int    `json:"answered"`
	ClustersTotal int    `json:"clustersTotal"`
	NotAnswered   int    `json:"notAnswered"`
	Covers        string `json:"covers"`
}

func (r reportAcross) vms(name string) (int64, bool) {
	for _, c := range r.Clusters {
		if c.Name == name && c.Report != nil {
			for _, card := range c.Report.Summary.Cards {
				if card.ID == "vms" && card.Value != nil {
					return *card.Value, true
				}
			}
		}
	}
	return 0, false
}

func TestAReportAcrossClustersIsEachClustersOwnLabelledAndNeverAddedUp(t *testing.T) {
	e := newHealthEnv(t, nil)
	alice := []signedIn{e.signIn(t, "a", "tok-alice-a"), e.signIn(t, "b", "tok-alice-b")}
	r := e.get(t, "/api/v1/clusters/reports/backups", alice...)
	if r.StatusCode != 200 {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
	rep := decode[reportAcross](t, r)
	if rep.ID != "backups" || rep.Title == "" || len(rep.Clusters) != 2 || rep.Answered != 2 || rep.NotAnswered != 0 {
		t.Fatalf("%+v", rep)
	}
	if n, ok := rep.vms("a"); !ok || n != 2 {
		t.Errorf("alice reads the two VMs of a that are in team-a: %d %v", n, ok)
	}
	if n, ok := rep.vms("b"); !ok || n != 4 {
		t.Errorf("alice reads all four VMs of b: %d %v", n, ok)
	}
	var top map[string]any
	if err := json.Unmarshal(r.Body, &top); err != nil {
		t.Fatal(err)
	}
	for key := range top {
		if !slices.Contains([]string{"id", "title", "clusters", "answered", "clustersTotal", "notAnswered", "covers"}, key) {
			t.Errorf("report cards are not additive (a largest, a share, a count), so the answer holds no sum, but it has %q", key)
		}
	}
}

func TestAReportAcrossClustersLeavesOutAClusterThatDidNotAnswerAndSaysSo(t *testing.T) {
	e := newHealthEnv(t, func(o *mOpts) { o.timeout = 300 * time.Millisecond })
	sa, sb := e.signIn(t, "a", "tok-a-admin"), e.signIn(t, "b", "tok-b-admin")
	e.b.SetDelay(5 * time.Second)
	start := time.Now()
	rep := decode[reportAcross](t, e.get(t, "/api/v1/clusters/reports/backups", sa, sb))
	if time.Since(start) > 2*time.Second {
		t.Fatal("a slow cluster held the report")
	}
	if _, ok := rep.vms("a"); !ok || rep.Answered != 1 || rep.NotAnswered != 1 {
		t.Errorf("%+v", rep)
	}
	if c := rep.Clusters[1]; c.Name != "b" || c.State != "slow" || c.Report != nil || c.Message == "" {
		t.Errorf("b is a state with a reason and no report: %+v", c)
	}
	if !strings.Contains(rep.Covers, "1 of 2 clusters") {
		t.Errorf("%q", rep.Covers)
	}
}

func TestAReportAcrossClustersShowsOnlyTheClustersTheUserIsSignedInTo(t *testing.T) {
	e := newHealthEnv(t, nil)
	sa := e.signIn(t, "a", "tok-a-admin")
	rep := decode[reportAcross](t, e.get(t, "/api/v1/clusters/reports/backups", sa))
	if rep.Clusters[1].State != "not_signed_in" || rep.Clusters[1].Report != nil {
		t.Errorf("%+v", rep.Clusters[1])
	}
	for _, call := range e.b.Calls() {
		if call.Token == "tok-a-admin" {
			t.Errorf("a's token was sent to b: %+v", call)
		}
	}
	if r := e.get(t, "/api/v1/clusters/reports/nonsense", sa); r.StatusCode != 404 {
		t.Errorf("unknown report: %d", r.StatusCode)
	}
}

// ---- the table registry defines the columns, in the screen and in the files ----

func TestTheFindingsTableAcrossClustersCarriesTheClusterFromTheRegistryAndExportsWithIt(t *testing.T) {
	e := newHealthEnv(t, nil)
	sa, sb := e.signIn(t, "a", "tok-a-admin"), e.signIn(t, "b", "tok-b-admin")
	rows := decode[allRows](t, e.get(t, "/api/v1/tables/findings?cluster=all&pageSize=100", sa, sb))
	if len(rows.Rows) != 4 || rows.note("a").State != "ok" || rows.note("b").State != "ok" {
		t.Fatalf("rows %v, notes %+v", rows.ids(), rows.Clusters)
	}
	for _, row := range rows.Rows {
		if c, _ := row.Cells["cluster"].(string); c != "a" && c != "b" {
			t.Errorf("row %s has no cluster label: %v", row.ID, row.Cells)
		}
	}
	rec, err := csv.NewReader(strings.NewReader(string(e.get(t, "/api/v1/tables/findings.csv?cluster=all", sa, sb).Body))).ReadAll()
	if err != nil || len(rec) != 5 {
		t.Fatalf("csv rows %d err %v", len(rec), err)
	}
	if n := len(rec[0]); rec[0][n-2] != "Cluster" || rec[0][n-1] != "Cluster UID" {
		t.Errorf("every export ends with the registry's Cluster and Cluster UID columns: %v", rec[0])
	}
	for _, row := range rec[1:] {
		if c := row[len(row)-2]; c != "a" && c != "b" {
			t.Errorf("a row without its cluster: %v", row)
		}
	}
}

func TestTheSideBySideRoutesTakeNoClusterAndTheSingleClusterViewsStillRefuseAll(t *testing.T) {
	e := newHealthEnv(t, nil)
	sa, sb := e.signIn(t, "a", "tok-a-admin"), e.signIn(t, "b", "tok-b-admin")
	for _, path := range []string{"/api/v1/clusters/health?cluster=a", "/api/v1/clusters/reports/backups?cluster=all"} {
		if r := e.get(t, path, sa, sb); r.StatusCode != 400 {
			t.Errorf("%s: %d, want 400: there is one way to ask", path, r.StatusCode)
		}
	}
	for _, path := range []string{"/api/v1/health?cluster=all", "/api/v1/reports/backups?cluster=all"} {
		if r := e.get(t, path, sa, sb); r.StatusCode != 400 {
			t.Errorf("%s: %d, want 400: the views of one cluster stay about one", path, r.StatusCode)
		}
	}
}

func TestHealthAcrossClustersCountsWhatEachClustersChecksCouldNotTellAndSumsOnlyTheAnswered(t *testing.T) {
	e := newHealthEnv(t, nil)
	sa := e.signIn(t, "a", "tok-a-admin") // not signed in to b
	var raw struct {
		Clusters []struct {
			Name   string `json:"name"`
			Health *struct {
				Notices []string `json:"notices"`
			} `json:"health"`
		} `json:"clusters"`
		NoticeCount *int `json:"noticeCount"`
	}
	r := e.get(t, "/api/v1/clusters/health", sa)
	if err := json.Unmarshal(r.Body, &raw); err != nil {
		t.Fatal(err)
	}
	n := len(raw.Clusters[0].Health.Notices)
	if n == 0 {
		t.Fatal("the fake cluster should leave some checks unable to tell")
	}
	if raw.NoticeCount == nil || *raw.NoticeCount != n {
		t.Errorf("the count covers the clusters that answered (a alone, %d): %v", n, raw.NoticeCount)
	}
	e2 := newHealthEnv(t, nil)
	sa2, sb2 := e2.signIn(t, "a", "tok-a-admin"), e2.signIn(t, "b", "tok-b-admin")
	e2.a.Close()
	e2.b.Close()
	var none struct {
		NoticeCount *int `json:"noticeCount"`
	}
	if err := json.Unmarshal(e2.get(t, "/api/v1/clusters/health", sa2, sb2).Body, &none); err != nil {
		t.Fatal(err)
	}
	if none.NoticeCount != nil {
		t.Errorf("no cluster answered: not known, not 0: %d", *none.NoticeCount)
	}
}
