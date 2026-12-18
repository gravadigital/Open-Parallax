---
entity: Resultados
tables: [voting_results]
describes: Los rankings calculados de un evento y la calidad de sus evaluadores
---

# Resultados

## Attributes

| Attribute | Type | Required | Constraints | Personal data | Origin |
|---|---|---|---|---|---|
| evento | referencia | sí | uno por evento; se reemplaza al recalcular | no | initial |
| ranking global (G) | texto | sí | por propuesta: puntaje MBC, posición (la comparten las que tienen el mismo puntaje), los votos que cuentan en G, posición media sobre esos votos, si quedó sin evaluar | no | #656 |
| calidad de los evaluadores (Q) | texto | sí | por evaluador que completó su ranking y tiene con qué compararse (RES-03) | no | #656 |
| ranking ajustado (G′) | texto | sí | por propuesta: posición ajustada (la comparten las que comparten la posición en G y se mueven lo mismo), ajuste y su motivo (buen evaluador, mal evaluador, no evaluó), si quedó excluida | no | #656 |
| participantes (evaluadores con asignación) | número | sí | mayor que 0 | no | initial |
| votos | número | sí | 0 o más: los que cuentan en G | no | #656 |
| propuestas por evaluador (m) | número | sí | — | no | initial |
| fecha de cálculo | fecha y hora | sí | — | no | initial |

Los resultados guardados conservan su forma y sus valores: el cálculo de #656 vale para los eventos que pasan a Resultados desde entonces y para cada recálculo (DEC-46).

## Relationships

- Un registro de Resultados pertenece a un Evento.

## Removal

Nunca.
