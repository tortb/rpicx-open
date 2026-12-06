package handler

import (
	"encoding/json"
	"net/http"

	"github.com/rpicx-open/backend/internal/middleware"
)

// ListAPIKeys 列出项目 API Key（仅脱敏信息，无明文）。
func (h *ProjectHandler) ListAPIKeys(w http.ResponseWriter, r *http.Request) {
	projectID, ok := middleware.ProjectID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	userID, _ := middleware.UserID(r)
	items, err := h.svc.ListAPIKeys(r.Context(), projectID, userID)
	if err != nil {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": items})
}

// CreateAPIKey 创建 API Key：明文只在本次响应返回一次。
func (h *ProjectHandler) CreateAPIKey(w http.ResponseWriter, r *http.Request) {
	projectID, ok := middleware.ProjectID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	userID, _ := middleware.UserID(r)
	var input struct {
		Name   string   `json:"name"`
		Scopes []string `json:"scopes"`
		// ExpiresInDays 0 = 永不过期（兼容既有用法）；上限校验在服务层。
		ExpiresInDays int `json:"expires_in_days"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	raw, item, err := h.svc.IssueAPIKey(r.Context(), projectID, userID, input.Name, input.Scopes, input.ExpiresInDays)
	if err != nil {
		writeError(w, http.StatusBadRequest, mapProjectError(err))
		return
	}
	h.log(r, projectID, "api_key.create", "api_key", &item.ID, "success", "")
	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"id":         item.ID,
		"name":       item.Name,
		"key_prefix": item.KeyPrefix,
		"scopes":     item.Scopes,
		"created_at": item.CreatedAt,
		"expires_at": item.ExpiresAt,
		"api_key":    raw, // 仅此一次返回明文
	})
}

// RevokeAPIKey 撤销 API Key。
func (h *ProjectHandler) RevokeAPIKey(w http.ResponseWriter, r *http.Request) {
	projectID, keyID, ok := h.pathProjectAndID(w, r, "keyId")
	if !ok {
		return
	}
	userID, _ := middleware.UserID(r)
	if err := h.svc.RevokeAPIKey(r.Context(), projectID, keyID, userID); err != nil {
		writeError(w, http.StatusBadRequest, mapProjectError(err))
		return
	}
	h.log(r, projectID, "api_key.revoke", "api_key", &keyID, "success", "")
	w.WriteHeader(http.StatusNoContent)
}
