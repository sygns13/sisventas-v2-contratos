// Comando esquemas: validación y compatibilidad de los JSON Schema de eventos, y
// validación de los casos dorados de cálculo.
//
//	go run ./cmd/esquemas validar -dir ../eventos
//	go run ./cmd/esquemas compat  -raiz .. -base master
//	go run ./cmd/esquemas calculo -esquema ../fixtures/esquemas/calculo.v1.schema.json -dir ../fixtures/calculo
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/sygns13/sisventas-v2-contratos/herramientas/esquemas"
)

func main() {
	if len(os.Args) < 2 {
		uso()
	}
	fsFlags := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	var problemas []string

	switch os.Args[1] {
	case "validar":
		dir := fsFlags.String("dir", "eventos", "directorio de esquemas")
		_ = fsFlags.Parse(os.Args[2:])
		problemas = esquemas.Validar(*dir)
	case "calculo":
		esquema := fsFlags.String("esquema", "fixtures/esquemas/calculo.v1.schema.json", "esquema de los casos")
		dir := fsFlags.String("dir", "fixtures/calculo", "directorio de casos")
		_ = fsFlags.Parse(os.Args[2:])
		problemas = esquemas.ValidarCalculo(*esquema, *dir)
	case "compat":
		raiz := fsFlags.String("raiz", ".", "raíz del repo git")
		base := fsFlags.String("base", "master", "referencia git contra la que se compara")
		dir := fsFlags.String("dir", "eventos", "directorio de esquemas, relativo a la raíz")
		_ = fsFlags.Parse(os.Args[2:])
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		var err error
		problemas, err = esquemas.CompatConGit(ctx, *raiz, *base, *dir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(2)
		}
	default:
		uso()
	}

	for _, p := range problemas {
		fmt.Fprintln(os.Stderr, "✗", p)
	}
	if len(problemas) > 0 {
		fmt.Fprintf(os.Stderr, "%d problema(s)\n", len(problemas))
		os.Exit(1)
	}
	fmt.Println("OK")
}

func uso() {
	fmt.Fprintln(os.Stderr, "uso: esquemas validar [-dir eventos] | compat [-raiz .] [-base master] [-dir eventos] | calculo [-esquema …] [-dir fixtures/calculo]")
	os.Exit(2)
}
