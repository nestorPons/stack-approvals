package cli

import (
	"flag"
	"fmt"
	"io"
	"time"
)

func runAudit(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("audit", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".", "project directory")
	verify := fs.Bool("verify", false, "recompute the hash chain")
	limit := fs.Int("limit", 200, "max events")
	asJSON := fs.Bool("json", false, "machine readable output")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	_, _, s, err := openStore(*dir)
	if err != nil {
		return fail(stderr, "audit", err)
	}
	defer s.Close()

	if *verify {
		count, err := s.VerifyAudit()
		if err != nil {
			return fail(stderr, "audit", err)
		}
		fmt.Fprintf(stdout, "Cadena íntegra: %d eventos verificados.\n", count)
		return 0
	}

	events, err := s.AuditEvents(*limit)
	if err != nil {
		return fail(stderr, "audit", err)
	}
	if *asJSON {
		writeJSON(stdout, events)
		return 0
	}
	if len(events) == 0 {
		fmt.Fprintln(stdout, "Sin eventos.")
		return 0
	}
	for _, ev := range events {
		fmt.Fprintf(stdout, "%6d  %s  %-22s %-12s %s\n",
			ev.Seq, ev.At.Format(time.RFC3339), ev.Kind, ev.Actor, short(ev.ProposalID))
	}
	return 0
}

func short(id string) string {
	if len(id) > 18 {
		return id[:18]
	}
	return id
}
