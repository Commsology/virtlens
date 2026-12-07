package httpapi

import (
	"testing"
	"time"
)

func TestTheLimiterCountsEachAddressOverASlidingMinute(t *testing.T) {
	now := time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)
	l := newLimiter(3, func() time.Time { return now })
	for range 3 {
		if !l.allow("192.0.2.1") {
			t.Fatal("refused under the limit")
		}
	}
	if l.allow("192.0.2.1") {
		t.Fatal("allowed over the limit")
	}
	if !l.allow("192.0.2.2") {
		t.Fatal("one address used up another's allowance")
	}
	now = now.Add(59 * time.Second)
	if l.allow("192.0.2.1") {
		t.Fatal("allowed 59 seconds later")
	}
	now = now.Add(2 * time.Second)
	if !l.allow("192.0.2.1") {
		t.Fatal("still refused after a minute")
	}
}

func TestTheLimiterForgetsAddressesThatStoppedAsking(t *testing.T) {
	now := time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)
	l := newLimiter(3, func() time.Time { return now })
	for i := range 500 {
		l.allow(string(rune('a'+i%26)) + string(rune('a'+i/26)))
	}
	now = now.Add(2 * time.Minute)
	l.allow("fresh")
	if n := l.size(); n != 1 {
		t.Fatalf("%d addresses remembered", n)
	}
}
