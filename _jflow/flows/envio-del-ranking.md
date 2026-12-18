---
flow: envio-del-ranking
requirements: [VOT-06, VOT-07, VOT-08, VOT-E10, VOT-E11, INS-09, NOT-07, GAR-29]
modules: [api.vote, api.attachment, api.notification]
---

# Evaluación y envío del ranking

El evaluador abre sus propuestas, arma el ranking con borradores y lo envía.

| # | From → To | What happens | Operation / table | Rules |
|---|---|---|---|---|
| 1 | web → api.vote | El evaluador pide su asignación: sus propuestas como «Propuesta N» (m, o menos tras un conflicto sin reemplazo, que declara con el flujo «Declaración de un conflicto de interés») | `getAssignment` | VOT-06 |
| 2 | web → api.attachment | Descarga cada propuesta asignada con un nombre neutro | `downloadProposal` | INS-09 |
| 3 | web → api.vote | Cada cambio de orden guarda el borrador | `saveVoteDraft` → `vote_drafts` | VOT-07 |
| 4 | web → api.vote | Envía el ranking completo | `submitRanking` | VOT-08 |
| 5 | api.vote → base | En una transacción: bloquea la fila del evento en modo compartido y comprueba que siga en Votación (si el autor lo publicó, se rechaza con VOT-E10 sin guardar nada); después bloquea la asignación y comprueba que cada propuesta del ranking siga asignada (un conflicto declarado mientras se enviaba la pudo sacar: VOT-E11), y luego las propuestas que toca el envío (las del ranking anterior y las del nuevo), en orden de identificador, para que dos envíos que actualizan sus contadores de votos no se bloqueen mutuamente; borra los votos anteriores e inserta los nuevos; los triggers validan cada voto, calculan su puntaje, actualizan el contador de votos de cada propuesta y marcan la asignación completa | `events` (`FOR SHARE`), `assignments` (`FOR UPDATE`), `attachments` (`FOR NO KEY UPDATE`, en orden de id), `votes` | GAR-23, VOT-E10, GAR-08, GAR-29, VOT-E11, GAR-03, GAR-04, GAR-14 |
| 6 | api.vote → api.notification | Confirmación al evaluador | `notifications` (`ranking_submitted`) | NOT-07 |
