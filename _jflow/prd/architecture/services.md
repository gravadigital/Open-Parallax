# Services

## Services

| Service | Type | Language | Surfaces | Exposes | Folder | Origin |
|---|---|---|---|---|---|---|
| api | service | go | — | HTTP | services/api | initial |
| web | frontend | react | Web | — | services/web | initial |

## Modules

### api

| Module | Entities | Responsibility | Origin |
|---|---|---|---|
| event | Evento, Inscripción, Invitación | Eventos y su ciclo de vida, inscripción, recordatorios, visibilidad; la Invitación, la visibilidad y el código de invitación de un evento privado, y el acceso a él en toda operación sobre el evento (también las de api.vote y api.attachment que leen el evento) | #156 |
| participant | Usuario | Cuentas, sesiones (JWT), login con Google, recuperación de contraseña, permisos | initial |
| attachment | Propuesta | Propuestas y sus archivos en el almacenamiento (local o S3) | initial |
| vote | Configuración de votación, Asignación, Voto, Borrador de voto, Resultados, Conflicto de interés | Configuración, reparto, conflictos de interés, rankings, cálculo de MBC, Q y G′ | #657 |
| notification | Notificación | Notificaciones dentro de la web y su retención | initial |
| email | — | Envío de emails por SMTP | initial |

## Interactions

| From → To | Purpose | Blocks | Origin |
|---|---|---|---|
| web → api | Todo lo que la web muestra o hace, por HTTP con la sesión del usuario | ACC, EVE, EXP, INS, VOT, RES, NOT, BAN | initial |
| api.event → api.vote | Abrir la votación (configuración y asignaciones) y calcular los resultados al pasar a Resultados | EVE, VOT, RES | initial |
| api.event → api.notification | Avisos de cambio de etapa, cancelación, pausa, cierre, inscripción y recordatorios | NOT | initial |
| api.event → api.email | Emails de cambio de etapa, cancelación, pausa, cierre, recordatorios y la invitación a un evento privado (NOT-13) | NOT | #156 |
| api.vote → api.notification | Aviso de ranking enviado | NOT | initial |
| api.participant → api.email | Emails de recuperación de contraseña y de verificación del email | ACC, NOT | #639 |
| api.attachment → api.vote | Descarga de una propuesta por el evaluador que la tiene asignada | INS, VOT | initial |
