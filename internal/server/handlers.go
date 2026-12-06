package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"xkcd-ranker/internal/store"
)

type apiError struct {
	Error   string `json:"error"`
	Message string `json:"message,omitempty"`
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := s.store.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"status": "error",
			"db":     "error",
		})
		return
	}
	lastFetch, _ := s.store.GetMeta(ctx, "last_fetch_at")
	latest, _ := s.store.GetMeta(ctx, "latest_seen_num")
	writeJSON(w, http.StatusOK, map[string]any{
		"status":          "ok",
		"db":              "ok",
		"last_fetch_at":   lastFetch,
		"latest_seen_num": latest,
	})
}

func (s *Server) handlePair(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	now := time.Now().UTC()
	ipHash := s.hashIP(s.clientIP(r))

	if !s.limiter.Allow("pair:ip:"+ipHash, s.cfg.RateLimit.PairPerMinute, s.cfg.RateLimit.PairPerHour, now) {
		w.Header().Set("Retry-After", "60")
		writeJSON(w, http.StatusTooManyRequests, apiError{Error: "rate_limited"})
		return
	}

	sessionID, err := s.getOrCreateSession(w, r)
	if err != nil {
		s.log.Error("create session", "request_id", requestID(r.Context()), "error", err)
		writeJSON(w, http.StatusInternalServerError, apiError{Error: "internal_error"})
		return
	}
	if !s.limiter.Allow("pair:session:"+sessionID, s.cfg.RateLimit.PairPerMinute, s.cfg.RateLimit.PairPerHour, now) {
		w.Header().Set("Retry-After", "60")
		writeJSON(w, http.StatusTooManyRequests, apiError{Error: "rate_limited"})
		return
	}

	pair, err := s.store.CreatePair(r.Context(), sessionID, now, s.cfg.MatchupTTL())
	if err != nil {
		if errors.Is(err, store.ErrNotEnoughComics) {
			writeJSON(w, http.StatusServiceUnavailable, apiError{Error: "not_enough_comics"})
			return
		}
		s.log.Error("create pair", "request_id", requestID(r.Context()), "error", err)
		writeJSON(w, http.StatusInternalServerError, apiError{Error: "internal_error"})
		return
	}
	writeJSON(w, http.StatusOK, pair)
}

func (s *Server) handleVote(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !s.originIsSameSite(r) {
		writeJSON(w, http.StatusForbidden, apiError{Error: "bad_origin"})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	var body struct {
		MatchupID string `json:"matchup_id"`
		WinnerNum int    `json:"winner_num"`
	}
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, apiError{Error: "invalid_json"})
		return
	}
	if !validSessionID(body.MatchupID) || body.WinnerNum <= 0 {
		writeJSON(w, http.StatusBadRequest, apiError{Error: "invalid_vote"})
		return
	}

	sessionID, err := s.requireSession(w, r)
	if err != nil {
		if errors.Is(err, errNoSession) {
			writeJSON(w, http.StatusUnauthorized, apiError{Error: "no_session"})
			return
		}
		s.log.Error("load session", "request_id", requestID(r.Context()), "error", err)
		writeJSON(w, http.StatusInternalServerError, apiError{Error: "internal_error"})
		return
	}

	now := time.Now().UTC()
	ipHash := s.hashIP(s.clientIP(r))
	if !s.limiter.Allow("vote:ip:"+ipHash, s.cfg.RateLimit.VotePerMinute, s.cfg.RateLimit.VotePerHour, now) {
		w.Header().Set("Retry-After", "60")
		writeJSON(w, http.StatusTooManyRequests, apiError{Error: "rate_limited"})
		return
	}
	if !s.limiter.Allow("vote:session:"+sessionID, s.cfg.RateLimit.VotePerMinute, s.cfg.RateLimit.VotePerHour, now) {
		w.Header().Set("Retry-After", "60")
		writeJSON(w, http.StatusTooManyRequests, apiError{Error: "rate_limited"})
		return
	}

	result, err := s.store.Vote(r.Context(), body.MatchupID, body.WinnerNum, sessionID, ipHash, now, s.cfg.EloK)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrMatchupNotFound):
			writeJSON(w, http.StatusNotFound, apiError{Error: "matchup_not_found"})
		case errors.Is(err, store.ErrMatchupExpired):
			writeJSON(w, http.StatusGone, apiError{Error: "matchup_expired"})
		case errors.Is(err, store.ErrSessionMismatch):
			writeJSON(w, http.StatusForbidden, apiError{Error: "session_mismatch"})
		case errors.Is(err, store.ErrInvalidWinner):
			writeJSON(w, http.StatusBadRequest, apiError{Error: "invalid_winner"})
		case errors.Is(err, store.ErrAlreadyVoted):
			writeJSON(w, http.StatusConflict, apiError{Error: "already_voted"})
		default:
			s.log.Error("store vote", "request_id", requestID(r.Context()), "error", err)
			writeJSON(w, http.StatusInternalServerError, apiError{Error: "internal_error"})
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "vote": result})
}

func (s *Server) handleLeaderboard(w http.ResponseWriter, r *http.Request) {
	method := r.URL.Query().Get("method")
	limit := queryInt(r, "limit", 100, 1, 500)
	offset := queryInt(r, "offset", 0, 0, 1_000_000)
	minGames := queryInt(r, "min_games", 0, 0, 1_000_000)

	rows, err := s.store.Leaderboard(r.Context(), method, limit, offset, minGames)
	if err != nil {
		if errors.Is(err, store.ErrInvalidMethod) {
			writeJSON(w, http.StatusBadRequest, apiError{Error: "invalid_method"})
			return
		}
		s.log.Error("leaderboard", "request_id", requestID(r.Context()), "error", err)
		writeJSON(w, http.StatusInternalServerError, apiError{Error: "internal_error"})
		return
	}
	if method == "" {
		method = "elo"
	}
	w.Header().Set("Cache-Control", "public, max-age=30")
	writeJSON(w, http.StatusOK, map[string]any{
		"method": method,
		"limit":  limit,
		"offset": offset,
		"rows":   rows,
	})
}

func (s *Server) handleMatrix(w http.ResponseWriter, r *http.Request) {
	limit := queryInt(r, "limit", 50, 1, 500)
	rows, err := s.store.Matrix(r.Context(), limit)
	if err != nil {
		s.log.Error("matrix", "request_id", requestID(r.Context()), "error", err)
		writeJSON(w, http.StatusInternalServerError, apiError{Error: "internal_error"})
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=30")
	writeJSON(w, http.StatusOK, map[string]any{"limit": limit, "rows": rows})
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	summary, err := s.store.Summary(r.Context())
	if err != nil {
		s.log.Error("summary", "request_id", requestID(r.Context()), "error", err)
		writeJSON(w, http.StatusInternalServerError, apiError{Error: "internal_error"})
		return
	}
	elo, err := s.store.Leaderboard(r.Context(), "elo", 10, 0, 0)
	if err != nil {
		s.log.Error("stats elo", "request_id", requestID(r.Context()), "error", err)
		writeJSON(w, http.StatusInternalServerError, apiError{Error: "internal_error"})
		return
	}
	winrate, err := s.store.Leaderboard(r.Context(), "winrate", 10, 0, 1)
	if err != nil {
		s.log.Error("stats winrate", "request_id", requestID(r.Context()), "error", err)
		writeJSON(w, http.StatusInternalServerError, apiError{Error: "internal_error"})
		return
	}
	matrix, err := s.store.Matrix(r.Context(), 10)
	if err != nil {
		s.log.Error("stats matrix", "request_id", requestID(r.Context()), "error", err)
		writeJSON(w, http.StatusInternalServerError, apiError{Error: "internal_error"})
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=30")
	writeJSON(w, http.StatusOK, map[string]any{
		"summary": summary,
		"elo":     elo,
		"winrate": winrate,
		"matrix":  matrix,
	})
}

func (s *Server) handleComic(w http.ResponseWriter, r *http.Request) {
	num, err := strconv.Atoi(r.PathValue("num"))
	if err != nil || num <= 0 {
		writeJSON(w, http.StatusBadRequest, apiError{Error: "invalid_comic_number"})
		return
	}
	comic, err := s.store.GetComic(r.Context(), num)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, apiError{Error: "comic_not_found"})
			return
		}
		s.log.Error("get comic", "request_id", requestID(r.Context()), "num", num, "error", err)
		writeJSON(w, http.StatusInternalServerError, apiError{Error: "internal_error"})
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=60")
	writeJSON(w, http.StatusOK, comic)
}

func (s *Server) handleAPINotFound(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusNotFound, apiError{Error: "not_found"})
}

func queryInt(r *http.Request, key string, fallback, min, max int) int {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(true)
	_ = enc.Encode(value)
}
