package main

import (
	"os"

	"github.com/nestorPons/stack-approvals/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
