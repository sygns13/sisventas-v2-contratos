package esquemas

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// eventos/<ctx>/<Evento>.v<N>.schema.json (ADR-015 §6, eventos.md §1).
var reNombre = regexp.MustCompile(`^([a-z][a-z0-9-]*)/([A-Z][A-Za-z0-9]*)\.v([1-9][0-9]*)\.schema\.json$`)

// Validar revisa todos los esquemas bajo dir (p. ej. "eventos"):
//   - compilan como JSON Schema 2020-12 (con format como aserción);
//   - los de evento siguen el nombre eventos/<ctx>/<Evento>.vN.schema.json
//     y fijan type = pe.sisventas.<ctx>.<Evento>.vN;
//   - cada evento tiene su ejemplo en <ctx>/ejemplos/<Evento>.vN.json y
//     este valida contra el esquema.
//
// Los directorios que empiezan con "_" (p. ej. _comun) solo se compilan.
func Validar(dir string) []string {
	var problemas []string
	mal := func(ruta, formato string, args ...any) {
		problemas = append(problemas, ruta+": "+fmt.Sprintf(formato, args...))
	}

	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	c.AssertFormat()

	err := filepath.WalkDir(dir, func(ruta string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(ruta, ".schema.json") {
			return nil
		}
		rel, _ := filepath.Rel(dir, ruta)
		rel = filepath.ToSlash(rel)

		abs, err := filepath.Abs(ruta)
		if err != nil {
			return err
		}
		esquema, err := c.Compile(abs)
		if err != nil {
			mal(rel, "no compila: %v", err)
			return nil
		}
		if strings.HasPrefix(rel, "_") {
			return nil
		}

		m := reNombre.FindStringSubmatch(rel)
		if m == nil {
			mal(rel, "nombre inválido; se espera <ctx>/<Evento>.v<N>.schema.json")
			return nil
		}
		ctx, evento, version := m[1], m[2], m[3]

		tipo := fmt.Sprintf("pe.sisventas.%s.%s.v%s", ctx, evento, version)
		if got := constDeType(ruta); got != tipo {
			mal(rel, "properties.type.const = %q; se espera %q", got, tipo)
		}

		ejemplo := filepath.Join(dir, ctx, "ejemplos", fmt.Sprintf("%s.v%s.json", evento, version))
		f, err := os.Open(ejemplo)
		if err != nil {
			mal(rel, "falta el ejemplo %s", filepath.ToSlash(ejemplo))
			return nil
		}
		defer f.Close()
		inst, err := jsonschema.UnmarshalJSON(f)
		if err != nil {
			mal(rel, "ejemplo ilegible: %v", err)
			return nil
		}
		if err := esquema.Validate(inst); err != nil {
			mal(rel, "el ejemplo no valida: %v", err)
		}
		return nil
	})
	if err != nil {
		mal(dir, "%v", err)
	}
	return problemas
}

func constDeType(ruta string) string {
	raw, err := os.ReadFile(ruta)
	if err != nil {
		return ""
	}
	var s struct {
		Properties struct {
			Type struct {
				Const string `json:"const"`
			} `json:"type"`
		} `json:"properties"`
	}
	_ = json.Unmarshal(raw, &s)
	return s.Properties.Type.Const
}
