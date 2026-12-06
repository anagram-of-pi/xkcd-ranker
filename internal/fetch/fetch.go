package fetch

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"xkcd-ranker/internal/config"
	"xkcd-ranker/internal/store"
	"xkcd-ranker/internal/xkcd"
)

type Fetcher struct {
	store  *store.Store
	client *xkcd.Client
	cfg    config.Fetch
	log    *slog.Logger
}

func New(st *store.Store, client *xkcd.Client, cfg config.Fetch, log *slog.Logger) *Fetcher {
	return &Fetcher{store: st, client: client, cfg: cfg, log: log}
}

func (f *Fetcher) Run(ctx context.Context) error {
	start := time.Now()
	latest, err := f.client.Latest(ctx)
	if err != nil {
		return fmt.Errorf("fetch latest comic: %w", err)
	}

	known, err := f.store.KnownNums(ctx)
	if err != nil {
		return fmt.Errorf("load known comics: %w", err)
	}
	attempts, err := f.store.FetchAttempts(ctx)
	if err != nil {
		return fmt.Errorf("load fetch attempts: %w", err)
	}

	var fetched, skipped, failed, attempted int
	for num := 1; num <= latest.Num; num++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if known[num] {
			continue
		}
		if num == 404 {
			if err := f.markSkipped(ctx, num, "comic 404 is a 404 page"); err != nil {
				f.log.Warn("mark comic 404 skipped", "num", num, "error", err)
				failed++
				continue
			}
			_ = f.store.ClearFetchAttempt(ctx, num)
			skipped++
			continue
		}
		if !due(attempts[num], time.Now()) {
			continue
		}
		if f.cfg.MaxPerRun > 0 && attempted >= f.cfg.MaxPerRun {
			break
		}
		if attempted > 0 {
			if err := sleep(ctx, time.Duration(f.cfg.RequestDelayMS)*time.Millisecond); err != nil {
				return err
			}
		}

		attempted++
		now := time.Now().UTC()
		comic, err := f.client.ByNumber(ctx, num)
		if err != nil {
			if errors.Is(err, xkcd.ErrNotFound) {
				if err := f.markSkipped(ctx, num, "comic endpoint returned 404"); err != nil {
					f.log.Warn("mark missing comic skipped", "num", num, "error", err)
					failed++
					continue
				}
				_ = f.store.ClearFetchAttempt(ctx, num)
				skipped++
				continue
			}
			f.recordFailure(ctx, num, attempts[num], err, now)
			f.log.Warn("fetch comic failed", "num", num, "error", err)
			failed++
			continue
		}

		if comic.Num != num {
			err := fmt.Errorf("xkcd returned comic %d for number %d", comic.Num, num)
			f.recordFailure(ctx, num, attempts[num], err, now)
			f.log.Warn("fetch comic failed", "num", num, "error", err)
			failed++
			continue
		}
		if err := f.store.UpsertComic(ctx, toStoreComic(comic), now); err != nil {
			f.log.Warn("save comic failed", "num", num, "error", err)
			failed++
			continue
		}
		_ = f.store.ClearFetchAttempt(ctx, num)
		fetched++
	}

	finish := time.Now().UTC()
	if err := f.store.SetMeta(ctx, "last_fetch_at", finish.Format(time.RFC3339)); err != nil {
		return err
	}
	if err := f.store.SetMeta(ctx, "latest_seen_num", fmt.Sprintf("%d", latest.Num)); err != nil {
		return err
	}

	f.log.Info("fetch run finished",
		"run_id", start.UTC().Format("20060102T150405Z"),
		"latest", latest.Num,
		"fetched", fetched,
		"skipped", skipped,
		"failed", failed,
		"attempted", attempted,
		"duration_ms", time.Since(start).Milliseconds(),
	)
	return nil
}

func (f *Fetcher) markSkipped(ctx context.Context, num int, reason string) error {
	comic := store.Comic{
		Num:        num,
		Title:      fmt.Sprintf("Comic %d", num),
		SafeTitle:  fmt.Sprintf("Comic %d", num),
		ComicURL:   fmt.Sprintf("https://xkcd.com/%d/", num),
		ExplainURL: fmt.Sprintf("https://www.explainxkcd.com/wiki/index.php/%d", num),
		Rankable:   false,
		SkipReason: reason,
	}
	return f.store.UpsertComic(ctx, comic, time.Now().UTC())
}

func (f *Fetcher) recordFailure(ctx context.Context, num int, previous store.FetchAttempt, fetchErr error, now time.Time) {
	attempts := previous.Attempts + 1
	status := "pending"
	delay := f.retryDelay(attempts)
	if attempts >= f.cfg.MaxAttempts {
		status = "dead"
		delay = time.Duration(f.cfg.DeadRetryHours) * time.Hour
	}
	next := now.Add(delay).Format(time.RFC3339)
	if err := f.store.RecordFetchFailure(ctx, store.FetchAttempt{
		Num:           num,
		Attempts:      attempts,
		NextAttemptAt: next,
		Status:        status,
		LastError:     fetchErr.Error(),
	}, now); err != nil {
		f.log.Warn("record fetch failure", "num", num, "error", err)
	}
}

func (f *Fetcher) retryDelay(attempts int) time.Duration {
	backoff := f.cfg.RetryBackoffHours
	if len(backoff) == 0 {
		return 24 * time.Hour
	}
	index := attempts - 1
	if index < 0 {
		index = 0
	}
	if index >= len(backoff) {
		index = len(backoff) - 1
	}
	return time.Duration(backoff[index]) * time.Hour
}

func due(a store.FetchAttempt, now time.Time) bool {
	if a.NextAttemptAt == "" {
		return true
	}
	next, err := time.Parse(time.RFC3339, a.NextAttemptAt)
	if err != nil {
		return true
	}
	return !now.Before(next)
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func toStoreComic(c *xkcd.Comic) store.Comic {
	return store.Comic{
		Num:         c.Num,
		Title:       c.Title,
		SafeTitle:   c.SafeTitle,
		Alt:         c.Alt,
		ImgURL:      c.ImgURL,
		ComicURL:    c.ComicURL,
		ExplainURL:  c.ExplainURL,
		PublishedOn: c.PublishedOn,
		Rankable:    c.Rankable,
		SkipReason:  c.SkipReason,
	}
}
