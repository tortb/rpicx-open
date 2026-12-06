package handler

import (
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/service"
)

type PhashHandler struct {
	service *service.PhashService
	store   service.PhashBlacklistStore
}

func NewPhashHandler(phash *service.PhashService, store service.PhashBlacklistStore) *PhashHandler {
	return &PhashHandler{service: phash, store: store}
}
func (h *PhashHandler) List(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	items, err := h.store.List(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list blacklist")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": items})
}
func (h *PhashHandler) Create(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var input struct {
		Hash     string `json:"hash"`
		Distance int    `json:"distance"`
		Reason   string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	raw, err := hex.DecodeString(strings.TrimSpace(input.Hash))
	if err != nil || len(raw) != 8 {
		writeError(w, http.StatusBadRequest, "hash must be 16 hexadecimal characters")
		return
	}
	var hash uint64
	for _, b := range raw {
		hash = hash<<8 | uint64(b)
	}
	if err := h.service.Add(r.Context(), hash, input.Distance, input.Reason); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]interface{}{"hash": strings.ToLower(input.Hash), "distance": input.Distance, "reason": input.Reason})
}
func (h *PhashHandler) Delete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	id, err := uuid.Parse(strings.TrimPrefix(r.URL.Path, "/api/v1/admin/phash/"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := h.service.Delete(r.Context(), id); err != nil {
		writeError(w, http.StatusNotFound, "blacklist entry not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

var _ = middleware.UserID
var _ = model.PhashBlacklist{}
