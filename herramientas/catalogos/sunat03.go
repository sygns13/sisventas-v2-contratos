package catalogos

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
)

// HojaRec20 es la hoja con la lista alfabética completa de la Rec. 20 Rev. 13.
const HojaRec20 = "Annex II & Annex III"

// Orígenes de un código del catálogo 03.
const (
	origenRec20 = "REC20"
	origenGuia  = "GUIA_SUNAT"
)

// unidadesActivas: códigos que ofrece el sistema, con su texto en español
// (04-catalogo T2). Los 20 de la guía XML de la factura 2.1 de SUNAT
// (literales) más PK, que pide la spec y no está en la guía (P-CAT-05).
var unidadesActivas = map[string]string{
	"BJ": "BALDE", "BG": "BOLSA", "BO": "BOTELLAS", "BX": "CAJA", "CT": "CARTONES",
	"CY": "CILINDRO", "CJ": "CONOS", "GRM": "GRAMO", "SET": "JUEGO", "KGM": "KILOGRAMO",
	"KTM": "KILOMETRO", "KT": "KIT", "CA": "LATAS", "LBR": "LIBRAS", "LTR": "LITRO",
	"MTR": "METRO", "MLL": "MILLARES", "UM": "MILLON DE UNIDADES",
	"NIU": "UNIDAD (BIENES)", "ZZ": "UNIDAD (SERVICIOS)",
	"PK": "PAQUETE",
}

var (
	cabSunat03 = []string{"codigo", "descripcion", "nombre_fuente", "estado_fuente", "origen", "activo"}
	cabSunat07 = []string{"codigo", "descripcion", "tributo", "tributo_gratuito", "gratuita"}
	reCodigo03 = regexp.MustCompile(`^[0-9A-Z]{2,3}$`)
	reCodigo07 = regexp.MustCompile(`^[1-4][0-7]$`)
	reTributo  = regexp.MustCompile(`^(1000|1016|999[5-8])$`)
)

// UnidadesDesdeRec20 arma unidades-medida.csv: todos los códigos de la fuente
// con su estado literal ("" vigente, "+" agregado, "D" obsoleto, "X"
// eliminado) más los de la guía SUNAT que la fuente no trae.
func UnidadesDesdeRec20(filas []map[int]string) ([][]string, error) {
	if len(filas) == 0 || filas[0][0] != "Status" || filas[0][1] != "Common Code" || filas[0][2] != "Name" {
		return nil, fmt.Errorf("encabezado inesperado: ¿es la hoja %q de la Rec. 20?", HojaRec20)
	}
	vistos := map[string]bool{}
	var out [][]string
	for i, f := range filas[1:] {
		if len(f) == 0 {
			continue
		}
		estado, cod, nombre := f[0], f[1], f[2]
		if !reCodigo03.MatchString(cod) || nombre == "" || vistos[cod] {
			return nil, fmt.Errorf("fila %d: código inválido, repetido o sin nombre: %q %q", i+2, cod, nombre)
		}
		vistos[cod] = true
		desc, activo := unidadesActivas[cod]
		if !activo {
			desc = nombre
		}
		out = append(out, []string{cod, desc, nombre, estado, origenRec20, strconv.FormatBool(activo)})
	}
	for _, cod := range ordenadas(unidadesActivas) {
		if !vistos[cod] {
			out = append(out, []string{cod, unidadesActivas[cod], "", "", origenGuia, "true"})
		}
	}
	slices.SortFunc(out, func(a, b []string) int { return slices.Compare(a[:1], b[:1]) })
	return out, nil
}

// EscribirUnidades convierte el .xls de la Rec. 20 en dir/unidades-medida.csv.
func EscribirUnidades(xls, dir string) (int, error) {
	filas, err := LeerHojaXLS(xls, HojaRec20)
	if err != nil {
		return 0, err
	}
	u, err := UnidadesDesdeRec20(filas)
	if err != nil {
		return 0, err
	}
	return len(u), escribirCSV(filepath.Join(dir, "unidades-medida.csv"), cabSunat03, u)
}

func verificarSunat03(t map[string][][]string) []string {
	const arch = "unidades-medida.csv"
	var p []string
	f := t[arch]
	if !encabezado(&p, arch, f, cabSunat03...) {
		return p
	}
	activos, vistos := 0, map[string]bool{}
	for _, r := range f[1:] {
		mal := func(motivo string) { p = append(p, fmt.Sprintf("%s: %s en %v", arch, motivo, r)) }
		if !reCodigo03.MatchString(r[0]) || vistos[r[0]] {
			mal("código inválido o repetido")
		}
		vistos[r[0]] = true
		if r[1] == "" || (r[2] == "") != (r[4] == origenGuia) {
			mal("descripción vacía o nombre_fuente incoherente con el origen")
		}
		if !slices.Contains([]string{"", "+", "D", "X"}, r[3]) {
			mal("estado_fuente desconocido")
		}
		if r[4] != origenRec20 && r[4] != origenGuia {
			mal("origen desconocido")
		}
		desc, activo := unidadesActivas[r[0]]
		if r[5] != strconv.FormatBool(activo) || (activo && r[1] != desc) {
			mal("activo o descripción distintos de la lista aprobada")
		}
		if activo {
			activos++
		}
	}
	if activos != len(unidadesActivas) {
		p = append(p, fmt.Sprintf("%s: %d activos, se esperan %d", arch, activos, len(unidadesActivas)))
	}
	return p
}

func verificarSunat07(t map[string][][]string) []string {
	const arch = "afectaciones-igv.csv"
	var p []string
	f := t[arch]
	if !encabezado(&p, arch, f, cabSunat07...) {
		return p
	}
	vistos := map[string]bool{}
	for _, r := range f[1:] {
		mal := func(motivo string) { p = append(p, fmt.Sprintf("%s: %s en %v", arch, motivo, r)) }
		if !reCodigo07.MatchString(r[0]) || vistos[r[0]] || r[1] == "" {
			mal("código inválido, repetido o sin descripción")
		}
		vistos[r[0]] = true
		if !reTributo.MatchString(r[2]) || (r[3] != "" && (r[3] != "9996" || r[2] == "9996")) {
			mal("tributo inválido")
		}
		if r[4] != strconv.FormatBool(r[2] == "9996") {
			mal("gratuita debe ser true solo si el tributo es 9996")
		}
	}
	return p
}
