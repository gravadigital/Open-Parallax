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
| umbral de buen evaluador | número | sí | entre 0 y 1; 0,7 por defecto; supera al malo por al menos 0,1 | no | #655 |
| umbral de mal evaluador | número | sí | entre 0 y 1; 0,45 por defecto | no | #655 |
| magnitud del ajuste (n) | número | sí | 1 a 10 y no más que max(1, ⌊k/10⌋) al abrir; por defecto, la n recomendada para k y m (VOT-04) | no | #655 |
| sanción a quien no evalúa | enum | sí | exclusion (por defecto) o penalty | no | initial |
| penalización | número | sí | 1 a 100 puestos; max(10, 2·n) por defecto | no | #655 |

## Relationships

- Una Configuración de votación pertenece a un Evento.

## Removal

Nunca.
