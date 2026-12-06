package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadRejectsInstallPlaceholder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	data := []byte(`{"ip_hash_secret":"REPLACE_WITH_RANDOM_SECRET"}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected placeholder secret to be rejected")
	}
}

func TestLoadDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Fetch.MaxAttempts != 8 || cfg.EloK != 32 || cfg.MatchupTTL().Minutes() != 30 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}
