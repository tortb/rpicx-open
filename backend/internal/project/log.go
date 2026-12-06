package project

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/model"
)

// LogEntry 项目操作日志条目。注意：Error 字段禁止写入 SecretKey 等敏感信息。
type LogEntry struct {
	ProjectID  uuid.UUID
	UserID     *uuid.UUID
	Action     string
	Resource   string
	ResourceID *uuid.UUID
	IPAddress  string
	UserAgent  string
	Result     string // success / failed
	Error      string
}

// Log 写入项目操作日志（由 handler 在权限校验后调用）。
func (s *Service) Log(ctx context.Context, entry LogEntry) error {
	if entry.Action == "" {
		return nil
	}
	if entry.Result == "" {
		entry.Result = "success"
	}
	log := &model.ProjectLog{
		ID:         uuid.New(),
		ProjectID:  entry.ProjectID,
		UserID:     entry.UserID,
		Action:     entry.Action,
		Resource:   entry.Resource,
		ResourceID: entry.ResourceID,
		IPAddress:  entry.IPAddress,
		UserAgent:  entry.UserAgent,
		Result:     entry.Result,
		Error:      entry.Error,
		CreatedAt:  time.Now(),
	}
	return s.db.WithContext(ctx).Create(log).Error
}

// ListLogs 分页查询项目日志（viewer+）。
func (s *Service) ListLogs(ctx context.Context, projectID, userID uuid.UUID, limit, offset int) ([]model.ProjectLog, int64, error) {
	if err := s.RequireRole(ctx, projectID, userID, model.ProjectRoleViewer); err != nil {
		return nil, 0, err
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	var total int64
	if err := s.db.WithContext(ctx).Model(&model.ProjectLog{}).Where("project_id = ?", projectID).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []model.ProjectLog
	err := s.db.WithContext(ctx).Where("project_id = ?", projectID).
		Order("created_at DESC").Limit(limit).Offset(offset).Find(&items).Error
	return items, total, err
}
