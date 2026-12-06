package admin

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

type OAuthConfigService struct {
	db        *gorm.DB
	encrypter *security.Encrypter
}

func NewOAuthConfigService(db *gorm.DB, encrypter *security.Encrypter) (*OAuthConfigService, error) {
	if db == nil || encrypter == nil {
		return nil, errors.New("oauth config dependencies are required")
	}
	return &OAuthConfigService{db: db, encrypter: encrypter}, nil
}
func (s *OAuthConfigService) List(ctx context.Context) ([]model.OAuthConfig, error) {
	var items []model.OAuthConfig
	err := s.db.WithContext(ctx).Order("provider").Find(&items).Error
	return items, err
}
func (s *OAuthConfigService) Save(ctx context.Context, config *model.OAuthConfig, credentials map[string]string) error {
	config.Provider = strings.ToLower(strings.TrimSpace(config.Provider))
	switch config.Provider {
	case "github", "google", "wechat", "qq":
	default:
		return errors.New("unsupported OAuth provider")
	}
	if config.ID == uuid.Nil {
		config.ID = uuid.New()
	} else if credentials == nil || strings.TrimSpace(credentials["client_secret"]) == "" {
		// 编辑现有配置且未提交新的 client_secret：复用已加密的旧凭据，
		// 避免空密钥覆盖导致配置失效。
		var existing model.OAuthConfig
		if err := s.db.WithContext(ctx).First(&existing, "id = ?", config.ID).Error; err == nil {
			config.Credentials = existing.Credentials
			return s.db.WithContext(ctx).Save(config).Error
		}
	}
	encrypted, err := security.EncryptCredentials(s.encrypter, "oauth-config:"+config.ID.String(), credentials)
	if err != nil {
		return err
	}
	config.Credentials = encrypted
	return s.db.WithContext(ctx).Save(config).Error
}
func (s *OAuthConfigService) Delete(ctx context.Context, id uuid.UUID) error {
	return s.db.WithContext(ctx).Delete(&model.OAuthConfig{}, "id = ?", id).Error
}
func (s *OAuthConfigService) Credentials(ctx context.Context, id uuid.UUID) (map[string]string, error) {
	var config model.OAuthConfig
	if err := s.db.WithContext(ctx).First(&config, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return security.DecryptCredentials(s.encrypter, "oauth-config:"+id.String(), config.Credentials)
}
