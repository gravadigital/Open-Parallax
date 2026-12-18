---
flow: publicacion-de-resultados
requirements: [EVE-06, RES-01, RES-02, RES-03, RES-04, RES-05, RES-08, RES-E6, RES-E7, NOT-01]
modules: [api.event, api.vote, api.notification, api.email]
---

# Publicación de los resultados

El autor pasa el evento a Resultados: se calculan G, Q y G′ y se guardan; G′ queda público, G solo para el autor y los administradores, y Q no se publica.

| # | From → To | What happens | Operation / table | Rules |
|---|---|---|---|---|
| 1 | web → api.event | El autor publica (la web avisa si faltan rankings o hay propuestas sin evaluar, y no ofrece publicar si nadie envió su ranking) | `updateEventStage` (`stage: results`) | EVE-06, RES-08 |
| 2 | api.event → api.vote | Se calcula el consenso (MBC) con los votos de quienes completaron su ranking, la Q de cada evaluador contra el consenso sin sus votos, G sin los votos de los malos evaluadores (las propuestas con el mismo puntaje comparten la posición) y G′ sobre ese G, con la sanción a quien no evaluó; los umbrales son los guardados en la configuración al abrir la votación, no los del deploy de hoy | `votes`, `assignments`, `voting_configurations` | RES-02, RES-03, RES-04, DEC-63 |
| 3 | api.vote → base | La etapa y el resultado se guardan juntos, en una transacción con la fila del evento bloqueada en exclusiva: espera a los envíos de ranking en curso, que cuentan en el cálculo, y los que llegan mientras tanto se rechazan (VOT-E10); si no hay rankings completos (`409 NO_COMPLETED_RANKINGS`) o el cálculo o el guardado fallan (`500 RESULTS_CALCULATION_ERROR`), se deshace todo y el evento sigue en Votación | `events` (`FOR UPDATE`), `voting_results` | RES-01, RES-E6, RES-E7, GAR-06, GAR-17, GAR-23 |
| 4 | api.event → api.notification, api.email | Solo si el paso 3 se confirmó: aviso de cambio de etapa con el puesto de cada inscrito | `notifications` (`stage_changed`), email | NOT-01 |
| 5 | web → api.vote | Cualquiera lee los resultados: G′, y el detalle de los ajustes, G y el total de evaluaciones según quién pide | `getResults` | RES-05, GAR-15 |
