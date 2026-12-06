package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/rpicx-open/backend/internal/admin"
	"github.com/rpicx-open/backend/internal/audit"
	"github.com/rpicx-open/backend/internal/middleware"
)

type SystemConfigHandler struct {
	service *admin.SystemConfigService
	audit   *audit.Logger
}

func NewSystemConfigHandler(service *admin.SystemConfigService, logger *audit.Logger) *SystemConfigHandler {
	return &SystemConfigHandler{service: service, audit: logger}
}
func (h *SystemConfigHandler) log(r *http.Request, action, key string) {
	actor, ok := middleware.UserID(r)
	if !ok || h.audit == nil {
		return
	}
	_ = h.audit.Log(r.Context(), audit.Entry{ActorID: &actor, Action: action, Resource: "system_config", IPAddress: clientIP(r), UserAgent: r.UserAgent(), Metadata: map[string]interface{}{"key": key}})
}
func (h *SystemConfigHandler) PublicList(w http.ResponseWriter, r *http.Request) {
	configs, err := h.service.PublicList(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to list public system configs")
		return
	}
	writeAPIJSON(w, http.StatusOK, map[string]interface{}{"items": configs})
}
func (h *SystemConfigHandler) List(w http.ResponseWriter, r *http.Request) {
	configs, err := h.service.List(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to list system configs")
		return
	}
	writeAPIJSON(w, http.StatusOK, map[string]interface{}{"items": configs})
}
func (h *SystemConfigHandler) Set(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	if json.NewDecoder(r.Body).Decode(&input) != nil || strings.TrimSpace(input.Key) == "" {
		writeAPIError(w, http.StatusBadRequest, "invalid request")
		return
	}
	if err := h.service.Set(r.Context(), input.Key, input.Value); err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.log(r, "system_config.set", input.Key)
	writeAPIJSON(w, http.StatusOK, map[string]string{"key": input.Key, "value": input.Value})
}
func (h *SystemConfigHandler) Delete(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimPrefix(r.URL.Path, "/api/v1/admin/system-configs/")
	if err := h.service.Delete(r.Context(), key); err != nil {
		writeAPIError(w, http.StatusNotFound, "system config not found")
		return
	}
	h.log(r, "system_config.delete", key)
	w.WriteHeader(http.StatusNoContent)
}
