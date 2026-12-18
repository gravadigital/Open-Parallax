---
entity: Invitación
tables: [event_invitations]
describes: Un email invitado a un evento privado
---

# Invitación

## Attributes

| Attribute | Type | Required | Constraints | Personal data | Origin |
|---|---|---|---|---|---|
| evento | referencia | sí | un evento privado | no | #156 |
| email | texto | sí | en minúsculas; uno por evento | sí | #156 |
| fecha en que se agregó | fecha y hora | sí | — | no | #156 |
| fecha de envío del aviso | fecha y hora | no | vacía hasta enviar el email de invitación (NOT-13); se envía una sola vez | no | #156 |
| fecha en que se quitó | fecha y hora | no | vacía mientras está en la lista; volver a agregar el email la vacía y no reenvía el aviso | no | #156 |

## Relationships

- Un Evento privado tiene cero o más Invitaciones.

## Removal

Nunca se borra; quitarla de la lista la marca como quitada, para no volver a avisar al mismo email. Solo las que no están quitadas dan acceso y cuentan para el **máximo de invitados por evento**.
