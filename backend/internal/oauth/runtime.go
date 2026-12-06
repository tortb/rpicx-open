package oauth

import (
	"context"
	"sync"
)

type Runtime struct {
	mu             sync.RWMutex
	github         Provider
	githubCallback CallbackProvider
	google         Provider
	googleCallback CallbackProvider
	wechat         Provider
	wechatCallback CallbackProvider
	qq             Provider
	qqCallback     CallbackProvider
}

func NewRuntime() *Runtime { return &Runtime{} }
func (r *Runtime) Set(config RuntimeConfig) {
	r.mu.Lock()
	r.github, r.githubCallback = config.GitHub, config.GitHubCallback
	r.google, r.googleCallback = config.Google, config.GoogleCallback
	r.wechat, r.wechatCallback = config.WeChat, config.WeChatCallback
	r.qq, r.qqCallback = config.QQ, config.QQCallback
	r.mu.Unlock()
}

type RuntimeConfig struct {
	GitHub         Provider
	GitHubCallback CallbackProvider
	Google         Provider
	GoogleCallback CallbackProvider
	WeChat         Provider
	WeChatCallback CallbackProvider
	QQ             Provider
	QQCallback     CallbackProvider
}

// Provider 按名称返回已装载的第三方登录提供者。未配置的能力返回 (nil, nil)，
// 调用方据此判定该登录方式不可用。
func (r *Runtime) Provider(name string) (Provider, CallbackProvider) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	switch name {
	case "github":
		return r.github, r.githubCallback
	case "google":
		return r.google, r.googleCallback
	case "wechat":
		return r.wechat, r.wechatCallback
	case "qq":
		return r.qq, r.qqCallback
	}
	return nil, nil
}

type RuntimeLoader interface {
	Runtime(context.Context) (RuntimeConfig, error)
}
