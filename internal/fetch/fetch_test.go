package fetch

import (
	"testing"
	"time"

	"xkcd-ranker/internal/config"
	"xkcd-ranker/internal/store"
)

func TestRetryDelayAndDue(t *testing.T) {
	f := &Fetcher{cfg: config.Fetch{
		RetryBackoffHours: []int{6, 12, 24},
		DeadRetryHours:    720,
		MaxAttempts:       4,
	}}
	cases := []struct {
		attempts int
		want     time.Duration
	}{
		{1, 6 * time.Hour},
		{2, 12 * time.Hour},
		{3, 24 * time.Hour},
		{4, 24 * time.Hour},
	}
	for _, tc := range cases {
		if got := f.retryDelay(tc.attempts); got != tc.want {
			t.Fatalf("attempts %d: got %v, want %v", tc.attempts, got, tc.want)
		}
	}

	now := time.Now().UTC()
	if !due(store.FetchAttempt{}, now) {
		t.Fatal("empty attempt should be due")
	}
	if due(store.FetchAttempt{NextAttemptAt: now.Add(time.Hour).Format(time.RFC3339)}, now) {
		t.Fatal("future attempt should not be due")
	}
	if !due(store.FetchAttempt{NextAttemptAt: now.Add(-time.Hour).Format(time.RFC3339)}, now) {
		t.Fatal("past attempt should be due")
	}
}
