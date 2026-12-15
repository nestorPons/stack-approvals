package cli

import (
	"fmt"
	"io"
)

// Version se inyecta en compilación con -ldflags "-X github.com/nestorPons/stack-approvals/internal/cli.Version=…".
var Version = "0.1.0-dev"

const usage = `stackapprovals — capa de aprobación humana para agentes

Uso:
  stackapprovals init [--dir .]           crea .stackapprovals y la base
  stackapprovals doctor [--dir .]         comprueba configuración, base y auditoría
  stackapprovals propose [opciones]       registra una propuesta de acción
  stackapprovals list [--status …]        lista propuestas
  stackapprovals show <id>                detalle de una propuesta
  stackapprovals approve <id>             aprueba una propuesta pendiente
  stackapprovals reject <id>              rechaza una propuesta pendiente
  stackapprovals token <id>               emite el token de ejecución (uso único)
  stackapprovals consume <token>          registra la ejecución de un token
  stackapprovals audit [--verify]         muestra o verifica la cadena de auditoría
  stackapprovals version                  versión del binario

Un agente nunca ejecuta una acción: propone. La persona decide. El token liga
la decisión al hash exacto del payload aprobado y solo se puede usar una vez.
`

// Run despacha los subcomandos y devuelve el código de salida.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "init":
		return runInit(args[1:], stdout, stderr)
	case "doctor":
		return runDoctor(args[1:], stdout, stderr)
	case "propose":
		return runPropose(args[1:], stdout, stderr)
	case "list":
		return runList(args[1:], stdout, stderr)
	case "show":
		return runShow(args[1:], stdout, stderr)
	case "approve":
		return runDecide(args[1:], stdout, stderr, "approve")
	case "reject":
		return runDecide(args[1:], stdout, stderr, "reject")
	case "token":
		return runToken(args[1:], stdout, stderr)
	case "consume":
		return runConsume(args[1:], stdout, stderr)
	case "audit":
		return runAudit(args[1:], stdout, stderr)
	case "version", "--version", "-v":
		fmt.Fprintf(stdout, "stackapprovals %s\n", Version)
		return 0
	case "help", "--help", "-h":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "stackapprovals: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}
