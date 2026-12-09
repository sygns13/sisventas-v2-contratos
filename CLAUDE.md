# CLAUDE.md — sisventas-v2/contratos

Guía para Claude Code en este repo. Spec: [`../../.specs/01-plataforma/`](../../.specs/01-plataforma/) (requirements, design, tasks). Estructura de repos: ADR-018 (`../../.specs/adr/`).

## Qué es

Fuente única de contratos entre servicios: gRPC (`.proto` + `buf`), OpenAPI, JSON Schema de eventos (`../../.specs/eventos.md`) y fixtures de cálculo.

## Comandos

- Pendiente (T3): `buf lint`, `buf breaking --against '.git#branch=master'`, `buf generate`.
- `gitleaks detect` — escaneo de secretos.

## Arquitectura

- Pendiente (T3): estructura de `proto/`, `openapi/`, `eventos/`, `fixtures/`; `buf.yaml`; CI con lint, `buf breaking` contra `master`, validación de JSON Schema y generación de stubs (Go, Rust, TS).

## Reglas de oro

- No modificar nada fuera de `sisventas-v2/`. El legado (`Angular-Frontend`, `Java-Backend`, `bd`) es solo lectura.
- Sin secretos en git: `.env`, certificados y llaves están en `.gitignore`; `gitleaks detect` debe salir limpio. No copiar secretos del legado.
- E/S no bloqueante, deadlines y cancelación (ADR-007). Multiempresa: tenant del token + RLS (ADR-005).
- Si una decisión no está en la spec o en una ADR aceptada: detenerse y preguntar.
- Rama principal `master`. Una tarea de `tasks.md` = una rama `tarea/<spec>-<Tn>` = un PR. Commits convencionales. Sin merge sin revisión del usuario.
- Al terminar una tarea: marcar la casilla en `.specs/<spec>/tasks.md`, actualizar `trazabilidad.md`/`preguntas.md` si corresponde y este archivo si cambian comandos o convenciones.
