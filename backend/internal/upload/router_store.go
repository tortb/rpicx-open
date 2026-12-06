package upload

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

type GORMStorageConfigLoader struct{ db *gorm.DB }

func NewGORMStorageConfigLoader(db *gorm.DB) *GORMStorageConfigLoader {
	return &GORMStorageConfigLoader{db: db}
}
func (l *GORMStorageConfigLoader) LoadStorageConfig(ctx context.Context, id uuid.UUID) (model.StorageConfig, error) {
	var config model.StorageConfig
	err := l.db.WithContext(ctx).Where("id = ? AND enabled = true", id).First(&config).Error
	return config, err
}
func (l *GORMStorageConfigLoader) DefaultStorageConfig(ctx context.Context) (model.StorageConfig, error) {
	var config model.StorageConfig
	err := l.db.WithContext(ctx).Where("is_default = true AND enabled = true").First(&config).Error
	return config, err
}
