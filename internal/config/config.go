package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const DefaultDevSecret = "dev-insecure-secret-change-me"

type RateLimit struct {
	PairPerMinute int `json:"pair_per_minute"`
	PairPerHour   int `json:"pair_per_hour"`
	VotePerMinute int `json:"vote_per_minute"`
	VotePerHour   int `json:"vote_per_hour"`
}

type Fetch struct {
	BaseURL           string `json:"base_url"`
	UserAgent         string `json:"user_agent"`
	RequestDelayMS    int    `json:"request_delay_ms"`
	TimeoutSeconds    int    `json:"timeout_seconds"`
	MaxAttempts       int    `json:"max_attempts"`
	RetryBackoffHours []int  `json:"retry_backoff_hours"`
	DeadRetryHours    int    `json:"dead_retry_hours"`
	MaxPerRun         int    `json:"max_per_run"`
	MaxBodyBytes      int64  `json:"max_body_bytes"`
}

type Config struct {
	ListenAddr        string    `json:"listen_addr"`
	DatabasePath      string    `json:"database_path"`
	WebDir            string    `json:"web_dir"`
	PublicBaseURL     string    `json:"public_base_url"`
	CookieSecure      bool      `json:"cookie_secure"`
	CookieName        string    `json:"cookie_name"`
	IPHashSecret      string    `json:"ip_hash_secret"`
	TrustProxy        bool      `json:"trust_proxy"`
	SessionTTLHours   int       `json:"session_ttl_hours"`
	MatchupTTLMinutes int       `json:"matchup_ttl_minutes"`
	RateLimit         RateLimit `json:"rate_limit"`
	CORSAllowOrigins  []string  `json:"cors_allow_origins"`
	EloK              float64   `json:"elo_k"`
	LogLevel          string    `json:"log_level"`
	CriticalLogPath   string    `json:"critical_log_path"`
	CriticalLogLevel  string    `json:"critical_log_level"`
	Fetch             Fetch     `json:"fetch"`
}

func Default() Config {
	return Config{
		ListenAddr:        "127.0.0.1:8090",
		DatabasePath:      "data/xkcd.db",
		WebDir:            "web",
		PublicBaseURL:     "http://localhost:8090",
		CookieSecure:      false,
		CookieName:        "xkcd_session",
		IPHashSecret:      DefaultDevSecret,
		TrustProxy:        false,
		SessionTTLHours:   24 * 30,
		MatchupTTLMinutes: 30,
		RateLimit: RateLimit{
			PairPerMinute: 60,
			PairPerHour:   600,
			VotePerMinute: 30,
			VotePerHour:   300,
		},
		CORSAllowOrigins: []string{"*"},
		EloK:             32,
		LogLevel:         "info",
		CriticalLogPath:  "data/critical.log",
		CriticalLogLevel: "warn",
		Fetch: Fetch{
			BaseURL:           "https://xkcd.com",
			UserAgent:         "xkcd-ranker/1.0 (+https://xkcd-voting.anagram-of-pi.hackclub.app)",
			RequestDelayMS:    300,
			TimeoutSeconds:    20,
			MaxAttempts:       8,
			RetryBackoffHours: []int{6, 12, 24, 72, 168, 336, 720},
			DeadRetryHours:    720,
			MaxPerRun:         0,
			MaxBodyBytes:      5 << 20,
		},
	}
}

func Load(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		return cfg, errors.New("config path is empty")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, fmt.Errorf("read config %s: %w", path, err)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("parse config %s: %w", path, err)
	}
	if cfg.IPHashSecret == "" {
		cfg.IPHashSecret = DefaultDevSecret
	}
	if len(cfg.CORSAllowOrigins) == 0 {
		cfg.CORSAllowOrigins = []string{"*"}
	}
	if cfg.Fetch.BaseURL == "" {
		cfg.Fetch.BaseURL = "https://xkcd.com"
	}
	if cfg.Fetch.UserAgent == "" {
		cfg.Fetch.UserAgent = Default().Fetch.UserAgent
	}
	if cfg.Fetch.RequestDelayMS < 0 {
		cfg.Fetch.RequestDelayMS = 0
	}
	if cfg.Fetch.TimeoutSeconds <= 0 {
		cfg.Fetch.TimeoutSeconds = 20
	}
	if cfg.Fetch.MaxAttempts <= 0 {
		cfg.Fetch.MaxAttempts = 8
	}
	if len(cfg.Fetch.RetryBackoffHours) == 0 {
		cfg.Fetch.RetryBackoffHours = []int{6, 12, 24, 72, 168, 336, 720}
	}
	if cfg.Fetch.DeadRetryHours <= 0 {
		cfg.Fetch.DeadRetryHours = 720
	}
	if cfg.Fetch.MaxBodyBytes <= 0 {
		cfg.Fetch.MaxBodyBytes = 5 << 20
	}
	if cfg.EloK <= 0 {
		cfg.EloK = 32
	}
	if cfg.MatchupTTLMinutes <= 0 {
		cfg.MatchupTTLMinutes = 30
	}
	if cfg.SessionTTLHours <= 0 {
		cfg.SessionTTLHours = 24 * 30
	}
	if cfg.CookieName == "" {
		cfg.CookieName = "xkcd_session"
	}
	if cfg.LogLevel == "" {
		cfg.LogLevel = "info"
	}
	if cfg.CriticalLogLevel == "" {
		cfg.CriticalLogLevel = "warn"
	}
	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	if strings.TrimSpace(c.ListenAddr) == "" {
		return errors.New("listen_addr is required")
	}
	if strings.TrimSpace(c.DatabasePath) == "" {
		return errors.New("database_path is required")
	}
	if strings.TrimSpace(c.PublicBaseURL) == "" {
		return errors.New("public_base_url is required")
	}
	if c.RateLimit.PairPerMinute <= 0 || c.RateLimit.PairPerHour <= 0 || c.RateLimit.VotePerMinute <= 0 || c.RateLimit.VotePerHour <= 0 {
		return errors.New("rate limits must be positive")
	}
	if c.Fetch.MaxBodyBytes < 1024 {
		return errors.New("fetch.max_body_bytes is too small")
	}
	if c.IPHashSecret == "REPLACE_WITH_RANDOM_SECRET" {
		return errors.New("ip_hash_secret still has the install placeholder; run deploy/install.sh or set a random secret")
	}
	return nil
}

func (c Config) UsesDevSecret() bool {
	return c.IPHashSecret == DefaultDevSecret
}

func (c Config) SessionTTL() time.Duration {
	return time.Duration(c.SessionTTLHours) * time.Hour
}

func (c Config) MatchupTTL() time.Duration {
	return time.Duration(c.MatchupTTLMinutes) * time.Minute
}

func (c Config) FetchTimeout() time.Duration {
	return time.Duration(c.Fetch.TimeoutSeconds) * time.Second
}

func (c Config) FetchDelay() time.Duration {
	return time.Duration(c.Fetch.RequestDelayMS) * time.Millisecond
}

func EnsureParentDir(path string) error {
	dir := filepath.Dir(path)
	if dir == "." || dir == "" {
		return nil
	}
	return os.MkdirAll(dir, 0o750)
}
