---
flow: recuperacion-de-cuenta-con-google
requirements: [ACC-04, ACC-12, ACC-16]
modules: [api.participant]
---

# Recuperación de una cuenta con Google

El dueño de un email entra con Google y recupera la cuenta que alguien registró con ese email; si el email no estaba verificado, elige su nombre antes de entrar.

| # | From → To | What happens | Operation / table | Rules |
|---|---|---|---|---|
| 1 | web → api.participant | Entra con Google: la cuenta del email se vincula, pierde la contraseña y, si el email no estaba verificado, queda con el nombre por elegir; la respuesta trae la sesión y lo dice, con el nombre de Google | `verifyGoogleToken` → `users` | ACC-04, ACC-16, GAR-18 |
| 2 | web | No guarda la sesión ni muestra el nombre anterior: abre «Elige tu nombre» con el nombre de Google propuesto (vacío si entró con una contraseña, `authenticateUser`) | — | ACC-16 |
| 3 | web → api.participant | Elige el nombre con esa sesión; se guarda bajo el bloqueo del nombre y la cuenta deja de tenerlo por elegir | `chooseAccountName` → `users` | ACC-11, ACC-E11, ACC-E30, GAR-26 |
| 4 | web | Guarda la sesión con el nombre nuevo, muestra el aviso si la vinculación borró la contraseña y sigue a donde iba | — | ACC-12 |
