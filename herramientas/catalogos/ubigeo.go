package catalogos

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
)

// Ubigeo INEI en tres niveles. Los códigos de provincia y departamento son
// los prefijos de 4 y 2 dígitos del ubigeo del distrito (norma del código
// ubigeo del INEI).
type Ubigeo struct {
	Departamentos [][2]string // codigo, nombre
	Provincias    [][3]string // codigo, departamento, nombre
	Distritos     [][3]string // ubigeo, provincia, nombre
}

var reUbigeo = regexp.MustCompile(`^[0-9]{6}$`)

// UbigeoDesdeINEI arma el catálogo desde las filas de la hoja "UBIGEO" del
// archivo del INEI (columnas IDDIST, NOMBDEP, NOMBPROV, NOMBDIST, …). Ignora
// el encabezado y las notas al pie (filas sin ubigeo de 6 dígitos). Falla si
// un mismo código de departamento o provincia trae dos nombres, o si un
// ubigeo se repite.
func UbigeoDesdeINEI(filas []map[string]string) (*Ubigeo, error) {
	deps, provs := map[string]string{}, map[string]string{}
	vistos := map[string]bool{}
	u := &Ubigeo{}
	for i, f := range filas {
		cod := f["A"]
		if !reUbigeo.MatchString(cod) {
			continue
		}
		dep, prov, dist := f["B"], f["C"], f["D"]
		if dep == "" || prov == "" || dist == "" {
			return nil, fmt.Errorf("fila %d (%s): nombre vacío", i+1, cod)
		}
		if vistos[cod] {
			return nil, fmt.Errorf("fila %d: ubigeo repetido %s", i+1, cod)
		}
		vistos[cod] = true
		if err := unico(deps, cod[:2], dep); err != nil {
			return nil, fmt.Errorf("departamento: %w", err)
		}
		if err := unico(provs, cod[:4], prov); err != nil {
			return nil, fmt.Errorf("provincia: %w", err)
		}
		u.Distritos = append(u.Distritos, [3]string{cod, cod[:4], dist})
	}
	if len(u.Distritos) == 0 {
		return nil, fmt.Errorf("sin distritos: ¿es la hoja UBIGEO del INEI?")
	}
	for _, k := range ordenadas(deps) {
		u.Departamentos = append(u.Departamentos, [2]string{k, deps[k]})
	}
	for _, k := range ordenadas(provs) {
		u.Provincias = append(u.Provincias, [3]string{k, k[:2], provs[k]})
	}
	sort.Slice(u.Distritos, func(i, j int) bool { return u.Distritos[i][0] < u.Distritos[j][0] })
	return u, nil
}

func unico(m map[string]string, k, v string) error {
	if prev, ok := m[k]; ok && prev != v {
		return fmt.Errorf("código %s con dos nombres: %q y %q", k, prev, v)
	}
	m[k] = v
	return nil
}

func ordenadas(m map[string]string) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// Escribir deja departamentos.csv, provincias.csv y distritos.csv en dir
// (UTF-8, LF, con encabezado).
func (u *Ubigeo) Escribir(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	deps := make([][]string, len(u.Departamentos))
	for i, d := range u.Departamentos {
		deps[i] = d[:]
	}
	provs := make([][]string, len(u.Provincias))
	for i, p := range u.Provincias {
		provs[i] = p[:]
	}
	dists := make([][]string, len(u.Distritos))
	for i, d := range u.Distritos {
		dists[i] = d[:]
	}
	for _, a := range []struct {
		nombre string
		cab    []string
		filas  [][]string
	}{
		{"departamentos.csv", []string{"codigo", "nombre"}, deps},
		{"provincias.csv", []string{"codigo", "departamento", "nombre"}, provs},
		{"distritos.csv", []string{"ubigeo", "provincia", "nombre"}, dists},
	} {
		if err := escribirCSV(filepath.Join(dir, a.nombre), a.cab, a.filas); err != nil {
			return err
		}
	}
	return nil
}

func escribirCSV(ruta string, cab []string, filas [][]string) (err error) {
	f, err := os.Create(ruta)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}()
	w := csv.NewWriter(f)
	if err := w.Write(cab); err != nil {
		return err
	}
	if err := w.WriteAll(filas); err != nil {
		return err
	}
	return w.Error()
}
