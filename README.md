<p align="center">
  <img src="assets/img/logo.png" width="160" alt="GrubDrops">
</p>

<p align="center"><sub><strong>English</strong> · <a href="docs/translations/README.zh-CN.md">简体中文</a> · <a href="docs/translations/README.es.md">Español</a></sub></p>

<h3 align="center">Self-hosted Twitch and Kick drops miner.</h3>

<p align="center">
  <a href="https://github.com/grubdrops/grubdrops/releases"><img alt="Latest release" src="https://img.shields.io/github/v/release/grubdrops/grubdrops?label=release&color=2c2c2c&logo=github"></a>
  <a href="https://github.com/grubdrops/grubdrops/pkgs/container/grubdrops"><img alt="ghcr.io image" src="https://img.shields.io/badge/ghcr.io-grubdrops-2496ED?logo=github"></a>
  <img alt="Twitch" src="https://img.shields.io/badge/Twitch-drops-9146FF?logo=twitch&logoColor=white">
  <img alt="Kick" src="https://img.shields.io/badge/Kick-drops-53FC18?logo=kick&logoColor=black">
  <img alt="License" src="https://img.shields.io/badge/license-AGPL--3.0-blue">
  <a href="https://ko-fi.com/ttik3r"><img alt="Ko-fi" src="https://img.shields.io/badge/Ko--fi-support-FF5E5B?logo=kofi&logoColor=white"></a>
</p>

<p align="center">
  <img src="docs/screenshots/home.png" width="900" alt="GrubDrops Home: what each account is mining and the per-account Up next queue">
</p>

GrubDrops watches Twitch and Kick streams for the games you pick, earns the
watch time and claims the drops, on several accounts at once. It runs as one
Docker container with a web UI and keeps everything in one SQLite file.

## Features

- **Twitch and Kick, many accounts.** Every account mines in parallel, and Home shows them all.
- **Discover.** Every live and upcoming campaign on both platforms. Add a game in one click, or hide it.
- **Game lists.** Put your games in priority order. Make named lists, pick the list each account mines, and skip games per account.
- **Up next.** Each account has its own queue you can reorder, plus Mine next. Drops that can't finish before their campaign ends are skipped.
- **Auto-claim.** Drops are claimed when done, and a daily sweep picks up any left unclaimed. A drop that needs a linked publisher account waits in Needs link until you link it.
- **Channel points.** Each account mines Drops only, Drops + points or Points only. Twitch accounts claim the bonus chest, and the Points page shows balances for Twitch and Kick.
- **Twitch extras.** Follow raids, keep watch streaks, watch a second channel for points, and collect reward codes.
- **Sleep window.** Pause every account each night between two times in your timezone.
- **Alerts and sign-in.** Discord, Telegram, ntfy and JSON webhook notifications, a daily summary, optional OIDC single sign-on and a first-run wizard.
- **Kick daily reward (experimental, off by default).** Kick may ban accounts that automate this, so turn it on at your own risk.

## Quick start

```yaml
# compose.yml
services:
  miner:
    image: ghcr.io/grubdrops/grubdrops:latest
    restart: unless-stopped
    ports: ["8080:8080"]
    environment:
      GRUB_SECURE_COOKIES: "0"   # 1 behind HTTPS
      TZ: Europe/London
    volumes:
      - ./data:/data
      - /var/run/docker.sock:/var/run/docker.sock   # Kick only
```

```bash
mkdir -p data && sudo chown 65532:65532 data
docker compose up -d
```

Open http://localhost:8080 and create the admin login. A wizard then walks you
through adding an account and picking games.

- On first start the miner creates `data/master.key`. It encrypts the stored sessions, so keep it with `miner.db`.
- The container runs as UID 65532, so `./data` must be writable by that user.
- `GRUB_SECURE_COOKIES` must match how you reach the UI: `0` for plain HTTP, `1` for HTTPS. A mismatch causes "Invalid CSRF token".
- The docker socket is only needed for Kick, to start a Chrome sidecar per Kick account. Drop the mount if you only mine Twitch.

Images are built for `amd64` and `arm64`. On arm64 each Kick sidecar needs about 4 GB of RAM.

## Adding accounts

Open **Settings > Accounts**, or use the first-run wizard.

- **Twitch, Android login (recommended).** Sign in to Twitch in the tab GrubDrops opens. You land on a URL like `https://www.twitch.tv/#access_token=XXX&scope=&token_type=bearer`. Paste the whole URL into GrubDrops. Discover needs an Android login to list Twitch campaigns.
- **Twitch, TV code.** Open the link shown and enter the code.
- **Kick.** Export your kick.com cookies in Netscape format with [Get cookies.txt LOCALLY](https://chromewebstore.google.com/detail/get-cookiestxt-locally/cclelndahbckbenkjhflpdbgdldlbecc) (Chrome, Edge, Brave) or [cookies.txt](https://addons.mozilla.org/en-US/firefox/addon/cookies-txt/) (Firefox), then upload or paste the file. Export again when the session expires.

## Configuration

No variable is required. [docs/configuration.md](docs/configuration.md) lists
every variable, keeping the master key outside `./data`, and single sign-on
(OIDC), including SSO only and how to get back in when SSO fails.

## How it works

- **Twitch** runs over direct HTTP with no browser: GraphQL for campaigns and claims, a watch beacon every minute.
- **Kick** finds and claims drops over HTTP. Watch time goes over WebSocket first and falls back to the Chrome sidecar if that stops.
- **Each account** has one runner. It mines the highest-priority drop it can make progress on, claims it, then moves to the next.

## Screenshots

<p align="center">
  <img src="docs/screenshots/discover.png" width="49%" alt="Discover: live Twitch and Kick campaigns grouped by game, with Add and Hide">
  <img src="docs/screenshots/games.png" width="49%" alt="Games: games in priority order, with the Lists rail for named lists and per-account skips">
</p>
<p align="center">
  <img src="docs/screenshots/rewards.png" width="49%" alt="Inventory: drops in progress per account and the Up next queue">
  <img src="docs/screenshots/points.png" width="49%" alt="Points: each account's points mode, Points watch channels and balances">
</p>

## Support

Bugs and ideas go to [GitHub issues](https://github.com/grubdrops/grubdrops/issues).
If GrubDrops saves you time and you want to say thanks, you can tip on
[Ko-fi](https://ko-fi.com/ttik3r). It's optional, and GrubDrops stays free.

## Development

Pull requests go to `next`; see [CONTRIBUTING.md](CONTRIBUTING.md).

```bash
npm --prefix web ci && npm --prefix web run build   # SPA into internal/web/dist
web/scripts/dev-miner.sh                            # miner on a temp DB, prints GRUB_DEV_DIR
GRUB_DEV_DIR=<dir> web/scripts/dev-seed.sh          # admin, sample games and accounts
GRUB_DEV_API=http://127.0.0.1:18080 npm --prefix web run dev
```

## Credits, license and use

Built on what [DevilXD/TwitchDropsMiner](https://github.com/DevilXD/TwitchDropsMiner) and [HyperBeats/KickDropsMiner](https://github.com/HyperBeats/KickDropsMiner) worked out about Twitch and Kick drops.
Released under the [GNU AGPL v3.0](LICENSE). If you change GrubDrops and share it, or run it as a service for others, you must publish your full source under the same license. Versions up to v2.4.0 were MIT ([LICENSE.MIT](LICENSE.MIT)).

Use it on your own accounts and within each platform's terms, at your own risk.

<sub>See the <a href="docs/CHANGELOG.md">changelog</a> and <a href="docs/DESIGN.md">design notes</a>.</sub>
