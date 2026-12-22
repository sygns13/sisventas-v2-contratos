// Comando catalogos: conversión y verificación de contratos/catalogos/
// (03-organizacion ORG-R7, P-ORG-04).
//
//	go run ./cmd/catalogos ubigeo -xlsx "../catalogos/ubigeo-inei/fuente/UBIGEO 2022_1891 distritos.xlsx" -out ../catalogos/ubigeo-inei
//	go run ./cmd/catalogos unidades -xls ../catalogos/sunat-03/fuente/rec20_Rev13e_2017.xls -out ../catalogos/sunat-03
//	go run ./cmd/catalogos sumas -dir ../catalogos/ubigeo-inei      # filas y SHA-256 para catalogos.json
//	go run ./cmd/catalogos verificar -dir ../catalogos
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/sygns13/sisventas-v2-contratos/herramientas/catalogos"
)

func main() {
	if len(os.Args) < 2 {
		uso()
	}
	fl := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	switch os.Args[1] {
	case "ubigeo":
		xlsx := fl.String("xlsx", "", "archivo .xlsx del INEI (hoja UBIGEO)")
		out := fl.String("out", "", "directorio de salida de los CSV")
		_ = fl.Parse(os.Args[2:])
		if *xlsx == "" || *out == "" {
			uso()
		}
		filas, err := catalogos.LeerPrimeraHoja(*xlsx)
		salir(err)
		u, err := catalogos.UbigeoDesdeINEI(filas)
		salir(err)
		salir(u.Escribir(*out))
		fmt.Printf("OK: %d departamentos, %d provincias, %d distritos en %s\n",
			len(u.Departamentos), len(u.Provincias), len(u.Distritos), *out)
	case "unidades":
		xls := fl.String("xls", "", "archivo .xls de la Rec. 20 de UN/ECE")
		out := fl.String("out", "", "directorio de salida del CSV")
		_ = fl.Parse(os.Args[2:])
		if *xls == "" || *out == "" {
			uso()
		}
		n, err := catalogos.EscribirUnidades(*xls, *out)
		salir(err)
		fmt.Printf("OK: %d unidades en %s\n", n, *out)
	case "sumas":
		dir := fl.String("dir", "", "directorio de un catálogo")
		_ = fl.Parse(os.Args[2:])
		archivos, err := filepath.Glob(filepath.Join(*dir, "*.csv"))
		salir(err)
		sort.Strings(archivos)
		for _, a := range archivos {
			s, err := catalogos.Sumas(a)
			salir(err)
			fmt.Printf("%s\tfilas=%d\tsha256=%s\n", filepath.Base(a), s.Filas, s.SHA256)
		}
	case "verificar":
		dir := fl.String("dir", "../catalogos", "directorio catalogos/")
		_ = fl.Parse(os.Args[2:])
		ps := catalogos.Verificar(*dir)
		for _, p := range ps {
			fmt.Fprintln(os.Stderr, "✗", p)
		}
		if len(ps) > 0 {
			fmt.Fprintf(os.Stderr, "%d problema(s)\n", len(ps))
			os.Exit(1)
		}
		fmt.Println("OK")
	default:
		uso()
	}
}

func salir(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(2)
	}
}

func uso() {
	fmt.Fprintln(os.Stderr, "uso: catalogos ubigeo -xlsx <archivo> -out <dir> | unidades -xls <archivo> -out <dir> | sumas -dir <dir> | verificar [-dir ../catalogos]")
	os.Exit(2)
}
