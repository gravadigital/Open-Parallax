# Qué hace OpenParallax

Alguien abre una convocatoria, cada participante envía una propuesta y después los mismos
participantes evalúan las propuestas de los demás. El resultado es un ranking que nadie tuvo que
elaborar a mano.

## Los eventos y sus etapas

Un **evento** es una convocatoria de propuestas. Pasa por cuatro etapas, siempre hacia adelante y
sin saltarse ninguna:

```
creación → participación → votación → resultados
```

| Etapa | Qué pasa |
|---|---|
| `creation` (creación) | El autor del evento lo prepara. Solo él y los administradores lo ven; nadie puede sumarse todavía. |
| `participation` (participación) | Las personas se inscriben con el enlace del evento para compartir y suben su propuesta. |
| `voting` (votación) | Al abrirla, el autor fija la configuración de la votación y el sistema reparte las asignaciones; cada participante ordena las propuestas que le tocaron. |
| `results` (resultados) | El ranking se calcula al llegar a la etapa y se publica. Cualquiera con el enlace del evento puede verlo, sin cuenta. |

Solo el autor del evento, o un administrador, avanza la etapa, una por vez y sin vuelta atrás. Entrar
en `participation` o en `voting` pide una fecha estimada de cierre de esa etapa; entrar en `voting`
pide al menos tres propuestas.

Más allá de la etapa, un evento puede estar **pausado** (nadie puede inscribirse ni subir propuestas
mientras dura la pausa) y **cancelado** (para siempre; la api lo permite, pero la web no ofrece la
acción). La fecha estimada de cierre de una etapa se puede posponer, nunca adelantar mientras ese
cierre no pasó.

Cada cambio de etapa, pausa, cancelación y nueva fecha de cierre se avisa por email a los inscritos,
si el email está configurado.

## Personas y roles

Cualquiera puede crear una cuenta con email y contraseña, o con Google si está configurado.

**Para inscribirse en un evento hace falta una cuenta con el email verificado.** El enlace del
evento para compartir pide iniciar sesión, e inscribirse inscribe la cuenta de la sesión: no pide
nombre ni email y nunca crea una cuenta.

Los roles existen en dos niveles:

| Nivel | Valores | Qué decide |
|---|---|---|
| Global | `admin`, `participant` | Qué puede hacer alguien en el sistema. `admin` pasa todos los controles de permisos de los eventos. No hay un rol global de organizador: sobre un evento actúan solo su autor y los administradores. |
| Por evento | `creator`, `participant` | Quién gestiona *este* evento. |

La misma persona puede ser autora de un evento y participante de otro. **El autor de un evento no
puede participar en él**: no puede inscribirse ni enviar una propuesta.

## Propuestas

Cada participante envía **una** propuesta por evento, durante `participation`: un archivo de hasta
10 MB (JPG, PNG, GIF, WebP, PDF, TXT, DOC o DOCX) con una descripción opcional de hasta 1000 bytes
(una letra con tilde cuenta dos). Se puede eliminar y reemplazar mientras dura la etapa.

Pueden descargar una propuesta su dueño, el autor del evento y los administradores, y los
participantes que la tienen asignada para ordenar, durante `voting` y `results`: ellos la reciben
con un nombre neutro, nunca con el original.

## Cómo funciona la votación

Esto es lo que hace distinto a OpenParallax, y lo que más necesitan entender los participantes.

### 1. Configuración

El autor fija los parámetros al abrir la etapa de votación, que pide al menos tres propuestas. El
diálogo muestra los valores recomendados, que calcula la api:

| Parámetro | Default | Significado |
|---|---|---|
| `m`: propuestas por evaluador | `min(8, k − 1)` con `k` propuestas | Cuántas propuestas ordena cada participante, y cuántos evaluadores recibe cada propuesta |
| umbral de buena calidad | 0,7 | En este valor o por encima, el evaluador recibe un premio |
| umbral de mala calidad | 0,45 | En este valor o por debajo, el evaluador recibe una penalización |
| ajuste `n` | `k / (4·√m)`, redondeado | Cuántos puestos mueve una propuesta un premio o una penalización |
| sanción por no ordenar | exclusión | La propuesta de quien no envía su ranking sale del ranking ajustado, o baja una cantidad de puestos: `max(10, 2·n)` por defecto |

`m` va de `min(3, k − 1)` a `k − 1` (nadie evalúa su propia propuesta) y nunca pasa de 50. Ocho
alcanza para un ranking cuyo error queda por debajo de la incertidumbre del propio proceso; un `m`
menor se acepta, y el diálogo avisa que el ranking final es menos preciso. Con pocas propuestas el
rango es estrecho: con cuatro, `m` solo puede ser 3.

El ajuste `n` nunca supera un décimo de las propuestas (al menos 1): con diez propuestas es 1; con
cien y `m = 8`, es 9. Ese tope vale también cuando el autor elige `n`.

**La configuración se fija una sola vez.** Después no hay forma de cambiarla ni de volver a generar
las asignaciones.

### 2. Asignación

El sistema le da a cada participante exactamente `m` propuestas, nunca la suya, y cada propuesta
recibe exactamente `m` evaluadores.

**Conflictos de interés.** Antes de enviar su ranking, un evaluador que tiene un conflicto de interés
institucional o personal con una de sus propuestas lo declara, con su motivo, y la propuesta se
reemplaza en el acto por una de las que tienen menos evaluadores (nunca la suya, una que ya tiene ni
una con la que ya declaró un conflicto); la de reemplazo conserva el número («Propuesta N») de la que
reemplaza. Nadie lo aprueba y no se puede deshacer. Cada evaluador puede declarar hasta un cuarto de
`m`, al menos uno (dos con `m = 8`). Cuando no hay ninguna propuesta disponible, el evaluador sigue
con una menos y ordena el resto; se rechaza la declaración que lo dejaría con una sola propuesta o
que dejaría sin evaluadores a la propuesta del conflicto. El autor del evento y los administradores
ven, en el avance de la votación, cuántos conflictos se declararon por propuesta y motivo, nunca
quién los declaró; el autor de la propuesta nunca los ve.

### 3. Ranking

Cada participante ordena sus propuestas (`m`, o menos después de un conflicto sin reemplazo) de la
mejor (1) a la peor. El avance se guarda como borrador, así que se puede dejar el trabajo y retomarlo.
Un ranking se puede volver a enviar mientras dura la votación: el nuevo reemplaza entero al anterior.

### 4. Resultados

A partir de los rankings completos, OpenParallax calcula:

- **La calidad de cada evaluador**, entre 0 y 1: qué tanto coincidió su ranking con el consenso de
  los demás, calculado sin sus propios votos, sobre las propuestas que le tocaron (cuando dos de esas
  propuestas empatan en ese consenso, el orden en que las puso el evaluador no le cuesta nada). Los
  votos de quien no completó su ranking se descartan.
- **El ranking global**, por recuento de Borda modificado: cada propuesta suma puntos según las
  posiciones que recibió, normalizados a `[0, 1]` sobre la cantidad de propuestas que ordenó cada
  evaluador. Los votos de los evaluadores cuya calidad está en el umbral malo o por debajo se dejan
  fuera y el ranking se calcula otra vez sin ellos; una propuesta cuyos votos vienen todos de esos
  evaluadores los conserva. Las propuestas con el mismo puntaje comparten la posición (1, 2, 2, 4):
  ni el identificador ni la cantidad de votos desempatan.
- **El ranking ajustado**, el oficial: la propuesta de cada buen evaluador sube `n` puestos, la de
  cada mal evaluador baja `n`, y la de cada participante que no ordenó recibe la sanción. Las
  propuestas que comparten su posición en el ranking global y se mueven lo mismo la siguen
  compartiendo.

Los resultados ya guardados nunca se recalculan solos: el cálculo de arriba se aplica a los eventos
que llegan a resultados y a cada recálculo que hace el autor del evento o un administrador.

El público ve el ranking ajustado, solo con las propuestas que tienen posición; cada participante ve
el ajuste de su propia propuesta, y el autor del evento y los administradores los ven todos,
incluidas las propuestas que quedaron sin posición. El avance de la votación es solo para el autor y
los administradores. La consecuencia que hay que explicarles a los participantes:
**evaluar con cuidado mejora la posición de la propia propuesta, y no evaluar cuesta más que evaluar
mal.**

## Lo que OpenParallax no hace

- **No hay reevaluación.** La configuración de la votación queda fija al abrirse la votación, y las
  asignaciones solo cambian por los conflictos de interés que declaran los evaluadores.
- **No se vuelve a una etapa anterior.** Avanzar no tiene vuelta atrás.
- **No se gestionan administradores desde la interfaz.** El rol `admin` se asigna en la base.
- **No se reintentan los emails.** Si un aviso falla, se pierde.
