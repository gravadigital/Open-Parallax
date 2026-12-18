---
prefix: NOT
name: Notificaciones
surfaces: [Web]
covers: Avisos dentro de la web y por email cuando el evento cambia o cuando falta algo, la invitación a un evento privado y los emails de recuperación de contraseña y de verificación del email
entities: [Notificación, Evento, Inscripción]
last_requirement: NOT-13
---

# NOT — Notificaciones

## Requirements

| ID | Event | Channel | Recipient | Content | Origin |
|---|---|---|---|---|---|
| NOT-01 | El evento cambia de etapa | Web y email | Los inscritos, sin el autor | La etapa nueva; en Votación, la fecha estimada de cierre, si puede votar y cuántas propuestas le tocan; en Resultados, su puesto y el total si su propuesta tiene posición. Al pasar a Participación no hay inscritos a quienes avisar. Email (solo la etapa): «[OpenParallax] El evento «{evento}» avanzó a la etapa {etapa}» | initial |
| NOT-02 | El evento se cancela | Web y email | Los inscritos, sin el autor | Email: «[OpenParallax] El evento «{evento}» fue cancelado» | initial |
| NOT-03 | El evento se pausa | Web y email | Los inscritos, sin el autor | Web: que el organizador lo pausó. Email: «[OpenParallax] El evento «{evento}» fue pausado», que dice que durante la pausa no se puede inscribir ni enviar archivos | initial |
| NOT-04 | Se pospone la fecha estimada de cierre | Web y email | Los inscritos, sin el autor | La etapa y la nueva fecha. Email: «[OpenParallax] Cambio de fecha estimada en el evento «{evento}»» | initial |
| NOT-05 | Alguien se inscribe | Web | El autor | La inscripción; mientras no la lee, las nuevas inscripciones del mismo evento se suman a esa misma notificación, que vuelve al principio de la lista con la fecha de la última inscripción | initial |
| NOT-06 | Alguien se inscribe | Web | El inscrito | La confirmación de su inscripción | initial |
| NOT-07 | Un evaluador envía su ranking | Web | Ese evaluador | La confirmación del envío, o de que actualizó uno anterior | initial |
| NOT-08 | El autor envía el recordatorio de propuesta | Web y email | Los inscritos sin propuesta | La fecha estimada de cierre, si hay. Email: «[OpenParallax] Falta tu propuesta en el evento «{evento}»» | initial |
| NOT-09 | El autor envía el recordatorio de ranking | Web y email | Los evaluadores sin ranking | La fecha estimada de cierre, si hay. Email: «[OpenParallax] Falta tu ranking en el evento «{evento}»» | initial |
| NOT-10 | Alguien pide recuperar la contraseña | Email | El dueño de la cuenta | El enlace para definir una contraseña nueva, que vence en 1 hora. Email: «[OpenParallax] Recuperación de contraseña» | initial |
| NOT-12 | Alguien crea una cuenta con email y contraseña o pide otro enlace de verificación | Email | El dueño del email | El enlace para confirmar el email, que vence en el **vencimiento del enlace de verificación**, y que si no creó la cuenta ignore el mensaje. Email: «[OpenParallax] Confirma tu email» | #639 |
| NOT-13 | Se invita un email a un evento privado | Email | El email invitado | El nombre del evento, su organizador, la fecha estimada de cierre de la inscripción y el enlace común del evento, y que entre o cree una cuenta con ese email para verlo e inscribirse. Se envía al agregarlo con el evento en Participación, o al abrir la inscripción si se agregó en Creación, salvo con el evento cancelado; a lo sumo una vez por email y evento. Email: «[OpenParallax] Te invitaron al evento «{evento}»» | #156 |
| NOT-11 | Cualquiera de las anteriores | — | — | Los avisos se envían después de la operación y no la cambian si fallan: se registran. Los emails de NOT-01 a NOT-10 y el de invitación (NOT-13) se mandan en segundo plano (el de recuperación, NOT-10, después de responder: ACC-05, ACC-E28); el de verificación (NOT-12) se manda dentro del pedido, que espera al servidor SMTP, y si falla al crear la cuenta, la cuenta no se crea (ACC-E21). Por email solo si el envío está habilitado: deshabilitado, la cuenta se crea sin verificar y el de invitación queda sin enviar | #156 |

## Not notified

- Reanudar un evento pausado.
- Una invitación a un evento privado dentro de la web (campana): solo por email (#156).
- Recordatorios automáticos antes de un cierre: solo existen los que envía el autor.
- Preferencias de aviso por email: no existen (la web muestra interruptores que no se guardan, BAN-05).
