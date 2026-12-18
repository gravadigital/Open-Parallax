---
flow: inscripcion
requirements: [INS-01, INS-03, INS-E2, INS-E3, INS-E5, INS-E6, INS-E21, INS-E22, INS-E24, INV-17, GAR-12, GAR-25, GAR-30, NOT-05, NOT-06]
modules: [api.event, api.participant, api.notification]
---

# Inscripción en un evento

La cuenta de la sesión se inscribe, si tiene el email verificado; la inscripción nunca crea una cuenta.

| # | From → To | What happens | Operation / table | Rules |
|---|---|---|---|---|
| 1 | web → api.event | Inscripción, con la sesión del usuario y, si entró por el enlace de invitación de un evento privado, su código (`X-Invitation-Code`) | `registerParticipant` | INS-01, INS-E21, EVE-16 |
| 2 | api.event | Se valida que el evento exista y sea visible (uno privado, con el código vigente o para un inscrito o una cuenta con su email verificado en la lista), la etapa y que no esté pausado | `events`, `event_invitations` | INS-03, EVE-E22 |
| 3 | api.event → api.participant | Se lee la cuenta de la sesión | `users` | INS-01, GAR-19 |
| 4 | api.event | Se valida que no sea el autor; en un evento privado, que un administrador traiga el código vigente o tenga su email verificado en la lista (INS-E24); que no esté inscrito, que tenga el email verificado y que haya cupo | `event_participants`, `users`, `event_invitations` | INS-03, INS-E22, INS-E24, GAR-19 |
| 5 | api.event → base | En una transacción, se bloquea la fila del evento, se vuelve a comprobar que siga en Participación, que no esté pausado, en uno privado el acceso (el código vigente o el email verificado en la lista: un código regenerado o un email quitado mientras tanto lo rechaza), que la cuenta no esté inscrita y que haya cupo, y se registra la inscripción; otra inscripción, una edición del cupo, una pausa, la apertura de la votación, la regeneración del código o un cambio de la lista del mismo evento espera a que termine | `events`, `event_participants`, `event_invitations` | INS-E2, INS-E3, INS-E5, INS-E6, INV-17, GAR-12, GAR-25, GAR-30 |
| 6 | api.event → api.notification | Confirmación al inscrito y aviso al autor, sumado a su aviso sin leer del mismo evento | `notifications` (`registration_confirmed`, `participant_registered`) | NOT-05, NOT-06 |
