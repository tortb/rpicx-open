package worker

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

type GORMAssetObjectLookup struct{ db *gorm.DB }

func NewGORMAssetObjectLookup(db *gorm.DB) *GORMAssetObjectLookup {
	return &GORMAssetObjectLookup{db: db}
}
func (s *GORMAssetObjectLookup) ObjectStorage(ctx context.Context, assetID string) (string, uuid.UUID, error) {
	id, err := uuid.Parse(assetID)
	if err != nil {
		return "", uuid.Nil, err
	}
	var asset model.Asset
	if err := s.db.WithContext(ctx).Select("object_key", "storage_config_id").First(&asset, "id = ? AND deleted_at IS NULL", id).Error; err != nil {
		return "", uuid.Nil, err
	}
	return asset.ObjectKey, asset.StorageConfigID, nil
}
func (s *GORMAssetObjectLookup) ObjectKey(ctx context.Context, assetID string) (string, error) {
	id, err := uuid.Parse(assetID)
	if err != nil {
		return "", err
	}
	var asset model.Asset
	if err := s.db.WithContext(ctx).Select("object_key").First(&asset, "id = ? AND deleted_at IS NULL", id).Error; err != nil {
		return "", err
	}
	return asset.ObjectKey, nil
}
