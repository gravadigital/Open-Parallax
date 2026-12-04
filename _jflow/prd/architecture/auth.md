# Auth

## Credentials

| ID | Credential | Issuer | Obtained | Lifetime and renewal | Revocation | Origin |
|---|---|---|---|---|---|---|
| CRED-01 | Sesión (JWT HS256 con `user_id`, `email`, `role` y el momento de emisión en milisegundos, firmado con `JWT_SECRET`) | api | Al crear la cuenta, iniciar sesión, o entrar con Google | 24 horas; no se renueva | Deja de valer al definir la contraseña con el enlace de recuperación o al vincular Google a la cuenta; la api lo comprueba en cada pedido consultando la cuenta (GAR-20) | #639 |
| CRED-02 | Contraseña (hash bcrypt) | el usuario | Al crear la cuenta o por el enlace de recuperación | Sin vencimiento | Se reemplaza con el enlace de recuperación, y se borra al vincular Google a la cuenta por su email (ACC-04) | #645 |
| CRED-03 | Enlace de recuperación (token aleatorio de 32 bytes) | api | Al pedir recuperar la contraseña, por email | 1 hora; un solo uso | Se consume al usarse; uno nuevo reemplaza al anterior | initial |
| CRED-04 | Token de acceso de Google | Google | En la web, con el flujo implícito de Google | El de Google | El de Google | initial |
| CRED-05 | Enlace de verificación del email (token aleatorio de al menos 128 bits, guardado como hash) | api | Al crear la cuenta con email y contraseña o al pedir otro, por email | **Vencimiento del enlace de verificación**; un solo uso | Se consume al usarse; uno nuevo reemplaza al anterior | #639 |

## Use

| Credential | Role | From | Passes through | Verifies | Origin |
|---|---|---|---|---|---|
| CRED-01 | participant, organizer, admin | web | `Authorization: Bearer` | api: firma, vencimiento y emisión posterior a «sesiones válidas desde» de la cuenta, leído de la base; el rol se toma del token | #639 |
| CRED-02 | participant, organizer, admin | web | cuerpo de `POST /api/v1/users/authenticate` | api.participant | initial |
| CRED-03 | — | email → web | cuerpo de `POST /api/v1/users/reset-password` | api.participant | initial |
| CRED-04 | — | web | cuerpo de `POST /api/v1/auth/google/verify` y `/register` | api, con Google: audiencia igual a `GOOGLE_CLIENT_ID` y email verificado | initial |
| CRED-05 | — | email → web | cuerpo de `POST /api/v1/users/verify-email` | api.participant | #639 |

## Roles

| Role | Actors | Allows | Origin |
|---|---|---|---|
| participant | U-02, U-03 | Todo lo que no es exclusivo de los otros roles; gestionar los eventos de los que es autor | initial |
| organizer | U-05 | Además: configurar la votación, generar asignaciones y recalcular los resultados de cualquier evento | initial |
| admin | U-04 | Además: actuar como autor en cualquier evento y ver eventos en Creación ajenos | initial |

## External identity providers

| Provider | Protocol | For which roles | Data it takes | How it is linked to the account | Reference | Origin |
|---|---|---|---|---|---|---|
| Google | OAuth 2.0 (token de acceso; tokeninfo y userinfo) | participant | Identidad (`sub`), email verificado, nombre | Por la identidad de Google; si no existe, por el email de una cuenta existente sin otra identidad de Google vinculada, a la que se le borra la contraseña (ACC-04); si la cuenta tiene otra identidad, se rechaza (ACC-E16) | INT-01 | #645 |
