package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/session"
)

func loginAttempt(a *authn, addr string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/api/v1/login", strings.NewReader(`{}`))
	r.RemoteAddr = addr
	r.Header.Set(csrfHeader, "x")
	r.AddCookie(&http.Cookie{Name: loginCookie, Value: "x"})
	w := httptest.NewRecorder()
	a.readLogin(w, r, true)
	return w
}

// An attempt the total limit turns away must not use up its address's own allowance: the address did nothing wrong,
// and otherwise a minute of other people's attempts would leave it with none.
func TestAnAttemptRefusedByTheTotalLimitIsNotCountedAgainstItsAddress(t *testing.T) {
	now := time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC)
	a := newAuthn(Config{Auth: &Auth{Sessions: session.NewStore(func() time.Time { return now }), Now: func() time.Time { return now },
		LoginsPerMinute: 3, TotalLoginsPerMinute: 1}})
	if w := loginAttempt(a, "10.0.0.1:1000"); w.Code == http.StatusTooManyRequests {
		t.Fatalf("the first attempt was limited: %s", w.Body)
	}
	for _, addr := range []string{"10.0.0.2:1000", "10.0.0.3:1000", "10.0.0.2:1001"} {
		w := loginAttempt(a, addr)
		if w.Code != http.StatusTooManyRequests || !strings.Contains(w.Body.String(), "have been made to VirtLens") {
			t.Fatalf("%s: %d %s", addr, w.Code, w.Body)
		}
	}
	if n := a.limit.size(); n != 1 {
		t.Errorf("%d addresses are counted; only the one that was let through should be", n)
	}
}

func TestWhenBothLimitsAreUsedUpTheAnswerIsTheTotalOne(t *testing.T) {
	now := time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC)
	a := newAuthn(Config{Auth: &Auth{Sessions: session.NewStore(func() time.Time { return now }), Now: func() time.Time { return now },
		LoginsPerMinute: 1, TotalLoginsPerMinute: 1}})
	loginAttempt(a, "10.0.0.1:1000")
	if w := loginAttempt(a, "10.0.0.1:1001"); !strings.Contains(w.Body.String(), "have been made to VirtLens") {
		t.Errorf("%s", w.Body)
	}
}
