package store

import (
	"context"
	"errors"
	"fmt"
)

var ErrInvalidMethod = errors.New("invalid ranking method")

type LeaderboardRow struct {
	Rank int `json:"rank"`
	Comic
	Impressions int     `json:"impressions"`
	Wins        int     `json:"wins"`
	Losses      int     `json:"losses"`
	Games       int     `json:"games"`
	WinRate     float64 `json:"win_rate"`
	Elo         float64 `json:"elo"`
}

type MatrixRow struct {
	ANum   int    `json:"a_num"`
	ATitle string `json:"a_title"`
	BNum   int    `json:"b_num"`
	BTitle string `json:"b_title"`
	AWins  int    `json:"a_wins"`
	BWins  int    `json:"b_wins"`
	Games  int    `json:"games"`
}

type Summary struct {
	RankableComics int    `json:"rankable_comics"`
	Votes          int    `json:"votes"`
	PendingMatches int    `json:"pending_matchups"`
	Sessions       int    `json:"sessions"`
	RankedComics   int    `json:"ranked_comics"`
	LastFetchAt    string `json:"last_fetch_at"`
	LatestSeenNum  int    `json:"latest_seen_num"`
}

func (s *Store) Leaderboard(ctx context.Context, method string, limit, offset, minGames int) ([]LeaderboardRow, error) {
	var orderBy string
	switch method {
	case "", "elo":
		method = "elo"
		orderBy = "elo DESC, games DESC, c.num ASC"
	case "winrate":
		orderBy = "win_rate DESC, games DESC, c.num ASC"
	default:
		return nil, fmt.Errorf("%w: %s", ErrInvalidMethod, method)
	}

	query := fmt.Sprintf(`
		SELECT c.num, c.title, c.safe_title, c.alt, c.img_url, c.comic_url,
		       c.explain_url, c.published_on,
		       COALESCE(cs.impressions, 0), COALESCE(cs.wins, 0),
		       COALESCE(cs.losses, 0), COALESCE(cs.elo, 1500),
		       (COALESCE(cs.wins, 0) + COALESCE(cs.losses, 0)) AS games,
		       CASE WHEN (COALESCE(cs.wins, 0) + COALESCE(cs.losses, 0)) > 0
		            THEN CAST(COALESCE(cs.wins, 0) AS REAL) /
		                 (COALESCE(cs.wins, 0) + COALESCE(cs.losses, 0))
		            ELSE 0 END AS win_rate
		FROM comics c
		LEFT JOIN comic_stats cs ON cs.num = c.num
		WHERE c.is_rankable = 1
		  AND (COALESCE(cs.wins, 0) + COALESCE(cs.losses, 0)) >= ?
		ORDER BY %s
		LIMIT ? OFFSET ?`, orderBy)

	rows, err := s.db.QueryContext(ctx, query, minGames, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []LeaderboardRow
	i := 0
	for rows.Next() {
		var r LeaderboardRow
		if err := rows.Scan(
			&r.Num, &r.Title, &r.SafeTitle, &r.Alt, &r.ImgURL, &r.ComicURL,
			&r.ExplainURL, &r.PublishedOn, &r.Impressions, &r.Wins, &r.Losses,
			&r.Elo, &r.Games, &r.WinRate,
		); err != nil {
			return nil, err
		}
		r.Rank = offset + i + 1
		r.Rankable = true
		out = append(out, r)
		i++
	}
	return out, rows.Err()
}

func (s *Store) Matrix(ctx context.Context, limit int) ([]MatrixRow, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.a, ca.title, m.b, cb.title, m.a_wins, m.b_wins
		FROM (
			SELECT MIN(left_num, right_num) AS a,
			       MAX(left_num, right_num) AS b,
			       SUM(CASE WHEN winner_num = MIN(left_num, right_num) THEN 1 ELSE 0 END) AS a_wins,
			       SUM(CASE WHEN winner_num = MAX(left_num, right_num) THEN 1 ELSE 0 END) AS b_wins
			FROM votes
			GROUP BY a, b
		) m
		JOIN comics ca ON ca.num = m.a
		JOIN comics cb ON cb.num = m.b
		ORDER BY (m.a_wins + m.b_wins) DESC, m.a ASC, m.b ASC
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []MatrixRow
	for rows.Next() {
		var r MatrixRow
		if err := rows.Scan(&r.ANum, &r.ATitle, &r.BNum, &r.BTitle, &r.AWins, &r.BWins); err != nil {
			return nil, err
		}
		r.Games = r.AWins + r.BWins
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) Summary(ctx context.Context) (*Summary, error) {
	var out Summary
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM comics WHERE is_rankable = 1`).Scan(&out.RankableComics); err != nil {
		return nil, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM votes`).Scan(&out.Votes); err != nil {
		return nil, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM matchups`).Scan(&out.PendingMatches); err != nil {
		return nil, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sessions`).Scan(&out.Sessions); err != nil {
		return nil, err
	}
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM comic_stats WHERE wins + losses > 0`).Scan(&out.RankedComics); err != nil {
		return nil, err
	}
	out.LastFetchAt, _ = s.GetMeta(ctx, "last_fetch_at")
	latest, _ := s.GetMeta(ctx, "latest_seen_num")
	if latest != "" {
		_, _ = fmt.Sscanf(latest, "%d", &out.LatestSeenNum)
	}
	return &out, nil
}
