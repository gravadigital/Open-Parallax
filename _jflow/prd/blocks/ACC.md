---
prefix: ACC
name: Cuentas y acceso
surfaces: [Web]
covers: Crear una cuenta con email o con Google, verificar el email, iniciar sesión, recuperar la contraseña y mantener la sesión
entities: [Usuario]
last_requirement: ACC-16
last_failure: ACC-E30
---

# ACC — Cuentas y acceso

## Requirements

| ID | Requirement | Actor | Origin |
|---|---|---|---|
| ACC-01 | Un visitante crea una cuenta con nombre (2 a 100 caracteres), apellido opcional (la web no lo pide), email y contraseña, y queda con la sesión iniciada y el email sin verificar; recibe por email el enlace para verificarlo (NOT-12). La web avisa «Te enviamos un enlace a {email} para confirmar tu email.» | U-01 | #639 |
| ACC-02 | Un usuario inicia sesión con email y contraseña y recibe una sesión que vale 24 horas, sin renovación | U-02 | initial |
| ACC-03 | Un visitante entra con su cuenta de Google: si ya tiene cuenta, inicia sesión; si es nueva, elige el nombre que lo identifica (3 a 100 caracteres en la web) y se crea la cuenta, sin contraseña | U-01 | initial |
| ACC-04 | Al entrar con Google, si no hay una cuenta con esa identidad de Google pero sí una con el mismo email y sin identidad de Google vinculada, la identidad de Google queda vinculada a esa cuenta, se borra la contraseña que tuviera, el email queda verificado y las sesiones abiertas de la cuenta dejan de valer: quien la había definido ya no inicia sesión con ella | — | #639 |
| ACC-05 | Un usuario pide recuperar la contraseña con su email y recibe por email un enlace que vence en 1 hora y sirve una sola vez; pedir un enlace nuevo deja sin efecto el anterior, también con dos pedidos seguidos (GAR-24). La respuesta es la misma y no espera nada que dependa de la cuenta: buscarla, generar y guardar el enlace y enviar el email ocurren en segundo plano, después de responder, así que tarda lo mismo exista o no la cuenta | U-01 | #740 |
| ACC-06 | Con el enlace, el usuario define una contraseña nueva; es también como una cuenta creada al inscribirse en un evento, o una creada con Google, define su primera contraseña (la de Google sigue entrando también con Google). La cuenta queda con el email verificado y las sesiones abiertas de la cuenta dejan de valer | U-01 | #639 |
| ACC-07 | Toda cuenta nueva tiene el rol global participant; el rol admin solo se asigna escribiendo en la base | — | #642 |
| ACC-08 | Un usuario con sesión consulta el identificador, nombre, apellido, email, rol y fecha de alta de su propia cuenta; un administrador, los de cualquier usuario | U-02 | #639 |
| ACC-09 | Las contraseñas tienen al menos 8 caracteres y hasta 72 bytes | — | initial |
| ACC-10 | En la web, cuando una operación responde 401 (sesión vencida o inválida, pero también cualquier otro 401), la sesión se cierra sin recargar la página; subir o descargar una propuesta no la cierra. Una pantalla que requiere sesión lleva a iniciar sesión y, después, vuelve a donde estaba | U-02 | initial |
| ACC-11 | El nombre elegido al crear una cuenta con Google, o al elegirlo después de recuperar la cuenta con Google (ACC-16), no puede coincidir con el de otra cuenta | — | #719 |
| ACC-12 | Al entrar con Google, si la vinculación borró la contraseña de la cuenta, la web lo avisa: «Tu cuenta ahora entra con Google. Si quieres usar también una contraseña, créala con «¿La olvidaste?».»; si además tiene que elegir su nombre (ACC-16), el aviso aparece después de elegirlo | U-02 | #719 |
| ACC-13 | Quien abre el enlace de verificación, con o sin sesión, verifica el email de la cuenta: el enlace vence en el **vencimiento del enlace de verificación**, sirve una sola vez y no cambia las sesiones abiertas. La web muestra «Tu email quedó confirmado» | U-02 | #639 |
| ACC-14 | Un usuario con sesión y el email sin verificar pide otro enlace: se le envía uno nuevo dentro del pedido, que deja sin efecto el anterior, a lo sumo uno por **intervalo entre enlaces de verificación** | U-02 | #639 |
| ACC-15 | El email de una cuenta queda verificado también al crearla con Google (ACC-03), al vincular Google (ACC-04) y al definir la contraseña con el enlace de recuperación (ACC-06) | — | #639 |
| ACC-16 | Al entrar con Google, si la vinculación (ACC-04) encontró la cuenta con el email sin verificar, el nombre de la cuenta queda por elegir: antes de entrar, la web pide al dueño que elija su nombre con el mismo paso que al crear una cuenta con Google (ACC-03), con el nombre de Google propuesto, y no le muestra el nombre anterior. Mientras no lo elija, cada vez que entra, con Google o con una contraseña definida con el enlace (ACC-06), se le vuelve a pedir. Si el email ya estaba verificado, la cuenta conserva su nombre y entra como siempre | U-02 | #719 |

## Failure conditions

| ID | Condition | Result | Origin |
|---|---|---|---|
| ACC-E1 | Faltan datos o no cumplen su formato (nombre, email, contraseña de menos de 8 caracteres, token) | `400 INVALID_PAYLOAD`, con el detalle de cada campo; solo al pedir el enlace de recuperación, sin detalle (definir la contraseña con el enlace sí lo trae, también cuando el token falta o tiene otro formato) | #738 |
| ACC-E2 | La contraseña supera los 72 bytes (una de menos de 8 caracteres es ACC-E1) | `400 INVALID_PASSWORD`; la web: «La contraseña no cumple los requisitos. Elige una más segura.» | initial |
| ACC-E3 | Ya hay una cuenta con ese email (también una creada al inscribirse en un evento, o una creada al mismo tiempo) | `409 EMAIL_ALREADY_EXISTS`, y no se crea la cuenta; la web: «Ya hay una cuenta con este email. Inicia sesión o recupera tu contraseña.» | #750 |
| ACC-E4 | El email no tiene cuenta, la contraseña no es la suya, o la cuenta no tiene contraseña (es de Google o se creó al inscribirse) | `401 INVALID_CREDENTIALS`, el mismo en los tres casos; la web: «El correo o la contraseña no son correctos. Si entras con Google o aún no tienes contraseña, usa Google o «¿La olvidaste?».» | #643 |
| ACC-E7 | El enlace de recuperación no existe o ya se usó (en la web, también si el enlace no trae token) | `400 INVALID_RESET_TOKEN`; la web: «El enlace no es válido o venció» | initial |
| ACC-E8 | El enlace de recuperación venció | `400 EXPIRED_RESET_TOKEN`; la web: «El enlace no es válido o venció» | initial |
| ACC-E9 | El token de Google es inválido, venció, se emitió para otra aplicación o su email no está verificado | `401 INVALID_GOOGLE_TOKEN` | initial |
| ACC-E10 | Google no responde, o el login con Google no está configurado | `500 GOOGLE_API_ERROR` | initial |
| ACC-E11 | El nombre elegido con Google, al crear la cuenta o al elegirlo después de recuperarla (ACC-16), ya lo usa otra cuenta, también una que lo elige con Google al mismo tiempo | `409 USERNAME_ALREADY_EXISTS`; la web: «Ese nombre ya está en uso. Prueba con otro.» | #719 |
| ACC-E12 | El usuario consultado no existe, o su identificador no es válido | `404 USER_NOT_FOUND` | initial |
| ACC-E13 | Una operación que requiere sesión llega sin ella, con un formato inválido, con un token inválido o vencido, o con uno emitido antes de que se definiera la contraseña con el enlace de recuperación o se vinculara Google a la cuenta | `401 UNAUTHORIZED` (`{error, message}`); la web cierra la sesión (salvo al subir o descargar una propuesta) | #639 |
| ACC-E14 | Falla interna al crear la cuenta, guardar el enlace de verificación, la contraseña o el nombre elegido (ACC-16), verificar el email, leer la cuenta para comprobar la sesión, o firmar la sesión; también un email que la api acepta y la base rechaza por su formato | `500 CREATION_ERROR`, `TOKEN_GENERATION_ERROR`, `DB_ERROR` o `INTERNAL_ERROR` | #719 |
| ACC-E15 | Al crear la cuenta con Google, ya hay una cuenta con ese email (también una creada al inscribirse en un evento, o una creada al mismo tiempo) | `409 EMAIL_ALREADY_EXISTS`, como ACC-E3, y no se crea la cuenta; la web: «Ya hay una cuenta con este email. Inicia sesión o recupera tu contraseña.» | #741 |
| ACC-E16 | Al entrar con Google, la cuenta con ese email tiene vinculada otra identidad de Google | `409 GOOGLE_IDENTITY_MISMATCH`, no se entra y nada cambia; la web: «Este email ya tiene cuenta con otra cuenta de Google. Ingresa con esa cuenta o con tu contraseña.» | #645 |
| ACC-E17 | El enlace de verificación no existe o ya se usó (en la web, también si no trae token) | `400 INVALID_VERIFICATION_TOKEN`; la web: «El enlace no es válido o venció» y, con sesión y sin verificar, «Reenviar enlace» | #639 |
| ACC-E18 | El enlace de verificación venció | `400 EXPIRED_VERIFICATION_TOKEN`; la web, como ACC-E17 | #639 |
| ACC-E19 | Se pide otro enlace antes del **intervalo entre enlaces de verificación** | `429 VERIFICATION_EMAIL_TOO_SOON`, con los segundos que faltan; no se envía nada; la web: «Espera un momento antes de pedir otro enlace.» | #639 |
| ACC-E20 | Se pide otro enlace con el email ya verificado | `409 EMAIL_ALREADY_VERIFIED`; no se envía nada; la web: «Tu email ya está confirmado.» | #639 |
| ACC-E21 | Con el envío de emails habilitado, el email de verificación no se puede enviar al crear la cuenta o al pedir otro | `500 EMAIL_SEND_ERROR`; al crearla, la cuenta no se crea; la web: «No pudimos enviarte el email. Intenta de nuevo en unos minutos.» | #639 |
| ACC-E22 | Se pide otro enlace con el envío de emails deshabilitado | `503 EMAIL_DISABLED`; no se envía nada; la web: «No pudimos enviarte el email. Intenta de nuevo en unos minutos.» | #639 |
| ACC-E23 | Un usuario que no es administrador consulta los datos de otro usuario | `403 FORBIDDEN` | #639 |
| ACC-E24 | Un mismo cliente supera el **límite de intentos de verificación** al verificar el email o pedir otro enlace | `429 TOO_MANY_REQUESTS`, con `Retry-After`; no se verifica ni se envía nada; la web: «Demasiados intentos. Espera un minuto.» | #739 |
| ACC-E25 | Un mismo cliente supera el **límite de intentos de inicio de sesión** | `429 TOO_MANY_REQUESTS`, con `Retry-After`; no se inicia sesión; la web: «Demasiados intentos. Espera un minuto.» | #650 |
| ACC-E26 | Un mismo cliente supera el **límite de intentos de registro** | `429 TOO_MANY_REQUESTS`, con `Retry-After`; no se crea la cuenta ni se envía nada; la web: «Demasiados intentos. Espera un minuto.» | #650 |
| ACC-E27 | Un mismo cliente supera el **límite de intentos de recuperación** | `429 TOO_MANY_REQUESTS`, con `Retry-After`; no se envía nada; la web: «Demasiados intentos. Espera un minuto.» | #650 |
| ACC-E28 | Al pedir recuperar la contraseña, falla en segundo plano buscar la cuenta, generar o guardar el enlace o enviar el email, el envío está deshabilitado, o la api se reinicia antes de terminar | la respuesta ya fue `200` y no cambia; un enlace que no se guardó no se envía, y uno guardado que no se envía queda guardado pero no llega; la falla queda solo en el log, sin avisar al usuario | #740 |
| ACC-E29 | Al crear la cuenta con Google, el email no tiene cuenta pero la identidad de Google ya tiene una (con otro email) | `409 GOOGLE_IDENTITY_ALREADY_EXISTS` y no se crea la cuenta; la web: «Inicia sesión para continuar.» | #741 |
| ACC-E30 | Se elige el nombre de una cuenta que no lo tiene por elegir | `409 NAME_NOT_PENDING` y el nombre no cambia | #719 |
