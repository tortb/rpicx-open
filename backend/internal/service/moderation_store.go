package service

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

type GORMModerationStore struct{ db *gorm.DB }

func NewGORMModerationStore(db *gorm.DB) *GORMModerationStore { return &GORMModerationStore{db: db} }
func (s *GORMModerationStore) GetStatus(ctx context.Context, id uuid.UUID) (string, error) {
	var asset model.Asset
	err := s.db.WithContext(ctx).Select("moderation_status").First(&asset, "id = ?", id).Error
	return asset.ModerationStatus, err
}
func (s *GORMModerationStore) SetStatus(ctx context.Context, id uuid.UUID, status string) error {
	return s.db.WithContext(ctx).Model(&model.Asset{}).Where("id = ?", id).Update("moderation_status", status).Error
}
func (s *GORMModerationStore) AddAudit(ctx context.Context, audit *model.ModerationAudit) error {
	return s.db.WithContext(ctx).Create(audit).Error
}
