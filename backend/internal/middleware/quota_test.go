package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/model"
)

type quotaReader struct{ user *model.User }

func (q quotaReader) GetUser(context.Context, uuid.UUID) (*model.User, error) {
	return q.user, nil
}

func TestQuotaGuardRejectsOverQuota(t *testing.T) {
	userID := uuid.New()
	reader := quotaReader{user: &model.User{ID: userID, StorageQuotaBytes: 100, StorageUsedBytes: 100}}
	handler := QuotaGuard(reader, 0)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/upload", nil)
	req = req.WithContext(context.WithValue(req.Context(), UserIDContextKey, userID))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d", rec.Code)
	}
}

func TestQuotaGuardAllowsBannedBypassForAdminButRejectsBannedUser(t *testing.T) {
	userID := uuid.New()
	now := time.Now()
	banned := time.Now()
	reader := quotaReader{user: &model.User{ID: userID, Role: "user", BannedAt: &banned, CreatedAt: now}}
	handler := QuotaGuard(reader, 0)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/upload", nil)
	req = req.WithContext(context.WithValue(req.Context(), UserIDContextKey, userID))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for banned user, got %d", rec.Code)
	}

	admin := quotaReader{user: &model.User{ID: userID, Role: "admin", StorageQuotaBytes: 1, StorageUsedBytes: 100}}
	handler = QuotaGuard(admin, 0)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	req = httptest.NewRequest(http.MethodPost, "/api/v1/upload", nil)
	req = req.WithContext(context.WithValue(req.Context(), UserIDContextKey, userID))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected admin bypass, got %d", rec.Code)
	}
}
