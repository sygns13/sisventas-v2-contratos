// Comando supergrafo: convenciones de los SDL y compatibilidad del supergrafo.
//
//	go run ./cmd/supergrafo convenciones -dir ../graphql
//	go run ./cmd/supergrafo compat -raiz .. -base master -wgc 'npx …' -inspector 'npx …'
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sygns13/sisventas-v2-contratos/herramientas/supergrafo"
)

func main() {
	if len(os.Args) < 2 {
		uso()
	}
	opciones := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	switch os.Args[1] {
	case "convenciones":
		dir := opciones.String("dir", "graphql", "directorio de los SDL")
		_ = opciones.Parse(os.Args[2:])
		problemas := supergrafo.Convenciones(*dir)
		for _, p := range problemas {
			fmt.Fprintln(os.Stderr, "✗", p)
		}
		if len(problemas) > 0 {
			fmt.Fprintf(os.Stderr, "%d problema(s)\n", len(problemas))
			os.Exit(1)
		}
		fmt.Println("OK")
	case "compat":
		raiz := opciones.String("raiz", ".", "raíz del repo git")
		base := opciones.String("base", "master", "referencia si aún no hay una versión publicada (tag vX.Y.Z)")
		excluir := opciones.String("excluir", "", "tag que se está publicando: no sirve de base")
		wgc := opciones.String("wgc", "", "comando wgc")
		inspector := opciones.String("inspector", "", "comando graphql-inspector")
		_ = opciones.Parse(os.Args[2:])
		h := supergrafo.Herramientas{WGC: strings.Fields(*wgc), Inspector: strings.Fields(*inspector)}
		if len(h.WGC) == 0 || len(h.Inspector) == 0 {
			uso()
		}
		compat(h, *raiz, *base, *excluir)
	default:
		uso()
	}
}

func compat(h supergrafo.Herramientas, raiz, base, excluir string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	tag, err := supergrafo.UltimaVersion(ctx, raiz, excluir)
	if err != nil {
		fallar(err)
	}
	if tag != "" {
		base = tag
	}
	fmt.Println("supergrafo contra", base)
	informe, compatible, err := h.CompatConGit(ctx, raiz, base, filepath.Join(raiz, "gen", "compat"))
	if err != nil {
		fallar(err)
	}
	fmt.Println(informe)
	if !compatible {
		fmt.Fprintln(os.Stderr, "✗ cambio incompatible: marcar @deprecated, publicar una versión y quitarlo en la siguiente (H-GQL-01)")
		os.Exit(1)
	}
}

func fallar(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(2)
}

func uso() {
	fmt.Fprintln(os.Stderr, "uso: supergrafo convenciones [-dir graphql] | compat [-raiz .] [-base master] [-excluir vX.Y.Z] -wgc <comando> -inspector <comando>")
	os.Exit(2)
}
