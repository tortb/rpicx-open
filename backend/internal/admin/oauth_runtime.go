package admin

import (
	"context"

	"github.com/rpicx-open/backend/internal/oauth"
)

type OAuthRuntime = oauth.RuntimeConfig

// Spec 17-3：微信 / QQ 的唯一真源是 oauth_configs（旧的 feature_configs 叠加逻辑已删除，
// 存量数据由 MigrateWeChatQQFeatureConfigs 在启动时搬过来）。

func (s *OAuthConfigService) Runtime(ctx context.Context) (OAuthRuntime, error) {
	var runtime OAuthRuntime
	items, err := s.List(ctx)
	if err != nil {
		return runtime, err
	}

	for _, config := range items {
		if !config.Enabled {
			continue
		}

		credentials, err := s.Credentials(ctx, config.ID)
		if err != nil {
			// 单个配置损坏不应阻断整个运行时（避免 API 启动失败），跳过该配置。
			continue
		}

		switch config.Provider {
		case "github":
			provider, err := oauth.NewGitHubProvider(oauth.GitHubConfig{
				ClientID:     config.ClientID,
				ClientSecret: credentials["client_secret"],
				RedirectURL:  config.RedirectURL,
			})
			if err != nil {
				continue
			}
			adapter := oauth.GithubAdapter{Provider: provider}
			runtime.GitHub, runtime.GitHubCallback = adapter, adapter
		case "google":
			provider, err := oauth.NewGoogleProvider(oauth.GoogleConfig{
				ClientID:     config.ClientID,
				ClientSecret: credentials["client_secret"],
				RedirectURL:  config.RedirectURL,
			})
			if err != nil {
				continue
			}
			adapter := oauth.GoogleAdapter{Provider: provider}
			runtime.Google, runtime.GoogleCallback = adapter, adapter
		case "wechat":
			provider, err := oauth.NewWeChatProvider(oauth.WeChatConfig{
				AppID:       config.ClientID,
				AppSecret:   credentials["client_secret"],
				RedirectURL: config.RedirectURL,
			})
			if err != nil {
				continue
			}
			adapter := oauth.WeChatAdapter{Provider: provider}
			runtime.WeChat, runtime.WeChatCallback = adapter, adapter
		case "qq":
			provider, err := oauth.NewQQProvider(oauth.QQConfig{
				AppID:       config.ClientID,
				AppSecret:   credentials["client_secret"],
				RedirectURL: config.RedirectURL,
			})
			if err != nil {
				continue
			}
			adapter := oauth.QQAdapter{Provider: provider}
			runtime.QQ, runtime.QQCallback = adapter, adapter
		default:
			continue
		}
	}

	return runtime, nil
}
