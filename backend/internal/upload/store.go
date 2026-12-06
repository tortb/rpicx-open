package upload

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

type GORMStore struct{ db *gorm.DB }

func NewGORMStore(db *gorm.DB) *GORMStore { return &GORMStore{db: db} }
func (s *GORMStore) FindBySHA256(ctx context.Context, userID uuid.UUID, hash string) (*model.Asset, error) {
	var asset model.Asset
	err := s.db.WithContext(ctx).Where("user_id = ? AND sha256 = ? AND deleted_at IS NULL", userID, hash).First(&asset).Error
	return &asset, err
}
func (s *GORMStore) Create(ctx context.Context, asset *model.Asset) error {
	return s.db.WithContext(ctx).Create(asset).Error
}
func (s *GORMStore) Delete(ctx context.Context, assetID uuid.UUID) error {
	return s.db.WithContext(ctx).Unscoped().Delete(&model.Asset{}, "id = ?", assetID).Error
}
func (s *GORMStore) FindBatchParts(ctx context.Context, userID uuid.UUID, batchID string) ([]model.Asset, error) {
	var assets []model.Asset
	err := s.db.WithContext(ctx).Where("user_id = ? AND client_batch_id = ? AND deleted_at IS NULL", userID, batchID).Find(&assets).Error
	return assets, err
}
func (s *GORMStore) CreateAsset(ctx context.Context, asset *model.Asset) error {
	return s.db.WithContext(ctx).Create(asset).Error
}
func (s *GORMStore) CreateParts(ctx context.Context, parts []model.LivePhotoPart) error {
	return s.db.WithContext(ctx).Create(&parts).Error
}
