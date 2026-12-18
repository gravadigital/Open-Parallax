# Glossary

| Term | Definition | Origin |
|---|---|---|
| Etapa | Momento del evento: Creación, Participación (inscripción abierta), Votación o Resultados. Solo avanza, de a una | initial |
| Autor | El usuario que creó el evento; lo gestiona. En la web, «organizador» | initial |
| Inscrito | Usuario inscrito en un evento como participante; el autor no cuenta | initial |
| Evaluador | Inscrito que subió su propuesta antes de abrirse la votación: recibe una asignación | initial |
| k | Cantidad de propuestas del evento al abrir la votación | initial |
| m | Propuestas por evaluador, y evaluadores por propuesta, al abrir la votación; un conflicto declarado sin reemplazo deja a ese evaluador con una menos | #657 |
| n | Magnitud del ajuste: cuántos puestos sube o baja la propuesta de un buen o mal evaluador; por defecto se calcula con k y m, y nunca supera el 10 % de las propuestas (al menos 1) | #655 |
| Exigencia con los evaluadores | Qué tan alta tiene que ser la calidad Q de un evaluador para que su propuesta suba puestos y qué tan baja para que baje: flexible, equilibrada o estricta. Cada una es un par de umbrales del deploy | #779 |
| MBC | Modified Borda Count: puntaje de 0 a 1 de una propuesta según las posiciones que le dieron | initial |
| G | Ranking global, por puntaje MBC, sin los votos de los malos evaluadores; las propuestas con el mismo puntaje comparten la posición | #656 |
| Q | Calidad de un evaluador: qué tan parecido al consenso sin sus propios votos ordenó sus propuestas, de 0 a 1 | #656 |
| G′ | Ranking ajustado según la calidad de cada evaluador; es el oficial | initial |
| No evaluador | Evaluador que no completó su ranking: sus votos se descartan y su propuesta recibe la sanción | initial |
| Propuesta no evaluada | Propuesta sin votos: no tiene posición y va al final | initial |
| Cierre estimado | Fecha que el autor anuncia para el fin de Participación o de Votación; solo se pospone y no cierra la etapa por sí sola | initial |
| Conflicto de interés | Motivo institucional o personal por el que un evaluador no debe evaluar una propuesta de su asignación; al declararlo, la propuesta se reemplaza por otra | #657 |
| Email verificado | El de una cuenta cuyo dueño probó que lo recibe: con el enlace de verificación, con Google o con el enlace de recuperación. Hace falta para inscribirse | #639 |
| Evento privado | Evento al que se entra solo por invitación: con su enlace de invitación o con una cuenta cuyo email verificado está en su lista de invitados. No aparece en la lista pública | #156 |
| Enlace de invitación | Enlace de un evento privado con un código secreto: quien lo abre ve el evento y puede inscribirse. El autor lo regenera y el anterior deja de valer | #156 |
| Lista de invitados | Emails a los que el autor invita a un evento privado; cada uno recibe un email y, con una cuenta de ese email verificado, entra al evento | #156 |
| Evento oculto | Un evento en Creación, o uno privado, para quien no tiene acceso a él: responde como uno inexistente | #156 |
