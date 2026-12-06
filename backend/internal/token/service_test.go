package token

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/model"
)

type memoryStore struct {
	mu    sync.Mutex
	items map[uuid.UUID]*model.APIToken
}

func newMemoryStore() *memoryStore { return &memoryStore{items: map[uuid.UUID]*model.APIToken{}} }
func (m *memoryStore) Create(item *model.APIToken) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.items[item.ID] = item
	return nil
}
func (m *memoryStore) ListByUser(userID uuid.UUID) ([]model.APIToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []model.APIToken
	for _, item := range m.items {
		if item.UserID == userID {
			out = append(out, *item)
		}
	}
	return out, nil
}
func (m *memoryStore) FindActiveByHash(hash string, now time.Time) (*model.APIToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, item := range m.items {
		if item.TokenHash == hash && item.RevokedAt == nil && (item.ExpiresAt == nil || item.ExpiresAt.After(now)) {
			return item, nil
		}
	}
	return nil, ErrTokenNotFound
}
func (m *memoryStore) Revoke(id, userID uuid.UUID, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	item, ok := m.items[id]
	if !ok || item.UserID != userID {
		return ErrTokenNotFound
	}
	item.RevokedAt = &now
	return nil
}
func (m *memoryStore) TouchLastUsed(id uuid.UUID, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.items[id].LastUsedAt = &now
	return nil
}

func newTestService(t *testing.T) (*Service, *memoryStore) {
	t.Helper()
	store := newMemoryStore()
	service, err := NewService(store)
	if err != nil {
		t.Fatal(err)
	}
	return service, store
}

func TestIssueAuthenticateScopeAndRevoke(t *testing.T) {
	service, _ := newTestService(t)
	userID := uuid.New()
	expires := time.Now().Add(time.Hour)
	issued, err := service.Issue(userID, "upload key", []string{ScopeUpload, ScopeUpload}, &expires)
	if err != nil {
		t.Fatal(err)
	}
	if issued.Plaintext == "" || string(issued.Token.Scopes) != `["upload"]` {
		t.Fatalf("issued token data = %+v", issued)
	}
	if _, err := service.Authenticate(issued.Plaintext, ScopeRead, time.Now()); !errors.Is(err, ErrScopeDenied) {
		t.Fatalf("scope error = %v", err)
	}
	item, err := service.Authenticate(issued.Plaintext, ScopeUpload, time.Now())
	if err != nil || item.ID != issued.Token.ID {
		t.Fatalf("authenticate = %v, err = %v", item, err)
	}
	if err := service.Revoke(issued.Token.ID, userID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Authenticate(issued.Plaintext, ScopeUpload, time.Now()); !errors.Is(err, ErrTokenNotFound) {
		t.Fatalf("revoked error = %v", err)
	}
}

func TestIssuedTokenIsPKCS8Base64PrivateKey(t *testing.T) {
	service, _ := newTestService(t)
	issued, err := service.Issue(uuid.New(), "pkcs8", []string{ScopeRead}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(issued.Plaintext, "rpx_") || strings.HasPrefix(issued.Plaintext, "-----") || strings.ContainsAny(issued.Plaintext, "\r\n") {
		t.Fatalf("token should be bare base64, got %q", issued.Plaintext)
	}
	der, err := base64.StdEncoding.DecodeString(issued.Plaintext)
	if err != nil {
		t.Fatalf("base64 decode: %v", err)
	}
	key, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		t.Fatalf("parse pkcs8: %v", err)
	}
	if _, ok := key.(ed25519.PrivateKey); !ok {
		t.Fatalf("key type = %T, want ed25519.PrivateKey", key)
	}
}

func TestAuthenticateNormalizesPEMWrappedToken(t *testing.T) {
	service, _ := newTestService(t)
	issued, err := service.Issue(uuid.New(), "pem wrapped", []string{ScopeRead}, nil)
	if err != nil {
		t.Fatal(err)
	}
	wrapped := "-----BEGIN PRIVATE KEY-----\n" + issued.Plaintext + "\n-----END PRIVATE KEY-----"
	item, err := service.Authenticate(wrapped, ScopeRead, time.Now())
	if err != nil || item.ID != issued.Token.ID {
		t.Fatalf("item=%v err=%v", item, err)
	}
}

func TestIssueRejectsUnknownScopeAndExpiredToken(t *testing.T) {
	service, _ := newTestService(t)
	if _, err := service.Issue(uuid.New(), "bad", []string{"admin"}, nil); !errors.Is(err, ErrInvalidScope) {
		t.Fatalf("scope error = %v", err)
	}
	expired := time.Now().Add(-time.Second)
	issued, err := service.Issue(uuid.New(), "expired", []string{ScopeRead}, &expired)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Authenticate(issued.Plaintext, ScopeRead, time.Now()); !errors.Is(err, ErrTokenNotFound) {
		t.Fatalf("expired error = %v", err)
	}
}
