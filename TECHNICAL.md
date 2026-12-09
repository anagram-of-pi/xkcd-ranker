# How xkcd-ranker works

xkcd-ranker is a small Go service and a static website. Visitors get two random-ish
comics and pick one. The vote is stored in SQLite, and the server keeps enough raw data
to calculate several rankings later. Images are hotlinked from xkcd, not mirrored.

## Stack

- Go for the web server, fetch job, database code, and stats.
- SQLite for storage, with WAL mode and foreign keys.
- Vanilla HTML, CSS, and JavaScript in `web/`.
- Caddy serves the static files and proxies `/api/*` to the Go process.
- systemd runs the web service, the periodic fetch, and the daily backup.
- No Docker, no Python, no frontend build step.

## What a vote does

1. The browser calls `GET /api/pair`.
2. The server picks two rankable comics with the fewest impressions, randomizes the
   left/right order, records a one-time matchup, increments impressions, and returns the
   pair plus a matchup ID.
3. The browser calls `POST /api/vote` with the matchup ID and the winning comic number.
4. The server checks the session, matchup expiry, side, rate limits, and Origin.
5. It writes the vote, updates wins/losses and Elo, deletes the pending matchup, and
   returns the result.
6. The browser loads a new pair.

Every matchup is recorded when served, but only votes are kept forever. Expired unvoted
matchups are deleted hourly.

## Database

Tables:

- `comics`: metadata for every comic, including whether it is rankable.
- `matchups`: pending served pairs, with an expiry and session.
- `votes`: permanent vote records with left, right, winner, session, and IP hash.
- `comic_stats`: cached impressions, wins, losses, and Elo.
- `sessions`: anonymous session IDs and vote counts.
- `fetch_attempts`: retry/backoff state for failed comics.
- `meta`: last fetch time and latest comic number.

Win rate is wins divided by decided matchups. Impressions are stored separately so a
comic that was shown but not voted on is not treated as a loss.

## Comic fetching

The fetch job uses `https://xkcd.com/info.0.json` and
`https://xkcd.com/{num}/info.0.json`. It does not scrape HTML or use RSS.

Each run:

1. Fetches the latest comic.
2. Scans numbers from 1 to latest.
3. Fetches any missing numbers that are due.
4. Continues after individual errors.
5. Schedules retries with increasing delays.
6. Marks permanently dead comics and retries them rarely, so a long outage is eventually
   recovered.

The systemd timer runs every 6 hours and catches up after downtime. The full scan means a
failed comic in the middle is not missed forever.

Interactive comics and the 404 comic are stored but marked unrankable. The check is:
missing image, image URL ending in `/`, non-empty `extra_parts`, or comic number 404.

## Frontend

The UI is plain HTML, CSS, and JavaScript in `web/`, with no build step.

- `/` is the home page.
- `/vote/` fetches pairs and submits votes.
- `/leaderboard/` fetches the top 100 ranked comics and renders them with
  `web/js/leaderboard.js`.
- Shared styling is in `web/css/style.css`; the theme toggle is in `web/js/ui.js`.
- DM Sans is used only for the site title; Nunito is used everywhere else.
- Dark mode is the default. The light-mode preference is stored in `localStorage`.
- SEO and PWA files are `robots.txt`, `sitemap.xml`, `site.webmanifest`, `og.png`, and the
  favicon files. Keep the web manifest served as `application/manifest+json`.

The vote page preloads both comic images, covers pair changes with an opaque fading
overlay, and shows a retryable error panel instead of leaving the user faded out. The
leaderboard highlights the top three comics and includes empty, loading, and retryable
error states. Cross-document view transitions are used where supported and disabled by
reduced-motion preferences.

## Local development

```sh
cp config.example.json config.json
make dev
```

Open `http://localhost:8090`. The Go process serves `web/` in development. To load comic
metadata locally:

```sh
make fetch
```

Run tests with `make test`.

## Configuration

The config file is JSON. The repo example is `config.example.json`. Production uses
`/etc/xkcd-ranker/config.json`.

The main settings are the listen address, database path, web directory, public URL,
cookie security, IP hash secret, rate limits, CORS origins, Elo K factor, log paths, and
fetch retry timing.

After editing production config:

```sh
sudo systemctl restart xkcd-ranker
```

The fetch job reads the same config on its next run.

## API

Public read-only:

- `GET /api/leaderboard?method=elo|winrate&limit=100&offset=0&min_games=0`
- `GET /api/comics/{num}`
- `GET /api/matrix?limit=50`
- `GET /api/stats`
- `GET /healthz`

Gameplay:

- `GET /api/pair`
- `POST /api/vote` with `{"matchup_id":"...","winner_num":123}`

The public GET endpoints allow cross-origin reads. They never expose session IDs or IP
hashes. Votes require a same-site session and are rate limited.

## Privacy

Raw IP addresses are never stored or logged. The server stores
`HMAC-SHA256(ip, ip_hash_secret)` so pseudonymous visitor patterns can be analyzed offline.
Session IDs are random and separate from the IP hash. Neither value is public.

## Logs

- Normal logs: structured JSON to stdout, captured by journald.
- Critical logs: WARN and ERROR also go to `/var/log/xkcd-ranker/critical.log`, rotated
  weekly and kept for 12 weeks.
- Caddy access logs go to the Caddy journal.

Useful commands:

```sh
journalctl -u xkcd-ranker -f
journalctl -u xkcd-fetch -f
journalctl -u caddy -f
```

## Deploying

Build on your Mac, copy to the server, install:

```sh
make deploy HOST=user@server
```

The server is `x86_64`, so `ARCH` defaults to `amd64`. Use `ARCH=arm64` only for an ARM
host.

The install script creates the `xkcd` user, installs the binary and web files, creates
`/etc/xkcd-ranker/config.json` with a random secret, installs systemd units, enables and
restarts the web service, and enables the fetch and backup timers. Daily backups go to
`/var/lib/xkcd-ranker`; files older than 30 days are removed.

The hosting dashboard forwards the domain to port `8082`. Add the block from
`deploy/Caddyfile.example` to the existing Caddyfile. It caches CSS, JS, and fonts and
sets the correct MIME type for `site.webmanifest`. Validate and reload:

```sh
caddy validate --config /etc/caddy/Caddyfile
sudo systemctl reload caddy
```

Run the first archive fetch and watch it:

```sh
sudo systemctl start --no-block xkcd-fetch.service
journalctl -u xkcd-fetch -f
```

## Licensing

Comics come from xkcd and are licensed CC BY-NC 2.5. The site hotlinks them and must keep
a visible link back to xkcd. The site must stay non-commercial.

## AI involvement

The site owner wrote the public README and public AI disclosure, set the visual direction,
provided the UI copy and reference concepts, and owns final approval. The Go backend, fetch
job, deployment files, production frontend, leaderboard data UI, SEO assets, and these
technical notes were AI-generated under the site owner's direction and detailed UI spec.
