package esquemas

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var (
	dirCalculo     = filepath.Join("..", "..", "fixtures", "calculo")
	esquemaCalculo = filepath.Join("..", "..", "fixtures", "esquemas", "calculo.v1.schema.json")
)

// Los casos reales del repo deben validar.
func TestValidarCalculoRepo(t *testing.T) {
	if p := ValidarCalculo(esquemaCalculo, dirCalculo); len(p) > 0 {
		t.Fatalf("problemas en fixtures/calculo: %v", p)
	}
}

func TestValidarCalculoDetecta(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(dirCalculo, "igv-gravado-inafecto.json"))
	if err != nil {
		t.Fatal(err)
	}
	casos := []struct{ nombre, archivo, viejo, nuevo, espera string }{
		{"nombre distinto", "otro.json", "", "", `se espera "otro"`},
		{"total de línea", "igv-gravado-inafecto.json", `"igv": "18.00",
        "isc"`, `"igv": "18.01",
        "isc"`, "los conceptos suman 118.01"},
		{"total del documento", "igv-gravado-inafecto.json", `"inafecto": "50.00"`, `"inafecto": "51.00"`, "totales.inafecto"},
		{"número en vez de string", "igv-gravado-inafecto.json", `"cantidad": "1"`, `"cantidad": 1`, "no valida"},
		{"baseIsc sin ISC", "igv-gravado-inafecto.json", `"baseIsc": "0.00"`, `"baseIsc": "1.00"`, "baseIsc 1.00; se espera 0.00"},
		{"tasaIsc sin ISC", "igv-gravado-inafecto.json", `"tasaIsc": null`, `"tasaIsc": "10"`, "ISC null con tasa 10; se espera null con tasa null"},
		{"precio sugerido fuera del 03", "igv-gravado-inafecto.json", `"afectacionIgv": "10"
      }`, `"afectacionIgv": "10",
        "isc": { "sistema": "01", "tasa": "10", "precioSugerido": "5" }
      }`, "no valida"},
		{"campo desconocido", "igv-gravado-inafecto.json", `"factor": "1"`, `"factor": "1", "x": 1`, "no valida"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			txt := strings.ReplaceAll(string(raw), "\r\n", "\n")
			if c.viejo != "" {
				if !strings.Contains(txt, c.viejo) {
					t.Fatalf("el caso base ya no contiene %q", c.viejo)
				}
				txt = strings.Replace(txt, c.viejo, c.nuevo, 1)
			}
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, c.archivo), []byte(txt), 0o600); err != nil {
				t.Fatal(err)
			}
			if p := strings.Join(ValidarCalculo(esquemaCalculo, dir), "\n"); !strings.Contains(p, c.espera) {
				t.Fatalf("se esperaba %q; problemas: %q", c.espera, p)
			}
		})
	}
	if p := ValidarCalculo(esquemaCalculo, t.TempDir()); len(p) != 1 {
		t.Fatalf("un directorio vacío debe fallar: %v", p)
	}
}
