package handler

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/auth"
	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

type handlerStore struct {
	mu       sync.Mutex
	users    map[string]*model.User
	byID     map[uuid.UUID]*model.User
	refresh  map[string]*model.RefreshToken
	sessions map[uuid.UUID]*model.Session
}

func newHandlerStore() *handlerStore {
	return &handlerStore{users: map[string]*model.User{}, byID: map[uuid.UUID]*model.User{}, refresh: map[string]*model.RefreshToken{}, sessions: map[uuid.UUID]*model.Session{}}
}
func (s *handlerStore) CreateUser(user *model.User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.users[user.Email]; ok {
		return gorm.ErrDuplicatedKey
	}
	s.users[user.Email] = user
	s.byID[user.ID] = user
	return nil
}
func (s *handlerStore) FindUserByEmail(email string) (*model.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, ok := s.users[email]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return user, nil
}
func (s *handlerStore) FindUserByID(id uuid.UUID) (*model.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, ok := s.byID[id]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return user, nil
}
func (s *handlerStore) SaveRefreshToken(token *model.RefreshToken) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refresh[token.TokenHash] = token
	return nil
}
func (s *handlerStore) ConsumeRefreshToken(hash string, now time.Time) (*model.RefreshToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	token, ok := s.refresh[hash]
	if !ok || token.RevokedAt != nil || !token.ExpiresAt.After(now) {
		return nil, gorm.ErrRecordNotFound
	}
	token.RevokedAt = &now
	return token, nil
}

func (s *handlerStore) ResetPassword(userID uuid.UUID, passwordHash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if u, ok := s.byID[userID]; ok {
		u.PasswordHash = passwordHash
	}
	return nil
}

func newAuthHandler(t *testing.T) *AuthHandler {
	t.Helper()
	store := newHandlerStore()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	service, err := auth.NewService(store, auth.Config{PrivateKey: key, PublicKey: &key.PublicKey, Argon2: &security.Argon2Params{Memory: 1024, Time: 1, Threads: 1, KeyLen: 32}})
	if err != nil {
		t.Fatal(err)
	}
	return NewAuthHandler(service, middleware.NewLoginThrottle(5, 15*time.Minute))
}

func postJSON(t *testing.T, handler http.HandlerFunc, body interface{}) *httptest.ResponseRecorder {
	t.Helper()
	data, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(data))
	recorder := httptest.NewRecorder()
	handler(recorder, req)
	return recorder
}

func TestAuthHandlerRegisterLoginRefresh(t *testing.T) {
	handler := newAuthHandler(t)
	register := postJSON(t, handler.Register, map[string]string{"email": "user@example.com", "password": "StrongPass123!"})
	if register.Code != http.StatusCreated {
		t.Fatalf("register status = %d, body = %s", register.Code, register.Body.String())
	}
	// 注册不再签发令牌：响应中不能出现 tokens。
	if bytes.Contains(register.Body.Bytes(), []byte("tokens")) {
		t.Fatalf("register response should not contain tokens: %s", register.Body.String())
	}
	login := postJSON(t, handler.Login, map[string]string{"email": "user@example.com", "password": "WrongPassword123!"})
	if login.Code != http.StatusUnauthorized {
		t.Fatalf("invalid login status = %d", login.Code)
	}
	signIn := postJSON(t, handler.Login, map[string]string{"email": "user@example.com", "password": "StrongPass123!"})
	if signIn.Code != http.StatusOK {
		t.Fatalf("login status = %d, body = %s", signIn.Code, signIn.Body.String())
	}
	// 刷新只认 HttpOnly Cookie（Spec 12）：Bearer/请求体都不再是凭据载体。
	refresh := postJSONWithCookies(t, handler.Refresh, map[string]string{}, signIn.Result().Cookies())
	if refresh.Code != http.StatusOK {
		t.Fatalf("refresh status = %d, body = %s", refresh.Code, refresh.Body.String())
	}
}

// TestAuthHandlerRegisterDoesNotLeakAccountExistence 验证注册接口对“新邮箱”与“已存在
// 邮箱”返回完全一致的响应，杜绝账号枚举。
func TestAuthHandlerRegisterDoesNotLeakAccountExistence(t *testing.T) {
	handler := newAuthHandler(t)
	payload := map[string]string{"email": "dup@example.com", "password": "StrongPass123!"}
	first := postJSON(t, handler.Register, payload)
	if first.Code != http.StatusCreated {
		t.Fatalf("first register status = %d, body = %s", first.Code, first.Body.String())
	}
	second := postJSON(t, handler.Register, payload)
	if second.Code != first.Code {
		t.Fatalf("duplicate register status = %d, want %d", second.Code, first.Code)
	}
	if second.Body.String() != first.Body.String() {
		t.Fatalf("duplicate register body differs:\n first  = %s\n second = %s", first.Body.String(), second.Body.String())
	}
}

func TestAuthHandlerRejectsWrongMethod(t *testing.T) {
	handler := newAuthHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	recorder := httptest.NewRecorder()
	handler.Login(recorder, req)
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d", recorder.Code)
	}
}
