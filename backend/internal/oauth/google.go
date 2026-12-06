package oauth

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var ErrInvalidGoogleToken = errors.New("invalid Google identity token")

type GoogleConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
	HTTPClient   *http.Client
	TokenURL     string
	UserInfoURL  string
	JWKSURL      string
}
type GoogleProvider struct {
	cfg    GoogleConfig
	client *http.Client
}
type GoogleIdentity struct {
	ProviderID    string
	Email         string
	Name          string
	AvatarURL     string
	EmailVerified bool
}

type googleIDClaims struct {
	Sub           string      `json:"sub"`
	Email         string      `json:"email"`
	Name          string      `json:"name"`
	Picture       string      `json:"picture"`
	EmailVerified bool        `json:"email_verified"`
	Aud           interface{} `json:"aud"`
	Iss           string      `json:"iss"`
	Exp           int64       `json:"exp"`
	Iat           int64       `json:"iat"`
}
type googleJWK struct {
	Kid string `json:"kid"`
	Kty string `json:"kty"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
}
type googleJWKS struct {
	Keys []googleJWK `json:"keys"`
}

func NewGoogleProvider(cfg GoogleConfig) (*GoogleProvider, error) {
	if strings.TrimSpace(cfg.ClientID) == "" || strings.TrimSpace(cfg.ClientSecret) == "" || strings.TrimSpace(cfg.RedirectURL) == "" {
		return nil, errors.New("Google OAuth configuration is incomplete")
	}
	if cfg.TokenURL == "" {
		cfg.TokenURL = "https://oauth2.googleapis.com/token"
	}
	if cfg.UserInfoURL == "" {
		cfg.UserInfoURL = "https://openidconnect.googleapis.com/v1/userinfo"
	}
	if cfg.JWKSURL == "" {
		cfg.JWKSURL = "https://www.googleapis.com/oauth2/v3/certs"
	}
	client := cfg.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	return &GoogleProvider{cfg: cfg, client: client}, nil
}
func (p *GoogleProvider) Begin(store StateStore) (Authorization, error) {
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
	query := url.Values{"client_id": {p.cfg.ClientID}, "redirect_uri": {p.cfg.RedirectURL}, "response_type": {"code"}, "scope": {"openid email profile"}, "state": {state}, "code_challenge": {challenge(verifier)}, "code_challenge_method": {"S256"}, "access_type": {"offline"}}
	return Authorization{URL: "https://accounts.google.com/o/oauth2/v2/auth?" + query.Encode(), State: state, Verifier: verifier}, nil
}
func (p *GoogleProvider) Callback(ctx context.Context, store StateStore, state, code string) (GoogleIdentity, error) {
	if strings.TrimSpace(state) == "" || strings.TrimSpace(code) == "" {
		return GoogleIdentity{}, ErrInvalidCallback
	}
	verifier, err := store.ConsumeState(state)
	if err != nil || verifier == "" {
		return GoogleIdentity{}, ErrInvalidState
	}
	accessToken, idToken, err := p.exchangeCode(ctx, code, verifier)
	if err != nil {
		return GoogleIdentity{}, err
	}
	if idToken != "" {
		claims, err := p.verifyIDToken(ctx, idToken)
		if err != nil || !claims.EmailVerified || claims.Email == "" || claims.Sub == "" || !audienceContains(claims.Aud, p.cfg.ClientID) || (claims.Iss != "https://accounts.google.com" && claims.Iss != "accounts.google.com") || claims.Exp <= time.Now().Unix() || (claims.Iat != 0 && claims.Iat > time.Now().Add(5*time.Minute).Unix()) {
			return GoogleIdentity{}, ErrInvalidGoogleToken
		}
		return GoogleIdentity{ProviderID: claims.Sub, Email: strings.ToLower(strings.TrimSpace(claims.Email)), Name: claims.Name, AvatarURL: claims.Picture, EmailVerified: claims.EmailVerified}, nil
	}
	request, _ := http.NewRequestWithContext(ctx, http.MethodGet, p.cfg.UserInfoURL, nil)
	request.Header.Set("Authorization", "Bearer "+accessToken)
	response, err := p.client.Do(request)
	if err != nil {
		return GoogleIdentity{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return GoogleIdentity{}, fmt.Errorf("Google userinfo returned %d", response.StatusCode)
	}
	var user struct {
		Sub           string `json:"sub"`
		Email         string `json:"email"`
		Name          string `json:"name"`
		Picture       string `json:"picture"`
		EmailVerified bool   `json:"email_verified"`
	}
	if err := json.NewDecoder(response.Body).Decode(&user); err != nil {
		return GoogleIdentity{}, err
	}
	if user.Sub == "" || user.Email == "" || !user.EmailVerified {
		return GoogleIdentity{}, ErrInvalidGoogleToken
	}
	return GoogleIdentity{ProviderID: user.Sub, Email: strings.ToLower(strings.TrimSpace(user.Email)), Name: user.Name, AvatarURL: user.Picture, EmailVerified: true}, nil
}
func (p *GoogleProvider) exchangeCode(ctx context.Context, code, verifier string) (string, string, error) {
	body := url.Values{"client_id": {p.cfg.ClientID}, "client_secret": {p.cfg.ClientSecret}, "code": {code}, "redirect_uri": {p.cfg.RedirectURL}, "grant_type": {"authorization_code"}, "code_verifier": {verifier}}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, p.cfg.TokenURL, strings.NewReader(body.Encode()))
	if err != nil {
		return "", "", err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "application/json")
	response, err := p.client.Do(request)
	if err != nil {
		return "", "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("Google token API returned %d", response.StatusCode)
	}
	var result struct {
		AccessToken string `json:"access_token"`
		IDToken     string `json:"id_token"`
		Error       string `json:"error"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return "", "", err
	}
	if result.AccessToken == "" && result.IDToken == "" {
		return "", "", ErrInvalidGoogleToken
	}
	return result.AccessToken, result.IDToken, nil
}
func (p *GoogleProvider) verifyIDToken(ctx context.Context, raw string) (googleIDClaims, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return googleIDClaims{}, ErrInvalidGoogleToken
	}
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil || json.Unmarshal(headerBytes, &header) != nil || header.Alg != "RS256" || header.Kid == "" {
		return googleIDClaims{}, ErrInvalidGoogleToken
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, p.cfg.JWKSURL, nil)
	if err != nil {
		return googleIDClaims{}, err
	}
	response, err := p.client.Do(request)
	if err != nil {
		return googleIDClaims{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return googleIDClaims{}, ErrInvalidGoogleToken
	}
	var keys googleJWKS
	if err := json.NewDecoder(response.Body).Decode(&keys); err != nil {
		return googleIDClaims{}, err
	}
	var key *rsa.PublicKey
	for _, candidate := range keys.Keys {
		if candidate.Kid != header.Kid || candidate.Kty != "RSA" {
			continue
		}
		modulus, err := base64.RawURLEncoding.DecodeString(candidate.N)
		if err != nil {
			return googleIDClaims{}, ErrInvalidGoogleToken
		}
		exponent, err := base64.RawURLEncoding.DecodeString(candidate.E)
		if err != nil {
			return googleIDClaims{}, ErrInvalidGoogleToken
		}
		e := 0
		for _, b := range exponent {
			e = e<<8 | int(b)
		}
		key = &rsa.PublicKey{N: new(big.Int).SetBytes(modulus), E: e}
		break
	}
	if key == nil {
		return googleIDClaims{}, ErrInvalidGoogleToken
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return googleIDClaims{}, ErrInvalidGoogleToken
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], signature) != nil {
		return googleIDClaims{}, ErrInvalidGoogleToken
	}
	return parseUnsignedIDToken(raw)
}

func parseUnsignedIDToken(raw string) (googleIDClaims, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return googleIDClaims{}, ErrInvalidGoogleToken
	}
	data, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return googleIDClaims{}, ErrInvalidGoogleToken
	}
	var claims googleIDClaims
	if err := json.Unmarshal(data, &claims); err != nil {
		return googleIDClaims{}, ErrInvalidGoogleToken
	}
	return claims, nil
}
func audienceContains(aud interface{}, clientID string) bool {
	switch value := aud.(type) {
	case string:
		return value == clientID
	case []interface{}:
		for _, item := range value {
			if item == clientID {
				return true
			}
		}
	}
	return false
}

var _ *rsa.PublicKey
