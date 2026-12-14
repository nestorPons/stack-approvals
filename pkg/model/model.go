package model

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Status es el estado de una propuesta. Las transiciones válidas son:
//
//	pending -> approved | rejected | expired | cancelled
//	approved -> executed | failed | expired
type Status string

const (
	StatusPending   Status = "pending"
	StatusApproved  Status = "approved"
	StatusRejected  Status = "rejected"
	StatusExpired   Status = "expired"
	StatusCancelled Status = "cancelled"
	StatusExecuted  Status = "executed"
	StatusFailed    Status = "failed"
)

// Risk clasifica el impacto de una acción propuesta.
type Risk string

const (
	RiskLow      Risk = "low"
	RiskMedium   Risk = "medium"
	RiskHigh     Risk = "high"
	RiskCritical Risk = "critical"
)

const (
	MaxSummaryRunes = 500
	MaxPreviewRunes = 8000
	MaxPayloadBytes = 64 << 10
)

var (
	ErrNotFound        = errors.New("proposal not found")
	ErrInvalidState    = errors.New("invalid proposal state")
	ErrTokenUsed       = errors.New("token already used")
	ErrTokenExpired    = errors.New("token expired")
	ErrPayloadMismatch = errors.New("payload hash does not match proposal")
)

// Proposal es una acción que un agente quiere ejecutar y todavía no ha sido
// aprobada por una persona.
type Proposal struct {
	ID           string    `json:"id"`
	CreatedAt    time.Time `json:"created_at"`
	ExpiresAt    time.Time `json:"expires_at"`
	Agent        string    `json:"agent"`
	RunID        string    `json:"run_id,omitempty"`
	Action       string    `json:"action"`
	Target       string    `json:"target,omitempty"`
	Summary      string    `json:"summary"`
	PayloadJSON  string    `json:"payload_json"`
	PayloadHash  string    `json:"payload_hash"`
	Preview      string    `json:"preview,omitempty"`
	Risk         Risk      `json:"risk"`
	CostCents    int64     `json:"cost_cents"`
	Status       Status    `json:"status"`
	MetadataJSON string    `json:"metadata_json,omitempty"`
}

// Decision es el veredicto humano sobre una propuesta.
type Decision struct {
	ID         string    `json:"id"`
	ProposalID string    `json:"proposal_id"`
	Approver   string    `json:"approver"`
	Decision   string    `json:"decision"` // approve | reject
	Note       string    `json:"note,omitempty"`
	Channel    string    `json:"channel"`
	CreatedAt  time.Time `json:"created_at"`
}

// Token es una capacidad de un solo uso que autoriza ejecutar exactamente el
// payload aprobado. El valor en claro nunca se persiste.
type Token struct {
	ID          string     `json:"id"`
	ProposalID  string     `json:"proposal_id"`
	PayloadHash string     `json:"payload_hash"`
	IssuedAt    time.Time  `json:"issued_at"`
	ExpiresAt   time.Time  `json:"expires_at"`
	UsedAt      *time.Time `json:"used_at,omitempty"`
}

// AuditEvent es una entrada de la cadena de auditoría append-only.
type AuditEvent struct {
	Seq         int64     `json:"seq"`
	At          time.Time `json:"at"`
	Kind        string    `json:"kind"`
	Actor       string    `json:"actor"`
	ProposalID  string    `json:"proposal_id,omitempty"`
	PayloadHash string    `json:"payload_hash,omitempty"`
	PrevHash    string    `json:"prev_hash"`
	Hash        string    `json:"hash"`
}

// NewID genera un identificador ordenable por tiempo sin dependencias
// externas: milisegundos UTC en decimal + 80 bits aleatorios.
func NewID(t time.Time) string {
	b := make([]byte, 10)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Sprintf("model: entropy failure: %v", err))
	}
	return fmt.Sprintf("%013d-%s", t.UTC().UnixMilli(), hex.EncodeToString(b))
}

// NewSecret genera un token opaco de 256 bits en hexadecimal.
func NewSecret() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// HashBytes devuelve el sha256 en hexadecimal de un contenido.
func HashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// HashSecret se usa para persistir tokens sin guardar su valor en claro.
func HashSecret(secret string) string {
	return HashBytes([]byte("stackapprovals.token|" + secret))
}

// Validate comprueba los invariantes de una propuesta antes de persistirla.
func (p Proposal) Validate() error {
	if p.ID == "" {
		return errors.New("proposal: empty id")
	}
	if p.Action == "" {
		return errors.New("proposal: empty action")
	}
	if strings.TrimSpace(p.Summary) == "" {
		return errors.New("proposal: empty summary")
	}
	if len([]rune(p.Summary)) > MaxSummaryRunes {
		return fmt.Errorf("proposal: summary exceeds %d runes", MaxSummaryRunes)
	}
	if len(p.PayloadJSON) == 0 {
		return errors.New("proposal: empty payload")
	}
	if len(p.PayloadJSON) > MaxPayloadBytes {
		return fmt.Errorf("proposal: payload exceeds %d bytes", MaxPayloadBytes)
	}
	if p.PayloadHash != HashBytes([]byte(p.PayloadJSON)) {
		return ErrPayloadMismatch
	}
	if p.CreatedAt.IsZero() || p.ExpiresAt.IsZero() {
		return errors.New("proposal: missing timestamps")
	}
	if !p.ExpiresAt.After(p.CreatedAt) {
		return errors.New("proposal: expires_at must be after created_at")
	}
	switch p.Risk {
	case RiskLow, RiskMedium, RiskHigh, RiskCritical:
	default:
		return fmt.Errorf("proposal: unknown risk %q", p.Risk)
	}
	switch p.Status {
	case StatusPending, StatusApproved, StatusRejected, StatusExpired, StatusCancelled, StatusExecuted, StatusFailed:
	default:
		return fmt.Errorf("proposal: unknown status %q", p.Status)
	}
	return nil
}

// Validate transición.
func (p Proposal) CanTransition(to Status) bool {
	switch p.Status {
	case StatusPending:
		return to == StatusApproved || to == StatusRejected || to == StatusExpired || to == StatusCancelled
	case StatusApproved:
		return to == StatusExecuted || to == StatusFailed || to == StatusExpired
	}
	return false
}
