package worker

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

type GORMMediaMetadataStore struct{ db *gorm.DB }

func NewGORMMediaMetadataStore(db *gorm.DB) *GORMMediaMetadataStore {
	return &GORMMediaMetadataStore{db: db}
}
func (s *GORMMediaMetadataStore) Save(ctx context.Context, metadata *model.MediaMetadata) error {
	return s.db.WithContext(ctx).Save(metadata).Error
}
func (s *GORMMediaMetadataStore) MarkAssetActive(ctx context.Context, assetID string) error {
	id, err := uuid.Parse(assetID)
	if err != nil {
		return err
	}
	result := s.db.WithContext(ctx).Model(&model.Asset{}).Where("id = ? AND status = ?", id, "pending").Update("status", "active")
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
