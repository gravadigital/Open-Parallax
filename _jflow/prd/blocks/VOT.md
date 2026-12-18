---
prefix: VOT
name: Votación distribuida
surfaces: [Web]
covers: Abrir la votación con su configuración, repartir las propuestas entre los evaluadores y que cada uno envíe su ranking
entities: [Configuración de votación, Asignación, Voto, Borrador de voto, Propuesta, Conflicto de interés]
last_requirement: VOT-20
last_failure: VOT-E27
---

# VOT — Votación distribuida

## Requirements

| ID | Requirement | Actor | Origin |
|---|---|---|---|
| VOT-01 | El autor ve, antes de abrir la votación, cuántos inscritos hay y cuántos subieron propuesta, si se puede abrir, el m mínimo, máximo y recomendado, el tope de la magnitud del ajuste n y la n recomendada para cada m, las exigencias con los evaluadores que se pueden elegir y los valores por defecto de la configuración | U-03 | #779 |
| VOT-02 | El autor abre la votación con m propuestas por evaluador y, si quiere, la exigencia con los evaluadores (flexible, equilibrada o estricta; equilibrada por defecto), la magnitud del ajuste n (de 1 hasta su tope; por defecto, la recomendada para k y m), las evaluaciones mínimas por propuesta (min(3, m) por defecto) y la sanción para quien no evalúa (exclusión por defecto, o penalización de 1 a 100 puestos, max(10, 2·n) por defecto). La configuración guarda la exigencia y los umbrales que tiene en el deploy en ese momento (flexible 0,6 y 0,35, equilibrada 0,7 y 0,45 y estricta 0,8 y 0,55 por defecto), y el evento los usa hasta el final, también al recalcular. La etapa, la configuración y las asignaciones se guardan juntas o no se guarda nada | U-03 | #779 |
| VOT-03 | Abrir la votación exige al menos 3 propuestas. Evalúan los inscritos que subieron propuesta; el resto no evalúa ni es evaluado | — | initial |
| VOT-04 | Con k propuestas, m va de min(3, k − 1) a k − 1; el m recomendado es min(8, k − 1), y uno menor se acepta. Las evaluaciones mínimas por propuesta no superan m. Los umbrales de cada exigencia van de 0 a 1, el bueno supera al malo por al menos 0,1, y de flexible a equilibrada y a estricta ninguno de los dos baja. La magnitud del ajuste n no supera max(1, ⌊k/10⌋); la recomendada es k / (4·√m) redondeada, entre 1 y ese tope | — | #779 |
| VOT-05 | La asignación al abrir la votación es regular y al azar: cada evaluador recibe m propuestas y cada propuesta tiene m evaluadores, nunca su autor; cada apertura da un reparto distinto. Los conflictos de interés declarados la cambian después (VOT-15) | — | #657 |
| VOT-06 | Cada evaluador ve su asignación durante Votación y Resultados: sus propuestas (m, o menos si declaró un conflicto sin reemplazo) como «Propuesta N», con tipo, tamaño y descripción, sin su autor, y cuántos conflictos declaró y cuántos puede declarar | U-02 | #657 |
| VOT-07 | El evaluador guarda un borrador de su ranking (la web lo hace sola, medio segundo después de cada cambio, y otra vez con el orden enviado después de enviarlo) y lo recupera al volver. La api acepta el borrador en cualquier etapa mientras exista la asignación, sin validarlo contra ella | U-02 | initial |
| VOT-08 | El evaluador envía su ranking durante Votación: todas sus propuestas asignadas, cada una una vez, en las posiciones 1 a la cantidad de propuestas de su asignación (1 es la mejor). Reenviarlo reemplaza entero el anterior. La api lo acepta también con el evento pausado; la web no muestra el ranking con el evento pausado o cancelado, y solo permite reenviarlo si cambió el orden | U-02 | #657 |
| VOT-10 | El autor del evento o un administrador ve por la api el avance de la votación: votos, asignaciones completas, porcentaje y quién envió su ranking (la web lo muestra solo en la gestión). El avance no informa la calidad de los evaluadores: ni la media ni cuántos son buenos o malos. Sin sesión se rechaza (ACC-E13), otra cuenta recibe 403 (EVE-E20) y un evento inexistente o en Creación ajeno responde 404 (EVE-E22) | U-03 | #653 |
| VOT-11 | El autor consulta la configuración de votación aplicada al evento, con su exigencia con los evaluadores; en la web, la gestión la muestra por su nombre, y una configuración sin exigencia (anterior a #779) se muestra como ajustes de calidad personalizados | U-03 | #779 |
| VOT-12 | Configurar la votación y generar las asignaciones como pasos separados siguen en la api (la web no los usa) para el autor o un administrador. Configurar se acepta en Participación y en Votación; una configuración creada así en Participación se reemplaza sin aviso al abrir la votación, y en Votación ya existe (VOT-E16). Generar asignaciones solo se acepta en Votación, cuando la apertura ya las creó: siempre termina en VOT-E17 | U-03 | #642 |
| VOT-14 | En la web, el diálogo para abrir la votación avisa, sin impedir abrirla, cuando m es menor que el recomendado («Con menos de {recomendado} propuestas por persona, el ranking final es menos preciso.»); no deja elegir una magnitud del ajuste por encima de su tope, y mientras el autor no los cambia, la magnitud del ajuste sigue a la recomendada para el m elegido y la penalización a max(10, 2·n). No deja escribir umbrales de calidad: solo elegir la exigencia | U-03 | #779 |
| VOT-15 | El evaluador declara, durante Votación y mientras no envió su ranking, un conflicto de interés con una propuesta de su asignación, con su motivo: institucional o personal. Puede declarar hasta max(1, ⌊m/4⌋) conflictos y no puede retirarlos. El reemplazo es inmediato y sin aprobación: la propuesta sale de su asignación y entra en su lugar una de las propuestas con menos evaluadores en ese momento, al azar entre ellas, que no sea la suya, una que ya tiene asignada ni una con la que ya declaró un conflicto; si no hay ninguna, sigue con una propuesta menos. La api lo acepta también con el evento pausado, como el ranking | U-02 | #657 |
| VOT-16 | Tras un conflicto declarado, la propuesta de reemplazo toma el número («Propuesta N») de la que salió; sin reemplazo, las que la seguían bajan un número. El borrador pierde la propuesta del conflicto y, si hubo reemplazo, suma la nueva en la última posición | U-02 | #657 |
| VOT-17 | El autor del evento o un administrador ve en el avance de la votación cuántos conflictos se declararon y, por propuesta, cuántos y con qué motivo, sin quién los declaró; la web lo muestra en la gestión durante Votación, con el nombre de cada propuesta y su autor. Nadie más ve los conflictos, tampoco el autor de la propuesta, y no aparecen en los resultados | U-03 | #657 |
| VOT-18 | En la web, mientras el evaluador no envió su ranking, cada propuesta de su asignación ofrece «Declarar conflicto de interés»: un diálogo explica que la propuesta se reemplaza por otra y que no se puede deshacer, pide el motivo y dice cuántos conflictos le quedan; al confirmar, la página muestra la asignación nueva y avisa si hubo reemplazo o si sigue con una propuesta menos. Cuando no le quedan conflictos, la acción deja de ofrecerse y la página lo dice | U-02 | #657 |
| VOT-19 | En la web, en «Ajustes avanzados de calidad» del diálogo para abrir la votación, la exigencia con los evaluadores se elige entre tres opciones, flexible, equilibrada y estricta, con la equilibrada marcada como recomendada y elegida al abrir el diálogo. Un ícono «?» junto a la exigencia abre una explicación de qué logra cada opción (flexible: premia a más evaluadores y castiga solo a los que se alejan mucho del consenso; equilibrada: la recomendada para la mayoría de los eventos; estricta: premia solo a los que coinciden mucho con el consenso y castiga a más), sin mostrar los umbrales | U-03 | #779 |
| VOT-20 | En la web, el peso del ajuste del diálogo para abrir la votación se presenta como los puestos que sube la propuesta de un evaluador confiable y baja la de uno poco confiable, y un ícono «?» junto a él lo explica. Cada «?» se abre con un clic, un toque o el teclado, y se cierra con Escape, con un clic fuera o con el mismo ícono | U-03 | #779 |

## Failure conditions

| ID | Condition | Result | Origin |
|---|---|---|---|
| VOT-E1 | Hay menos de 3 propuestas | `400 INSUFFICIENT_ATTACHMENTS`, con la cantidad actual y el mínimo (3); la web lo anticipa con la vista previa: «Se necesitan al menos 3 participantes con propuesta…», y si lo responde la api muestra «Se necesitan al menos 3 propuestas para abrir la votación.» | initial |
| VOT-E2 | Se abre la votación sin configuración | `400 MISSING_VOTING_CONFIG` | initial |
| VOT-E3 | La exigencia con los evaluadores no es flexible, equilibrada ni estricta, o la petición trae umbrales de calidad | `400 INVALID_THRESHOLDS` | #779 |
| VOT-E4 | m es mayor que las propuestas que cada evaluador puede recibir | `400 M_EXCEEDS_EVALUABLE` | initial |
| VOT-E5 | m está fuera de las cotas de la regla, las evaluaciones mínimas por propuesta superan m, o la magnitud del ajuste supera su tope | `400 MATH_CONSTRAINT_VIOLATION` o `CONFIG_INVALID` | #655 |
| VOT-E6 | La sanción o su penalización no son válidas | `400 INVALID_SANCTION` | initial |
| VOT-E7 | Se pide la asignación fuera de Votación y Resultados | `400`, con la etapa actual | #654 |
| VOT-E8 | El participante no está inscrito en el evento | `403` «Participant is not registered for this event» | initial |
| VOT-E9 | El participante no tiene asignación | `404 NO_ASSIGNMENT` (asignación y conflicto de interés) o `ASSIGNMENT_NOT_FOUND` (borrador) | #657 |
| VOT-E10 | Se envía el ranking fuera de Votación | `400` «Voting is only allowed during voting stage»; la web: «La votación ya cerró. No se puede modificar el ranking.» | #654 |
| VOT-E11 | El ranking no incluye cada propuesta asignada una vez, repite posiciones, no las numera de 1 a la cantidad de propuestas asignadas, incluye una propuesta no asignada (también una que un conflicto declarado sacó de la asignación mientras se enviaba) o de otro evento, o cita otra asignación | `400`, con el motivo (y la cantidad esperada y la recibida si no coinciden) | #657 |
| VOT-E12 | La asignación o una propuesta del ranking no existen | `404` | initial |
| VOT-E13 | No hay borrador guardado | `404 DRAFT_NOT_FOUND` | initial |
| VOT-E14 | El borrador o el ranking, o sus identificadores, no son válidos | borrador, al guardarlo o verlo: `400 INVALID_PAYLOAD`, `INVALID_ATTACHMENT_ID` o `INVALID_EVENT_ID`; ranking: `400` sin código, «Invalid request payload» o «Invalid … format», salvo el identificador del evento, que responde `400 INVALID_EVENT_ID` (EVE-E21) | #715 |
| VOT-E15 | El evento no tiene configuración de votación | `404 CONFIG_NOT_FOUND` | initial |
| VOT-E16 | Ya hay una configuración (paso separado) | `409 CONFIG_EXISTS` | initial |
| VOT-E17 | Ya hay asignaciones (paso separado) | `409 ASSIGNMENTS_EXIST` | initial |
| VOT-E18 | Se configura fuera de Participación y Votación, o se generan asignaciones fuera de Votación | `400 INVALID_EVENT_STAGE` | initial |
| VOT-E19 | Quien configura, genera asignaciones o recalcula los resultados no es el autor ni un administrador | `403 FORBIDDEN` (`{error, message}`) | #642 |
| VOT-E20 | Falla interna al preparar o guardar la votación, el ranking, el borrador o un conflicto de interés, o al leer | `500 VOTING_SETUP_ERROR`, `ATTACHMENTS_ERROR`, `PARTICIPANTS_ERROR`, `DB_SAVE_ERROR`, `GENERATION_FAILED`, `CONFIG_LOOKUP_ERROR`, `RETRIEVAL_ERROR`, `DRAFT_SAVE_ERROR`, `DRAFT_GET_ERROR`, `CONFLICT_SAVE_ERROR`, «Failed to save votes», «Failed to get votes», «Failed to get assignments» o «Failed to get conflicts» | #657 |
| VOT-E21 | Un valor de la configuración está fuera de rango: m fuera de 1 a 50, n fuera de 1 a 10 o las evaluaciones mínimas fuera de 1 a 20 | `400 INVALID_PAYLOAD`, con el detalle | #779 |
| VOT-E22 | Se declara un conflicto fuera de Votación | `400 INVALID_EVENT_STAGE`, con la etapa actual; la web: «La votación ya cerró. No se pueden declarar conflictos.» | #657 |
| VOT-E23 | El evaluador ya declaró el tope de conflictos | `409 CONFLICT_LIMIT_REACHED`, con el tope; la web: «Ya declaraste todos los conflictos que permite este evento.» | #657 |
| VOT-E24 | El evaluador ya envió su ranking | `409 RANKING_ALREADY_SUBMITTED`; la web: «Ya enviaste tu ranking: no se pueden declarar conflictos.» | #657 |
| VOT-E25 | La propuesta no está en su asignación (también si ya declaró un conflicto con ella) | `400 ATTACHMENT_NOT_ASSIGNED` | #657 |
| VOT-E26 | No hay propuesta de reemplazo y el evaluador quedaría con una sola, o la propuesta del conflicto se quedaría sin evaluadores | `409 CONFLICT_NOT_ALLOWED`; la web: «No se puede declarar este conflicto: no hay otra propuesta para reemplazarla.» | #657 |
| VOT-E27 | Los umbrales de las exigencias configurados en el deploy no cumplen VOT-04 | la api no arranca y dice cuál no la cumple | #779 |

## Examples

- VOT-04: con k = 4 propuestas, m = 3; con k = 3, m = 2; con k = 100, m va de 3 a 50 (el máximo de VOT-E21) y se recomienda 8.
- VOT-04: con m = 8, k = 10 → n = 1; k = 30 → n = 3; k = 50 → n = 4; k = 100 → n = 9 (y penalización por defecto 18).
- VOT-15: con m = 8 el tope es 2 conflictos; con m = 3, 1. Con k = 4 y m = 3 nunca hay reemplazo (todas las demás propuestas ya están asignadas): el evaluador sigue con 2 y las ordena 1 y 2; con k = 3 y m = 2 no se acepta ningún conflicto (quedaría con una sola, VOT-E26).
- VOT-08: con m = 3, un ranking válido da a sus tres propuestas las posiciones 1, 2 y 3; uno con 1, 1 y 2 se rechaza (VOT-E11).
