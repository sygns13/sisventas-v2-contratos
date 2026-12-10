// Package esquemas valida los JSON Schema de eventos y detecta cambios
// incompatibles entre dos versiones de un mismo esquema (ADR-015 §6:
// dentro de vN solo se permiten cambios aditivos).
package esquemas

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
)

// Palabras clave que solo documentan: cambiarlas nunca rompe.
var anotaciones = map[string]bool{
	"$schema": true, "$id": true, "$comment": true, "title": true, "description": true,
	"examples": true, "default": true, "deprecated": true, "readOnly": true, "writeOnly": true,
}

// Subesquemas únicos: se comparan recursivamente.
var subesquemas = []string{
	"items", "contains", "not", "if", "then", "else", "propertyNames",
	"unevaluatedItems", "unevaluatedProperties",
}

// Listas de subesquemas: misma longitud y comparación posición a posición.
var listas = []string{"allOf", "anyOf", "oneOf", "prefixItems"}

// Mapas nombre → subesquema: quitar una entrada rompe.
var mapas = []string{"properties", "$defs", "definitions", "patternProperties", "dependentSchemas"}

// Comparar devuelve los cambios incompatibles de actual respecto de base.
// Reglas: se permite agregar propiedades opcionales, valores de enum,
// entradas en $defs y cambiar anotaciones. Todo lo demás (quitar
// propiedades, agregar o quitar required, cambiar type, format, pattern,
// $ref, límites, const, cerrar additionalProperties, achicar enum) rompe.
func Comparar(base, actual any) []string {
	var p []string
	comparar("", base, actual, &p)
	sort.Strings(p)
	return p
}

func comparar(ptr string, base, actual any, p *[]string) {
	b, bok := base.(map[string]any)
	a, aok := actual.(map[string]any)
	if !bok || !aok {
		if !reflect.DeepEqual(base, actual) {
			agregar(p, ptr, "esquema cambiado: %v → %v", base, actual)
		}
		return
	}

	vistos := map[string]bool{}
	marcar := func(ks ...string) {
		for _, k := range ks {
			vistos[k] = true
		}
	}

	// required: ni agregar ni quitar.
	marcar("required")
	rb, ra := conjunto(b["required"]), conjunto(a["required"])
	for _, k := range diferencia(ra, rb) {
		agregar(p, ptr, "required agregado: %q", k)
	}
	for _, k := range diferencia(rb, ra) {
		agregar(p, ptr, "required quitado: %q", k)
	}

	// enum: solo crecer.
	marcar("enum")
	if eb, ok := b["enum"].([]any); ok {
		ea, _ := a["enum"].([]any)
		if _, existe := a["enum"]; !existe {
			agregar(p, ptr, "enum eliminado")
		}
		for _, v := range eb {
			if !contiene(ea, v) && ea != nil {
				agregar(p, ptr, "valor de enum quitado: %v", v)
			}
		}
	} else if _, ok := a["enum"]; ok {
		agregar(p, ptr, "enum agregado")
	}

	// type: comparado como conjunto.
	marcar("type")
	if tb, ta := conjunto(b["type"]), conjunto(a["type"]); !reflect.DeepEqual(tb, ta) {
		agregar(p, ptr, "type cambiado: %v → %v", ordenar(tb), ordenar(ta))
	}

	// additionalProperties: ausente equivale a true; solo se permite abrir.
	marcar("additionalProperties")
	apb, apa := valorAP(b), valorAP(a)
	_, bm := apb.(map[string]any)
	_, am := apa.(map[string]any)
	switch {
	case bm && am:
		comparar(ptr+"/additionalProperties", apb, apa, p)
	case reflect.DeepEqual(apb, apa), apa == true:
	default:
		agregar(p, ptr, "additionalProperties restringido: %v → %v", apb, apa)
	}

	for _, k := range mapas {
		marcar(k)
		mb, _ := b[k].(map[string]any)
		ma, _ := a[k].(map[string]any)
		for _, nombre := range ordenarClaves(mb) {
			sa, ok := ma[nombre]
			if !ok {
				agregar(p, ptr, "%s: %q eliminado", k, nombre)
				continue
			}
			comparar(ptr+"/"+k+"/"+escapar(nombre), mb[nombre], sa, p)
		}
	}

	for _, k := range listas {
		marcar(k)
		lb, _ := b[k].([]any)
		la, _ := a[k].([]any)
		if len(lb) != len(la) {
			agregar(p, ptr, "%s cambió de %d a %d elementos", k, len(lb), len(la))
			continue
		}
		for i := range lb {
			comparar(fmt.Sprintf("%s/%s/%d", ptr, k, i), lb[i], la[i], p)
		}
	}

	for _, k := range subesquemas {
		marcar(k)
		sb, okb := b[k]
		sa, oka := a[k]
		switch {
		case okb && oka:
			comparar(ptr+"/"+k, sb, sa, p)
		case okb != oka:
			agregar(p, ptr, "%s %s", k, map[bool]string{true: "eliminado", false: "agregado"}[okb])
		}
	}

	// Resto (const, format, pattern, $ref, límites, …): igualdad estricta.
	for _, k := range unir(b, a) {
		if vistos[k] || anotaciones[k] {
			continue
		}
		if !reflect.DeepEqual(b[k], a[k]) {
			agregar(p, ptr, "%s cambiado: %v → %v", k, mostrar(b[k]), mostrar(a[k]))
		}
	}
}

func agregar(p *[]string, ptr, formato string, args ...any) {
	if ptr == "" {
		ptr = "/"
	}
	*p = append(*p, ptr+": "+fmt.Sprintf(formato, args...))
}

func valorAP(m map[string]any) any {
	if v, ok := m["additionalProperties"]; ok {
		return v
	}
	return true
}

func conjunto(v any) map[string]bool {
	c := map[string]bool{}
	switch t := v.(type) {
	case string:
		c[t] = true
	case []any:
		for _, x := range t {
			c[fmt.Sprint(x)] = true
		}
	}
	return c
}

func diferencia(a, b map[string]bool) []string {
	var r []string
	for k := range a {
		if !b[k] {
			r = append(r, k)
		}
	}
	sort.Strings(r)
	return r
}

func ordenar(c map[string]bool) []string { return diferencia(c, nil) }

func contiene(l []any, v any) bool {
	for _, x := range l {
		if reflect.DeepEqual(x, v) {
			return true
		}
	}
	return false
}

func ordenarClaves(m map[string]any) []string {
	r := make([]string, 0, len(m))
	for k := range m {
		r = append(r, k)
	}
	sort.Strings(r)
	return r
}

func unir(a, b map[string]any) []string {
	c := map[string]bool{}
	for k := range a {
		c[k] = true
	}
	for k := range b {
		c[k] = true
	}
	return ordenar(c)
}

func mostrar(v any) string {
	if v == nil {
		return "(ausente)"
	}
	return fmt.Sprint(v)
}

func escapar(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "~", "~0"), "/", "~1")
}
