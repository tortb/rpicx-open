package service

import (
	"context"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/model"
	"gorm.io/gorm"
)

type GORMPhashStore struct{ db *gorm.DB }

func NewGORMPhashStore(db *gorm.DB) *GORMPhashStore { return &GORMPhashStore{db: db} }
func (s *GORMPhashStore) Add(ctx context.Context, item *model.PhashBlacklist) error {
	return s.db.WithContext(ctx).Create(item).Error
}
func (s *GORMPhashStore) List(ctx context.Context) ([]model.PhashBlacklist, error) {
	var items []model.PhashBlacklist
	err := s.db.WithContext(ctx).Order("created_at DESC").Find(&items).Error
	return items, err
}
func (s *GORMPhashStore) Delete(ctx context.Context, id uuid.UUID) error {
	result := s.db.WithContext(ctx).Delete(&model.PhashBlacklist{}, "id = ?", id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

var _ = uuid.Nil
