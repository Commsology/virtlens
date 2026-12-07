package httpapi_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
)

// teamAnswers is what Prometheus holds: CPU for one VM of each of three teams,
// each with a value that names its team, so a leak is a string match.
func teamAnswers() map[string]json.RawMessage {
	v := fakeprom.Vector
	return map[string]json.RawMessage{
		"vmi-info":         v([]string{"namespace", "team-a", "1"}),
		"node-cpu-present": v([]string{"1"}),
		"m1-cpu-used": v(
			[]string{"namespace", "team-a", "name", "a-vm", "0.111"},
			[]string{"namespace", "team-b", "name", "b-vm", "7.777"},
			[]string{"namespace", "team-c", "name", "c-vm", "8.888"}),
	}
}

// Millicores of the other teams' values: 7777 and 8888.
var otherTeamsMetrics = []string{"7777", "8888", "7.777", "8.888"}

// waitCell polls a table until the cell has the wanted value: metrics are read
// in the background, after the snapshot is served, so a request can come first.
func waitCell(t *testing.T, e *invEnv, c *http.Cookie, id, col string, want any) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if rowCells(t, e.get(t, "/api/v1/tables/vms", c), id)[col] == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("%s %s never became %v", id, col, want)
}

func waitStatus(t *testing.T, e *invEnv, c *http.Cookie, state string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var st struct{ Metrics struct{ State string } }
		_ = json.Unmarshal(e.get(t, "/api/v1/status", c).Body, &st)
		if st.Metrics.State == state {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the metrics state never became %s", state)
}

func newPromEnv(t *testing.T) (*invEnv, *fakeprom.Server, *fakeprom.Server) {
	t.Helper()
	web := fakeprom.New(teamAnswers(), fakeprom.Options{})
	tenancy := fakeprom.New(teamAnswers(), fakeprom.Options{Tenancy: true})
	t.Cleanup(web.Close)
	t.Cleanup(tenancy.Close)
	e := newInvEnv(t, func(o *invOpts) { o.webProm, o.tenancyProm = web.URL, tenancy.URL })
	return e, web, tenancy
}

func TestALimitedUsersMetricsComeOnlyFromTheTenancyPortAndOnlyForTheirNamespaces(t *testing.T) {
	for _, order := range []string{"admin loads the shared snapshot first", "alice goes first"} {
		t.Run(order, func(t *testing.T) {
			e, web, tenancy := newPromEnv(t)
			if strings.HasPrefix(order, "admin") {
				admin, _ := e.signIn(t, "tok-admin")
				e.get(t, "/api/v1/tables/vms", admin)
				waitCell(t, e, admin, "team-b/b-vm", "cpuUsage", float64(7777))
			}
			webBefore := len(web.Requests())
			alice, csrf := e.signIn(t, "tok-alice")
			e.get(t, "/api/v1/tables/vms", alice)
			waitCell(t, e, alice, "team-a/a-vm", "cpuUsage", float64(111))
			for _, p := range []string{
				"/api/v1/tables/vms", "/api/v1/tables/vms?pageSize=500", "/api/v1/tables/vms?q=b-vm", "/api/v1/tables/vms?sort=cpuUsage:desc",
				"/api/v1/tables/vms?filter=cpuUsage:gte:7000", "/api/v1/tables/vms.csv", "/api/v1/tables/cpu", "/api/v1/tables/cpu.csv", "/api/v1/tables/memory",
				"/api/v1/tables/disks", "/api/v1/tables/nics", "/api/v1/tables/nodes", "/api/v1/tables/pvcs", "/api/v1/tables/storageClasses",
				"/api/v1/status", "/api/v1/vms/team-a/a-vm", "/api/v1/vms/team-b/b-vm", "/api/v1/vms/team-c/c-vm",
			} {
				r := e.get(t, p, alice)
				for _, secret := range append(otherTeams, otherTeamsMetrics...) {
					if strings.Contains(string(r.Body), secret) {
						t.Errorf("%s: %q reached a limited user: %.300s", p, secret, r.Body)
					}
				}
			}
			e.do(t, "POST", "/api/v1/refresh", nil, withCookies(alice), withCSRF(csrf))
			if n := len(web.Requests()) - webBefore; n != 0 {
				t.Errorf("a limited user's refresh sent %d queries to the cluster-wide port", n)
			}
			if len(tenancy.Requests()) == 0 {
				t.Fatal("the tenancy port was never asked")
			}
			for _, r := range tenancy.Requests() {
				if r.Authorization != "Bearer tok-alice" {
					t.Errorf("a query carried %q", r.Authorization)
				}
				if r.Namespace != "team-a" {
					t.Errorf("a query named namespace %q", r.Namespace)
				}
			}
			waitCell(t, e, alice, "team-a/a-vm", "cpuUsage", float64(111))
		})
	}
}

func TestAFullReadUserWithTheClusterMetricsRightIsAnsweredByTheWebPort(t *testing.T) {
	e, web, tenancy := newPromEnv(t)
	admin, _ := e.signIn(t, "tok-admin")
	e.get(t, "/api/v1/tables/vms", admin)
	waitCell(t, e, admin, "team-b/b-vm", "cpuUsage", float64(7777))
	if len(web.Requests()) == 0 || len(tenancy.Requests()) != 0 {
		t.Errorf("web %d, tenancy %d", len(web.Requests()), len(tenancy.Requests()))
	}
	for _, r := range web.Requests() {
		if r.Authorization != "Bearer tok-admin" {
			t.Errorf("a query carried %q", r.Authorization)
		}
	}
}

func TestStatusReportsTheThreeStatesAndTheReason(t *testing.T) {
	e, web, _ := newPromEnv(t)
	admin, csrf := e.signIn(t, "tok-admin")
	state := func() (string, string) {
		var st struct {
			Metrics struct{ State, Reason string }
		}
		if err := json.Unmarshal(e.get(t, "/api/v1/status", admin).Body, &st); err != nil {
			t.Fatal(err)
		}
		return st.Metrics.State, st.Metrics.Reason
	}
	e.get(t, "/api/v1/tables/vms", admin)
	waitStatus(t, e, admin, "connected")
	web.Close()
	r := e.do(t, "POST", "/api/v1/refresh", nil, withCookies(admin), withCSRF(csrf))
	if r.StatusCode != 200 {
		t.Fatalf("refresh %d %s", r.StatusCode, r.Body)
	}
	waitStatus(t, e, admin, "unreachable")
	if s, why := state(); s != "unreachable" || why == "" {
		t.Fatalf("state %q reason %q", s, why)
	}
	waitCell(t, e, admin, "team-b/b-vm", "cpuUsage", nil)
	cells := rowCells(t, e.get(t, "/api/v1/tables/vms", admin), "team-b/b-vm")
	if v, present := cells["cpuUsage"]; !present || v != nil {
		t.Errorf("with Prometheus down the CPU cell is %v, want null (never 0)", v)
	}
	var tbl struct{ StateMessage string }
	_ = json.Unmarshal(e.get(t, "/api/v1/tables/vms", admin).Body, &tbl)
	if !strings.Contains(tbl.StateMessage, "Prometheus") {
		t.Errorf("the table does not say why: %q", tbl.StateMessage)
	}
}

func rowCells(t *testing.T, r resp, id string) map[string]any {
	t.Helper()
	var out struct {
		Rows []struct {
			ID    string
			Cells map[string]any
		}
	}
	if err := json.Unmarshal(r.Body, &out); err != nil {
		t.Fatal(err)
	}
	for _, row := range out.Rows {
		if row.ID == id {
			return row.Cells
		}
	}
	t.Fatalf("no row %s in %s", id, r.Body)
	return nil
}

// The full-read check covers Kubernetes kinds, not metrics. Two users who both
// pass it share one snapshot, but a metrics sample read with the cluster-wide
// right is shared only with a user who has that right too.
func TestAFullReadUserWithoutTheClusterMetricsRightNeverReceivesAValueOnlyTheWebPortReturned(t *testing.T) {
	v := fakeprom.Vector
	webOnly := map[string]json.RawMessage{
		"vmi-info":         v([]string{"namespace", "team-b", "1"}),
		"node-cpu-present": v([]string{"1"}),
		"m1-cpu-used":      v([]string{"namespace", "team-b", "name", "b-vm", "7.777"}),
	}
	tenancyAnswers := map[string]json.RawMessage{
		"vmi-info":    v([]string{"namespace", "team-b", "1"}),
		"m1-cpu-used": v([]string{"namespace", "team-b", "name", "b-vm", "0.222"}),
	}
	for _, order := range []string{"the right-holder goes first", "the other goes first"} {
		t.Run(order, func(t *testing.T) {
			web := fakeprom.New(webOnly, fakeprom.Options{})
			tenancy := fakeprom.New(tenancyAnswers, fakeprom.Options{Tenancy: true})
			defer web.Close()
			defer tenancy.Close()
			e := newInvEnv(t, func(o *invOpts) { o.webProm, o.tenancyProm = web.URL, tenancy.URL })
			var holder, other *http.Cookie
			signBoth := func(first string) {
				if first == "holder" {
					holder, _ = e.signIn(t, "tok-admin")
					e.get(t, "/api/v1/tables/vms", holder)
					other, _ = e.signIn(t, "tok-admin2")
				} else {
					other, _ = e.signIn(t, "tok-admin2")
					e.get(t, "/api/v1/tables/vms", other)
					holder, _ = e.signIn(t, "tok-admin")
				}
			}
			if strings.HasPrefix(order, "the right") {
				signBoth("holder")
			} else {
				signBoth("other")
			}
			waitCell(t, e, other, "team-b/b-vm", "cpuUsage", float64(222))
			waitCell(t, e, holder, "team-b/b-vm", "cpuUsage", float64(7777))
			for _, p := range []string{"/api/v1/tables/vms", "/api/v1/tables/vms.csv", "/api/v1/tables/cpu", "/api/v1/vms/team-b/b-vm", "/api/v1/tables/vms?sort=cpuUsage:desc"} {
				if body := string(e.get(t, p, other).Body); strings.Contains(body, "7777") || strings.Contains(body, "7.777") {
					t.Errorf("%s: a value only the cluster-wide port returned reached the user without that right: %.200s", p, body)
				}
			}
			if got := rowCells(t, e.get(t, "/api/v1/tables/vms", other), "team-b/b-vm")["cpuUsage"]; got != float64(222) {
				t.Errorf("the user without the right sees CPU %v, want 222 from their own namespace query", got)
			}
			if got := rowCells(t, e.get(t, "/api/v1/tables/vms", holder), "team-b/b-vm")["cpuUsage"]; got != float64(7777) {
				t.Errorf("the right-holder sees CPU %v, want 7777", got)
			}
			for _, r := range web.Requests() {
				if r.Authorization == "Bearer tok-admin2" {
					t.Errorf("the user without the right was sent to the cluster-wide port: %+v", r)
				}
			}
			for _, r := range tenancy.Requests() {
				if r.Authorization != "Bearer tok-admin2" && r.Authorization != "Bearer tok-admin" {
					t.Errorf("unknown token %q", r.Authorization)
				}
			}
		})
	}
}

func TestAFullReadUsersTableNeverSaysMetricsAreLoadingAfterTheReadRanOut(t *testing.T) {
	web := fakeprom.New(teamAnswers(), fakeprom.Options{Delay: 3 * time.Second})
	t.Cleanup(web.Close)
	e := newInvEnv(t, func(o *invOpts) { o.webProm, o.metricsTimeout = web.URL, 300*time.Millisecond })
	admin, _ := e.signIn(t, "tok-admin")
	e.get(t, "/api/v1/tables/vms", admin)
	waitStatus(t, e, admin, "unreachable")
	var tbl struct{ StateMessage string }
	_ = json.Unmarshal(e.get(t, "/api/v1/tables/vms", admin).Body, &tbl)
	if strings.Contains(tbl.StateMessage, "loading") || !strings.Contains(tbl.StateMessage, "did not answer within") {
		t.Errorf("after the read ran out the table says %q", tbl.StateMessage)
	}
}

func TestAFullReadUsersMetricColumnsFillWhenTheReadIsSlowButWithinItsDeadline(t *testing.T) {
	web := fakeprom.New(teamAnswers(), fakeprom.Options{Delay: 300 * time.Millisecond})
	t.Cleanup(web.Close)
	e := newInvEnv(t, func(o *invOpts) { o.webProm, o.metricsTimeout = web.URL, 4*time.Second })
	admin, _ := e.signIn(t, "tok-admin")
	e.get(t, "/api/v1/tables/vms", admin)
	waitCell(t, e, admin, "team-b/b-vm", "cpuUsage", float64(7777))
}
