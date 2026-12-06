package admin

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

var ErrFeatureUnavailable = errors.New("feature is not enabled or configured")

type FeatureConfigService struct {
	db        *gorm.DB
	encrypter *security.Encrypter
}

func NewFeatureConfigService(db *gorm.DB, encrypter *security.Encrypter) (*FeatureConfigService, error) {
	if db == nil || encrypter == nil {
		return nil, errors.New("feature config dependencies are required")
	}
	return &FeatureConfigService{db: db, encrypter: encrypter}, nil
}

func (s *FeatureConfigService) List(ctx context.Context) ([]model.FeatureConfig, error) {
	var configs []model.FeatureConfig
	err := s.db.WithContext(ctx).Select("id", "feature_key", "enabled", "config", "updated_by", "updated_at").Order("feature_key").Find(&configs).Error
	return configs, err
}

func (s *FeatureConfigService) Get(ctx context.Context, key string) (model.FeatureConfig, map[string]string, error) {
	var config model.FeatureConfig
	if err := s.db.WithContext(ctx).Where("feature_key = ?", key).First(&config).Error; err != nil {
		return config, nil, err
	}
	var secrets map[string]string
	if len(config.EncryptedSecrets) > 0 {
		var err error
		secrets, err = security.DecryptCredentials(s.encrypter, "feature-config:"+key, config.EncryptedSecrets)
		if err != nil {
			return config, nil, err
		}
	}
	return config, secrets, nil
}

func (s *FeatureConfigService) Save(ctx context.Context, key string, enabled bool, config json.RawMessage, secrets map[string]string, actor *uuid.UUID) error {
	key = strings.TrimSpace(key)
	if !validFeatureKey(key) {
		return errors.New("unsupported feature key")
	}
	if len(config) > 0 && !json.Valid(config) {
		return errors.New("invalid feature config")
	}
	if len(config) > 0 {
		var object map[string]json.RawMessage
		if err := json.Unmarshal(config, &object); err != nil || object == nil {
			return errors.New("feature config must be a JSON object")
		}
	}
	if len(config) == 0 {
		config = json.RawMessage(`{}`)
	}
	var existing model.FeatureConfig
	err := s.db.WithContext(ctx).Where("feature_key = ?", key).First(&existing).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		existing.ID = uuid.New()
		existing.FeatureKey = key
	}
	// 有效凭证：本次提交的明文，或编辑既有配置时沿用库中已加密的旧凭证。
	// 校验必须基于明文（凭证存在性无法从密文判断），否则"编辑非敏感字段"会误判为缺凭证。
	effectiveSecrets := map[string]string{}
	if secrets != nil {
		for _, value := range secrets {
			if strings.TrimSpace(value) == "" {
				return errors.New("secret values must not be empty")
			}
		}
		enc, err := security.EncryptCredentials(s.encrypter, "feature-config:"+key, secrets)
		if err != nil {
			return err
		}
		existing.EncryptedSecrets = enc
		effectiveSecrets = secrets
	} else if len(existing.EncryptedSecrets) > 0 {
		decrypted, err := security.DecryptCredentials(s.encrypter, "feature-config:"+key, existing.EncryptedSecrets)
		if err != nil {
			return err
		}
		effectiveSecrets = decrypted
	}
	if err := validateFeatureConfig(ctx, key, enabled, config, effectiveSecrets); err != nil {
		return err
	}
	existing.Enabled, existing.Config, existing.UpdatedBy = enabled, datatypes.JSON(config), actor
	return s.db.WithContext(ctx).Save(&existing).Error
}

func (s *FeatureConfigService) Delete(ctx context.Context, key string) error {
	return s.db.WithContext(ctx).Where("feature_key = ?", key).Delete(&model.FeatureConfig{}).Error
}

// Available 表示某能力"已启用且凭证/配置完整"：未配置服务商凭证时返回 false，
// 调用方据此拒绝请求（而不是用空凭证发起真实调用）。
func (s *FeatureConfigService) Available(ctx context.Context, key string) bool {
	config, secrets, err := s.Get(ctx, key)
	if err != nil || !config.Enabled {
		return false
	}
	return validateFeatureConfig(ctx, key, true, json.RawMessage(config.Config), secrets) == nil
}

// featureKeys 是全部受支持的能力键（管理后台与校验共用）。
// 第三方登录由 oauth_configs 统一管理，不在此表。
var featureKeys = []string{"auth.sms"}

func validFeatureKey(key string) bool {
	for _, candidate := range featureKeys {
		if candidate == key {
			return true
		}
	}
	return false
}

// validateFeatureConfig 校验"启用"状态下的配置与凭证是否齐备。
// 未启用（enabled=false）时一律允许保存，便于管理员先关停、再补齐配置。
// 会主动出网的 endpoint 需通过 SSRF 校验（服务端仍会以该地址发起请求，不能让配置指向内网）。
func validateFeatureConfig(ctx context.Context, key string, enabled bool, raw json.RawMessage, secrets map[string]string) error {
	if !enabled {
		return nil
	}
	config := map[string]any{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &config); err != nil {
			return errors.New("invalid feature config")
		}
	}
	hasSecret := func(names ...string) bool {
		for _, name := range names {
			if strings.TrimSpace(secrets[name]) != "" {
				return true
			}
		}
		return false
	}
	switch key {
	case "auth.sms":
		switch strings.ToLower(stringValue(config["provider"])) {
		case "aliyun":
			if !hasSecret("access_key_id", "access_key") || !hasSecret("access_key_secret", "secret_key") {
				return errors.New("阿里云短信需配置 AccessKey ID 与 AccessKey Secret")
			}
		case "tencent":
			if !hasSecret("secret_id") || !hasSecret("secret_key") || !hasSecret("app_id") {
				return errors.New("腾讯云短信需配置 SecretId、SecretKey 与短信应用 ID")
			}
		default:
			return errors.New("短信服务商不支持：仅支持 aliyun / tencent")
		}
		if stringValue(config["sign_name"]) == "" || stringValue(config["template_id"]) == "" {
			return errors.New("短信签名与模板 ID 均为必填")
		}
	}
	return nil
}

func stringValue(value any) string {
	text, _ := value.(string)
	return strings.TrimSpace(text)
}
