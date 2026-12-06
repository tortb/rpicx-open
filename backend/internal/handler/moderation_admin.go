package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/audit"
	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/moderation"
	"github.com/rpicx-open/backend/internal/service"
	"github.com/rpicx-open/backend/internal/storage"
)

type ModerationAdminHandler struct {
	service        *moderation.AdminService
	webhook        func(context.Context, service.WebhookEvent) error
	audit          *audit.Logger
	onAssetBlocked func(ctx context.Context, assetID, fileName, reason string) error
	storage        interface {
		Engine(context.Context, uuid.UUID) (storage.StorageEngine, error)
		CDNDomain(context.Context, uuid.UUID) (string, error)
	}
}

// SetAudit wires an audit logger so moderation decisions are recorded
// (BE-9.6).
func (h *ModerationAdminHandler) SetAudit(logger *audit.Logger) { h.audit = logger }

// SetOnAssetBlocked 设置资产封禁后的回调（如发送邮件通知）。
func (h *ModerationAdminHandler) SetOnAssetBlocked(fn func(ctx context.Context, assetID, fileName, reason string) error) {
	h.onAssetBlocked = fn
}

func NewModerationAdminHandler(adminSvc *moderation.AdminService, routers ...interface {
	Engine(context.Context, uuid.UUID) (storage.StorageEngine, error)
	CDNDomain(context.Context, uuid.UUID) (string, error)
}) *ModerationAdminHandler {
	var router interface {
		Engine(context.Context, uuid.UUID) (storage.StorageEngine, error)
		CDNDomain(context.Context, uuid.UUID) (string, error)
	}
	if len(routers) > 0 {
		router = routers[0]
	}
	return &ModerationAdminHandler{service: adminSvc, storage: router}
}
func (h *ModerationAdminHandler) SetWebhook(enqueue func(context.Context, service.WebhookEvent) error) {
	h.webhook = enqueue
}

// ModerationAuditView 是审核队列中每条审核记录的视图（含阿里云内容安全结果）。
type ModerationAuditView struct {
	FromStatus string    `json:"from_status"`
	ToStatus   string    `json:"to_status"`
	Provider   string    `json:"provider"`
	Reason     string    `json:"reason"`
	CreatedAt  time.Time `json:"created_at"`
}

// moderationItem 携带资产 + 其完整审核流水（机器审核/人工审核历史）。
type moderationItem struct {
	model.Asset
	Audits []ModerationAuditView `json:"moderation_audits"`
}

// loadAudits 批量加载指定资产的审核流水并按资产分组。
func loadAudits(ctx context.Context, db *gorm.DB, assetIDs []uuid.UUID) map[uuid.UUID][]ModerationAuditView {
	result := make(map[uuid.UUID][]ModerationAuditView, len(assetIDs))
	if len(assetIDs) == 0 {
		return result
	}
	var audits []model.ModerationAudit
	if err := db.WithContext(ctx).Where("asset_id IN ?", assetIDs).Order("created_at").Find(&audits).Error; err != nil {
		return result
	}
	for _, a := range audits {
		result[a.AssetID] = append(result[a.AssetID], ModerationAuditView{
			FromStatus: a.FromStatus,
			ToStatus:   a.ToStatus,
			Provider:   a.Provider,
			Reason:     a.Reason,
			CreatedAt:  a.CreatedAt,
		})
	}
	return result
}

func (h *ModerationAdminHandler) List(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	status := r.URL.Query().Get("status")
	assets, err := h.service.List(r.Context(), status, limit)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to list moderation queue")
		return
	}
	ids := make([]uuid.UUID, 0, len(assets))
	for _, a := range assets {
		ids = append(ids, a.ID)
	}
	auditMap := loadAudits(r.Context(), h.service.DB(), ids)
	items := make([]moderationItem, 0, len(assets))
	for _, a := range assets {
		items = append(items, moderationItem{Asset: a, Audits: auditMap[a.ID]})
	}
	writeAPIJSON(w, http.StatusOK, map[string]interface{}{"items": items})
}

// Stats 返回审核状态统计与最近一次阿里云机器审核时间（管理后台概览同步）。
func (h *ModerationAdminHandler) Stats(w http.ResponseWriter, r *http.Request) {
	stats, err := h.service.Stats(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to load moderation stats")
		return
	}
	writeAPIJSON(w, http.StatusOK, stats)
}
func (h *ModerationAdminHandler) Transition(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(strings.TrimPrefix(r.URL.Path, "/api/v1/admin/moderation/"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid asset id")
		return
	}
	var input struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if json.NewDecoder(r.Body).Decode(&input) != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid request")
		return
	}
	if input.Status != "approved" && input.Status != "blocked" {
		writeAPIError(w, http.StatusBadRequest, "invalid moderation status")
		return
	}
	if err := h.service.Transition(r.Context(), id, input.Status, input.Reason); err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	if h.audit != nil {
		actorID, _ := middleware.UserID(r)
		_ = h.audit.Log(r.Context(), audit.Entry{
			ActorID:    &actorID,
			Action:     audit.ActionModerationTransition,
			Resource:   "asset",
			ResourceID: &id,
			IPAddress:  clientIP(r),
			UserAgent:  r.UserAgent(),
			Metadata:   map[string]string{"status": input.Status, "reason": input.Reason},
		})
	}
	if h.webhook != nil && input.Status == "blocked" {
		_ = h.webhook(r.Context(), service.WebhookEvent{ID: id.String(), Type: "asset.blocked", AssetID: id.String(), Timestamp: time.Now().Unix(), Data: map[string]interface{}{"reason": input.Reason}})
	}
	if h.onAssetBlocked != nil && input.Status == "blocked" {
		go func() {
			defer func() { _ = recover() }()
			_ = h.onAssetBlocked(context.Background(), id.String(), "", input.Reason)
		}()
	}
	writeAPIJSON(w, http.StatusOK, map[string]string{"status": input.Status})
}
