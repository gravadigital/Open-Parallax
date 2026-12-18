---
entity: Configuración de votación
tables: [voting_configurations]
describes: Parámetros del reparto y del cálculo de resultados de un evento
---

# Configuración de votación

## Attributes

| Attribute | Type | Required | Constraints | Personal data | Origin |
|---|---|---|---|---|---|
| evento | referencia | sí | una por evento | no | initial |
| propuestas por evaluador (m) | número | sí | 1 a 50 en la base; al abrir, de min(3, k − 1) a min(k − 1, 50) (VOT-04, VOT-E21) | no | #655 |
| evaluaciones mínimas por propuesta | número | sí | min(3, m) por defecto; de 1 a 20 al abrir y no más que m | no | initial |
| exigencia con los evaluadores | enum | no | flexible, equilibrada o estricta; equilibrada por defecto al abrir. Vacía solo en configuraciones anteriores a #779 cuyos umbrales no eran 0,7 y 0,45 | no | #779 |
| umbral de buen evaluador | número | sí | el de la exigencia elegida, con los valores del deploy al abrir la votación; no cambia después (DEC-63) | no | #779 |
| umbral de mal evaluador | número | sí | el de la exigencia elegida, con los valores del deploy al abrir la votación; no cambia después (DEC-63) | no | #779 |
| magnitud del ajuste (n) | número | sí | 1 a 10 y no más que max(1, ⌊k/10⌋) al abrir; por defecto, la n recomendada para k y m (VOT-04) | no | #655 |
| sanción a quien no evalúa | enum | sí | exclusion (por defecto) o penalty | no | initial |
| penalización | número | sí | 1 a 100 puestos; max(10, 2·n) por defecto | no | #655 |

Las configuraciones existentes con umbrales 0,7 y 0,45 quedan con la exigencia equilibrada; las demás (por ejemplo, las de eventos abiertos antes de #655 con 0,6 y 0,3) quedan sin exigencia y conservan sus umbrales. Ningún resultado cambia.

## Relationships

- Una Configuración de votación pertenece a un Evento.

## Removal

Nunca.
