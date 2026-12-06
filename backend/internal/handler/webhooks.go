package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/admin"
)

type WebhookConfigHandler struct{ service *admin.WebhookConfigService }

func NewWebhookConfigHandler(service *admin.WebhookConfigService) *WebhookConfigHandler {
	return &WebhookConfigHandler{service: service}
}
func (h *WebhookConfigHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet && r.URL.Path == "/api/v1/admin/webhooks" {
		views, err := h.service.List(r.Context())
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, "failed to list webhooks")
			return
		}
		writeAPIJSON(w, http.StatusOK, map[string]interface{}{"items": views})
		return
	}
	if r.Method == http.MethodPost && r.URL.Path == "/api/v1/admin/webhooks" {
		var input admin.WebhookConfigInput
		if json.NewDecoder(r.Body).Decode(&input) != nil {
			writeAPIError(w, http.StatusBadRequest, "invalid request")
			return
		}
		view, err := h.service.Save(r.Context(), uuid.Nil, input)
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeAPIJSON(w, http.StatusCreated, view)
		return
	}
	if r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/api/v1/admin/webhooks/") {
		id, err := uuid.Parse(strings.TrimPrefix(r.URL.Path, "/api/v1/admin/webhooks/"))
		if err != nil || h.service.Delete(r.Context(), id) != nil {
			writeAPIError(w, http.StatusNotFound, "webhook not found")
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
}
