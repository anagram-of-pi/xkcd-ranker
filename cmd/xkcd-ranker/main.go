package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"xkcd-ranker/internal/config"
	"xkcd-ranker/internal/fetch"
	"xkcd-ranker/internal/logging"
	"xkcd-ranker/internal/server"
	"xkcd-ranker/internal/store"
	"xkcd-ranker/internal/xkcd"
)

var version = "0.1.0-dev"

func main() {
	configPath, args := extractConfig(os.Args[1:])
	if len(args) == 0 {
		usage()
		os.Exit(2)
	}

	command := args[0]
	rest := args[1:]

	switch command {
	case "serve":
		runServe(configPath)
	case "fetch":
		runFetch(configPath)
	case "migrate":
		runMigrate(configPath)
	case "backup":
		runBackup(configPath, rest)
	case "stats":
		runStats(configPath)
	case "version":
		fmt.Println(version)
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", command)
		usage()
		os.Exit(2)
	}
}

func runServe(configPath string) {
	cfg, log, closeLogs := loadConfigAndLogger(configPath)
	defer closeLogs()

	st := openStore(cfg, log)
	defer st.Close()
	if err := st.Migrate(context.Background()); err != nil {
		log.Error("migrate database", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv := server.New(cfg, st, log)
	if err := srv.Run(ctx); err != nil {
		log.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func runFetch(configPath string) {
	cfg, log, closeLogs := loadConfigAndLogger(configPath)
	defer closeLogs()

	st := openStore(cfg, log)
	defer st.Close()
	if err := st.Migrate(context.Background()); err != nil {
		log.Error("migrate database", "error", err)
		os.Exit(1)
	}

	client := xkcd.NewClient(cfg.Fetch.BaseURL, cfg.Fetch.UserAgent, cfg.FetchTimeout(), cfg.Fetch.MaxBodyBytes)
	fetcher := fetch.New(st, client, cfg.Fetch, log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := fetcher.Run(ctx); err != nil {
		log.Error("fetch run failed", "error", err)
		os.Exit(1)
	}
}

func runMigrate(configPath string) {
	cfg, log, closeLogs := loadConfigAndLogger(configPath)
	defer closeLogs()

	st := openStore(cfg, log)
	defer st.Close()
	if err := st.Migrate(context.Background()); err != nil {
		log.Error("migrate database", "error", err)
		os.Exit(1)
	}
	log.Info("database migrated", "path", cfg.DatabasePath)
}

func runBackup(configPath string, args []string) {
	cfg, log, closeLogs := loadConfigAndLogger(configPath)
	defer closeLogs()

	fs := flag.NewFlagSet("backup", flag.ExitOnError)
	out := fs.String("out", "", "backup file path")
	_ = fs.Parse(args)

	if *out == "" {
		dir := filepath.Dir(cfg.DatabasePath)
		*out = filepath.Join(dir, "backup-"+time.Now().UTC().Format("20060102-150405")+".db")
	}

	st := openStore(cfg, log)
	defer st.Close()
	if err := st.Backup(context.Background(), *out); err != nil {
		log.Error("backup database", "error", err)
		os.Exit(1)
	}
	log.Info("database backed up", "path", *out)
}

func runStats(configPath string) {
	cfg, log, closeLogs := loadConfigAndLogger(configPath)
	defer closeLogs()

	st := openStore(cfg, log)
	defer st.Close()

	ctx := context.Background()
	summary, err := st.Summary(ctx)
	if err != nil {
		log.Error("summary", "error", err)
		os.Exit(1)
	}
	fmt.Printf("rankable comics: %d\nvotes: %d\nsessions: %d\nlast fetch: %s\nlatest comic: %d\n\n",
		summary.RankableComics, summary.Votes, summary.Sessions, summary.LastFetchAt, summary.LatestSeenNum)

	rows, err := st.Leaderboard(ctx, "elo", 20, 0, 1)
	if err != nil {
		log.Error("leaderboard", "error", err)
		os.Exit(1)
	}
	fmt.Println("Top 20 by Elo")
	for _, row := range rows {
		fmt.Printf("%4d. %-40s elo=%7.1f games=%d\n", row.Rank, row.Title, row.Elo, row.Games)
	}
}

func loadConfigAndLogger(path string) (config.Config, *slog.Logger, func()) {
	cfg, err := config.Load(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	log, closeLogs, err := logging.Setup(cfg.LogLevel, cfg.CriticalLogPath, cfg.CriticalLogLevel)
	if err != nil {
		fmt.Fprintln(os.Stderr, "set up logging:", err)
		os.Exit(1)
	}
	slog.SetDefault(log)
	if cfg.UsesDevSecret() {
		log.Warn("using the development IP hash secret; set ip_hash_secret in production")
	}
	return cfg, log, closeLogs
}

func openStore(cfg config.Config, log *slog.Logger) *store.Store {
	st, err := store.Open(cfg.DatabasePath)
	if err != nil {
		log.Error("open database", "error", err)
		os.Exit(1)
	}
	return st
}

func extractConfig(args []string) (string, []string) {
	path := os.Getenv("XKCD_CONFIG")
	if path == "" {
		path = "config.json"
	}

	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "-config" || arg == "--config" {
			if i+1 < len(args) {
				path = args[i+1]
				i++
			}
			continue
		}
		if strings.HasPrefix(arg, "-config=") || strings.HasPrefix(arg, "--config=") {
			path = strings.SplitN(arg, "=", 2)[1]
			continue
		}
		out = append(out, arg)
	}
	return path, out
}

func usage() {
	fmt.Fprintf(os.Stderr, `xkcd-ranker %s

Usage:
  xkcd-ranker [-config path] serve
  xkcd-ranker [-config path] fetch
  xkcd-ranker [-config path] migrate
  xkcd-ranker [-config path] backup [-out path]
  xkcd-ranker [-config path] stats
  xkcd-ranker version

The config path can also be set with XKCD_CONFIG.
`, version)
}
