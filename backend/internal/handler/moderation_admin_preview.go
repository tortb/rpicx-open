package handler

import (
	"net/http"
	"strings"

	"github.com/google/uuid"
)

func (h *ModerationAdminHandler) Preview(w http.ResponseWriter, r *http.Request) {
	if h.storage == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "asset preview unavailable")
		return
	}
	id, err := uuid.Parse(strings.TrimPrefix(r.URL.Path, "/api/v1/admin/moderation/"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid asset id")
		return
	}
	asset, metadata, url, err := h.service.Preview(r.Context(), id, h.storage)
	if err != nil {
		writeAPIError(w, http.StatusNotFound, "asset preview unavailable")
		return
	}
	writeAPIJSON(w, http.StatusOK, map[string]interface{}{
		"asset":             asset,
		"metadata":          metadata,
		"preview_url":       url,
		"moderation_audits": loadAudits(r.Context(), h.service.DB(), []uuid.UUID{id})[id],
	})
}
