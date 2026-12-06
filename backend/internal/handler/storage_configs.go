package handler

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/rpicx-open/backend/internal/admin"
	"github.com/rpicx-open/backend/internal/audit"
	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

type StorageConfigHandler struct {
	service    *admin.StorageConfigService
	audit      *audit.Logger
	invalidate func(uuid.UUID)
}

func NewStorageConfigHandler(service *admin.StorageConfigService, logger *audit.Logger, invalidate ...func(uuid.UUID)) *StorageConfigHandler {
	var fn func(uuid.UUID)
	if len(invalidate) > 0 {
		fn = invalidate[0]
	}
	return &StorageConfigHandler{service: service, audit: logger, invalidate: fn}
}
func (h *StorageConfigHandler) log(r *http.Request, action string, id *uuid.UUID) {
	actor, ok := middleware.UserID(r)
	if !ok || h.audit == nil {
		return
	}
	_ = h.audit.Log(r.Context(), audit.Entry{ActorID: &actor, Action: action, Resource: "storage_config", ResourceID: id, IPAddress: clientIP(r), UserAgent: r.UserAgent()})
}
func redactConfig(config model.StorageConfig) map[string]interface{} {
	return map[string]interface{}{"id": config.ID, "name": config.Name, "driver": config.Driver, "endpoint": config.Endpoint, "bucket": config.Bucket, "region": config.Region, "base_path": config.BasePath, "cdn_domain": config.CDNDomain, "is_default": config.IsDefault, "enabled": config.Enabled, "credentials": map[string]string{"access_key": security.RedactSecret("configured"), "secret_key": security.RedactSecret("configured")}}
}
func (h *StorageConfigHandler) List(w http.ResponseWriter, r *http.Request) {
	configs, err := h.service.List(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list storage configs")
		return
	}
	items := make([]map[string]interface{}, 0, len(configs))
	for _, config := range configs {
		items = append(items, redactConfig(config))
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": items})
}
func (h *StorageConfigHandler) Save(w http.ResponseWriter, r *http.Request) {
	// 字段级 DTO：不再把整个请求体反序列化进 model.StorageConfig。
	// 内嵌 model 时 owner_type/owner_id/created_at 都是客户端可写字段（mass assignment），
	// 调用方能把自己的桶伪造成平台节点、或把平台节点挂到任意用户名下。
	var input struct {
		ID          uuid.UUID         `json:"id"`
		Name        string            `json:"name"`
		Driver      string            `json:"driver"`
		Endpoint    string            `json:"endpoint"`
		Bucket      string            `json:"bucket"`
		Region      string            `json:"region"`
		BasePath    string            `json:"base_path"`
		CDNDomain   string            `json:"cdn_domain"`
		IsDefault   bool              `json:"is_default"`
		Enabled     bool              `json:"enabled"`
		Credentials map[string]string `json:"credentials"`
	}
	if json.NewDecoder(r.Body).Decode(&input) != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	config := model.StorageConfig{
		ID: input.ID, Name: input.Name, Driver: input.Driver, Endpoint: input.Endpoint,
		Bucket: input.Bucket, Region: input.Region, BasePath: input.BasePath, CDNDomain: input.CDNDomain,
		IsDefault: input.IsDefault, Enabled: input.Enabled,
	}
	if err := h.service.Save(r.Context(), &config, input.Credentials); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if h.invalidate != nil {
		h.invalidate(config.ID)
	}
	h.log(r, "storage_config.save", &config.ID)
	writeJSON(w, http.StatusOK, redactConfig(config))
}
func (h *StorageConfigHandler) Test(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/v1/admin/storage-configs/"), "/test"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid config id")
		return
	}
	if err := h.service.Test(r.Context(), id); err != nil {
		// 不回显底层错误（可能带出内部主机名/端口/凭据片段）：详情仅记服务端日志，脱敏后留存
		log.Printf("storage config test failed: id=%s: %s", id, security.RedactSecret(err.Error()))
		writeError(w, http.StatusBadRequest, mapProjectError(err))
		return
	}
	h.log(r, "storage_config.test", &id)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
func (h *StorageConfigHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(strings.TrimPrefix(r.URL.Path, "/api/v1/admin/storage-configs/"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid config id")
		return
	}
	if err := h.service.Delete(r.Context(), id); err != nil {
		// 解绑守卫：该存储上仍有文件时返回 409 + 文件数，而不是一律 404。
		if writeStorageError(w, err) {
			return
		}
		writeError(w, http.StatusNotFound, "storage config not found")
		return
	}
	if h.invalidate != nil {
		h.invalidate(id)
	}
	h.log(r, "storage_config.delete", &id)
	w.WriteHeader(http.StatusNoContent)
}
