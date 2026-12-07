package httpapi_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/testcluster"
)

// addTokens gives one person n tokens, as a namespace administrator can mint service account tokens: every token
// names the same user, and the user is limited, so each token that reads gets a snapshot of its own.
func (e *icEnv) addTokens(user string, n int) []string {
	var toks []string
	for i := range n {
		tok := fmt.Sprintf("tok-%s-%03d", user, i)
		e.cluster.AddUser(tok, testcluster.User{Name: user, Namespaces: []string{"team-a"}, ListNamespaces: true})
		toks = append(toks, tok)
	}
	return toks
}

func (e *icEnv) reviewsFor(token string) int {
	n := 0
	for _, c := range e.cluster.Calls() {
		if c.Token == token && strings.HasSuffix(c.Path, "/selfsubjectreviews") {
			n++
		}
	}
	return n
}

// reads makes a request that reads the inventory, so the token's user gets a snapshot.
func (e *icEnv) reads(token string) int {
	e.clock.Advance(time.Second)
	return e.do(viaBearer(token, "/api/v1/tables/vms")).Code
}

func roomy(a *httpapi.Auth) {
	a.TokenLookupsPerMinute, a.TokenLookupsPerAddress = 100000, 100000
}

func TestAPersonWithAHundredTokensCannotLockAnotherPersonOut(t *testing.T) {
	e := newICEnvWith(t, false, roomy)
	for _, tok := range e.addTokens("hog", 100) {
		if code := e.reads(tok); code != 200 {
			t.Fatalf("%s: %d", tok, code)
		}
	}
	if code := e.reads("tok-alice"); code != 200 {
		t.Fatalf("another person, after one person used a hundred tokens: %d", code)
	}
	if code := e.reads("tok-admin"); code != 200 {
		t.Fatalf("and a second person: %d", code)
	}
}

func TestOnePersonsTokensHoldAtMostTheCapOfTheCacheAndTheSnapshots(t *testing.T) {
	e := newICEnvWith(t, false, func(a *httpapi.Auth) { roomy(a); a.MaxTokensPerUser = 3 })
	toks := e.addTokens("hog", 8)
	for _, tok := range toks {
		e.reads(tok)
	}
	if got := e.cache.Memory().Snapshots; got > 3 {
		t.Errorf("%d snapshots held for one person's eight tokens, the cap is 3", got)
	}
	// The three used last are still known; the earliest were let go and must be asked about again.
	before := e.reviewsFor(toks[7])
	e.reads(toks[7])
	if e.reviewsFor(toks[7]) != before {
		t.Errorf("the newest token was forgotten")
	}
	before = e.reviewsFor(toks[0])
	e.reads(toks[0])
	if e.reviewsFor(toks[0]) != before+1 {
		t.Errorf("the oldest token was kept: %d reviews, %d before", e.reviewsFor(toks[0]), before)
	}
}

func TestAFullCacheLetsGoOfTheHeaviestPersonsLeastRecentIdleTokenNotAnyoneElses(t *testing.T) {
	e := newICEnvWith(t, false, func(a *httpapi.Auth) { roomy(a); a.MaxSessions = 6; a.MaxTokensPerUser = 100 })
	hog := e.addTokens("hog", 5)
	for _, tok := range hog {
		e.reads(tok)
	}
	e.reads("tok-alice")              // the sixth entry: the cache is full
	e.clock.Advance(61 * time.Second) // every entry has now been idle a minute, so one may be let go
	if code := e.reads("tok-admin"); code != 200 {
		t.Fatalf("a new person with the cache full of idle tokens: %d", code)
	}
	if e.auth.HoldsToken(hog[0]) {
		t.Error("the heaviest person's least recent token was kept")
	}
	for _, tok := range append(append([]string{}, hog[1:]...), "tok-alice", "tok-admin") {
		if !e.auth.HoldsToken(tok) {
			t.Errorf("%s was let go although only one token had to go", tok)
		}
	}
	if n := e.auth.HeldTokens(); n != 6 {
		t.Errorf("the cache holds %d, want 6", n)
	}
}

func TestAFullCacheOfIdleTokensAdmitsANewcomerAndStaysWithinItsSize(t *testing.T) {
	e := newICEnvWith(t, false, func(a *httpapi.Auth) { roomy(a); a.MaxSessions = 2 })
	e.cluster.AddUser("tok-c", testcluster.User{Name: "carol", All: true})
	e.reads("tok-alice")
	e.reads("tok-admin")
	e.clock.Advance(61 * time.Second)
	// Every entry is a different person's only token, idle a minute. The newcomer gets in: the least recent of the
	// heaviest (all equal) goes, and the cache never holds more than it was set to.
	if code := e.reads("tok-c"); code != 200 {
		t.Fatalf("%d", code)
	}
	if got := e.cache.Memory().Snapshots; got > 2 {
		t.Errorf("%d snapshots for a cache of 2", got)
	}
}

func TestRandomTokensFromOneAddressAreStoppedBeforeTheyReachTheCluster(t *testing.T) {
	e := newICEnvWith(t, false, func(a *httpapi.Auth) { a.TokenLookupsPerMinute = 1000; a.TokenLookupsPerAddress = 5 })
	e.reads("tok-alice") // already known: later requests need no lookup
	var codes []int
	for i := range 12 {
		codes = append(codes, e.do(viaBearer(fmt.Sprintf("tok-random-%d", i), "/api/v1/session")).Code)
	}
	asked := 0
	for i := range 12 {
		asked += e.reviewsFor(fmt.Sprintf("tok-random-%d", i))
	}
	// alice's own lookup used one of the five
	if asked > 4 || codes[len(codes)-1] != 429 {
		t.Errorf("the cluster was asked about %d random tokens, codes %v", asked, codes)
	}
	rec := e.do(viaBearer("tok-random-99", "/api/v1/session"))
	if rec.Header().Get("Retry-After") == "" || strings.Contains(rec.Body.String(), "tok-random-99") {
		t.Errorf("%d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	if code := e.do(viaBearer("tok-alice", "/api/v1/session")).Code; code != 200 {
		t.Errorf("a token already known is not a lookup and must keep working: %d", code)
	}
	e.clock.Advance(61 * time.Second)
	if code := e.do(viaBearer("tok-random-100", "/api/v1/session")).Code; code != 401 {
		t.Errorf("after a minute lookups resume (and the token is simply wrong): %d", code)
	}
}

func TestRandomTokensFromManyAddressesAreStoppedByTheOverallLimit(t *testing.T) {
	e := newICEnvWith(t, false, func(a *httpapi.Auth) { a.TokenLookupsPerMinute = 5; a.TokenLookupsPerAddress = 1000 })
	var last int
	asked := 0
	for i := range 12 {
		tok := fmt.Sprintf("tok-random-%d", i)
		r := viaBearer(tok, "/api/v1/session")
		r.remote = fmt.Sprintf("10.131.0.%d:5000", i+1)
		last = e.do(r).Code
		asked += e.reviewsFor(tok)
	}
	if asked != 5 || last != 429 {
		t.Errorf("%d lookups reached the cluster from twelve addresses, the overall limit is 5; last code %d", asked, last)
	}
}

func TestOneAddressUsingUpItsLookupsDoesNotStopAnotherAddress(t *testing.T) {
	e := newICEnvWith(t, false, func(a *httpapi.Auth) { a.TokenLookupsPerMinute = 1000; a.TokenLookupsPerAddress = 3 })
	for i := range 6 {
		e.do(viaBearer(fmt.Sprintf("tok-random-%d", i), "/api/v1/session"))
	}
	other := viaBearer("tok-alice", "/api/v1/session")
	other.remote = "10.131.0.200:5000"
	if code := e.do(other).Code; code != 200 {
		t.Errorf("a different address: %d", code)
	}
}

func TestTheDefaultLimitsLetAHundredPeopleArriveInAMinute(t *testing.T) {
	e := newICEnv(t, false)
	toks := e.addTokens("crowd", 100)
	for i, tok := range toks {
		r := viaSidecar(tok, "/api/v1/session")
		if code := e.do(r).Code; code != 200 {
			t.Fatalf("person %d of 100 arriving through the one sidecar address: %d", i+1, code)
		}
	}
}

func reviewsInAll(e *icEnv) int {
	n := 0
	for _, c := range e.cluster.Calls() {
		if strings.HasSuffix(c.Path, "/selfsubjectreviews") {
			n++
		}
	}
	return n
}

// A cache whose every entry was used in the last minute has no room: the next person is told so, and nobody who is
// in is let go for them, so people taking turns never make each other ask the cluster again.
func TestWhenEveryPersonInTheCacheIsActiveTheNextOneIsRefusedAndNobodyThrashes(t *testing.T) {
	e := newICEnvWith(t, false, func(a *httpapi.Auth) { a.MaxSessions = 5; a.TokenLookupsPerMinute = 40; a.TokenLookupsPerAddress = 40 })
	var toks []string
	for i := range 6 {
		toks = append(toks, e.addTokens(fmt.Sprintf("person%d", i), 1)...)
	}
	var sixth []int
	for range 4 {
		for i, tok := range toks {
			code := e.reads(tok)
			switch {
			case i < 5 && code != 200:
				t.Fatalf("person %d, who is within the limit of 5, got %d", i, code)
			case i == 5:
				sixth = append(sixth, code)
			}
		}
	}
	for _, code := range sixth {
		if code != 429 {
			t.Fatalf("the sixth active person got %d, want 429 every time: %v", code, sixth)
		}
	}
	if got := reviewsInAll(e); got != 5 {
		t.Errorf("%d identity checks for 24 requests by 6 people taking turns, want 5 (one each for the five admitted, none for the refused or for the turns)", got)
	}
	rec := e.do(viaBearer(toks[5], "/api/v1/session"))
	if rec.Header().Get("Retry-After") == "" || !strings.Contains(rec.Body.String(), "--max-sessions") || strings.Contains(rec.Body.String(), toks[5]) {
		t.Errorf("%d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	if !strings.Contains(e.logs.String(), "maxUsers is too small") && !strings.Contains(e.logs.String(), "--max-sessions") {
		t.Errorf("the log does not say the limit is too small:\n%s", e.logs)
	}
}

func TestTheFullCacheWarnsOncePerMinuteNotOncePerRefusal(t *testing.T) {
	e := newICEnvWith(t, false, func(a *httpapi.Auth) { a.MaxSessions = 1 })
	e.reads("tok-alice")
	for range 8 {
		e.reads("tok-admin")
	}
	if n := strings.Count(e.logs.String(), "token cache is full of people active in the last minute"); n != 1 {
		t.Errorf("%d warnings for 8 refusals inside one minute, want 1", n)
	}
}

func TestOnePersonsIdleTokensMakeRoomForANewPersonButTheirActiveOnesDoNot(t *testing.T) {
	e := newICEnvWith(t, false, func(a *httpapi.Auth) { roomy(a); a.MaxSessions = 6; a.MaxTokensPerUser = 100 })
	hog := e.addTokens("hog", 5)
	for _, tok := range hog {
		e.reads(tok)
	}
	e.reads("tok-alice")
	e.clock.Advance(30 * time.Second)
	for _, tok := range append([]string{hog[0]}, append(append([]string{}, hog[2:]...), "tok-alice")...) {
		e.reads(tok) // these are used again; only hog[1] is not, though hog[0] is the heaviest person's oldest
	}
	e.clock.Advance(40 * time.Second) // hog[1]: idle 70 s; the others about 40 s
	if code := e.reads("tok-admin"); code != 200 {
		t.Fatalf("a new person while two of the heaviest person's tokens are idle: %d", code)
	}
	if e.auth.HoldsToken(hog[1]) {
		t.Error("the idle token of the heaviest person was kept")
	}
	for _, tok := range []string{hog[0], hog[2], hog[3], hog[4], "tok-alice", "tok-admin"} {
		if !e.auth.HoldsToken(tok) {
			t.Errorf("%s was let go although it was in use and another token was idle", tok)
		}
	}
	// Now every token is used within a minute: the next new person is refused, and nobody is let go for them.
	e.cluster.AddUser("tok-late", testcluster.User{Name: "late", Namespaces: []string{"team-a"}, ListNamespaces: true})
	if code := e.reads("tok-late"); code != 429 {
		t.Errorf("a new person when every token was used in the last minute: %d, want 429", code)
	}
	if n := e.auth.HeldTokens(); n != 6 || e.auth.HoldsToken("tok-late") {
		t.Errorf("held %d, late held %v", n, e.auth.HoldsToken("tok-late"))
	}
}

func TestSeveralRequestsWithOneNewTokenSpendOneLookup(t *testing.T) {
	e := newICEnvWith(t, false, func(a *httpapi.Auth) { a.TokenLookupsPerMinute = 1000; a.TokenLookupsPerAddress = 1 })
	var wg sync.WaitGroup
	codes := make([]int, 8)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = e.do(viaBearer("tok-alice", "/api/v1/session")).Code
		}()
	}
	wg.Wait()
	for i, code := range codes {
		if code != 200 {
			t.Errorf("request %d with one new token: %d (one lookup was all this token needed)", i, code)
		}
	}
	if n := e.reviewsFor("tok-alice"); n != 1 {
		t.Errorf("%d identity checks for one token", n)
	}
}
