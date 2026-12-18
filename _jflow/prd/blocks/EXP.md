---
prefix: EXP
name: Exploración de eventos
surfaces: [Web]
covers: Ver los eventos públicos, el detalle de un evento (también uno privado, con acceso) y cómo compartirlo, y los eventos propios con lo que falta hacer en cada uno
entities: [Evento, Inscripción]
last_requirement: EXP-12
last_failure: EXP-E6
---

# EXP — Exploración de eventos

## Requirements

| ID | Requirement | Actor | Origin |
|---|---|---|---|
| EXP-01 | Cualquiera, sin sesión, lista los eventos públicos que no están en Creación: búsqueda por nombre o por el organizador indicado (no por el nombre del autor) sin distinguir mayúsculas, filtro por categoría, filtro por etapa con la cantidad de eventos públicos de cada etapa (contada después de la búsqueda y de la categoría), páginas de 10 por defecto y hasta 100 (un tamaño fuera de 1 a 100 vale 10), sin un orden definido; cada evento trae su categoría; la web pide 10 en la lista y hasta 100 en el inicio. Un evento privado no aparece, tampoco para su autor ni para un administrador | U-01 | #782 |
| EXP-02 | Cualquiera ve el detalle de un evento: datos, visibilidad, organizador (el nombre del autor si no se indicó), cupo, inscritos y cantidad de propuestas; con `include_stats=true`, además la cantidad de inscritos y la duración en días. Un evento en Creación solo lo ven su autor y los administradores, y uno privado, quien tiene acceso (EVE-E22); para el resto no existe | U-01 | #156 |
| EXP-03 | Cualquiera obtiene los datos para compartir un evento (título, la descripción —si supera 200 bytes, sus primeros 197 bytes más «...»—, enlace, el organizador indicado —vacío si no se indicó—, la etapa, las fechas, las cantidades de inscritos y propuestas, los metadatos Open Graph y Twitter, y una imagen `og-image.png` que la web no tiene); un evento en Creación ajeno o uno privado sin acceso no existe. La web no usa esta operación: ofrece compartir por su cuenta por WhatsApp, X, LinkedIn, Facebook, Instagram, email, copiando el enlace o, si el navegador lo permite, con el menú de compartir del sistema («Más opciones») | U-01 | #156 |
| EXP-04 | Un usuario ve sus eventos del más nuevo al más viejo: por defecto, aquellos en los que participa; con alcance `all`, también los que organiza (incluso en Creación), con su rol y, donde participa, su estado: si subió propuesta, si tiene asignación, si envió su ranking y su puesto en los resultados. Un administrador ve con alcance `all` los de cualquier usuario | U-02 | initial |
| EXP-05 | En la web, la página de inicio muestra un evento destacado y hasta 3 eventos con inscripción abierta (ni pausados ni cancelados, primero los de cierre más próximo), todos públicos; «Mis eventos» muestra arriba todos los pendientes del usuario («Falta subir tu archivo», «Te toca votar», «Resultados publicados» con su puesto), también de eventos privados. La lista de eventos no muestra pendientes | U-01 | #782 |
| EXP-06 | En la web, la acción de cada evento depende de quién mira y de la etapa: Gestionar (su autor), Participar, Subir archivo, Votar, Ver resultados o Ver evento; el autor que abre el detalle de su evento va a la gestión | U-02 | initial |
| EXP-07 | En la web, el detalle del evento muestra la cuenta regresiva al cierre estimado de la etapa, la línea de etapas y, para el inscrito, su progreso (propuesta, ranking) | U-02 | initial |
| EXP-08 | En la web, el detalle de un evento cancelado reemplaza toda acción por «Este evento fue cancelado / Ya no se puede participar en este evento»; el de un evento pausado, salvo en Resultados, por «El evento está pausado / Por ahora no se puede inscribir ni subir propuestas. El organizador reanudará el evento.», también en Votación, donde oculta el ranking | U-02 | initial |
| EXP-09 | En la web, la página y la gestión de un evento privado lo marcan como «Privado», y también su fila o tarjeta en «Mis eventos». En un evento privado, «Compartir» solo lo ven el autor y los administradores, y comparte el enlace de invitación | U-02 | #782 |
| EXP-10 | En la web, la página de un evento que no existe o no se puede ver, sin sesión, ofrece además «Iniciar sesión», que después vuelve a ese mismo evento (con el mismo enlace de invitación si se entró por él) | U-01 | #156 |
| EXP-11 | En la web, la lista de eventos muestra cada evento en lista (por defecto) o en cuadrícula, a elección del usuario, que se recuerda en el navegador; en un teléfono, las dos vistas son tarjetas en una columna. La fila y la tarjeta muestran el ícono de la categoría en su color, el nombre del evento, el organizador, el nombre de la categoría, la etapa, los participantes con su barra de cupo, el cierre estimado de la etapa en curso (ninguna fecha en Resultados) y la acción de EXP-06. Arriba están los cuatro pasos con el enlace a cómo funciona, los filtros por etapa con su cantidad, la búsqueda y el filtro por categoría («Todas» por defecto); cambiar un filtro vuelve a la primera página | U-01 | #782 |
| EXP-12 | En la web, «Mis eventos» muestra arriba los pendientes del usuario y, debajo, «Donde participo» y «Lo que organizo», una sección debajo de la otra, con la misma fila del listado de Eventos (EXP-11); en «Donde participo», la fila suma bajo la etapa el estado del participante (si subió la propuesta, si le toca votar, si votó, su puesto). Una sección vacía ofrece explorar eventos o crear uno; sin pendientes, esa sección no aparece | U-02 | #782 |

## Failure conditions

| ID | Condition | Result | Origin |
|---|---|---|---|
| EXP-E1 | El filtro de etapa no es una etapa conocida (con `creation` la respuesta es una lista vacía) | `400 INVALID_STAGE_FILTER`, con las etapas válidas | initial |
| EXP-E2 | El alcance pedido en «mis eventos» no es `participating` ni `all` | `400 INVALID_PAYLOAD` | initial |
| EXP-E3 | Un usuario pide los eventos de otro: con alcance `participating` (o sin alcance), aunque sea administrador; con alcance `all`, si no es administrador | `401 UNAUTHORIZED_ACCESS` (alcance `participating`) o `403 FORBIDDEN` (alcance `all`) | initial |
| EXP-E4 | Con alcance `all`, un administrador pide los eventos de un identificador de usuario no válido | `400 INVALID_USER_ID` | initial |
| EXP-E5 | Falla interna al leer | `500 RETRIEVAL_ERROR` | initial |
| EXP-E6 | El filtro de categoría del listado no es una categoría conocida | `400 INVALID_CATEGORY_FILTER`, con las categorías válidas | #782 |
