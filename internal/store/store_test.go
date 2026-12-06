package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	return st
}

func seedComics(t *testing.T, st *Store, n int) {
	t.Helper()
	now := time.Now().UTC()
	for i := 1; i <= n; i++ {
		err := st.UpsertComic(context.Background(), Comic{
			Num:         i,
			Title:       "Comic",
			Alt:         "Alt",
			ImgURL:      "https://example.com/comic.png",
			ComicURL:    "https://xkcd.com/1/",
			ExplainURL:  "https://www.explainxkcd.com/wiki/index.php/1",
			PublishedOn: "2026-12-04",
			Rankable:    true,
		}, now)
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestPairVoteAndStats(t *testing.T) {
	st := testStore(t)
	seedComics(t, st, 4)
	ctx := context.Background()
	now := time.Now().UTC()
	session := "0123456789abcdef0123456789abcdef"
	if err := st.EnsureSession(ctx, session, now); err != nil {
		t.Fatal(err)
	}

	pair, err := st.CreatePair(ctx, session, now, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if pair.Left.Num == pair.Right.Num {
		t.Fatal("pair contains the same comic twice")
	}

	result, err := st.Vote(ctx, pair.MatchupID, pair.Left.Num, session, "iphash", now, 32)
	if err != nil {
		t.Fatal(err)
	}
	if result.WinnerNum != pair.Left.Num {
		t.Fatalf("unexpected winner: %+v", result)
	}

	left, err := st.GetComic(ctx, pair.Left.Num)
	if err != nil {
		t.Fatal(err)
	}
	if left.Stats.Wins != 1 || left.Stats.Losses != 0 {
		t.Fatalf("unexpected winner stats: %+v", left.Stats)
	}
	right, err := st.GetComic(ctx, pair.Right.Num)
	if err != nil {
		t.Fatal(err)
	}
	if right.Stats.Wins != 0 || right.Stats.Losses != 1 {
		t.Fatalf("unexpected loser stats: %+v", right.Stats)
	}

	rows, err := st.Leaderboard(ctx, "elo", 10, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 {
		t.Fatalf("expected 4 leaderboard rows, got %d", len(rows))
	}
	if rows[0].Num != pair.Left.Num {
		t.Fatalf("expected winner first, got %+v", rows[0])
	}

	matrix, err := st.Matrix(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(matrix) != 1 || matrix[0].Games != 1 {
		t.Fatalf("unexpected matrix: %+v", matrix)
	}

	summary, err := st.Summary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Votes != 1 || summary.RankableComics != 4 || summary.RankedComics != 2 {
		t.Fatalf("unexpected summary: %+v", summary)
	}
}

func TestVoteRejectsInvalidWinner(t *testing.T) {
	st := testStore(t)
	seedComics(t, st, 2)
	ctx := context.Background()
	now := time.Now().UTC()
	session := "0123456789abcdef0123456789abcdef"
	if err := st.EnsureSession(ctx, session, now); err != nil {
		t.Fatal(err)
	}
	pair, err := st.CreatePair(ctx, session, now, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Vote(ctx, pair.MatchupID, 999, session, "iphash", now, 32); !errors.Is(err, ErrInvalidWinner) {
		t.Fatalf("expected ErrInvalidWinner, got %v", err)
	}
}

func TestVoteRejectsWrongSessionAndExpiry(t *testing.T) {
	st := testStore(t)
	seedComics(t, st, 2)
	ctx := context.Background()
	now := time.Now().UTC()
	session := "0123456789abcdef0123456789abcdef"
	other := "fedcba9876543210fedcba9876543210"
	for _, id := range []string{session, other} {
		if err := st.EnsureSession(ctx, id, now); err != nil {
			t.Fatal(err)
		}
	}

	pair, err := st.CreatePair(ctx, session, now, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Vote(ctx, pair.MatchupID, pair.Left.Num, other, "iphash", now, 32); !errors.Is(err, ErrSessionMismatch) {
		t.Fatalf("expected ErrSessionMismatch, got %v", err)
	}

	pair, err = st.CreatePair(ctx, session, now, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Vote(ctx, pair.MatchupID, pair.Left.Num, session, "iphash", now.Add(2*time.Minute), 32); !errors.Is(err, ErrMatchupExpired) {
		t.Fatalf("expected ErrMatchupExpired, got %v", err)
	}
}
