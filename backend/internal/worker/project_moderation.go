package worker

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/moderation"
	"github.com/rpicx-open/backend/internal/project"
)

// ProjectModerationHandler 审核项目直传文件。
type ProjectModerationHandler struct {
	svc       *project.Service
	moderator project.ProjectModerator
}

func NewProjectModerationHandler(svc *project.Service, moderator *moderation.Service) *ProjectModerationHandler {
	var m project.ProjectModerator
	if moderator != nil {
		m = moderator
	}
	return &ProjectModerationHandler{svc: svc, moderator: m}
}

func (h *ProjectModerationHandler) Handle(ctx context.Context, payload []byte) error {
	var input struct {
		SessionID string `json:"session_id"`
	}
	if err := json.Unmarshal(payload, &input); err != nil {
		return fmt.Errorf("project moderation payload: %w", err)
	}
	sessionID, err := uuid.Parse(input.SessionID)
	if err != nil {
		return fmt.Errorf("project moderation session id: %w", err)
	}
	if h.moderator == nil {
		// 未配置审核适配器：按 D4 默认放行。
		return h.svc.SetSessionModeration(ctx, sessionID, project.ModerationApproved, "moderation disabled")
	}
	return h.svc.HandleProjectModeration(ctx, sessionID, h.moderator)
}