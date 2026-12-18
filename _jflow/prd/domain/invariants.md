# Invariants

| ID | Rule | Entities | Applied in | Origin |
|---|---|---|---|---|
| INV-01 | Nadie evalúa su propia propuesta | Asignación, Propuesta | VOT | initial |
| INV-02 | Una asignación tiene m propuestas menos sus conflictos declarados sin reemplazo, todas del mismo evento | Asignación, Configuración de votación, Conflicto de interés | VOT | #657 |
| INV-03 | Un voto es sobre una propuesta asignada al evaluador, con una posición de 1 a la cantidad de propuestas de su asignación | Voto, Asignación | VOT | #657 |
| INV-04 | Un evaluador vota cada propuesta de su asignación a lo sumo una vez | Voto | VOT | initial |
| INV-05 | Un evaluador tiene a lo sumo una asignación por evento | Asignación | VOT | initial |
| INV-06 | Un evento tiene a lo sumo una configuración de votación y un registro de resultados | Configuración de votación, Resultados | VOT, RES | initial |
| INV-07 | La fecha de fin de un evento no es anterior a la de inicio, y la de inicio no se pone en el pasado | Evento | EVE | initial |
| INV-08 | Dos cuentas no comparten email, identidad de Google ni token de recuperación | Usuario | ACC | initial |
| INV-10 | Un evento no tiene más inscritos que su cupo | Evento, Inscripción | INS, EVE | initial |
| INV-11 | Dos eventos no tienen el mismo nombre | Evento | EVE | initial |
| INV-12 | Una asignación está completa si y solo si su evaluador votó todas sus propuestas, y el contador de votos de cada propuesta es la cantidad de sus votos | Asignación, Voto, Propuesta | VOT | initial |
| INV-13 | Un inscrito tiene a lo sumo una propuesta por evento | Propuesta | INS | #662 |
| INV-16 | Una asignación nunca incluye una propuesta con la que su evaluador declaró un conflicto, y tiene a lo sumo max(1, ⌊m/4⌋) conflictos declarados, todos antes de completar su ranking | Asignación, Conflicto de interés | VOT | #657 |
| INV-14 | Una inscripción nueva solo se crea para la cuenta de la sesión, y solo si esa cuenta tiene el email verificado | Inscripción, Usuario | INS | #639 |
| INV-15 | Una sesión emitida antes de que se defina la contraseña con el enlace de recuperación o se vincule Google a la cuenta no vale | Usuario | ACC | #639 |
| INV-17 | Una inscripción nueva en un evento privado solo se crea si, al guardarla, quien se inscribe trae el código de invitación vigente o tiene su email verificado en la lista de invitados del evento | Inscripción, Evento, Invitación | INS | #156 |
| INV-18 | La lista de invitados de un evento tiene a lo sumo el **máximo de invitados por evento** emails sin quitar | Invitación | EVE | #156 |
