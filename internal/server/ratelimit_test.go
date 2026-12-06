package server

import (
	"testing"
	"time"
)

func TestRateLimiter(t *testing.T) {
	l := newRateLimiter()
	now := time.Now()
	if !l.Allow("k", 2, 10, now) || !l.Allow("k", 2, 10, now) {
		t.Fatal("first two requests should be allowed")
	}
	if l.Allow("k", 2, 10, now) {
		t.Fatal("third request in the same minute should be denied")
	}
	if !l.Allow("k", 2, 10, now.Add(time.Minute)) {
		t.Fatal("request after the minute window should be allowed")
	}
}
