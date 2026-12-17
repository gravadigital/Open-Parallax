# Configuración

OpenParallax tiene dos tipos de configuración: lo que se puede cambiar al ejecutarlo **en local** y
lo que tiene que definir un **servidor**. En local no hace falta nada.

## En local

Cada valor tiene un default que funciona en `docker-compose.yml`. Para cambiar uno, crea `.env`: lo
leen tanto docker compose como el `Makefile`, así que el mismo archivo vale con `make up` y con
`make api` / `make web`. No se versiona.

### Iniciar sesión con Google

El único valor que casi todos van a querer. Sin él, se entra solo con email y contraseña, y la web
oculta el botón de Google.

```sh
# .env
GOOGLE_CLIENT_ID=xxxxxxxx.apps.googleusercontent.com
```

En la consola de Google Cloud, el client ID tiene que incluir `http://localhost:3000` entre sus
orígenes de JavaScript autorizados. No hace falta un client secret: la web usa el flujo implícito, y
la api comprueba con Google que el token se emitió para este client ID y que el email está
verificado.

Después, `make up` (recrea los contenedores con el valor nuevo) o reiniciar `make web`: el
contenedor de la web lee el client ID al arrancar, y `make web`, al iniciar.

### Todo lo demás

| Variable | Default | Para qué sirve |
|---|---|---|
| `WEB_PORT` / `API_PORT` | `3000` / `8080` | Puertos publicados de la web y de la api |
| `POSTGRES_PORT` | `5432` | Puerto publicado de la base |
| `STORAGE_PORT` | `3900` | Puerto publicado de la API S3 del almacenamiento |
| `MAILPIT_PORT` | `8025` | Puerto publicado de Mailpit, que recibe los emails |
| `JWT_SECRET` | un valor fijo de desarrollo | Firma las sesiones |
| `EMAIL_ENABLED` | `true` | Los emails van al Mailpit local (http://localhost:8025); con `false` no se envía ninguno. Con `make api` no se pasa y la api no envía emails. Un servidor real necesita las variables `SMTP_*` de más abajo |
| `GIN_MODE` | `release` (`debug` con `make api`) | `debug` para logs detallados de la api |
| `POSTGRES_DB` / `POSTGRES_USER` / `POSTGRES_PASSWORD` | `openparallax_db` / `openparallax` / `openparallax_password` | Credenciales de la base |
| `S3_ACCESS_KEY_ID` / `S3_SECRET_ACCESS_KEY` / `S3_BUCKET` | `GKopenparallaxlocal01` / un valor fijo de desarrollo / `openparallax` | La clave y el bucket de la api en el almacenamiento. Garage crea los dos al arrancar. El ID necesita 8 caracteres o más (`A-Z a-z 0-9 - _ .`) y el secreto, 16 o más |
| `STORAGE_RPC_SECRET` / `STORAGE_ADMIN_TOKEN` | valores fijos de desarrollo | El secreto interno del almacenamiento y su token de administración (`rpc_secret` y `admin_token` de Garage) |

Cambiar las credenciales de la base después del primer arranque no tiene efecto sobre la base que
ya existe: PostgreSQL solo las lee al inicializar un volumen vacío. Lo mismo pasa con Garage: con su
volumen ya creado, un `S3_SECRET_ACCESS_KEY` distinto no coincide con la clave existente y Garage no
arranca. `make reset` empieza de cero.

## En un servidor

Las dos imágenes publicadas leen su configuración de variables de entorno al arrancar el
contenedor. Ninguna trae la configuración de una instalación, así que la misma imagen sirve en
cualquier lugar: cambiar un valor es recrear el contenedor, no reconstruir la imagen.

### api

**Estas hay que definirlas.** `JWT_SECRET` no tiene default en la api; las demás tienen defaults de
desarrollo, que son públicos:

| Variable | Qué va |
|---|---|
| `JWT_SECRET` | Un secreto aleatorio: `openssl rand -base64 32`. Cambiarlo cierra la sesión de todos |
| `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME` | La conexión a PostgreSQL |
| `DB_SSLMODE` | `require` si la base no está en la misma red privada |
| `STORAGE_PROVIDER` | `s3`. El otro valor, `local`, escribe en el disco del contenedor. `minio` ya no existe: la api no arranca con él |
| `S3_ENDPOINT` | La URL de la API S3, con el esquema: `http://storage:3900`, `https://storage.example.com` |
| `S3_REGION` | Tiene que coincidir con el `s3_region` del servidor. El default de Garage es `garage`, que también es el de la api. Si no coinciden, todo pedido falla con 400 |
| `S3_BUCKET`, `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY` | El bucket y la clave propia de la api, con `read` y `write` sobre él (nunca las credenciales de administración). **El bucket tiene que existir**: la api lo comprueba al arrancar y no lo crea, porque un bucket creado por la API S3 queda en Garage solo con un alias local |
| `FRONTEND_URL` | La URL pública de la web, que se usa en los enlaces de los emails |
| `CORS_ALLOW_ORIGINS` | La URL pública de la web. El default, `*`, acepta cualquier origen |

> Si falta `JWT_SECRET`, la api no arranca y registra `JWT_SECRET is required`. El valor de
> desarrollo de `make` y del archivo de Compose es público: nunca lo reutilices en un servidor.

**Opcionales:**

| Variable | Default | Para qué sirve |
|---|---|---|
| `PORT` | `8080` | Puerto en el que escucha la api |
| `GIN_MODE` | `debug` | En producción, `release`. `debug` agrega los logs de nivel debug y registra cada consulta SQL con sus marcadores, nunca con sus valores |
| `MAX_FILE_SIZE` | `10485760` (10 MB) | La propuesta más grande que se acepta, en bytes |
| `GOOGLE_CLIENT_ID` | vacío | Activa el inicio de sesión con Google. Tiene que ser el mismo que el de la web |
| `EMAIL_ENABLED` | `false` | Con `false`, no se envía ningún email |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASSWORD` | —, `587`, —, — | El servidor de correo |
| `SMTP_SECURE` | `false` | `true` para TLS desde el inicio (puerto 465), `false` para STARTTLS (587) |
| `SMTP_TIMEOUT_SECONDS` | `10` | Segundos que la api espera al servidor de correo en cada paso del envío; si no responde a tiempo, el envío falla |
| `EMAIL_FROM`, `EMAIL_FROM_NAME` | —, `OpenParallax` | El remitente |
| `EMAIL_VERIFICATION_TTL_HOURS` | `24` | Horas que vale el enlace para confirmar el email |
| `EMAIL_VERIFICATION_RESEND_INTERVAL_SECONDS` | `60` | Segundos entre dos enlaces de confirmación de una misma cuenta |
| `EMAIL_VERIFICATION_RATE_LIMIT_PER_MINUTE` | `20` | Intentos de confirmar el email o pedir otro enlace, por cliente y por minuto |
| `LOGIN_RATE_LIMIT_PER_MINUTE`, `REGISTRATION_RATE_LIMIT_PER_MINUTE`, `PASSWORD_RECOVERY_RATE_LIMIT_PER_MINUTE` | `10`, `5`, `3` | Intentos de iniciar sesión, crear una cuenta y pedir la recuperación de la contraseña, por cliente y por minuto |
| `TRUSTED_PROXIES` | vacío | IPs o rangos CIDR, separados por comas, de los proxies inversos cuyo `X-Forwarded-For` identifica al cliente en los límites de intentos. Vacío: el cliente es la dirección que se conecta; detrás de un proxy sin configurarlo, todos los clientes comparten el límite |
| `CORS_ALLOW_METHODS`, `CORS_ALLOW_HEADERS` | los que usa la web | Casi nunca se cambian |

Al arrancar, la api exige `JWT_SECRET`, que los valores numéricos de email, verificación y límites
de intentos sean mayores que 0 y que `TRUSTED_PROXIES` sea válido, y se conecta a la base y al
bucket: si algo de eso falla, no arranca. El resto (el servidor de correo, Google) solo falla cuando se
usa, y un número o booleano mal escrito toma su default sin avisar. Después de desplegar, conviene
revisar `/health`: informa si la base responde.

### web

> **Al actualizar desde una imagen construida antes de la configuración al arrancar:** esas imágenes
> traían la URL de la api incluida y no necesitaban variables. Las imágenes actuales necesitan
> `API_URL` en el contenedor de la web; sin ella, la web apunta a `http://localhost:8080`. Hay que
> agregarla antes de descargar la imagen nueva.

| Variable | Qué va |
|---|---|
| `API_URL` | La URL pública de la api, **como la ve el navegador**: nunca el nombre interno de un contenedor, como `http://api:8080`. Vacía, usa `http://localhost:8080` |
| `GOOGLE_CLIENT_ID` | El mismo valor que el `GOOGLE_CLIENT_ID` de la api, o vacío para ocultar el botón de Google |

```sh
docker run -p 80:80 \
  -e API_URL=https://api.example.com \
  -e GOOGLE_CLIENT_ID=xxxxxxxx.apps.googleusercontent.com \
  gravadigital/openparallax-web:1.2.3
```

Cómo funciona: la web es un paquete de archivos estáticos, y Create React App incluiría cualquier
`REACT_APP_*` en él al construirlo. En cambio, al arrancar el contenedor, un script escribe estas dos
variables en `/config.js`, que `index.html` carga antes de la aplicación. El archivo se sirve con
`Cache-Control: no-store`, así que un valor nuevo se toma en la siguiente carga de la página. El
contenedor registra lo que escribió: `runtime config: API_URL=...`.

`REACT_APP_API_URL` y `REACT_APP_GOOGLE_CLIENT_ID` siguen funcionando, pero solo fuera de Docker:
`make web` los usa, porque no hay un contenedor que escriba `config.js`.
