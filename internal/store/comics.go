package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

type Comic struct {
	Num         int    `json:"num"`
	Title       string `json:"title"`
	SafeTitle   string `json:"safe_title,omitempty"`
	Alt         string `json:"alt"`
	ImgURL      string `json:"img_url"`
	ComicURL    string `json:"comic_url"`
	ExplainURL  string `json:"explain_url"`
	PublishedOn string `json:"published_on,omitempty"`
	Rankable    bool   `json:"rankable"`
	SkipReason  string `json:"skip_reason,omitempty"`
}

type Pair struct {
	MatchupID string `json:"matchup_id"`
	ExpiresAt string `json:"expires_at"`
	Left      Comic  `json:"left"`
	Right     Comic  `json:"right"`
}

type ComicStats struct {
	Num         int     `json:"num"`
	Impressions int     `json:"impressions"`
	Wins        int     `json:"wins"`
	Losses      int     `json:"losses"`
	Games       int     `json:"games"`
	WinRate     float64 `json:"win_rate"`
	Elo         float64 `json:"elo"`
}

type ComicDetail struct {
	Comic
	Stats ComicStats `json:"stats"`
}

func (s *Store) CreatePair(ctx context.Context, sessionID string, now time.Time, ttl time.Duration) (*Pair, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.QueryContext(ctx, `
		SELECT c.num, c.title, c.safe_title, c.alt, c.img_url, c.comic_url,
		       c.explain_url, c.published_on
		FROM comics c
		LEFT JOIN comic_stats cs ON cs.num = c.num
		WHERE c.is_rankable = 1
		ORDER BY COALESCE(cs.impressions, 0) ASC, RANDOM()
		LIMIT 2`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var comics []Comic
	for rows.Next() {
		var c Comic
		if err := rows.Scan(&c.Num, &c.Title, &c.SafeTitle, &c.Alt, &c.ImgURL, &c.ComicURL, &c.ExplainURL, &c.PublishedOn); err != nil {
			return nil, err
		}
		c.Rankable = true
		comics = append(comics, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(comics) < 2 {
		return nil, ErrNotEnoughComics
	}

	if randomBool() {
		comics[0], comics[1] = comics[1], comics[0]
	}

	matchupID, err := randomID()
	if err != nil {
		return nil, err
	}
	expires := now.Add(ttl)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO matchups(id, left_num, right_num, session_id, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		matchupID, comics[0].Num, comics[1].Num, sessionID, timestamp(now), timestamp(expires),
	); err != nil {
		return nil, err
	}

	for _, c := range comics {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO comic_stats(num, impressions, wins, losses, elo, updated_at)
			VALUES (?, 1, 0, 0, 1500, ?)
			ON CONFLICT(num) DO UPDATE SET
				impressions = impressions + 1,
				updated_at = excluded.updated_at`,
			c.Num, timestamp(now),
		); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &Pair{
		MatchupID: matchupID,
		ExpiresAt: timestamp(expires),
		Left:      comics[0],
		Right:     comics[1],
	}, nil
}

func (s *Store) GetComic(ctx context.Context, num int) (*ComicDetail, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT c.num, c.title, c.safe_title, c.alt, c.img_url, c.comic_url,
		       c.explain_url, c.published_on, c.is_rankable, c.skip_reason,
		       COALESCE(cs.impressions, 0), COALESCE(cs.wins, 0),
		       COALESCE(cs.losses, 0), COALESCE(cs.elo, 1500)
		FROM comics c
		LEFT JOIN comic_stats cs ON cs.num = c.num
		WHERE c.num = ?`, num)

	var d ComicDetail
	var rankable int
	if err := row.Scan(
		&d.Num, &d.Title, &d.SafeTitle, &d.Alt, &d.ImgURL, &d.ComicURL,
		&d.ExplainURL, &d.PublishedOn, &rankable, &d.SkipReason,
		&d.Stats.Impressions, &d.Stats.Wins, &d.Stats.Losses, &d.Stats.Elo,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, sql.ErrNoRows
		}
		return nil, err
	}
	d.Rankable = rankable == 1
	d.Stats.Num = d.Num
	d.Stats.Games = d.Stats.Wins + d.Stats.Losses
	if d.Stats.Games > 0 {
		d.Stats.WinRate = float64(d.Stats.Wins) / float64(d.Stats.Games)
	}
	return &d, nil
}

func (s *Store) UpsertComic(ctx context.Context, c Comic, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	rankable := 0
	if c.Rankable {
		rankable = 1
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO comics(
			num, title, safe_title, alt, img_url, comic_url, explain_url,
			published_on, is_rankable, skip_reason, fetched_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(num) DO UPDATE SET
			title = excluded.title,
			safe_title = excluded.safe_title,
			alt = excluded.alt,
			img_url = excluded.img_url,
			comic_url = excluded.comic_url,
			explain_url = excluded.explain_url,
			published_on = excluded.published_on,
			is_rankable = excluded.is_rankable,
			skip_reason = excluded.skip_reason,
			fetched_at = excluded.fetched_at`,
		c.Num, c.Title, c.SafeTitle, c.Alt, c.ImgURL, c.ComicURL, c.ExplainURL,
		c.PublishedOn, rankable, c.SkipReason, timestamp(now),
	); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO comic_stats(num, impressions, wins, losses, elo, updated_at)
		VALUES (?, 0, 0, 0, 1500, ?)
		ON CONFLICT(num) DO NOTHING`,
		c.Num, timestamp(now),
	); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *Store) KnownNums(ctx context.Context) (map[int]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT num FROM comics`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	known := make(map[int]bool)
	for rows.Next() {
		var num int
		if err := rows.Scan(&num); err != nil {
			return nil, err
		}
		known[num] = true
	}
	return known, rows.Err()
}

func (s *Store) SetMeta(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO meta(key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func (s *Store) GetMeta(ctx context.Context, key string) (string, error) {
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM meta WHERE key = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return value, err
}

func randomID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate matchup id: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}

func randomBool() bool {
	var b [1]byte
	if _, err := rand.Read(b[:]); err != nil {
		return false
	}
	return b[0]&1 == 1
}
