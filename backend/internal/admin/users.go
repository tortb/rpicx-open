package admin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

var ErrUserNotFound = errors.New("user not found")

type UserService struct {
	db *gorm.DB
}

func NewUserService(db *gorm.DB) (*UserService, error) {
	if db == nil {
		return nil, errors.New("user service database is required")
	}
	return &UserService{db: db}, nil
}

func (s *UserService) List(ctx context.Context, limit int, cursor string) ([]model.User, string, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	query := s.db.WithContext(ctx).Where("deleted_at IS NULL").Order("created_at DESC, id DESC").Limit(limit + 1)
	if cursor != "" {
		id, err := uuid.Parse(cursor)
		if err != nil {
			return nil, "", err
		}
		var pivot model.User
		if err := s.db.WithContext(ctx).First(&pivot, "id = ?", id).Error; err != nil {
			return nil, "", err
		}
		query = query.Where("created_at < ? OR (created_at = ? AND id < ?)", pivot.CreatedAt, pivot.CreatedAt, pivot.ID)
	}
	var users []model.User
	if err := query.Find(&users).Error; err != nil {
		return nil, "", err
	}
	next := ""
	if len(users) > limit {
		next = users[limit-1].ID.String()
		users = users[:limit]
	}
	return users, next, nil
}
func (s *UserService) SetBan(ctx context.Context, id uuid.UUID, reason string, banned bool) error {
	var updates map[string]interface{}
	if banned {
		now := time.Now()
		updates = map[string]interface{}{"banned_at": now, "ban_reason": strings.TrimSpace(reason)}
	} else {
		updates = map[string]interface{}{"banned_at": nil, "ban_reason": ""}
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&model.User{}).Where("id = ? AND deleted_at IS NULL", id).Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrUserNotFound
		}
		// 封禁时立即撤销该用户所有活跃 Session 和 Refresh Token，
		// 确保已签发的 Access Token 无法再通过 Refresh Token 续期，
		// 而已签发的 Access Token（最长 15 分钟）在 JWT 中间件中会因为
		// banned_at 检查而被拒绝（见 middleware/jwt.go）。
		if banned {
			now := time.Now()
			if err := tx.Model(&model.Session{}).Where("user_id = ? AND revoked_at IS NULL", id).Update("revoked_at", now).Error; err != nil {
				return err
			}
			if err := tx.Model(&model.RefreshToken{}).Where("user_id = ? AND revoked_at IS NULL", id).Update("revoked_at", now).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return nil
}
func (s *UserService) SetRole(ctx context.Context, id uuid.UUID, role string) error {
	role = strings.TrimSpace(role)
	if role != "user" && role != "admin" && role != "super_admin" {
		return errors.New("invalid role")
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&model.User{}).Where("id = ? AND deleted_at IS NULL", id).Update("role", role)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrUserNotFound
		}
		// 同步 user_roles 表，确保 RBAC 权限检查生效
		var roleRecord model.Role
		if err := tx.Where("name = ?", role).First(&roleRecord).Error; err != nil {
			return err
		}
		// 先清除旧角色关联，再插入新角色
		if err := tx.Where("user_id = ?", id).Delete(&model.UserRole{}).Error; err != nil {
			return err
		}
		return tx.Create(&model.UserRole{UserID: id, RoleID: roleRecord.ID}).Error
	})
}
func (s *UserService) RevokeSessions(ctx context.Context, id uuid.UUID) error {
	now := time.Now()
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.Session{}).Where("user_id = ? AND revoked_at IS NULL", id).Update("revoked_at", now).Error; err != nil {
			return err
		}
		return tx.Model(&model.RefreshToken{}).Where("user_id = ? AND revoked_at IS NULL", id).Update("revoked_at", now).Error
	})
}

func (s *UserService) SetEmail(ctx context.Context, id uuid.UUID, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return errors.New("email is required")
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing model.User
		if err := tx.Where("email = ? AND id != ? AND deleted_at IS NULL", email, id).First(&existing).Error; err == nil {
			return errors.New("email already taken")
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		result := tx.Model(&model.User{}).Where("id = ? AND deleted_at IS NULL", id).Update("email", email)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrUserNotFound
		}
		return nil
	})
}

func (s *UserService) ForcePasswordReset(ctx context.Context, id uuid.UUID) error {
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return err
	}
	resetToken := hex.EncodeToString(tokenBytes)
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&model.User{}).Where("id = ? AND deleted_at IS NULL", id).Update("password_hash", "")
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrUserNotFound
		}
		// 将 reset token 哈希后存储为 refresh_token，供临时使用
		return tx.Create(&model.RefreshToken{
			ID:        uuid.New(),
			UserID:    id,
			TokenHash: sha256Hex(resetToken),
			ExpiresAt: time.Now().Add(24 * time.Hour),
		}).Error
	})
}

func (s *UserService) SetStorageQuota(ctx context.Context, id uuid.UUID, quotaBytes int64) error {
	result := s.db.WithContext(ctx).Model(&model.User{}).Where("id = ? AND deleted_at IS NULL", id).Update("storage_quota_bytes", quotaBytes)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrUserNotFound
	}
	return nil
}

func (s *UserService) GetDetail(ctx context.Context, id uuid.UUID) (*model.User, error) {
	var user model.User
	if err := s.db.WithContext(ctx).Where("id = ? AND deleted_at IS NULL", id).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return &user, nil
}

func (s *UserService) ApproveDeactivate(ctx context.Context, id uuid.UUID) error {
	now := time.Now()
	result := s.db.WithContext(ctx).Model(&model.User{}).Where("id = ? AND deleted_at IS NULL", id).Updates(map[string]interface{}{
		"deactivate_status":       "grace_period",
		"deactivate_requested_at": now,
	})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrUserNotFound
	}
	return nil
}

func (s *UserService) RejectDeactivate(ctx context.Context, id uuid.UUID) error {
	result := s.db.WithContext(ctx).Model(&model.User{}).Where("id = ? AND deleted_at IS NULL", id).Updates(map[string]interface{}{
		"deactivate_status":       "none",
		"deactivate_requested_at": nil,
	})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrUserNotFound
	}
	return nil
}

func sha256Hex(s string) string {
	hash := sha256.Sum256([]byte(s))
	return hex.EncodeToString(hash[:])
}
