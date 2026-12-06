package project

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

var (
	ErrAPIKeyNotFound   = errors.New("api key not found")
	ErrInvalidAPIKey    = errors.New("invalid api key")
	ErrAPIKeyRevoked    = errors.New("api key revoked")
	ErrAPIKeyExpired    = errors.New("api key expired")
	ErrAPIKeyLimit      = errors.New("active api key limit reached")
	ErrAPIScopeDenied   = errors.New("api key scope denied")
	ErrInvalidScopeName = errors.New("invalid scope")
)

const (
	apiKeyPrefix = "pk_live_"

	// MaxActiveAPIKeysPerProject 每个项目当前有效（未撤销且未过期）的 Key 数量上限。
	// 没有上限时「重复生成不失效旧 Key」会让泄露凭据永远清点不完（S-32）。
	MaxActiveAPIKeysPerProject = 20
	// MaxAPIKeyLifetimeDays 单次签发的最大有效期天数；0 表示永不过期。
	MaxAPIKeyLifetimeDays = 3650
)

var validKeyScopes = map[string]bool{"read": true, "upload": true, "delete": true}

// IssueAPIKey 创建项目 API Key（admin+）：明文只在创建时返回一次，数据库仅存 sha256 hash。
func (s *Service) IssueAPIKey(ctx context.Context, projectID, userID uuid.UUID, name string, scopes []string, expiresInDays int) (string, *model.ProjectAPIKey, error) {
	if err := s.RequireRole(ctx, projectID, userID, model.ProjectRoleAdmin); err != nil {
		return "", nil, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return "", nil, errors.New("api key name is required")
	}
	if expiresInDays < 0 || expiresInDays > MaxAPIKeyLifetimeDays {
		return "", nil, fmt.Errorf("expires_in_days must be between 0 and %d", MaxAPIKeyLifetimeDays)
	}
	normalized, err := normalizeKeyScopes(scopes)
	if err != nil {
		return "", nil, err
	}
	// 数量上限：统计「未撤销且未过期」的 Key。无上限时签发不可控，
	// 泄露后的清点与轮换都无从下手。
	var active int64
	if err := s.db.WithContext(ctx).Model(&model.ProjectAPIKey{}).
		Where("project_id = ? AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?)", projectID, time.Now()).
		Count(&active).Error; err != nil {
		return "", nil, err
	}
	if active >= MaxActiveAPIKeysPerProject {
		return "", nil, ErrAPIKeyLimit
	}
	raw, err := randomAPIKey()
	if err != nil {
		return "", nil, err
	}
	scopeJSON, _ := json.Marshal(normalized)
	item := &model.ProjectAPIKey{
		ID:        uuid.New(),
		ProjectID: projectID,
		UserID:    userID,
		Name:      name,
		KeyHash:   hashAPIKey(raw),
		KeyPrefix: raw[:min(len(raw), 14)],
		Scopes:    scopeJSON,
	}
	if expiresInDays > 0 {
		expiresAt := time.Now().Add(time.Duration(expiresInDays) * 24 * time.Hour)
		item.ExpiresAt = &expiresAt
	}
	if err := s.db.WithContext(ctx).Create(item).Error; err != nil {
		return "", nil, err
	}
	return raw, item, nil
}

// ListAPIKeys 列出项目 API Key（viewer+，仅返回脱敏信息）。
func (s *Service) ListAPIKeys(ctx context.Context, projectID, userID uuid.UUID) ([]model.ProjectAPIKey, error) {
	if err := s.RequireRole(ctx, projectID, userID, model.ProjectRoleViewer); err != nil {
		return nil, err
	}
	var items []model.ProjectAPIKey
	err := s.db.WithContext(ctx).Where("project_id = ?", projectID).Order("created_at DESC").Find(&items).Error
	return items, err
}

// RevokeAPIKey 撤销项目 API Key（admin+）。
func (s *Service) RevokeAPIKey(ctx context.Context, projectID, keyID, userID uuid.UUID) error {
	if err := s.RequireRole(ctx, projectID, userID, model.ProjectRoleAdmin); err != nil {
		return err
	}
	result := s.db.WithContext(ctx).Model(&model.ProjectAPIKey{}).
		Where("id = ? AND project_id = ? AND revoked_at IS NULL", keyID, projectID).
		Update("revoked_at", time.Now())
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrAPIKeyNotFound
	}
	return nil
}

// AuthenticateAPIKey 校验项目 API Key：hash 查询 + 项目归属 + 未撤销 + scope 校验。
func (s *Service) AuthenticateAPIKey(ctx context.Context, projectID uuid.UUID, raw, requiredScope string) (*model.ProjectAPIKey, error) {
	if raw == "" {
		return nil, ErrInvalidAPIKey
	}
	var item model.ProjectAPIKey
	err := s.db.WithContext(ctx).Where("project_id = ? AND key_hash = ?", projectID, hashAPIKey(raw)).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrInvalidAPIKey
	}
	if err != nil {
		return nil, err
	}
	if item.RevokedAt != nil {
		return nil, ErrAPIKeyRevoked
	}
	// 过期与吊销同等对待：过期 Key 一律失效（判定在服务端，不依赖调用方自觉轮换）。
	if item.ExpiresAt != nil && !item.ExpiresAt.After(time.Now()) {
		return nil, ErrAPIKeyExpired
	}
	if requiredScope != "" && !hasKeyScope(item.Scopes, requiredScope) {
		return nil, ErrAPIScopeDenied
	}
	// A7 修复：Key 的可用性必须绑定「账号仍然有效」。
	// SetBan 只吊销 session/refresh token，不触及项目 API Key，
	// 被封禁的用户原本可凭既有 Key 继续上传下载，规避封禁处置。
	var owner model.User
	if err := s.db.WithContext(ctx).Select("banned_at", "deleted_at").First(&owner, "id = ?", item.UserID).Error; err != nil {
		return nil, ErrNoAccess
	}
	if owner.BannedAt != nil {
		return nil, ErrNoAccess
	}
	_ = s.db.WithContext(ctx).Model(&item).Update("last_used_at", time.Now())
	return &item, nil
}

func normalizeKeyScopes(scopes []string) ([]string, error) {
	if len(scopes) == 0 {
		return nil, ErrInvalidScopeName
	}
	seen := map[string]bool{}
	out := []string{}
	for _, scope := range scopes {
		scope = strings.TrimSpace(scope)
		if !validKeyScopes[scope] {
			return nil, ErrInvalidScopeName
		}
		if !seen[scope] {
			seen[scope] = true
			out = append(out, scope)
		}
	}
	return out, nil
}

func hasKeyScope(raw []byte, required string) bool {
	var scopes []string
	if json.Unmarshal(raw, &scopes) != nil {
		return false
	}
	for _, scope := range scopes {
		if scope == required {
			return true
		}
	}
	return false
}

func randomAPIKey() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return apiKeyPrefix + base64.RawURLEncoding.EncodeToString(b), nil
}

func hashAPIKey(raw string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(raw)))
	return hex.EncodeToString(sum[:])
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
