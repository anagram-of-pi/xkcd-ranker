package server

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type contextKey string

const requestIDKey contextKey = "request_id"

var errNoSession = errors.New("no session")

func requestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

func newRequestID() string {
	return randomHex(8)
}

func newSessionID() string {
	return randomHex(16)
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	return hex.EncodeToString(b)
}

func validSessionID(value string) bool {
	if len(value) != 32 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func (s *Server) getOrCreateSession(w http.ResponseWriter, r *http.Request) (string, error) {
	if id := s.sessionIDFromRequest(r); id != "" {
		if err := s.store.EnsureSession(r.Context(), id, time.Now().UTC()); err != nil {
			return "", err
		}
		s.touchSessionCookie(w, id)
		return id, nil
	}

	id := newSessionID()
	if id == "" {
		return "", errors.New("generate session id")
	}
	if err := s.store.EnsureSession(r.Context(), id, time.Now().UTC()); err != nil {
		return "", err
	}
	s.touchSessionCookie(w, id)
	return id, nil
}

func (s *Server) requireSession(w http.ResponseWriter, r *http.Request) (string, error) {
	id := s.sessionIDFromRequest(r)
	if id == "" {
		return "", errNoSession
	}
	if err := s.store.EnsureSession(r.Context(), id, time.Now().UTC()); err != nil {
		return "", err
	}
	return id, nil
}

func (s *Server) sessionIDFromRequest(r *http.Request) string {
	cookie, err := r.Cookie(s.cfg.CookieName)
	if err != nil || !validSessionID(cookie.Value) {
		return ""
	}
	return cookie.Value
}

func (s *Server) touchSessionCookie(w http.ResponseWriter, id string) {
	http.SetCookie(w, &http.Cookie{
		Name:     s.cfg.CookieName,
		Value:    id,
		Path:     "/",
		MaxAge:   int(s.cfg.SessionTTL().Seconds()),
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) clientIP(r *http.Request) string {
	if s.cfg.TrustProxy {
		if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
			first := strings.TrimSpace(strings.Split(forwarded, ",")[0])
			if net.ParseIP(first) != nil {
				return first
			}
		}
		if realIP := strings.TrimSpace(r.Header.Get("X-Real-IP")); net.ParseIP(realIP) != nil {
			return realIP
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if net.ParseIP(host) == nil {
		return "unknown"
	}
	return host
}

func (s *Server) hashIP(ip string) string {
	mac := hmac.New(sha256.New, []byte(s.cfg.IPHashSecret))
	_, _ = mac.Write([]byte(ip))
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *Server) originIsSameSite(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	if strings.EqualFold(u.Host, r.Host) {
		return true
	}
	base, err := url.Parse(s.cfg.PublicBaseURL)
	return err == nil && strings.EqualFold(u.Host, base.Host)
}

func (s *Server) corsAllowed(origin string) bool {
	if origin == "" {
		return false
	}
	for _, allowed := range s.cfg.CORSAllowOrigins {
		if allowed == "*" || strings.EqualFold(allowed, origin) {
			return true
		}
	}
	return false
}

func isPublicReadPath(path string) bool {
	return path == "/api/leaderboard" ||
		path == "/api/stats" ||
		path == "/api/matrix" ||
		strings.HasPrefix(path, "/api/comics/")
}
