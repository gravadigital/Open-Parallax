# Changelog

Los cambios notables del proyecto se documentan en este archivo.

El formato sigue [Keep a Changelog](https://keepachangelog.com/es-ES/1.1.0/) y el
versionado es [Semantic Versioning](https://semver.org/lang/es/).

## Política de versionado

Todo el monorepo comparte **una sola versión**: `api` y `web` se publican juntas y
llevan siempre el mismo número.

Qué significa cada salto:

| Salto | Cuándo |
|---|---|
| **major** | Cambio incompatible en la API HTTP. |
| **minor** | Funcionalidad nueva, compatible hacia atrás. |
| **patch** | Correcciones y cambios internos sin efecto en el contrato. |

El esquema de la base no se versiona aparte: las migraciones corren al arrancar la
api y se esperan aditivas.

### Sacar un release

La versión vive en `VERSION` y en `services/web/package.json`. Un script escribe los dos:

```sh
scripts/set-version.sh 1.2.3      # sube todo
scripts/set-version.sh --check    # verifica que coincidan (lo corre el CI)
```

Después pasa las entradas de `[Unreleased]` bajo el encabezado nuevo, haz commit en
`dev`, fusiona `dev` en `main` y crea el tag:

```sh
git tag v1.2.3 && git push origin v1.2.3
```

Pushear el tag es lo que publica. `release.yml` vuelve a verificar que el tag coincida
con el árbol, corre la suite y sube dos imágenes a Docker Hub —
`gravadigital/openparallax-{api,web}`, cada una con los tags `1.2.3`, `1.2` y `latest`.

Un tag que no coincide con `VERSION` falla antes de construir nada, así que una imagen
mal etiquetada nunca llega al registry.

### El tag `dev`

Aparte de los releases, cada push a `dev` republica las dos imágenes con el tag `dev`,
pisando las anteriores. Es un puntero móvil a la punta de la rama, útil para un entorno
de staging; no es un release y no promete estabilidad.

Cada build publica además un tag inmutable `dev-<sha>`, para que una imagen dev puntual
siga siendo alcanzable después de que el tag `dev` se movió.

Para correr un servidor contra él, su compose (en el repo de deploy) tiene que bajar
`gravadigital/openparallax-{api,web}:dev`.

---

## [Unreleased]

### Agregado

- **Monorepo**: `api`, `web` y `deploy` pasan a vivir en un solo repositorio.
- **Documentación de producto** en `docs/`: PRD, arquitecturas por servicio con sus
  convenciones, 8 ADRs, flujos cross-service, relevamiento de UX y design system.
- **CI en GitHub Actions**: `ci.yml` (suite en cada PR), `dev-images.yml` (imágenes
  `dev` en cada push a la rama) y `release.yml` (imágenes inmutables por tag).
- **Versionado único** del monorepo, con `scripts/set-version.sh` como única puerta.
- **Resultados públicos** (REQ-002): los resultados y el avance de la votación se ven sin
  sesión. Nuevo `POST /events/{id}/distributed-results/recalculate` (autenticado) para
  recalcular el ranking a pedido.
- **Progreso de la votación** en el panel de ranking (`{x} of {y} participants have voted`) y
  contador de participantes en la tarjeta de la etapa activa.

### Cambiado

- **El producto pasa a llamarse OpenParallax** (antes Telescope / Telescopio). Cambian el
  módulo Go (`github.com/gravadigital/openparallax/api`), las variables `TELESCOPIO_*` →
  `OPENPARALLAX_*`, las claves de `localStorage` (`openparallax_*`), la base, el usuario y el
  bucket locales (`openparallax_db`, `openparallax`), las imágenes Docker
  (`gravadigital/openparallax-{api,web}`) y la marca en la interfaz, los emails y la
  documentación. Sin compatibilidad hacia atrás: no había instalaciones en uso. El stack
  local se llama `openparallax-local`; el anterior (`telescope-local`) queda huérfano y se
  puede borrar. Ver `docs/changelog/2026-11-18-renombre-a-openparallax.md`.
- **Garage reemplaza a MinIO** como almacenamiento S3 de las propuestas. MinIO dejó de
  publicar imágenes y su repositorio quedó archivado. El stack local usa
  `dxflrs/garage:v2.4.1`, que crea la clave y el bucket al arrancar, y la api pasa de
  `minio-go` a `aws-sdk-go-v2`. **Incompatible en la configuración:** `STORAGE_PROVIDER=minio`
  pasa a ser `s3`, y las variables `MINIO_*` pasan a ser `S3_ENDPOINT` (con esquema),
  `S3_REGION` (por defecto `garage`), `S3_BUCKET`, `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY`
  y `S3_PRESIGN_ENDPOINT`. La api ya no crea el bucket: lo verifica al arrancar y aborta si
  no existe. Los tests de integración del storage corren contra Garage con testcontainers.
- **`deploy/` es sólo para levantarlo local**, sin `.env`: cada variable trae su default,
  incluido un `JWT_SECRET` de desarrollo, y el bucket de MinIO lo crea el propio compose.
  Se eliminan `local.sh`, `.env.dist` y el compose de servidor, que pasa al repo de deploy.
- **`Makefile` en la raíz** como único punto de entrada: `make up` / `stop` / `down` /
  `reset` para el stack en Docker, `make infra` + `make api` + `make web` para correr cada
  parte a mano, y `make test` / `test-integration`.
- **`documentation/`** (en inglés): features, instalación, configuración y referencia de la
  API. `README.md` y `CONTRIBUTING.md` nuevos en la raíz.
- Se eliminan la documentación, los composes y los scripts propios de `api/` y `web/`,
  restos de cuando eran repositorios separados. La licencia pasa a la raíz.
- **CI**: los tests de web vuelven a correr.
- **Pasar a votación exige al menos 3 participantes** (antes 2), en el cambio de etapa, en la
  configuración de la votación y en la generación de asignaciones. Las dos pantallas del
  organizador validan lo mismo que el backend.
- **`GET /events/{id}/distributed-results` es público y de solo lectura.** El ranking se
  calcula una vez, al pasar el evento a `results`; si no hay ranking guardado responde 404
  `RESULTS_NOT_CALCULATED`. `GET /events/{id}/voting-statistics` también pasa a ser público.

- **La imagen de la web ya no lleva configuración adentro.** La URL de la api y el Client
  ID de Google se leen al arrancar el contenedor (`API_URL`, `GOOGLE_CLIENT_ID`) y se
  escriben en `config.js`. La misma imagen publicada sirve para cualquier instalación, y el
  CI deja de pasar build-args. Se eliminan las URLs `localhost:8080` escritas a mano.

  > ⚠️ **Requiere un cambio en cada servidor antes de actualizar la imagen de la web.** El
  > servicio web tiene que recibir `API_URL` (la URL pública de la api) y, si se usa login
  > con Google, `GOOGLE_CLIENT_ID`. Sin `API_URL`, la web apunta a `http://localhost:8080`
  > y deja de funcionar. En dev: `API_URL=https://api.telescope.dev.grava.io`. El secret
  > `REACT_APP_GOOGLE_CLIENT_ID` de GitHub deja de usarse.

### Corregido

- **Abrir los resultados recalculaba el ranking cada vez** (D-11): el GET hacía upsert en
  `voting_results` en cada llamada. Ahora sólo lee.
- **Recargar la pantalla de gestión mandaba al organizador a `/events`**: no esperaba a que
  se restaurara la sesión.
- **Un avance de etapa rechazado desde el detalle del evento decía sólo `Error updating
  event stage`**. Ahora el modal muestra el motivo real.
- **Modal de participantes en mobile**: los emails largos desbordaban la tarjeta.

- **`/health` informaba siempre `"version": "1.0.0"`**, un valor escrito a mano. Ahora
  devuelve la versión con la que se compiló el binario (`0.2.0`, `dev-<sha>`, o `dev` en
  un build local), así se puede saber qué versión corre un servidor. El `Dockerfile` pasa
  a compilar el paquete `./cmd/api` y no sólo `main.go`.

- **`make up` fallaba en `go mod download`** en máquinas con una copia vieja de
  `golang:1.26-alpine` (Go 1.26.5 contra el 1.26.6 que pide `go.mod`). Las imágenes base
  quedan fijadas: `golang:1.26.6-alpine` y `node:22-alpine`, alineadas con `go.mod` y
  `.nvmrc`.

### Seguridad

- **Login con Google**: la api rechaza access tokens emitidos para otras apps y cuentas
  con el email sin verificar.

### Conocido

- **Los evaluadores no pueden abrir las propuestas que tienen asignadas** (D-15): la
  descarga no los incluye entre quienes tienen permiso, y el panel de ranking la abre sin
  token.
