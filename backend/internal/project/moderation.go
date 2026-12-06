package project

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/moderation"
	"github.com/rpicx-open/backend/internal/security"
)

// 项目直传文件审核状态（Spec 5.1，与平台资产审核同语义，取值统一定义在 security 包）。
const (
	ModerationApproved = security.ModerationApproved
	ModerationPending  = security.ModerationPending
	ModerationBlocked  = security.ModerationBlocked
)

// ProjectModerator 项目直传文件审核所需的最小能力（由 moderation.Service 实现）。
type ProjectModerator interface {
	SupportsURL() bool
	Classify(ctx context.Context, content io.Reader, contentType string) (moderation.Result, error)
	URLClassify(ctx context.Context, url, dataID string) (moderation.Result, error)
}

// HandleProjectModeration 审核项目直传文件（worker 调用）：
// 从项目存储拉取/签名 URL 送审核 → 回写 upload_sessions.moderation_status。
// 仅支持 URL 的提供方（阿里云）走预签名 URL；回调模式下返回 pending-review 由回调兜底。
func (s *Service) HandleProjectModeration(ctx context.Context, sessionID uuid.UUID, mod ProjectModerator) error {
	var session model.UploadSession
	if err := s.db.WithContext(ctx).First(&session, "id = ?", sessionID).Error; err != nil {
		return err
	}
	if session.Status != model.UploadStatusUploaded {
		return nil // 未上传完成：跳过
	}
	if session.ModerationStatus == ModerationApproved || session.ModerationStatus == ModerationBlocked {
		return nil // 已终态：幂等
	}
	if mod == nil {
		return errors.New("moderation service not configured")
	}
	provider, _, err := s.router.DefaultProvider(ctx)
	if err != nil {
		return err
	}
	var result moderation.Result
	// S-03：修复内层 err 遮蔽导致送审调用失败被静默吞掉的缺陷。
	// 使用独立的 classifyErr 捕获分类器错误，确保失败时返回 error 触发重试。
	var classifyErr error
	if mod.SupportsURL() {
		presigned, pErr := provider.CreatePresignedDownloadURL(ctx, session.ObjectKey, 1*time.Hour)
		if pErr != nil {
			return fmt.Errorf("presign for moderation: %w", pErr)
		}
		result, classifyErr = mod.URLClassify(ctx, presigned.URL, session.ID.String())
	} else {
		reader, gErr := provider.GetObject(ctx, session.ObjectKey)
		if gErr != nil {
			return fmt.Errorf("download for moderation: %w", gErr)
		}
		defer reader.Close()
		result, classifyErr = mod.Classify(ctx, reader, session.ContentType)
	}
	if classifyErr != nil {
		return classifyErr
	}
	status := string(result.Decision)
	if status == "" {
		status = ModerationPending
	}
	reason := ""
	if len(result.Labels) > 0 {
		reason = "labels=" + strings.Join(result.Labels, ",")
	}
	// 回调模式下 URLClassify 立即返回 pending-review，由异步回调最终定稿
	return s.SetSessionModeration(ctx, session.ID, status, reason)
}

// SetSessionModeration 回写上传会话审核状态（供审核回调/worker 使用）。
func (s *Service) SetSessionModeration(ctx context.Context, sessionID uuid.UUID, status, reason string) error {
	switch status {
	case ModerationApproved, ModerationBlocked, ModerationPending:
	default:
		status = ModerationPending
	}
	return s.db.WithContext(ctx).Model(&model.UploadSession{}).Where("id = ?", sessionID).
		Updates(map[string]interface{}{
			"moderation_status": status,
			"moderation_reason": reason,
		}).Error
}

// FindSessionByObjectKey 按项目 + object_key 查已上传会话（gatekeeper 用）。
func (s *Service) FindSessionByObjectKey(ctx context.Context, projectID uuid.UUID, objectKey string) (*model.UploadSession, error) {
	var session model.UploadSession
	err := s.db.WithContext(ctx).
		Where("project_id = ? AND object_key = ? AND status = ?", projectID, objectKey, model.UploadStatusUploaded).
		First(&session).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrUploadSessionNotFound
	}
	return &session, err
}
