package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/admin"
	"github.com/rpicx-open/backend/internal/audit"
	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/model"
)

type OAuthConfigHandler struct {
	service *admin.OAuthConfigService
	audit   *audit.Logger
	refresh func() error
}

func NewOAuthConfigHandler(service *admin.OAuthConfigService, logger *audit.Logger, refresh ...func() error) *OAuthConfigHandler {
	var fn func() error
	if len(refresh) > 0 {
		fn = refresh[0]
	}
	return &OAuthConfigHandler{service: service, audit: logger, refresh: fn}
}
func (h *OAuthConfigHandler) log(r *http.Request, action string, id *uuid.UUID) {
	actor, ok := middleware.UserID(r)
	if !ok || h.audit == nil {
		return
	}
	_ = h.audit.Log(r.Context(), audit.Entry{ActorID: &actor, Action: action, Resource: "oauth_config", ResourceID: id, IPAddress: clientIP(r), UserAgent: r.UserAgent()})
}

// redactOAuth 返回配置列表项。client_id 是 OAuth 应用公开标识（用于编辑表单回填），
// 只有 client_secret 属于机密且从不随列表返回。
func redactOAuth(config model.OAuthConfig) map[string]interface{} {
	return map[string]interface{}{"id": config.ID, "provider": config.Provider, "client_id": config.ClientID, "redirect_url": config.RedirectURL, "enabled": config.Enabled, "created_at": config.CreatedAt}
}

// redactWithSecretHint 在列表项上补「密钥是否已配置 + 末 4 位掩码」（Spec 17-3）。
// 解密只发生在服务端：接口里绝不出现完整 client_secret，太短的密钥连尾号也不给，
// 免得掩码本身几乎等于原文。
func (h *OAuthConfigHandler) redactWithSecretHint(r *http.Request, config model.OAuthConfig) map[string]interface{} {
	out := redactOAuth(config)
	out["secret_configured"] = false
	credentials, err := h.service.Credentials(r.Context(), config.ID)
	if err != nil {
		return out
	}
	secret := credentials["client_secret"]
	if secret == "" {
		return out
	}
	out["secret_configured"] = true
	if len(secret) > 8 {
		out["secret_tail"] = secret[len(secret)-4:]
	}
	return out
}

func (h *OAuthConfigHandler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.service.List(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to list OAuth configs")
		return
	}
	out := make([]map[string]interface{}, 0, len(items))
	for _, item := range items {
		out = append(out, h.redactWithSecretHint(r, item))
	}
	writeAPIJSON(w, http.StatusOK, map[string]interface{}{"items": out})
}
func (h *OAuthConfigHandler) Save(w http.ResponseWriter, r *http.Request) {
	var input struct {
		model.OAuthConfig
		Credentials  map[string]string `json:"credentials"`
		ClientSecret string            `json:"client_secret"`
	}
	if json.NewDecoder(r.Body).Decode(&input) != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid request")
		return
	}
	// 兼容两种提交方式：顶层 client_secret 或 credentials.client_secret
	credentials := input.Credentials
	if strings.TrimSpace(input.ClientSecret) != "" {
		if credentials == nil {
			credentials = map[string]string{}
		}
		credentials["client_secret"] = strings.TrimSpace(input.ClientSecret)
	}
	if err := h.service.Save(r.Context(), &input.OAuthConfig, credentials); err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	if h.refresh != nil {
		if err := h.refresh(); err != nil {
			writeAPIError(w, http.StatusBadRequest, "OAuth runtime refresh failed")
			return
		}
	}
	h.log(r, "oauth_config.save", &input.ID)
	writeAPIJSON(w, http.StatusOK, redactOAuth(input.OAuthConfig))
}
func (h *OAuthConfigHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(strings.TrimPrefix(r.URL.Path, "/api/v1/admin/oauth-configs/"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid config id")
		return
	}
	if err := h.service.Delete(r.Context(), id); err != nil {
		writeAPIError(w, http.StatusNotFound, "OAuth config not found")
		return
	}
	if h.refresh != nil {
		_ = h.refresh()
	}
	h.log(r, "oauth_config.delete", &id)
	w.WriteHeader(http.StatusNoContent)
}
