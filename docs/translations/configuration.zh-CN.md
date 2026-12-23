# 配置

<sub><a href="../configuration.md">English</a> · <strong>简体中文</strong> · <a href="configuration.es.md">Español</a></sub>

没有必需的变量。全部变量也列在
[`deploy/docker-compose.yml`](../../deploy/docker-compose.yml) 中。

| 变量 | 默认值 | 用途 |
|-----|---------|---------|
| `GRUB_MASTER_KEY` | 数据库旁的 `master.key` | 加密已保存会话的 age 密钥；未设置时首次启动自动生成 |
| `GRUB_HTTP_ADDR` | `0.0.0.0:8080` | 监听地址 |
| `GRUB_DB_PATH` | `/data/miner.db` | SQLite 文件 |
| `GRUB_SECURE_COOKIES` | `0` | 通过 HTTPS 提供时设为 `1` |
| `GRUB_LOG_LEVEL` | `info` | `debug`、`info`、`warn`、`error` |
| `GRUB_DISCORD_WEBHOOK` | 无 | Discord webhook，设置中未保存时使用 |
| `GRUB_TELEGRAM_BOT_TOKEN` | 无 | Telegram 机器人 token，设置中未保存时使用 |
| `GRUB_TELEGRAM_CHAT_ID` | 无 | Telegram 聊天 ID，设置中未保存时使用 |
| `GRUB_UPDATE_CHECK` | 开启 | `0` 关闭 GitHub 版本检查 |
| `GRUB_UPDATE_INTERVAL` | `1h` | 版本检查的间隔 |
| `GRUB_AUTHCHECK_INTERVAL` | `1h` | 检查每个账号登录状态的间隔 |
| `GRUB_CANARY_INTERVAL` | 设置中的值 | 覆盖设置中的累积金丝雀检查间隔 |
| `GRUB_LOG_RING` | `1000` | 内存中保留的最近日志行数 |
| `GRUB_KICK_SIDECAR_IMAGE` | `ghcr.io/grubdrops/grubdrops-browser:latest` | Kick sidecar 镜像 |
| `GRUB_KICK_SIDECAR_NETWORK` | 自动检测 | Kick sidecar 使用的 Docker 网络 |
| `GRUB_KICK_SIDECAR_TEMPLATE` | `grubdrops-browser-{slug}` | Kick sidecar 容器名；`{slug}` 为 Kick 用户名 |
| `GRUB_KICK_SIDECAR_PORT` | `9090` | 每个 Kick sidecar 内的 gRPC 端口 |
| `GRUB_BROWSER_URL` | 无 | 常驻浏览器 sidecar（`host:port`），用于登录和显示 |
| `GRUB_BROWSER_URLS` | 无 | 逗号分隔的 sidecar 池；Kick 账号分布在其中 |
| `GRUB_TWITCH_BROWSER` | 关闭 | `1` 通过浏览器 sidecar 而不是直接 HTTP 挖 Twitch。需要 `GRUB_BROWSER_URL` |
| `GRUB_AUTH_BYPASS_LOCAL` | 关闭 | `1` 对来自本机回环地址的请求跳过登录 |
| `GRUB_AUTHBYPASS` | 关闭 | `1` 关闭所有登录。仅在可信网络中使用 |

时长使用 Go 语法：`90s`、`30m`、`6h`。

## 主密钥

首次启动时，挖矿程序会在 `miner.db` 旁创建 `master.key`，之后一直复用。它用于加密保存的会话，请和数据库一起备份。如果想把密钥放在 `./data` 之外，把 `docker run --rm ghcr.io/grubdrops/grubdrops:latest keygen` 的输出设为 `GRUB_MASTER_KEY`，该变量优先于文件。

## JSON Webhook

设置 > 通知 > JSON Webhook 会将每个事件以 JSON 发送到你的地址：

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

- `event` 为 `claim`、`progress`、`auth`、`error`、`canary`、`summary`、`reward_code` 或 `test`。
- `alert` 为 true 表示有需要处理的问题。
- `data` 是事件自身的字段，因事件而异。`reward_code` 事件包含兑换码本身。

任何 2xx 响应都视为已送达。不会跟随重定向，也不会重试失败的发送。

## 单点登录（OIDC）

设置前四个变量后即启用 SSO。除非你将其关闭（见[仅限 SSO](#仅限-sso)），密码登录仍然可用。

| 变量 | 必需 | 用途 |
|-----|----------|---------|
| `GRUB_OIDC_ISSUER` | 是 | Issuer URL |
| `GRUB_OIDC_CLIENT_ID` | 是 | Client ID |
| `GRUB_OIDC_CLIENT_SECRET` | 是 | Client secret |
| `GRUB_OIDC_REDIRECT_URL` | 是 | `https://<host>/auth/oidc/callback` |
| `GRUB_OIDC_PROVIDER_NAME` | 否 | 按钮文字，默认 `SSO` |
| `GRUB_OIDC_ALLOWED_EMAILS` | 否 | 允许的邮箱，逗号分隔 |
| `GRUB_OIDC_ALLOWED_GROUPS` | 否 | `groups` claim 中要求的组 |

> [!WARNING]
> 未设置允许列表时，身份提供方认证的任何人都会成为管理员。

### 仅限 SSO

配置 SSO 后，管理员密码仍可登录。要让 SSO 成为唯一的登录方式，请在“设置 → 身份验证”中关闭**密码登录**。该开关仅在配置了 SSO 时显示。“设置 → 身份验证 → 设置”会引导你完成配置。只要 SSO 未配置（包括启动时无法连接身份提供方），密码登录会自动恢复。

如果已配置 SSO 但无法通过它登录，可在 Docker 主机上重新开启密码登录，以下两种方式任选其一。

删除 `miner.db` 中该设置的行（键 `settings:password_login_disabled`）：

```bash
docker compose stop miner
sudo sqlite3 data/miner.db "DELETE FROM kv WHERE key = 'settings:password_login_disabled';"
docker compose start miner
```

或者以 `GRUB_AUTH_BYPASS_LOCAL=1` 启动挖矿程序，并在主机上调用设置 API。请直接访问发布的端口，不要经过反向代理：带有 `X-Forwarded-For` 的请求不会放行。API 需要 CSRF cookie 和对应的 `X-CSRF-Token` 请求头：

```bash
TOKEN=$(curl -s -c grub.cookies http://localhost:8080/api/session \
  | sed -n 's/.*"csrf_token":"\([^"]*\)".*/\1/p')
curl -s -b grub.cookies -X PUT http://localhost:8080/api/settings \
  -H "X-CSRF-Token: $TOKEN" -H "Content-Type: application/json" \
  -d '{"password_login_disabled":false}'
```

完成后请移除 `GRUB_AUTH_BYPASS_LOCAL`。
