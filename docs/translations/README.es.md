<p align="center">
  <img src="../../assets/img/logo.png" width="160" alt="GrubDrops">
</p>

<p align="center"><sub><a href="../../README.md">English</a> · <a href="README.zh-CN.md">简体中文</a> · <strong>Español</strong></sub></p>

<h3 align="center">Minero de drops de Twitch y Kick autoalojado.</h3>

<p align="center">
  <a href="https://github.com/grubdrops/grubdrops/releases"><img alt="Latest release" src="https://img.shields.io/github/v/release/grubdrops/grubdrops?label=release&color=2c2c2c&logo=github"></a>
  <a href="https://github.com/grubdrops/grubdrops/pkgs/container/grubdrops"><img alt="ghcr.io image" src="https://img.shields.io/badge/ghcr.io-grubdrops-2496ED?logo=github"></a>
  <img alt="Twitch" src="https://img.shields.io/badge/Twitch-drops-9146FF?logo=twitch&logoColor=white">
  <img alt="Kick" src="https://img.shields.io/badge/Kick-drops-53FC18?logo=kick&logoColor=black">
  <img alt="License" src="https://img.shields.io/badge/license-AGPL--3.0-blue">
  <a href="https://ko-fi.com/ttik3r"><img alt="Ko-fi" src="https://img.shields.io/badge/Ko--fi-support-FF5E5B?logo=kofi&logoColor=white"></a>
</p>

<p align="center">
  <img src="../screenshots/home.png" width="900" alt="Inicio de GrubDrops: qué mina cada cuenta y la cola A continuación de cada cuenta">
</p>

GrubDrops mira streams de Twitch y Kick de los juegos que eliges, acumula el
tiempo de visualización y reclama los drops, en varias cuentas a la vez.
Funciona como un solo contenedor de Docker con interfaz web y guarda todo en un
único archivo SQLite.

## Funciones

- **Twitch y Kick, varias cuentas.** Todas las cuentas minan en paralelo y aparecen en Inicio.
- **Descubrir.** Todas las campañas en curso y próximas de ambas plataformas. Añade un juego con un clic, u ocúltalo.
- **Listas de juegos.** Ordena tus juegos por prioridad. Crea listas con nombre, elige qué lista mina cada cuenta y omite juegos por cuenta.
- **A continuación.** Cada cuenta tiene su propia cola, que puedes reordenar, y Minar siguiente. Los drops que no pueden terminar antes de que acabe su campaña se saltan.
- **Reclamo automático.** Los drops se reclaman al completarse, y una revisión diaria recoge los que quedaron sin reclamar. Un drop que exige vincular la cuenta del editor espera en Falta vincular hasta que la vinculas.
- **Puntos del canal.** Cada cuenta mina en Solo drops, Drops + puntos o Solo puntos. Las cuentas de Twitch reclaman el cofre de bonificación, y la página Puntos muestra los saldos de Twitch y Kick.
- **Extras de Twitch.** Seguir raids, mantener rachas de visualización, ver un segundo canal para puntos y recoger códigos de recompensa.
- **Ventana de descanso.** Pausa todas las cuentas cada noche entre dos horas de tu zona horaria.
- **Avisos e inicio de sesión.** Notificaciones por Discord, Telegram, ntfy y webhook JSON, un resumen diario, inicio de sesión único OIDC opcional y un asistente de primer uso.
- **Recompensa diaria de Kick (experimental, desactivada por defecto).** Kick puede banear cuentas que lo automatizan, así que actívala bajo tu responsabilidad.

## Inicio rápido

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

Abre http://localhost:8080 y crea el usuario administrador. Después, un
asistente te guía para añadir una cuenta y elegir juegos.

- En el primer arranque el minero crea `data/master.key`. Cifra las sesiones guardadas, así que guárdalo junto a `miner.db`.
- El contenedor se ejecuta con el UID 65532, así que ese usuario debe poder escribir en `./data`.
- `GRUB_SECURE_COOKIES` debe coincidir con cómo accedes a la interfaz: `0` para HTTP, `1` para HTTPS. Si no coincide, aparece "Invalid CSRF token".
- El socket de Docker solo hace falta para Kick, para arrancar un sidecar de Chrome por cada cuenta de Kick. Quita el montaje si solo minas Twitch.

Hay imágenes para `amd64` y `arm64`. En arm64 cada sidecar de Kick necesita unos 4 GB de RAM.

## Añadir cuentas

Abre **Ajustes > Cuentas**, o usa el asistente de primer uso.

- **Twitch, inicio de sesión Android (recomendado).** Inicia sesión en Twitch en la pestaña que abre GrubDrops. Llegarás a una URL como `https://www.twitch.tv/#access_token=XXX&scope=&token_type=bearer`. Pega la URL completa en GrubDrops. Descubrir necesita un inicio de sesión Android para listar campañas de Twitch.
- **Twitch, código de TV.** Abre el enlace que aparece e introduce el código.
- **Kick.** Exporta las cookies de kick.com en formato Netscape con [Get cookies.txt LOCALLY](https://chromewebstore.google.com/detail/get-cookiestxt-locally/cclelndahbckbenkjhflpdbgdldlbecc) (Chrome, Edge, Brave) o [cookies.txt](https://addons.mozilla.org/en-US/firefox/addon/cookies-txt/) (Firefox), y sube o pega el archivo. Vuelve a exportarlo cuando la sesión caduque.

## Configuración

Ninguna variable es obligatoria. [Configuración](configuration.es.md) lista
todas las variables, cómo guardar la clave maestra fuera de `./data` y el
inicio de sesión único (OIDC), incluido Solo SSO y cómo volver a entrar si SSO
falla.

## Cómo funciona

- **Twitch** va por HTTP directo, sin navegador: GraphQL para campañas y reclamos, y una señal de visualización cada minuto.
- **Kick** detecta y reclama drops por HTTP. El tiempo de visualización va primero por WebSocket y pasa al sidecar de Chrome si deja de acumular.
- **Cada cuenta** tiene un runner. Mina el drop de mayor prioridad en el que puede avanzar, lo reclama y pasa al siguiente.

## Capturas

<p align="center">
  <img src="../screenshots/discover.png" width="49%" alt="Descubrir: campañas en curso de Twitch y Kick agrupadas por juego, con Añadir y Ocultar">
  <img src="../screenshots/games.png" width="49%" alt="Juegos: juegos en orden de prioridad, con las listas con nombre y los juegos omitidos por cuenta">
</p>
<p align="center">
  <img src="../screenshots/rewards.png" width="49%" alt="Inventario: drops en curso por cuenta y la cola A continuación">
  <img src="../screenshots/points.png" width="49%" alt="Puntos: modo de puntos de cada cuenta, canales de Visionado por puntos y saldos">
</p>

## Apoyo

Los errores y las ideas van a los [issues de GitHub](https://github.com/grubdrops/grubdrops/issues).
Si GrubDrops te ahorra tiempo y quieres dar las gracias, puedes dejar una
propina en [Ko-fi](https://ko-fi.com/ttik3r). Es opcional, y GrubDrops sigue
siendo gratis.

## Desarrollo

Los pull requests van a `next`; consulta [CONTRIBUTING.md](../../CONTRIBUTING.md).

```bash
npm --prefix web ci && npm --prefix web run build   # SPA into internal/web/dist
web/scripts/dev-miner.sh                            # miner on a temp DB, prints GRUB_DEV_DIR
GRUB_DEV_DIR=<dir> web/scripts/dev-seed.sh          # admin, sample games and accounts
GRUB_DEV_API=http://127.0.0.1:18080 npm --prefix web run dev
```

## Créditos, licencia y uso

Se apoya en lo que [DevilXD/TwitchDropsMiner](https://github.com/DevilXD/TwitchDropsMiner) y [HyperBeats/KickDropsMiner](https://github.com/HyperBeats/KickDropsMiner) descubrieron sobre los drops de Twitch y Kick.
Publicado bajo la [GNU AGPL v3.0](../../LICENSE). Si modificas GrubDrops y lo compartes, o lo ofreces como servicio a otros, debes publicar todo tu código fuente bajo la misma licencia. Las versiones hasta la v2.4.0 se publicaron bajo MIT ([LICENSE.MIT](../../LICENSE.MIT)).

Úsalo en tus propias cuentas, dentro de las condiciones de cada plataforma y bajo tu responsabilidad.

<sub>Consulta el <a href="../CHANGELOG.md">registro de cambios</a> y las <a href="../DESIGN.md">notas de diseño</a>.</sub>
