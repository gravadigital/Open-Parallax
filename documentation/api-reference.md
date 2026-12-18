# Referencia de la API HTTP

Las operaciones que sirve la api, tomadas de las rutas de
[`services/api/cmd/api/main.go`](../services/api/cmd/api/main.go). Los esquemas de pedidos y
respuestas, los códigos de error de cada operación y las reglas que cumple están en el contrato,
[`_jflow/apis/api.openapi.yaml`](../_jflow/apis/api.openapi.yaml) (OpenAPI 3.0); si esta página y el
contrato no coinciden, vale el contrato.

Todo está bajo `/api/v1`, salvo `/health`.

## Cómo funciona la autenticación

**La autenticación se declara por grupo de rutas, no de forma global.** Una ruta es pública salvo
que esté en un grupo que aplica `JWTAuthMiddleware`. Las consultas públicas de eventos usan
`OptionalJWTAuthMiddleware`: si llega una sesión válida identifican al usuario y, si falta o no es
válida, siguen como anónimas, sin responder `401`. Al agregar una operación, conviene revisar en qué
grupo entra: esa es toda la diferencia entre una ruta protegida y una abierta.

La sesión es un JWT que emite la propia api —al registrarse, iniciar sesión o entrar con Google—,
vale **24 horas** y no tiene renovación. Se envía así:

```
Authorization: Bearer <token>
```

Una sesión emitida antes de que la cuenta defina su contraseña con el enlace de recuperación o
vincule Google deja de valer: responde `401 UNAUTHORIZED` en toda operación con sesión.

**La autorización es una segunda capa**, declarada en la ruta después de la autenticación. Sobre un
evento actúan solo su autor y los administradores: no existe un rol global de organizador.

| En las tablas | Quién pasa |
|---|---|
| **pública** | cualquiera, sin sesión |
| **sesión opcional** | cualquiera; con sesión, la respuesta puede traer más datos para quien pide |
| **con sesión** | cualquier usuario autenticado |
| **autor** | el autor del evento o un `admin` |
| **el propio participante** | solo el participante indicado en la ruta: nadie actúa en su nombre, tampoco el autor del evento ni un `admin` |
| **en el handler** | con sesión; el handler decide según el recurso, como se indica en cada operación |

Un evento en etapa `creation` responde, a quien no es su autor ni `admin`, exactamente igual que un
evento inexistente (`404 EVENT_NOT_FOUND`) en todas las operaciones.

Algunas operaciones tienen un **límite de intentos por cliente** (registrarse, iniciar sesión,
pedir la recuperación de la contraseña, y verificar el email o pedir otro enlace de verificación):
al superarlo responden `429 TOO_MANY_REQUESTS`.

## Estado del servicio

| Método | Ruta | Acceso | Qué hace |
|---|---|---|---|
| `GET` | `/health` | pública | Estado del servicio, si la base responde y la versión en ejecución (`0.2.0` en un release, `dev-<sha>` en una imagen de desarrollo, `dev` en un build local). `503` si la base no responde |

## Usuarios y autenticación

| Método | Ruta | Acceso | Qué hace |
|---|---|---|---|
| `POST` | `/users` | pública | Registrarse con email y contraseña. Devuelve un JWT. La cuenta queda con el email sin verificar y, con el envío de emails habilitado, se le envía el enlace de verificación |
| `POST` | `/users/authenticate` | pública | Iniciar sesión. Devuelve un JWT. Un email sin cuenta, una contraseña incorrecta y una cuenta sin contraseña reciben la misma respuesta |
| `POST` | `/users/forgot-password` | pública | Pedir un enlace para restablecer la contraseña. Responde `200` exista o no la cuenta, y tarda lo mismo en los dos casos |
| `POST` | `/users/reset-password` | pública | Definir una contraseña nueva con el token del enlace, que vale una hora y una sola vez. Deja el email verificado e invalida las sesiones anteriores |
| `POST` | `/users/verify-email` | pública | Verificar el email con el token del enlace de verificación. El enlace sirve una vez y vence |
| `POST` | `/users/verification-email` | con sesión | Pedir otro enlace de verificación para la cuenta de la sesión. Deja sin efecto el anterior; a lo sumo uno por intervalo |
| `POST` | `/users/name` | con sesión | Elegir el nombre de la cuenta de la sesión, recuperada con Google cuando su email no estaba verificado. Único, como al crear una cuenta con Google; solo mientras el nombre está por elegir |
| `POST` | `/auth/google/verify` | pública | Validar un access token de Google. Devuelve un JWT si la cuenta existe, o el perfil para completar el registro. Si hay una cuenta con el mismo email sin Google, la vincula, le quita la contraseña y deja el email verificado; si ese email no estaba verificado, `user.name_required` indica que el dueño debe elegir su nombre (y `profile` trae el de Google) |
| `POST` | `/auth/google/register` | pública | Crear la cuenta de un usuario nuevo de Google, con el nombre que elige |
| `GET` | `/users/{user_id}` | en el handler: solo la propia cuenta, o cualquiera para un `admin` | El perfil de una cuenta |
| `GET` | `/users/{user_id}/events` | en el handler: solo la propia cuenta | Los eventos en los que participa. Con `scope=all`, también los que organiza (incluso en `creation`), con su rol y el estado personal; un `admin` puede pedirlo sobre otra cuenta |

## Eventos

| Método | Ruta | Acceso | Qué hace |
|---|---|---|---|
| `GET` | `/events` | sesión opcional | Listar eventos. Parámetros: `page`, `limit` (1–100), `stage` y `q` (busca por nombre o por organizador). Nunca devuelve eventos en `creation` |
| `GET` | `/events/{event_id}` | sesión opcional | El detalle de un evento. `include_stats=true` agrega la cantidad de participantes y la duración |
| `GET` | `/events/{event_id}/share` | sesión opcional | Metadatos para compartir el enlace del evento (Open Graph, Twitter) |
| `POST` | `/events` | con sesión | Crear un evento. El autor sale de la sesión |
| `PATCH` | `/events/{event_id}` | autor | Editar los datos del evento (nombre, descripción, organizador, cupo, color de portada). Solo en `creation` o `participation`, salvo el color de portada, que se cambia en cualquier etapa. El cupo no puede quedar por debajo de los inscritos. Las fechas no se editan aquí |
| `PATCH` | `/events/{event_id}/stage` | autor | Pasar a la etapa siguiente (`creation → participation → voting → results`, sin retroceder ni saltar). Exige `estimated_end_date` al entrar a `participation` o `voting`. Entrar a `voting` exige al menos 3 participantes con propuesta y `voting_config` (`m`, y opcionalmente los umbrales, `n`, la evaluación mínima por propuesta y la sanción): guarda la configuración y reparte las propuestas en la misma operación. Entrar a `results` exige al menos un ranking completo, y calcula y guarda el ranking |
| `PATCH` | `/events/{event_id}/estimated-end-date` | autor | Posponer la fecha estimada de cierre de la etapa. No se puede adelantar |
| `PATCH` | `/events/{event_id}/pause` | autor | Pausar o reanudar: invierte el estado actual. Un evento cancelado no se pausa ni se reanuda |
| `PATCH` | `/events/{event_id}/cancel` | autor | Cancelar el evento. Es irreversible |
| `POST` | `/events/{event_id}/reminders` | autor | Enviar un recordatorio a los pendientes: `file` en `participation` (inscritos sin propuesta) o `vote` en `voting` (evaluadores que no enviaron su ranking) |

## Inscripción

| Método | Ruta | Acceso | Qué hace |
|---|---|---|---|
| `POST` | `/events/{event_id}/register` | con sesión | Inscribir en el evento a la cuenta de la sesión. No recibe nombre ni email y nunca crea una cuenta. Solo durante `participation`, con el evento sin pausar, con el email verificado y hasta completar el cupo. El autor no puede inscribirse en su propio evento |
| `GET` | `/events/{event_id}/participants` | autor | Los inscritos del evento, con su email y su rol en el evento |

## Propuestas

| Método | Ruta | Acceso | Qué hace |
|---|---|---|---|
| `POST` | `/events/{event_id}/participant/{participant_id}/attachment` | el propio participante | Subir la propuesta: `multipart/form-data` con `file` y una `description` opcional (hasta 1000 caracteres). Una por participante, solo durante `participation`. El tipo se reconoce por el contenido del archivo y tiene que coincidir con el declarado |
| `GET` | `/events/{event_id}/attachments` | con sesión | Las propuestas del evento, con su enlace de descarga. El autor del evento y un `admin` reciben todas; cualquier otro usuario, solo las propias |
| `GET` | `/attachments/{attachment_id}/download` | en el handler: el dueño de la propuesta, el autor del evento, un `admin`, o quien la tiene asignada para evaluar en `voting` o `results` | Descargar el archivo, siempre como adjunto. Pasa por la api. Para quien evalúa, el archivo llega con un nombre neutro (`propuesta-{n}.{ext}`), nunca con el original |
| `DELETE` | `/attachments/{attachment_id}` | en el handler: solo el dueño de la propuesta | Eliminar la propia propuesta para poder subir otra. Solo durante `participation` |

## Votación

| Método | Ruta | Acceso | Qué hace |
|---|---|---|---|
| `GET` | `/events/{event_id}/voting-config/preview` | autor | Antes de abrir la votación: los participantes, los que tienen propuesta (`k`) y si se puede abrir, el `m` mínimo, máximo y recomendado (`min(3, k − 1)`, `min(k − 1, 50)`, `min(8, k − 1)`), el tope del ajuste `n` (`max(1, ⌊k/10⌋)`), la `n` recomendada para cada `m` y los valores por defecto |
| `GET` | `/events/{event_id}/voting-config` | autor | La configuración que se aplicó al abrir la votación, con la `n` recomendada para su `k` y su `m`. `404 CONFIG_NOT_FOUND` si la votación todavía no se abrió |
| `POST` | `/events/{event_id}/voting-config` | autor | Obsoleta: la configuración se envía con el cambio de etapa a `voting` (`PATCH /events/{event_id}/stage` con `voting_config`). Valida las mismas cotas: `m` de `min(3, k − 1)` a `k − 1`, nunca más de 50, y `n` hasta su tope |
| `POST` | `/events/{event_id}/generate-assignments` | autor | Obsoleta: abrir la votación ya reparte las propuestas, así que siempre responde `409 ASSIGNMENTS_EXIST` |
| `GET` | `/events/{event_id}/participants/{participant_id}/assignment` | el propio participante | Las propuestas que le tocó ordenar, sin datos de su autor, y cuántos conflictos de interés declaró y puede declarar. Solo en `voting` o `results` |
| `POST` | `/events/{event_id}/participants/{participant_id}/conflicts` | el propio participante | Declarar un conflicto de interés (`institutional` o `personal`) con una propuesta de su asignación, durante `voting` y antes de enviar el ranking, hasta `max(1, ⌊m/4⌋)`. La reemplaza en el momento por una de las que tienen menos evaluadores, o la quita si no hay ninguna; responde la asignación nueva, `replaced` y los conflictos declarados y su tope |
| `PUT` | `/events/{event_id}/participants/{participant_id}/vote-draft` | el propio participante | Guardar un ranking parcial. No se valida; cada guardado reemplaza al anterior |
| `GET` | `/events/{event_id}/participants/{participant_id}/vote-draft` | el propio participante | El borrador guardado. `404 DRAFT_NOT_FOUND` cuando todavía no hay |
| `POST` | `/events/{event_id}/participants/{participant_id}/ranking-votes` | el propio participante | Enviar el ranking: cada propuesta asignada una sola vez, con posiciones de 1 a la cantidad de propuestas de la asignación (`m`, o menos tras un conflicto sin reemplazo). Reenviarlo durante `voting` reemplaza el anterior |
| `GET` | `/events/{event_id}/distributed-results` | sesión opcional | El ranking oficial (ajustado) guardado y la cantidad de participantes. Solo el autor del evento y los administradores reciben además el ranking global, el total de evaluaciones y las propuestas sin posición con el motivo; el dueño de una propuesta ve la suya completa; el resto recibe solo las propuestas con posición. Solo en `results`. `404 RESULTS_NOT_CALCULATED` si todavía no hay nada guardado |
| `POST` | `/events/{event_id}/distributed-results/recalculate` | autor | Recalcular el ranking y guardarlo. Solo en `results`. Responde como el `GET` para el autor, más la calidad de cada evaluador |
| `GET` | `/events/{event_id}/voting-statistics` | autor | El avance de la votación: sus conteos, la fracción de asignaciones completas (entre 0 y 1), quién envió su ranking y los conflictos de interés declarados por propuesta y motivo, sin quién los declaró |

> El ranking se calcula una vez, cuando el evento entra a `results`, y `GET /distributed-results`
> solo lo lee; el recálculo lo vuelve a calcular con las reglas vigentes. La calidad de cada
> evaluador se mide contra el consenso sin sus propios votos, y el ranking global se calcula sin
> los votos de los evaluadores con calidad menor o igual al umbral malo: `vote_count` y
> `total_votes` cuentan solo los votos que quedan. Las propuestas con el mismo puntaje comparten la
> posición (`global_rank`, y `adjusted_rank` si además se mueven lo mismo): ni el identificador ni
> la cantidad de votos desempatan. Es público, pero no lo son las propuestas que quedaron sin posición (por no evaluar
> o sin votos), el total de evaluaciones ni la calidad de cada evaluador; el avance de la votación
> lo ven solo el autor del evento y los administradores.

## Notificaciones

| Método | Ruta | Acceso | Qué hace |
|---|---|---|---|
| `GET` | `/notifications` | con sesión | Las notificaciones propias de los últimos 90 días, de la más reciente a la más antigua. Paginadas con `limit` (hasta 50) y el cursor `before` |
| `GET` | `/notifications/unread-count` | con sesión | Cuántas notificaciones propias faltan leer |
| `PATCH` | `/notifications/{notification_id}/read` | con sesión | Marcar una notificación propia como leída. Una ajena o inexistente responde `404 NOTIFICATION_NOT_FOUND` |
| `POST` | `/notifications/read-all` | con sesión | Marcar todas las propias como leídas |

## Errores

La api no tiene una única forma de error. La mayoría de las operaciones responde:

```json
{ "error": "Mensaje legible", "code": "CODIGO_ESTABLE", "details": "opcional" }
```

`code` es el identificador estable: conviene comparar con él, no con el mensaje. `details` solo
trae el detalle de validación de los datos recibidos, nunca el texto de un error interno. Quedan
otras formas:

| Dónde | Forma |
|---|---|
| Los controles de autenticación y de permisos (`400`, `401`, `403` antes del handler) | `{"error": "UNAUTHORIZED", "message": "..."}` — aquí `error` lleva el código |
| Algunas operaciones de votación | `{"error": "..."}`, sin `code` |
| `/health` | `{"status", "service", ...}` |
| Una regla que controla un trigger de la base | un `500` genérico |

Las respuestas correctas en general envuelven el contenido en `data`. Las excepciones: crear un
evento responde `{event}`, las operaciones de usuario `{user}`, la asignación
`{assignment, event_name, participant_id}`, y enviar un ranking o registrarse con Google responden
sin envoltorio.
