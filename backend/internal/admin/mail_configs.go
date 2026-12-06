package admin

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/mail"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

type MailConfigService struct {
	db        *gorm.DB
	encrypter *security.Encrypter
}

func NewMailConfigService(db *gorm.DB, encrypter *security.Encrypter) (*MailConfigService, error) {
	if db == nil || encrypter == nil {
		return nil, errors.New("db and encrypter are required")
	}
	return &MailConfigService{db: db, encrypter: encrypter}, nil
}

func (s *MailConfigService) List(ctx context.Context) ([]model.MailConfig, error) {
	var configs []model.MailConfig
	if err := s.db.WithContext(ctx).Order("created_at DESC").Find(&configs).Error; err != nil {
		return nil, err
	}
	return configs, nil
}

func (s *MailConfigService) Save(ctx context.Context, cfg *model.MailConfig, password string) error {
	if cfg.Provider == "" || cfg.Host == "" || cfg.FromAddress == "" {
		return errors.New("provider, host, and from_address are required")
	}
	// SMTP 主机由服务端发起连接，与存储 endpoint 同口径做 SSRF 收敛：
	// 要求解析结果为公网地址，避免把发信流量指向内网/元数据服务。
	if err := security.ValidateExternalHost(ctx, cfg.Host); err != nil {
		return fmt.Errorf("SMTP 主机不合法：%w", err)
	}
	if cfg.ID == uuid.Nil {
		cfg.ID = uuid.New()
	}
	if password != "" {
		enc, err := security.EncryptCredentials(s.encrypter, "mail-config:"+cfg.ID.String(), map[string]string{"password": password})
		if err != nil {
			return fmt.Errorf("encrypt mail credentials: %w", err)
		}
		cfg.Credentials = enc
	} else {
		var old model.MailConfig
		if err := s.db.WithContext(ctx).First(&old, "id = ?", cfg.ID).Error; err == nil {
			cfg.Credentials = old.Credentials
		}
	}
	return s.db.WithContext(ctx).Save(cfg).Error
}

func (s *MailConfigService) Delete(ctx context.Context, id uuid.UUID) error {
	res := s.db.WithContext(ctx).Delete(&model.MailConfig{}, "id = ?", id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errors.New("mail config not found")
	}
	return nil
}

func (s *MailConfigService) Credentials(ctx context.Context, id uuid.UUID) (map[string]string, error) {
	var cfg model.MailConfig
	if err := s.db.WithContext(ctx).First(&cfg, "id = ?", id).Error; err != nil {
		return nil, err
	}
	if len(cfg.Credentials) == 0 {
		return map[string]string{}, nil
	}
	return security.DecryptCredentials(s.encrypter, "mail-config:"+id.String(), cfg.Credentials)
}

// Test sends a test email using the stored configuration.
func (s *MailConfigService) Test(ctx context.Context, id uuid.UUID, toEmail string) error {
	var cfg model.MailConfig
	if err := s.db.WithContext(ctx).First(&cfg, "id = ?", id).Error; err != nil {
		return fmt.Errorf("mail config not found: %w", err)
	}
	// 覆盖历史数据：早于上述校验写入的配置也可能指向内网
	if err := security.ValidateExternalHost(ctx, cfg.Host); err != nil {
		return fmt.Errorf("SMTP 主机不合法：%w", err)
	}
	creds, err := s.Credentials(ctx, id)
	if err != nil {
		return fmt.Errorf("decrypt credentials: %w", err)
	}
	provider, err := mail.NewSMTPProvider(mail.Config{
		Host: cfg.Host, Port: cfg.Port, Username: cfg.Username,
		Password: creds["password"], FromAddr: cfg.FromAddress,
		FromName: cfg.FromName, UseTLS: cfg.UseTLS,
	})
	if err != nil {
		return fmt.Errorf("create smtp provider: %w", err)
	}
	return provider.Send(ctx, mail.Message{
		To: toEmail, Subject: "rpicx-open 邮件测试",
		HTMLBody: `<p style="font-family:sans-serif">如果你收到这封邮件，说明你的 SMTP 配置正确 ✅</p>`,
	})
}

// Runtime loads the first enabled mail config for use by email-code services.
func (s *MailConfigService) Runtime(ctx context.Context) (mail.Provider, error) {
	var cfgs []model.MailConfig
	if err := s.db.WithContext(ctx).Where("enabled = true").Limit(1).Find(&cfgs).Error; err != nil {
		return nil, err
	}
	if len(cfgs) == 0 {
		return nil, errors.New("no enabled mail config")
	}
	cfg := cfgs[0]
	creds, err := s.Credentials(ctx, cfg.ID)
	if err != nil {
		return nil, fmt.Errorf("mail runtime credentials: %w", err)
	}
	return mail.NewSMTPProvider(mail.Config{
		Host: cfg.Host, Port: cfg.Port, Username: cfg.Username,
		Password: creds["password"], FromAddr: cfg.FromAddress,
		FromName: cfg.FromName, UseTLS: cfg.UseTLS,
	})
}
