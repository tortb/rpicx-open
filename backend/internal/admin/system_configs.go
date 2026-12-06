package admin

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

type SystemConfigService struct {
	db    *gorm.DB
	redis *redis.Client
	mu    sync.RWMutex
	local map[string]string
	ttl   time.Duration
}

func NewSystemConfigService(db *gorm.DB, client *redis.Client) (*SystemConfigService, error) {
	if db == nil || client == nil {
		return nil, errors.New("system config dependencies are required")
	}
	return &SystemConfigService{db: db, redis: client, local: map[string]string{}, ttl: 5 * time.Minute}, nil
}
func (s *SystemConfigService) key(name string) string { return "rpicx:system-config:" + name }
func (s *SystemConfigService) Get(ctx context.Context, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("config key is required")
	}
	s.mu.RLock()
	value, ok := s.local[name]
	s.mu.RUnlock()
	if ok {
		return value, nil
	}
	if value, err := s.redis.Get(ctx, s.key(name)).Result(); err == nil {
		s.mu.Lock()
		s.local[name] = value
		s.mu.Unlock()
		return value, nil
	}
	var config model.SystemConfig
	if err := s.db.WithContext(ctx).First(&config, "key = ?", name).Error; err != nil {
		return "", err
	}
	_ = s.redis.Set(ctx, s.key(name), config.Value, s.ttl).Err()
	s.mu.Lock()
	s.local[name] = config.Value
	s.mu.Unlock()
	return config.Value, nil
}
func (s *SystemConfigService) PublicList(ctx context.Context) ([]model.SystemConfig, error) {
	configs, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	allowed := map[string]bool{"site.name": true, "site.logo_url": true, "registration.open": true}
	out := make([]model.SystemConfig, 0, len(configs))
	for _, config := range configs {
		if allowed[config.Key] {
			out = append(out, config)
		}
	}
	return out, nil
}
func (s *SystemConfigService) List(ctx context.Context) ([]model.SystemConfig, error) {
	var configs []model.SystemConfig
	err := s.db.WithContext(ctx).Order("key").Find(&configs).Error
	return configs, err
}
func (s *SystemConfigService) Set(ctx context.Context, name, value string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("config key is required")
	}
	config := model.SystemConfig{Key: name, Value: value, UpdatedAt: time.Now().UTC()}
	if err := s.db.WithContext(ctx).Save(&config).Error; err != nil {
		return err
	}
	_ = s.redis.Set(ctx, s.key(name), value, s.ttl).Err()
	s.mu.Lock()
	s.local[name] = value
	s.mu.Unlock()
	return nil
}
func (s *SystemConfigService) Delete(ctx context.Context, name string) error {
	if err := s.db.WithContext(ctx).Delete(&model.SystemConfig{}, "key = ?", name).Error; err != nil {
		return err
	}
	_ = s.redis.Del(ctx, s.key(name)).Err()
	s.mu.Lock()
	delete(s.local, name)
	s.mu.Unlock()
	return nil
}

// DefaultQuotaBytes 返回默认赠送容量（字节），配置项为 storage.default_quota_bytes。
// 未配置或配置非法时返回 1GB 兜底，保证新注册用户始终有可用容量（前端对
// 0 配额的语义是"无限制"，普通注册用户不应落入该状态）。
func (s *SystemConfigService) DefaultQuotaBytes(ctx context.Context) int64 {
	val, err := s.Get(ctx, "storage.default_quota_bytes")
	if err != nil || val == "" {
		return 1073741824 // 1GB
	}
	n, err := strconv.ParseInt(val, 10, 64)
	if err != nil {
		return 1073741824 // 1GB
	}
	return n
}
