package esquemas

import (
	"encoding/json"
	"strings"
	"testing"
)

const base = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "X",
  "allOf": [{"$ref": "../_comun/sobre.v1.schema.json"}],
  "properties": {
    "type": {"const": "pe.sisventas.x.X.v1"},
    "data": {
      "type": "object",
      "required": ["a"],
      "properties": {
        "a": {"type": "string", "format": "uuid"},
        "b": {"type": "string", "enum": ["UNO", "DOS"]},
        "c": {"type": "integer", "minimum": 0}
      }
    }
  },
  "$defs": {"d": {"type": "string"}}
}`

func TestComparar(t *testing.T) {
	casos := []struct {
		nombre  string
		cambio  func(m map[string]any)
		rompe   bool
		mensaje string
	}{
		{"sin cambios", func(map[string]any) {}, false, ""},
		{"anotaciones", func(m map[string]any) { m["title"] = "Y"; data(m)["description"] = "z" }, false, ""},
		{"propiedad opcional agregada", func(m map[string]any) { props(m)["n"] = map[string]any{"type": "string"} }, false, ""},
		{"valor de enum agregado", func(m map[string]any) { prop(m, "b")["enum"] = []any{"UNO", "DOS", "TRES"} }, false, ""},
		{"$defs agregado", func(m map[string]any) { m["$defs"].(map[string]any)["e"] = map[string]any{} }, false, ""},
		{"abrir additionalProperties", func(m map[string]any) { data(m)["additionalProperties"] = true }, false, ""},

		{"propiedad eliminada", func(m map[string]any) { delete(props(m), "b") }, true, `properties: "b" eliminado`},
		{"required agregado", func(m map[string]any) { data(m)["required"] = []any{"a", "b"} }, true, `required agregado: "b"`},
		{"required quitado", func(m map[string]any) { data(m)["required"] = []any{} }, true, `required quitado: "a"`},
		{"type cambiado", func(m map[string]any) { prop(m, "c")["type"] = "string" }, true, "type cambiado"},
		{"type ampliado", func(m map[string]any) { prop(m, "c")["type"] = []any{"integer", "null"} }, true, "type cambiado"},
		{"format cambiado", func(m map[string]any) { delete(prop(m, "a"), "format") }, true, "format cambiado"},
		{"enum achicado", func(m map[string]any) { prop(m, "b")["enum"] = []any{"UNO"} }, true, "valor de enum quitado: DOS"},
		{"enum agregado", func(m map[string]any) { prop(m, "a")["enum"] = []any{"x"} }, true, "enum agregado"},
		{"límite cambiado", func(m map[string]any) { prop(m, "c")["minimum"] = 1.0 }, true, "minimum cambiado"},
		{"const cambiado", func(m map[string]any) { props0(m)["type"] = map[string]any{"const": "pe.sisventas.x.X.v2"} }, true, "const cambiado"},
		{"cerrar additionalProperties", func(m map[string]any) { data(m)["additionalProperties"] = false }, true, "additionalProperties restringido"},
		{"$ref cambiado", func(m map[string]any) { m["allOf"] = []any{map[string]any{"$ref": "otro.json"}} }, true, "$ref cambiado"},
		{"allOf crece", func(m map[string]any) { m["allOf"] = append(m["allOf"].([]any), map[string]any{}) }, true, "allOf cambió de 1 a 2"},
		{"$defs eliminado", func(m map[string]any) { delete(m["$defs"].(map[string]any), "d") }, true, `$defs: "d" eliminado`},
		{"items agregado", func(m map[string]any) { prop(m, "c")["items"] = map[string]any{} }, true, "items agregado"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			b, a := cargar(t), cargar(t)
			c.cambio(a)
			p := Comparar(b, a)
			if c.rompe != (len(p) > 0) {
				t.Fatalf("rompe=%v; problemas=%v", c.rompe, p)
			}
			if c.rompe && !strings.Contains(strings.Join(p, "\n"), c.mensaje) {
				t.Fatalf("se esperaba %q en %v", c.mensaje, p)
			}
		})
	}
}

func TestCompararPuntero(t *testing.T) {
	b, a := cargar(t), cargar(t)
	delete(props(a), "b")
	p := Comparar(b, a)
	if len(p) != 1 || !strings.HasPrefix(p[0], "/properties/data: ") {
		t.Fatalf("puntero inesperado: %v", p)
	}
}

func cargar(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(base), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func props0(m map[string]any) map[string]any { return m["properties"].(map[string]any) }
func data(m map[string]any) map[string]any   { return props0(m)["data"].(map[string]any) }
func props(m map[string]any) map[string]any  { return data(m)["properties"].(map[string]any) }
func prop(m map[string]any, k string) map[string]any {
	return props(m)[k].(map[string]any)
}
