package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/nestorPons/stack-approvals/pkg/model"
)

func runPropose(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("propose", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".", "project directory")
	action := fs.String("action", "", "action key, e.g. erp.invoice.create")
	summary := fs.String("summary", "", "human readable summary")
	target := fs.String("target", "", "target system/entity")
	payloadFile := fs.String("payload", "", "JSON payload file")
	payloadJSON := fs.String("payload-json", "", "inline JSON payload")
	preview := fs.String("preview", "", "what the human will see (diff, fields, body)")
	risk := fs.String("risk", "medium", "low|medium|high|critical")
	cost := fs.Int64("cost", 0, "estimated cost in cents")
	ttl := fs.Duration("ttl", 0, "time to live (default from config)")
	agent := fs.String("agent", "manual", "agent identity")
	runID := fs.String("run", "", "agent run id")
	meta := fs.String("meta", "", "metadata JSON")
	asJSON := fs.Bool("json", false, "machine readable output")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	_, cfg, s, err := openStore(*dir)
	if err != nil {
		return fail(stderr, "propose", err)
	}
	defer s.Close()

	raw, err := readPayload(*payloadFile, *payloadJSON)
	if err != nil {
		return fail(stderr, "propose", err)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		return fail(stderr, "propose", fmt.Errorf("payload is not valid JSON: %w", err))
	}
	payload := compact.String()
	if len(payload) > cfg.Proposals.MaxPayloadBytes {
		return fail(stderr, "propose", fmt.Errorf("payload exceeds %d bytes", cfg.Proposals.MaxPayloadBytes))
	}
	if !json.Valid([]byte(defaultMeta(*meta))) {
		return fail(stderr, "propose", errors.New("--meta is not valid JSON"))
	}

	d := cfg.Proposals.DefaultTTL.D()
	if *ttl > 0 {
		d = *ttl
	}
	if d > cfg.Proposals.MaxTTL.D() {
		d = cfg.Proposals.MaxTTL.D()
	}
	now := time.Now().UTC()
	p := model.Proposal{
		ID:           model.NewID(now),
		CreatedAt:    now,
		ExpiresAt:    now.Add(d),
		Agent:        *agent,
		RunID:        *runID,
		Action:       *action,
		Target:       *target,
		Summary:      *summary,
		PayloadJSON:  payload,
		PayloadHash:  model.HashBytes([]byte(payload)),
		Preview:      *preview,
		Risk:         model.Risk(*risk),
		CostCents:    *cost,
		Status:       model.StatusPending,
		MetadataJSON: defaultMeta(*meta),
	}
	if err := s.CreateProposal(p); err != nil {
		return fail(stderr, "propose", err)
	}

	if *asJSON {
		writeJSON(stdout, p)
		return 0
	}
	fmt.Fprintf(stdout, "Propuesta creada\n")
	fmt.Fprintf(stdout, "  id:       %s\n", p.ID)
	fmt.Fprintf(stdout, "  acción:   %s\n", p.Action)
	fmt.Fprintf(stdout, "  riesgo:   %s\n", p.Risk)
	fmt.Fprintf(stdout, "  caduca:   %s\n", p.ExpiresAt.Format(time.RFC3339))
	fmt.Fprintf(stdout, "  payload:  %s\n", p.PayloadHash[:16])
	fmt.Fprintf(stdout, "\nPendiente de aprobación: stackapprovals approve %s\n", p.ID)
	return 0
}

func runList(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".", "project directory")
	status := fs.String("status", "", "filter by status")
	limit := fs.Int("limit", 50, "max results")
	asJSON := fs.Bool("json", false, "machine readable output")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	_, _, s, err := openStore(*dir)
	if err != nil {
		return fail(stderr, "list", err)
	}
	defer s.Close()
	if _, err := s.ExpireStale(time.Now().UTC()); err != nil {
		return fail(stderr, "list", err)
	}
	items, err := s.ListProposals(model.Status(*status), *limit)
	if err != nil {
		return fail(stderr, "list", err)
	}
	if *asJSON {
		writeJSON(stdout, items)
		return 0
	}
	if len(items) == 0 {
		fmt.Fprintln(stdout, "Sin propuestas.")
		return 0
	}
	fmt.Fprintf(stdout, "%-26s %-10s %-12s %-8s %s\n", "ID", "ESTADO", "ACCIÓN", "RIESGO", "RESUMEN")
	for _, p := range items {
		fmt.Fprintf(stdout, "%-26s %-10s %-12s %-8s %s\n",
			p.ID, p.Status, truncate(p.Action, 12), p.Risk, truncate(p.Summary, 60))
	}
	return 0
}

func runShow(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("show", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".", "project directory")
	asJSON := fs.Bool("json", false, "machine readable output")
	if err := fs.Parse(reorder(args, map[string]bool{"dir": true})); err != nil {
		return 2
	}
	id := fs.Arg(0)
	if id == "" {
		fmt.Fprintln(stderr, "stackapprovals show: missing proposal id")
		return 2
	}
	_, _, s, err := openStore(*dir)
	if err != nil {
		return fail(stderr, "show", err)
	}
	defer s.Close()
	p, err := s.GetProposal(id)
	if err != nil {
		return fail(stderr, "show", err)
	}
	if *asJSON {
		writeJSON(stdout, p)
		return 0
	}
	fmt.Fprintf(stdout, "ID          %s\n", p.ID)
	fmt.Fprintf(stdout, "Estado      %s\n", p.Status)
	fmt.Fprintf(stdout, "Acción      %s\n", p.Action)
	if p.Target != "" {
		fmt.Fprintf(stdout, "Destino     %s\n", p.Target)
	}
	fmt.Fprintf(stdout, "Agente      %s\n", p.Agent)
	if p.RunID != "" {
		fmt.Fprintf(stdout, "Run         %s\n", p.RunID)
	}
	fmt.Fprintf(stdout, "Riesgo      %s\n", p.Risk)
	fmt.Fprintf(stdout, "Coste       %d céntimos\n", p.CostCents)
	fmt.Fprintf(stdout, "Creada      %s\n", p.CreatedAt.Format(time.RFC3339))
	fmt.Fprintf(stdout, "Caduca      %s\n", p.ExpiresAt.Format(time.RFC3339))
	fmt.Fprintf(stdout, "\nResumen\n  %s\n", p.Summary)
	if p.Preview != "" {
		fmt.Fprintf(stdout, "\nVista previa\n%s\n", indent(p.Preview, "  "))
	}
	fmt.Fprintf(stdout, "\nPayload (%s)\n%s\n", p.PayloadHash[:16], indent(p.PayloadJSON, "  "))
	return 0
}

func runDecide(args []string, stdout, stderr io.Writer, decision string) int {
	cmd := decision
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".", "project directory")
	note := fs.String("note", "", "decision note")
	approver := fs.String("approver", "", "approver identity (default from config)")
	asJSON := fs.Bool("json", false, "machine readable output")
	if err := fs.Parse(reorder(args, map[string]bool{"dir": true, "note": true, "approver": true})); err != nil {
		return 2
	}
	id := fs.Arg(0)
	if id == "" {
		fmt.Fprintf(stderr, "stackapprovals %s: missing proposal id\n", cmd)
		return 2
	}
	_, cfg, s, err := openStore(*dir)
	if err != nil {
		return fail(stderr, cmd, err)
	}
	defer s.Close()
	who := *approver
	if who == "" {
		who = cfg.Identity.Approver
	}
	p, err := s.Decide(id, who, decision, *note, "cli")
	if err != nil {
		return fail(stderr, cmd, err)
	}
	if *asJSON {
		writeJSON(stdout, p)
		return 0
	}
	fmt.Fprintf(stdout, "Propuesta %s: %s por %s\n", p.ID, p.Status, who)
	if decision == "approve" {
		fmt.Fprintf(stdout, "Token de ejecución: stackapprovals token %s\n", p.ID)
	}
	return 0
}

func runToken(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("token", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".", "project directory")
	ttl := fs.Duration("ttl", 30*time.Minute, "token lifetime")
	rotate := fs.Bool("rotate", false, "replace a previously issued token")
	if err := fs.Parse(reorder(args, map[string]bool{"dir": true, "ttl": true})); err != nil {
		return 2
	}
	id := fs.Arg(0)
	if id == "" {
		fmt.Fprintln(stderr, "stackapprovals token: missing proposal id")
		return 2
	}
	_, _, s, err := openStore(*dir)
	if err != nil {
		return fail(stderr, "token", err)
	}
	defer s.Close()
	secret, tok, err := s.IssueToken(id, *ttl, *rotate)
	if err != nil {
		return fail(stderr, "token", err)
	}
	fmt.Fprintf(stdout, "%s\n", secret)
	fmt.Fprintf(stderr, "Token de un solo uso. Caduca %s. Se muestra una única vez.\n",
		tok.ExpiresAt.Format(time.RFC3339))
	return 0
}

func runConsume(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("consume", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", ".", "project directory")
	outcome := fs.String("outcome", "ok", "ok|error")
	detail := fs.String("detail", "", "free-form execution detail")
	if err := fs.Parse(reorder(args, map[string]bool{"dir": true, "outcome": true, "detail": true})); err != nil {
		return 2
	}
	secret := fs.Arg(0)
	if secret == "" {
		fmt.Fprintln(stderr, "stackapprovals consume: missing token")
		return 2
	}
	_, _, s, err := openStore(*dir)
	if err != nil {
		return fail(stderr, "consume", err)
	}
	defer s.Close()
	if err := s.ConsumeToken(secret, *outcome, *detail); err != nil {
		return fail(stderr, "consume", err)
	}
	fmt.Fprintf(stdout, "Ejecución registrada (%s).\n", *outcome)
	return 0
}

// ---------------------------------------------------------------- helpers

func readPayload(file, inline string) ([]byte, error) {
	if file != "" && inline != "" {
		return nil, errors.New("use --payload or --payload-json, not both")
	}
	if inline != "" {
		return []byte(inline), nil
	}
	if file == "" {
		return nil, errors.New("missing --payload or --payload-json")
	}
	if file == "-" {
		return io.ReadAll(os.Stdin)
	}
	return os.ReadFile(file)
}

func defaultMeta(s string) string {
	if strings.TrimSpace(s) == "" {
		return "{}"
	}
	return s
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func indent(s, prefix string) string {
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = prefix + lines[i]
	}
	return strings.Join(lines, "\n")
}

// reorder mueve los flags con valor al principio para permitir
// "stackapprovals show <id> --json". Acepta también la forma "--flag=valor".
func reorder(args []string, withValue map[string]bool) []string {
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") || a == "-" {
			positional = append(positional, a)
			continue
		}
		name := strings.TrimLeft(strings.SplitN(a, "=", 2)[0], "-")
		flags = append(flags, a)
		if withValue[name] && !strings.Contains(a, "=") && i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	return append(flags, positional...)
}
