package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAssetsHandlerRequiresAuth(t *testing.T) {
	h := NewAssetsHandler(nil)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/assets/11111111-1111-1111-1111-111111111111", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d want 404", rec.Code)
	}
}

func TestAssetsHandlerRejectsInvalidID(t *testing.T) {
	h := NewAssetsHandler(nil)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/assets/not-a-uuid", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want 400", rec.Code)
	}
}
