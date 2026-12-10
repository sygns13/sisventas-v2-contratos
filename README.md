# sisventas-v2 — contratos

Contratos compartidos: `.proto` (con `buf`, ADR-003), OpenAPI, JSON Schema de eventos y *fixtures* de cálculo compartidos. Cada servicio fija la versión de contratos que usa.

- Spec: `.specs/01-plataforma/` (workspace `SistemaVentas2020`).
- Estructura de repos: ADR-018.
- Licencia: propietaria, todos los derechos reservados (ver `LICENSE`).

## Uso

`task` corre las mismas verificaciones que CI; `task generate` produce los stubs en `gen/`. Detalle en `CLAUDE.md`.
