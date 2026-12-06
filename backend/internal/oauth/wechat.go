package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// WeChatConfig 是微信开放平台「网站应用」OAuth 配置。
// 注意：微信授权不返回邮箱，注册完成流程需由调用方补充邮箱（见 PendingIdentityStore）。
type WeChatConfig struct {
	AppID       string
	AppSecret   string
	RedirectURL string
	HTTPClient  *http.Client
	AuthURL     string
	TokenURL    string
	UserInfoURL string
}

type WeChatProvider struct {
	cfg    WeChatConfig
	client *http.Client
}

func NewWeChatProvider(cfg WeChatConfig) (*WeChatProvider, error) {
	if strings.TrimSpace(cfg.AppID) == "" || strings.TrimSpace(cfg.AppSecret) == "" || strings.TrimSpace(cfg.RedirectURL) == "" {
		return nil, errors.New("WeChat OAuth configuration is incomplete")
	}
	if cfg.AuthURL == "" {
		cfg.AuthURL = "https://open.weixin.qq.com/connect/qrconnect"
	}
	if cfg.TokenURL == "" {
		cfg.TokenURL = "https://api.weixin.qq.com/sns/oauth2/access_token"
	}
	if cfg.UserInfoURL == "" {
		cfg.UserInfoURL = "https://api.weixin.qq.com/sns/userinfo"
	}
	client := cfg.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	return &WeChatProvider{cfg: cfg, client: client}, nil
}

// Begin 微信不支持 PKCE：state 用于防 CSRF，verifier 仅用于满足 StateStore 契约。
func (p *WeChatProvider) Begin(store StateStore) (Authorization, error) {
	state, err := randomString(32)
	if err != nil {
		return Authorization{}, err
	}
	verifier, err := randomString(32)
	if err != nil {
		return Authorization{}, err
	}
	if err := store.SaveState(state, verifier); err != nil {
		return Authorization{}, err
	}
	query := url.Values{"appid": {p.cfg.AppID}, "redirect_uri": {p.cfg.RedirectURL}, "response_type": {"code"}, "scope": {"snsapi_login"}, "state": {state}}
	return Authorization{URL: p.cfg.AuthURL + "?" + query.Encode() + "#wechat_redirect", State: state, Verifier: verifier}, nil
}

func (p *WeChatProvider) Callback(ctx context.Context, store StateStore, state, code string) (ExternalIdentity, error) {
	if strings.TrimSpace(state) == "" || strings.TrimSpace(code) == "" {
		return ExternalIdentity{}, ErrInvalidCallback
	}
	if _, err := store.ConsumeState(state); err != nil {
		return ExternalIdentity{}, ErrInvalidState
	}
	token, err := p.exchangeCode(ctx, code)
	if err != nil {
		return ExternalIdentity{}, err
	}
	query := url.Values{"access_token": {token.AccessToken}, "openid": {token.OpenID}, "lang": {"zh_CN"}}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, p.cfg.UserInfoURL+"?"+query.Encode(), nil)
	if err != nil {
		return ExternalIdentity{}, err
	}
	response, err := p.client.Do(request)
	if err != nil {
		return ExternalIdentity{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return ExternalIdentity{}, fmt.Errorf("WeChat userinfo returned %d", response.StatusCode)
	}
	var user struct {
		OpenID     string `json:"openid"`
		UnionID    string `json:"unionid"`
		Nickname   string `json:"nickname"`
		HeadImgURL string `json:"headimgurl"`
		ErrCode    int    `json:"errcode"`
		ErrMsg     string `json:"errmsg"`
	}
	if err := json.NewDecoder(response.Body).Decode(&user); err != nil {
		return ExternalIdentity{}, err
	}
	if user.ErrCode != 0 {
		return ExternalIdentity{}, fmt.Errorf("WeChat userinfo rejected: %s", user.ErrMsg)
	}
	providerID := user.UnionID
	if providerID == "" {
		providerID = user.OpenID
	}
	if providerID == "" {
		return ExternalIdentity{}, ErrInvalidCallback
	}
	return ExternalIdentity{Provider: "wechat", ProviderID: providerID, Name: user.Nickname, AvatarURL: user.HeadImgURL}, nil
}

type wechatToken struct {
	AccessToken string `json:"access_token"`
	OpenID      string `json:"openid"`
	UnionID     string `json:"unionid"`
	ErrCode     int    `json:"errcode"`
	ErrMsg      string `json:"errmsg"`
}

func (p *WeChatProvider) exchangeCode(ctx context.Context, code string) (wechatToken, error) {
	query := url.Values{"appid": {p.cfg.AppID}, "secret": {p.cfg.AppSecret}, "code": {code}, "grant_type": {"authorization_code"}}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, p.cfg.TokenURL+"?"+query.Encode(), nil)
	if err != nil {
		return wechatToken{}, err
	}
	response, err := p.client.Do(request)
	if err != nil {
		return wechatToken{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return wechatToken{}, fmt.Errorf("WeChat token API returned %d", response.StatusCode)
	}
	var result wechatToken
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return wechatToken{}, err
	}
	if result.ErrCode != 0 || result.AccessToken == "" || result.OpenID == "" {
		return wechatToken{}, fmt.Errorf("WeChat token exchange failed: %s", result.ErrMsg)
	}
	return result, nil
}
