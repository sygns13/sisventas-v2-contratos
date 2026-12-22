# Catálogos de referencia

Datos globales (sin tenant) versionados aquí y cargados por migración en el servicio dueño
(`03-organizacion` ORG-R7, H-ORG-09; P-ORG-04 respondida: catálogo oficial INEI vigente). Fuente, versión,
filas y SHA-256 de cada archivo: [`catalogos.json`](catalogos.json). **No se editan a mano**: una versión
nueva de la fuente se convierte con la herramienta, se actualiza el manifiesto y el servicio la carga con una
migración nueva (nunca reescribiendo una ya aplicada).

| Directorio | Contenido | Fuente oficial | Versión | Filas |
|---|---|---|---|---|
| `ubigeo-inei/` | `departamentos.csv`, `provincias.csv`, `distritos.csv` | INEI, Plataforma Nacional de Datos Abiertos: dataset "Ubigeos (Códigos de Ubicación Geográfica)", archivo `UBIGEO 2022_1891 distritos.xlsx` (copia en `ubigeo-inei/fuente/`, licencia ODbL) | UBIGEO 2022, dataset modificado el 2023-09-07 | 25 / 196 / 1 891 |
| `sunat-06/` | `tipos-documento-identidad.csv` | SUNAT, Anexo 8 consolidado (hoja "Catálogos" de `AjustesValidacionesCPEv20261125.xlsx`, en `facturacion/docs/fuentes/`) | 2026-11-25 | 13 |
| `sunat-03/` | `unidades-medida.csv` | SUNAT, Anexo 8 consolidado (2026-11-25), que remite a UN/ECE Rec. 20 **Revision 13** (`rec20_Rev13e_2017.xls`, copia en `sunat-03/fuente/`) | Rev. 13 (2017) | 2 117 |
| `sunat-07/` | `afectaciones-igv.csv` | SUNAT, Anexo 8 consolidado (hoja "Catálogos" de `AjustesValidacionesCPEv20261125.xlsx`) | 2026-11-25 | 19 |

## Ubigeo INEI

- Codificación **INEI** (no RENIEC): es la que exige SUNAT en el XML (catálogo 13, `schemeAgencyName="PE:INEI"`).
- La fuente solo trae el ubigeo del distrito (`IDDIST`) y los nombres; provincia y departamento son sus
  prefijos de 4 y 2 dígitos. Nombres literales de la fuente (mayúsculas, sin tildes salvo la Ñ).
- No incluye los distritos creados después de 2022 (p. ej. Santa Rosa de Loreto, Ley 32403 de 2025): entran
  cuando el INEI publique una versión nueva, con una migración nueva en el servicio; sin inventar códigos (R184). Mientras, la
  empresa usa el distrito del que se separó.
- Regenerar: `cd herramientas && go run ./cmd/catalogos ubigeo -xlsx "../catalogos/ubigeo-inei/fuente/<archivo>.xlsx" -out ../catalogos/ubigeo-inei`
  y luego `go run ./cmd/catalogos sumas -dir ../catalogos/ubigeo-inei` para el manifiesto.

## SUNAT catálogo 06

- `codigo` y `descripcion`: literales de la fuente (incluida la errata "Contributentes").
- `abreviatura`, `longitud_min`, `longitud_max` y `solo_digitos` no los define SUNAT: son datos propios
  aprobados en `03-organizacion` T2. Abreviaturas tomadas del legado (`tipo_documentos.tipo`) cuando existía el
  código. Longitudes: DNI 8 dígitos; RUC 11 dígitos; carnet de extranjería y pasaporte hasta 12 caracteres
  alfanuméricos; el resto sin límite y alfanumérico (vacío = sin límite).
- El código legado `11` (partida de nacimiento, borrado) no está en el catálogo vigente: lo reporta la migración (P-DAT-13).

## SUNAT catálogo 03

- El Anexo 8 no trae la lista: cita la Rec. 20 Rev. 13. Se cargan sus 2 116 códigos (hoja "Annex II & Annex III") más
  `MLL`, que solo está en la guía SUNAT (`origen` = `GUIA_SUNAT`).
- `estado_fuente`, literal: vacío = vigente, `+` = agregado en Rev. 13, `D` = obsoleto, `X` = eliminado.
- `activo` (decisión del usuario, 04-catalogo T2): los 20 códigos de la guía XML de la factura 2.1 de SUNAT + `PK`.
  `descripcion` en español para ellos (literal de la guía; "PAQUETE" es texto propio); el resto, el nombre en inglés.
- **Sin confirmar (P-CAT-05):** la Rev. 13 marca como eliminados `BX`, `PK`, `BJ`, `BG`, `BO`, `CT`, `CY`, `CJ`, `CA`, `KTM` y `UM`,
  y no tiene `MLL`. `PK` tampoco está en la guía. No tenemos la lista que usa el validador (error 2936): probarlos en el
  ambiente beta (`11-facturacion-sunat`) antes de producción.
- Regenerar: `cd herramientas && go run ./cmd/catalogos unidades -xls ../catalogos/sunat-03/fuente/rec20_Rev13e_2017.xls -out ../catalogos/sunat-03`.

## SUNAT catálogo 07

- `codigo`, `descripcion` y `tributo`: de la fuente (espacios sobrantes normalizados).
- Donde la fuente admite dos tributos (17: "1016 o 9996"; 40: "9995 o 9996"), `tributo` es el oneroso y
  `tributo_gratuito` = 9996. `gratuita` = true solo si el único tributo es 9996.

## Verificación

`task catalogos:verificar` (incluida en `task lint` y en las pruebas de `herramientas`, que corren en CI): manifiesto,
SHA-256, filas, UTF-8 sin BOM con LF, códigos con formato y jerarquía consistente, y que el CSV regenerado desde la
fuente sea idéntico al versionado (ubigeo y catálogo 03).
