package checkups_test

import (
	"errors"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/checkups"
)

func TestOneRunAtATimeInANamespaceAndASmallCapAcrossTheServer(t *testing.T) {
	clock := &fakeClock{now: now}
	l := checkups.NewLimits(2, clock.Now)
	until := now.Add(10 * time.Minute)
	if err := l.Reserve("a", "r1", until); err != nil {
		t.Fatal(err)
	}
	if err := l.Reserve("a", "r2", until); !errors.Is(err, checkups.ErrNamespaceBusy) {
		t.Errorf("a second run in one namespace: %v", err)
	}
	if err := l.Reserve("b", "r3", until); err != nil {
		t.Fatal(err)
	}
	if err := l.Reserve("c", "r4", until); !errors.Is(err, checkups.ErrServerBusy) {
		t.Errorf("a third run on the server: %v", err)
	}
	l.Release("a", "r-other")
	if err := l.Reserve("c", "r4", until); err == nil {
		t.Error("releasing another run's reservation freed this one")
	}
	l.Release("a", "r1")
	if err := l.Reserve("c", "r4", until); err != nil {
		t.Errorf("after a release: %v", err)
	}
	l.Release("b", "r3")
	if err := l.Reserve("b", "r5", until); err != nil {
		t.Errorf("after the namespace was released: %v", err)
	}
}

func TestAReservationEndsWhenItsRunMustHave(t *testing.T) {
	clock := &fakeClock{now: now}
	l := checkups.NewLimits(1, clock.Now)
	if err := l.Reserve("a", "r1", now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	clock.now = now.Add(time.Minute + time.Second)
	if err := l.Reserve("b", "r2", now.Add(time.Hour)); err != nil {
		t.Errorf("an expired reservation still counts: %v", err)
	}
}
