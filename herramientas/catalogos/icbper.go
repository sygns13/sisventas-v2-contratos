package catalogos

import (
	"fmt"
	"regexp"
	"time"
)

var reMonto = regexp.MustCompile(`^[0-9]+\.[0-9]{2}$`)

// verificarICBPER: tramos ordenados y contiguos; solo el último queda abierto.
func verificarICBPER(t map[string][][]string) []string {
	const arch = "montos.csv"
	var p []string
	f := t[arch]
	if !encabezado(&p, arch, f, "vigente_desde", "vigente_hasta", "monto") {
		return p
	}
	if len(f) < 2 {
		return append(p, arch+": sin tramos")
	}
	var anterior time.Time
	for i, r := range f[1:] {
		mal := func(motivo string) { p = append(p, fmt.Sprintf("%s: %s en %v", arch, motivo, r)) }
		desde, err := time.Parse(time.DateOnly, r[0])
		if err != nil {
			mal("vigente_desde inválida")
			continue
		}
		if i > 0 && !desde.Equal(anterior.AddDate(0, 0, 1)) {
			mal("tramo no contiguo con el anterior")
		}
		if ultimo := i == len(f)-2; ultimo != (r[1] == "") {
			mal("solo el último tramo queda sin vigente_hasta")
		} else if !ultimo {
			hasta, err := time.Parse(time.DateOnly, r[1])
			if err != nil || hasta.Before(desde) {
				mal("vigente_hasta inválida")
			}
			anterior = hasta
		}
		if !reMonto.MatchString(r[2]) {
			mal("monto inválido (2 decimales)")
		}
	}
	return p
}
