package admin

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
	"github.com/rpicx-open/backend/internal/storage"
)

type StorageConfigService struct {
	db        *gorm.DB
	encrypter *security.Encrypter
}

func NewStorageConfigService(db *gorm.DB, encrypter *security.Encrypter) (*StorageConfigService, error) {
	if db == nil || encrypter == nil {
		return nil, errors.New("storage config dependencies are required")
	}
	return &StorageConfigService{db: db, encrypter: encrypter}, nil
}
func (s *StorageConfigService) List(ctx context.Context) ([]model.StorageConfig, error) {
	var configs []model.StorageConfig
	err := s.db.WithContext(ctx).Order("created_at DESC").Find(&configs).Error
	return configs, err
}
func (s *StorageConfigService) Save(ctx context.Context, config *model.StorageConfig, credentials map[string]string) error {
	if err := validateStorageConfig(ctx, config); err != nil {
		return err
	}
	if config.ID == uuid.Nil {
		config.ID = uuid.New()
	}
	if len(credentials) > 0 {
		encrypted, err := security.EncryptCredentials(s.encrypter, config.ID.String(), credentials)
		if err != nil {
			return err
		}
		config.Credentials = encrypted
	} else {
		var old model.StorageConfig
		if err := s.db.WithContext(ctx).First(&old, "id = ?", config.ID).Error; err == nil {
			config.Credentials = old.Credentials
		}
	}
	config.Name = strings.TrimSpace(config.Name)
	config.Driver = strings.TrimSpace(config.Driver)
	// 设为默认时，取消其他配置的默认标记（保证只有一个默认）
	if config.IsDefault {
		if err := s.db.WithContext(ctx).Model(&model.StorageConfig{}).Where("id != ?", config.ID).Update("is_default", false).Error; err != nil {
			return err
		}
	}
	return s.db.WithContext(ctx).Save(config).Error
}

// allowedStorageDrivers 管理后台可写入的驱动白名单。原实现不校验 driver，
// 任意字符串都会被存下来并交给 storage.NewFactory，配置面因此没有「未知驱动」这一拒绝分支。
var allowedStorageDrivers = map[string]bool{"local": true, "oss": true, "s3": true}

// blockedLocalRoots 本地驱动的根目录不得落在这些系统目录下：本地引擎会在 endpoint 上
// MkdirAll 并以 0640 写对象，端点写成 /etc、/var/lib 之类时，
// 「配置一个存储节点」就被扩成「向服务器文件系统写文件」。
var blockedLocalRoots = []string{"/bin", "/boot", "/dev", "/etc", "/home", "/lib", "/lib64", "/proc", "/root", "/run", "/sbin", "/sys", "/usr", "/var/log", "/var/spool", "/var/www"}

// validateStorageConfig 校验并就地规范化一份存储配置（TrimSpace 集中在这里做）。
func validateStorageConfig(ctx context.Context, config *model.StorageConfig) error {
	if config == nil {
		return errors.New("storage config is required")
	}
	config.Name = strings.TrimSpace(config.Name)
	config.Driver = strings.ToLower(strings.TrimSpace(config.Driver))
	config.Endpoint = strings.TrimSpace(config.Endpoint)
	config.Bucket = strings.TrimSpace(config.Bucket)
	config.Region = strings.TrimSpace(config.Region)
	config.BasePath = strings.TrimSpace(config.BasePath)
	config.CDNDomain = strings.TrimSpace(config.CDNDomain)
	if config.Name == "" || len([]rune(config.Name)) > 100 {
		return errors.New("name is required and must be at most 100 characters")
	}
	if !allowedStorageDrivers[config.Driver] {
		return fmt.Errorf("unsupported storage driver %q", config.Driver)
	}
	if base := config.BasePath; base != "" && (strings.HasPrefix(base, "/") || strings.Contains(base, "..") || strings.Contains(base, "\\")) {
		return errors.New("base_path must be a relative path without '..' segments")
	}
	if config.Driver == "local" {
		root := filepath.Clean(config.Endpoint)
		if !filepath.IsAbs(root) {
			return errors.New("local storage endpoint must be an absolute path")
		}
		if root == "/" {
			return errors.New("local storage endpoint must not be the filesystem root")
		}
		for _, blocked := range blockedLocalRoots {
			if root == blocked || strings.HasPrefix(root, blocked+string(filepath.Separator)) {
				return fmt.Errorf("local storage endpoint must not live under %s", blocked)
			}
		}
		config.Endpoint = root
		if config.Bucket == "" {
			config.Bucket = "local"
		}
		return nil
	}
	if config.Bucket == "" {
		return errors.New("bucket is required")
	}
	// endpoint 走与项目自有存储同一套 SSRF 判定（协议 + 解析后私网/保留段）。
	return storage.ValidateEndpointForProvider(ctx, config.Driver, config.Endpoint, config.Bucket)
}

func (s *StorageConfigService) Test(ctx context.Context, id uuid.UUID) error {
	var config model.StorageConfig
	if err := s.db.WithContext(ctx).First(&config, "id = ? AND enabled = true", id).Error; err != nil {
		return err
	}
	switch config.Driver {
	case "local":
		engine, err := storage.NewLocalStorage(config.Endpoint, "")
		if err != nil {
			return err
		}
		return engine.TestConnection(ctx)
	case "s3", "oss":
		if err := storage.ValidateEndpointForProvider(ctx, config.Driver, config.Endpoint, config.Bucket); err != nil {
			return err
		}
		if strings.TrimSpace(config.Bucket) == "" {
			return errors.New("bucket is required")
		}
		factory, err := storage.NewFactory(s.encrypter)
		if err != nil {
			return err
		}
		engine, err := factory.Build(ctx, config)
		if err != nil {
			return err
		}
		// 尝试连接测试：尝试列出对象（只取第一页，验证凭证和连通性）
		tester, ok := engine.(storage.ConnectionTester)
		if !ok {
			return nil // 引擎不支持连接测试，但构建成功即可认为配置正确
		}
		return tester.TestConnection(ctx)
	default:
		return errors.New("unsupported storage driver")
	}
}
func (s *StorageConfigService) Delete(ctx context.Context, id uuid.UUID) error {
	// 解绑守卫（Spec 08）：存储上仍有文件时拒绝删除并带上文件数。
	// 回收站里的记录也算——对象还在桶里，删掉配置就再也删不掉它们。
	var count int64
	if err := s.db.WithContext(ctx).Unscoped().Model(&model.Asset{}).
		Where("storage_config_id = ?", id).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("该存储上仍有 %d 个文件，请先删除或迁移后再删除配置", count)
	}
	return s.db.WithContext(ctx).Delete(&model.StorageConfig{}, "id = ?", id).Error
}
func (s *StorageConfigService) Invalidate(router interface{ Invalidate(uuid.UUID) }, id uuid.UUID) {
	if router != nil {
		router.Invalidate(id)
	}
}
func (s *StorageConfigService) Decrypt(ctx context.Context, id uuid.UUID) (map[string]string, error) {
	var config model.StorageConfig
	if err := s.db.WithContext(ctx).First(&config, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return security.DecryptCredentials(s.encrypter, id.String(), config.Credentials)
}
