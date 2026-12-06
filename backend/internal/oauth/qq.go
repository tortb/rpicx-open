package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// QQConfig 是 QQ 互联「网站应用」OAuth 配置。
// 注意：QQ 授权不返回邮箱，注册完成流程需由调用方补充邮箱。
type QQConfig struct {
	AppID       string
	AppSecret   string
	RedirectURL string
	HTTPClient  *http.Client
	AuthURL     string
	TokenURL    string
	OpenIDURL   string
	UserInfoURL string
}

type QQProvider struct {
	cfg    QQConfig
	client *http.Client
}

func NewQQProvider(cfg QQConfig) (*QQProvider, error) {
	if strings.TrimSpace(cfg.AppID) == "" || strings.TrimSpace(cfg.AppSecret) == "" || strings.TrimSpace(cfg.RedirectURL) == "" {
		return nil, errors.New("QQ OAuth configuration is incomplete")
	}
	if cfg.AuthURL == "" {
		cfg.AuthURL = "https://graph.qq.com/oauth2.0/authorize"
	}
	if cfg.TokenURL == "" {
		cfg.TokenURL = "https://graph.qq.com/oauth2.0/token"
	}
	if cfg.OpenIDURL == "" {
		cfg.OpenIDURL = "https://graph.qq.com/oauth2.0/me"
	}
	if cfg.UserInfoURL == "" {
		cfg.UserInfoURL = "https://graph.qq.com/user/get_user_info"
	}
	client := cfg.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	return &QQProvider{cfg: cfg, client: client}, nil
}

// Begin QQ 不支持 PKCE：state 用于防 CSRF，verifier 仅用于满足 StateStore 契约。
func (p *QQProvider) Begin(store StateStore) (Authorization, error) {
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
	query := url.Values{"response_type": {"code"}, "client_id": {p.cfg.AppID}, "redirect_uri": {p.cfg.RedirectURL}, "state": {state}, "scope": {"get_user_info"}}
	return Authorization{URL: p.cfg.AuthURL + "?" + query.Encode(), State: state, Verifier: verifier}, nil
}

func (p *QQProvider) Callback(ctx context.Context, store StateStore, state, code string) (ExternalIdentity, error) {
	if strings.TrimSpace(state) == "" || strings.TrimSpace(code) == "" {
		return ExternalIdentity{}, ErrInvalidCallback
	}
	if _, err := store.ConsumeState(state); err != nil {
		return ExternalIdentity{}, ErrInvalidState
	}
	accessToken, err := p.exchangeCode(ctx, code)
	if err != nil {
		return ExternalIdentity{}, err
	}
	openID, err := p.openID(ctx, accessToken)
	if err != nil {
		return ExternalIdentity{}, err
	}
	query := url.Values{"access_token": {accessToken}, "oauth_consumer_key": {p.cfg.AppID}, "openid": {openID}}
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
		return ExternalIdentity{}, fmt.Errorf("QQ userinfo returned %d", response.StatusCode)
	}
	var user struct {
		Ret          int    `json:"ret"`
		Msg          string `json:"msg"`
		Nickname     string `json:"nickname"`
		FigureURLQQ2 string `json:"figureurl_qq_2"`
	}
	if err := json.NewDecoder(response.Body).Decode(&user); err != nil {
		return ExternalIdentity{}, err
	}
	if user.Ret != 0 {
		return ExternalIdentity{}, fmt.Errorf("QQ userinfo rejected: %s", user.Msg)
	}
	return ExternalIdentity{Provider: "qq", ProviderID: openID, Name: user.Nickname, AvatarURL: user.FigureURLQQ2}, nil
}

func (p *QQProvider) exchangeCode(ctx context.Context, code string) (string, error) {
	query := url.Values{"grant_type": {"authorization_code"}, "client_id": {p.cfg.AppID}, "client_secret": {p.cfg.AppSecret}, "code": {code}, "redirect_uri": {p.cfg.RedirectURL}, "fmt": {"json"}}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, p.cfg.TokenURL+"?"+query.Encode(), nil)
	if err != nil {
		return "", err
	}
	response, err := p.client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("QQ token API returned %d", response.StatusCode)
	}
	var result struct {
		AccessToken string `json:"access_token"`
		Error       int    `json:"error"`
		ErrorDesc   string `json:"error_description"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return "", err
	}
	if result.Error != 0 || result.AccessToken == "" {
		return "", fmt.Errorf("QQ token exchange failed: %s", result.ErrorDesc)
	}
	return result.AccessToken, nil
}

func (p *QQProvider) openID(ctx context.Context, accessToken string) (string, error) {
	query := url.Values{"access_token": {accessToken}, "fmt": {"json"}, "unionid": {"1"}}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, p.cfg.OpenIDURL+"?"+query.Encode(), nil)
	if err != nil {
		return "", err
	}
	response, err := p.client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("QQ openid API returned %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return "", err
	}
	var result struct {
		OpenID  string `json:"openid"`
		UnionID string `json:"unionid"`
	}
	if err := json.Unmarshal(stripJSONP(body), &result); err != nil {
		return "", err
	}
	// unionid 需应用开通跨应用数据，未返回时回退到 openid（同一应用内稳定）。
	providerID := result.UnionID
	if providerID == "" {
		providerID = result.OpenID
	}
	if providerID == "" {
		return "", ErrInvalidCallback
	}
	return providerID, nil
}

// stripJSONP 兼容 QQ 在部分接口返回 `callback( {...} );` 包裹的 JSON。
func stripJSONP(body []byte) []byte {
	text := strings.TrimSpace(string(body))
	if start := strings.IndexByte(text, '{'); start >= 0 {
		if end := strings.LastIndexByte(text, '}'); end > start {
			return []byte(text[start : end+1])
		}
	}
	return body
}
