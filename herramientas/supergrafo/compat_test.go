package supergrafo

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestCompat corre wgc y graphql-inspector de verdad: `task graphql:casos`
// pasa los comandos en SV_WGC y SV_INSPECTOR.
func TestCompat(t *testing.T) {
	h := Herramientas{WGC: strings.Fields(os.Getenv("SV_WGC")), Inspector: strings.Fields(os.Getenv("SV_INSPECTOR"))}
	if len(h.WGC) == 0 || len(h.Inspector) == 0 {
		t.Skip("sin SV_WGC ni SV_INSPECTOR: usar `task graphql:casos`")
	}
	const sdl = "productos.graphql"
	const (
		pasa = iota
		rompe
		noCompone
	)
	casos := []struct {
		nombre    string
		cambio    cambio
		resultado int
		mensaje   string
	}{
		{"campo y argumento opcional agregados", cambio{sdl, "productos(buscar: String,", "marcas: [String!]!\n  productos(buscar: String, activo: Boolean,"}, pasa, "Query.marcas"},
		{"campo ya deprecado eliminado", cambio{sdl, "  codigoAntiguo: String @deprecated(reason: \"Usar id.\")\n", ""}, pasa, "Producto.codigoAntiguo"},

		{"campo eliminado", cambio{sdl, "  precio: Decimal\n", ""}, rompe, "Producto.precio"},
		{"tipo cambiado", cambio{sdl, "nombre: String!", "nombre: Int!"}, rompe, "Producto.nombre"},
		{"campo pasa a anulable", cambio{sdl, "nombre: String!", "nombre: String"}, rompe, "Producto.nombre"},
		{"argumento obligatorio nuevo", cambio{sdl, "buscar: String,", "buscar: String, zona: String!,"}, rompe, "zona"},
		{"argumento eliminado", cambio{sdl, "buscar: String, ", ""}, rompe, "buscar"},
		{"valor de enum eliminado", cambio{sdl, "  SERVICIO\n", ""}, rompe, "SERVICIO"},

		{"dos dueños del mismo campo", cambio{"existencias.graphql", "  id: ID!\n", "  id: ID!\n  nombre: String!\n"}, noCompone, "nombre"},
	}
	base := ejemplo(t)
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			informe, compatible, err := h.Compat(ctx, base, ejemplo(t, c.cambio), t.TempDir())
			if c.resultado == noCompone {
				if err == nil || !strings.Contains(err.Error(), "composición") || !strings.Contains(err.Error(), c.mensaje) {
					t.Fatalf("la composición debe fallar por %q: %v", c.mensaje, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if compatible != (c.resultado == pasa) || !strings.Contains(informe, c.mensaje) {
				t.Fatalf("compatible = %v; informe:\n%s", compatible, informe)
			}
		})
	}
}

func TestUltimaVersion(t *testing.T) {
	raiz := t.TempDir()
	correr := func(args ...string) {
		t.Helper()
		if _, err := git(t.Context(), raiz, args...); err != nil {
			t.Fatal(err)
		}
	}
	commit := func() {
		t.Helper()
		correr("-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "x")
	}
	espera := func(excluir, quiero string) {
		t.Helper()
		tag, err := UltimaVersion(t.Context(), raiz, excluir)
		if err != nil || tag != quiero {
			t.Fatalf("UltimaVersion(%q) = %q, %v; se esperaba %q", excluir, tag, err, quiero)
		}
	}

	correr("init", "-b", "master")
	commit()
	espera("", "")
	for _, tag := range []string{"v0.9.0", "v0.10.0", "v1.0.0-rc.1", "vieja"} {
		correr("-c", "tag.gpgsign=false", "tag", tag)
	}
	espera("", "v0.10.0")
	espera("v0.10.0", "v0.9.0")

	// Un tag de otra rama no es base.
	correr("switch", "-c", "otra")
	commit()
	correr("-c", "tag.gpgsign=false", "tag", "v2.0.0")
	correr("switch", "master")
	espera("", "v0.10.0")
}

func TestCompatConGitSinGraphql(t *testing.T) {
	raiz := t.TempDir()
	for _, args := range [][]string{
		{"init", "-b", "master"},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "x"},
	} {
		if _, err := git(t.Context(), raiz, args...); err != nil {
			t.Fatal(err)
		}
	}
	informe, compatible, err := Herramientas{}.CompatConGit(t.Context(), raiz, "master", filepath.Join(raiz, "gen"))
	if err != nil || !compatible || !strings.Contains(informe, "se omite") {
		t.Fatalf("%q, %v, %v", informe, compatible, err)
	}
}
