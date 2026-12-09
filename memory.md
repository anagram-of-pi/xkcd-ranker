# xkcd-ranker working memory

Last updated: 2026-12-05

This file is the internal source of truth for the project. It is not the public README.
Keep it accurate when decisions change. The site owner has final say on product and
user-facing decisions.

## What this is

A small public website where visitors are shown two xkcd comics at a time and pick one.
Every vote is stored so multiple ranking methods can be calculated later. The site also
exposes public read-only stats so other people can build their own dashboards.

The hosted domain is `xkcd-voting.anagram-of-pi.hackclub.app`.

## Decisions already made

- Backend language: Go.
- Preprocessing language: Go, in the same binary as the web server.
- Binary shape: one Go binary with subcommands `serve`, `fetch`, `stats`, `migrate`,
  `backup`, and `version`.
- Database: SQLite, WAL mode, foreign keys on, busy timeout set. No Postgres for now.
- SQLite driver: `modernc.org/sqlite` so the binary can be cross-compiled with
  `CGO_ENABLED=0` and run without a C compiler.
- Images: hotlink `imgs.xkcd.com`. Do not mirror the archive unless it becomes necessary.
  xkcd's license explicitly allows hotlinking with attribution.
- Comic metadata source: the xkcd JSON API, not RSS and not HTML scraping.
- No Docker. Deployment is a static binary plus systemd units plus Caddy.
- Static files: Caddy serves `web/` in production. The Go server can also serve `web/`
  locally for live testing.
- Bot protection: session cookie, per-IP and per-session rate limits, one-time matchup
  IDs, Origin checking, and request body limits. No Cloudflare or Turnstile for now.
- Public stats API: yes, read-only public GET access with CORS allowed for reads.
  Never expose IP hashes or session IDs in the public API.
- Ranking data: store all matchups and votes so win rate, win-loss matrix, Elo,
  Bradley-Terry, or other methods can be computed later.
- IP privacy: do not store raw IP addresses. Store an HMAC-SHA256 hash of the IP with a
  server-side secret, plus the random session ID. This is intentional and approved by the
  site owner for offline analysis such as grouping tastes by pseudonymous visitor.
  Never log raw IPs, hashes, or session IDs.
- Logs: structured JSON to stdout/journald. Also write WARN and ERROR events to a separate
  critical log file with a longer retention period than normal logs. No sensitive data.
- AI use: the site owner wants this disclosed clearly. See the attribution section.

## Site owner preferences and constraints

- The site owner owns the public README, public AI disclosure, visual direction, UI copy,
  and final approval.
- The site owner supplied a detailed visual spec and reference screenshots. AI implemented
  the production HTML/CSS/JS from that spec; the owner will review and edit.
- The site owner wants a basic HTML/CSS/JS structure and easy local live testing.
- The leaderboard shows the top 100 ranked comics from real votes, ordered by Elo. It must
  not show placeholder rows or invented rankings.
- The site owner does not want to learn Docker for this project.
- The site owner has limited Linux administration experience. Give exact commands and
  explain what they do. Prefer systemd and Caddy over custom process managers.
- The site owner has a Caddy instance already serving other small sites. Provide a separate
  site block; do not overwrite the existing Caddyfile.
- The site owner can request more server resources if needed, but the current VPS has
  2 cores and 2048 MB RAM. That is plenty.
- Server: Ubuntu 25.04, `x86_64` confirmed with `uname -m`. Deploy the `amd64` build.
  The build system still supports both `linux/amd64` and `linux/arm64`.
- Build happens locally on macOS and is copied to the server over SSH.
- The site should be resilient to expected failures: xkcd API errors, network timeouts,
  malformed responses, DB lock contention, bad requests, and process crashes.
- A single comic failure must not stop the whole fetch run. A single request failure must
  not crash the web process.
- Following xkcd's posting schedule is not required. Freshness within 6-12 hours is fine.
- Settings must be easy to change. Use a JSON config file and document that the service
  needs a restart after edits. A SIGHUP reload can be added later if useful.
- Equal exposure matters: every rankable comic should appear roughly equally often.
- The site owner wants to know which comics are confusing, so include a link to the
  corresponding Explain xkcd page.

## Architecture

### Web process

`xkcd-ranker serve` runs an HTTP server on localhost. In production Caddy proxies
`/api/*` to it and serves the static `web/` directory directly. In local development the
Go process can serve the static files too, so `make dev` is enough.

Expected behavior:

- Read config at startup.
- Open SQLite and run idempotent migrations.
- Set HTTP server timeouts.
- Recover panics per request and return a JSON 500.
- Graceful shutdown on SIGINT/SIGTERM.
- Log startup, shutdown, request errors, and important events.
- Expose `/healthz` for DB status and last successful fetch time.

### Fetch process

`xkcd-ranker fetch` is a one-shot job run by a systemd timer. It is not a long-running
daemon.

Fetch loop:

1. GET `https://xkcd.com/info.0.json`.
2. Determine the latest comic number.
3. Load the set of numbers already recorded in `comics`.
4. For every number from 1 to latest that is not recorded, decide whether to fetch it now
   based on its retry state.
5. Fetch each eligible number from `https://xkcd.com/{num}/info.0.json` with a short delay.
6. Upsert successes.
7. On HTTP 404, record the number as seen but not rankable.
8. On network or server failure, record an attempt and schedule the next try.
9. Continue past individual failures. Log everything useful.
10. Update `meta.last_fetch_at` and `meta.latest_seen_num`.

This full gap scan is important. Fetching only from `max(num)+1` would permanently miss a
comic that failed in the middle. Scanning 1..latest is trivial at this size.

### Interactive comic detection

Skip and mark as unrankable when any of these is true:

- `num == 404`.
- `img` is empty or ends with `/`.
- `extra_parts` is present and has any non-empty value.
- A manual skip list entry exists.

Keep skipped comics in the database with a reason. Do not delete them; they count as seen
so the fetch loop does not retry forever.

### Retry and slow give-up policy

Store fetch attempts per comic number. Suggested defaults:

- Retry normal failures on the next run, then after 6h, 12h, 24h, 3d, 7d, 14d, and 30d.
- After the configured attempt limit, mark the comic `dead`.
- A dead comic is still retried rarely, for example every 30 days, so a long outage is
  eventually recovered. This is better than never trying again.
- A success clears the retry state.
- A 404 is a permanent skip, not a network failure.
- Do not let a backlog of failures cause every comic to be retried every run.

All of these values should live in the JSON config.

### Fetch trigger

Systemd timer, every 6 hours by default, with `Persistent=true` so a missed run happens
after reboot. Add a randomized delay so runs are not exactly on the hour. Use a lock file
so two runs cannot overlap. The site owner explicitly said 15-30 minutes is unnecessary.

## Data model

SQLite tables:

- `comics`: `num` primary key, `title`, `safe_title`, `alt`, `img_url`, `comic_url`,
  `explain_url`, `published_on`, `is_rankable`, `skip_reason`, `fetched_at`.
- `matchups`: `id` random hex primary key, `left_num`, `right_num`, `session_id`,
  `created_at`, `expires_at`. A matchup row is created every time a pair is served.
- `votes`: `matchup_id` primary key, `left_num`, `right_num`, `winner_num`, `session_id`,
  `created_at`, `ip_hash`. One vote per served matchup. Votes are kept forever.
- `comic_stats`: `num` primary key, `impressions`, `wins`, `losses`, `elo`, `updated_at`.
- `sessions`: `id` primary key, `created_at`, `last_seen`, `vote_count`.
- `fetch_attempts`: `num` primary key, `attempts`, `next_attempt_at`, `status`,
  `last_error`, `last_attempt_at`.
- `meta`: `key` primary key, `value`.

Notes:

- `impressions` increments when a pair is served. `wins`/`losses` increment when a vote
  happens. Win rate is wins divided by decided matchups, not wins divided by impressions.
- Store `left_num` and `right_num` so side bias can be analyzed later.
- Randomize the left/right order when serving a pair.
- Public stats must never expose `session_id` or `ip_hash`.

## Pair selection and exposure

Use least-shown sampling: select from the comics with the lowest `impressions`, with
randomness to break ties. This gives every comic coverage much faster than pure uniform
random when there are thousands of comics and modest traffic.

Do not optimize only for ranking information yet. Equal exposure is the current priority.

## Ranking

Raw votes are the source of truth. Possible calculations:

- Win count and win rate.
- Sparse win-loss matrix / dominance table.
- Elo, updated incrementally and/or recomputed chronologically.
- Bradley-Terry, recomputed in batch from all votes.
- Future methods if they become interesting.

Important interpretation notes:

- Raw win rate is biased by opponent strength. It is still useful and easy to understand.
- Elo is order-dependent because it updates sequentially.
- Bradley-Terry is order-independent and handles opponent strength better than raw win rate.
- Always show games played next to a rating so small samples are obvious.
- A comic with zero decided matchups should be shown as unranked, not as a zero rating.

The first implementation may ship with Elo, win rate, and the matrix. Bradley-Terry can be
added later from the stored votes without a data migration.

## HTTP API

Public read-only endpoints:

- `GET /api/pair` returns two comics, a matchup ID, and an expiry.
- `POST /api/vote` accepts `{ "matchup_id": "...", "winner_num": 123 }`.
- `GET /api/leaderboard?method=elo|winrate&limit=100&offset=0`.
- `GET /api/comics/{num}` returns one comic and its stats.
- `GET /api/matrix?limit=50` returns top head-to-head pairs.
- `GET /api/stats` returns totals, last fetch, and top lists.
- `GET /healthz` returns service and database health.

Behavior:

- `GET /api/pair` creates a session if needed, chooses two rankable comics, creates a
  one-time matchup row, increments impressions, and returns the pair.
- `POST /api/vote` validates the session, matchup, expiry, and side, then writes the vote,
  updates Elo and counters, and deletes the pending matchup in one transaction.
- Votes are idempotent from the UI's perspective: the UI ignores a duplicate-click error.
- API errors are machine-readable JSON. The site owner owns user-facing error copy.
- Public GET API supports CORS. Writes are same-origin and checked with an Origin check.
- Never expose session IDs or IP hashes through the API.

## Frontend contract

The production frontend lives in `web/`. It uses no framework and no build step.

- `/` is the home page.
- `/vote/` loads two comics and handles voting; `web/js/app.js`.
- `/leaderboard/` loads the top 100 ranked comics from `/api/leaderboard`; `web/js/leaderboard.js`.
- Shared theme toggle lives in `web/js/ui.js`.
- Shared fonts are in `web/fonts/`; DM Sans is only for the `xkcd ranker` title, Nunito for
  everything else.
- SEO and PWA files are `robots.txt`, `sitemap.xml`, `site.webmanifest`, `og.png`, and the
  favicon set.

Matchup page IDs use the `comic-left-*` and `comic-right-*` pattern. The API includes
`explain_url`, which is `https://www.explainxkcd.com/wiki/index.php/{num}`.

The public UI must include attribution to xkcd and a link to the license. xkcd is
CC BY-NC 2.5. The site must remain non-commercial.

## Bot protection and privacy

- Session cookie: random 128-bit ID, HttpOnly, SameSite=Lax, Secure in production.
- Rate limits: per IP and per session, separately for pair requests and votes.
- One-time matchup IDs: unguessable, expire after a short time, one vote each.
- Origin check on writes.
- Request body size limit.
- CORS only for read-only public endpoints.
- No raw IP addresses in the database or logs.
- Store `HMAC-SHA256(ip, secret)` only, for offline grouping and abuse analysis.
- Never log the hash, session ID, or cookie.
- If spam becomes a real problem, add Cloudflare Turnstile later. No Cloudflare for now.

## Logging

- App logs are structured JSON on stdout, captured by journald.
- Also write WARN and ERROR to `/var/log/xkcd-ranker/critical.log` with a longer rotation
  period than normal logs. Create the directory and logrotate config during install.
- Normal journald retention can be short, for example 7 days or 200 MB.
- Critical file retention can be longer, for example 90 days or 50 MB.
- Caddy access logs should be enabled for the site.
- Log request ID, method, path, status, latency, and error. Do not log cookies, raw IPs,
  IP hashes, sessions, or request bodies.
- Fetch logs should include run ID, latest number, fetched count, skipped count, failed
  count, retry scheduled count, and duration.

## Configuration

Use a JSON config file, for example `/etc/xkcd-ranker/config.json`. The path is passed with
`-config` or the `XKCD_CONFIG` environment variable. Example config lives in the repo.

Editable settings should include:

- listen address
- database path
- web directory
- public base URL
- cookie secure flag
- IP hash secret
- session lifetime
- matchup expiry
- rate limits
- pair request limits
- CORS allowed origins for public GETs
- fetch request delay, timeout, retries, attempt cap, backoff schedule, dead retry delay
- Elo K factor
- log level
- critical log path and level
- trusted proxy flag (Caddy is local, so read forwarded headers only when enabled)

Changing config requires a systemd restart. Do not require a rebuild.

## Deployment

Current server details:

- Ubuntu 25.04.
- 2 cores, 2048 MB RAM.
- Existing Caddy instance serving other tiny sites on ports 8080, 8081, and 9001.
- The domain is `xkcd-voting.anagram-of-pi.hackclub.app`.
- The hosting dashboard forwards the domain to port `8082`, confirmed by the owner.
  Caddy listens on `:8082`; the Go app runs on `127.0.0.1:8090`.
- Server architecture is `x86_64`. Build `linux/amd64` by default; keep `linux/arm64`
  support in the Makefile.

Deployment shape:

- Cross-compile on macOS with `CGO_ENABLED=0`.
- Copy the binary, `web/`, and deploy files over SSH.
- `deploy/install.sh` creates the `xkcd` system user, installs directories, installs
  systemd units, creates the config if missing, generates the IP hash secret, initializes
  the database, enables and restarts the web service, and enables the fetch and backup
  timers.
- Caddy gets a separate site block. Do not overwrite existing sites. Validate and reload.
- Back up the SQLite database daily with `VACUUM INTO`. Keep 30 days of local backups
  in `/var/lib/xkcd-ranker`; the backup unit prunes older files. Ideally copy one
  off-server occasionally.

## AI attribution ledger

The site owner wants this accurate and public. Do not overclaim or underclaim.

Human-made:

- Project idea, product decisions, and final approval of important choices.
- Public README and public AI disclosure.
- UI visual direction, layout spec, copy, and reference concepts.
- Review and editing of AI-generated UI and JS.
- Server decisions and final deployment choices.

AI-generated or AI-assisted:

- Planning and architecture discussion.
- Go backend, database schema, fetch job, stats calculations.
- Deployment scripts, systemd units, Caddy example.
- Production frontend HTML/CSS/JS, leaderboard data UI, SEO files, favicon/OG assets,
  and font integration, implemented from the owner's detailed visual spec.
- Internal `memory.md`, `TECHNICAL.md`, and the human task checklist.

Rules:

- Do not write the public README or public AI disclosure for the owner.
- Use the owner's UI copy and written visual spec; do not invent product copy.
- Keep API errors machine-readable; friendly UI messages can be edited by the owner.
- Mark AI-assisted commits with an `Assisted-by:` trailer when appropriate.
- Update this ledger when the split changes.

## Verification (2026-12-06)

- `go test ./...`, `go vet ./...`, and `go test -race ./...` pass.
- Both `linux/amd64` and `linux/arm64` static builds succeed.
- Local end-to-end test fetched five real comics, served a pair, voted, and returned
  stats/leaderboard data correctly.
- Local smoke test confirmed static files, `/healthz`, and the expected 503 pair response
  when the database has fewer than two rankable comics.
- The current `dist/xkcd-ranker` is the amd64 build; `make deploy` rebuilds it.
- `HUMAN-TASKS.md` is now an ordered launch runbook with local commands, explanation of
  `make deploy`, Caddy validation, first fetch, verification, and a separate later/blocked
  section.
- The installer now restarts `xkcd-ranker.service` after installing a new binary, so
  redeploys actually run the new build.
- The Caddy site block is live, the domain is healthy, and the archive fetch completed:
  3,307 rankable comics, latest 3,333.
- The production frontend was implemented from the owner's visual spec, deployed, and
  checked against the live domain. HTML, CSS, and JS validation pass; browser checks cover
  desktop, mobile, 320px, light theme, waiting state, vote submission, and initial/vote
  error states using a mock API. A live read-only check confirmed fonts, real xkcd images,
  API pairing, no console errors, and no horizontal overflow. Axe found no WCAG 2.1/2.2 A
  or AA violations on home, vote, or leaderboard in either theme, including mobile vote;
  keyboard focus is visible, internal links return 200, and manifest icons and the OG image
  have the declared dimensions.
- The leaderboard loads 100 real ranked comics, highlights the top three, includes a home
  link and retryable/empty states, and has no overflow at 1440, 390, or 320 pixels. The
  live post-deploy check confirmed the real leaderboard API, images, theme toggle, focus
  order, and zero console errors.
- The HOME and theme controls share the same corner insets on vote and leaderboard pages.
  The waiting overlay is fully opaque in both themes. Vote explain links were given
  accessible names that include their visible text.
- Caddy now caches `/fonts/*` and serves `/site.webmanifest` as
  `application/manifest+json`.

## Open items

- Have the owner review the UI against the reference screenshots.
- Refine the public README and AI disclosure before publishing.
- Later: Bradley-Terry if it proves more interesting than Elo.
- Later: optional Turnstile if abuse appears.
- Later: optional local image cache if hotlinking becomes unreliable.

## Non-goals for now

- No user accounts.
- No Docker.
- No Postgres.
- No Cloudflare dependency.
- No real-time fetch requirement.
- No framework or frontend build step.
- No public exposure of pseudonymous visitor data.
