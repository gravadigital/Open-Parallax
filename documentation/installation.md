# Instalación

Todo se ejecuta desde la raíz del repositorio con `make`. `make` solo lista los comandos.

## Qué hace falta

| | |
|---|---|
| **Docker** con Compose v2 | para el entorno: PostgreSQL, Garage (almacenamiento S3), Mailpit y, si se quiere, la api y la web |
| **Go 1.26** | solo para ejecutar o probar la api fuera de Docker; ver [`services/api/go.mod`](../services/api/go.mod) |
| **Node.js 22** | solo para ejecutar o probar la web fuera de Docker; ver [`services/web/.nvmrc`](../services/web/.nvmrc) |
| **make** | viene con Linux y macOS |

No hace falta ningún archivo de configuración: cada valor tiene un default que funciona en local.
Qué se puede cambiar está en [configuration.md](configuration.md).

## Todo en Docker

La forma más rápida de verlo funcionando. Construye los dos servicios desde el repositorio:

```sh
make up
```

| | |
|---|---|
| web | http://localhost:3000 |
| api | http://localhost:8080 |
| Mailpit (los emails que envía la api) | http://localhost:8025 |

La base arranca vacía y la api aplica las migraciones al arrancar. No se carga ningún usuario ni
evento de ejemplo: para entrar, crea una cuenta desde la web. El enlace para confirmar el email, que
hace falta para inscribirse en un evento, llega a Mailpit.

```sh
make stop     # detiene todo y conserva los datos: el que conviene al terminar el día
make down     # quita los contenedores y conserva los datos
make reset    # quita todo, datos incluidos
make logs     # sigue los logs; un solo servicio con: make logs s=api
```

El servicio de almacenamiento ejecuta Garage, que no tiene consola web. Para ver los archivos
guardados, se usa su CLI dentro del contenedor:

```sh
docker compose exec storage /garage bucket info openparallax
docker compose exec storage /garage key list
```

`make up` siempre reconstruye, así que toma los cambios del código. Los cambios de configuración no
necesitan reconstruir: los contenedores la leen al arrancar.

## Cada parte a mano

Para trabajar en el código: la base, Garage y Mailpit en Docker; la api y la web en la máquina, cada
una con su propia recarga. Tres terminales:

```sh
make infra    # 1. base + Garage + Mailpit; Garage crea el bucket
make api      # 2. la api con go run, en :8080
make web      # 3. la web con npm start, en :3000
```

`make dev` hace lo mismo en una sola terminal: levanta `make infra` y ejecuta la api y la web juntas.

- `make infra` detiene los contenedores `api` y `web` si están corriendo, para liberar sus puertos.
  Usa la misma base que `make up`: pasar de uno a otro conserva los datos.
- `make api` le pasa a la api la configuración que apunta al entorno. Los defaults propios de la api
  no coinciden con él, por eso ejecutar `go run` directamente no logra conectarse.
- `make web` instala las dependencias la primera vez. Se recarga con cada cambio; la api no, así que
  hay que reiniciar `make api` después de cambiar código en Go.

## Pruebas

```sh
make test-unit          # api (go test -race) y web (Jest), sin Docker
make test-integration   # pruebas de integración de la api, contra el PostgreSQL del entorno y un Garage propio
make test-e2e           # levanta el producto con la configuración de pruebas y ejecuta las pruebas de punta a punta
make check              # lint + typecheck + todos los niveles de pruebas
```

Las pruebas de integración usan su propia base, `openparallax_test`, dentro del PostgreSQL del
entorno, así que nunca tocan los datos con los que se trabaja. Las pruebas del almacenamiento
levantan su propio contenedor de Garage, descartable, con testcontainers: necesitan Docker pero no
el Garage del entorno.

El CI ejecuta lint, typecheck y las pruebas unitarias y de integración en cada pull request y en cada
push a `main` o `dev`, salvo cuando el cambio es solo de documentación; ver [`.github/workflows/ci.yml`](../.github/workflows/ci.yml). Las pruebas de punta a punta se
ejecutan solo en local.

## Problemas frecuentes

**`port is already allocated`**: otro programa usa ese puerto. Se cambia en `.env`
(`WEB_PORT=3001`, `API_PORT=8081`, …); ver [configuration.md](configuration.md).

**La api no arranca: `bucket "openparallax" not reachable`**: la api comprueba el bucket al arrancar
y nunca lo crea. Garage lo crea al arrancar, así que `make logs s=storage` muestra qué pasó. Un `400`
en ese mensaje significa que `S3_REGION` no coincide con el `s3_region` de Garage (`garage`).

**Garage no arranca después de cambiar `S3_SECRET_ACCESS_KEY`**: el secreto nuevo no coincide con la
clave que ya está en su volumen. `make reset` empieza de cero, datos incluidos.

**La web carga pero no muestra datos**: la api no está corriendo, o no está en la URL que tiene
configurada la web (`API_URL` en el contenedor; con `make web`, el `API_PORT` de `.env`).
`curl http://localhost:8080/health` tiene que responder `"status":"ok"`.

**Se cerró la sesión después de cambiar `JWT_SECRET`**: es lo esperado, las sesiones abiertas dejan
de valer. Hay que volver a iniciar sesión.

## En un servidor

Este repositorio solo ejecuta OpenParallax en local. Las imágenes publicadas son
`gravadigital/openparallax-api` y `gravadigital/openparallax-web` en Docker Hub; cómo las ejecuta un
servidor está en un repositorio de despliegue aparte. Qué tiene que configurar un servidor está en
[configuration.md](configuration.md).
