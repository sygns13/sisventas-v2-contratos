package supergrafo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cambio reemplaza un texto de un SDL de testdata/base.
type cambio struct{ archivo, de, a string }

// ejemplo copia testdata/base y el _comun.graphql real a un directorio
// temporal y le aplica los cambios.
func ejemplo(t *testing.T, cambios ...cambio) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("testdata/base")); err != nil {
		t.Fatal(err)
	}
	comun, err := os.ReadFile("../../graphql/" + archivoComun)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, archivoComun), comun, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range cambios {
		ruta := filepath.Join(dir, c.archivo)
		b, err := os.ReadFile(ruta)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(b), c.de) != 1 {
			t.Fatalf("%s: %q debe aparecer una vez", c.archivo, c.de)
		}
		if err := os.WriteFile(ruta, []byte(strings.Replace(string(b), c.de, c.a, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestConvenciones(t *testing.T) {
	const sdl = "productos.graphql"
	casos := []struct {
		nombre  string
		cambio  cambio
		mensaje string // vacío = cumple
	}{
		{"sin cambios", cambio{sdl, "BIEN", "BIEN"}, ""},
		{"fecha con escalar común", cambio{sdl, "scalar Decimal", "scalar Decimal\nscalar Date"}, ""},

		{"escalar ajeno", cambio{sdl, "scalar Decimal", "scalar Decimal\nscalar Money"}, "scalar Money: no está en _comun.graphql"},
		{"Float", cambio{sdl, "precio: Decimal", "precio: Float"}, "Producto.precio: Float no se admite"},
		{"id que no es ID", cambio{sdl, "id: ID!", "id: String!"}, "Producto.id: es String!"},
		{"argumento Id que no es ID", cambio{sdl, "marcaId: ID", "marcaId: Int"}, "Query.productos(marcaId): es Int"},
		{"página sin total", cambio{sdl, "  total: Int!\n", ""}, "ProductoPagina: falta total: Int!"},
		{"página con items anulables", cambio{sdl, "[Producto!]!", "[Producto]!"}, "ProductoPagina.items: es [Producto]!; debe ser [Producto!]!"},
		{"página con campo ajeno", cambio{sdl, "  total: Int!\n", "  total: Int!\n  hayMas: Boolean!\n"}, "ProductoPagina.hayMas: campo ajeno"},
		{"pagina empieza en 1", cambio{sdl, "pagina: Int = 0", "pagina: Int = 1"}, "Query.productos: falta el argumento pagina: Int = 0"},
		{"tamano sin valor por defecto", cambio{sdl, "tamano: Int = 20", "tamano: Int"}, "Query.productos: falta el argumento tamano"},
		{"tamano sobre el máximo", cambio{sdl, "tamano: Int = 20", "tamano: Int = 500"}, "Query.productos: falta el argumento tamano"},
		{"mutación", cambio{sdl, "type Query {", "type Mutation {\n  borrar(id: ID!): Boolean\n}\n\ntype Query {"}, "Mutation: el supergrafo es de solo lectura"},
		{"mutación con otro nombre", cambio{sdl, "extend schema @link", "extend schema { mutation: Comandos }\nextend schema @link"}, "mutation: el supergrafo es de solo lectura"},
		{"SDL inválido", cambio{sdl, "type Query {", "type Query"}, "productos.graphql:"},
		{"SDL sin registrar", cambio{"compose.yaml", "./existencias.graphql", "./otro.graphql"}, "existencias.graphql: no está en compose.yaml"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			problemas := strings.Join(Convenciones(ejemplo(t, c.cambio)), "\n")
			if c.mensaje == "" && problemas != "" {
				t.Fatalf("debe cumplir:\n%s", problemas)
			}
			if !strings.Contains(problemas, c.mensaje) {
				t.Fatalf("falta %q en:\n%s", c.mensaje, problemas)
			}
		})
	}
}

func TestConvencionesSinSubgrafos(t *testing.T) {
	dir := ejemplo(t)
	for _, f := range []string{"productos.graphql", "existencias.graphql"} {
		if err := os.Remove(filepath.Join(dir, f)); err != nil {
			t.Fatal(err)
		}
	}
	if p := Convenciones(dir); len(p) != 1 || !strings.Contains(p[0], "sin subgrafos") {
		t.Fatalf("problemas: %q", p)
	}
}
