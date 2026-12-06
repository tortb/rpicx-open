package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

// testArgon2Params returns reduced-cost Argon2id parameters so the auth tests
// run fast while still exercising the real hashing/verification path.
func testArgon2Params() *security.Argon2Params {
	return &security.Argon2Params{Memory: 1024, Time: 1, Threads: 1, KeyLen: 32}
}

// memoryStore is a concurrency-safe in-memory store used by the auth tests.
type memoryStore struct {
	mu       sync.Mutex
	users    map[string]*model.User
	byID     map[uuid.UUID]*model.User
	refresh  map[string]*model.RefreshToken
	sessions map[uuid.UUID]*model.Session
	mfa      map[uuid.UUID]*model.MFAFactor
}

func newMemoryStore() *memoryStore {
	return &memoryStore{users: map[string]*model.User{}, byID: map[uuid.UUID]*model.User{}, refresh: map[string]*model.RefreshToken{}, sessions: map[uuid.UUID]*model.Session{}, mfa: map[uuid.UUID]*model.MFAFactor{}}
}
func (m *memoryStore) CreateUser(user *model.User) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.users[user.Email]; ok {
		return gorm.ErrDuplicatedKey
	}
	m.users[user.Email] = user
	m.byID[user.ID] = user
	return nil
}
func (m *memoryStore) FindUserByEmail(email string) (*model.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	user, ok := m.users[email]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return user, nil
}
func (m *memoryStore) FindUserByID(id uuid.UUID) (*model.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	user, ok := m.byID[id]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return user, nil
}
func (m *memoryStore) FindMFA(userID uuid.UUID) (*model.MFAFactor, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	factor, ok := m.mfa[userID]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return factor, nil
}
func (m *memoryStore) SaveMFA(factor *model.MFAFactor) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mfa[factor.UserID] = factor
	return nil
}
func (m *memoryStore) DeleteMFA(userID uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.mfa, userID)
	return nil
}
func (m *memoryStore) ConsumeRecoveryCode(userID uuid.UUID, code string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	factor, ok := m.mfa[userID]
	if !ok {
		return gorm.ErrRecordNotFound
	}
	var hashes []string
	if err := json.Unmarshal(factor.RecoveryHashes, &hashes); err != nil {
		return err
	}
	for i, hash := range hashes {
		if security.VerifyRecoveryCode(code, hash) {
			hashes = append(hashes[:i], hashes[i+1:]...)
			factor.RecoveryHashes, _ = json.Marshal(hashes)
			return nil
		}
	}
	return gorm.ErrRecordNotFound
}
func (m *memoryStore) CreateSession(session *model.Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[session.ID] = session
	return nil
}
func (m *memoryStore) FindRefreshToken(hash string) (*model.RefreshToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	token, ok := m.refresh[hash]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return token, nil
}
func (m *memoryStore) RevokeAllSessions(userID uuid.UUID, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, session := range m.sessions {
		if session.UserID == userID {
			session.RevokedAt = &now
		}
	}
	for _, token := range m.refresh {
		if token.UserID == userID {
			token.RevokedAt = &now
		}
	}
	return nil
}
func (m *memoryStore) RevokeSession(userID, sessionID uuid.UUID, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	session, ok := m.sessions[sessionID]
	if !ok || session.UserID != userID {
		return gorm.ErrRecordNotFound
	}
	session.RevokedAt = &now
	m.sessions[sessionID] = session
	for _, token := range m.refresh {
		if token.SessionID != nil && *token.SessionID == sessionID {
			token.RevokedAt = &now
		}
	}
	return nil
}
func (m *memoryStore) SaveRefreshToken(token *model.RefreshToken) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refresh[token.TokenHash] = token
	return nil
}
func (m *memoryStore) ResetPassword(userID uuid.UUID, passwordHash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if user, ok := m.byID[userID]; ok {
		user.PasswordHash = passwordHash
	}
	return nil
}

func newTestService(t *testing.T, store *memoryStore, cfg Config) *Service {
	t.Helper()
	if cfg.PrivateKey == nil {
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			t.Fatal(err)
		}
		cfg.PrivateKey, cfg.PublicKey = key, &key.PublicKey
	}
	service, err := NewService(store, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func TestRegisterLoginAndRefreshRotation(t *testing.T) {
	store := newMemoryStore()
	service := newTestService(t, store, Config{AccessTTL: time.Minute, RefreshTTL: time.Hour, Argon2: testArgon2Params(), RefreshGrace: time.Millisecond})
	user, first, err := service.RegisterWithMetadata(" Test@Example.com ", "StrongPass123!", "Test", SessionMetadata{})
	if err != nil {
		t.Fatal(err)
	}
	if user.Email != "test@example.com" || user.PasswordHash == "password123" {
		t.Fatal("user was not normalized/hashed")
	}
	if _, _, err := service.RegisterWithMetadata("test@example.com", "AnotherStrong123!", "", SessionMetadata{}); !errors.Is(err, ErrEmailExists) {
		t.Fatalf("duplicate error = %v", err)
	}
	if _, _, err := service.Login("test@example.com", "wrongpass"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong password error = %v", err)
	}
	refreshed, second, err := service.Refresh(first.RefreshToken, SessionMetadata{})
	if err != nil || refreshed.ID != user.ID {
		t.Fatalf("refresh user = %v, err = %v", refreshed, err)
	}
	if second.RefreshToken == first.RefreshToken {
		t.Fatal("refresh token was not rotated")
	}
	// 超出并发容错窗口的重放属于盗用：整条链吊销（窗口内的重复请求见 spec12_chain_test.go）。
	time.Sleep(20 * time.Millisecond)
	if _, _, err := service.Refresh(first.RefreshToken, SessionMetadata{}); !errors.Is(err, ErrRefreshReused) {
		t.Fatalf("replayed refresh error = %v", err)
	}
}

func TestRegisterRejectsWeakInput(t *testing.T) {
	service := newTestService(t, newMemoryStore(), Config{Argon2: testArgon2Params()})
	if _, _, err := service.RegisterWithMetadata("bad", "short", "", SessionMetadata{}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("error = %v", err)
	}
}

// TestRegisterAccountNeutralizesEnumeration 验证注册账号接口不签发令牌，且邮箱已存在
// 时仅返回 ErrEmailExists（由 handler 统一转成中性响应）。
func TestRegisterAccountNeutralizesEnumeration(t *testing.T) {
	store := newMemoryStore()
	service := newTestService(t, store, Config{Argon2: testArgon2Params()})

	user, err := service.RegisterAccount(" New@Example.com ", "StrongPass123!", "New", SessionMetadata{})
	if err != nil {
		t.Fatalf("register account error = %v", err)
	}
	if user.Email != "new@example.com" {
		t.Fatalf("email was not normalized: %q", user.Email)
	}
	// 未创建任何会话：注册不再自动登录。
	store.mu.Lock()
	sessionCount := len(store.sessions)
	store.mu.Unlock()
	if sessionCount != 0 {
		t.Fatalf("expected no session after RegisterAccount, got %d", sessionCount)
	}
	if _, err := service.RegisterAccount("new@example.com", "AnotherStrong123!", "", SessionMetadata{}); !errors.Is(err, ErrEmailExists) {
		t.Fatalf("duplicate error = %v, want ErrEmailExists", err)
	}
	if _, err := service.RegisterAccount("bad", "short", "", SessionMetadata{}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("weak input error = %v, want ErrInvalidCredentials", err)
	}
}

func TestRefreshRejectsExpiredToken(t *testing.T) {
	service := newTestService(t, newMemoryStore(), Config{AccessTTL: time.Minute, RefreshTTL: time.Nanosecond, Argon2: testArgon2Params()})
	_, pair, err := service.RegisterWithMetadata("a@example.com", "ExpiredStrong123!", "", SessionMetadata{})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Millisecond)
	if _, _, err := service.Refresh(pair.RefreshToken, SessionMetadata{}); !errors.Is(err, ErrInvalidRefresh) {
		t.Fatalf("error = %v", err)
	}
}

func TestLogoutRevokesSessionAndRefreshToken(t *testing.T) {
	store := newMemoryStore()
	service := newTestService(t, store, Config{AccessTTL: time.Minute, RefreshTTL: time.Hour, Argon2: testArgon2Params()})
	user, pair, err := service.RegisterWithMetadata("logout@example.com", "StrongPass123!", "Test", SessionMetadata{})
	if err != nil {
		t.Fatal(err)
	}
	if pair.SessionID == "" {
		t.Fatal("session id missing from token pair")
	}
	sessionID, err := uuid.Parse(pair.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Logout(user.ID, sessionID); err != nil {
		t.Fatalf("logout = %v", err)
	}
	if _, _, err := service.Refresh(pair.RefreshToken, SessionMetadata{}); !errors.Is(err, ErrInvalidRefresh) {
		t.Fatalf("refresh after logout error = %v", err)
	}
	if err := service.Logout(user.ID, uuid.New()); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("revoke unknown session error = %v", err)
	}
}

func TestLogoutAllRevokesEverySession(t *testing.T) {
	store := newMemoryStore()
	service := newTestService(t, store, Config{AccessTTL: time.Minute, RefreshTTL: time.Hour, Argon2: testArgon2Params()})
	user, first, err := service.RegisterWithMetadata("logout-all@example.com", "StrongPass123!", "Test", SessionMetadata{})
	if err != nil {
		t.Fatal(err)
	}
	_, second, err := service.Login("logout-all@example.com", "StrongPass123!")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Logout(user.ID, uuid.Nil); err != nil {
		t.Fatalf("logout all = %v", err)
	}
	for _, pair := range []TokenPair{first, second} {
		if _, _, err := service.Refresh(pair.RefreshToken, SessionMetadata{}); !errors.Is(err, ErrInvalidRefresh) {
			t.Fatalf("refresh after logout-all error = %v", err)
		}
	}
}
