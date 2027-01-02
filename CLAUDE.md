# CLAUDE.md — sisventas-v2/contratos

Guía para Claude Code en este repo. Spec: [`../../.specs/01-plataforma/`](../../.specs/01-plataforma/) (requirements, design, tasks). Estructura de repos: ADR-018 (`../../.specs/adr/`).

## Qué es

Fuente única de contratos entre servicios: gRPC (`.proto` + `buf`), OpenAPI, JSON Schema de eventos (`../../.specs/eventos.md`) y fixtures de cálculo.

## Comandos

Requiere `buf`, Go, Node (`npx`), `gitleaks` y `task` (go-task).

- `task` — todo lo que corre CI (lint, breaking, pruebas, secretos), salvo `generate`.
- `task lint` — `buf lint` + `buf format`, Redocly (`redocly.yaml`; ejemplos inválidos = error), composición GraphQL y validación de JSON Schema con ejemplos.
- `task graphql:convenciones` — SDL de los subgrafos contra `graphql/_comun.graphql`. Incluido en `task lint`.
- `task graphql:compat [BASE=master]` — supergrafo contra el último tag `vX.Y.Z` o, si no hay, contra `<BASE>`: compone ambos y los compara con `graphql-inspector`. Incluido en `task breaking`.
- `task graphql:casos` — casos de composición y compatibilidad con SDL de ejemplo; `go test ./...` solo los omite (necesitan `wgc` y `graphql-inspector` por `npx`).
- `task graphql:componer` — composición offline de `graphql/compose.yaml` con `wgc` (ADR-008); salida en `gen/supergrafo.json`. Node ≥ 22: si el Node global es otro (nvm), anteponer su carpeta al `PATH` solo para el comando.
- `task breaking [BASE=master]` — `buf breaking --against '.git#branch=<BASE>'` + compatibilidad de JSON Schema contra `<BASE>` + `graphql:compat`.
- `task generate` — stubs Go, Rust (prost+tonic) y TS (protobuf-es) en `gen/` (plugins remotos de BSR; no versionado).
- `task herramientas:test` — pruebas del comparador; una sola: `cd herramientas && go test ./esquemas -run TestComparar/enum_achicado`.
- `task secretos` — `gitleaks detect`.
- `task fixtures:validar` — casos de `fixtures/calculo` (esquema, nombre y sumas; no recalcula impuestos). Incluido en `task lint`.
- `task catalogos:verificar` — catálogos de referencia contra `catalogos/catalogos.json`. Convertir el ubigeo del INEI: `cd herramientas && go run ./cmd/catalogos ubigeo -xlsx <archivo> -out ../catalogos/ubigeo-inei`; filas y SHA-256 para el manifiesto: `go run ./cmd/catalogos sumas -dir <dir>`. Catálogo 03 desde la Rec. 20 (.xls): `go run ./cmd/catalogos unidades -xls <archivo> -out ../catalogos/sunat-03`.

## Arquitectura

- `proto/sv/<ctx>/v1/*.proto` — gRPC interno (ADR-003). `buf.yaml` v2: lint `STANDARD`, breaking `FILE`. Servicio `XxxService`, mensajes `XxxRequest/XxxResponse`.
- `openapi/<svc>.v1.yaml` — REST para el frontend (OpenAPI 3.1, errores RFC 9457, tenant del token). Registrar cada archivo en `redocly.yaml` (`apis`).
- `eventos/_comun/sobre.v1.schema.json` — sobre CloudEvents (ADR-015). Tipos compartidos de un contexto en `eventos/_tipos/<ctx>.v<N>.schema.json` (los directorios `_*` solo se compilan). `eventos/<ctx>/<Evento>.v<N>.schema.json` hace `allOf` al sobre y fija `type` = `pe.sisventas.<ctx>.<Evento>.v<N>`; **ejemplo obligatorio** en `eventos/<ctx>/ejemplos/<Evento>.v<N>.json`. JSON Schema 2020-12, `format` se valida.
- Compatibilidad de esquemas (`herramientas/esquemas`, Go): dentro de `vN` solo aditivo (propiedades opcionales, valores de enum, `$defs`, anotaciones). Rompe: quitar propiedad o esquema, tocar `required`, `type`, `format`, `pattern`, `$ref`, `const`, límites, achicar enum, cerrar `additionalProperties`. Un cambio incompatible = nuevo archivo `v<N+1>`.
- `catalogos/` — catálogos de referencia globales (ubigeo INEI y SUNAT 06: `03-organizacion` ORG-R7; SUNAT 03 y 07: `04-catalogo` CAT-R8; montos del ICBPER: `06-precios-promociones` R436): CSV UTF-8/LF + `catalogos.json` (fuente, versión, filas, SHA-256). No se editan a mano; los copia el servicio dueño (`organizacion`, `catalogo`, `clientes`: `task catalogos:sync`) y los carga por migración. Ver `catalogos/README.md`.
- `permisos/roles.v1.json` — matriz rol → permisos (`02-identidad` requirements §5.1). La usa el SPA para el menú y las rutas; cada servicio decide con su `politica.yaml`. `herramientas/permisos` comprueba el archivo y, si los repos hermanos están clonados, que sus políticas coincidan. Un permiso nuevo se agrega primero a la spec.
- `graphql/pendientes/<svc>.graphql` — SDL aprobado cuyo servicio aún no lo sirve: cumple las convenciones y se compone aparte (`task graphql:pendientes`), pero no entra al supergrafo. Al implementarlo, pasa a `graphql/` y se registra en `graphql/compose.yaml`. Hoy: `compras` (lo sirve `08` T7).
- `graphql/eventos.graphql` — suscripciones que sirve el router desde NATS (EDFS, `eventos.md` §1.1), sin servicio ni `routing_url`. Una nueva: aquí, con la entidad en el SDL de su subgrafo y el `EspejoUI` en el relay del servicio.
- `graphql/<svc>.graphql` — SDL del subgrafo (Federation v2.5); registrar cada uno en `graphql/compose.yaml`. Cada SDL es autocontenido; escalares y forma de `<X>Pagina`, en `graphql/_comun.graphql` (no se compone): un escalar nuevo se agrega primero ahí. Para quitar un campo: `@deprecated`, publicar una versión y quitarlo en la siguiente (H-GQL-01); quitar un argumento siempre rompe, aunque esté deprecado (P-GQL-09).
- Versión de `contratos` = tag `vX.Y.Z` sobre `master` (lo sube el usuario): la CI crea el Release con `supergrafo.json` y `supergrafo.json.sha256`, que `graphql-router` fija en `supergrafo.lock`.
- `fixtures/calculo/*.json` — casos dorados del cálculo de importes (ADR-013), con esquema `fixtures/esquemas/calculo.v1.schema.json`. Un archivo por caso: `marca` (`preservar`/`corregir` frente al legado, o `nuevo`), `entrada` y `esperado` (importes o `errores`). Los ejecuta `precios-promociones` (`sv-calculo`) y los validan Ventas y Facturación, que los copian con manifiesto. Un cambio de `esperado` cambia la regla de negocio: requiere decisión en `preguntas.md`.
- `fixtures/auth/verificacion.v1.json` — vectores de verificación de tokens (`02-identidad` design §5): JWKS público, hora fija, política y, por token, motivo y principal. **Generado** por `../libs-go` (`SV_GENERAR_VECTORES=1 go test -count=1 -run TestVectores ./auth`; claves descartadas); no editar a mano. Lo ejecutan `libs-go/auth` y `precios-promociones/sv-plataforma`. `.gitleaks.toml` exceptúa la regla `jwt` solo ahí.
- Contratos publicados: `ping`, `organizacion` (REST, gRPC, GraphQL, 10 eventos), `catalogo` (REST, gRPC, GraphQL, 6 eventos), `clientes` (REST, gRPC, GraphQL, 3 eventos), `precios` (REST, gRPC, GraphQL, 5 eventos; `esquemas/promociones/`: reglas por tipo), `caja` (4 eventos: `SaldoClienteActualizado`, para `05` T5; `MetodoPagoActualizado`, `CajaAbierta` y `CajaCerrada`, lo mínimo para `08` T2; el resto en `10`, solo con campos opcionales), `inventario` (REST, gRPC, GraphQL, 13 eventos), `compras` (REST, gRPC, 12 eventos; el SDL, en `graphql/pendientes/` hasta `08` T7), `ventas` (3 eventos, con lo que usa Inventario; el resto en `09` T2) y `facturacion` (2 eventos de la guía de remisión, para `07` T6; el resto en `11`). `eventos/_tipos/traslado`: datos de la guía de remisión, comunes a `07` y `09`.
- CI: `.github/workflows/ci.yml` llama a los flujos reutilizables de plataforma `contratos.yml@v1` (lint, pruebas, breaking contra la rama base del PR, stubs como artefacto `stubs-<sha>`) y `secrets.yml@v1` (gitleaks); versión de buf en `plataforma/versions.env` (`SV_BUF`). Job propio `supergrafo`: convenciones, composición, compatibilidad, casos y artefacto `supergrafo-<sha>`; `publicar` corre solo con un tag. Si la base aún no tiene `.proto`, `buf breaking` se omite.

## Reglas de oro

- No modificar nada fuera de `sisventas-v2/`. El legado (`Angular-Frontend`, `Java-Backend`, `bd`) es solo lectura.
- Sin secretos en git: `.env`, certificados y llaves están en `.gitignore`; `gitleaks detect` debe salir limpio. No copiar secretos del legado.
- E/S no bloqueante, deadlines y cancelación (ADR-007). Multiempresa: tenant del token + RLS (ADR-005).
- Si una decisión no está en la spec o en una ADR aceptada: detenerse y preguntar.
- Rama principal `master`. Una tarea de `tasks.md` = una rama `tarea/<spec>-<Tn>` = un PR. Commits convencionales. Sin merge sin revisión del usuario.
- Al terminar una tarea: marcar la casilla en `.specs/<spec>/tasks.md`, actualizar `trazabilidad.md`/`preguntas.md` si corresponde y este archivo si cambian comandos o convenciones.
