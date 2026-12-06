package admin

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

// Spec 17-3：微信 / QQ 的唯一真源改成 oauth_configs，运行时不再叠加 feature_configs。
// 这两条测试锁住两件事：
//   1) /admin/oauth-configs 里配的微信 / QQ 能直接装载 provider（后台保存即生效）；
//   2) 旧的 feature_configs 数据被搬到 oauth_configs 后，AppID / AppSecret / 回调地址 / 启用态
//      都等价，且密文是真的换过 AAD 重新加密过（能解出原 AppSecret）。
//
// sqlite 不支持 gen_random_uuid()，按本包既有测试惯例手工建表。

func newOAuthMigrationDB(t *testing.T) (*gorm.DB, *security.Encrypter) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE feature_configs (id BLOB PRIMARY KEY, feature_key TEXT NOT NULL UNIQUE, enabled BOOLEAN NOT NULL, config JSON, encrypted_secrets BLOB, updated_by BLOB, updated_at DATETIME)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE oauth_configs (id BLOB PRIMARY KEY, provider TEXT NOT NULL UNIQUE, client_id TEXT NOT NULL, redirect_url TEXT NOT NULL, credentials JSON NOT NULL, enabled BOOLEAN NOT NULL, created_at DATETIME, updated_at DATETIME)`).Error; err != nil {
		t.Fatal(err)
	}
	encrypter, err := security.NewEncrypter([]byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	return db, encrypter
}

// seedLegacyOAuthFeatureConfig 按旧「合规管理」页面的存储方式写一行 feature_configs：
// config 里放 app_id / redirect_url，凭证用 feature-config:<key> 作 AAD 加密。
func seedLegacyOAuthFeatureConfig(t *testing.T, db *gorm.DB, encrypter *security.Encrypter, featureKey, appID, appSecret string, enabled bool) {
	t.Helper()
	secrets, err := security.EncryptCredentials(encrypter, "feature-config:"+featureKey, map[string]string{"app_secret": appSecret})
	if err != nil {
		t.Fatal(err)
	}
	row := model.FeatureConfig{
		ID:               uuid.New(),
		FeatureKey:       featureKey,
		Enabled:          enabled,
		Config:           datatypes.JSON([]byte(`{"app_id":"` + appID + `","redirect_url":"https://example.test/callback"}`)),
		EncryptedSecrets: secrets,
	}
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
}

func TestMigrateWeChatQQFeatureConfigsMovesLegacyRows(t *testing.T) {
	ctx := context.Background()
	db, encrypter := newOAuthMigrationDB(t)
	oauthConfigs, err := NewOAuthConfigService(db, encrypter)
	if err != nil {
		t.Fatal(err)
	}
	seedLegacyOAuthFeatureConfig(t, db, encrypter, "auth.oauth.wechat", "wx-app-id", "wx-secret", true)
	seedLegacyOAuthFeatureConfig(t, db, encrypter, "auth.oauth.qq", "qq-app-id", "qq-secret", false)

	if err := MigrateWeChatQQFeatureConfigs(ctx, db, encrypter); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	var rows []model.OAuthConfig
	if err := db.Order("provider").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected wechat + qq in oauth_configs, got %d rows", len(rows))
	}
	byProvider := map[string]model.OAuthConfig{}
	for _, row := range rows {
		byProvider[row.Provider] = row
	}
	wechat := byProvider["wechat"]
	if wechat.ClientID != "wx-app-id" || wechat.RedirectURL != "https://example.test/callback" || !wechat.Enabled {
		t.Fatalf("wechat config not carried over faithfully: %+v", wechat)
	}
	qq := byProvider["qq"]
	if qq.ClientID != "qq-app-id" || qq.Enabled {
		t.Fatalf("qq enabled state must stay disabled: %+v", qq)
	}
	// 密文换过 AAD：用 oauth-config:<行 ID> 解得开、且解出来就是原来的 AppSecret。
	secrets, err := oauthConfigs.Credentials(ctx, wechat.ID)
	if err != nil {
		t.Fatalf("decrypt migrated secret: %v", err)
	}
	if secrets["client_secret"] != "wx-secret" {
		t.Fatalf("migrated app_secret mismatch, got %q", secrets["client_secret"])
	}

	// 来源行在目标确认写入后才删除，避免迁移中途失败两头都没有。
	var left int64
	if err := db.Model(&model.FeatureConfig{}).Where("feature_key IN ?", []string{"auth.oauth.wechat", "auth.oauth.qq"}).Count(&left).Error; err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Fatalf("legacy feature_configs rows should be removed after a successful move, left=%d", left)
	}

	// 幂等：重启不会重复搬迁、也不会报错。
	if err := MigrateWeChatQQFeatureConfigs(ctx, db, encrypter); err != nil {
		t.Fatalf("second migrate must be a no-op: %v", err)
	}
	if err := db.Model(&model.OAuthConfig{}).Count(&left).Error; err != nil {
		t.Fatal(err)
	}
	if left != 2 {
		t.Fatalf("re-running migration must not duplicate providers, count=%d", left)
	}
}

func TestMigrateWeChatQQFeatureConfigsKeepsExistingProvider(t *testing.T) {
	ctx := context.Background()
	db, encrypter := newOAuthMigrationDB(t)
	oauthConfigs, err := NewOAuthConfigService(db, encrypter)
	if err != nil {
		t.Fatal(err)
	}
	// 现网已经在 /admin/oauth-configs 配过微信：迁移不得覆盖它。
	if err := oauthConfigs.Save(ctx, &model.OAuthConfig{
		Provider: "wechat", ClientID: "current-app-id", RedirectURL: "https://live.example.test/cb", Enabled: true,
	}, map[string]string{"client_secret": "current-secret"}); err != nil {
		t.Fatal(err)
	}
	seedLegacyOAuthFeatureConfig(t, db, encrypter, "auth.oauth.wechat", "old-app-id", "old-secret", true)

	if err := MigrateWeChatQQFeatureConfigs(ctx, db, encrypter); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	var stored model.OAuthConfig
	if err := db.First(&stored, "provider = ?", "wechat").Error; err != nil {
		t.Fatal(err)
	}
	if stored.ClientID != "current-app-id" {
		t.Fatalf("existing oauth_configs row was overwritten: %+v", stored)
	}
	var legacy int64
	if err := db.Model(&model.FeatureConfig{}).Where("feature_key = ?", "auth.oauth.wechat").Count(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	if legacy != 1 {
		t.Fatalf("source row must be kept when the target already exists, count=%d", legacy)
	}
}

// 运行时只认 oauth_configs：旧的 feature_configs 键不再影响装载结果。
func TestRuntimeReadsWeChatAndQQFromOAuthConfigs(t *testing.T) {
	ctx := context.Background()
	db, encrypter := newOAuthMigrationDB(t)
	oauthConfigs, err := NewOAuthConfigService(db, encrypter)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := oauthConfigs.Runtime(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.WeChat != nil || runtime.QQ != nil {
		t.Fatal("no provider should be loaded from an empty oauth_configs table")
	}

	if err := oauthConfigs.Save(ctx, &model.OAuthConfig{
		Provider: "wechat", ClientID: "wx-app-id", RedirectURL: "https://example.test/callback", Enabled: true,
	}, map[string]string{"client_secret": "wx-secret"}); err != nil {
		t.Fatal(err)
	}
	runtime, err = oauthConfigs.Runtime(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.WeChat == nil || runtime.WeChatCallback == nil {
		t.Fatal("wechat provider must load from oauth_configs")
	}
	if runtime.QQ != nil {
		t.Fatal("qq stays unloaded until it is configured")
	}
}
