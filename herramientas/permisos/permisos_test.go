// Package permisos_test comprueba permisos/roles.v1.json, la matriz rol → permisos de 02-identidad requirements §5.1.
package permisos_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func leerMatriz(t *testing.T) map[string][]string {
	t.Helper()
	b, err := os.ReadFile("../../permisos/roles.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string][]string
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestMatriz(t *testing.T) {
	m := leerMatriz(t)
	roles := []string{"almacenero", "cajero", "empresa-admin", "empresa-owner", "reportes-lectura", "vendedor"}
	forma := regexp.MustCompile(`^[a-z]+:[a-z]+(-[a-z]+)*$`)
	for rol, permisos := range m {
		if !slices.Contains(roles, rol) {
			t.Errorf("rol desconocido: %s", rol)
		}
		if !slices.IsSorted(permisos) || len(slices.Compact(slices.Clone(permisos))) != len(permisos) {
			t.Errorf("%s: permisos sin ordenar o repetidos", rol)
		}
		for _, p := range permisos {
			if !forma.MatchString(p) {
				t.Errorf("%s: permiso inválido %q", rol, p)
			}
			if !slices.Contains(m["empresa-owner"], p) {
				t.Errorf("%s: %s no lo tiene empresa-owner", rol, p)
			}
		}
	}
	if len(m) != len(roles) {
		t.Errorf("%d roles, se esperaban %d", len(m), len(roles))
	}
}

// TestPoliticasDeServicios compara con las políticas de los repos hermanos, si están clonados (en la CI no lo están):
// cada permiso que concede un servicio lo tienen los mismos roles que en la matriz.
func TestPoliticasDeServicios(t *testing.T) {
	m := leerMatriz(t)
	rutas, _ := filepath.Glob("../../../*/internal/permisos/politica.yaml")
	rust, _ := filepath.Glob("../../../*/crates/*/politica.yaml")
	if rutas = append(rutas, rust...); len(rutas) == 0 {
		t.Skip("sin repos hermanos")
	}
	linea := regexp.MustCompile(`(?m)^  ([a-z-]+): \[(.*)\]`)
	for _, ruta := range rutas {
		b, err := os.ReadFile(ruta)
		if err != nil {
			t.Fatal(err)
		}
		_, texto, _ := strings.Cut(strings.ReplaceAll(string(b), "\r\n", "\n"), "\nroles:\n")
		texto, _, _ = strings.Cut(texto, "\nservicios:")
		concede := map[string][]string{} // permiso → roles
		for _, c := range linea.FindAllStringSubmatch(texto, -1) {
			for _, p := range strings.Split(c[2], ", ") {
				concede[p] = append(concede[p], c[1])
			}
		}
		if len(concede) == 0 {
			t.Errorf("%s: no se leyó ningún rol", ruta)
		}
		for p, roles := range concede {
			for rol, permisos := range m {
				if slices.Contains(roles, rol) != slices.Contains(permisos, p) {
					t.Errorf("%s: %s y la matriz difieren en el rol %s", ruta, p, rol)
				}
			}
		}
	}
}
