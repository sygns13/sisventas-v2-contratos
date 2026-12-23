package catalogos

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const dirRepo = "../../catalogos"

// Los catálogos versionados cumplen su manifiesto y sus reglas.
func TestVerificarRepo(t *testing.T) {
	if ps := Verificar(dirRepo); len(ps) > 0 {
		t.Fatalf("problemas:\n%s", strings.Join(ps, "\n"))
	}
	m, err := LeerManifiesto(dirRepo)
	if err != nil {
		t.Fatal(err)
	}
	// Conteos de la fuente oficial (INEI, UBIGEO 2022) y del catálogo 06.
	for cat, esperado := range map[string]map[string]int{
		"ubigeo-inei": {"departamentos.csv": 25, "provincias.csv": 196, "distritos.csv": 1891},
		"sunat-03":    {"unidades-medida.csv": 2117},
		"sunat-07":    {"afectaciones-igv.csv": 19},
		"sunat-06":    {"tipos-documento-identidad.csv": 13},
		"icbper":      {"montos.csv": 5},
	} {
		for arch, n := range esperado {
			if got := m[cat].Archivos[arch].Filas; got != n {
				t.Errorf("%s/%s: %d filas, se esperan %d", cat, arch, got, n)
			}
		}
	}
}

// El CSV generado desde la fuente es idéntico al versionado.
func TestUbigeoRegeneraIgual(t *testing.T) {
	m, err := LeerManifiesto(dirRepo)
	if err != nil {
		t.Fatal(err)
	}
	filas, err := LeerPrimeraHoja(filepath.Join(dirRepo, "ubigeo-inei", m["ubigeo-inei"].ArchivoFuente))
	if err != nil {
		t.Fatal(err)
	}
	u, err := UbigeoDesdeINEI(filas)
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	if err := u.Escribir(tmp); err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{"departamentos.csv", "provincias.csv", "distritos.csv"} {
		got, _ := os.ReadFile(filepath.Join(tmp, a))
		want, _ := os.ReadFile(filepath.Join(dirRepo, "ubigeo-inei", a))
		if string(got) != string(want) {
			t.Errorf("%s regenerado difiere del versionado", a)
		}
	}
}

func TestUbigeoDesdeINEI(t *testing.T) {
	fila := func(a, b, c, d string) map[string]string { return map[string]string{"A": a, "B": b, "C": c, "D": d} }
	cab := map[string]string{"A": "IDDIST", "B": "NOMBDEP"}
	nota := map[string]string{"E": "1/ SU CAPITAL LEGAL ES X"}

	u, err := UbigeoDesdeINEI([]map[string]string{cab,
		fila("010102", "AMAZONAS", "CHACHAPOYAS", "ASUNCION"),
		fila("010101", "AMAZONAS", "CHACHAPOYAS", "CHACHAPOYAS"),
		fila("020101", "ANCASH", "HUARAZ", "HUARAZ"), nota})
	if err != nil {
		t.Fatal(err)
	}
	if len(u.Departamentos) != 2 || len(u.Provincias) != 2 || len(u.Distritos) != 3 {
		t.Fatalf("conteos %d/%d/%d", len(u.Departamentos), len(u.Provincias), len(u.Distritos))
	}
	if u.Distritos[0][0] != "010101" || u.Provincias[1] != [3]string{"0201", "02", "HUARAZ"} {
		t.Fatalf("orden o derivación: %v %v", u.Distritos[0], u.Provincias[1])
	}

	for nombre, filas := range map[string][]map[string]string{
		"dos nombres de provincia": {fila("010101", "AMAZONAS", "CHACHAPOYAS", "X"), fila("010102", "AMAZONAS", "OTRA", "Y")},
		"ubigeo repetido":          {fila("010101", "AMAZONAS", "CHACHAPOYAS", "X"), fila("010101", "AMAZONAS", "CHACHAPOYAS", "X")},
		"nombre vacío":             {fila("010101", "AMAZONAS", "", "X")},
		"sin distritos":            {cab, nota},
	} {
		if _, err := UbigeoDesdeINEI(filas); err == nil {
			t.Errorf("%s: se esperaba error", nombre)
		}
	}
}

// Cambiar un CSV sin actualizar el manifiesto, o romper una regla, se detecta.
func TestVerificarDetectaCambios(t *testing.T) {
	casos := map[string]struct {
		archivo string
		cambio  func(string) string
		espera  string
	}{
		"sha distinto": {"ubigeo-inei/distritos.csv",
			func(s string) string { return strings.Replace(s, "CHACHAPOYAS", "CHACHAPOYA", 1) }, "SHA-256"},
		"crlf": {"sunat-06/tipos-documento-identidad.csv",
			func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }, "CRLF"},
		"solo_digitos inválido": {"sunat-06/tipos-documento-identidad.csv",
			func(s string) string { return strings.Replace(s, ",8,8,true", ",8,8,si", 1) }, "solo_digitos"},
		"unidad activada sin aprobar": {"sunat-03/unidades-medida.csv",
			func(s string) string {
				return strings.Replace(s, "C62,one,one,,REC20,false", "C62,one,one,,REC20,true", 1)
			}, "lista aprobada"},
		"falta una unidad activa": {"sunat-03/unidades-medida.csv",
			func(s string) string { return strings.Replace(s, "PK,PAQUETE,pack,X,REC20,true\n", "", 1) }, "20 activos"},
		"gratuita incoherente": {"sunat-07/afectaciones-igv.csv",
			func(s string) string { return strings.Replace(s, "1000,,false", "1000,,true", 1) }, "gratuita"},
		"tramo de ICBPER con hueco": {"icbper/montos.csv",
			func(s string) string { return strings.Replace(s, "2022-01-01", "2022-01-02", 1) }, "no contiguo"},
		"ICBPER sin tramo abierto": {"icbper/montos.csv",
			func(s string) string { return strings.Replace(s, "2023-01-01,,", "2023-01-01,2023-12-31,", 1) }, "solo el último"},
		"provincia inexistente": {"ubigeo-inei/distritos.csv",
			func(s string) string { return strings.Replace(s, "010101,0101,", "010101,9901,", 1) }, "sin provincia"},
	}
	for nombre, c := range casos {
		t.Run(nombre, func(t *testing.T) {
			dir := copiarRepo(t)
			ruta := filepath.Join(dir, filepath.FromSlash(c.archivo))
			b, err := os.ReadFile(ruta)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(ruta, []byte(c.cambio(string(b))), 0o644); err != nil {
				t.Fatal(err)
			}
			ps := Verificar(dir)
			if !strings.Contains(strings.Join(ps, "\n"), c.espera) {
				t.Fatalf("se esperaba %q en %v", c.espera, ps)
			}
		})
	}
}

func TestLeerPrimeraHoja(t *testing.T) {
	ruta := filepath.Join(t.TempDir(), "x.xlsx")
	f, err := os.Create(ruta)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	escribir := func(n, s string) {
		w, err := z.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(s))
	}
	escribir("xl/sharedStrings.xml", `<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><si><t>AMAZONAS</t></si><si><r><t>NEPE</t></r><r><t>ÑA</t></r></si></sst>`)
	escribir("xl/worksheets/sheet1.xml", `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`+
		`<row r="1"><c r="A1" t="inlineStr"><is><t>010101</t></is></c><c r="B1" t="s"><v>0</v></c><c r="D1" t="s"><v>1</v></c><c r="E1"><v> </v></c></row>`+
		`</sheetData></worksheet>`)
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	filas, err := LeerPrimeraHoja(ruta)
	if err != nil {
		t.Fatal(err)
	}
	if len(filas) != 1 || filas[0]["A"] != "010101" || filas[0]["B"] != "AMAZONAS" || filas[0]["D"] != "NEPEÑA" {
		t.Fatalf("filas: %v", filas)
	}
	if _, ok := filas[0]["E"]; ok {
		t.Fatal("celda en blanco no debe aparecer")
	}
}

func copiarRepo(t *testing.T) string {
	t.Helper()
	dst := t.TempDir()
	err := filepath.WalkDir(dirRepo, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dirRepo, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}
