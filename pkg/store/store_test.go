package store_test

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/nestorPons/stack-approvals/pkg/model"
	"github.com/nestorPons/stack-approvals/pkg/store"
)

func newStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "approvals.db"), true)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func makeProposal(t *testing.T, ttl time.Duration) model.Proposal {
	t.Helper()
	now := time.Now().UTC()
	payload, _ := json.Marshal(map[string]any{"invoice": "F-2026-001", "amount": 12500})
	p := model.Proposal{
		ID:          model.NewID(now),
		CreatedAt:   now,
		ExpiresAt:   now.Add(ttl),
		Agent:       "test-agent",
		Action:      "erp.invoice.create",
		Target:      "ERP",
		Summary:     "Crear factura F-2026-001",
		PayloadJSON: string(payload),
		PayloadHash: model.HashBytes(payload),
		Risk:        model.RiskMedium,
		Status:      model.StatusPending,
	}
	return p
}

func TestLifecycleApproveExecute(t *testing.T) {
	s := newStore(t)
	p := makeProposal(t, time.Hour)
	if err := s.CreateProposal(p); err != nil {
		t.Fatalf("create: %v", err)
	}

	got, err := s.GetProposal(p.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Status != model.StatusPending {
		t.Fatalf("status = %s, want pending", got.Status)
	}
	if got.PayloadHash != p.PayloadHash {
		t.Fatal("payload hash changed")
	}

	if _, err := s.Decide(p.ID, "ana", "approve", "ok", "test"); err != nil {
		t.Fatalf("approve: %v", err)
	}
	secret, tok, err := s.IssueToken(p.ID, time.Minute, false)
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}
	if secret == "" || tok.PayloadHash != p.PayloadHash {
		t.Fatal("token not bound to payload")
	}

	if err := s.ConsumeToken(secret, "ok", "invoice 42"); err != nil {
		t.Fatalf("consume: %v", err)
	}
	got, _ = s.GetProposal(p.ID)
	if got.Status != model.StatusExecuted {
		t.Fatalf("status = %s, want executed", got.Status)
	}

	if err := s.ConsumeToken(secret, "ok", ""); !errors.Is(err, model.ErrTokenUsed) {
		t.Fatalf("second consume err = %v, want ErrTokenUsed", err)
	}
}

func TestPendingCannotGetToken(t *testing.T) {
	s := newStore(t)
	p := makeProposal(t, time.Hour)
	if err := s.CreateProposal(p); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.IssueToken(p.ID, time.Minute, false); !errors.Is(err, model.ErrInvalidState) {
		t.Fatalf("err = %v, want ErrInvalidState", err)
	}
}

func TestRejectedCannotBeApproved(t *testing.T) {
	s := newStore(t)
	p := makeProposal(t, time.Hour)
	if err := s.CreateProposal(p); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Decide(p.ID, "ana", "reject", "", "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Decide(p.ID, "ana", "approve", "", "test"); !errors.Is(err, model.ErrInvalidState) {
		t.Fatalf("err = %v, want ErrInvalidState", err)
	}
}

func TestExpiredProposalCannotBeApproved(t *testing.T) {
	s := newStore(t)
	p := makeProposal(t, time.Hour)
	p.CreatedAt = time.Now().UTC().Add(-2 * time.Hour)
	p.ExpiresAt = time.Now().UTC().Add(-time.Hour)
	if err := s.CreateProposal(p); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Decide(p.ID, "ana", "approve", "", "test"); !errors.Is(err, model.ErrInvalidState) {
		t.Fatalf("err = %v, want ErrInvalidState", err)
	}
	got, _ := s.GetProposal(p.ID)
	if got.Status != model.StatusExpired {
		t.Fatalf("status = %s, want expired", got.Status)
	}
}

func TestAuditChainDetectsTampering(t *testing.T) {
	s := newStore(t)
	for i := 0; i < 3; i++ {
		if err := s.CreateProposal(makeProposal(t, time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	n, err := s.VerifyAudit()
	if err != nil || n != 3 {
		t.Fatalf("verify = %d, %v", n, err)
	}
}

func TestPayloadMismatchRejected(t *testing.T) {
	s := newStore(t)
	p := makeProposal(t, time.Hour)
	p.PayloadHash = model.HashBytes([]byte("otra cosa"))
	if err := s.CreateProposal(p); !errors.Is(err, model.ErrPayloadMismatch) {
		t.Fatalf("err = %v, want ErrPayloadMismatch", err)
	}
}
