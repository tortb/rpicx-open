package token

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/model"
)

const (
	ScopeRead   = "read"
	ScopeUpload = "upload"
	ScopeDelete = "delete"
)

var (
	ErrInvalidScope         = errors.New("invalid scope")
	ErrTokenNotFound        = errors.New("token not found")
	ErrTokenRevoked         = errors.New("token revoked")
	ErrScopeDenied          = errors.New("scope denied")
	ErrTokenLifetimeTooLong = errors.New("token lifetime too long")
	ErrTokenLimit           = errors.New("active token limit reached")
)

const (
	// MaxUserTokenLifetime 用户级 API Token 的最长有效期（一年）。
	// 原实现允许客户端传 2999 年或永久，等于没有生命周期（安全审计 S-46②）。
	MaxUserTokenLifetime = 365 * 24 * time.Hour
	// DefaultUserTokenLifetime 未指定过期时间时的默认有效期：不再默认永久。
	DefaultUserTokenLifetime = 90 * 24 * time.Hour
	// MaxActiveUserTokens 每个用户当前有效（未撤销未过期）Token 的数量上限。
	MaxActiveUserTokens = 50
)

var validScopes = map[string]bool{ScopeRead: true, ScopeUpload: true, ScopeDelete: true}

type Store interface {
	Create(token *model.APIToken) error
	ListByUser(userID uuid.UUID) ([]model.APIToken, error)
	FindActiveByHash(hash string, now time.Time) (*model.APIToken, error)
	Revoke(id, userID uuid.UUID, now time.Time) error
	TouchLastUsed(id uuid.UUID, now time.Time) error
}

type Service struct{ store Store }

type IssuedToken struct {
	Token     *model.APIToken `json:"token"`
	Plaintext string          `json:"plaintext"`
}

func NewService(store Store) (*Service, error) {
	if store == nil {
		return nil, errors.New("token store is required")
	}
	return &Service{store: store}, nil
}

func (s *Service) Issue(userID uuid.UUID, name string, scopes []string, expiresAt *time.Time) (IssuedToken, error) {
	if userID == uuid.Nil || strings.TrimSpace(name) == "" {
		return IssuedToken{}, errors.New("user and name are required")
	}
	now := time.Now()
	// 生命周期约束：未指定时给默认有效期（不再默认永久），显式指定时不得超过一年。
	// 已过期的签发保持允许（等价于签出一把立即失效的钥匙，历史测试依赖该语义）。
	if expiresAt == nil {
		def := now.Add(DefaultUserTokenLifetime)
		expiresAt = &def
	} else if expiresAt.Sub(now) > MaxUserTokenLifetime {
		return IssuedToken{}, ErrTokenLifetimeTooLong
	}
	// 数量上限：统计当前有效的 Token（撤销/过期即腾出名额）。
	existing, err := s.store.ListByUser(userID)
	if err != nil {
		return IssuedToken{}, err
	}
	active := 0
	for _, item := range existing {
		if item.RevokedAt == nil && (item.ExpiresAt == nil || item.ExpiresAt.After(now)) {
			active++
		}
	}
	if active >= MaxActiveUserTokens {
		return IssuedToken{}, ErrTokenLimit
	}
	scopes, err = normalizeScopes(scopes)
	if err != nil {
		return IssuedToken{}, err
	}
	raw, err := randomToken()
	if err != nil {
		return IssuedToken{}, err
	}
	scopeJSON, err := json.Marshal(scopes)
	if err != nil {
		return IssuedToken{}, err
	}
	item := &model.APIToken{ID: uuid.New(), UserID: userID, Name: strings.TrimSpace(name), TokenHash: hash(raw), Scopes: scopeJSON, ExpiresAt: expiresAt}
	if err := s.store.Create(item); err != nil {
		return IssuedToken{}, err
	}
	return IssuedToken{Token: item, Plaintext: raw}, nil
}

// NormalizePlaintext 归一化客户端提交的 API Token：兼容把令牌包在 PEM 头尾
// 或按行折行的写法，去掉 BEGIN/END 行与所有空白后只保留令牌本体。
// 服务端签发的令牌仍是单行随机串，这里只做输入侧容错。
func NormalizePlaintext(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	// 头尾可能各占一行，也可能被客户端塞进同一个 Authorization 值里，
	// 统一先移除 PEM 标记再去掉所有空白。
	raw = pemArmorMarker.ReplaceAllString(raw, " ")
	return strings.Join(strings.Fields(raw), "")
}

var pemArmorMarker = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]+-----|-----END [A-Z0-9 ]+-----`)

func (s *Service) Authenticate(raw string, requiredScope string, now time.Time) (*model.APIToken, error) {
	raw = NormalizePlaintext(raw)
	if raw == "" {
		return nil, ErrTokenNotFound
	}
	item, err := s.store.FindActiveByHash(hash(raw), now)
	if err != nil || item == nil {
		return nil, ErrTokenNotFound
	}
	if item.RevokedAt != nil {
		return nil, ErrTokenRevoked
	}
	if requiredScope != "" && !hasScope(item.Scopes, requiredScope) {
		return nil, ErrScopeDenied
	}
	if err := s.store.TouchLastUsed(item.ID, now); err != nil {
		return nil, err
	}
	return item, nil
}

func (s *Service) List(userID uuid.UUID) ([]model.APIToken, error) { return s.store.ListByUser(userID) }
func (s *Service) Revoke(id, userID uuid.UUID, now time.Time) error {
	return s.store.Revoke(id, userID, now)
}
func normalizeScopes(scopes []string) ([]string, error) {
	if len(scopes) == 0 {
		return nil, ErrInvalidScope
	}
	seen := make(map[string]bool, len(scopes))
	out := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		scope = strings.TrimSpace(scope)
		if !validScopes[scope] {
			return nil, ErrInvalidScope
		}
		if !seen[scope] {
			seen[scope] = true
			out = append(out, scope)
		}
	}
	return out, nil
}
func hasScope(raw []byte, required string) bool {
	var scopes []string
	if json.Unmarshal(raw, &scopes) != nil {
		return false
	}
	for _, scope := range scopes {
		if scope == required {
			return true
		}
	}
	return false
}

// randomToken 生成个人 API Token：Ed25519 私钥的 PKCS#8 DER 标准 Base64，
// 不带 PEM 头尾（等价于私钥中间那一行）。私钥种子本身是 256 位随机数，
// 作为 bearer 令牌使用；服务端只保存它的 SHA-256。
func randomToken() (string, error) {
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	der, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(der), nil
}
func hash(raw string) string { sum := sha256.Sum256([]byte(raw)); return hex.EncodeToString(sum[:]) }
