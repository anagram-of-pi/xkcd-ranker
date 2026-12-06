package store

import (
	"context"
	"time"
)

func (s *Store) EnsureSession(ctx context.Context, id string, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sessions(id, created_at, last_seen, vote_count)
		VALUES (?, ?, ?, 0)
		ON CONFLICT(id) DO UPDATE SET last_seen = excluded.last_seen`,
		id, timestamp(now), timestamp(now))
	return err
}
