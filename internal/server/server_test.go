package server

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"xkcd-ranker/internal/config"
	"xkcd-ranker/internal/store"
)

func TestPairAndVoteHTTP(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	for i := 1; i <= 3; i++ {
		if err := st.UpsertComic(t.Context(), store.Comic{
			Num:        i,
			Title:      "Comic",
			Alt:        "Alt",
			ImgURL:     "https://example.com/comic.png",
			ComicURL:   "https://xkcd.com/1/",
			ExplainURL: "https://www.explainxkcd.com/wiki/index.php/1",
			Rankable:   true,
		}, now); err != nil {
			t.Fatal(err)
		}
	}

	cfg := config.Default()
	cfg.WebDir = ""
	cfg.CORSAllowOrigins = []string{"*"}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := New(cfg, st, log)
	ts := httptest.NewServer(srv.handler)
	defer ts.Close()

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar}

	resp, err := client.Get(ts.URL + "/api/pair")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("pair status: %d", resp.StatusCode)
	}
	var pair store.Pair
	if err := json.NewDecoder(resp.Body).Decode(&pair); err != nil {
		t.Fatal(err)
	}
	if pair.MatchupID == "" || pair.Left.Num == pair.Right.Num {
		t.Fatalf("bad pair: %+v", pair)
	}

	body, _ := json.Marshal(map[string]any{
		"matchup_id": pair.MatchupID,
		"winner_num": pair.Left.Num,
	})
	voteResp, err := client.Post(ts.URL+"/api/vote", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer voteResp.Body.Close()
	if voteResp.StatusCode != http.StatusOK {
		t.Fatalf("vote status: %d", voteResp.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/leaderboard?method=elo&min_games=1", nil)
	req.Header.Set("Origin", "https://example.com")
	lbResp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer lbResp.Body.Close()
	if lbResp.StatusCode != http.StatusOK {
		t.Fatalf("leaderboard status: %d", lbResp.StatusCode)
	}
	if got := lbResp.Header.Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("CORS header: %q", got)
	}
	var lb struct {
		Rows []store.LeaderboardRow `json:"rows"`
	}
	if err := json.NewDecoder(lbResp.Body).Decode(&lb); err != nil {
		t.Fatal(err)
	}
	if len(lb.Rows) != 2 {
		t.Fatalf("expected 2 ranked rows, got %d", len(lb.Rows))
	}
}
