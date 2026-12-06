package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/model"
)

type fsmStore struct {
	status string
	audits []model.ModerationAudit
}

func (s *fsmStore) GetStatus(context.Context, uuid.UUID) (string, error) { return s.status, nil }
func (s *fsmStore) SetStatus(_ context.Context, _ uuid.UUID, status string) error {
	s.status = status
	return nil
}
func (s *fsmStore) AddAudit(_ context.Context, audit *model.ModerationAudit) error {
	s.audits = append(s.audits, *audit)
	return nil
}
func TestModerationFSMAllowsAndAuditsTransitions(t *testing.T) {
	store := &fsmStore{status: ModerationPending}
	fsm, err := NewModerationFSM(store)
	if err != nil {
		t.Fatal(err)
	}
	assetID := uuid.New()
	if err := fsm.Transition(context.Background(), assetID, ModerationApproved, "local", "safe"); err != nil || store.status != ModerationApproved || len(store.audits) != 1 {
		t.Fatalf("status=%s audits=%d err=%v", store.status, len(store.audits), err)
	}
	if err := fsm.Transition(context.Background(), assetID, ModerationBlocked, "admin", "policy"); err != nil {
		t.Fatal(err)
	}
	if err := fsm.Transition(context.Background(), assetID, ModerationApproved, "admin", "undo"); !errors.Is(err, ErrIllegalModerationTransition) {
		t.Fatalf("illegal transition error=%v", err)
	}
}
