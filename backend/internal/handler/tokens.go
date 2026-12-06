package handler

import (
	"errors"
	"fmt"
	"net/http"
	"path"
	"time"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/token"
)

type TokenHandler struct {
	service *token.Service
}

func NewTokenHandler(service *token.Service) *TokenHandler { return &TokenHandler{service: service} }

func (h *TokenHandler) Create(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	userID, ok := middleware.UserID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var input struct {
		Name      string     `json:"name"`
		Scopes    []string   `json:"scopes"`
		ExpiresAt *time.Time `json:"expires_at"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		return
	}
	issued, err := h.service.Issue(userID, input.Name, input.Scopes, input.ExpiresAt)
	if err != nil {
		switch {
		case errors.Is(err, token.ErrInvalidScope):
			writeError(w, http.StatusBadRequest, "invalid scope")
		case errors.Is(err, token.ErrTokenLifetimeTooLong):
			writeError(w, http.StatusBadRequest, fmt.Sprintf("有效期过长：最长 %d 天，到期后请重新签发", int(token.MaxUserTokenLifetime.Hours()/24)))
		case errors.Is(err, token.ErrTokenLimit):
			writeError(w, http.StatusBadRequest, fmt.Sprintf("当前有效 Token 已达上限（%d 个），请先撤销不再使用的 Token", token.MaxActiveUserTokens))
		default:
			writeError(w, http.StatusBadRequest, "invalid token input")
		}
		return
	}
	writeJSON(w, http.StatusCreated, map[string]interface{}{"id": issued.Token.ID, "name": issued.Token.Name, "scopes": input.Scopes, "expires_at": issued.Token.ExpiresAt, "token": issued.Plaintext})
}

func (h *TokenHandler) List(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	userID, ok := middleware.UserID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	items, err := h.service.List(userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *TokenHandler) Revoke(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	userID, ok := middleware.UserID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id, err := uuid.Parse(path.Base(r.URL.Path))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid token id")
		return
	}
	if err := h.service.Revoke(id, userID, time.Now()); err != nil {
		writeError(w, http.StatusNotFound, "token not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
