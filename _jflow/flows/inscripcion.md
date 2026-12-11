---
flow: inscripcion
requirements: [INS-01, INS-03, INS-E2, INS-E3, INS-E5, INS-E6, INS-E21, INS-E22, GAR-12, GAR-25, NOT-05, NOT-06]
modules: [api.event, api.participant, api.notification]
---

# Inscripción en un evento

La cuenta de la sesión se inscribe, si tiene el email verificado; la inscripción nunca crea una cuenta.

| # | From → To | What happens | Operation / table | Rules |
|---|---|---|---|---|
| 1 | web → api.event | Inscripción, con la sesión del usuario | `registerParticipant` | INS-01, INS-E21 |
| 2 | api.event | Se valida que el evento exista y sea visible, la etapa y que no esté pausado | `events` | INS-03, EVE-E22 |
| 3 | api.event → api.participant | Se lee la cuenta de la sesión | `users` | INS-01, GAR-19 |
| 4 | api.event | Se valida que no sea el autor, que no esté inscrito, que tenga el email verificado y que haya cupo | `event_participants`, `users` | INS-03, INS-E22, GAR-19 |
| 5 | api.event → base | En una transacción, se bloquea la fila del evento, se vuelve a comprobar que siga en Participación, que no esté pausado, que la cuenta no esté inscrita y que haya cupo, y se registra la inscripción; otra inscripción, una edición del cupo, una pausa o la apertura de la votación del mismo evento espera a que termine | `events`, `event_participants` | INS-E2, INS-E3, INS-E5, INS-E6, GAR-12, GAR-25 |
| 6 | api.event → api.notification | Confirmación al inscrito y aviso al autor, sumado a su aviso sin leer del mismo evento | `notifications` (`registration_confirmed`, `participant_registered`) | NOT-05, NOT-06 |
