package supergrafo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Herramientas son los comandos externos, con la versión fijada en Taskfile.yml.
type Herramientas struct {
	WGC       []string // wgc (composición offline)
	Inspector []string // graphql-inspector (diff)
}

var version = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

// UltimaVersion devuelve la mayor versión publicada (tag vX.Y.Z) en la
// historia de HEAD, o "" si no hay. excluir descarta la que se está publicando.
func UltimaVersion(ctx context.Context, raiz, excluir string) (string, error) {
	lista, err := git(ctx, raiz, "tag", "--list", "v*", "--merged", "HEAD", "--sort=-v:refname")
	if err != nil {
		return "", err
	}
	for tag := range strings.FieldsSeq(string(lista)) {
		if tag != excluir && version.MatchString(tag) {
			return tag, nil
		}
	}
	return "", nil
}

// CompatConGit compara el supergrafo de raiz/graphql con el de la referencia
// base. trabajo recibe los archivos intermedios. Devuelve el informe del diff y
// si es compatible; el error indica que no se pudo comparar.
func (h Herramientas) CompatConGit(ctx context.Context, raiz, base, trabajo string) (string, bool, error) {
	lista, err := git(ctx, raiz, "ls-tree", "--name-only", base, "--", "graphql/")
	if err != nil {
		return "", false, err
	}
	rutas := strings.Fields(string(lista))
	if len(rutas) == 0 {
		return base + " no tiene graphql/: se omite la comparación", true, nil
	}
	dirBase := filepath.Join(trabajo, "base")
	if err := os.RemoveAll(dirBase); err != nil {
		return "", false, err
	}
	if err := os.MkdirAll(dirBase, 0o755); err != nil {
		return "", false, err
	}
	for _, ruta := range rutas {
		contenido, err := git(ctx, raiz, "show", base+":"+ruta)
		if err != nil {
			return "", false, err
		}
		if err := os.WriteFile(filepath.Join(dirBase, path.Base(ruta)), contenido, 0o644); err != nil {
			return "", false, err
		}
	}
	return h.Compat(ctx, dirBase, filepath.Join(raiz, "graphql"), trabajo)
}

// Compat compone los dos directorios y compara el esquema que ve el cliente.
func (h Herramientas) Compat(ctx context.Context, dirBase, dirActual, trabajo string) (string, bool, error) {
	esquemaBase := filepath.Join(trabajo, "base.graphql")
	esquemaActual := filepath.Join(trabajo, "actual.graphql")
	errBase := make(chan error, 1)
	go func() { errBase <- h.componerEsquema(ctx, dirBase, esquemaBase) }()
	errActual := h.componerEsquema(ctx, dirActual, esquemaActual)
	if err := <-errBase; err != nil {
		return "", false, fmt.Errorf("base: %w", err)
	}
	if errActual != nil {
		return "", false, errActual
	}
	// Quitar un campo pasa solo si la base ya lo tenía @deprecated (H-GQL-01).
	// --rule va al final: acepta varios valores y se llevaría las rutas.
	salida, err := ejecutar(ctx, h.Inspector, "diff", esquemaBase, esquemaActual, "--rule", "suppressRemovalOfDeprecatedField")
	if err == nil {
		return salida, true, nil
	}
	if strings.Contains(salida, "breaking change") {
		return salida, false, nil
	}
	return "", false, err
}

// componerEsquema compone dir/compose.yaml y escribe en salida el esquema del cliente.
func (h Herramientas) componerEsquema(ctx context.Context, dir, salida string) error {
	config := salida + ".json"
	if _, err := ejecutar(ctx, h.WGC, "router", "compose", "-i", filepath.Join(dir, archivoCompose), "-o", config); err != nil {
		return fmt.Errorf("composición: %w", err)
	}
	b, err := os.ReadFile(config)
	if err != nil {
		return err
	}
	var supergrafo struct {
		EngineConfig struct {
			GraphqlSchema string `json:"graphqlSchema"`
		} `json:"engineConfig"`
	}
	if err := json.Unmarshal(b, &supergrafo); err != nil {
		return fmt.Errorf("%s: %w", config, err)
	}
	if supergrafo.EngineConfig.GraphqlSchema == "" {
		return fmt.Errorf("%s: sin engineConfig.graphqlSchema", config)
	}
	return os.WriteFile(salida, []byte(supergrafo.EngineConfig.GraphqlSchema), 0o644)
}

func ejecutar(ctx context.Context, comando []string, args ...string) (string, error) {
	args = append(append([]string{}, comando[1:]...), args...)
	cmd := exec.CommandContext(ctx, comando[0], args...)
	cmd.Env = append(os.Environ(), "DISABLE_UPDATE_CHECK=true", "COSMO_TELEMETRY_DISABLED=true", "NO_COLOR=1")
	b, err := cmd.CombinedOutput()
	if err != nil {
		return string(b), fmt.Errorf("%s: %w\n%s", strings.Join(comando, " "), err, b)
	}
	return string(b), nil
}

func git(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	var errb bytes.Buffer
	cmd.Stderr = &errb
	b, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(errb.String()))
	}
	return b, nil
}
