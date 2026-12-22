package catalogos

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// El CSV del catálogo 03 generado desde la Rec. 20 es idéntico al versionado.
func TestUnidadesRegeneraIgual(t *testing.T) {
	m, err := LeerManifiesto(dirRepo)
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	if _, err := EscribirUnidades(filepath.Join(dirRepo, "sunat-03", m["sunat-03"].ArchivoFuente), tmp); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(tmp, "unidades-medida.csv"))
	want, _ := os.ReadFile(filepath.Join(dirRepo, "sunat-03", "unidades-medida.csv"))
	if len(want) == 0 || string(got) != string(want) {
		t.Fatal("unidades-medida.csv regenerado difiere del versionado")
	}
}

func TestUnidadesDesdeRec20_Rechaza(t *testing.T) {
	cab := map[int]string{0: "Status", 1: "Common Code", 2: "Name"}
	for nombre, filas := range map[string][]map[int]string{
		"otra hoja":       {{0: "Group Number"}},
		"código repetido": {cab, {1: "KGM", 2: "kilogram"}, {1: "KGM", 2: "kilogram"}},
		"sin nombre":      {cab, {1: "KGM"}},
		"código inválido": {cab, {1: "kg", 2: "kilogram"}},
	} {
		if _, err := UnidadesDesdeRec20(filas); err == nil {
			t.Errorf("%s: se esperaba error", nombre)
		}
	}
}

// Un archivo que no es .xls, o truncado, da error y no pánico.
func TestLeerHojaXLS_Danado(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(dirRepo, "sunat-03", "fuente", "rec20_Rev13e_2017.xls"))
	if err != nil {
		t.Fatal(err)
	}
	for nombre, datos := range map[string][]byte{"texto": []byte("<html>403</html>"), "truncado": b[:len(b)/3]} {
		ruta := filepath.Join(t.TempDir(), "x.xls")
		if err := os.WriteFile(ruta, datos, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LeerHojaXLS(ruta, HojaRec20); !errors.Is(err, errXLS) {
			t.Errorf("%s: se esperaba errXLS, fue %v", nombre, err)
		}
	}
	if _, err := LeerHojaXLS(filepath.Join(dirRepo, "sunat-03", "fuente", "rec20_Rev13e_2017.xls"), "No existe"); err == nil {
		t.Error("hoja inexistente: se esperaba error")
	}
}
