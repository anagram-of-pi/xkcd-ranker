package store

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"time"
)

type VoteResult struct {
	LeftNum   int     `json:"left_num"`
	RightNum  int     `json:"right_num"`
	WinnerNum int     `json:"winner_num"`
	LeftElo   float64 `json:"left_elo"`
	RightElo  float64 `json:"right_elo"`
}

func (s *Store) Vote(
	ctx context.Context,
	matchupID string,
	winnerNum int,
	sessionID string,
	ipHash string,
	now time.Time,
	kFactor float64,
) (*VoteResult, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var leftNum, rightNum int
	var matchupSession, expiresAt string
	err = tx.QueryRowContext(ctx, `
		SELECT left_num, right_num, session_id, expires_at
		FROM matchups WHERE id = ?`, matchupID,
	).Scan(&leftNum, &rightNum, &matchupSession, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrMatchupNotFound
	}
	if err != nil {
		return nil, err
	}

	expires, err := parseTimestamp(expiresAt)
	if err != nil {
		return nil, err
	}
	if now.After(expires) {
		return nil, ErrMatchupExpired
	}
	if matchupSession != sessionID {
		return nil, ErrSessionMismatch
	}
	if winnerNum != leftNum && winnerNum != rightNum {
		return nil, ErrInvalidWinner
	}

	res, err := tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO votes(
			matchup_id, left_num, right_num, winner_num, session_id, created_at, ip_hash
		) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		matchupID, leftNum, rightNum, winnerNum, sessionID, timestamp(now), ipHash,
	)
	if err != nil {
		return nil, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, ErrAlreadyVoted
	}

	leftElo, err := eloTx(ctx, tx, leftNum)
	if err != nil {
		return nil, err
	}
	rightElo, err := eloTx(ctx, tx, rightNum)
	if err != nil {
		return nil, err
	}

	var newLeftElo, newRightElo float64
	if winnerNum == leftNum {
		newLeftElo, newRightElo = updateElo(leftElo, rightElo, kFactor)
	} else {
		newRightElo, newLeftElo = updateElo(rightElo, leftElo, kFactor)
	}

	if err := updateStatsTx(ctx, tx, winnerNum, true, eloFor(winnerNum, leftNum, rightNum, newLeftElo, newRightElo), now); err != nil {
		return nil, err
	}
	loserNum := leftNum
	if winnerNum == leftNum {
		loserNum = rightNum
	}
	if err := updateStatsTx(ctx, tx, loserNum, false, eloFor(loserNum, leftNum, rightNum, newLeftElo, newRightElo), now); err != nil {
		return nil, err
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE sessions SET vote_count = vote_count + 1, last_seen = ? WHERE id = ?`,
		timestamp(now), sessionID,
	); err != nil {
		return nil, err
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM matchups WHERE id = ?`, matchupID); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &VoteResult{
		LeftNum:   leftNum,
		RightNum:  rightNum,
		WinnerNum: winnerNum,
		LeftElo:   newLeftElo,
		RightElo:  newRightElo,
	}, nil
}

func eloTx(ctx context.Context, tx *sql.Tx, num int) (float64, error) {
	var elo float64
	err := tx.QueryRowContext(ctx, `SELECT elo FROM comic_stats WHERE num = ?`, num).Scan(&elo)
	if errors.Is(err, sql.ErrNoRows) {
		return 1500, nil
	}
	return elo, err
}

func updateStatsTx(ctx context.Context, tx *sql.Tx, num int, won bool, elo float64, now time.Time) error {
	if won {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO comic_stats(num, impressions, wins, losses, elo, updated_at)
			VALUES (?, 0, 1, 0, ?, ?)
			ON CONFLICT(num) DO UPDATE SET
				wins = wins + 1,
				elo = excluded.elo,
				updated_at = excluded.updated_at`,
			num, elo, timestamp(now))
		return err
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO comic_stats(num, impressions, wins, losses, elo, updated_at)
		VALUES (?, 0, 0, 1, ?, ?)
		ON CONFLICT(num) DO UPDATE SET
			losses = losses + 1,
			elo = excluded.elo,
			updated_at = excluded.updated_at`,
		num, elo, timestamp(now))
	return err
}

func updateElo(winnerElo, loserElo, k float64) (float64, float64) {
	expectedWinner := 1.0 / (1.0 + math.Pow(10, (loserElo-winnerElo)/400.0))
	expectedLoser := 1.0 / (1.0 + math.Pow(10, (winnerElo-loserElo)/400.0))
	return winnerElo + k*(1-expectedWinner), loserElo + k*(0-expectedLoser)
}

func eloFor(num, leftNum, rightNum int, leftElo, rightElo float64) float64 {
	if num == leftNum {
		return leftElo
	}
	return rightElo
}
