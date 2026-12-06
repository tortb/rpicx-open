package handler

import (
	"errors"
	"net/http"
	"path"
	"time"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/audit"
	"github.com/rpicx-open/backend/internal/auth"
	"github.com/rpicx-open/backend/internal/middleware"
)

type SessionHandler struct {
	service *auth.SessionService
	audit   *audit.Logger
}

func NewSessionHandler(service *auth.SessionService) *SessionHandler {
	return &SessionHandler{service: service}
}

// SetAudit 注入审计器：会话吊销是安全事件，必须留痕（S-67 点名 ActionSessionRevoke）。
func (h *SessionHandler) SetAudit(logger *audit.Logger) { h.audit = logger }

func (h *SessionHandler) reportRevoke(r *http.Request, userID, sessionID uuid.UUID, scope string) {
	if h.audit == nil {
		return
	}
	metadata := map[string]interface{}{"result": "success", "scope": scope, "device": auth.SessionDeviceName(r.UserAgent())}
	if sessionID != uuid.Nil {
		metadata["session_id"] = sessionID.String()
	}
	_ = h.audit.Log(r.Context(), audit.Entry{
		ActorID:    &userID,
		Action:     audit.ActionSessionRevoke,
		Resource:   "user",
		ResourceID: &userID,
		IPAddress:  clientIP(r),
		UserAgent:  r.UserAgent(),
		Metadata:   metadata,
	})
}

func (h *SessionHandler) List(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	userID, ok := middleware.UserID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	items, err := h.service.List(userID, time.Now())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, items)
}
func (h *SessionHandler) Revoke(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	userID, ok := middleware.UserID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	sessionID, err := uuid.Parse(path.Base(r.URL.Path))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid session id")
		return
	}
	if err := h.service.Revoke(userID, sessionID, time.Now()); err != nil {
		if errors.Is(err, auth.ErrSessionNotFound) {
			writeError(w, http.StatusNotFound, "session not found")
		} else {
			writeError(w, http.StatusInternalServerError, "internal server error")
		}
		return
	}
	h.reportRevoke(r, userID, sessionID, "single")
	w.WriteHeader(http.StatusNoContent)
}

// RevokeAll 吊销该用户的全部会话（设备管理页的「退出所有设备」）。
func (h *SessionHandler) RevokeAll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	userID, ok := middleware.UserID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if err := h.service.RevokeAll(userID, time.Now()); err != nil {
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	h.reportRevoke(r, userID, uuid.Nil, "all")
	w.WriteHeader(http.StatusNoContent)
}
