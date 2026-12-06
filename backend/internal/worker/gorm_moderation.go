package worker

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

type GORMModerationAssetLookup struct{ db *gorm.DB }

func NewGORMModerationAssetLookup(db *gorm.DB) *GORMModerationAssetLookup {
	return &GORMModerationAssetLookup{db: db}
}
func (s *GORMModerationAssetLookup) ObjectKeyAndMIME(ctx context.Context, assetID string) (string, string, error) {
	key, _, mime, err := s.ObjectStorageAndMIME(ctx, assetID)
	return key, mime, err
}
func (s *GORMModerationAssetLookup) ObjectStorageAndMIME(ctx context.Context, assetID string) (string, uuid.UUID, string, error) {
	id, err := uuid.Parse(assetID)
	if err != nil {
		return "", uuid.Nil, "", err
	}
	var asset model.Asset
	if err := s.db.WithContext(ctx).Select("object_key", "storage_config_id", "mime_type").First(&asset, "id = ? AND deleted_at IS NULL", id).Error; err != nil {
		return "", uuid.Nil, "", err
	}
	return asset.ObjectKey, asset.StorageConfigID, asset.MIMEType, nil
}
