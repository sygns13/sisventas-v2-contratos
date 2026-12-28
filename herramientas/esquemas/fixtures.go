package esquemas

import (
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

type casoCalculo struct {
	Nombre  string `json:"nombre"`
	Entrada struct {
		Lineas []struct {
			LineaID string `json:"lineaId"`
			Isc     *struct {
				Sistema *string `json:"sistema"`
				Tasa    *string `json:"tasa"`
			} `json:"isc"`
		} `json:"lineas"`
	} `json:"entrada"`
	Esperado struct {
		Lineas []struct {
			LineaID    string  `json:"lineaId"`
			Afectacion string  `json:"afectacionIgv"`
			Base       string  `json:"baseImponible"`
			Igv        string  `json:"igv"`
			Isc        string  `json:"isc"`
			BaseIsc    string  `json:"baseIsc"`
			SistemaIsc *string `json:"sistemaIsc"`
			TasaIsc    *string `json:"tasaIsc"`
			Icbper     string  `json:"icbper"`
			Descuento  string  `json:"descuento"`
			Total      string  `json:"total"`
		} `json:"lineas"`
		Totales map[string]string `json:"totales"`
	} `json:"esperado"`
}

// ValidarCalculo revisa los casos dorados de dir (fixtures/calculo, ADR-013):
// esquema, nombre igual al del archivo y aritmética (total de línea = suma de
// sus conceptos; totales = suma de las líneas). No recalcula los impuestos.
func ValidarCalculo(rutaEsquema, dir string) []string {
	var problemas []string
	abs, err := filepath.Abs(rutaEsquema)
	if err != nil {
		return []string{err.Error()}
	}
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	c.AssertFormat()
	esquema, err := c.Compile(abs)
	if err != nil {
		return []string{fmt.Sprintf("%s: no compila: %v", rutaEsquema, err)}
	}
	rutas, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return []string{err.Error()}
	}
	if len(rutas) == 0 {
		return []string{dir + ": sin casos"}
	}
	for _, ruta := range rutas {
		nombre := filepath.Base(ruta)
		for _, p := range validarCaso(esquema, ruta) {
			problemas = append(problemas, nombre+": "+p)
		}
	}
	return problemas
}

func validarCaso(esquema *jsonschema.Schema, ruta string) []string {
	raw, err := os.ReadFile(ruta)
	if err != nil {
		return []string{err.Error()}
	}
	inst, err := jsonschema.UnmarshalJSON(strings.NewReader(string(raw)))
	if err != nil {
		return []string{fmt.Sprintf("ilegible: %v", err)}
	}
	if err := esquema.Validate(inst); err != nil {
		return []string{fmt.Sprintf("no valida: %v", err)}
	}
	var c casoCalculo
	if err := json.Unmarshal(raw, &c); err != nil {
		return []string{fmt.Sprintf("ilegible: %v", err)}
	}
	var problemas []string
	if archivo := strings.TrimSuffix(filepath.Base(ruta), ".json"); c.Nombre != archivo {
		problemas = append(problemas, fmt.Sprintf("nombre = %q; se espera %q", c.Nombre, archivo))
	}
	if c.Esperado.Totales == nil {
		return problemas // rechazo: no hay importes
	}
	if len(c.Esperado.Lineas) != len(c.Entrada.Lineas) {
		return append(problemas, "esperado.lineas y entrada.lineas difieren en cantidad")
	}

	suma := map[string]*big.Rat{}
	for k := range c.Esperado.Totales {
		suma[k] = new(big.Rat)
	}
	for i, l := range c.Esperado.Lineas {
		e := c.Entrada.Lineas[i]
		if l.LineaID != e.LineaID {
			problemas = append(problemas, fmt.Sprintf("línea %d: lineaId %q; se espera %q", i+1, l.LineaID, e.LineaID))
		}
		total := new(big.Rat)
		for _, v := range []string{l.Base, l.Igv, l.Isc, l.Icbper} {
			total.Add(total, rat(v))
		}
		if total.Cmp(rat(l.Total)) != 0 {
			problemas = append(problemas, fmt.Sprintf("línea %s: total %s; los conceptos suman %s", l.LineaID, l.Total, total.FloatString(2)))
		}
		sumar := func(k, v string) { suma[k].Add(suma[k], rat(v)) }
		sumar(map[string]string{"10": "gravado", "20": "exonerado", "30": "inafecto"}[l.Afectacion], l.Base)
		sumar("afectoIsc", l.BaseIsc)
		var sistema, tasa *string
		if e.Isc != nil {
			sistema, tasa = e.Isc.Sistema, e.Isc.Tasa
		}
		if texto(l.SistemaIsc) != texto(sistema) || texto(l.TasaIsc) != texto(tasa) {
			problemas = append(problemas, fmt.Sprintf("línea %s: ISC %s con tasa %s; se espera %s con tasa %s",
				l.LineaID, texto(l.SistemaIsc), texto(l.TasaIsc), texto(sistema), texto(tasa)))
		}
		// En el sistema 03 sale del precio sugerido: no se recalcula aquí.
		if texto(sistema) != "03" {
			base := "0.00"
			if e.Isc != nil {
				base = l.Base
			}
			if l.BaseIsc != base {
				problemas = append(problemas, fmt.Sprintf("línea %s: baseIsc %s; se espera %s", l.LineaID, l.BaseIsc, base))
			}
		}
		sumar("igv", l.Igv)
		sumar("isc", l.Isc)
		sumar("icbper", l.Icbper)
		sumar("descuentos", l.Descuento)
		sumar("total", l.Total)
	}
	for k, v := range c.Esperado.Totales {
		if suma[k].Cmp(rat(v)) != 0 {
			problemas = append(problemas, fmt.Sprintf("totales.%s = %s; las líneas suman %s", k, v, suma[k].FloatString(2)))
		}
	}
	return problemas
}

// rat convierte un decimal que el esquema ya validó.
func rat(s string) *big.Rat {
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return new(big.Rat)
	}
	return r
}

// texto da "null" si el campo es nulo.
func texto(s *string) string {
	if s == nil {
		return "null"
	}
	return *s
}
