---
prefix: EVE
name: Organización de eventos
surfaces: [Web]
covers: Crear un evento público o privado, editarlo, avanzarlo por sus etapas, posponer sus cierres, pausarlo, cancelarlo, recordar a los pendientes e invitar a uno privado
entities: [Evento, Inscripción, Invitación]
last_requirement: EVE-19
last_failure: EVE-E29
---

# EVE — Organización de eventos

## Requirements

| ID | Requirement | Actor | Origin |
|---|---|---|---|
| EVE-01 | Un usuario con sesión crea un evento con nombre (3 a 200 caracteres), descripción (10 a 2000), organizador opcional, cupo (1 a 100, 20 por defecto), color de portada (uno de 16, «lavender» por defecto), categoría (una de 10, «Otra» por defecto) y visibilidad (pública, por defecto, o privada), que no se cambia después; el evento nace en Creación y su autor queda registrado como creador; uno privado nace con su enlace de invitación | U-03 | #782 |
| EVE-02 | En la web, la creación es un asistente de tres pasos (identificación, cupo, revisión) que guarda un borrador en el navegador; el primer paso pide además si el evento es público o privado y su categoría, elegida entre las 10 con su ícono, y la revisión los muestra; al crear lleva a la gestión del evento con el aviso «Evento creado. Cuando esté listo, abre la inscripción.» | U-03 | #782 |
| EVE-03 | El evento tiene fecha de inicio y de fin: el inicio es hoy (el día local del servidor) o después y la duración va de 1 a 365 días. La web no las pide: envía como inicio el día siguiente y como fin el posterior | — | initial |
| EVE-04 | El nombre de un evento es único entre todos los eventos, también los que están en Creación y quien crea no puede ver (comparación exacta: distingue mayúsculas y espacios). Es la única señal aceptada de que un evento oculto existe | — | #654 |
| EVE-05 | El autor edita nombre, descripción, organizador, categoría y cupo mientras el evento está en Creación o Participación, también con el evento pausado o cancelado, y el color de portada en cualquier etapa; el cupo no puede quedar por debajo de los inscritos | U-03 | #782 |
| EVE-06 | El autor avanza el evento una etapa por vez: Creación → Participación → Votación → Resultados, sin saltos ni retrocesos | U-03 | initial |
| EVE-07 | Abrir la inscripción (pasar a Participación) y abrir la votación piden una fecha estimada de cierre de hoy (el día UTC) en adelante, que se muestra a los participantes. La web exige una fecha posterior a hoy («Elige una fecha posterior a hoy.»): al abrir la inscripción propone 3, 7 o 14 días; al abrir la votación, 7 días en un selector de fecha | — | initial |
| EVE-08 | El autor pospone la fecha estimada de cierre de la etapa en curso (Participación o Votación); nunca la adelanta mientras ese cierre no pasó (si ya pasó, acepta cualquier fecha de hoy en adelante), y acepta la misma fecha. La web exige una fecha posterior al cierre actual y propone 3, 7 o 14 días después de él | U-03 | initial |
| EVE-09 | El autor pausa y reanuda el evento; mientras está pausado nadie se inscribe ni sube propuestas (la api sigue aceptando ediciones, cambios de etapa y de cierre, eliminación de propuestas y rankings). Un evento cancelado no se pausa ni se reanuda: si estaba pausado, queda pausado | U-03 | initial |
| EVE-10 | El autor cancela el evento, sin vuelta atrás; la api lo permite pero la web no ofrece la acción. Cancelado, el evento sigue aceptando inscripciones, propuestas y su eliminación, rankings, cambios de etapa, ediciones y cambios del cierre | U-03 | initial |
| EVE-11 | El autor envía un recordatorio a los pendientes: en Participación, a los inscritos sin propuesta; en Votación, a los evaluadores sin ranking. No con el evento pausado o cancelado | U-03 | initial |
| EVE-12 | En la web, el autor gestiona el evento en una pantalla con las métricas (inscritos, propuestas, rankings enviados, cierre), la tabla de participantes (en Participación y Votación) con su email, su propuesta para descargar y si votó, y el paso siguiente de la etapa; otro usuario que entra ahí ve «No tienes permiso para gestionar este evento» | U-03 | initial |
| EVE-13 | Un administrador hace por la api todo lo que hace el autor, en cualquier evento | U-04 | initial |
| EVE-14 | En la web, avanzar de etapa, posponer el cierre y enviar recordatorios se deshabilitan con el evento pausado, con el aviso «El evento está pausado. Los participantes no pueden inscribirse, subir propuestas ni votar hasta que lo reanudes.»; el cierre se edita solo en Participación y Votación | — | initial |
| EVE-15 | En la web, la gestión de un evento cancelado es un estado final: sin participantes, estadísticas, paso siguiente, recordatorios, compartir, invitaciones ni edición del cierre; editar solo cambia el color, con «El evento está cancelado: solo puedes cambiar el color de portada.» | — | #156 |
| EVE-16 | Un evento privado tiene un enlace de invitación con un código secreto: quien lo abre, con o sin sesión, ve el evento y sus resultados como los de uno público y puede inscribirse con las reglas de INS-03. El autor y los administradores lo ven y lo copian en cualquier etapa | U-03 | #156 |
| EVE-17 | El autor regenera el enlace de invitación en cualquier etapa: el anterior deja de dar acceso; los inscritos y las cuentas de la lista de invitados conservan el suyo. El enlace no vence | U-03 | #156 |
| EVE-18 | El autor agrega emails a la lista de invitados de un evento privado, varios a la vez, y los quita, mientras el evento está en Creación o Participación (también pausado), hasta el **máximo de invitados por evento**; agregar uno que ya está no cambia nada. Una cuenta con su email verificado en la lista, sin distinguir mayúsculas, ve el evento y puede inscribirse. Quitar un email no le quita el acceso a quien ya se inscribió. La lista la ven solo el autor y los administradores | U-03 | #156 |
| EVE-19 | En la web, la gestión de un evento privado muestra «Invitaciones»: el enlace de invitación para copiar, «Regenerar enlace» con una confirmación que avisa que el anterior deja de funcionar, y la lista de invitados, con si se les envió el aviso, para agregar emails y quitarlos en Creación y Participación | U-03 | #156 |

## Failure conditions

| ID | Condition | Result | Origin |
|---|---|---|---|
| EVE-E1 | Faltan datos o no cumplen sus límites (nombre, descripción, etapa, tipo de recordatorio, configuración de votación —aunque la etapa pedida no sea Votación—; al editar, también el cupo, el organizador de hasta 200 caracteres y que venga al menos un campo; al posponer, la fecha estimada) | `400 INVALID_PAYLOAD` o `VALIDATION_FAILED`, con el detalle | initial |
| EVE-E2 | La fecha de inicio o de fin no tiene formato `AAAA-MM-DD` | `400 INVALID_START_DATE` o `INVALID_END_DATE` | initial |
| EVE-E3 | La fecha de inicio está en el pasado | `400 PAST_START_DATE` | initial |
| EVE-E4 | El fin es anterior al inicio, o la duración es menor a 1 día o mayor a 365 | `400 INVALID_DATE_RANGE`, `DURATION_TOO_SHORT` o `DURATION_TOO_LONG` | initial |
| EVE-E5 | Al crear, el cupo está fuera de 1 a 100 (al editar es EVE-E1) | `400 INVALID_MAX_PARTICIPANTS` o `MAX_PARTICIPANTS_LIMIT_EXCEEDED` | initial |
| EVE-E6 | El color de portada no es uno de los 16 | `400 INVALID_COVER_COLOR` | initial |
| EVE-E7 | Ya existe un evento con ese nombre, también uno en Creación ajeno | `409 DUPLICATE_EVENT_NAME`; la web vuelve al primer paso: «Ya existe un evento con este nombre. Elige otro.» | #654 |
| EVE-E8 | El usuario de la sesión ya no existe, o la sesión no trae una identidad legible | `401 USER_NOT_FOUND`, o `500 INVALID_TOKEN` si la identidad no se puede leer | initial |
| EVE-E9 | Se edita nombre, descripción, organizador, categoría o cupo fuera de Creación y Participación | `409 INVALID_UPDATE_STAGE`, con la etapa actual | #782 |
| EVE-E10 | El cupo nuevo es menor que los inscritos, contando a quien se inscribe mientras se edita | `400 MAX_PARTICIPANTS_BELOW_REGISTERED`, con la cantidad actual | #752 |
| EVE-E11 | La etapa pedida no existe (o, al cambiar el cierre, no es Participación ni Votación), o no es la siguiente | `400 INVALID_STAGE`, con las etapas válidas, o `400 INVALID_TRANSITION`, con la etapa actual y la pedida | initial |
| EVE-E12 | Falta la fecha estimada de cierre, no tiene formato `AAAA-MM-DD` o es anterior a hoy (el día UTC) | `400 MISSING_ESTIMATED_DATE`, `INVALID_DATE_FORMAT` o `INVALID_ESTIMATED_DATE` | initial |
| EVE-E13 | Se cambia el cierre de una etapa que no es la actual | `400 INVALID_STAGE_FOR_EDIT`, con la etapa actual y la pedida | initial |
| EVE-E14 | La fecha nueva adelanta el cierre, y ese cierre todavía no pasó | `400 CANNOT_ADVANCE_DEADLINE`, con el cierre actual y el pedido; la web: «El cierre solo se puede posponer…» | initial |
| EVE-E15 | El evento ya está cancelado | `409 ALREADY_CANCELLED` | initial |
| EVE-E16 | Se pausa o se reanuda un evento cancelado | `409 EVENT_CANCELLED` | initial |
| EVE-E17 | Se envía un recordatorio con el evento pausado o cancelado | `409 EVENT_PAUSED_OR_CANCELLED` | initial |
| EVE-E18 | El tipo de recordatorio no corresponde a la etapa (propuesta en Participación, ranking en Votación) | `409 INVALID_EVENT_STAGE`, con la etapa actual | initial |
| EVE-E19 | No hay pendientes a quienes recordar | `409 NO_PENDING_RECIPIENTS` | initial |
| EVE-E20 | Quien no es el autor ni un administrador intenta gestionar un evento que puede ver | `403 FORBIDDEN` (`{error, message}`) | #654 |
| EVE-E21 | El identificador del evento falta o no es válido. Se controla antes de buscar el evento (EVE-E22), del permiso y de la etapa; en las operaciones del propio inscrito, también el del participante (INS-E18) | `400 MISSING_EVENT_ID` o `INVALID_EVENT_ID` (al subir la propuesta, ver la asignación, enviar el ranking y guardar o ver el borrador, `INVALID_EVENT_ID` también si falta); en las operaciones de gestión, que controlan el permiso del autor, `400 BAD_REQUEST` (`{error, message}`), salvo para un administrador, que recibe el código de la operación | #715 |
| EVE-E22 | El evento no existe; está en Creación y quien llama no es su autor ni un administrador; o es privado y quien llama no es su autor, un administrador ni un inscrito, no trae el código de invitación vigente y su cuenta no tiene el email verificado en la lista de invitados. Se controla antes que el permiso y que la etapa, en toda operación sobre el evento: uno oculto responde lo mismo que uno inexistente | `404 EVENT_NOT_FOUND` (en el borrador de voto, `404 ASSIGNMENT_NOT_FOUND`, VOT-E9); en las operaciones de gestión, un administrador recibe el código de la operación | #156 |
| EVE-E23 | Falla interna al leer o guardar | `500 DB_CREATE_ERROR`, `DB_UPDATE_ERROR`, `UPDATE_ERROR`, `CANCEL_ERROR`, `RETRIEVAL_ERROR` o `PARTICIPANT_CHECK_ERROR` | initial |
| EVE-E24 | Al crear el evento, el organizador supera los 200 caracteres (la creación no lo controla y la base lo rechaza) | `500 DB_CREATE_ERROR` | initial |
| EVE-E25 | Se edita la visibilidad de un evento | `400`, con el detalle; no cambia nada | #156 |
| EVE-E26 | Los emails que se agregan dejarían la lista por encima del **máximo de invitados por evento**, también con agregados simultáneos | `400`, con el máximo y la cantidad actual; no se agrega ninguno | #156 |
| EVE-E27 | Se agregan o quitan emails de la lista fuera de Creación y Participación, o con el evento cancelado | `409`, con la etapa actual; no cambia nada | #156 |
| EVE-E28 | Se regenera el enlace de invitación o se edita la lista de invitados de un evento público | `409`; no cambia nada | #156 |
| EVE-E29 | Al crear o editar el evento, la categoría no es una de las 10 | `400 INVALID_CATEGORY`; no cambia nada | #782 |
