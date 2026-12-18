# Operación de OpenParallax

Cómo se opera el producto: cómo saber si está sano, qué procesos corren solos, cómo se configura y
qué conviene alertar. Para el detalle de qué hace el producto, ver la definición en `_jflow/prd/`.

Esta guía describe lo que existe hoy. Lo que pide jiku flow y el producto todavía no tiene (readiness,
logs JSON, OpenTelemetry, métricas) está marcado como «no existe» y figura en
[el reporte de adopción](adopcion.md).

## Servicios y salud

La api responde `GET /health` con su estado, su versión y si llega a la base:

```json
{ "status": "ok", "service": "openparallax-api", "version": "0.1.0", "database": "connected" }
```

Si la base no responde, contesta `503` con `"status": "error"`. No existe `GET /health/ready`, y el
health no revisa el almacenamiento ni el SMTP: el almacenamiento se verifica solo al arrancar (si el
bucket no existe, la api no arranca).

| Servicio | Health | Dependencias que chequea |
|---|---|---|
| api | `GET /health` (puerto 8080) | La base (ping) |
| web | No tiene: nginx sirve la SPA en el puerto 80 | — |
| database (PostgreSQL) | `pg_isready` (healthcheck de Compose) | — |
| storage (Garage) | `/garage health` (healthcheck de Compose) | — |
| mailpit (solo local) | `/mailpit readyz` (healthcheck de Compose) | — |

## Procesos en segundo plano

No hay procesos programados, workers ni colas. Lo único que corre fuera del pedido:

| Proceso | Servicio | Cada cuánto | Qué hace | Métrica de último éxito |
|---|---|---|---|---|
| Migraciones | api | Al arrancar | Aplica las migraciones pendientes (`schema_migrations`). Si una migración borra registros con archivo, borra después sus archivos del almacenamiento; el que no se puede borrar queda en el log (`file of a removed record could not be deleted`, con su clave) y la migración sigue | No existe; si fallan, la api no arranca |
| Reparación de eventos sin resultados | api | Al arrancar, después de las migraciones | Busca los eventos en Resultados sin resultados guardados (quedaron así antes de #658): calcula y guarda sus resultados, o los devuelve a Votación, con su cierre estimado tal como estaba, si no tienen ningún ranking completo o el cálculo falla. No avisa a nadie. Cada evento queda en el log (`results calculated for an event in results without them` o `event in results without results moved back to voting`, con el evento y el motivo). Una vez reparados no encuentra nada que hacer | No existe; si falla, queda en el log (`failed to repair the events in results without results`) y la api arranca igual |
| Envío de emails | api | Después de cada cambio de etapa, cancelación, pausa, cambio de cierre o recordatorio, y después de cada pedido de recuperación de contraseña | Manda los emails en segundo plano, sin reintento; si la api se reinicia, se pierden. Al pedir recuperar la contraseña, la api responde enseguida y en segundo plano busca la cuenta, guarda el enlace y manda el email, para que la respuesta tarde lo mismo exista o no la cuenta (DEC-31); si algo de eso falla, el usuario no se entera: solo queda en el log (`failed to look up the account of a password reset request`, `failed to save password reset token`, `failed to send password reset email`), y si la api se reinicia en ese momento, el pedido se pierde | No existe; los fallos quedan en el log |
| Invitaciones a eventos privados | api | Al agregar emails a la lista de invitados de un evento privado en Participación, y al abrir la inscripción de uno con invitados (#156) | Manda en segundo plano el email de invitación a cada invitado que todavía no lo recibió, una sola vez por email y evento: lo marca como enviado antes de mandarlo y, si el envío falla, lo deja pendiente para la próxima vez que se agreguen emails. Con `EMAIL_ENABLED=false` no manda nada y quedan pendientes | No existe; los fallos quedan en el log («failed to send invitation email», «failed to claim the pending invitations») |
| Limpieza de notificaciones | api | Cuando un usuario lista sus notificaciones | Borra las suyas de más de 90 días | No existe |

## Configuración

Todo se configura con variables de entorno (ver `.env.example`). La api solo exige al arrancar `JWT_SECRET`, que
los valores numéricos de email, verificación, límites de intentos y `MAX_EVENT_INVITATIONS` sean mayores que 0, que los umbrales de las exigencias (`QUALITY_*_THRESHOLD`) sean válidos (el log dice cuál no lo es) y que `TRUSTED_PROXIES` sea válido; la base y el almacenamiento fallan al conectarse si están mal, y el resto (email, Google)
solo falla cuando se usa. Un número o booleano mal escrito toma su default sin avisar, salvo los umbrales de las exigencias, que impiden arrancar.

| Variable | Servicio | Para qué | Default |
|---|---|---|---|
| `JWT_SECRET` | api | Firma de las sesiones; obligatoria | ninguno (Compose: un valor de desarrollo público) |
| `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME`, `DB_SSLMODE` | api | La base | `localhost`, `5432`, `openparallax`, `openparallax_password`, `openparallax_db`, `disable` |
| `PORT` | api | Puerto HTTP | `8080` |
| `GIN_MODE` | api | `release` en producción; `debug` agrega los logs de nivel debug y registra cada consulta SQL con sus marcadores, nunca con sus valores | `debug` (Compose: `release`) |
| `FRONTEND_URL` | api | Base de los enlaces de los emails | `http://localhost:3000` |
| `CORS_ALLOW_ORIGINS`, `CORS_ALLOW_METHODS`, `CORS_ALLOW_HEADERS` | api | CORS. Si se define `CORS_ALLOW_HEADERS`, tiene que incluir `X-Invitation-Code`: sin él, la web no puede abrir un evento privado con su enlace de invitación (#156) | `*`, los que usa la web (`Origin,Content-Length,Content-Type,Authorization,X-Invitation-Code`) |
| `MAX_FILE_SIZE` | api | **Tamaño máximo de propuesta**, en bytes. Una subida que supera este tamaño más 64 KiB para el resto del formulario se corta sin recibir el resto (#648); un proxy inverso delante de la api tiene que admitir al menos ese tamaño de pedido | `10485760` (10 MB) |
| `MAX_EVENT_INVITATIONS` | api | **Máximo de invitados por evento**: cuántos emails sin quitar puede tener la lista de invitados de un evento privado (#156) | `200` |
| `QUALITY_FLEXIBLE_GOOD_THRESHOLD`, `QUALITY_FLEXIBLE_BAD_THRESHOLD`, `QUALITY_BALANCED_GOOD_THRESHOLD`, `QUALITY_BALANCED_BAD_THRESHOLD`, `QUALITY_STRICT_GOOD_THRESHOLD`, `QUALITY_STRICT_BAD_THRESHOLD` | api | **Umbrales de buen y mal evaluador de cada exigencia** (flexible, equilibrada, estricta) que el autor elige al abrir la votación (#779). Van de 0 a 1 y se leen en centésimos (un valor con más decimales se redondea); el bueno supera al malo por al menos 0,1 y ninguno baja de flexible a equilibrada a estricta: si no se cumple, o un valor no es un número, la api no arranca y el log nombra la variable. Al abrir la votación se guardan los umbrales de ese momento: cambiarlos solo afecta a las votaciones que se abran después | `0.6` y `0.35`, `0.7` y `0.45`, `0.8` y `0.55` |
| `STORAGE_PROVIDER` | api | `s3` o `local` | `local` (Compose: `s3`) |
| `STORAGE_LOCAL_PATH` | api | Carpeta con `STORAGE_PROVIDER=local` | `./uploads` |
| `S3_ENDPOINT`, `S3_REGION`, `S3_BUCKET`, `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY` | api | El almacenamiento S3; el bucket tiene que existir | `http://localhost:3900`, `garage`, `openparallax`, vacío, vacío |
| `GOOGLE_CLIENT_ID` | api, web | Login con Google; vacío lo desactiva | vacío |
| `GOOGLE_TOKENINFO_URL`, `GOOGLE_USERINFO_URL` | api | Endpoints de Google; solo los tests los cambian | los de Google |
| `EMAIL_ENABLED` | api | Enviar emails | `false` (Compose: `true`, a Mailpit) |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASSWORD`, `SMTP_SECURE` | api | El servidor SMTP: siempre STARTTLS (o TLS directo con `SMTP_SECURE=true`) y autenticación | vacío, `587`, vacío, vacío, `false` |
| `SMTP_TIMEOUT_SECONDS` | api | Segundos que la api espera al servidor SMTP al conectarse y en cada paso del envío (el saludo y la autenticación, luego cada email); si no responde a tiempo, el envío falla: crear la cuenta o pedir otro enlace de verificación responde el error del envío en vez de quedar esperando | `10` |
| `EMAIL_FROM`, `EMAIL_FROM_NAME` | api | El remitente | vacío, `OpenParallax` |
| `EMAIL_VERIFICATION_TTL_HOURS` | api | **Vencimiento del enlace de verificación** del email, en horas | `24` |
| `EMAIL_VERIFICATION_RESEND_INTERVAL_SECONDS` | api | **Intervalo entre enlaces de verificación** de una misma cuenta, en segundos | `60` |
| `EMAIL_VERIFICATION_RATE_LIMIT_PER_MINUTE` | api | **Límite de intentos de verificación** (verificar el email o pedir otro enlace) por cliente y por minuto | `20` |
| `LOGIN_RATE_LIMIT_PER_MINUTE` | api | **Límite de intentos de inicio de sesión** por cliente y por minuto; todo intento cuenta, con la contraseña correcta o no | `10` |
| `REGISTRATION_RATE_LIMIT_PER_MINUTE` | api | **Límite de intentos de registro** (crear una cuenta con email y contraseña) por cliente y por minuto | `5` |
| `PASSWORD_RECOVERY_RATE_LIMIT_PER_MINUTE` | api | **Límite de intentos de recuperación** (pedir el enlace para recuperar la contraseña) por cliente y por minuto | `3` |
| `TRUSTED_PROXIES` | api | IPs o rangos CIDR, separados por comas, de los proxies inversos cuyo `X-Forwarded-For` identifica al cliente en los límites de intentos. Vacío: el cliente es la dirección que se conecta; detrás de un proxy sin configurarlo, todos los clientes comparten el límite | vacío |
| `API_URL` | web (contenedor) | La url de la api como la ve el navegador | vacío (usa `http://localhost:8080`) |
| `UPLOADS_DIR` | api | Solo se registra en el log | `./uploads` |

## Observabilidad

No existe todavía lo que pide jiku flow: ni OpenTelemetry, ni logs JSON, ni métricas, ni un id de
correlación en las respuestas.

- **Logs de la api:** texto en la salida de error, con fecha, nivel y lugar del código (nivel debug
  con `GIN_MODE=debug`), más las líneas de acceso de Gin. El middleware de pedidos registra un
  `request_id`, pero no es único (cambia una vez por segundo) ni se devuelve en la respuesta. Los
  logs no incluyen emails ni nombres de usuarios (una cuenta se identifica por su `user_id`), ni
  la cadena de conexión a la base, ni los valores de las consultas: con `GIN_MODE=debug` las
  consultas se registran con sus marcadores (`$1`), sin hashes de contraseñas ni tokens.
- **Logs de la web:** los de nginx, y una línea al arrancar con la configuración aplicada.

## Alertas recomendadas

Qué conviene alertar. El producto no tiene requisitos no funcionales de disponibilidad ni de tiempos,
así que los umbrales son un punto de partida a ajustar con el uso.

| Alerta | Condición | Umbral |
|---|---|---|
| Servicio caído | `GET /health` de la api no responde o no es `200` (no existe `/health/ready`) | 3 chequeos seguidos, cada 30 s |
| Tasa de errores | Respuestas 5xx sobre el total, desde los logs de acceso o el proxy de entrada | Más del 5 % durante 5 minutos |
| Latencia | Percentil 95 de la duración de los pedidos, desde el proxy de entrada (la api no publica métricas) | Más de 2 s durante 10 minutos |
| Proceso que no corrió | No aplica: no hay procesos programados | — |
| Cola acumulada | No aplica: no hay colas | — |
| Emails que fallan | Líneas «failed to send email to recipient», «failed to send email verification», «failed to send invitation email», «failed to send password reset email» o «failed to connect» del servicio de email en el log de la api. Sin email no se pueden crear cuentas con email y contraseña (DEC-19), y quien pide recuperar la contraseña no se entera de que el enlace no le llegó (ACC-E28) | Cualquiera |
| Recuperaciones que no se procesan | Líneas «failed to look up the account of a password reset request», «failed to generate password reset token» o «failed to save password reset token» en el log de la api: la respuesta ya fue la de siempre, así que quien pidió el enlace no se entera de que no se generó (ACC-E28) | Cualquiera |
| Invitaciones en cantidad | Muchas líneas «invitation emails sent» en el log de la api (cada una dice cuántas se enviaron). Para ver de qué evento y de qué autor: `SELECT e.author_id, i.event_id, count(*) FROM event_invitations i JOIN events e ON e.id = i.event_id WHERE i.notified_at > now() - interval '1 day' GROUP BY 1, 2 ORDER BY 3 DESC;`. La lista de invitados de un evento privado manda emails a las direcciones que elige su autor (hasta el **máximo de invitados por evento**), sin límite de eventos por cuenta ni de envíos por minuto: es un límite conocido, aceptado en #156, que una cuenta podría usar para mandar mensajes no deseados. Si pasa, se desactiva la cuenta escribiendo en la base y se revisa con producto | Cientos de invitaciones de una cuenta en un día |

## Secretos del CI

Lo que los pipelines necesitan y es secreto se configura como variable de la plataforma, nunca en el
repositorio. GitHub: *Settings → Secrets and variables → Actions*.

| Variable | Qué es | Cómo se crea | Si falta |
|---|---|---|---|
| `DOCKERHUB_USERNAME` | Usuario de Docker Hub que publica las imágenes `gravadigital/openparallax-{api,web}` | El usuario de la cuenta u organización en Docker Hub | Falla la publicación de imágenes (`dev-images.yml`, `release.yml`); el CI de los checks no lo usa |
| `DOCKERHUB_TOKEN` | Token de acceso de ese usuario | Docker Hub → *Account settings → Personal access tokens → Generate new token*, con permiso *Read & Write* | Igual que el anterior |

## Builds para descargar

Ninguno: el producto se despliega como imágenes. El CI publica en Docker Hub
`gravadigital/openparallax-api` y `gravadigital/openparallax-web` con los tags `dev` y `dev-{sha}`
en cada push a `dev` que no cambie solo documentación (`*.md`, `docs/`, `LICENSE`), y `X.Y.Z`, `X.Y` y `latest` en cada tag `vX.Y.Z`. Los reportes JUnit de cada
corrida del CI quedan como artefactos (`junit-api`, `junit-web`).

## Despliegue

El despliegue a servidores vive en otro repositorio. Lo que necesita una instalación:

- Las imágenes de Docker Hub, con las variables de [Configuración](#configuración): como mínimo
  `JWT_SECRET` (un valor largo y aleatorio), la base, el S3 con el bucket ya creado y privado, y
  `GIN_MODE=release`. La web solo necesita `API_URL` (y `GOOGLE_CLIENT_ID` si se usa Google): la
  misma imagen sirve para cualquier instalación.
- Las migraciones las aplica la api al arrancar, después de conectarse al almacenamiento (también
  `make migrate`; si ahí el almacenamiento no responde, la migración sigue y solo registra en el log
  los archivos que no pudo borrar).
- La migración 029 (#662) deja a cada inscrito una sola propuesta por evento: conserva la más
  reciente y borra las demás con su archivo, sin avisarle. Cada propuesta borrada queda en el log
  (`removed a duplicate proposal`, con evento, participante y clave). Un archivo que no se pudo borrar
  queda en el bucket privado, sin registro que lo use: se puede borrar a mano con la clave del log.
- Al primer arranque con #658, la api repara los eventos que habían pasado a Resultados sin resultados
  (ver [Procesos en segundo plano](#procesos-en-segundo-plano)): un evento devuelto a Votación queda
  con su cierre estimado vencido o como estaba; su autor lo pospone y puede volver a publicar cuando
  algún evaluador envíe su ranking.
- La migración 030 (#639) agrega la verificación del email: las cuentas con Google quedan
  verificadas y las demás sin verificar (verifican con el enlace antes de su próxima inscripción);
  las cuentas «sin contraseña» y las inscripciones existentes no cambian, y ninguna sesión abierta
  deja de valer (DEC-17). Con `EMAIL_ENABLED=false` las cuentas nuevas con email y contraseña no
  pueden verificarse ni inscribirse hasta habilitar el envío y pedir otro enlace (DEC-19). Detrás de
  un proxy inverso, configurar `TRUSTED_PROXIES`.
- La migración 031 (#642) quita el rol global organizer: las cuentas que lo tenían pasan a
  `participant` y conservan sus eventos, inscripciones, propuestas y votos; no se les avisa. Sus
  sesiones abiertas siguen valiendo hasta vencer (24 horas), pero ya solo actúan sobre los eventos de
  los que son autoras (DEC-21). Desde ahí la base rechaza escribir `organizer` en `users.role`.
- Desde #648 la api reconoce el tipo de cada propuesta nueva en su contenido y rechaza la que no
  coincide con el tipo declarado. Las propuestas ya guardadas no se revisan: se siguen descargando
  con el tipo con que se guardaron, ahora siempre como adjunto y con `X-Content-Type-Options: nosniff`.
- Desde #742 la api guarda el nombre del archivo de cada propuesta nueva sin los espacios de los
  extremos y rechaza uno de más de 255 caracteres (`INVALID_FILENAME`). Las propuestas ya guardadas
  conservan su nombre: una con un nombre muy largo se sigue descargando con ese nombre, y el
  encabezado `Content-Disposition` de esa descarga puede superar el límite de encabezados de un proxy
  inverso, que la rechazaría. Para ver si hay alguna:
  `SELECT id, event_id, char_length(original_name) FROM attachments WHERE char_length(btrim(original_name)) > 255;`
- La migración 034 (#655) recalibra los eventos que están en Votación al desplegar, también los
  pausados: los valores que siguen en el default anterior pasan a los nuevos (una magnitud del ajuste
  de 3 pasa a la recomendada para sus propuestas y su m; los umbrales 0,6 y 0,3, juntos, pasan a 0,7 y
  0,45; una penalización de 10 pasa a max(10, 2·n)). Lo que el autor eligió, m, las asignaciones y los
  eventos en Resultados no cambian, y no se avisa a nadie (DEC-39). Para ver la configuración de los
  eventos en Votación antes y después:
  `SELECT e.id, vc.attachments_per_evaluator, vc.adjustment_magnitude, vc.quality_good_threshold, vc.quality_bad_threshold, vc.non_evaluator_penalty FROM voting_configurations vc JOIN events e ON e.id = vc.event_id WHERE e.stage = 'voting';`
- La migración 037 (#657) agrega la tabla de los conflictos de interés que declaran los evaluadores
  y hace que la base controle el tamaño de cada asignación con ellos (m menos los conflictos sin
  reemplazo). No cambia ningún dato: los eventos en Votación al desplegar siguen con sus asignaciones
  y sus evaluadores pueden declarar conflictos desde ese momento. Para ver los conflictos de un evento:
  `SELECT attachment_id, reason, replacement_attachment_id, declared_at FROM conflict_declarations WHERE event_id = '<evento>';`
- La migración 038 (#156) agrega los eventos privados: todos los eventos existentes quedan públicos,
  sin código de invitación, y se listan y se comportan como antes. Si `CORS_ALLOW_HEADERS` está
  definida, sumarle `X-Invitation-Code`.
- El primer usuario se crea desde la web («Crear cuenta»). El rol admin se asigna escribiendo
  `users.role` en la base; es el único rol global además de `participant`.
