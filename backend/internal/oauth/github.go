package oauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

var (
	ErrInvalidState    = errors.New("invalid OAuth state")
	ErrInvalidCallback = errors.New("invalid OAuth callback")
)

type GitHubConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
	HTTPClient   *http.Client
}
type GitHubProvider struct {
	cfg    GitHubConfig
	client *http.Client
}
type StateStore interface {
	SaveState(state, verifier string) error
	ConsumeState(state string) (string, error)
}
type ExternalIdentity struct {
	Provider   string
	ProviderID string
	Email      string
	Name       string
	AvatarURL  string
	// EmailVerified 表示该邮箱由身份提供方明确断言为「已验证」。
	// 只有已验证邮箱才可用于匹配/自动注册站内账号（A1 修复）。
	EmailVerified bool
}

type Authorization struct {
	URL      string
	State    string
	Verifier string
}

// githubEmail 是 /user/emails 的单条记录，verified 决定该邮箱能否用于账号匹配。
type githubEmail struct {
	Email    string `json:"email"`
	Primary  bool   `json:"primary"`
	Verified bool   `json:"verified"`
}

func NewGitHubProvider(cfg GitHubConfig) (*GitHubProvider, error) {
	if strings.TrimSpace(cfg.ClientID) == "" || strings.TrimSpace(cfg.ClientSecret) == "" || strings.TrimSpace(cfg.RedirectURL) == "" {
		return nil, errors.New("GitHub OAuth configuration is incomplete")
	}
	client := cfg.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	return &GitHubProvider{cfg: cfg, client: client}, nil
}
func (p *GitHubProvider) Begin(store StateStore) (Authorization, error) {
	state, err := randomString(32)
	if err != nil {
		return Authorization{}, err
	}
	verifier, err := randomString(48)
	if err != nil {
		return Authorization{}, err
	}
	if err := store.SaveState(state, verifier); err != nil {
		return Authorization{}, err
	}
	query := url.Values{"client_id": {p.cfg.ClientID}, "redirect_uri": {p.cfg.RedirectURL}, "response_type": {"code"}, "scope": {"read:user user:email"}, "state": {state}, "code_challenge": {challenge(verifier)}, "code_challenge_method": {"S256"}}
	return Authorization{URL: "https://github.com/login/oauth/authorize?" + query.Encode(), State: state, Verifier: verifier}, nil
}
func (p *GitHubProvider) Callback(ctx context.Context, store StateStore, state, code string) (ExternalIdentity, error) {
	if strings.TrimSpace(state) == "" || strings.TrimSpace(code) == "" {
		return ExternalIdentity{}, ErrInvalidCallback
	}
	verifier, err := store.ConsumeState(state)
	if err != nil || verifier == "" {
		return ExternalIdentity{}, ErrInvalidState
	}
	token, err := p.exchangeCode(ctx, code, verifier)
	if err != nil {
		return ExternalIdentity{}, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/user", nil)
	if err != nil {
		return ExternalIdentity{}, err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Accept", "application/vnd.github+json")
	response, err := p.client.Do(request)
	if err != nil {
		return ExternalIdentity{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return ExternalIdentity{}, fmt.Errorf("GitHub user API returned %d", response.StatusCode)
	}
	var user struct {
		ID        int64  `json:"id"`
		Login     string `json:"login"`
		Name      string `json:"name"`
		AvatarURL string `json:"avatar_url"`
		Email     string `json:"email"`
	}
	if err := json.NewDecoder(response.Body).Decode(&user); err != nil {
		return ExternalIdentity{}, err
	}
	if user.ID == 0 {
		return ExternalIdentity{}, ErrInvalidCallback
	}
	email := strings.ToLower(strings.TrimSpace(user.Email))
	// A1 修复：/user 的 email 只是「账号公开邮箱」，是否已验证必须查 /user/emails。
	// GitHub 允许把任意地址（含他人邮箱）加进账号而不验证，若直接采信即可用同一
	// 邮箱接管站内已注册账号，因此只把命中已验证集合的邮箱标记为可信。
	addresses, fetchErr := p.emailAddresses(ctx, token)
	verifiedEmails := map[string]bool{}
	for _, address := range addresses {
		if address.Verified {
			verifiedEmails[strings.ToLower(strings.TrimSpace(address.Email))] = true
		}
	}
	if email == "" {
		for _, address := range addresses {
			if address.Primary && address.Verified {
				email = strings.ToLower(strings.TrimSpace(address.Email))
				break
			}
		}
		if email == "" {
			if fetchErr != nil {
				return ExternalIdentity{}, fetchErr
			}
			return ExternalIdentity{}, errors.New("verified primary GitHub email is required")
		}
	}
	_, emailVerified := verifiedEmails[email]
	return ExternalIdentity{Provider: "github", ProviderID: fmt.Sprint(user.ID), Email: email, Name: user.Name, AvatarURL: user.AvatarURL, EmailVerified: emailVerified}, nil
}
func (p *GitHubProvider) exchangeCode(ctx context.Context, code, verifier string) (string, error) {
	body := url.Values{"client_id": {p.cfg.ClientID}, "client_secret": {p.cfg.ClientSecret}, "code": {code}, "redirect_uri": {p.cfg.RedirectURL}, "code_verifier": {verifier}}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://github.com/login/oauth/access_token", strings.NewReader(body.Encode()))
	if err != nil {
		return "", err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := p.client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub token API returned %d", response.StatusCode)
	}
	var result struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return "", err
	}
	if result.AccessToken == "" {
		return "", errors.New("GitHub token exchange failed")
	}
	return result.AccessToken, nil
}

// emailAddresses 读取账号下全部邮箱及其 verified/primary 标记（scope 已在 Begin 中申请 user:email）。
func (p *GitHubProvider) emailAddresses(ctx context.Context, token string) ([]githubEmail, error) {
	request, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/user/emails", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Accept", "application/vnd.github+json")
	response, err := p.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub email API returned %d", response.StatusCode)
	}
	var emails []githubEmail
	if err := json.NewDecoder(response.Body).Decode(&emails); err != nil {
		return nil, err
	}
	return emails, nil
}
func randomString(size int) (string, error) {
	data := make([]byte, size)
	if _, err := io.ReadFull(rand.Reader, data); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data), nil
}
func challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
