---
prefix: RES
name: Resultados
surfaces: [Web]
covers: Calcular el ranking por Modified Borda Count, medir la calidad de cada evaluador, ajustar el ranking oficial y publicarlo
entities: [Resultados, Asignación, Voto, Propuesta]
last_requirement: RES-13
last_failure: RES-E7
---

# RES — Resultados

## Requirements

| ID | Requirement | Actor | Origin |
|---|---|---|---|
| RES-01 | Al pasar el evento a Resultados se calculan y guardan los resultados junto con el cambio de etapa, y solo si al menos un evaluador completó su ranking; si no se puede o el cálculo falla, el evento sigue en Votación, sin resultados guardados y sin avisos | — | #658 |
| RES-02 | El ranking global G ordena las propuestas por su puntaje MBC, el promedio de (m − posición) / (m − 1) sobre los votos que recibió, de 0 a 1; los empates se ordenan por identificador. Una propuesta sin votos no tiene posición: se marca como no evaluada y va al final | — | initial |
| RES-03 | Quien no completó su ranking no es evaluador: sus votos se descartan. A cada evaluador se le mide la calidad Q = 1 − Σ\|posición que dio − posición relativa en G\| / ⌊m²/2⌋, de 0 (orden inverso al consenso) a 1 | — | initial |
| RES-04 | El ranking ajustado G′ es el oficial: la propuesta de un evaluador con Q mayor o igual al umbral bueno sube n puestos, y la de uno con Q menor o igual al umbral malo baja n, respecto de las propuestas que no se mueven. La de quien no evaluó se excluye (sanción exclusión) o baja los puestos de la penalización (sanción penalización) | — | initial |
| RES-05 | Cualquiera, sin sesión, ve los resultados de un evento en Resultados: G′ con las propuestas que tienen posición, con el autor y el nombre del archivo de cada una, su puntaje, votos y posición media, la cantidad de participantes y la configuración si la pide. Las propuestas sin posición en G′ (sin votos o excluidas por no evaluar) solo las ven el autor y los administradores (todas) y el dueño de cada una (la suya). El ranking G y el total de evaluaciones solo los ven el autor y los administradores; el ajuste de cada propuesta, su motivo y si quedó excluida, ellos (de todas) y el dueño de cada propuesta (de la suya); la calidad Q de los evaluadores no se publica | U-01 | #653 |
| RES-06 | El autor o un administrador recalcula los resultados de un evento en Resultados, y ve la calidad de cada evaluador | U-03 | #642 |
| RES-07 | En la web, en la página del evento en Resultados el inscrito ve su fila marcada «Tú» y, si completó su ranking, ese ranking solo para leer (el que guardó el navegador al enviarlo o, si no está, el último borrador); en sus eventos ve «Puesto N de M». En la gestión, si faltan los resultados, se recalculan | U-02 | initial |
| RES-08 | En la web, si nadie envió su ranking, el diálogo «¿Cerrar votación y publicar?» explica que todavía no se puede publicar porque ningún evaluador envió su ranking, y solo ofrece «Seguir esperando» | U-03 | #658 |
| RES-09 | En la web, la página del evento en Resultados muestra a quien no ve el detalle solo las propuestas con posición y, en el resumen, la cantidad de participantes; el autor y los administradores ven además las propuestas sin posición, separadas en «Sin evaluaciones» y «Fuera del ranking», y el resumen con las evaluaciones; el dueño de una propuesta sin posición la ve en su grupo, marcada «Tú» | U-01 | #653 |
| RES-10 | Con evaluadores que no distinguen propuestas a menos de un décimo de la tabla, el desvío cuadrático medio del puesto de una propuesta en G y en G′ respecto de su orden por mérito no supera 0,2·k/√m si todos evalúan honestamente, ni 0,4·k/√m (DEC-36) si un 10 % ordena al azar y un 5 % invierte el orden | — | #660 |
| RES-11 | Ordenar la asignación para perjudicar a las propuestas rivales (invertir el orden, mandar al final las que se perciben mejores que la propia, o solo la más cercana) no mejora, en promedio, el puesto de la propia propuesta en G′ respecto de evaluar honestamente | — | #660 |
| RES-12 | Con m = 8 y los umbrales por defecto, quien ordena al azar queda como mal evaluador al menos el 55 % de las veces y como bueno a lo sumo el 5 %; quien invierte el orden, como malo al menos el 95 %; y quien evalúa honestamente, como malo a lo sumo el 2 % (DEC-37) | — | #660 |
| RES-13 | No evaluar nunca deja la propia propuesta mejor que evaluar mal: con la exclusión queda fuera de G′, y con la penalización por defecto queda en G′ por debajo de donde quedaría si hubiera invertido el orden de su asignación (DEC-38) | — | #660 |

## Failure conditions

| ID | Condition | Result | Origin |
|---|---|---|---|
| RES-E1 | El evento no está en Resultados | `403` «Results can only be viewed in the results stage», con la etapa actual | #654 |
| RES-E2 | Los resultados todavía no se calcularon | `404`, con `error: RESULTS_NOT_CALCULATED` (el código va en `error`, sin `code`) y `message` | initial |
| RES-E3 | El identificador del evento falta o no es válido, o el evento no existe | `400` o `404` «Event not found» | initial |
| RES-E4 | Se recalcula un evento sin configuración de votación | `404` «Voting configuration not found» | initial |
| RES-E5 | Al recalcular, el cálculo o el guardado fallan, también porque ningún evaluador completó su ranking (solo pasa en un evento que llegó a Resultados antes de DEC-12, con solo rankings parciales) | `500` «Failed to calculate results»; el resultado guardado queda como estaba | #717 |
| RES-E6 | Se pasa a Resultados y ningún evaluador completó su ranking | `409 NO_COMPLETED_RANKINGS`; el evento sigue en Votación y no se avisa a nadie. La web: «Todavía no se puede publicar: ningún evaluador envió su ranking.» | #658 |
| RES-E7 | Al pasar a Resultados, el cálculo o el guardado de los resultados fallan | `500 RESULTS_CALCULATION_ERROR`; el evento sigue en Votación, sin resultados guardados y sin avisos. La web: «No pudimos publicar los resultados. Intenta de nuevo.» | #658 |

## Examples

- RES-02: con m = 3, una propuesta que recibió las posiciones 1, 1 y 2 suma (2 + 2 + 1) = 5 puntos sobre 3 votos · (3 − 1) = 6: MBC = 0,83.
- RES-03: con m = 3, ⌊m²/2⌋ = 4; quien ordenó sus tres propuestas al revés que G se desvía 2 + 0 + 2 = 4 y su Q es 0.
- RES-04: con n = 3 (30 propuestas y m = 8), la propuesta 5.ª en G de un evaluador con Q = 0,8 (umbral bueno 0,7) queda 2.ª en G′.
- RES-04: cuando la propuesta de un buen evaluador y la de uno malo apuntan al mismo puesto, la que sube queda antes, como queda antes de una que no se mueve, y la que baja, después: con n = 1, si la 1.ª en G baja y la 2.ª y la 3.ª suben, la 1.ª y la 3.ª apuntan las dos al 2.º puesto, y G′ queda 2.ª, 3.ª, 1.ª. Si la 2.ª no se moviera, las tres apuntarían al 2.º puesto y G′ quedaría 3.ª, 2.ª, 1.ª.
