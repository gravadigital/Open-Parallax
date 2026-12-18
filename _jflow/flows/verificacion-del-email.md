---
flow: verificacion-del-email
requirements: [ACC-01, ACC-13, ACC-14, NOT-12]
modules: [api.participant, api.email]
---

# Verificación del email

Una cuenta con email y contraseña verifica su email con el enlace que recibe, antes de inscribirse.

| # | From → To | What happens | Operation / table | Rules |
|---|---|---|---|---|
| 1 | web → api.participant | Se crea la cuenta con email y contraseña | `createUser` → `users` | ACC-01 |
| 2 | api.participant → api.email | Se envía el enlace dentro del pedido; si falla, la cuenta no se crea | SMTP | NOT-12, GAR-21 |
| 3 | web → api.participant | Quien abre el enlace lo verifica, con o sin sesión | `verifyEmail` → `users` | ACC-13 |
| 4 | web → api.participant | Con sesión y sin verificar, pide otro enlace | `requestVerificationEmail` → `users`, SMTP | ACC-14 |
