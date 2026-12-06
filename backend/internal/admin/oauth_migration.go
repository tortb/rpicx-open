package admin

import (
	"context"
	"encoding/json"
	"errors"
	"log"

	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

// oauthFeatureMigration 是历史上把微信 / QQ 第三方登录配置放在「合规管理」feature_configs
// 里时的键 → oauth_configs.provider 的对应关系（Spec 17-3：四家登录统一由 /admin/oauth-configs 管理）。
var oauthFeatureMigration = map[string]string{
	"auth.oauth.wechat": "wechat",
	"auth.oauth.qq":     "qq",
}

// MigrateWeChatQQFeatureConfigs 把 feature_configs 里的微信 / QQ 配置搬到 oauth_configs。
//
// 这一步必须在 Go 里做、不能写成 SQL 迁移：两条链路的信封加密 AAD 不同
// （feature-config:<key> vs oauth-config:<行 ID>，见 security/envelope.go），
// 密文搬行只会解不开，只有解密后用新 AAD 重新加密才算迁移。
//
// 语义：
//   - 幂等：来源行不存在、或目标 provider 已存在时都跳过；重启不会重复搬。
//   - 不丢数据：先确认目标行写入成功，再删来源行；解密/写库任一步失败就保留原样并返回错误。
//   - 现网优先：oauth_configs 里已经配过同一个 provider 时不覆盖它的值，只记一条告警，
//     由管理员自己决定要不要回头清理旧的 feature_configs 行。
func MigrateWeChatQQFeatureConfigs(ctx context.Context, db *gorm.DB, encrypter *security.Encrypter) error {
	if db == nil || encrypter == nil {
		return errors.New("oauth config migration dependencies are required")
	}
	oauthConfigs, err := NewOAuthConfigService(db, encrypter)
	if err != nil {
		return err
	}
	for featureKey, provider := range oauthFeatureMigration {
		var source model.FeatureConfig
		if err := db.WithContext(ctx).Where("feature_key = ?", featureKey).First(&source).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				continue
			}
			return err
		}
		var target model.OAuthConfig
		err := db.WithContext(ctx).Where("provider = ?", provider).First(&target).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err == nil {
			log.Printf("spec17 oauth config migration: %s 已存在于 oauth_configs，保留 feature_configs/%s 不覆盖", provider, featureKey)
			continue
		}

		config := map[string]any{}
		if len(source.Config) > 0 {
			if err := json.Unmarshal(source.Config, &config); err != nil {
				return err
			}
		}
		secrets := map[string]string{}
		if len(source.EncryptedSecrets) > 0 {
			decrypted, decErr := security.DecryptCredentials(encrypter, "feature-config:"+featureKey, source.EncryptedSecrets)
			if decErr != nil {
				return decErr
			}
			secrets = decrypted
		}

		row := &model.OAuthConfig{
			Provider:    provider,
			ClientID:    stringValue(config["app_id"]),
			RedirectURL: stringValue(config["redirect_url"]),
			Enabled:     source.Enabled,
		}
		credentials := map[string]string{}
		if appSecret := secrets["app_secret"]; appSecret != "" {
			credentials["client_secret"] = appSecret
		}
		if err := oauthConfigs.Save(ctx, row, credentials); err != nil {
			return err
		}
		if err := db.WithContext(ctx).Delete(&model.FeatureConfig{}, "feature_key = ?", featureKey).Error; err != nil {
			return err
		}
		log.Printf("spec17 oauth config migration: %s 已从 %s 迁移到 oauth_configs", provider, featureKey)
	}
	return nil
}
