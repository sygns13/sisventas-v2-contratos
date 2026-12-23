package catalogos

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
)

// Manifiesto es catalogos/catalogos.json: fuente oficial, versión y, por
// archivo, filas (sin encabezado) y SHA-256. Cambiar un CSV sin actualizar el
// manifiesto rompe la verificación: los catálogos solo cambian a propósito.
type Manifiesto map[string]Catalogo

// Catalogo describe un directorio de catalogos/.
type Catalogo struct {
	Descripcion   string             `json:"descripcion"`
	Publicador    string             `json:"publicador"`
	Version       string             `json:"version"`
	FechaFuente   string             `json:"fecha_fuente"`
	URLs          []string           `json:"urls"`
	Licencia      string             `json:"licencia"`
	ArchivoFuente string             `json:"archivo_fuente,omitempty"`
	SHA256Fuente  string             `json:"sha256_fuente,omitempty"`
	Archivos      map[string]Archivo `json:"archivos"`
}

// Archivo: un CSV del catálogo.
type Archivo struct {
	Filas  int    `json:"filas"`
	SHA256 string `json:"sha256"`
}

// LeerManifiesto lee dir/catalogos.json.
func LeerManifiesto(dir string) (Manifiesto, error) {
	b, err := os.ReadFile(filepath.Join(dir, "catalogos.json"))
	if err != nil {
		return nil, err
	}
	var m Manifiesto
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("catalogos.json: %w", err)
	}
	return m, nil
}

// Sumas devuelve filas y SHA-256 de un archivo (para el manifiesto).
func Sumas(ruta string) (Archivo, error) {
	b, err := os.ReadFile(ruta)
	if err != nil {
		return Archivo{}, err
	}
	filas, err := leerCSV(b)
	if err != nil {
		return Archivo{}, fmt.Errorf("%s: %w", ruta, err)
	}
	s := sha256.Sum256(b)
	return Archivo{Filas: len(filas) - 1, SHA256: hex.EncodeToString(s[:])}, nil
}

func leerCSV(b []byte) ([][]string, error) {
	if bytes.Contains(b, []byte("\r")) {
		return nil, fmt.Errorf("finales de línea CRLF (deben ser LF)")
	}
	if bytes.HasPrefix(b, []byte("\xef\xbb\xbf")) {
		return nil, fmt.Errorf("con BOM (debe ser UTF-8 sin BOM)")
	}
	r := csv.NewReader(bytes.NewReader(b))
	r.ReuseRecord = false
	filas, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(filas) == 0 {
		return nil, fmt.Errorf("vacío")
	}
	return filas, nil
}

// Verificar revisa dir (contratos/catalogos) contra su manifiesto y las
// reglas de cada catálogo. Devuelve la lista de problemas (vacía = OK).
func Verificar(dir string) []string {
	var p []string
	m, err := LeerManifiesto(dir)
	if err != nil {
		return []string{err.Error()}
	}
	nombres := make([]string, 0, len(m))
	for n := range m {
		nombres = append(nombres, n)
	}
	sort.Strings(nombres)
	for _, n := range nombres {
		c := m[n]
		if c.Publicador == "" || c.Version == "" || c.FechaFuente == "" || len(c.URLs) == 0 {
			p = append(p, n+": faltan publicador, versión, fecha_fuente o urls en el manifiesto")
		}
		if c.ArchivoFuente != "" {
			if got, err := shaArchivo(filepath.Join(dir, n, c.ArchivoFuente)); err != nil {
				p = append(p, fmt.Sprintf("%s: %v", n, err))
			} else if got != c.SHA256Fuente {
				p = append(p, fmt.Sprintf("%s: SHA-256 de la fuente %s ≠ manifiesto", n, c.ArchivoFuente))
			}
		}
		tablas := map[string][][]string{}
		for arch, esperado := range c.Archivos {
			ruta := filepath.Join(dir, n, arch)
			b, err := os.ReadFile(ruta)
			if err != nil {
				p = append(p, fmt.Sprintf("%s/%s: %v", n, arch, err))
				continue
			}
			filas, err := leerCSV(b)
			if err != nil {
				p = append(p, fmt.Sprintf("%s/%s: %v", n, arch, err))
				continue
			}
			s := sha256.Sum256(b)
			if hex.EncodeToString(s[:]) != esperado.SHA256 {
				p = append(p, fmt.Sprintf("%s/%s: SHA-256 ≠ manifiesto (¿cambio sin actualizar catalogos.json?)", n, arch))
			}
			if len(filas)-1 != esperado.Filas {
				p = append(p, fmt.Sprintf("%s/%s: %d filas, el manifiesto dice %d", n, arch, len(filas)-1, esperado.Filas))
			}
			tablas[arch] = filas
		}
		switch n {
		case "ubigeo-inei":
			p = append(p, prefijar(n, verificarUbigeo(tablas))...)
		case "sunat-03":
			p = append(p, prefijar(n, verificarSunat03(tablas))...)
		case "sunat-07":
			p = append(p, prefijar(n, verificarSunat07(tablas))...)
		case "sunat-06":
			p = append(p, prefijar(n, verificarSunat06(tablas))...)
		case "icbper":
			p = append(p, prefijar(n, verificarICBPER(tablas))...)
		default:
			p = append(p, n+": catálogo sin reglas de verificación")
		}
	}
	return p
}

func prefijar(n string, ps []string) []string {
	for i := range ps {
		ps[i] = n + "/" + ps[i]
	}
	return ps
}

func shaArchivo(ruta string) (string, error) {
	b, err := os.ReadFile(ruta)
	if err != nil {
		return "", err
	}
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:]), nil
}

func encabezado(ps *[]string, arch string, filas [][]string, cab ...string) bool {
	if filas == nil {
		*ps = append(*ps, arch+": falta en el manifiesto o no se pudo leer")
		return false
	}
	if fmt.Sprint(filas[0]) != fmt.Sprint(cab) {
		*ps = append(*ps, fmt.Sprintf("%s: encabezado %v, se espera %v", arch, filas[0], cab))
		return false
	}
	return true
}

var (
	reDep  = regexp.MustCompile(`^[0-9]{2}$`)
	reProv = regexp.MustCompile(`^[0-9]{4}$`)
)

func verificarUbigeo(t map[string][][]string) []string {
	var p []string
	d, pr, di := t["departamentos.csv"], t["provincias.csv"], t["distritos.csv"]
	ok := encabezado(&p, "departamentos.csv", d, "codigo", "nombre")
	ok = encabezado(&p, "provincias.csv", pr, "codigo", "departamento", "nombre") && ok
	ok = encabezado(&p, "distritos.csv", di, "ubigeo", "provincia", "nombre") && ok
	if !ok {
		return p
	}
	deps := map[string]bool{}
	for _, f := range d[1:] {
		if !reDep.MatchString(f[0]) || f[1] == "" || deps[f[0]] {
			p = append(p, fmt.Sprintf("departamentos.csv: fila inválida o repetida %v", f))
		}
		deps[f[0]] = true
	}
	provs, conDistritos := map[string]bool{}, map[string]bool{}
	for _, f := range pr[1:] {
		if !reProv.MatchString(f[0]) || f[1] != f[0][:2] || !deps[f[1]] || f[2] == "" || provs[f[0]] {
			p = append(p, fmt.Sprintf("provincias.csv: fila inválida, repetida o sin departamento %v", f))
		}
		provs[f[0]] = true
	}
	vistos := map[string]bool{}
	for _, f := range di[1:] {
		if !reUbigeo.MatchString(f[0]) || f[1] != f[0][:4] || !provs[f[1]] || f[2] == "" || vistos[f[0]] {
			p = append(p, fmt.Sprintf("distritos.csv: fila inválida, repetida o sin provincia %v", f))
		}
		vistos[f[0]] = true
		conDistritos[f[1]] = true
	}
	for k := range provs {
		if !conDistritos[k] {
			p = append(p, "provincias.csv: provincia sin distritos "+k)
		}
	}
	return p
}

var reCodigo06 = regexp.MustCompile(`^[0-9A-Z]$`)

func verificarSunat06(t map[string][][]string) []string {
	var p []string
	f := t["tipos-documento-identidad.csv"]
	if !encabezado(&p, "tipos-documento-identidad.csv", f,
		"codigo", "abreviatura", "descripcion", "longitud_min", "longitud_max", "solo_digitos") {
		return p
	}
	vistos := map[string]bool{}
	for _, r := range f[1:] {
		mal := func(motivo string) {
			p = append(p, fmt.Sprintf("tipos-documento-identidad.csv: %s en %v", motivo, r))
		}
		if !reCodigo06.MatchString(r[0]) || vistos[r[0]] {
			mal("código inválido o repetido")
		}
		vistos[r[0]] = true
		if r[1] == "" || r[2] == "" {
			mal("abreviatura o descripción vacía")
		}
		if r[5] != "true" && r[5] != "false" {
			mal("solo_digitos debe ser true o false")
		}
		lmin, okMin := longitud(r[3])
		lmax, okMax := longitud(r[4])
		if !okMin || !okMax {
			mal("longitud no es entero positivo ni vacía")
		} else if lmin > 0 && lmax > 0 && lmin > lmax {
			mal("longitud_min > longitud_max")
		}
	}
	return p
}

// longitud: "" → (0, true); entero 1..50 → (n, true).
func longitud(s string) (int, bool) {
	if s == "" {
		return 0, true
	}
	n, err := strconv.Atoi(s)
	return n, err == nil && n >= 1 && n <= 50
}
