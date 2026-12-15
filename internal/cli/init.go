package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/nestorPons/stack-approvals/internal/config"
	"github.com/nestorPons/stack-approvals/pkg/store"
)

func runInit(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".", "project directory")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	root, err := filepath.Abs(*dir)
	if err != nil {
		return fail(stderr, "init", err)
	}
	if err := os.MkdirAll(config.StateDir(root), 0o700); err != nil {
		return fail(stderr, "init", err)
	}
	// Ignorar el estado en git: contiene decisiones y payloads de cliente.
	gitignore := filepath.Join(root, ".gitignore")
	if err := appendGitignore(gitignore, config.DirName+"/"); err != nil {
		return fail(stderr, "init", err)
	}
	cfgPath, err := writeDefaultConfig(root)
	if err != nil {
		return fail(stderr, "init", err)
	}
	cfg, err := config.Load(root)
	if err != nil {
		return fail(stderr, "init", err)
	}
	s, err := store.Open(cfg.DBPath(root), false)
	if err != nil {
		return fail(stderr, "init", err)
	}
	version, err := s.SchemaVersion()
	s.Close()
	if err != nil {
		return fail(stderr, "init", err)
	}
	fmt.Fprintf(stdout, "Inicializado %s\n", config.StateDir(root))
	fmt.Fprintf(stdout, "  configuración: %s\n", cfgPath)
	fmt.Fprintf(stdout, "  base de datos: %s\n", cfg.DBPath(root))
	fmt.Fprintf(stdout, "  esquema:       v%d\n", version)
	fmt.Fprintf(stdout, "  aprobador:     %s\n", cfg.Identity.Approver)
	return 0
}

func runDoctor(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".", "project directory")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	root, cfg, s, err := openStore(*dir)
	if err != nil {
		fmt.Fprintf(stderr, "stackapprovals doctor: %v\n", err)
		return 1
	}
	defer s.Close()

	ok := true
	report := func(label string, err error, detail string) {
		if err != nil {
			ok = false
			fmt.Fprintf(stdout, "FALLO  %-22s %v\n", label, err)
			return
		}
		fmt.Fprintf(stdout, "OK     %-22s %s\n", label, detail)
	}

	report("proyecto", nil, root)
	report("configuración", nil, fmt.Sprintf("aprobador=%s db=%s", cfg.Identity.Approver, cfg.Storage.Database))

	version, err := s.SchemaVersion()
	report("esquema", err, fmt.Sprintf("v%d", version))

	count, err := s.VerifyAudit()
	report("cadena de auditoría", err, fmt.Sprintf("%d eventos íntegros", count))

	expired, err := s.ExpireStale(time.Now().UTC())
	report("propuestas vencidas", err, fmt.Sprintf("%d caducadas ahora", expired))

	if st, statErr := os.Stat(cfg.DBPath(root)); statErr != nil {
		report("permisos de la base", statErr, "")
	} else if st.Mode().Perm()&0o077 != 0 {
		report("permisos de la base", fmt.Errorf("accesible por otros usuarios (%s)", st.Mode().Perm()), "")
	} else {
		report("permisos de la base", nil, st.Mode().Perm().String())
	}

	if ok {
		fmt.Fprintln(stdout, "\nTodo correcto.")
		return 0
	}
	fmt.Fprintln(stdout, "\nHay comprobaciones fallidas.")
	return 1
}
