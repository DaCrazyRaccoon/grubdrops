# AGENTS.md

Guidance for AI coding agents working in this repo. GrubDrops is a self-hosted
Twitch + Kick drops miner: a single Go daemon serving a JSON + SSE API and an
embedded SvelteKit SPA, a SQLite store, and on-demand Chrome sidecars for Kick
playback.

## Git worktrees

Create linked worktrees under `.worktrees/` in the main GrubDrops checkout.
Keep `~/Projects/` for primary project checkouts.

## Build, test, format

```bash
go build ./...        # build everything
go test ./...         # run all unit tests — keep green before pushing
gofmt -w .            # CI has a gofmt gate that fails fast; always format Go
docker build -f deploy/Dockerfile.miner .   # build the miner image
```

- The CI gofmt gate fails the build if any Go file is unformatted. Run `gofmt -w`
  before every push.
- Always `go build ./...` **and** `go test ./...` after edits, including changes
  authored by others before you build on them. Don't assume a branch compiles.
- **CodeQL code scanning** (GitHub default setup, no workflow file) runs on every
  push to `next`. Keep it at zero open alerts. When embedding outside-controlled
  data — game names, drop titles, channel names — into a chromedp `Evaluate`
  script, **base64-encode it and decode in-script** (`jsB64JSON` +
  `TextDecoder`); never concatenate raw/JSON values into the eval literal.

## Run locally

```bash
mkdir -p data
GRUB_MASTER_KEY=$(go run ./cmd/miner keygen) \
  GRUB_DB_PATH=./data/miner.db GRUB_SECURE_COOKIES=0 \
  go run ./cmd/miner
```

Build the SPA into `internal/web/dist` (Go serves a 503 "UI not built" page
without it):

```bash
npm --prefix web ci && npm --prefix web run build
```

UI dev loop (Vite proxies `/api` and `/auth` to the miner):

```bash
web/scripts/dev-miner.sh          # temp DB miner on :18080, prints GRUB_DEV_DIR
GRUB_DEV_DIR=<dir> web/scripts/dev-seed.sh   # admin plus sample games and accounts
GRUB_DEV_API=http://127.0.0.1:18080 npm --prefix web run dev
```

Create the admin with `POST /api/setup` (CSRF token from `GET /api/session`)
when not seeding. No env var is required (an unset `GRUB_MASTER_KEY` is
generated into `master.key` next to the DB); see the README
"Configuration" table for the rest (`GRUB_*` prefix).

## Layout

```
cmd/miner               main daemon
cmd/browser-sidecar     chromedp sidecar binary (Kick IVS playback) — core, not dead code
internal/platform/...   per-platform backends (twitch, kick)
internal/plan           pure planner: picks what each account mines next
internal/runner         per-account runner (watch, mine, claim) and the pool
internal/collect        runner hooks into the store (claims, minutes, scans)
internal/summary        daily watch summary at local midnight
internal/dockerctl      on-demand sidecar start/stop over the docker socket
internal/api            JSON API + SSE (`/api/events`) for the SPA
internal/web            embedded SPA build in dist/ (go:embed)
internal/store          SQLite (sqlc + goose), age-encrypted sessions
internal/i18n           locale JSON: Go-sent strings and the Svelte UI
web/                    SvelteKit SPA source (pages in src/routes, components in src/lib)
proto/                  buf config + gRPC defs for the sidecar — core, not dead code
```

## Architecture constraints (do not violate)

- **The browser sidecar stack is core, not dead code.** Do not delete
  `cmd/browser-sidecar`, `internal/auth/browser`, `internal/dockerctl`, `proto/`
  + buf config, or the Twitch `BrowserBackend`. Kick watch-time (IVS playback
  credit) depends on the on-demand chromedp sidecars. Cleanup passes have
  wrongly flagged these as removable — leave them.
- **UI is a SvelteKit static SPA embedded in the Go binary; the Go side serves
  JSON + SSE.**

## Platform gotchas

- **Twitch = Android device-code OAuth over direct HTTP.** Never send a
  `Client-Integrity` header — adding it is a self-inflicted integrity wall. Do
  not re-implement logged-out catalog scraping; `/drops/campaigns` while logged
  out is just a login wall.
- **Twitch credit beacon is gated by `runner.DefaultTick`** (1 minute credited
  per beacon), so anything above 60s under-credits. Keep it at 60s. Kick is
  immune.
- **Kick detection/claims** ride a Chrome-TLS-fingerprinted HTTP client (`utls`)
  with no browser; **watch-time** needs the Chrome sidecar (real IVS playback).

## sqlc

- **Never put `?` or parentheses in a `queries/*.sql` comment.** It corrupts
  placeholder rewriting for later queries, producing a cryptic SQL syntax error.

## Internationalization

- Go strings go through `internal/i18n` (`i18n.T(lang, key)`); the Svelte UI
  reads the same files through `t()`/`tn()`. Add every key to **all** files in
  `internal/i18n/locales/` (`TestLocaleParity`; `npm --prefix web run check`
  fails on unused or unequal keys).
- Tag every new user-facing feature (nav link, setting, panel) with
  `<NewPill since="X.Y" />` (the minor that ships it). It shows on that minor
  only, flags "new, may be rough", and drops on the next minor by itself.
- GUI text is lean and minimal: run the humanizer skill on it, then cut to the
  shortest wording that says what happens ("Mining: War Thunder").
- Help text under inputs uses `$lib/components/Hint.svelte`: one short line plus
  optional platform-tagged examples that fill the field. No toggles or paragraphs.

## Branches and releasing

`next` is the default branch: every PR and day-to-day commit lands there.
`master` is the latest release and moves only when one ships. Merge
contributor PRs through GitHub (squash) so they show Merged; push small
fit-ups to their branch first. Full model: [CONTRIBUTING.md](CONTRIBUTING.md).

1. **Log every change to `docs/CHANGELOG.md`** under `## [Unreleased]`
   (Added / Changed / Fixed / Removed) as you commit, no matter how small.
2. **Verify before cutting a version.** Live drops are rarely available, so:
   - **Default gate:** green build + unit tests + a green Kick WS transport
     canary (Heartbeat Health Checker). Enough for changes that do **not**
     touch accrual/claim logic (UI, settings, watcher lifecycle, discovery,
     plumbing); cover the fix with a unit test.
   - **Accrual/claim changes** (Twitch beacon, Kick WS/IVS watch path, claim
     flow): confirm against a **live drop** on the platform touched before
     tagging. With none available, hold the tag; never tag them on unit tests.
3. **Cut it:** on `next`, move `[Unreleased]` to the new version, fast-forward
   `master` to that commit, push the `v*` tag on it (this builds the ghcr
   images), and write the notes in the GitHub **Releases** tab: a curated
   subset of `[Unreleased]` ([format](docs/release-notes.md)).
4. **Hotfix:** branch `hotfix/X.Y.Z` from the latest tag, PR it into
   `master`, tag the merge, then PR `master` into `next` (merge commit).

A broken miner must never ship under a version tag.
