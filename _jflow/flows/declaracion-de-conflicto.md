---
flow: declaracion-de-conflicto
requirements: [VOT-15, VOT-16, VOT-17, VOT-18, VOT-E22, VOT-E23, VOT-E24, VOT-E25, VOT-E26, GAR-28, GAR-29]
modules: [api.vote]
---

# Declaración de un conflicto de interés

El evaluador declara un conflicto de interés con una propuesta de su asignación y recibe otra en su lugar, antes de enviar su ranking.

| # | From → To | What happens | Operation / table | Rules |
|---|---|---|---|---|
| 1 | web → api.vote | El evaluador elige el motivo y confirma en el diálogo de la propuesta | `declareConflict` | VOT-18, VOT-15 |
| 2 | api.vote → base | En una transacción: bloquea la fila del evento en modo compartido y comprueba que siga en Votación (si el autor lo publicó, se rechaza con VOT-E22); toma el bloqueo de conflictos del evento, así dos declaraciones del mismo evento eligen el reemplazo una después de la otra; bloquea la asignación y comprueba que no esté completa (VOT-E24), que tenga la propuesta (VOT-E25) y que no llegó al tope (VOT-E23) | `events` (`FOR SHARE`), `pg_advisory_xact_lock`, `assignments` (`FOR UPDATE`) | GAR-29 |
| 3 | api.vote → base | Cuenta los evaluadores de cada propuesta y elige el reemplazo entre las que tienen menos, sin la propia, las asignadas ni las de conflictos anteriores; sin reemplazo, la propuesta sale si quedan al menos dos y la del conflicto conserva algún evaluador (si no, VOT-E26) | `assignments`, `attachments`, `conflict_declarations` | VOT-15, DEC-50, DEC-51 |
| 4 | api.vote → base | Guarda el conflicto, cambia la asignación (el reemplazo toma el número de la que salió) y el borrador; los triggers rechazan un conflicto o una asignación que rompan las reglas | `conflict_declarations`, `assignments`, `vote_drafts` | VOT-16, GAR-28, GAR-02 |
| 5 | web → api.vote | La página vuelve a leer la asignación y el borrador y avisa si hubo reemplazo | `getAssignment`, `getVoteDraft` | VOT-06, VOT-18 |
| 6 | web → api.vote | El autor del evento ve en la gestión los conflictos por propuesta y motivo, sin quién los declaró | `getVotingStatistics` | VOT-17 |
