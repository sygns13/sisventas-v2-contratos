// Package supergrafo verifica los SDL de los subgrafos (convenciones comunes) y
// la compatibilidad del supergrafo contra la última versión publicada
// (13-graphql-lectura H-GQL-01, GQL-R3).
package supergrafo

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/parser"
)

const (
	archivoComun   = "_comun.graphql"
	archivoCompose = "compose.yaml"
	dirPendientes  = "pendientes"
	sufijoPagina   = "Pagina"
	tamanoMaximo   = 100
)

var archivoEnCompose = regexp.MustCompile(`(?m)^\s+file:\s*["']?(?:\./)?([^\s"'#]+)`)

// Convenciones verifica cada SDL de dir contra _comun.graphql y que todos
// estén en compose.yaml: uno sin registrar no se compondría, sin aviso. Los de
// dir/pendientes (aprobados, aún sin servicio) cumplen lo mismo con su propio
// compose.yaml y no pueden estar en el principal.
func Convenciones(dir string) []string {
	comun, err := leerSDL(filepath.Join(dir, archivoComun))
	if err != nil {
		return []string{err.Error()}
	}
	compose, err := os.ReadFile(filepath.Join(dir, archivoCompose))
	if err != nil {
		return []string{err.Error()}
	}
	var registrados []string
	for _, m := range archivoEnCompose.FindAllStringSubmatch(string(compose), -1) {
		registrados = append(registrados, m[1])
	}
	archivos, err := filepath.Glob(filepath.Join(dir, "*.graphql"))
	if err != nil {
		return []string{err.Error()}
	}

	var problemas []string
	subgrafos := 0
	for _, ruta := range archivos {
		nombre := filepath.Base(ruta)
		if strings.HasPrefix(nombre, "_") {
			continue
		}
		subgrafos++
		if !slices.Contains(registrados, nombre) {
			problemas = append(problemas, fmt.Sprintf("%s: no está en %s", nombre, archivoCompose))
		}
		doc, err := leerSDL(ruta)
		if err != nil {
			problemas = append(problemas, err.Error())
			continue
		}
		for _, p := range verificarSDL(comun, doc) {
			problemas = append(problemas, nombre+": "+p)
		}
	}
	if subgrafos == 0 {
		problemas = append(problemas, dir+": sin subgrafos")
	}
	return append(problemas, convencionesPendientes(dir, comun, registrados)...)
}

func convencionesPendientes(dir string, comun *ast.SchemaDocument, registrados []string) []string {
	archivos, err := filepath.Glob(filepath.Join(dir, dirPendientes, "*.graphql"))
	if err != nil {
		return []string{err.Error()}
	}
	if len(archivos) == 0 {
		return nil
	}
	compose, err := os.ReadFile(filepath.Join(dir, dirPendientes, archivoCompose))
	if err != nil {
		return []string{err.Error()}
	}
	var problemas []string
	for _, ruta := range archivos {
		nombre := filepath.Base(ruta)
		lugar := dirPendientes + "/" + nombre
		if slices.Contains(registrados, lugar) || slices.Contains(registrados, nombre) {
			problemas = append(problemas, fmt.Sprintf("%s: está pendiente y también en %s", lugar, archivoCompose))
		}
		if !strings.Contains(string(compose), "file: ./"+nombre) {
			problemas = append(problemas, fmt.Sprintf("%s: no está en %s/%s", lugar, dirPendientes, archivoCompose))
		}
		doc, err := leerSDL(ruta)
		if err != nil {
			problemas = append(problemas, err.Error())
			continue
		}
		for _, p := range verificarSDL(comun, doc) {
			problemas = append(problemas, lugar+": "+p)
		}
	}
	return problemas
}

func leerSDL(ruta string) (*ast.SchemaDocument, error) {
	b, err := os.ReadFile(ruta)
	if err != nil {
		return nil, err
	}
	doc, err := parser.ParseSchema(&ast.Source{Name: filepath.Base(ruta), Input: string(b)})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(ruta), err)
	}
	return doc, nil
}

func verificarSDL(comun, doc *ast.SchemaDocument) []string {
	var problemas []string
	agregar := func(formato string, args ...any) {
		problemas = append(problemas, fmt.Sprintf(formato, args...))
	}

	for _, s := range slices.Concat(doc.Schema, doc.SchemaExtension) {
		for _, op := range s.OperationTypes {
			if op.Operation == ast.Mutation {
				agregar("mutation: el supergrafo es de solo lectura (ADR-003)")
			}
		}
	}
	for _, def := range slices.Concat(doc.Definitions, doc.Extensions) {
		if def.Name == "Mutation" {
			agregar("Mutation: el supergrafo es de solo lectura (ADR-003)")
		}
		if def.Kind == ast.Scalar {
			if c := comun.Definitions.ForName(def.Name); c == nil || c.Kind != ast.Scalar {
				agregar("scalar %s: no está en %s", def.Name, archivoComun)
			}
		}
		if def.Kind == ast.Object && esPagina(def.Name) {
			problemas = append(problemas, verificarPagina(comun, def)...)
		}
		for _, f := range def.Fields {
			lugar := def.Name + "." + f.Name
			problemas = append(problemas, verificarTipo(lugar, f.Name, f.Type)...)
			for _, a := range f.Arguments {
				problemas = append(problemas, verificarTipo(lugar+"("+a.Name+")", a.Name, a.Type)...)
			}
			if def.Kind != ast.InputObject && esPagina(f.Type.Name()) {
				problemas = append(problemas, verificarArgumentosPagina(lugar, f)...)
			}
		}
	}
	return problemas
}

func esPagina(tipo string) bool {
	return strings.HasSuffix(tipo, sufijoPagina)
}

// verificarTipo: identificadores con ID (ADR-012) y ningún Float (ADR-013).
func verificarTipo(lugar, nombre string, t *ast.Type) []string {
	var problemas []string
	if t.Name() == "Float" {
		problemas = append(problemas, lugar+": Float no se admite; usar Decimal (ADR-013)")
	}
	esID := nombre == "id" || strings.HasSuffix(nombre, "Id") || strings.HasSuffix(nombre, "Ids")
	if esID && t.Name() != "ID" {
		problemas = append(problemas, fmt.Sprintf("%s: es %s; un identificador es ID (ADR-012)", lugar, t))
	}
	return problemas
}

func verificarPagina(comun *ast.SchemaDocument, def *ast.Definition) []string {
	esperado := map[string]string{"items": "[" + strings.TrimSuffix(def.Name, sufijoPagina) + "!]!"}
	if forma := comun.Definitions.ForName(sufijoPagina); forma != nil {
		for _, f := range forma.Fields {
			esperado[f.Name] = f.Type.String()
		}
	} else {
		return []string{archivoComun + ": falta interface " + sufijoPagina}
	}

	var problemas []string
	for _, f := range def.Fields {
		tipo, ok := esperado[f.Name]
		switch {
		case !ok:
			problemas = append(problemas, fmt.Sprintf("%s.%s: campo ajeno a la forma común", def.Name, f.Name))
		case f.Type.String() != tipo:
			problemas = append(problemas, fmt.Sprintf("%s.%s: es %s; debe ser %s", def.Name, f.Name, f.Type, tipo))
		}
		delete(esperado, f.Name)
	}
	for nombre, tipo := range esperado {
		problemas = append(problemas, fmt.Sprintf("%s: falta %s: %s", def.Name, nombre, tipo))
	}
	slices.Sort(problemas)
	return problemas
}

func verificarArgumentosPagina(lugar string, f *ast.FieldDefinition) []string {
	var problemas []string
	if v, ok := enteroPorDefecto(f, "pagina"); !ok || v != 0 {
		problemas = append(problemas, lugar+": falta el argumento pagina: Int = 0")
	}
	if v, ok := enteroPorDefecto(f, "tamano"); !ok || v < 1 || v > tamanoMaximo {
		problemas = append(problemas, fmt.Sprintf("%s: falta el argumento tamano: Int = <1 a %d>", lugar, tamanoMaximo))
	}
	return problemas
}

func enteroPorDefecto(f *ast.FieldDefinition, nombre string) (int, bool) {
	a := f.Arguments.ForName(nombre)
	if a == nil || a.Type.String() != "Int" || a.DefaultValue == nil {
		return 0, false
	}
	v, err := strconv.Atoi(a.DefaultValue.Raw)
	return v, err == nil
}
