---
prefix: INS
name: Inscripción y propuestas
surfaces: [Web]
covers: Inscribirse en un evento, subir, reemplazar y eliminar la propuesta, y ver y descargar las propuestas
entities: [Inscripción, Propuesta, Usuario]
last_requirement: INS-13
last_failure: INS-E24
---

# INS — Inscripción y propuestas

## Requirements

| ID | Requirement | Actor | Origin |
|---|---|---|---|
| INS-01 | Un usuario con sesión se inscribe en un evento en Participación: queda inscrita la cuenta de la sesión; la inscripción nunca crea una cuenta ni usa un nombre o un email enviados en el pedido. La respuesta devuelve el identificador, el nombre y el email de esa cuenta | U-02 | #639 |
| INS-02 | En la web, inscribirse pide sesión: sin ella, «Participar» lleva a iniciar sesión y después vuelve al evento, con el mismo enlace de invitación si se entró por él | U-02 | #156 |
| INS-03 | No se inscribe con el evento pausado, con el cupo completo, al autor, a quien ya está inscrito ni a una cuenta sin el email verificado; en un evento privado, tampoco a quien no tiene acceso (EVE-E22). La etapa y la pausa se controlan antes de leer la cuenta; el autor, la inscripción previa, la verificación y el cupo, después. Al guardar, con la fila del evento bloqueada, se vuelven a controlar la etapa, la pausa, el acceso a un evento privado, la inscripción previa y el cupo, en ese orden (GAR-12, GAR-25, GAR-30) | — | #156 |
| INS-04 | El autor del evento y los administradores listan los inscritos de un evento, sin el autor, con identificador, nombre, email, rol en el evento (siempre participante), la fecha en que se inscribió en el evento y la fecha de alta de la cuenta; la tabla de gestión del evento muestra la de inscripción; un evento en Creación ajeno no existe | U-03 | #749 |
| INS-05 | Un inscrito sube su propuesta durante Participación, con el evento sin pausar: un archivo de hasta **tamaño máximo de propuesta**, de tipo JPG, PNG, GIF, WebP, PDF, TXT, DOC o DOCX, con un nombre de hasta 255 caracteres sin contar los espacios de los extremos, que se quitan (los espacios en blanco de Unicode, los mismos en la web y en la api), y una descripción opcional de hasta 1000 bytes (una letra con tilde cuenta dos), sin espacios en los extremos. El nombre sin esos espacios es el que se guarda, se devuelve, se lista y se usa al descargar. Tiene a lo sumo una por evento (INV-13). El autor no sube | U-02 | #742 |
| INS-07 | El dueño elimina su propuesta durante Participación, también con el evento pausado; la web la reemplaza eliminándola y subiendo la nueva, y si la subida falla queda sin propuesta | U-02 | initial |
| INS-08 | El autor y los administradores ven todas las propuestas del evento; cada inscrito, solo la suya. Un evento inexistente o en Creación ajeno responde 404 (EVE-E22) | U-03 | #654 |
| INS-09 | Descargan una propuesta su dueño, el autor y los administradores, con su nombre original, y un evaluador que la tiene asignada, durante Votación o Resultados, con un nombre neutro («propuesta-N») | U-02 | initial |
| INS-10 | En la web, si la cuenta no verificó su email, «Participar» muestra «Confirma tu email para inscribirte. Te enviamos un enlace a {email}.», con «Reenviar enlace» | U-02 | #639 |
| INS-11 | El tipo de la propuesta se reconoce en su contenido, no en lo que declara quien la sube: JPG, PNG, GIF, WebP y PDF por la firma con que empieza el archivo; DOCX, un ZIP cuyo índice de contenidos declara un documento de Word; DOC, un documento compuesto de Office (OLE2) que contiene un documento de Word; TXT, un contenido sin bytes de control binarios, o con la marca de UTF-16 al comienzo. El tipo reconocido tiene que ser el declarado, y es el que se guarda y con el que se descarga. Un archivo vacío no tiene contenido que reconocer: se controla solo el tipo declarado (INS-E20) | — | #648 |
| INS-12 | Una propuesta se descarga siempre como archivo adjunto, con el tipo permitido con que se guardó (como binario genérico si no fuera uno permitido), indicando al navegador que no deduzca otro tipo, y con su nombre escapado: cualquier carácter del nombre llega como parte del nombre, sin alterar el resto de la respuesta | — | #648 |
| INS-13 | En la web, un archivo al que el navegador no le da tipo se acepta o rechaza por su extensión (JPG o JPEG, PNG, GIF, WebP, PDF, TXT, DOC o DOCX), y al subirlo la web declara el tipo que corresponde a esa extensión, que la api controla como cualquier otro (INS-11) | U-02 | #742 |

## Failure conditions

| ID | Condition | Result | Origin |
|---|---|---|---|
| INS-E2 | El evento no está en Participación al inscribirse, también cuando el autor abre la votación mientras alguien se inscribe | `400 INVALID_REGISTRATION_STAGE`, con la etapa actual | #752 |
| INS-E3 | El evento está pausado al inscribirse (también cuando el autor lo pausa mientras alguien se inscribe) o al subir la propuesta | `403 EVENT_PAUSED` | #752 |
| INS-E4 | La cuenta que se inscribe es la del autor del evento | `400 CREATOR_CANNOT_REGISTER` | #639 |
| INS-E5 | La cuenta ya está inscrita | `409 ALREADY_REGISTERED` | #639 |
| INS-E6 | El cupo está completo, también cuando lo completa otra inscripción simultánea o el autor lo baja mientras alguien se inscribe | `400 MAX_PARTICIPANTS_REACHED`, con la cantidad actual y el cupo | #752 |
| INS-E7 | Se sube o elimina una propuesta fuera de Participación | `400 INVALID_EVENT_STAGE` (al subir, con la etapa actual) | #654 |
| INS-E8 | La subida no trae archivo | `400 NO_FILE` | initial |
| INS-E9 | La descripción supera los 1000 bytes | `400 DESCRIPTION_TOO_LONG` | initial |
| INS-E10 | El archivo supera el **tamaño máximo de propuesta** | `400 FILE_TOO_LARGE`, con el máximo y el tamaño del archivo; si el pedido anuncia más que el máximo más el margen del formulario, o lo supera mientras se lee, se rechaza sin recibir el resto e informa el tamaño que anuncia el pedido, si lo anuncia; la web lo rechaza antes: «El archivo supera los 10 MB.» | #648 |
| INS-E11 | El tipo reconocido en el contenido no está permitido o no es el declarado, o el nombre del archivo no es válido: sin los espacios de los extremos queda vacío, supera los 255 caracteres o contiene «..» | `400 INVALID_FILE_TYPE` (con el tipo declarado, el reconocido y los permitidos) o `INVALID_FILENAME`; la web rechaza antes los tipos no permitidos: «Ese formato no está permitido. Usa JPG, PNG, GIF, WebP, PDF, TXT, DOC o DOCX.», y los nombres de más de 255 caracteres: «El nombre del archivo es demasiado largo. Usa uno de hasta 255 caracteres.» | #742 |
| INS-E12 | El autor intenta subir o eliminar una propuesta propia | `403 CREATOR_CANNOT_UPLOAD` o `CREATOR_CANNOT_DELETE` | initial |
| INS-E13 | Quien figura como dueño de la propuesta no está inscrito | `403 NOT_REGISTERED` | initial |
| INS-E14 | El participante no existe | `404 PARTICIPANT_NOT_FOUND` | initial |
| INS-E15 | El inscrito ya tiene una propuesta en el evento, también cuando dos subidas suyas llegan a la vez | `409 DUPLICATE_ATTACHMENT`, con la propuesta existente; el archivo de la subida rechazada no queda en el almacenamiento y el de la existente no cambia. La web muestra «Ya subiste una propuesta a este evento.» | #662 |
| INS-E16 | La propuesta o su archivo no existen | `404 ATTACHMENT_NOT_FOUND` o `FILE_NOT_FOUND` | initial |
| INS-E17 | Quien descarga o elimina no tiene permiso sobre la propuesta | `403 FORBIDDEN` | initial |
| INS-E18 | Faltan o no son válidos los identificadores del participante, o quien sube la propuesta, ve la asignación, guarda o ve el borrador, envía el ranking o declara un conflicto de interés de un participante no es él (tampoco el autor del evento ni un administrador) | `400 BAD_REQUEST` (`{error, message}`); `403 FORBIDDEN` (`{error, message}`) | #657 |
| INS-E19 | Falla interna al inscribir, guardar o borrar el archivo, o leer | `500 PARTICIPANT_CHECK_ERROR`, `REGISTRATION_ERROR`, `FILE_SAVE_ERROR`, `DB_SAVE_ERROR`, `EVENT_LOOKUP_ERROR`, `DB_DELETE_ERROR` o `RETRIEVAL_ERROR` | #639 |
| INS-E20 | El archivo está vacío (la api no lo controla y la base lo rechaza) | `500 DB_SAVE_ERROR` | initial |
| INS-E21 | Se inscribe sin sesión, o con una sesión inválida, vencida o anterior al último cambio de credencial | `401 UNAUTHORIZED`; no se crea ninguna cuenta ni se inscribe a nadie | #639 |
| INS-E22 | La cuenta de la sesión no tiene el email verificado | `403 EMAIL_NOT_VERIFIED`; no se inscribe. La web muestra INS-10 | #639 |
| INS-E23 | Lista los inscritos de un evento quien no es su autor ni administrador | `403 FORBIDDEN` | #639 |
| INS-E24 | Un administrador se inscribe en un evento privado sin traer el código de invitación vigente y sin su email verificado en la lista de invitados (también si el autor regenera el código o quita su email mientras se inscribe). Se controla después del autor y antes de la inscripción previa, y otra vez al guardar | `403 NOT_INVITED`; no se inscribe | #156 |
