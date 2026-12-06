package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/token"
)

type middlewareStore struct {
	mu    sync.Mutex
	items map[uuid.UUID]*model.APIToken
}

func newMiddlewareStore() *middlewareStore {
	return &middlewareStore{items: map[uuid.UUID]*model.APIToken{}}
}
func (s *middlewareStore) Create(item *model.APIToken) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items[item.ID] = item
	return nil
}
func (s *middlewareStore) ListByUser(userID uuid.UUID) ([]model.APIToken, error) { return nil, nil }
func (s *middlewareStore) FindActiveByHash(hash string, now time.Time) (*model.APIToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, item := range s.items {
		if item.TokenHash == hash {
			return item, nil
		}
	}
	return nil, token.ErrTokenNotFound
}
func (s *middlewareStore) Revoke(id, userID uuid.UUID, now time.Time) error { return nil }
func (s *middlewareStore) TouchLastUsed(id uuid.UUID, now time.Time) error  { return nil }
func newMiddlewareService(t *testing.T) (*token.Service, *middlewareStore) {
	t.Helper()
	store := newMiddlewareStore()
	service, err := token.NewService(store)
	if err != nil {
		t.Fatal(err)
	}
	return service, store
}

func TestRequireScopeReturns403WithoutScope(t *testing.T) {
	service, _ := newMiddlewareService(t)
	issued, err := service.Issue(uuid.New(), "read", []string{token.ScopeRead}, nil)
	if err != nil {
		t.Fatal(err)
	}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	handler := RequireScope(service, token.ScopeUpload, next)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+issued.Plaintext)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var body map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil || body["error"] == "" {
		t.Fatalf("invalid error response: %s", recorder.Body.String())
	}
}

func TestLooksLikeJWT(t *testing.T) {
	jwt := "eyJhbGciOiJSUzI1NiJ9.eyJzdWIiOiJ1In0.signature"
	if !looksLikeJWT(jwt) {
		t.Fatal("jwt should be recognized")
	}
	for _, token := range []string{"rpx_abc", "synthetic-base64-token-without-dots", ""} {
		if looksLikeJWT(token) {
			t.Fatalf("%q should be treated as API token", token)
		}
	}
}

func TestRequireScopeAcceptsPEMWrappedToken(t *testing.T) {
	service, _ := newMiddlewareService(t)
	issued, err := service.Issue(uuid.New(), "pem", []string{token.ScopeRead}, nil)
	if err != nil {
		t.Fatal(err)
	}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	handler := RequireScope(service, token.ScopeRead, next)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer -----BEGIN PRIVATE KEY----- "+issued.Plaintext+" -----END PRIVATE KEY-----")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestRequireWebRequestForJWTSeparatesAPIAndWeb(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	handler := RequireWebRequestForJWT([]string{"https://app.example.com"}, next)

	// 直连 API：没有 Origin/Referer 的 JWT 必须改用 API Token。
	req := httptest.NewRequest(http.MethodPost, "/api/v1/upload", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("jwt without origin status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 浏览器 Web：允许来源的 JWT 放行。
	req = httptest.NewRequest(http.MethodPost, "/api/v1/upload", nil)
	req.Header.Set("Origin", "https://app.example.com")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("jwt with allowed origin status=%d", rec.Code)
	}

	// API Token 认证不要求来源头。
	req = httptest.NewRequest(http.MethodPost, "/api/v1/upload", nil)
	req = req.WithContext(context.WithValue(req.Context(), apiTokenAuthKey, true))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("api token status=%d", rec.Code)
	}
}

func TestRequireScopeInjectsUserID(t *testing.T) {
	service, _ := newMiddlewareService(t)
	userID := uuid.New()
	issued, err := service.Issue(userID, "read", []string{token.ScopeRead}, nil)
	if err != nil {
		t.Fatal(err)
	}
	handler := RequireScope(service, token.ScopeRead, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, ok := UserID(r)
		if !ok || got != userID {
			t.Fatalf("user id = %v, ok = %v", got, ok)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+issued.Plaintext)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d", recorder.Code)
	}
}
