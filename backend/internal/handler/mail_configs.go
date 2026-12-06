package handler

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/admin"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

type MailConfigHandler struct {
	service *admin.MailConfigService
}

func NewMailConfigHandler(service *admin.MailConfigService) *MailConfigHandler {
	return &MailConfigHandler{service: service}
}

func redactMailConfig(cfg model.MailConfig) map[string]any {
	return map[string]any{
		"id": cfg.ID, "provider": cfg.Provider, "host": cfg.Host, "port": cfg.Port,
		"username": cfg.Username, "from_address": cfg.FromAddress, "from_name": cfg.FromName,
		"use_tls": cfg.UseTLS, "enabled": cfg.Enabled, "is_default": cfg.IsDefault,
		"created_at": cfg.CreatedAt,
	}
}

func (h *MailConfigHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/api/v1/admin/mail-config" && r.Method == http.MethodGet:
		h.List(w, r)
	case r.URL.Path == "/api/v1/admin/mail-config" && r.Method == http.MethodPost:
		h.Save(w, r)
	case strings.HasSuffix(r.URL.Path, "/test") && r.Method == http.MethodPost:
		h.Test(w, r)
	default:
		// DELETE /api/v1/admin/mail-config/{id}
		id, err := uuid.Parse(strings.TrimPrefix(r.URL.Path, "/api/v1/admin/mail-config/"))
		if err != nil || r.Method != http.MethodDelete {
			http.NotFound(w, r)
			return
		}
		h.Delete(w, r, id)
	}
}

func (h *MailConfigHandler) List(w http.ResponseWriter, r *http.Request) {
	cfgs, err := h.service.List(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list mail configs")
		return
	}
	items := make([]map[string]any, len(cfgs))
	for i, c := range cfgs {
		items[i] = redactMailConfig(c)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *MailConfigHandler) Save(w http.ResponseWriter, r *http.Request) {
	var input struct {
		model.MailConfig
		Password string `json:"password"`
	}
	if json.NewDecoder(r.Body).Decode(&input) != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	if err := h.service.Save(r.Context(), &input.MailConfig, input.Password); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, redactMailConfig(input.MailConfig))
}

func (h *MailConfigHandler) Test(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/v1/admin/mail-config/"), "/test"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid config id")
		return
	}
	var input struct {
		Email string `json:"email"`
	}
	if json.NewDecoder(r.Body).Decode(&input) != nil || input.Email == "" {
		writeError(w, http.StatusBadRequest, "email is required")
		return
	}
	if err := h.service.Test(r.Context(), id, input.Email); err != nil {
		// 不回显底层 SMTP 错误（可能带出主机名/端口/服务器横幅）：详情仅记服务端日志
		log.Printf("mail config test failed: id=%s: %s", id, security.RedactSecret(err.Error()))
		writeError(w, http.StatusBadRequest, "邮件发送测试失败，请检查 SMTP 主机、端口与凭据配置")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *MailConfigHandler) Delete(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	if err := h.service.Delete(r.Context(), id); err != nil {
		writeError(w, http.StatusNotFound, "mail config not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
