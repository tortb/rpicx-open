package worker

import (
	"context"
	"io"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/moderation"
	"github.com/rpicx-open/backend/internal/service"
)

type fakeModerationProvider struct{}

func (fakeModerationProvider) Name() string { return "fake" }
func (fakeModerationProvider) Classify(context.Context, io.Reader, string) (moderation.Result, error) {
	return moderation.Result{Decision: moderation.DecisionApproved, Provider: "fake"}, nil
}

type fsmModerationStore struct{}

func (fsmModerationStore) GetStatus(context.Context, uuid.UUID) (string, error) {
	return service.ModerationPending, nil
}
func (fsmModerationStore) SetStatus(context.Context, uuid.UUID, string) error     { return nil }
func (fsmModerationStore) AddAudit(context.Context, *model.ModerationAudit) error { return nil }
