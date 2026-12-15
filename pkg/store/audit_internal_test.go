package store

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/nestorPons/stack-approvals/pkg/model"
)

// TestTamperingDetected comprueba que alterar directamente la base invalida la
// cadena de auditoría.
func TestTamperingDetected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "approvals.db")
	s, err := Open(path, false)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()

	for i := 0; i < 2; i++ {
		now := time.Now().UTC()
		payload := []byte(`{"i":` + string(rune('0'+i)) + `}`)
		p := model.Proposal{
			ID:          model.NewID(now),
			CreatedAt:   now,
			ExpiresAt:   now.Add(time.Hour),
			Agent:       "test",
			Action:      "test.action",
			Summary:     "prueba",
			PayloadJSON: string(payload),
			PayloadHash: model.HashBytes(payload),
			Risk:        model.RiskLow,
			Status:      model.StatusPending,
		}
		if err := s.CreateProposal(p); err != nil {
			t.Fatalf("create: %v", err)
		}
	}
	if n, err := s.VerifyAudit(); err != nil || n != 2 {
		t.Fatalf("verify = %d, %v", n, err)
	}

	if _, err := s.db.Exec(`UPDATE audit_events SET actor = 'intruso' WHERE seq = 1`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.VerifyAudit(); err == nil {
		t.Fatal("VerifyAudit did not detect tampering")
	}
}
