package handler

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/audit"
	"github.com/rpicx-open/backend/internal/middleware"
)

// PersonalDataHandler 实现《隐私政策》第八章承诺的两项权利：取得个人数据副本、申请注销账号。
//
// 取数一律用**显式列名单**而不是 SELECT *：这份文件会原样交给用户，
// 密码哈希、TOTP 密钥、令牌哈希、存储凭证这类字段必须结构性地取不出来，
// 而不是依赖"记得脱敏"。
type PersonalDataHandler struct {
	db    *gorm.DB
	audit *audit.Logger
}

func NewPersonalDataHandler(db *gorm.DB) (*PersonalDataHandler, error) {
	if db == nil {
		return nil, errors.New("db is required")
	}
	return &PersonalDataHandler{db: db}, nil
}

func (h *PersonalDataHandler) SetAudit(logger *audit.Logger) {
	if h != nil && logger != nil {
		h.audit = logger
	}
}

const exportRowLimit = 20000

// section 描述一份要导出的数据。
type section struct {
	name  string
	table string
	cols  string
	where string
	order string
	limit int
}

func (h *PersonalDataHandler) sections(userID string) []section {
	byUser := "user_id = ?"
	return []section{
		{name: "account", table: "users",
			cols:  "id, email, phone, phone_verified, nickname, avatar_url, role, register_ip, last_login_ip, referer_policy, storage_quota_bytes, storage_used_bytes, daily_upload_count, monthly_traffic_bytes, deactivate_status, deactivate_requested_at, created_at, updated_at",
			where: "id = ?", order: "created_at"},
		{name: "sessions", table: "sessions",
			cols:  "device_name, user_agent, ip_address, last_seen_at, expires_at, revoked_at, created_at",
			where: byUser, order: "created_at DESC", limit: exportRowLimit},
		{name: "external_identities", table: "external_identities",
			cols: "provider, provider_id, email, created_at", where: byUser, order: "created_at"},
		{name: "assets", table: "assets",
			cols:  "object_key, original_name, media_type, mime_type, size_bytes, status, moderation_status, shot_at, created_at, deleted_at",
			where: byUser, order: "created_at DESC", limit: exportRowLimit},
		{name: "media_metadata", table: "media_metadata",
			cols:  "exif, latitude, longitude, camera_make, camera_model, width, height, duration_ms, frame_rate, codec, iso, focal_length, shutter_speed",
			where: "asset_id IN (SELECT id FROM assets WHERE user_id = ?)", order: "asset_id", limit: exportRowLimit},
		{name: "projects", table: "projects",
			cols: "id, slug, name, created_at, updated_at", where: "created_by = ?", order: "created_at"},
		{name: "project_api_keys", table: "project_api_keys",
			cols:  "id, name, key_prefix, revoked_at, created_at",
			where: "project_id IN (SELECT id FROM projects WHERE created_by = ?)", order: "created_at"},
		{name: "api_tokens", table: "api_tokens",
			cols: "name, revoked_at, created_at", where: byUser, order: "created_at"},
		{name: "user_action_logs", table: "user_action_logs",
			cols: "action, ip_address, user_agent, detail, created_at", where: byUser, order: "created_at DESC", limit: exportRowLimit},
		{name: "violation_logs", table: "violation_logs",
			cols: "asset_id, violation_type, detail, created_at", where: byUser, order: "created_at DESC", limit: exportRowLimit},
		{name: "api_access_logs", table: "api_access_logs",
			cols:  "endpoint, method, status_code, latency_ms, ip_address, user_agent, referer, query_string, created_at",
			where: byUser, order: "created_at DESC", limit: exportRowLimit},
		{name: "notifications", table: "notification_sent",
			cols: "type, reference_id, recipient_email", where: "recipient_email = (SELECT email FROM users WHERE id = ?)",
			order: "recipient_email", limit: exportRowLimit},
	}
}

// Export 处理 GET /api/v1/me/data-export。只接受调用者本人身份，不接受任何 user_id 参数。
// 某一段取数失败不会让整个请求失败，也不会被静默吞掉：段名会出现在 incomplete_sections 里，
// 用户能知道副本不完整，服务端日志留下原因。
func (h *PersonalDataHandler) Export(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r)
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	ctx := r.Context()
	data := make(map[string]any, len(h.sections("")))
	incomplete := []string{}
	for _, s := range h.sections(userID.String()) {
		var rows []map[string]any
		q := h.db.WithContext(ctx).Table(s.table).Select(s.cols).Where(s.where, userID)
		if s.order != "" {
			q = q.Order(s.order)
		}
		if s.limit > 0 {
			q = q.Limit(s.limit)
		}
		if err := q.Scan(&rows).Error; err != nil {
			logInternal(r, "personal data export section failed", err)
			incomplete = append(incomplete, s.name)
			continue
		}
		if s.name == "account" {
			if len(rows) == 0 {
				writeAPIError(w, http.StatusNotFound, "账号数据不可用")
				return
			}
			data["account"] = rows[0]
			continue
		}
		data[s.name] = rows
	}

	payload := map[string]any{
		"generated_at": time.Now().UTC().Format(time.RFC3339),
		"scope_note":   "本文件为平台记录的与您相关的个人数据副本。不含密码、双因子密钥、令牌明文、存储与第三方服务凭证。",
		"data":         data,
		"not_included": []string{
			"文件本体（请从对象存储或控制台自行下载）",
			"媒体审核流转记录与合规举证件（依法长期留存，仅相应权限人员可见）",
			"管理员侧操作记录（涉及他人个人信息，不在个人副本范围内）",
		},
	}
	if len(incomplete) > 0 {
		payload["incomplete_sections"] = incomplete
		payload["incomplete_note"] = "以上数据段本次取回失败，请稍后重试或联系客服获取完整副本。"
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition",
		fmt.Sprintf("attachment; filename=\"rpicx-personal-data-%s.json\"", time.Now().UTC().Format("20060102")))
	writeAPIJSON(w, http.StatusOK, payload)
}

// RequestDeactivate 处理 POST /api/v1/me/deactivate：写入与管理员审批通道相同的字段，
// 使「用户提交 → 管理员审批」这条既有链路能被用户自己发起，而不是只能靠客服代提。
func (h *PersonalDataHandler) RequestDeactivate(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r)
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	ctx := r.Context()
	var current struct {
		DeactivateStatus string `gorm:"column:deactivate_status"`
	}
	if err := h.db.WithContext(ctx).Table("users").Select("deactivate_status").Where("id = ?", userID).Scan(&current).Error; err != nil {
		internalAPIError(w, r, err)
		return
	}
	// pending_review 才是"等管理员处理"的队列态：管理员后台的通过/拒绝按钮只对 pending_review 渲染，
	// 而 approve 会把状态写成 grace_period。若这里直接写 grace_period，等于用户自己把自己批了。
	if current.DeactivateStatus == "pending_review" || current.DeactivateStatus == "grace_period" {
		writeAPIError(w, http.StatusConflict, "已有注销申请在处理中，如需撤回可调用撤销接口")
		return
	}
	now := time.Now()
	if err := h.db.WithContext(ctx).Table("users").Where("id = ?", userID).
		Updates(map[string]any{"deactivate_status": "pending_review", "deactivate_requested_at": now}).Error; err != nil {
		internalAPIError(w, r, err)
		return
	}
	h.record(r, auditActionDeactivateRequest, userID, map[string]interface{}{"requested_at": now})
	writeAPIJSON(w, http.StatusOK, map[string]string{
		"status":  "pending_admin_approval",
		"message": "注销申请已提交，管理员处理后将停止服务并按《隐私政策》的留存期限处理数据；如需撤回可调用本接口的撤销方式",
	})
}

// CancelDeactivate 处理 DELETE /api/v1/me/deactivate：撤回尚未处理的注销申请。
func (h *PersonalDataHandler) CancelDeactivate(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r)
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	res := h.db.WithContext(r.Context()).Table("users").Where("id = ? AND deactivate_status = ?", userID, "pending_review").
		Updates(map[string]any{"deactivate_status": "none", "deactivate_requested_at": nil})
	if res.Error != nil {
		internalAPIError(w, r, res.Error)
		return
	}
	if res.RowsAffected == 0 {
		writeAPIError(w, http.StatusNotFound, "没有待处理的注销申请")
		return
	}
	h.record(r, auditActionDeactivateCancel, userID, nil)
	writeAPIJSON(w, http.StatusOK, map[string]string{"status": "cancelled", "message": "注销申请已撤回，账号保持可用"})
}

const (
	auditActionDeactivateRequest = "auth.deactivate.request"
	auditActionDeactivateCancel  = "auth.deactivate.cancel"
)

func (h *PersonalDataHandler) record(r *http.Request, action string, userID uuid.UUID, meta map[string]interface{}) {
	if h.audit == nil {
		return
	}
	_ = h.audit.Log(r.Context(), audit.Entry{
		ActorID: &userID, Action: action, Resource: "user", ResourceID: &userID,
		IPAddress: clientIP(r), UserAgent: r.UserAgent(), Metadata: meta,
	})
}

func logInternal(r *http.Request, message string, err error) {
	// 导出各段涉及不同表，出错原因可能是列名或权限；原文只进服务端日志，不回显给用户。
	log.Printf("%s: %s %s: %v", message, r.Method, r.URL.Path, err)
}
