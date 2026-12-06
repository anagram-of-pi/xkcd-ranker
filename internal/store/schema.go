package store

var schemaStatements = []string{
	`CREATE TABLE IF NOT EXISTS comics (
		num INTEGER PRIMARY KEY,
		title TEXT NOT NULL,
		safe_title TEXT NOT NULL DEFAULT '',
		alt TEXT NOT NULL DEFAULT '',
		img_url TEXT NOT NULL DEFAULT '',
		comic_url TEXT NOT NULL,
		explain_url TEXT NOT NULL,
		published_on TEXT NOT NULL DEFAULT '',
		is_rankable INTEGER NOT NULL DEFAULT 1,
		skip_reason TEXT NOT NULL DEFAULT '',
		fetched_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS sessions (
		id TEXT PRIMARY KEY,
		created_at TEXT NOT NULL,
		last_seen TEXT NOT NULL,
		vote_count INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE TABLE IF NOT EXISTS matchups (
		id TEXT PRIMARY KEY,
		left_num INTEGER NOT NULL REFERENCES comics(num),
		right_num INTEGER NOT NULL REFERENCES comics(num),
		session_id TEXT NOT NULL REFERENCES sessions(id),
		created_at TEXT NOT NULL,
		expires_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS votes (
		matchup_id TEXT PRIMARY KEY,
		left_num INTEGER NOT NULL REFERENCES comics(num),
		right_num INTEGER NOT NULL REFERENCES comics(num),
		winner_num INTEGER NOT NULL REFERENCES comics(num),
		session_id TEXT NOT NULL,
		created_at TEXT NOT NULL,
		ip_hash TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE IF NOT EXISTS comic_stats (
		num INTEGER PRIMARY KEY REFERENCES comics(num),
		impressions INTEGER NOT NULL DEFAULT 0,
		wins INTEGER NOT NULL DEFAULT 0,
		losses INTEGER NOT NULL DEFAULT 0,
		elo REAL NOT NULL DEFAULT 1500,
		updated_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS fetch_attempts (
		num INTEGER PRIMARY KEY,
		attempts INTEGER NOT NULL DEFAULT 0,
		next_attempt_at TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'pending',
		last_error TEXT NOT NULL DEFAULT '',
		last_attempt_at TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE IF NOT EXISTS meta (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_comics_rankable ON comics(is_rankable)`,
	`CREATE INDEX IF NOT EXISTS idx_matchups_expires_at ON matchups(expires_at)`,
	`CREATE INDEX IF NOT EXISTS idx_votes_created_at ON votes(created_at)`,
	`CREATE INDEX IF NOT EXISTS idx_votes_session_id ON votes(session_id)`,
	`CREATE INDEX IF NOT EXISTS idx_votes_pair ON votes(left_num, right_num)`,
	`CREATE INDEX IF NOT EXISTS idx_comic_stats_elo ON comic_stats(elo DESC)`,
	`CREATE INDEX IF NOT EXISTS idx_fetch_attempts_next ON fetch_attempts(next_attempt_at)`,
	`INSERT OR IGNORE INTO meta(key, value) VALUES ('schema_version', '1')`,
	`INSERT OR IGNORE INTO meta(key, value) VALUES ('last_fetch_at', '')`,
	`INSERT OR IGNORE INTO meta(key, value) VALUES ('latest_seen_num', '0')`,
}
