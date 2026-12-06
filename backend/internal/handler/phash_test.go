package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/service"
	"gorm.io/gorm"
)

type handlerPhashStore struct{ items []model.PhashBlacklist }

func (s *handlerPhashStore) Add(_ context.Context, item *model.PhashBlacklist) error {
	s.items = append(s.items, *item)
	return nil
}
func (s *handlerPhashStore) List(context.Context) ([]model.PhashBlacklist, error) {
	return s.items, nil
}
func (s *handlerPhashStore) Delete(_ context.Context, id uuid.UUID) error {
	for i, item := range s.items {
		if item.ID == id {
			s.items = append(s.items[:i], s.items[i+1:]...)
			return nil
		}
	}
	return gorm.ErrRecordNotFound
}
func TestPhashHandlerCreateListDelete(t *testing.T) {
	store := &handlerPhashStore{}
	phash, err := service.NewPhashService(store, 8)
	if err != nil {
		t.Fatal(err)
	}
	h := NewPhashHandler(phash, store)
	body, _ := json.Marshal(map[string]interface{}{"hash": "0011223344556677", "distance": 8, "reason": "test"})
	create := httptest.NewRecorder()
	h.Create(create, httptest.NewRequest(http.MethodPost, "/api/v1/admin/phash", bytes.NewReader(body)))
	if create.Code != http.StatusCreated || len(store.items) != 1 {
		t.Fatalf("status=%d items=%d body=%s", create.Code, len(store.items), create.Body.String())
	}
	list := httptest.NewRecorder()
	h.List(list, httptest.NewRequest(http.MethodGet, "/api/v1/admin/phash", nil))
	if list.Code != http.StatusOK {
		t.Fatalf("list status=%d", list.Code)
	}
	remove := httptest.NewRecorder()
	h.Delete(remove, httptest.NewRequest(http.MethodDelete, "/api/v1/admin/phash/"+store.items[0].ID.String(), nil))
	if remove.Code != http.StatusNoContent || len(store.items) != 0 {
		t.Fatalf("delete status=%d items=%d", remove.Code, len(store.items))
	}
}
func TestPhashHandlerRejectsMalformedHash(t *testing.T) {
	store := &handlerPhashStore{}
	phash, _ := service.NewPhashService(store, 8)
	recorder := httptest.NewRecorder()
	NewPhashHandler(phash, store).Create(recorder, httptest.NewRequest(http.MethodPost, "/api/v1/admin/phash", bytes.NewBufferString(`{"hash":"bad"}`)))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", recorder.Code)
	}
}
