package project

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/moderation"
	"github.com/rpicx-open/backend/internal/storage"
	"github.com/rpicx-open/backend/internal/urlban"
)

// JobEnqueuer 异步任务入队器（由 main 用 queue.Client 包装注入）。
type JobEnqueuer func(ctx context.Context, taskType string, payload []byte, delay time.Duration) error

// Service 项目业务服务。项目只提供组织与 API Key 能力，
// 文件始终写入管理员配置的平台默认存储。
type Service struct {
	db            *gorm.DB
	enqueuer      JobEnqueuer
	urlBan        UrlBanChecker
	moderator     *moderation.Service
	maxUploadSize int64
	router        *storage.Router
	quota         QuotaStore
}

// QuotaStore 用户存储配额（与 upload.QuotaStore 同构，由 main 注入）。
type QuotaStore interface {
	GetUser(ctx context.Context, userID uuid.UUID) (*model.User, error)
	UpdateUsage(ctx context.Context, userID uuid.UUID, size int64) error
}

// SetQuotaStore 注入用户存储配额存储（项目直传确认后计入用量，审查 M1）。
func (s *Service) SetQuotaStore(store QuotaStore) { s.quota = store }

// UrlBanChecker 判定某访问路径是否命中 URL 封禁，由 main 注入 urlban.Service。
type UrlBanChecker func(ctx context.Context, path string) (*urlban.Match, error)

// SetUrlBanChecker 注入 URL 封禁检查器。
func (s *Service) SetUrlBanChecker(c UrlBanChecker) { s.urlBan = c }

// NewService 构造项目服务。
func NewService(db *gorm.DB, router *storage.Router) (*Service, error) {
	if db == nil || router == nil {
		return nil, errors.New("project service dependencies are required")
	}
	return &Service{
		db:            db,
		router:        router,
		maxUploadSize: 100 << 20,
	}, nil
}

// SetEnqueuer 注入异步任务入队器（无任务系统时可置空，同步降级）。
func (s *Service) SetEnqueuer(fn JobEnqueuer) { s.enqueuer = fn }

// SetModerationService 注入内容审核服务（项目直传文件审核用；任务系统不可用时同步兜底）。
func (s *Service) SetModerationService(mod *moderation.Service) { s.moderator = mod }

// SetMaxUploadSize 设置单文件上传大小上限（字节）。
func (s *Service) SetMaxUploadSize(size int64) {
	if size > 0 {
		s.maxUploadSize = size
	}
}

// enqueueProject 通用任务入队（任务系统不可用时返回错误）。
func (s *Service) enqueueProject(ctx context.Context, taskType string, payload interface{}, delay time.Duration) error {
	if s.enqueuer == nil {
		return errors.New("job queue unavailable")
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return s.enqueuer(ctx, taskType, data, delay)
}

func (s *Service) loadProject(ctx context.Context, projectID uuid.UUID) (*model.Project, error) {
	var item model.Project
	if err := s.db.WithContext(ctx).First(&item, "id = ?", projectID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrProjectNotFound
		}
		return nil, err
	}
	return &item, nil
}
