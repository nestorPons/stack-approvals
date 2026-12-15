package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/nestorPons/stack-approvals/internal/config"
	"github.com/nestorPons/stack-approvals/pkg/store"
)

// openStore resuelve el proyecto, carga la configuración y abre la base.
func openStore(dir string) (string, config.Config, *store.Store, error) {
	root, err := config.FindRoot(dir)
	if err != nil {
		return "", config.Config{}, nil, err
	}
	cfg, err := config.Load(root)
	if err != nil {
		return "", config.Config{}, nil, err
	}
	s, err := store.Open(cfg.DBPath(root), cfg.Audit.VerifyOnStart)
	if err != nil {
		return "", config.Config{}, nil, err
	}
	return root, cfg, s, nil
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func writeDefaultConfig(root string) (string, error) {
	path := filepath.Join(root, config.FileConfig)
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	b, err := yaml.Marshal(config.Default())
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

func fail(stderr io.Writer, cmd string, err error) int {
	fmt.Fprintf(stderr, "stackapprovals %s: %v\n", cmd, err)
	return 1
}

// appendGitignore añade una entrada una sola vez, creando el archivo si no
// existe. No reescribe entradas previas.
func appendGitignore(path, entry string) error {
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(line) == entry {
			return nil
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	prefix := ""
	if len(b) > 0 && !strings.HasSuffix(string(b), "\n") {
		prefix = "\n"
	}
	_, err = io.WriteString(f, prefix+entry+"\n")
	return err
}
