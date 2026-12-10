package esquemas

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// CompatConGit compara cada *.schema.json de dir en la referencia git base
// (p. ej. "master") con su versión en el árbol de trabajo de raiz.
// Un esquema publicado que desaparece también es incompatible: un vN se
// retira solo cuando migraron todos los consumidores (ADR-015 §6).
func CompatConGit(ctx context.Context, raiz, base, dir string) ([]string, error) {
	lista, err := git(ctx, raiz, "ls-tree", "-r", "--name-only", base, "--", dir)
	if err != nil {
		return nil, err
	}
	var problemas []string
	for ruta := range strings.SplitSeq(strings.TrimSpace(lista), "\n") {
		if !strings.HasSuffix(ruta, ".schema.json") {
			continue
		}
		contenidoBase, err := git(ctx, raiz, "show", base+":"+ruta)
		if err != nil {
			return nil, err
		}
		contenidoActual, err := os.ReadFile(filepath.Join(raiz, filepath.FromSlash(ruta)))
		if os.IsNotExist(err) {
			problemas = append(problemas, ruta+": esquema publicado eliminado")
			continue
		} else if err != nil {
			return nil, err
		}
		var b, a any
		if err := json.Unmarshal([]byte(contenidoBase), &b); err != nil {
			return nil, fmt.Errorf("%s@%s: %w", ruta, base, err)
		}
		if err := json.Unmarshal(contenidoActual, &a); err != nil {
			return nil, fmt.Errorf("%s: %w", ruta, err)
		}
		for _, p := range Comparar(b, a) {
			problemas = append(problemas, ruta+"#"+p)
		}
	}
	return problemas, nil
}

func git(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(errb.String()))
	}
	return out.String(), nil
}
