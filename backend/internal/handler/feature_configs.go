package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/rpicx-open/backend/internal/admin"
	"github.com/rpicx-open/backend/internal/audit"
	"github.com/rpicx-open/backend/internal/middleware"
)

type FeatureConfigHandler struct {
	service *admin.FeatureConfigService
	audit   *audit.Logger
	// refresh 在配置变更后重建依赖该配置的运行时（如 OAuth provider），保证改完即生效。
	refresh func() error
}

func NewFeatureConfigHandler(service *admin.FeatureConfigService, logger *audit.Logger, refresh ...func() error) *FeatureConfigHandler {
	h := &FeatureConfigHandler{service: service, audit: logger}
	if len(refresh) > 0 {
		h.refresh = refresh[0]
	}
	return h
}

func (h *FeatureConfigHandler) log(r *http.Request, action, key string) {
	actor, ok := middleware.UserID(r)
	if !ok || h.audit == nil {
		return
	}
	_ = h.audit.Log(r.Context(), audit.Entry{ActorID: &actor, Action: action, Resource: "feature_config", IPAddress: clientIP(r), UserAgent: r.UserAgent(), Metadata: map[string]string{"feature_key": key}})
}

func (h *FeatureConfigHandler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.service.List(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to list feature configs")
		return
	}
	writeAPIJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *FeatureConfigHandler) Save(w http.ResponseWriter, r *http.Request) {
	var input struct {
		FeatureKey string            `json:"feature_key"`
		Enabled    bool              `json:"enabled"`
		Config     json.RawMessage   `json:"config"`
		Secrets    map[string]string `json:"secrets"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input) != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid request")
		return
	}
	actor, _ := middleware.UserID(r)
	if err := h.service.Save(r.Context(), input.FeatureKey, input.Enabled, input.Config, input.Secrets, &actor); err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.log(r, "feature_config.save", strings.TrimSpace(input.FeatureKey))
	if h.refresh != nil {
		if err := h.refresh(); err != nil {
			writeAPIError(w, http.StatusBadRequest, "feature runtime refresh failed")
			return
		}
	}
	writeAPIJSON(w, http.StatusOK, map[string]any{"feature_key": strings.TrimSpace(input.FeatureKey), "enabled": input.Enabled})
}

func (h *FeatureConfigHandler) Delete(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	if key == "" {
		key = strings.TrimPrefix(r.URL.Path, "/api/v1/admin/feature-configs/")
	}
	if err := h.service.Delete(r.Context(), key); err != nil {
		writeAPIError(w, http.StatusNotFound, "feature config not found")
		return
	}
	h.log(r, "feature_config.delete", key)
	if h.refresh != nil {
		_ = h.refresh()
	}
	w.WriteHeader(http.StatusNoContent)
}
