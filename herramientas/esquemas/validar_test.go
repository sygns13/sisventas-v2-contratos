package esquemas

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// El árbol real del repo debe validar.
func TestValidarRepo(t *testing.T) {
	if p := Validar(filepath.Join("..", "..", "eventos")); len(p) > 0 {
		t.Fatalf("problemas en eventos/: %v", p)
	}
}

const sobre = `{"$schema":"https://json-schema.org/draft/2020-12/schema","type":"object",
"required":["type","data"],"properties":{"type":{"type":"string"},"data":{"type":"object"}}}`

const evento = `{"$schema":"https://json-schema.org/draft/2020-12/schema",
"allOf":[{"$ref":"../_comun/sobre.v1.schema.json"}],
"properties":{"type":{"const":"pe.sisventas.x.Algo.v1"},
"data":{"type":"object","required":["id"],"properties":{"id":{"type":"string","format":"uuid"}}}}}`

const ejemploOK = `{"type":"pe.sisventas.x.Algo.v1","data":{"id":"01938f5e-7c1a-7b3e-9d2f-4a6b8c0d1e2f"}}`

func TestValidar(t *testing.T) {
	casos := []struct {
		nombre   string
		archivos map[string]string
		espera   string
	}{
		{"válido", map[string]string{"x/Algo.v1.schema.json": evento, "x/ejemplos/Algo.v1.json": ejemploOK}, ""},
		{"falta ejemplo", map[string]string{"x/Algo.v1.schema.json": evento}, "falta el ejemplo"},
		{"ejemplo inválido (format)", map[string]string{
			"x/Algo.v1.schema.json":   evento,
			"x/ejemplos/Algo.v1.json": `{"type":"pe.sisventas.x.Algo.v1","data":{"id":"no-uuid"}}`,
		}, "el ejemplo no valida"},
		{"ejemplo sin sobre", map[string]string{
			"x/Algo.v1.schema.json":   evento,
			"x/ejemplos/Algo.v1.json": `{"type":"pe.sisventas.x.Algo.v1"}`,
		}, "el ejemplo no valida"},
		{"type no coincide", map[string]string{
			"x/Otro.v1.schema.json":   evento,
			"x/ejemplos/Otro.v1.json": ejemploOK,
		}, "se espera \"pe.sisventas.x.Otro.v1\""},
		{"nombre inválido", map[string]string{"x/algo.schema.json": evento}, "nombre inválido"},
		{"no compila", map[string]string{"x/Algo.v1.schema.json": `{"type":"objeto"}`}, "no compila"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			dir := t.TempDir()
			escribir(t, dir, "_comun/sobre.v1.schema.json", sobre)
			for ruta, cont := range c.archivos {
				escribir(t, dir, ruta, cont)
			}
			p := strings.Join(Validar(dir), "\n")
			if c.espera == "" && p != "" {
				t.Fatalf("no se esperaban problemas: %s", p)
			}
			if c.espera != "" && !strings.Contains(p, c.espera) {
				t.Fatalf("se esperaba %q en %q", c.espera, p)
			}
		})
	}
}

func TestCompatConGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git no disponible")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		if _, err := git(ctx, dir, args...); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q", "-b", "master")
	run("config", "user.email", "test@example.invalid")
	run("config", "user.name", "test")
	escribir(t, dir, "eventos/x/Algo.v1.schema.json", evento)
	escribir(t, dir, "eventos/x/Borrar.v1.schema.json", evento)
	run("add", ".")
	run("commit", "-q", "-m", "base")

	// Aditivo: nueva propiedad opcional y nuevo esquema.
	escribir(t, dir, "eventos/x/Algo.v1.schema.json", strings.Replace(evento,
		`"properties":{"id"`, `"properties":{"nuevo":{"type":"string"},"id"`, 1))
	escribir(t, dir, "eventos/x/Nuevo.v1.schema.json", evento)
	p, err := CompatConGit(ctx, dir, "master", "eventos")
	if err != nil || len(p) > 0 {
		t.Fatalf("aditivo debería pasar: %v %v", p, err)
	}

	// Incompatible: required nuevo y esquema eliminado.
	escribir(t, dir, "eventos/x/Algo.v1.schema.json", strings.Replace(evento,
		`"required":["id"]`, `"required":["id","otro"]`, 1))
	if err := os.Remove(filepath.Join(dir, "eventos/x/Borrar.v1.schema.json")); err != nil {
		t.Fatal(err)
	}
	p, err = CompatConGit(ctx, dir, "master", "eventos")
	if err != nil {
		t.Fatal(err)
	}
	todo := strings.Join(p, "\n")
	for _, s := range []string{`required agregado: "otro"`, "Borrar.v1.schema.json: esquema publicado eliminado"} {
		if !strings.Contains(todo, s) {
			t.Fatalf("falta %q en %v", s, p)
		}
	}
}

func escribir(t *testing.T, dir, ruta, cont string) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(ruta))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(cont), 0o644); err != nil {
		t.Fatal(err)
	}
}
