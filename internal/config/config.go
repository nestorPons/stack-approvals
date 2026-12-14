package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	DirName    = ".stackapprovals"
	FileConfig = "config.yaml"
	FileDB     = "approvals.db"
)

// Duration admite valores YAML como "30m" o "24h".
type Duration time.Duration

// D devuelve la duración estándar.
func (d Duration) D() time.Duration { return time.Duration(d) }

// UnmarshalYAML parsea una duración humana ("30m", "24h", "2h30m").
func (d *Duration) UnmarshalYAML(node *yaml.Node) error {
	var s string
	if err := node.Decode(&s); err != nil {
		return err
	}
	parsed, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("config: invalid duration %q: %w", s, err)
	}
	*d = Duration(parsed)
	return nil
}

// MarshalYAML serializa como cadena ("30m0s").
func (d Duration) MarshalYAML() (any, error) { return time.Duration(d).String(), nil }

// Config es la configuración local del servicio de aprobaciones.
type Config struct {
	Version   int       `yaml:"version"`
	Identity  Identity  `yaml:"identity"`
	Storage   Storage   `yaml:"storage"`
	Proposals Proposals `yaml:"proposals"`
	HTTP      HTTP      `yaml:"http"`
	MCP       MCP       `yaml:"mcp"`
	Audit     Audit     `yaml:"audit"`
}

type Identity struct {
	// Approver es la identidad por defecto para decisiones tomadas desde CLI.
	Approver string `yaml:"approver"`
	// Agents son las identidades autorizadas a crear propuestas.
	Agents []string `yaml:"agents"`
}

type Storage struct {
	Database string `yaml:"database"`
}

type Proposals struct {
	// DefaultTTL es la caducidad aplicada si el agente no indica otra.
	DefaultTTL Duration `yaml:"default_ttl"`
	// MaxTTL acota cualquier caducidad solicitada.
	MaxTTL Duration `yaml:"max_ttl"`
	// MaxPayloadBytes acota el tamaño del payload.
	MaxPayloadBytes int `yaml:"max_payload_bytes"`
}

type HTTP struct {
	// Bind se usa en F2. Por defecto nunca sale de loopback.
	Bind string `yaml:"bind"`
}

type MCP struct {
	Transport string `yaml:"transport"`
}

type Audit struct {
	// VerifyOnStart comprueba la cadena al abrir la base.
	VerifyOnStart bool `yaml:"verify_on_start"`
}

// Default devuelve una configuración segura y utilizable sin tocar nada.
func Default() Config {
	user := os.Getenv("USER")
	if user == "" {
		user = "local"
	}
	return Config{
		Version: 1,
		Identity: Identity{
			Approver: user,
			Agents:   []string{"manual", "opencode"},
		},
		Storage: Storage{Database: FileDB},
		Proposals: Proposals{
			DefaultTTL:      Duration(30 * time.Minute),
			MaxTTL:          Duration(24 * time.Hour),
			MaxPayloadBytes: 64 << 10,
		},
		HTTP:  HTTP{Bind: "127.0.0.1:8788"},
		MCP:   MCP{Transport: "stdio"},
		Audit: Audit{VerifyOnStart: true},
	}
}

// Load lee config.yaml del directorio raíz. Si no existe, devuelve Default.
func Load(root string) (Config, error) {
	cfg := Default()
	path := filepath.Join(root, FileConfig)
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		return cfg, fmt.Errorf("config: %w", err)
	}
	if err := cfg.normalize(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func (c *Config) normalize() error {
	if c.Version == 0 {
		c.Version = 1
	}
	if c.Version != 1 {
		return fmt.Errorf("config: unsupported version %d", c.Version)
	}
	if strings.TrimSpace(c.Identity.Approver) == "" {
		c.Identity.Approver = Default().Identity.Approver
	}
	if strings.TrimSpace(c.Storage.Database) == "" {
		c.Storage.Database = FileDB
	}
	if filepath.IsAbs(c.Storage.Database) || strings.Contains(c.Storage.Database, "..") {
		return fmt.Errorf("config: database must be a relative file name inside %s", DirName)
	}
	if c.Proposals.DefaultTTL <= 0 {
		c.Proposals.DefaultTTL = Duration(30 * time.Minute)
	}
	if c.Proposals.MaxTTL <= 0 {
		c.Proposals.MaxTTL = Duration(24 * time.Hour)
	}
	if c.Proposals.MaxTTL < c.Proposals.DefaultTTL {
		c.Proposals.MaxTTL = c.Proposals.DefaultTTL
	}
	if c.Proposals.MaxPayloadBytes <= 0 {
		c.Proposals.MaxPayloadBytes = 64 << 10
	}
	if c.Proposals.MaxPayloadBytes > 1<<20 {
		c.Proposals.MaxPayloadBytes = 1 << 20
	}
	if strings.TrimSpace(c.HTTP.Bind) == "" {
		c.HTTP.Bind = "127.0.0.1:8788"
	}
	if c.MCP.Transport == "" {
		c.MCP.Transport = "stdio"
	}
	return nil
}

// StateDir es el directorio de estado oculto del proyecto.
func StateDir(root string) string { return filepath.Join(root, DirName) }

// DBPath resuelve la ruta absoluta de la base de datos.
func (c Config) DBPath(root string) string {
	return filepath.Join(StateDir(root), c.Storage.Database)
}

// FindRoot sube desde dir hasta encontrar un directorio que contenga
// .stackapprovals. Devuelve el directorio del proyecto.
func FindRoot(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		if st, err := os.Stat(filepath.Join(abs, DirName)); err == nil && st.IsDir() {
			return abs, nil
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			return "", fmt.Errorf("config: no %s found from %s", DirName, dir)
		}
		abs = parent
	}
}
