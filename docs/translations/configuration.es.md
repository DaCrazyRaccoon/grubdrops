# Configuración

<sub><a href="../configuration.md">English</a> · <a href="configuration.zh-CN.md">简体中文</a> · <strong>Español</strong></sub>

Ninguna variable es obligatoria. Todas las variables están también en
[`deploy/docker-compose.yml`](../../deploy/docker-compose.yml).

| Variable | Por defecto | Uso |
|-----|---------|---------|
| `GRUB_MASTER_KEY` | `master.key` junto a la base de datos | Clave age que cifra las sesiones guardadas; se genera en el primer arranque si no está definida |
| `GRUB_HTTP_ADDR` | `0.0.0.0:8080` | Dirección de escucha |
| `GRUB_DB_PATH` | `/data/miner.db` | Archivo SQLite |
| `GRUB_SECURE_COOKIES` | `0` | `1` si se sirve por HTTPS |
| `GRUB_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `GRUB_DISCORD_WEBHOOK` | ninguno | Webhook de Discord, si no hay uno guardado en Ajustes |
| `GRUB_TELEGRAM_BOT_TOKEN` | ninguno | Token del bot de Telegram, si no hay uno guardado en Ajustes |
| `GRUB_TELEGRAM_CHAT_ID` | ninguno | ID del chat de Telegram, si no hay uno guardado en Ajustes |
| `GRUB_UPDATE_CHECK` | activado | `0` desactiva la comprobación de versiones en GitHub |
| `GRUB_UPDATE_INTERVAL` | `1h` | Cada cuánto se comprueban las versiones |
| `GRUB_AUTHCHECK_INTERVAL` | `1h` | Cada cuánto se comprueba el inicio de sesión de cada cuenta |
| `GRUB_CANARY_INTERVAL` | valor de Ajustes | Sustituye el intervalo del canario de acumulación definido en Ajustes |
| `GRUB_LOG_RING` | `1000` | Líneas de registro recientes que se guardan en memoria |
| `GRUB_KICK_SIDECAR_IMAGE` | `ghcr.io/grubdrops/grubdrops-browser:latest` | Imagen del sidecar de Kick |
| `GRUB_KICK_SIDECAR_NETWORK` | detección automática | Red de Docker para los sidecars de Kick |
| `GRUB_KICK_SIDECAR_TEMPLATE` | `grubdrops-browser-{slug}` | Nombre del contenedor del sidecar de Kick; `{slug}` es el usuario de Kick |
| `GRUB_KICK_SIDECAR_PORT` | `9090` | Puerto gRPC dentro de cada sidecar de Kick |
| `GRUB_BROWSER_URL` | ninguno | Sidecar de navegador siempre activo (`host:port`) para inicio de sesión y visualización |
| `GRUB_BROWSER_URLS` | ninguno | Grupo de sidecars separados por comas; las cuentas de Kick se reparten entre ellos |
| `GRUB_TWITCH_BROWSER` | desactivado | `1` mina Twitch a través del sidecar de navegador en lugar de HTTP directo. Necesita `GRUB_BROWSER_URL` |
| `GRUB_AUTH_BYPASS_LOCAL` | desactivado | `1` omite el inicio de sesión para peticiones desde loopback |
| `GRUB_AUTHBYPASS` | desactivado | `1` desactiva todo inicio de sesión. Úsalo solo en una red de confianza |

Las duraciones usan la sintaxis de Go: `90s`, `30m`, `6h`.

## Clave maestra

En el primer arranque el minero crea `master.key` junto a `miner.db` y lo
reutiliza después. Cifra las sesiones guardadas, así que haz copia de seguridad
junto con la base de datos. Para tener la clave fuera de `./data`, pon en
`GRUB_MASTER_KEY` la salida de
`docker run --rm ghcr.io/grubdrops/grubdrops:latest keygen`. La variable tiene
prioridad sobre el archivo.

## Webhook JSON

Ajustes, Notificaciones, Webhook JSON envía cada evento a tu URL como JSON:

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

- `event` es `claim`, `progress`, `auth`, `error`, `canary`, `summary`, `reward_code` o `test`.
- `alert` es true cuando hay un problema que resolver.
- `data` contiene los campos propios del evento, así que cambian según el evento. Un evento `reward_code` incluye el código.

Cualquier respuesta 2xx cuenta como entregada. No se siguen las redirecciones ni
se reintentan los envíos fallidos.

## Inicio de sesión único (OIDC)

SSO se activa cuando defines las cuatro primeras variables. El inicio de sesión
con contraseña sigue funcionando salvo que lo desactives (ver [Solo SSO](#solo-sso)).

| Variable | Obligatoria | Uso |
|-----|----------|---------|
| `GRUB_OIDC_ISSUER` | sí | URL del emisor |
| `GRUB_OIDC_CLIENT_ID` | sí | ID de cliente |
| `GRUB_OIDC_CLIENT_SECRET` | sí | Secreto de cliente |
| `GRUB_OIDC_REDIRECT_URL` | sí | `https://<host>/auth/oidc/callback` |
| `GRUB_OIDC_PROVIDER_NAME` | no | Texto del botón, por defecto `SSO` |
| `GRUB_OIDC_ALLOWED_EMAILS` | no | Lista de correos permitidos, separados por comas |
| `GRUB_OIDC_ALLOWED_GROUPS` | no | Grupos exigidos en el claim `groups` |

> [!WARNING]
> Sin lista de permitidos, cualquiera que tu proveedor de identidad autentique se convierte en administrador.

### Solo SSO

La contraseña de administrador sigue funcionando junto a SSO. Para que SSO sea
la única forma de entrar, desactiva **Inicio de sesión con contraseña** en
Ajustes, Autenticación. El interruptor solo aparece con SSO configurado.
Ajustes, Autenticación, Configurar te guía en la configuración. El inicio de
sesión con contraseña vuelve solo siempre que SSO no esté configurado, también
cuando el proveedor de identidad no responde al arrancar.

Si SSO está configurado pero no puedes entrar con él, vuelve a activar la
contraseña desde el host de Docker. Sirve cualquiera de estas dos formas.

Borra la fila del ajuste en `miner.db` (clave `settings:password_login_disabled`):

```bash
docker compose stop miner
sudo sqlite3 data/miner.db "DELETE FROM kv WHERE key = 'settings:password_login_disabled';"
docker compose start miner
```

O arranca el minero con `GRUB_AUTH_BYPASS_LOCAL=1` y llama a la API de ajustes
desde el host. Usa el puerto publicado, no un proxy inverso: las peticiones con
`X-Forwarded-For` no pasan. La API pide la cookie CSRF y la cabecera
`X-CSRF-Token` correspondiente:

```bash
TOKEN=$(curl -s -c grub.cookies http://localhost:8080/api/session \
  | sed -n 's/.*"csrf_token":"\([^"]*\)".*/\1/p')
curl -s -b grub.cookies -X PUT http://localhost:8080/api/settings \
  -H "X-CSRF-Token: $TOKEN" -H "Content-Type: application/json" \
  -d '{"password_login_disabled":false}'
```

Después quita `GRUB_AUTH_BYPASS_LOCAL`.
