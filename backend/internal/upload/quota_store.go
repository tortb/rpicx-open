package upload

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

var ErrQuotaExceeded = errors.New("storage quota exceeded")

type GORMQuotaStore struct{ db *gorm.DB }

func NewGORMQuotaStore(db *gorm.DB) *GORMQuotaStore { return &GORMQuotaStore{db: db} }
func (s *GORMQuotaStore) GetUser(ctx context.Context, userID uuid.UUID) (*model.User, error) {
	var user model.User
	if err := s.db.WithContext(ctx).First(&user, "id = ?", userID).Error; err != nil {
		return nil, err
	}
	return &user, nil
}
func (s *GORMQuotaStore) UpdateUsage(ctx context.Context, userID uuid.UUID, size int64) error {
	if size < 0 {
		return errors.New("usage size must be non-negative")
	}
	// 条件更新：仅当新增用量后仍不超过配额（或配额为 0 即不限）时才执行更新。
	// 这防止了配额检查与写入之间的 TOCTOU 竞态：两个并发请求都通过读检查后，
	// 只有第一个能成功更新，第二个会因 RowsAffected=0 而失败。
	result := s.db.WithContext(ctx).Model(&model.User{}).
		Where("id = ? AND (storage_quota_bytes = 0 OR storage_used_bytes + ? <= storage_quota_bytes)", userID, size).
		Updates(map[string]interface{}{
			"storage_used_bytes":    gorm.Expr("storage_used_bytes + ?", size),
			"daily_upload_count":    gorm.Expr("daily_upload_count + 1"),
			"monthly_traffic_bytes": gorm.Expr("monthly_traffic_bytes + ?", size),
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrQuotaExceeded
	}
	return nil
}
