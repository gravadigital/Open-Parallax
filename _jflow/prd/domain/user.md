---
entity: Usuario
tables: [users]
describes: Persona con cuenta, con contraseña, con Google o creada al inscribirse en un evento
---

# Usuario

## Attributes

| Attribute | Type | Required | Constraints | Personal data | Origin |
|---|---|---|---|---|---|
| nombre | texto | sí | 2 a 100 caracteres al crear la cuenta con email y contraseña o con Google; con Google (al crear la cuenta o al elegirlo después de recuperarla, ACC-16), además, sin tabulaciones ni saltos de línea y sin coincidir (exacto, distingue mayúsculas) con el de ninguna otra cuenta; fuera de ese caso puede repetirse. Inscribirse en un evento no lo fija: las cuentas creadas al inscribirse antes de #639 conservan el nombre que se dio entonces | sí | #719 |
| nombre por elegir | sí/no | sí | sí cuando la vinculación con Google (ACC-04) encontró el email sin verificar; vuelve a no al elegir el nombre (ACC-16). No en las demás cuentas, también en las vinculadas antes de #719 (DEC-41) | no | #719 |
| contraseña borrada al vincular | sí/no | sí | sí cuando la vinculación con Google (ACC-04) borró la contraseña y dejó el nombre por elegir: el aviso de ACC-12 sigue pendiente para cuando se elija el nombre, también en una entrada posterior con Google, salvo que la cuenta haya definido una contraseña con el enlace (ACC-06); vuelve a no al elegir el nombre (ACC-16) | no | #719 |
| apellido | texto | no | — | sí | initial |
| email | email | sí | único (distingue mayúsculas); formato validado por la api y, además, por la base (solo letras, dígitos y `._%+-`, dominio con terminación de 2 o más letras) | sí | initial |
| contraseña | texto | no | al menos 8 caracteres y hasta 72 bytes; se guarda su hash bcrypt. Vacía en cuentas de Google y en las creadas al inscribirse, hasta que se define con el enlace de recuperación; se borra al vincular Google a la cuenta por su email (ACC-04) | no | #645 |
| identidad de Google | texto | no | única; una vez vinculada no se reemplaza | sí | #645 |
| rol global | enum | no | participant o admin; participant al crear la cuenta | no | #642 |
| token de recuperación | texto | no | aleatorio de 32 bytes (64 caracteres hexadecimales en el enlace), único, guardado como hash; uno solo por cuenta: pedir otro lo reemplaza; se borra al usarse | no | #651 |
| vencimiento del token de recuperación | fecha y hora | no | 1 hora después de pedirlo | no | initial |
| último pedido de recuperación | fecha y hora | no | momento en que llegó el último pedido de recuperación que guardó un enlace; no se borra al usar el enlace, y un pedido anterior ya no guarda el suyo (GAR-24) | no | #740 |
| email verificado | fecha y hora | no | momento en que se verificó; vacío mientras no se verifica. Se completa con el enlace de verificación (ACC-13), al crear o vincular la cuenta con Google o al definir la contraseña con el enlace de recuperación (ACC-15) | no | #639 |
| token de verificación | texto | no | aleatorio de al menos 128 bits, único, guardado como hash; uno solo por cuenta: pedir otro lo reemplaza; se borra al usarse | no | #639 |
| vencimiento del token de verificación | fecha y hora | no | **vencimiento del enlace de verificación** después de enviarlo | no | #639 |
| último envío de verificación | fecha y hora | no | para el **intervalo entre enlaces de verificación** | no | #639 |
| sesiones válidas desde | fecha y hora | no | las sesiones emitidas antes no valen (INV-15); se actualiza al definir la contraseña con el enlace de recuperación y al vincular Google | no | #639 |

## Relationships

- Un Usuario es autor de cero o más Eventos.
- Un Usuario tiene cero o más Inscripciones, Propuestas, Asignaciones, Votos, Borradores de voto y Notificaciones.

## Removal

Nunca: no hay forma de eliminar una cuenta.

## States

| State | Type | Meaning | Origin |
|---|---|---|---|
| con contraseña | initial | Creada con email y contraseña (ACC-01) o con la contraseña definida por enlace | initial |
| con Google | initial | Creada o vinculada con Google (ACC-03, ACC-04), sin contraseña: al vincularla se borra la que tuviera | #645 |
| sin contraseña | initial | Creada al inscribirse en un evento antes de #639; ya no se crean cuentas así | #639 |
| con Google y contraseña | final | Cuenta de Google que además definió una contraseña con el enlace (ACC-06) | initial |

La verificación del email es independiente de los estados (con contraseña, con Google, sin contraseña): cualquiera de ellos puede tener el email verificado o no.

## Transitions

| From | To | Triggered by | Origin |
|---|---|---|---|
| sin contraseña | con contraseña | ACC-06 | initial |
| con contraseña | con Google | ACC-04 | initial |
| sin contraseña | con Google | ACC-04 | initial |
| con Google | con Google y contraseña | ACC-06 | initial |
