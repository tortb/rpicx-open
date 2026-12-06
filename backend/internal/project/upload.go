package project

import (
	"context"
	"errors"
	"io"
	"mime"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
	"github.com/rpicx-open/backend/internal/storage"
)

var (
	ErrUploadSessionNotFound = errors.New("upload session not found")
	ErrInvalidContentType    = errors.New("invalid content type")
	ErrFileTooLarge          = errors.New("file too large")
	ErrFileTooSmall          = errors.New("file size must be positive")
	ErrInvalidFileType       = errors.New("invalid file type")
	ErrUploadedSizeMismatch  = errors.New("uploaded object size mismatch")
	ErrQuotaExceeded         = errors.New("storage quota exceeded")
)

// checkQuota 预检用户剩余容量（与主上传路径同口径：QuotaBytes<=0 表示不限额）。
func (s *Service) checkQuota(ctx context.Context, userID uuid.UUID, size int64) error {
	if s.quota == nil {
		return nil
	}
	user, err := s.quota.GetUser(ctx, userID)
	if err != nil {
		return err
	}
	if user.StorageQuotaBytes > 0 && user.StorageUsedBytes+size > user.StorageQuotaBytes {
		return ErrQuotaExceeded
	}
	return nil
}

// cleanupExpiredSessions 清理过期未确认的会话：对象可能已经 PUT 进桶里，
// 先尽力删对象再删会话行，防止丢弃的直传在桶里堆积孤儿对象（审查 M1）。
func (s *Service) cleanupExpiredSessions(ctx context.Context, projectID uuid.UUID, provider storage.ObjectStorageProvider) {
	var expired []model.UploadSession
	_ = s.db.WithContext(ctx).
		Where("project_id = ? AND status = ? AND expires_at < ?", projectID, model.UploadStatusPending, time.Now()).
		Limit(50).Find(&expired).Error
	for i := range expired {
		_ = provider.DeleteObject(ctx, expired[i].ObjectKey)
		_ = s.db.WithContext(ctx).Delete(&expired[i]).Error
	}
}

// PresignedUpload 预签名上传信息。
type PresignedUpload struct {
	SessionID   uuid.UUID         `json:"upload_id"`
	ObjectKey   string            `json:"object_key"`
	UploadURL   string            `json:"upload_url"`
	Method      string            `json:"method"`
	Headers     map[string]string `json:"headers,omitempty"`
	ExpiresAt   time.Time         `json:"expires_at"`
	Filename    string            `json:"filename"`
	ContentType string            `json:"content_type"`
	SizeBytes   int64             `json:"size_bytes"`
}

// ProjectFile 项目文件列表的一项。
type ProjectFile struct {
	storage.ObjectInfo
}

// CreateUpload 创建上传会话并返回 Presigned URL（developer+）：
// 浏览器直接 PUT 到管理员配置的平台对象存储，服务器不代理文件内容。
func (s *Service) CreateUpload(ctx context.Context, projectID, userID uuid.UUID, filename, contentType string, size int64) (*PresignedUpload, error) {
	if err := s.RequireRole(ctx, projectID, userID, model.ProjectRoleDeveloper); err != nil {
		return nil, err
	}
	name, err := storage.SanitizeFilename(filename)
	if err != nil {
		return nil, errors.New("invalid filename")
	}
	contentType = strings.TrimSpace(contentType)
	if contentType == "" || len(contentType) > 255 || !strings.Contains(contentType, "/") {
		return nil, ErrInvalidContentType
	}
	if size <= 0 {
		return nil, ErrFileTooSmall
	}
	if size > s.maxUploadSize {
		return nil, ErrFileTooLarge
	}
	// 直传同样计入用户存储配额：与主上传路径一致，超限直接拒绝（审查 M1）。
	if err := s.checkQuota(ctx, userID, size); err != nil {
		return nil, err
	}
	projectRecord, err := s.loadProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	provider, config, err := s.router.DefaultProvider(ctx)
	if err != nil {
		return nil, err
	}
	s.cleanupExpiredSessions(ctx, projectID, provider)
	objectKey, err := storage.GenerateObjectKey(projectRecord.Slug, name, contentType)
	if err != nil {
		return nil, err
	}
	expires := 15 * time.Minute
	presigned, err := provider.CreatePresignedUploadURL(ctx, objectKey, contentType, size, expires)
	if err != nil {
		return nil, err
	}
	session := &model.UploadSession{
		ID:              uuid.New(),
		ProjectID:       projectID,
		StorageConfigID: config.ID,
		UserID:          userID,
		ObjectKey:       objectKey,
		Filename:        name,
		ContentType:     contentType,
		SizeBytes:       size,
		Status:          model.UploadStatusPending,
		ExpiresAt:       time.Now().Add(expires),
	}
	if err := s.db.WithContext(ctx).Create(session).Error; err != nil {
		return nil, err
	}
	return &PresignedUpload{
		SessionID:   session.ID,
		ObjectKey:   objectKey,
		UploadURL:   presigned.URL,
		Method:      presigned.Method,
		Headers:     presigned.Headers,
		ExpiresAt:   session.ExpiresAt,
		Filename:    name,
		ContentType: contentType,
		SizeBytes:   size,
	}, nil
}

// ConfirmUpload 确认上传成功（developer+，幂等）：客户端完成直传后调用。
// 确认后立即入队内容审核：所有项目上传文件必须经过审核，访问必须过 gatekeeper。
func (s *Service) ConfirmUpload(ctx context.Context, projectID, sessionID, userID uuid.UUID) (*model.UploadSession, error) {
	if err := s.RequireRole(ctx, projectID, userID, model.ProjectRoleDeveloper); err != nil {
		return nil, err
	}
	var session model.UploadSession
	if err := s.db.WithContext(ctx).Where("id = ? AND project_id = ?", sessionID, projectID).First(&session).Error; err != nil {
		return nil, ErrUploadSessionNotFound
	}
	if session.Status == model.UploadStatusUploaded {
		return &session, nil
	}
	provider, _, err := s.router.DefaultProvider(ctx)
	if err != nil {
		return nil, err
	}
	objectInfo, err := provider.HeadObject(ctx, session.ObjectKey)
	if err != nil {
		return nil, err
	}
	if objectInfo.Size != session.SizeBytes {
		_ = s.rejectUploadedObject(ctx, provider, &session)
		return nil, ErrUploadedSizeMismatch
	}
	reader, err := provider.GetObject(ctx, session.ObjectKey)
	if err != nil {
		return nil, err
	}
	header, readErr := io.ReadAll(io.LimitReader(reader, 512))
	closeErr := reader.Close()
	if readErr != nil {
		return nil, readErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	detected, err := security.ValidateMediaFile(session.Filename, session.ContentType, header)
	if err != nil || !contentTypesMatch(session.ContentType, detected.MIMEType) {
		_ = s.rejectUploadedObject(ctx, provider, &session)
		return nil, ErrInvalidFileType
	}
	now := time.Now()
	// 原子认领 pending → uploaded：并发 confirm 只有一个成功，避免重复计费（审查 M1）。
	claim := s.db.WithContext(ctx).Model(&model.UploadSession{}).
		Where("id = ? AND status = ?", session.ID, model.UploadStatusPending).
		Updates(map[string]interface{}{"status": model.UploadStatusUploaded, "uploaded_at": now})
	if claim.Error != nil {
		return nil, claim.Error
	}
	if claim.RowsAffected == 0 {
		// 已被并发请求确认（或已失败/取消）：返回最新状态，保持幂等。
		if err := s.db.WithContext(ctx).First(&session, "id = ?", session.ID).Error; err != nil {
			return nil, ErrUploadSessionNotFound
		}
		return &session, nil
	}
	session.Status = model.UploadStatusUploaded
	session.UploadedAt = &now
	// 确认成功才计入用户存储用量；条件更新同时兜底配额竞态（超限即失败回滚）。
	if s.quota != nil {
		if err := s.quota.UpdateUsage(ctx, session.UserID, session.SizeBytes); err != nil {
			_ = s.rejectUploadedObject(ctx, provider, &session)
			return nil, err
		}
	}
	if err := s.enqueueProject(ctx, "project:moderation", map[string]string{"session_id": session.ID.String()}, 0); err != nil {
		s.moderateNow(ctx, session.ID)
	}
	return &session, nil
}

func (s *Service) rejectUploadedObject(ctx context.Context, provider storage.ObjectStorageProvider, session *model.UploadSession) error {
	_ = provider.DeleteObject(ctx, session.ObjectKey)
	return s.db.WithContext(ctx).Model(session).Update("status", model.UploadStatusFailed).Error
}

func contentTypesMatch(declared, detected string) bool {
	declaredType, _, err := mime.ParseMediaType(declared)
	if err != nil {
		return false
	}
	if declaredType == "application/octet-stream" {
		return true
	}
	return strings.EqualFold(declaredType, detected)
}

// moderateNow 同步审核兜底（无任务队列时）。
func (s *Service) moderateNow(ctx context.Context, sessionID uuid.UUID) {
	if s.moderator == nil {
		return
	}
	if err := s.HandleProjectModeration(ctx, sessionID, s.moderator); err != nil {
		_ = s.SetSessionModeration(ctx, sessionID, ModerationPending, "")
	}
}

// CancelUpload 取消上传会话（developer+）：若对象已上传则同时删除对象。
func (s *Service) CancelUpload(ctx context.Context, projectID, sessionID, userID uuid.UUID) error {
	if err := s.RequireRole(ctx, projectID, userID, model.ProjectRoleDeveloper); err != nil {
		return err
	}
	var session model.UploadSession
	if err := s.db.WithContext(ctx).Where("id = ? AND project_id = ?", sessionID, projectID).First(&session).Error; err != nil {
		return ErrUploadSessionNotFound
	}
	if session.Status == model.UploadStatusUploaded {
		if provider, _, err := s.router.DefaultProvider(ctx); err == nil {
			_ = provider.DeleteObject(ctx, session.ObjectKey)
		}
	}
	return s.db.WithContext(ctx).Model(&session).Update("status", model.UploadStatusFailed).Error
}

// ListFiles 列出项目前缀下的对象（viewer+）。
// prefix 必须属于当前项目（以 slug/ 开头），防止跨项目越权。
func (s *Service) ListFiles(ctx context.Context, projectID, userID uuid.UUID, prefix string) ([]ProjectFile, error) {
	if err := s.RequireRole(ctx, projectID, userID, model.ProjectRoleViewer); err != nil {
		return nil, err
	}
	projectRecord, err := s.loadProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	prefix = strings.TrimPrefix(strings.TrimSpace(prefix), "/")
	if prefix == "" {
		prefix = projectRecord.Slug + "/"
	}
	if !strings.HasPrefix(prefix, projectRecord.Slug+"/") {
		return nil, errors.New("invalid prefix: not allowed to list other project objects")
	}
	provider, _, err := s.router.DefaultProvider(ctx)
	if err != nil {
		return nil, err
	}
	objects, err := provider.ListObjects(ctx, prefix)
	if err != nil {
		return nil, err
	}
	items := make([]ProjectFile, 0, len(objects))
	for _, object := range objects {
		items = append(items, ProjectFile{ObjectInfo: object})
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].LastModified.After(items[j].LastModified) })
	return items, nil
}

// PresignDownload 生成对象下载签名 URL（developer+）。key 必须属于当前项目。
func (s *Service) PresignDownload(ctx context.Context, projectID, userID uuid.UUID, key string, expires time.Duration) (*storage.PresignedURL, error) {
	if err := s.RequireRole(ctx, projectID, userID, model.ProjectRoleDeveloper); err != nil {
		return nil, err
	}
	projectRecord, err := s.loadProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	key = strings.TrimPrefix(strings.TrimSpace(key), "/")
	if key == "" {
		return nil, errors.New("object key is required")
	}
	if !strings.HasPrefix(key, projectRecord.Slug+"/") {
		return nil, errors.New("invalid object key: not allowed to download other project objects")
	}
	session, err := s.FindSessionByObjectKey(ctx, projectID, key)
	if err != nil || !security.IsPubliclyServed(session.ModerationStatus) {
		return nil, ErrObjectNotApproved
	}
	provider, _, err := s.router.DefaultProvider(ctx)
	if err != nil {
		return nil, err
	}
	return provider.CreatePresignedDownloadURL(ctx, key, 5*time.Minute)
}
