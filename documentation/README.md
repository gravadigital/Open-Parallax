# Documentación de OpenParallax

Revisión entre pares distribuida para convocatorias con más propuestas que personas disponibles
para evaluarlas: los participantes ordenan las propuestas de los demás, y evaluar con cuidado es lo
que hace subir la propia.

Esta es la documentación para **usar y ejecutar OpenParallax**. La definición del producto
—reglas, decisiones, contratos, flujos— está en [`_jflow/`](../_jflow/), y la guía de operación en
[`docs/operacion.md`](../docs/operacion.md); las dos están pensadas para el equipo que lo construye.

| | |
|---|---|
| [features.md](features.md) | qué hace el producto y cómo funciona la votación |
| [installation.md](installation.md) | cómo ejecutarlo, todo en Docker o cada parte a mano |
| [configuration.md](configuration.md) | qué configurar |
| [api-reference.md](api-reference.md) | las operaciones HTTP |

## Cómo encajan las partes

```
   navegador
      │
      │  HTTP + JWT
      ▼
     web  ─────── HTTP ───────▶  api  ──────▶  PostgreSQL
   (SPA en React,               (Go)    ├───▶  Garage S3 (archivos de las propuestas)
    archivos estáticos)                 └───▶  SMTP (avisos por email)
```

Dos partes desplegables:

| Parte | De qué se encarga |
|---|---|
| `web` | La única interfaz de usuario. Una aplicación de una sola página servida como archivos estáticos, sin lógica de negocio propia: muestra lo que responde la api. |
| `api` | Todo lo demás: los eventos y sus etapas, la identidad, los archivos de las propuestas y el motor de votación que produce el ranking. El único servicio con estado. |

No hay bus ni comunicación entre servicios. El cálculo de la votación lee todos los votos de un
evento de una sola vez, y mantenerlo en un único proceso es lo que hace que el resultado sea exacto
y reproducible.

## El motor de votación

El centro del producto es una implementación de **Merrifield y Saari (2009)**, *Telescope time
without tears: a distributed approach to peer review*, con un recuento de Borda modificado
(Modified Borda Count). En resumen:

1. Cada participante recibe `m` propuestas para evaluar, nunca la suya.
2. Las ordena, con 1 para la mejor. Los órdenes se combinan en un consenso.
3. Cada evaluador recibe una calidad: qué tan cerca quedó su orden del consenso de los demás. El
   ranking global se calcula otra vez sin los peores evaluadores.
4. Los buenos evaluadores ven subir su propia propuesta; los malos, bajar.

El cuarto paso es lo que hace funcionar el modelo: evaluar sin cuidado tiene un costo. El detalle
está en [features.md](features.md#cómo-funciona-la-votación).

## Algunas reglas viven en la base de datos

Parte de los invariantes —sobre todo, que **nadie evalúa su propia propuesta**— los hacen cumplir
triggers de PostgreSQL, no solo el código en Go. Cualquier escritura que no pasa por la api (un
script, un seed, un test) se controla igual.

Dos consecuencias que conviene conocer:

- La violación de un trigger le llega al cliente como un `500` genérico, no como un error
  estructurado.
- Las reglas de los conflictos de interés existen dos veces, en Go y en la base: la propia propuesta
  nunca se asigna, y una propuesta con un conflicto declarado nunca vuelve a ese evaluador.
  Cambiar una sin la otra deja el sistema inconsistente.

## Para saber más

- El contrato HTTP completo: [`_jflow/apis/api.openapi.yaml`](../_jflow/apis/api.openapi.yaml) (OpenAPI 3.0).
- La base de datos, triggers incluidos: [`_jflow/db-schemas/api.md`](../_jflow/db-schemas/api.md).
- Por qué las cosas son como son: [`_jflow/prd/decisions.md`](../_jflow/prd/decisions.md).
- Cómo contribuir: [`CONTRIBUTING.md`](../CONTRIBUTING.md).
