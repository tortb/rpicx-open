package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/service"
)

type ImpersonationHandler struct {
	svc *service.ImpersonationService
}

func NewImpersonationHandler(svc *service.ImpersonationService) *ImpersonationHandler {
	return &ImpersonationHandler{svc: svc}
}

func (h *ImpersonationHandler) Start(w http.ResponseWriter, r *http.Request) {
	adminID, ok := middleware.UserID(r)
	if !ok {
		WriteAPIError(w, http.StatusUnauthorized, CodeUnauthorized, "authentication required")
		return
	}
	var input struct {
		UserID string `json:"user_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		WriteAPIError(w, http.StatusBadRequest, CodeInvalidRequest, "invalid request body")
		return
	}
	targetID, err := uuid.Parse(input.UserID)
	if err != nil {
		WriteAPIError(w, http.StatusBadRequest, CodeInvalidRequest, "invalid user_id")
		return
	}
	user, err := h.svc.Start(r.Context(), adminID, targetID, clientIP(r), r.UserAgent())
	if err != nil {
		if errors.Is(err, service.ErrCannotImpersonateSelf) {
			WriteAPIError(w, http.StatusBadRequest, CodeInvalidRequest, err.Error())
			return
		}
		internalAPIError(w, r, err)
		return
	}
	WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", map[string]any{"impersonated_user": user})
}

func (h *ImpersonationHandler) End(w http.ResponseWriter, r *http.Request) {
	adminID, ok := middleware.UserID(r)
	if !ok {
		WriteAPIError(w, http.StatusUnauthorized, CodeUnauthorized, "authentication required")
		return
	}
	var input struct {
		UserID string `json:"user_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		WriteAPIError(w, http.StatusBadRequest, CodeInvalidRequest, "invalid request body")
		return
	}
	targetID, err := uuid.Parse(input.UserID)
	if err != nil {
		WriteAPIError(w, http.StatusBadRequest, CodeInvalidRequest, "invalid user_id")
		return
	}
	if err := h.svc.End(r.Context(), adminID, targetID, clientIP(r), r.UserAgent()); err != nil {
		internalAPIError(w, r, err)
		return
	}
	WriteAPIResponse(w, http.StatusOK, CodeOK, "ok", nil)
}
