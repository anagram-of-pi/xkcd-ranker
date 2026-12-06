package server

import (
	"sync"
	"time"
)

type rateWindow struct {
	start time.Time
	count int
}

type rateEntry struct {
	minute rateWindow
	hour   rateWindow
}

type rateLimiter struct {
	mu          sync.Mutex
	entries     map[string]*rateEntry
	lastCleanup time.Time
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{
		entries:     make(map[string]*rateEntry),
		lastCleanup: time.Now(),
	}
}

func (l *rateLimiter) Allow(key string, perMinute, perHour int, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.lastCleanup) > 10*time.Minute {
		l.cleanup(now)
	}

	e := l.entries[key]
	if e == nil {
		e = &rateEntry{}
		l.entries[key] = e
	}
	if e.minute.start.IsZero() || now.Sub(e.minute.start) >= time.Minute {
		e.minute = rateWindow{start: now}
	}
	if e.hour.start.IsZero() || now.Sub(e.hour.start) >= time.Hour {
		e.hour = rateWindow{start: now}
	}
	if e.minute.count >= perMinute || e.hour.count >= perHour {
		return false
	}
	e.minute.count++
	e.hour.count++
	return true
}

func (l *rateLimiter) cleanup(now time.Time) {
	for key, e := range l.entries {
		if now.Sub(e.hour.start) > 2*time.Hour {
			delete(l.entries, key)
		}
	}
	l.lastCleanup = now
}
