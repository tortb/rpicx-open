package moderation

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/service"
	"github.com/rpicx-open/backend/internal/storage"
)

type AdminService struct {
	db *gorm.DB
	// blockSink 审核判违规后的联动封禁（Spec 17-1）；未注入时行为同旧版（只改状态）。
	blockSink service.BlockSink
}

// SetBlockSink 注入「违规即封禁」的落库动作，由 cmd/api 用 urlban.Service 提供。
func (s *AdminService) SetBlockSink(sink service.BlockSink) { s.blockSink = sink }

func NewAdminService(db *gorm.DB) (*AdminService, error) {
	if db == nil {
		return nil, errors.New("moderation database is required")
	}
	return &AdminService{db: db}, nil
}

// DB 暴露底层数据库连接（审核流水查询等）。
func (s *AdminService) DB() *gorm.DB { return s.db }

// List 返回审核队列资产列表。status 为空时返回全部；否则按审核状态过滤。
func (s *AdminService) List(ctx context.Context, status string, limit int) ([]model.Asset, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	query := s.db.WithContext(ctx).Preload("User")
	if status != "" {
		query = query.Where("moderation_status = ?", status)
	}
	var assets []model.Asset
	err := query.Order("created_at").Limit(limit).Find(&assets).Error
	return assets, err
}

// Stats 返回各审核状态的数量与最近一次阿里云机器审核时间，
// 供管理后台概览页同步展示云端审核情况。
func (s *AdminService) Stats(ctx context.Context) (map[string]interface{}, error) {
	stats := map[string]interface{}{}
	for _, row := range []struct {
		key    string
		status string
	}{
		{"total", ""},
		{"pending_review", "pending-review"},
		{"approved", "approved"},
		{"blocked", "blocked"},
	} {
		var count int64
		q := s.db.WithContext(ctx).Model(&model.Asset{})
		if row.status != "" {
			q = q.Where("moderation_status = ?", row.status)
		}
		if err := q.Count(&count).Error; err != nil {
			return nil, err
		}
		stats[row.key] = count
	}
	var latest model.ModerationAudit
	latestAt := ""
	if err := s.db.WithContext(ctx).Where("provider = ?", "aliyun").Order("created_at DESC").First(&latest).Error; err == nil {
		latestAt = latest.CreatedAt.Format(time.RFC3339)
	}
	stats["latest_aliyun_audit_at"] = latestAt
	return stats, nil
}

func (s *AdminService) Preview(ctx context.Context, assetID uuid.UUID, router interface {
	Engine(context.Context, uuid.UUID) (storage.StorageEngine, error)
	CDNDomain(context.Context, uuid.UUID) (string, error)
}) (model.Asset, *model.MediaMetadata, string, error) {
	var asset model.Asset
	if err := s.db.WithContext(ctx).Preload("User").First(&asset, "id = ?", assetID).Error; err != nil {
		return model.Asset{}, nil, "", err
	}
	var metadata model.MediaMetadata
	if err := s.db.WithContext(ctx).First(&metadata, "asset_id = ?", assetID).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return model.Asset{}, nil, "", err
	}
	// 预览走 CDN/media 域名（https://cdn_domain/<objectKey>），避免 OSS 直链产生流量费用；
	// 未配置 CDN 时回退到后端 /media/ 路径（由前端补全 origin）。
	url := "/media/" + asset.ObjectKey
	if cdn, err := router.CDNDomain(ctx, asset.StorageConfigID); err == nil && cdn != "" {
		url = "https://" + strings.TrimRight(cdn, "/") + "/" + asset.ObjectKey
	}
	return asset, &metadata, url, nil
}
func (s *AdminService) Transition(ctx context.Context, assetID uuid.UUID, to, reason string) error {
	var asset model.Asset
	if err := s.db.WithContext(ctx).First(&asset, "id = ?", assetID).Error; err != nil {
		return err
	}
	store := &gormModerationStore{db: s.db}
	fsm, err := service.NewModerationFSM(store, s.blockSink)
	if err != nil {
		return err
	}
	return fsm.Transition(ctx, assetID, to, "admin", reason)
}

type gormModerationStore struct{ db *gorm.DB }

func (s *gormModerationStore) GetStatus(ctx context.Context, id uuid.UUID) (string, error) {
	var asset model.Asset
	if err := s.db.WithContext(ctx).First(&asset, "id = ?", id).Error; err != nil {
		return "", err
	}
	return asset.ModerationStatus, nil
}
func (s *gormModerationStore) SetStatus(ctx context.Context, id uuid.UUID, status string) error {
	return s.db.WithContext(ctx).Model(&model.Asset{}).Where("id = ?", id).Update("moderation_status", status).Error
}
func (s *gormModerationStore) AddAudit(ctx context.Context, audit *model.ModerationAudit) error {
	return s.db.WithContext(ctx).Create(audit).Error
}
