# How it is tested

How each entry point of the product is tested end to end, against `make up` and through its real interface: the identity each role comes in with and how each external system is replaced. `jflow.py def-check` requires a row per surface, per exposed interface (`Exposes` in services.md), per role and per external integration.

## Entry points

| Entry point | Type | Service | Actors | How it is tested | Test | Origin |
|---|---|---|---|---|---|---|
| Web | web | web | U-01, U-02, U-03 | Playwright (Chromium, en su imagen oficial) contra la web de `make up`: crea la cuenta en la pantalla de registro, crea el evento con el asistente, abre la inscripción y mira el evento sin sesión; una cuenta nueva no se inscribe hasta abrir el enlace de verificación que lee de Mailpit, pide otro enlace y abre el anterior, ya sin validez; un inscrito sube su propuesta y una segunda subida desde otra pestaña se rechaza; el autor abre «¿Cerrar votación y publicar?» sin rankings enviados y solo puede seguir esperando; la dueña de un email registrado por otro entra con Google, ve el aviso de que su cuenta ahora entra con Google y la contraseña anterior ya no sirve (quien la había puesto ve el mismo aviso que con una contraseña incorrecta, sin saber que la cuenta es de Google), y otra identidad de Google con el mismo email se rechaza en el login y en el registro; quien pide recuperar la contraseña ve la misma pantalla, sin esperar, exista o no la cuenta, y el enlace llega después a Mailpit; al final, un cliente que agotó sus intentos por minuto ve en el login, el registro y la recuperación que debe esperar un minuto (las capturas quedan en `reports/screenshots/`); un error de consola no esperado falla el test | `services/web/e2e/tests/` | #643 |
| api HTTP | HTTP | api | U-01, U-02, U-03, U-04 | Cliente HTTP en Go contra la api de `make up`, con el token que la api emite a cada usuario al crear la cuenta o iniciar sesión: el ciclo completo de un evento, una propuesta por inscrito con subidas simultáneas, que ni el autor ni el administrador actúan en nombre de un inscrito, la publicación de resultados sin rankings completos (rechazada, sin avisos en la web ni por email) y con dos publicaciones simultáneas (una sola publica y avisa), el administrador, que solo el autor o un administrador configura la votación, genera asignaciones y recalcula los resultados (también con una sesión emitida con el rol organizer antes de #642, que el test firma con el `JWT_SECRET` de `make up`), que toda cuenta nueva, con email y contraseña o con Google, tiene el rol participant, el login con Google (también la vinculación por email de una cuenta con contraseña, que la pierde, y el rechazo de otra identidad de Google con el mismo email), la recuperación de contraseña por email, la inscripción solo de la cuenta de la sesión con el email verificado, la verificación y el reenvío del enlace, los límites de intentos por cliente (verificar el email, iniciar sesión, registrarse y pedir recuperar la contraseña), la lista de inscritos y los datos de una cuenta solo para quien corresponde, y las sesiones que dejan de valer al recuperar la contraseña o vincular Google | `services/api/e2e/` | #642 |

## Test identities

| Role | How the identity is obtained in tests | Origin |
|---|---|---|
| participant | Cada test crea sus usuarios con `POST /api/v1/users` (o la pantalla de registro) y usa el token que devuelve, o inicia sesión con `POST /api/v1/users/authenticate`. La api es su propio emisor: no hay proveedor externo que reemplazar. Para inscribirse, el test verifica el email con el enlace que lee de Mailpit (DEC-16) | #639 |
| admin | Usuario sembrado por `e2e-seed` (`infra/e2e/seed.sql`, perfil de test): `admin.e2e@openparallax.test`, contraseña `e2e-password-123`; el test inicia sesión con email y contraseña | initial |

## External systems

| System | How it is replaced in tests | Origin |
|---|---|---|
| INT-01 Google Identity (OAuth 2.0) | Google falso (`services/api/e2e/fakegoogle`, servicio `fake-google` de `docker-compose.test.yml`): responde tokeninfo y userinfo para tokens `e2e:{sub}:{email}:{nombre}` con la audiencia `e2e-google-client`; la api apunta a él con `GOOGLE_TOKENINFO_URL` y `GOOGLE_USERINFO_URL`. En la web, Playwright reemplaza el script de Google (`https://accounts.google.com/gsi/client`, con `page.route`) por uno que entrega a la web un token `e2e:…` de ese Google falso: de ahí en adelante, la web y la api son las reales. La ventana de Google en sí no se prueba de punta a punta | #645 |
| INT-02 Servidor SMTP | Mailpit de `make up` (STARTTLS con un certificado local en el que la api confía por `SSL_CERT_DIR`); los tests de la api y de la web leen los emails con su API (`MAILPIT_URL`), también los enlaces de verificación | #639 |
| INT-03 Almacenamiento S3 (Garage) | La versión local: Garage de `make up`, con el bucket creado al arrancar. El test de integración del almacenamiento levanta su propio Garage con testcontainers | initial |

## How to run them

`make test-e2e` levanta el producto con `docker-compose.yml` y `docker-compose.test.yml` (Google falso, la api y la web apuntadas a él; la api confía en el `X-Forwarded-For` de cualquier proxy, para que cada test sea su propio cliente en los límites de intentos, deja pedir otro enlace de verificación a los 3 segundos en vez de 60 y admite 100 inicios de sesión, registros y recuperaciones por cliente y minuto en vez de 10, 5 y 3, porque las suites los hacen muchas veces desde una misma dirección), espera a que la api responda `/health`, corre `e2e-seed` y después los tests de cada servicio: `make -C services/api test-e2e` (Go, tag `e2e`) y `make -C services/web test-e2e` (Playwright en `mcr.microsoft.com/playwright:v1.65.1-noble`, red del host). Si `make up` estaba corriendo, recrea la api y la web con la configuración de test; un `make up` posterior las vuelve a la normal.

Los datos los crea cada test (nombres y emails únicos por corrida); solo la identidad admin viene del seed. Los reportes quedan en `reports/junit/api-e2e.xml` y `reports/junit/web-e2e.xml`. Corren solo en local, nunca en el CI.
