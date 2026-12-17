---
entity: Conflicto de interés
tables: [conflict_declarations]
describes: El conflicto que un evaluador declaró con una propuesta de su asignación, y la que la reemplazó
---

# Conflicto de interés

## Attributes

| Attribute | Type | Required | Constraints | Personal data | Origin |
|---|---|---|---|---|---|
| evento | referencia | sí | — | no | #657 |
| asignación | referencia | sí | — | no | #657 |
| evaluador | referencia | sí | el de la asignación | no | #657 |
| propuesta | referencia | sí | estaba en la asignación al declararlo; uno por asignación y propuesta | no | #657 |
| motivo | enum | sí | institucional o personal | no | #657 |
| propuesta de reemplazo | referencia | no | la que entró en su lugar; vacía si no había ninguna (DEC-51) | no | #657 |
| fecha | fecha y hora | sí | — | no | #657 |

## Relationships

- Un Conflicto de interés pertenece a una Asignación, a su evento y a su evaluador (Usuario).
- Nombra dos Propuestas: la del conflicto y la de reemplazo.

## Removal

Nunca: la declaración es definitiva (VOT-15). Se borra con su evento.
