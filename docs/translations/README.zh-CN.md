<p align="center">
  <img src="../../assets/img/logo.png" width="160" alt="GrubDrops">
</p>

<p align="center"><sub><a href="../../README.md">English</a> · <strong>简体中文</strong> · <a href="README.es.md">Español</a></sub></p>

<h3 align="center">自托管的 Twitch 和 Kick 掉宝挖矿工具。</h3>

<p align="center">
  <a href="https://github.com/grubdrops/grubdrops/releases"><img alt="Latest release" src="https://img.shields.io/github/v/release/grubdrops/grubdrops?label=release&color=2c2c2c&logo=github"></a>
  <a href="https://github.com/grubdrops/grubdrops/pkgs/container/grubdrops"><img alt="ghcr.io image" src="https://img.shields.io/badge/ghcr.io-grubdrops-2496ED?logo=github"></a>
  <img alt="Twitch" src="https://img.shields.io/badge/Twitch-drops-9146FF?logo=twitch&logoColor=white">
  <img alt="Kick" src="https://img.shields.io/badge/Kick-drops-53FC18?logo=kick&logoColor=black">
  <img alt="License" src="https://img.shields.io/badge/license-AGPL--3.0-blue">
  <a href="https://ko-fi.com/ttik3r"><img alt="Ko-fi" src="https://img.shields.io/badge/Ko--fi-support-FF5E5B?logo=kofi&logoColor=white"></a>
</p>

<p align="center">
  <img src="../screenshots/home.png" width="900" alt="GrubDrops 首页：每个账号正在挖的内容和每个账号的接下来队列">
</p>

GrubDrops 会为你选择的游戏观看 Twitch 和 Kick 直播，累积观看时长并领取掉宝，
可同时用于多个账号。它以单个 Docker 容器运行，带网页界面，所有数据保存在一个
SQLite 文件中。

## 功能

- **Twitch 和 Kick，多账号。** 所有账号并行挖矿，全部显示在首页上。
- **发现。** 两个平台上所有进行中和即将开始的活动。一键添加游戏，或将其隐藏。
- **游戏列表。** 按优先级排列你的游戏。创建命名列表，为每个账号选择要挖的列表，并按账号跳过游戏。
- **接下来。** 每个账号都有自己的队列，可以重新排序，还有"挖取下一个"。在活动结束前无法完成的掉宝会被跳过。
- **自动领取。** 掉宝完成后自动领取，每日巡检会补领遗漏的掉宝。需要绑定发行商账号的掉宝会留在"需要关联"中，直到你完成绑定。
- **频道积分。** 每个账号可选"仅掉落"、"掉落 + 积分"或"仅积分"。Twitch 账号会领取奖励宝箱，积分页显示 Twitch 和 Kick 的余额。
- **Twitch 附加功能。** 跟随突袭、保持观看连续记录、为积分同时观看第二个频道，并收集奖励码。
- **休眠时段。** 每晚在你所在时区的两个时间之间暂停所有账号。
- **通知与登录。** Discord、Telegram、ntfy 和 JSON Webhook 通知、每日摘要、可选的 OIDC 单点登录，以及首次运行向导。
- **Kick 每日奖励（实验性，默认关闭）。** Kick 可能封禁自动领取的账号，开启风险自负。

## 快速开始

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

打开 http://localhost:8080 并创建管理员账号。随后向导会引导你添加账号并选择游戏。

- 首次启动时，挖矿程序会创建 `data/master.key`。它用于加密保存的会话，请和 `miner.db` 一起保管。
- 容器以 UID 65532 运行，所以该用户必须能写入 `./data`。
- `GRUB_SECURE_COOKIES` 必须与访问方式一致：HTTP 用 `0`，HTTPS 用 `1`。不一致会出现 "Invalid CSRF token"。
- 只有 Kick 需要 Docker socket，用于为每个 Kick 账号启动一个 Chrome sidecar。只挖 Twitch 时可以去掉这个挂载。

镜像支持 `amd64` 和 `arm64`。在 arm64 上，每个 Kick sidecar 约需 4 GB 内存。

## 添加账号

打开 **设置 > 账号**，或使用首次运行向导。

- **Twitch，Android 登录（推荐）。** 在 GrubDrops 打开的标签页中登录 Twitch。你会跳转到类似 `https://www.twitch.tv/#access_token=XXX&scope=&token_type=bearer` 的地址。把完整地址粘贴到 GrubDrops。发现页需要 Android 登录才能列出 Twitch 活动。
- **Twitch，TV 代码。** 打开显示的链接并输入代码。
- **Kick。** 用 [Get cookies.txt LOCALLY](https://chromewebstore.google.com/detail/get-cookiestxt-locally/cclelndahbckbenkjhflpdbgdldlbecc)（Chrome、Edge、Brave）或 [cookies.txt](https://addons.mozilla.org/en-US/firefox/addon/cookies-txt/)（Firefox）以 Netscape 格式导出 kick.com 的 cookies，然后上传或粘贴文件。会话过期后重新导出。

## 配置

没有必需的变量。[配置](configuration.zh-CN.md)列出全部变量、如何把主密钥放在
`./data` 之外，以及单点登录（OIDC），包括仅限 SSO 和 SSO 失效时如何重新登录。

## 工作原理

- **Twitch** 通过直接 HTTP 运行，不需要浏览器：用 GraphQL 获取活动和领取掉宝，每分钟发送一次观看信号。
- **Kick** 通过 HTTP 检测和领取掉宝。观看时长先走 WebSocket，停止累积时切换到 Chrome sidecar。
- **每个账号** 有一个 runner。它挖能推进的最高优先级掉宝，领取后继续下一个。

## 截图

<p align="center">
  <img src="../screenshots/discover.png" width="49%" alt="发现：按游戏分组的进行中 Twitch 和 Kick 活动，带添加和隐藏按钮">
  <img src="../screenshots/games.png" width="49%" alt="游戏：按优先级排列的游戏，带命名列表和按账号跳过的游戏">
</p>
<p align="center">
  <img src="../screenshots/rewards.png" width="49%" alt="库存：每个账号进行中的掉宝和接下来队列">
  <img src="../screenshots/points.png" width="49%" alt="积分：每个账号的积分模式、积分观看频道和余额">
</p>

## 支持

问题和建议请提交到 [GitHub issues](https://github.com/grubdrops/grubdrops/issues)。
如果 GrubDrops 帮你省了时间，想表示感谢，可以在 [Ko-fi](https://ko-fi.com/ttik3r)
打赏。打赏完全自愿，GrubDrops 始终免费。

## 开发

Pull request 请提交到 `next` 分支，详见 [CONTRIBUTING.md](../../CONTRIBUTING.md)。

```bash
npm --prefix web ci && npm --prefix web run build   # SPA into internal/web/dist
web/scripts/dev-miner.sh                            # miner on a temp DB, prints GRUB_DEV_DIR
GRUB_DEV_DIR=<dir> web/scripts/dev-seed.sh          # admin, sample games and accounts
GRUB_DEV_API=http://127.0.0.1:18080 npm --prefix web run dev
```

## 致谢、许可与使用

基于 [DevilXD/TwitchDropsMiner](https://github.com/DevilXD/TwitchDropsMiner) 和 [HyperBeats/KickDropsMiner](https://github.com/HyperBeats/KickDropsMiner) 对 Twitch 和 Kick 掉宝机制的研究。
以 [GNU AGPL v3.0](../../LICENSE) 发布。如果你修改 GrubDrops 并分发，或将其作为服务提供给他人，必须以相同许可证公开全部源代码。v2.4.0 及之前的版本以 MIT 许可证发布（[LICENSE.MIT](../../LICENSE.MIT)）。

请只在自己的账号上、在各平台条款范围内使用，风险自负。

<sub>参见<a href="../CHANGELOG.md">更新日志</a>和<a href="../DESIGN.md">设计说明</a>。</sub>
