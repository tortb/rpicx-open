package storage

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

type GORMConfigLoader struct{ db *gorm.DB }

func NewGORMConfigLoader(db *gorm.DB) *GORMConfigLoader { return &GORMConfigLoader{db: db} }
func (l *GORMConfigLoader) LoadStorageConfig(ctx context.Context, id uuid.UUID) (model.StorageConfig, error) {
	var config model.StorageConfig
	err := l.db.WithContext(ctx).First(&config, "id = ? AND enabled = true", id).Error
	return config, err
}
func (l *GORMConfigLoader) DefaultStorageConfig(ctx context.Context) (model.StorageConfig, error) {
	var config model.StorageConfig
	err := l.db.WithContext(ctx).Where("is_default = true AND enabled = true").Order("created_at DESC").First(&config).Error
	return config, err
}
