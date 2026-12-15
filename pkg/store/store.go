package store

import (
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/nestorPons/stack-approvals/pkg/model"
)

//go:embed schema/*.sql
var schemaFS embed.FS

const timeFormat = time.RFC3339Nano

// Store encapsula la base SQLite local. Un único proceso escribe; SQLite en
// modo WAL permite lecturas concurrentes.
type Store struct {
	db *sql.DB
}

// Open abre (y crea si hace falta) la base de datos, aplica migraciones y
// comprueba la cadena de auditoría si así se indica.
func Open(path string, verifyAudit bool) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	dsn := "file:" + path +
		"?_pragma=busy_timeout(5000)" +
		"&_pragma=journal_mode(WAL)" +
		"&_pragma=foreign_keys(ON)" +
		"&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // escritor único; evita SQLITE_BUSY
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	// La base contiene payloads y decisiones: solo el propietario.
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.Chmod(path+suffix, 0o600); err != nil && !os.IsNotExist(err) {
			db.Close()
			return nil, err
		}
	}
	if verifyAudit {
		if _, err := s.VerifyAudit(); err != nil {
			db.Close()
			return nil, err
		}
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		applied_at TEXT NOT NULL
	)`); err != nil {
		return err
	}
	entries, err := schemaFS.ReadDir("schema")
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		var version int
		if _, err := fmt.Sscanf(name, "%d_", &version); err != nil {
			return fmt.Errorf("store: bad migration name %q", name)
		}
		var exists int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, version).Scan(&exists); err != nil {
			return err
		}
		if exists > 0 {
			continue
		}
		b, err := schemaFS.ReadFile("schema/" + name)
		if err != nil {
			return err
		}
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(string(b)); err != nil {
			tx.Rollback()
			return fmt.Errorf("store: migration %s: %w", name, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`,
			version, time.Now().UTC().Format(timeFormat)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// SchemaVersion devuelve la última versión aplicada.
func (s *Store) SchemaVersion() (int, error) {
	var v sql.NullInt64
	err := s.db.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&v)
	return int(v.Int64), err
}

// ---------------------------------------------------------------- propuestas

// CreateProposal persiste una propuesta y registra el evento de auditoría en
// la misma transacción.
func (s *Store) CreateProposal(p model.Proposal) error {
	if err := p.Validate(); err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.Exec(`INSERT INTO proposals (
		id, created_at, expires_at, agent, run_id, action, target, summary,
		payload_json, payload_hash, preview, risk, cost_cents, status, metadata_json
	) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		p.ID, p.CreatedAt.UTC().Format(timeFormat), p.ExpiresAt.UTC().Format(timeFormat),
		p.Agent, p.RunID, p.Action, p.Target, p.Summary,
		p.PayloadJSON, p.PayloadHash, p.Preview, string(p.Risk), p.CostCents,
		string(p.Status), defaultJSON(p.MetadataJSON))
	if err != nil {
		return err
	}
	if err := s.appendAuditTx(tx, model.AuditEvent{
		At: time.Now().UTC(), Kind: "proposal.created", Actor: p.Agent,
		ProposalID: p.ID, PayloadHash: p.PayloadHash,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// CountProposals cuenta propuestas en un estado.
func (s *Store) CountProposals(status model.Status) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM proposals WHERE status = ?`, string(status)).Scan(&n)
	return n, err
}

// GetProposal devuelve una propuesta por id.
func (s *Store) GetProposal(id string) (model.Proposal, error) {
	row := s.db.QueryRow(`SELECT id, created_at, expires_at, agent, run_id, action,
		target, summary, payload_json, payload_hash, preview, risk, cost_cents,
		status, metadata_json FROM proposals WHERE id = ?`, id)
	p, err := scanProposal(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Proposal{}, model.ErrNotFound
	}
	return p, err
}

// ListProposals devuelve propuestas, opcionalmente filtradas por estado.
func (s *Store) ListProposals(status model.Status, limit int) ([]model.Proposal, error) {
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	var (
		rows *sql.Rows
		err  error
	)
	const cols = `SELECT id, created_at, expires_at, agent, run_id, action, target,
		summary, payload_json, payload_hash, preview, risk, cost_cents, status,
		metadata_json FROM proposals`
	if status == "" {
		rows, err = s.db.Query(cols+` ORDER BY created_at DESC LIMIT ?`, limit)
	} else {
		rows, err = s.db.Query(cols+` WHERE status = ? ORDER BY created_at DESC LIMIT ?`, string(status), limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Proposal
	for rows.Next() {
		p, err := scanProposal(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Decide registra la decisión humana y transiciona la propuesta.
func (s *Store) Decide(id, approver, decision, note, channel string) (model.Proposal, error) {
	if decision != "approve" && decision != "reject" {
		return model.Proposal{}, fmt.Errorf("store: invalid decision %q", decision)
	}
	if strings.TrimSpace(approver) == "" {
		return model.Proposal{}, errors.New("store: empty approver")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return model.Proposal{}, err
	}
	defer tx.Rollback()

	p, err := scanProposal(tx.QueryRow(`SELECT id, created_at, expires_at, agent, run_id,
		action, target, summary, payload_json, payload_hash, preview, risk, cost_cents,
		status, metadata_json FROM proposals WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return model.Proposal{}, model.ErrNotFound
	}
	if err != nil {
		return model.Proposal{}, err
	}
	if p.Status != model.StatusPending {
		return model.Proposal{}, fmt.Errorf("%w: %s", model.ErrInvalidState, p.Status)
	}
	now := time.Now().UTC()
	if now.After(p.ExpiresAt) {
		if _, err := tx.Exec(`UPDATE proposals SET status = ? WHERE id = ?`, string(model.StatusExpired), id); err != nil {
			return model.Proposal{}, err
		}
		if err := s.appendAuditTx(tx, model.AuditEvent{At: now, Kind: "proposal.expired", Actor: "system", ProposalID: id, PayloadHash: p.PayloadHash}); err != nil {
			return model.Proposal{}, err
		}
		if err := tx.Commit(); err != nil {
			return model.Proposal{}, err
		}
		return model.Proposal{}, fmt.Errorf("%w: proposal expired", model.ErrInvalidState)
	}

	next := model.StatusRejected
	if decision == "approve" {
		next = model.StatusApproved
	}
	if !p.CanTransition(next) {
		return model.Proposal{}, model.ErrInvalidState
	}
	if _, err := tx.Exec(`UPDATE proposals SET status = ? WHERE id = ?`, string(next), id); err != nil {
		return model.Proposal{}, err
	}
	if _, err := tx.Exec(`INSERT INTO decisions (id, proposal_id, approver, decision, note, channel, created_at)
		VALUES (?,?,?,?,?,?,?)`,
		model.NewID(now), id, approver, decision, note, channel, now.Format(timeFormat)); err != nil {
		return model.Proposal{}, err
	}
	if err := s.appendAuditTx(tx, model.AuditEvent{
		At: now, Kind: "proposal." + string(next), Actor: approver,
		ProposalID: id, PayloadHash: p.PayloadHash,
	}); err != nil {
		return model.Proposal{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Proposal{}, err
	}
	p.Status = next
	return p, nil
}

// ---------------------------------------------------------------- tokens

// IssueToken emite una capacidad de un solo uso ligada al hash del payload
// aprobado. Devuelve el valor en claro una única vez.
func (s *Store) IssueToken(id string, ttl time.Duration, rotate bool) (string, model.Token, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return "", model.Token{}, err
	}
	defer tx.Rollback()

	p, err := scanProposal(tx.QueryRow(`SELECT id, created_at, expires_at, agent, run_id,
		action, target, summary, payload_json, payload_hash, preview, risk, cost_cents,
		status, metadata_json FROM proposals WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return "", model.Token{}, model.ErrNotFound
	}
	if err != nil {
		return "", model.Token{}, err
	}
	if p.Status != model.StatusApproved {
		return "", model.Token{}, fmt.Errorf("%w: %s", model.ErrInvalidState, p.Status)
	}
	var existing int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM tokens WHERE proposal_id = ?`, id).Scan(&existing); err != nil {
		return "", model.Token{}, err
	}
	if existing > 0 {
		if !rotate {
			return "", model.Token{}, errors.New("store: token already issued (use --rotate to replace it)")
		}
		if _, err := tx.Exec(`DELETE FROM tokens WHERE proposal_id = ?`, id); err != nil {
			return "", model.Token{}, err
		}
	}

	d := 30 * time.Minute
	if ttl > 0 {
		d = ttl
	}
	now := time.Now().UTC()
	secret, err := model.NewSecret()
	if err != nil {
		return "", model.Token{}, err
	}
	tok := model.Token{
		ID:          model.NewID(now),
		ProposalID:  id,
		PayloadHash: p.PayloadHash,
		IssuedAt:    now,
		ExpiresAt:   now.Add(d),
	}
	if _, err := tx.Exec(`INSERT INTO tokens (id, proposal_id, payload_hash, token_hash, issued_at, expires_at)
		VALUES (?,?,?,?,?,?)`,
		tok.ID, id, tok.PayloadHash, model.HashSecret(secret),
		tok.IssuedAt.Format(timeFormat), tok.ExpiresAt.Format(timeFormat)); err != nil {
		return "", model.Token{}, err
	}
	if err := s.appendAuditTx(tx, model.AuditEvent{
		At: now, Kind: "token.issued", Actor: p.Agent,
		ProposalID: id, PayloadHash: p.PayloadHash,
	}); err != nil {
		return "", model.Token{}, err
	}
	if err := tx.Commit(); err != nil {
		return "", model.Token{}, err
	}
	return secret, tok, nil
}

// ConsumeToken marca el token como usado y registra el resultado de la
// ejecución. Un token solo sirve para el payload aprobado y una sola vez.
func (s *Store) ConsumeToken(secret, outcome, detail string) error {
	if outcome != "ok" && outcome != "error" {
		return fmt.Errorf("store: invalid outcome %q", outcome)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var (
		tok        model.Token
		issuedAt   string
		expiresAt  string
		usedAt     sql.NullString
		proposalID string
	)
	err = tx.QueryRow(`SELECT id, proposal_id, payload_hash, issued_at, expires_at, used_at
		FROM tokens WHERE token_hash = ?`, model.HashSecret(secret)).
		Scan(&tok.ID, &proposalID, &tok.PayloadHash, &issuedAt, &expiresAt, &usedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("store: unknown token")
	}
	if err != nil {
		return err
	}
	if usedAt.Valid {
		return model.ErrTokenUsed
	}
	tok.ProposalID = proposalID
	tok.IssuedAt, _ = time.Parse(timeFormat, issuedAt)
	tok.ExpiresAt, _ = time.Parse(timeFormat, expiresAt)
	now := time.Now().UTC()
	if now.After(tok.ExpiresAt) {
		return model.ErrTokenExpired
	}

	p, err := scanProposal(tx.QueryRow(`SELECT id, created_at, expires_at, agent, run_id,
		action, target, summary, payload_json, payload_hash, preview, risk, cost_cents,
		status, metadata_json FROM proposals WHERE id = ?`, proposalID))
	if err != nil {
		return err
	}
	if p.PayloadHash != tok.PayloadHash {
		return model.ErrPayloadMismatch
	}
	next := model.StatusExecuted
	if outcome == "error" {
		next = model.StatusFailed
	}
	if !p.CanTransition(next) {
		return fmt.Errorf("%w: %s", model.ErrInvalidState, p.Status)
	}
	if _, err := tx.Exec(`UPDATE tokens SET used_at = ? WHERE id = ?`, now.Format(timeFormat), tok.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE proposals SET status = ? WHERE id = ?`, string(next), proposalID); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO executions (id, proposal_id, token_id, started_at, finished_at, outcome, detail)
		VALUES (?,?,?,?,?,?,?)`,
		model.NewID(now), proposalID, tok.ID, now.Format(timeFormat), now.Format(timeFormat), outcome, detail); err != nil {
		return err
	}
	if err := s.appendAuditTx(tx, model.AuditEvent{
		At: now, Kind: "proposal." + string(next), Actor: "connector",
		ProposalID: proposalID, PayloadHash: p.PayloadHash,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// ---------------------------------------------------------------- auditoría

// ExpireStale marca como caducadas las propuestas pendientes vencidas.
func (s *Store) ExpireStale(now time.Time) (int64, error) {
	res, err := s.db.Exec(`UPDATE proposals SET status = ?
		WHERE status = ? AND expires_at < ?`,
		string(model.StatusExpired), string(model.StatusPending), now.UTC().Format(timeFormat))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// AuditEvents devuelve los últimos eventos en orden ascendente.
func (s *Store) AuditEvents(limit int) ([]model.AuditEvent, error) {
	if limit <= 0 || limit > 10000 {
		limit = 200
	}
	rows, err := s.db.Query(`SELECT seq, at, kind, actor, proposal_id, payload_hash,
		prev_hash, hash FROM audit_events ORDER BY seq DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.AuditEvent
	for rows.Next() {
		var (
			ev model.AuditEvent
			at string
		)
		if err := rows.Scan(&ev.Seq, &at, &ev.Kind, &ev.Actor, &ev.ProposalID,
			&ev.PayloadHash, &ev.PrevHash, &ev.Hash); err != nil {
			return nil, err
		}
		ev.At, _ = time.Parse(timeFormat, at)
		out = append(out, ev)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// orden ascendente para lectura humana
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}

// VerifyAudit recalcula la cadena completa y falla si detecta manipulación.
func (s *Store) VerifyAudit() (int, error) {
	rows, err := s.db.Query(`SELECT seq, at, kind, actor, proposal_id, payload_hash,
		prev_hash, hash FROM audit_events ORDER BY seq ASC`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	prev := "genesis"
	count := 0
	for rows.Next() {
		var ev model.AuditEvent
		var at string
		if err := rows.Scan(&ev.Seq, &at, &ev.Kind, &ev.Actor, &ev.ProposalID,
			&ev.PayloadHash, &ev.PrevHash, &ev.Hash); err != nil {
			return count, err
		}
		ev.At, _ = time.Parse(timeFormat, at)
		if ev.PrevHash != prev {
			return count, fmt.Errorf("store: audit chain broken at seq %d (prev_hash mismatch)", ev.Seq)
		}
		if got := hashEvent(ev); got != ev.Hash {
			return count, fmt.Errorf("store: audit chain tampered at seq %d", ev.Seq)
		}
		prev = ev.Hash
		count++
	}
	return count, rows.Err()
}

func (s *Store) appendAuditTx(tx *sql.Tx, ev model.AuditEvent) error {
	var prev string
	err := tx.QueryRow(`SELECT hash FROM audit_events ORDER BY seq DESC LIMIT 1`).Scan(&prev)
	if errors.Is(err, sql.ErrNoRows) {
		prev = "genesis"
	} else if err != nil {
		return err
	}
	ev.PrevHash = prev
	ev.Hash = hashEvent(ev)
	_, err = tx.Exec(`INSERT INTO audit_events (at, kind, actor, proposal_id, payload_hash, prev_hash, hash)
		VALUES (?,?,?,?,?,?,?)`,
		ev.At.UTC().Format(timeFormat), ev.Kind, ev.Actor, ev.ProposalID,
		ev.PayloadHash, ev.PrevHash, ev.Hash)
	return err
}

func hashEvent(ev model.AuditEvent) string {
	h := sha256.New()
	for _, part := range []string{
		ev.PrevHash,
		ev.At.UTC().Format(timeFormat),
		ev.Kind,
		ev.Actor,
		ev.ProposalID,
		ev.PayloadHash,
	} {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// ---------------------------------------------------------------- helpers

type scannable interface {
	Scan(dest ...any) error
}

func scanProposal(row scannable) (model.Proposal, error) {
	var (
		p                    model.Proposal
		createdAt, expiresAt string
		status, risk         string
	)
	err := row.Scan(&p.ID, &createdAt, &expiresAt, &p.Agent, &p.RunID, &p.Action,
		&p.Target, &p.Summary, &p.PayloadJSON, &p.PayloadHash, &p.Preview,
		&risk, &p.CostCents, &status, &p.MetadataJSON)
	if err != nil {
		return model.Proposal{}, err
	}
	p.CreatedAt, _ = time.Parse(timeFormat, createdAt)
	p.ExpiresAt, _ = time.Parse(timeFormat, expiresAt)
	p.Status = model.Status(status)
	p.Risk = model.Risk(risk)
	return p, nil
}

func defaultJSON(s string) string {
	if strings.TrimSpace(s) == "" {
		return "{}"
	}
	return s
}
