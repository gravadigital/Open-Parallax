---
flow: invitacion-a-evento-privado
requirements: [EVE-16, EVE-17, EVE-18, EVE-19, EVE-E26, EVE-E27, EVE-E28, NOT-13, NOT-11, INS-02, EXP-10, INV-18, GAR-30]
modules: [api.event, api.email]
---

# Invitación a un evento privado

El autor de un evento privado invita por su enlace de invitación o con la lista de invitados; el invitado entra al evento y se inscribe.

| # | From → To | What happens | Operation / table | Rules |
|---|---|---|---|---|
| 1 | web → api.event | El autor crea el evento privado: nace con su código de invitación | `createEvent` (`visibility: private`) → `events.invitation_code` | EVE-01, EVE-16 |
| 2 | web → api.event | En la gestión, el autor copia el enlace de invitación (`/events/{id}#invite={código}`) o lo regenera; regenerar bloquea la fila del evento y el anterior deja de valer | `getEvent`, `regenerateInvitationCode` → `events` (`FOR UPDATE`) | EVE-17, EVE-19, EVE-E28, GAR-30 |
| 3 | web → api.event | El autor agrega emails a la lista: api.event bloquea la fila del evento, controla la etapa y el máximo y guarda los nuevos (los que ya estaban no cambian) | `addInvitations` → `events` (`FOR UPDATE`), `event_invitations` | EVE-18, EVE-E26, EVE-E27, INV-18, GAR-30 |
| 4 | api.event → api.email | Si el evento está en Participación y no está cancelado, en segundo plano, se envía el email de invitación a cada invitado de la lista que todavía no lo recibió, marcando el envío antes de enviarlo (uno que no se pudo enviar queda pendiente). Al abrir la inscripción (Creación → Participación) se envía igual a los invitados sin aviso | `event_invitations.notified_at`, SMTP | NOT-13, NOT-11 |
| 5 | web → api.event | Quien abre el enlace de invitación ve la página del evento sin sesión: la web manda el código en `X-Invitation-Code`. El invitado por la lista abre el enlace común y, sin sesión, la web le ofrece «Iniciar sesión», que vuelve al evento | `getEvent` | EVE-16, EXP-10, EVE-E22 |
| 6 | web → api.event | «Participar» lleva a iniciar sesión o crear la cuenta y vuelve al evento con el mismo código; la inscripción lo vuelve a controlar al guardar | `registerParticipant` (flujo «Inscripción en un evento») | INS-02, INS-03, GAR-30 |
