# Configuration

<sub><strong>English</strong> · <a href="translations/configuration.zh-CN.md">简体中文</a> · <a href="translations/configuration.es.md">Español</a></sub>

No variable is required. Every variable is also listed in
[`deploy/docker-compose.yml`](../deploy/docker-compose.yml).

| Var | Default | Purpose |
|-----|---------|---------|
| `GRUB_MASTER_KEY` | `master.key` next to the DB | age key that encrypts stored sessions; generated on first start when unset |
| `GRUB_HTTP_ADDR` | `0.0.0.0:8080` | Listen address |
| `GRUB_DB_PATH` | `/data/miner.db` | SQLite file |
| `GRUB_SECURE_COOKIES` | `0` | `1` when served over HTTPS |
| `GRUB_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `GRUB_DISCORD_WEBHOOK` | none | Discord webhook, used when none is saved in Settings |
| `GRUB_TELEGRAM_BOT_TOKEN` | none | Telegram bot token, used when none is saved in Settings |
| `GRUB_TELEGRAM_CHAT_ID` | none | Telegram chat ID, used when none is saved in Settings |
| `GRUB_UPDATE_CHECK` | on | `0` turns off the GitHub release check |
| `GRUB_UPDATE_INTERVAL` | `1h` | How often the release check runs |
| `GRUB_AUTHCHECK_INTERVAL` | `1h` | How often every account's login is checked |
| `GRUB_CANARY_INTERVAL` | Settings value | Overrides the accrual canary interval set in Settings |
| `GRUB_LOG_RING` | `1000` | Recent log lines kept in memory |
| `GRUB_KICK_SIDECAR_IMAGE` | `ghcr.io/grubdrops/grubdrops-browser:latest` | Kick sidecar image |
| `GRUB_KICK_SIDECAR_NETWORK` | auto-detected | Docker network for Kick sidecars |
| `GRUB_KICK_SIDECAR_TEMPLATE` | `grubdrops-browser-{slug}` | Kick sidecar container name; `{slug}` is the Kick username |
| `GRUB_KICK_SIDECAR_PORT` | `9090` | gRPC port inside each Kick sidecar |
| `GRUB_BROWSER_URL` | none | Always-on browser sidecar (`host:port`) for login and display |
| `GRUB_BROWSER_URLS` | none | Comma-separated sidecar pool; Kick accounts are spread across it |
| `GRUB_TWITCH_BROWSER` | off | `1` mines Twitch through the browser sidecar instead of direct HTTP. Needs `GRUB_BROWSER_URL` |
| `GRUB_AUTH_BYPASS_LOCAL` | off | `1` skips login for requests from loopback |
| `GRUB_AUTHBYPASS` | off | `1` turns off all login. Use only on a network you trust |

Durations use Go syntax: `90s`, `30m`, `6h`.

## Master key

On first start the miner creates `master.key` next to `miner.db` and reuses it
after that. It encrypts the stored sessions, so back it up with the database.
To keep the key outside `./data`, set `GRUB_MASTER_KEY` to the output of
`docker run --rm ghcr.io/grubdrops/grubdrops:latest keygen`. The variable wins
over the file.

## JSON webhook

Settings, Notifications, JSON webhook posts each event to your URL as JSON:

```json
{
  "event": "claim",
  "alert": false,
  "title": "Tempered AK47",
  "message": "Rust · Twitch\nAccount: main\nClaimed 120/120 min",
  "time": "2026-12-22T18:04:05Z",
  "data": { "platform": "twitch", "game": "Rust", "drop": "Tempered AK47", "cur_min": 120, "req_min": 120 }
}
```

- `event` is `claim`, `progress`, `auth`, `error`, `canary`, `summary`, `reward_code` or `test`.
- `alert` is true for a problem to act on.
- `data` holds the event's own fields, so they differ per event. A `reward_code` event carries the code itself.

Any 2xx answer counts as delivered. Redirects are not followed and failed posts
are not retried.

## Single sign-on (OIDC)

SSO turns on when the first four variables are set. Password login still works
unless you turn it off (see [SSO only](#sso-only)).

| Var | Required | Purpose |
|-----|----------|---------|
| `GRUB_OIDC_ISSUER` | yes | Issuer URL |
| `GRUB_OIDC_CLIENT_ID` | yes | Client ID |
| `GRUB_OIDC_CLIENT_SECRET` | yes | Client secret |
| `GRUB_OIDC_REDIRECT_URL` | yes | `https://<host>/auth/oidc/callback` |
| `GRUB_OIDC_PROVIDER_NAME` | no | Button label, default `SSO` |
| `GRUB_OIDC_ALLOWED_EMAILS` | no | Comma-separated email allowlist |
| `GRUB_OIDC_ALLOWED_GROUPS` | no | Required groups on the `groups` claim |

> [!WARNING]
> With no allowlist, anyone your identity provider signs in becomes an admin.

### SSO only

The admin password still works next to SSO. To make SSO the only way in, turn
off **Password sign-in** under Settings, Authentication. The switch shows only
while SSO is configured. Settings, Authentication, Set up walks you through the
setup. Password sign-in comes back on its own whenever SSO is not configured,
including when the identity provider can't be reached at startup.

If SSO is configured but you can't sign in with it, turn password sign-in back
on from the Docker host. Either way works.

Delete the setting's row in `miner.db` (key `settings:password_login_disabled`):

```bash
docker compose stop miner
sudo sqlite3 data/miner.db "DELETE FROM kv WHERE key = 'settings:password_login_disabled';"
docker compose start miner
```

Or start the miner with `GRUB_AUTH_BYPASS_LOCAL=1` and call the settings API
from the host. Use the published port, not a reverse proxy: requests that
carry `X-Forwarded-For` are not let through. The API needs the CSRF cookie and
the matching `X-CSRF-Token` header:

```bash
TOKEN=$(curl -s -c grub.cookies http://localhost:8080/api/session \
  | sed -n 's/.*"csrf_token":"\([^"]*\)".*/\1/p')
curl -s -b grub.cookies -X PUT http://localhost:8080/api/settings \
  -H "X-CSRF-Token: $TOKEN" -H "Content-Type: application/json" \
  -d '{"password_login_disabled":false}'
```

Remove `GRUB_AUTH_BYPASS_LOCAL` again afterwards.
