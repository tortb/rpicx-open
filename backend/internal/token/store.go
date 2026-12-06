package token

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

type GORMStore struct{ db *gorm.DB }

func NewGORMStore(db *gorm.DB) *GORMStore               { return &GORMStore{db: db} }
func (s *GORMStore) Create(token *model.APIToken) error { return s.db.Create(token).Error }
func (s *GORMStore) ListByUser(userID uuid.UUID) ([]model.APIToken, error) {
	var items []model.APIToken
	err := s.db.Where("user_id = ?", userID).Order("created_at DESC").Find(&items).Error
	return items, err
}
func (s *GORMStore) FindActiveByHash(hash string, now time.Time) (*model.APIToken, error) {
	var item model.APIToken
	query := s.db.Where("token_hash = ? AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?)", hash, now)
	err := query.First(&item).Error
	return &item, err
}
func (s *GORMStore) Revoke(id, userID uuid.UUID, now time.Time) error {
	result := s.db.Model(&model.APIToken{}).Where("id = ? AND user_id = ? AND revoked_at IS NULL", id, userID).Update("revoked_at", now)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
func (s *GORMStore) TouchLastUsed(id uuid.UUID, now time.Time) error {
	return s.db.Model(&model.APIToken{}).Where("id = ?", id).Update("last_used_at", now).Error
}
