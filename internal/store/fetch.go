package store

import (
	"context"
	"time"
)

type FetchAttempt struct {
	Num           int
	Attempts      int
	NextAttemptAt string
	Status        string
	LastError     string
	LastAttemptAt string
}

func (s *Store) FetchAttempts(ctx context.Context) (map[int]FetchAttempt, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT num, attempts, next_attempt_at, status, last_error, last_attempt_at
		FROM fetch_attempts`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	attempts := make(map[int]FetchAttempt)
	for rows.Next() {
		var a FetchAttempt
		if err := rows.Scan(&a.Num, &a.Attempts, &a.NextAttemptAt, &a.Status, &a.LastError, &a.LastAttemptAt); err != nil {
			return nil, err
		}
		attempts[a.Num] = a
	}
	return attempts, rows.Err()
}

func (s *Store) RecordFetchFailure(ctx context.Context, a FetchAttempt, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO fetch_attempts(
			num, attempts, next_attempt_at, status, last_error, last_attempt_at
		) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(num) DO UPDATE SET
			attempts = excluded.attempts,
			next_attempt_at = excluded.next_attempt_at,
			status = excluded.status,
			last_error = excluded.last_error,
			last_attempt_at = excluded.last_attempt_at`,
		a.Num, a.Attempts, a.NextAttemptAt, a.Status, a.LastError, timestamp(now))
	return err
}

func (s *Store) ClearFetchAttempt(ctx context.Context, num int) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM fetch_attempts WHERE num = ?`, num)
	return err
}
