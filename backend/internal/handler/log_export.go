package handler

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/audit"
	"github.com/rpicx-open/backend/internal/logexport"
	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/model"
)

// Spec 17-2：日志导出的同步上限与时间跨度上限。
// 超过上限不静默截断——被截断的导出文件会被当成完整取证材料使用，宁可拒绝并提示缩小范围。
// 更大的数据量应走异步导出任务（log_export_tasks 表已就位，接线见 Spec 17 报告「未完成项」）。
const (
	logExportMaxRows = 5000
	logExportMaxSpan = 31 * 24 * time.Hour
)

// logExportKindMeta 描述一种可导出的日志表。
// label/prefix/headers 只影响导出文件的呈现，不参与查询。
type logExportKindMeta struct {
	label   string
	prefix  string
	headers []string
}

// logExportKinds 是导出白名单：未登记的表名一律拒绝，绝不把请求参数拼进表名。
var logExportKinds = map[string]logExportKindMeta{
	"violations": {
		label:   "violation-logs",
		prefix:  "violation-logs",
		headers: []string{"时间", "ID", "用户 ID", "资源 ID", "违规类型", "详情"},
	},
	"user-actions": {
		label:   "user-action-logs",
		prefix:  "user-action-logs",
		headers: []string{"时间", "ID", "用户 ID", "操作", "IP", "User-Agent", "详情"},
	},
	"api-access": {
		label:   "api-access-logs",
		prefix:  "api-access-logs",
		headers: []string{"时间", "ID", "用户 ID", "API Key", "方法", "端点", "状态码", "耗时(ms)", "IP", "User-Agent", "Referer", "查询串"},
	},
	"admin-access": {
		label:   "admin-access-logs",
		prefix:  "admin-access-logs",
		headers: []string{"时间", "ID", "管理员 ID", "动作", "对象类型", "对象 ID", "IP", "详情"},
	},
	"audit-logs": {
		label:   "audit-logs",
		prefix:  "audit-logs",
		headers: []string{"时间", "ID", "操作者", "角色", "动作", "对象类型", "对象 ID", "结果", "状态码", "请求 ID", "IP", "变更摘要"},
	},
}

// logExtra 是范围条件这类用等值过滤器表达不了的附加查询（与列表接口共用）。
type logExtra func(*gorm.DB) *gorm.DB

// applyLogKindFilters 把查询串解析成与列表接口完全相同的筛选条件。
// 列表与导出共用这一份实现，避免「列表看到的行」与「导出的行」在筛选语义上漂移。
func applyLogKindFilters(kind string, values url.Values, q *logQuery) (logExtra, error) {
	switch kind {
	case "violations":
		if f, ok, err := uuidFilter(values, "user_id"); err != nil {
			return nil, err
		} else if ok {
			q.filters = append(q.filters, f)
		}
		if f, ok, err := uuidFilter(values, "asset_id"); err != nil {
			return nil, err
		} else if ok {
			q.filters = append(q.filters, f)
		}
		if f, ok := textFilter(values, "violation_type", "violation_type"); ok {
			q.filters = append(q.filters, f)
		}
		return nil, nil
	case "user-actions":
		if f, ok, err := uuidFilter(values, "user_id"); err != nil {
			return nil, err
		} else if ok {
			q.filters = append(q.filters, f)
		}
		if f, ok := textFilter(values, "action", "action"); ok {
			q.filters = append(q.filters, f)
		}
		return nil, nil
	case "api-access":
		if f, ok, err := uuidFilter(values, "user_id"); err != nil {
			return nil, err
		} else if ok {
			q.filters = append(q.filters, f)
		}
		if f, ok, err := uuidFilter(values, "api_key_id"); err != nil {
			return nil, err
		} else if ok {
			q.filters = append(q.filters, f)
		}
		if f, ok := textFilter(values, "method", "method"); ok {
			q.filters = append(q.filters, f)
		}
		if f, ok := textFilter(values, "endpoint", "endpoint"); ok {
			q.filters = append(q.filters, f)
		}
		extra := func(db *gorm.DB) *gorm.DB {
			raw := strings.TrimSpace(firstValue(values, "status"))
			if raw == "" {
				if ms := strings.TrimSpace(firstValue(values, "min_latency_ms")); ms != "" {
					if n, err := atoiSafe(ms); err == nil {
						return db.Where("latency_ms >= ?", n)
					}
				}
				return db
			}
			low, high, ok := statusRange(raw)
			if !ok {
				return db.Where("1 = 0")
			}
			if high == 0 {
				return db.Where("status_code = ?", low)
			}
			return db.Where("status_code >= ? AND status_code < ?", low, high)
		}
		return extra, nil
	case "admin-access":
		if f, ok, err := uuidFilter(values, "admin_id"); err != nil {
			return nil, err
		} else if ok {
			q.filters = append(q.filters, f)
		}
		if f, ok := textFilter(values, "action", "action"); ok {
			q.filters = append(q.filters, f)
		}
		if f, ok := textFilter(values, "target_type", "target_type"); ok {
			q.filters = append(q.filters, f)
		}
		if f, ok, err := uuidFilter(values, "target_id"); err != nil {
			return nil, err
		} else if ok {
			q.filters = append(q.filters, f)
		}
		return nil, nil
	case "audit-logs":
		if f, ok := textFilter(values, "action", "action"); ok {
			q.filters = append(q.filters, f)
		}
		if f, ok, err := uuidFilter(values, "actor_id"); err != nil {
			return nil, err
		} else if ok {
			q.filters = append(q.filters, f)
		}
		if f, ok := textFilter(values, "resource", "resource"); ok {
			q.filters = append(q.filters, f)
		}
		if f, ok := textFilter(values, "result", "result"); ok {
			q.filters = append(q.filters, f)
		}
		return nil, nil
	}
	return nil, errInvalid("unsupported log table")
}

func atoiSafe(s string) (int, error) { return strconv.Atoi(s) }

// ExportSpec 一次导出的完整解析结果，同步接口与异步任务共用同一份条件。
// 之所以要能脱离 *http.Request 重建：异步任务把筛选条件原样存进台账，
// worker 重放时没有请求对象，只能从 url.Values 复原——两条路径必须给出同一批行，
// 否则审计里记的条件和实际导出的内容会不一致。
type ExportSpec struct {
	Kind   string
	Format string
	Plain  bool
	Values url.Values

	meta  logExportKindMeta
	query logQuery
	extra logExtra
}

// parseExportSpec 校验表名/格式白名单并解析筛选条件；不校验时间跨度（同步 31 天、
// 异步 92 天是两条独立的产品口径，留给各自调用点）。
func parseExportSpec(values url.Values, plain bool) (*ExportSpec, error) {
	kind := strings.TrimSpace(values.Get("table"))
	meta, ok := logExportKinds[kind]
	if !ok {
		return nil, errInvalid("unsupported log table")
	}
	format := strings.TrimSpace(values.Get("format"))
	if format == "" {
		format = logexport.FormatTXT
	}
	if !logexport.ValidFormat(format) {
		return nil, errInvalid("unsupported format")
	}
	q, err := parseLogQueryValues(values)
	if err != nil {
		return nil, err
	}
	extra, err := applyLogKindFilters(kind, values, &q)
	if err != nil {
		return nil, err
	}
	return &ExportSpec{Kind: kind, Format: format, Plain: plain, Values: values, meta: meta, query: q, extra: extra}, nil
}

func (s *ExportSpec) baseDB(db *gorm.DB) *gorm.DB {
	q := db.Model(exportModel(s.Kind)).
		Where("created_at >= ? AND created_at <= ?", s.query.start, s.query.end)
	for _, f := range s.query.filters {
		q = q.Where(f.column+" = ?", f.value)
	}
	if s.extra != nil {
		q = s.extra(q)
	}
	return q
}

// CountExport 返回该条件命中的行数（异步任务据此拒绝超限请求，而不是静默截断）。
func (h *LogQueryHandler) CountExport(spec *ExportSpec) (int64, error) {
	var total int64
	if err := spec.baseDB(h.db).Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return 0, err
	}
	return total, nil
}

// RenderExport 按条件取行并组装成可写文件。maxRows 是硬上限：取满即止，
// 由调用方先 Count 决定是否允许，渲染层不静默丢数据。
func (h *LogQueryHandler) RenderExport(spec *ExportSpec, maxRows int) (logexport.Table, error) {
	rows, err := h.exportRows(spec.Kind, spec.baseDB(h.db), spec.Plain, maxRows)
	if err != nil {
		return logexport.Table{}, err
	}
	return logexport.Table{Sheet: spec.meta.label, Headers: spec.meta.headers, Rows: rows}, nil
}

// Export 同步导出日志为 TXT / XLSX（GET /api/v1/admin/logs/export）。
//
// 权限：与日志列表同源的路由级 RBAC（log:read）；导出是敏感读，每次调用都写审计
// （动作 admin.log.export，含格式、行数、时间范围与筛选条件摘要）。
// 文件不落盘：直接在响应里流回，避免「导出文件留在公开可访问目录」这一类问题。
// 明文（plain=true，邮箱/手机号不脱敏）仅 super_admin，另记 admin.log.export_plain。
func (h *LogQueryHandler) Export(w http.ResponseWriter, r *http.Request) {
	actorID, ok := middleware.UserID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	values := r.URL.Query()
	plain := values.Get("plain") == "true"
	spec, err := parseExportSpec(values, plain)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if spec.query.end.Sub(spec.query.start) > logExportMaxSpan {
		writeError(w, http.StatusBadRequest, "time span exceeds 31 days, narrow the range")
		return
	}
	if spec.Plain {
		if !h.ActorIsSuperAdmin(r.Context(), actorID) {
			writeError(w, http.StatusForbidden, "plaintext export requires super_admin")
			return
		}
	}

	total, err := h.CountExport(spec)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}
	if total > logExportMaxRows {
		writeError(w, http.StatusBadRequest,
			fmt.Sprintf("too many rows (%d > %d), narrow the time range or add filters", total, logExportMaxRows))
		return
	}

	table, err := h.RenderExport(spec, logExportMaxRows)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}
	var buf bytes.Buffer
	if err := table.Write(&buf, spec.Format); err != nil {
		writeError(w, http.StatusInternalServerError, "render failed")
		return
	}

	action := audit.ActionAdminLogExport
	if spec.Plain {
		action = audit.ActionAdminLogExportPlain
	}
	_ = h.auditAdmin(r, action, spec.Kind, map[string]interface{}{
		"format": spec.Format,
		"rows":   total,
		"plain":  spec.Plain,
		"start":  spec.query.start.Format(time.RFC3339),
		"end":    spec.query.end.Format(time.RFC3339),
		"filter": filterSummary(values),
	})

	w.Header().Set("Content-Type", logexport.ContentType(spec.Format))
	w.Header().Set("Content-Disposition",
		`attachment; filename="`+table.Filename(spec.meta.prefix, spec.Format, time.Now(), uuid.NewString())+`"`)
	// 前后端跨源部署时，浏览器默认不把 Content-Disposition 暴露给 fetch，
	// 不声明 expose 就拿不到服务端文件名（只能退回前端兜底名）。
	w.Header().Set("Access-Control-Expose-Headers", "Content-Disposition")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func exportModel(kind string) interface{} {
	switch kind {
	case "violations":
		return &model.ViolationLog{}
	case "user-actions":
		return &model.UserActionLog{}
	case "api-access":
		return &model.ApiAccessLog{}
	case "admin-access":
		return &model.AdminAccessLog{}
	case "audit-logs":
		return &model.AuditLog{}
	}
	return nil
}

// exportRows 按表查询并格式化为字符串行；所有取值交给 logexport 渲染层统一清洗/转义。
// plain=false 时操作者邮箱按 D8 脱敏；true 只有 super_admin 能拿到（调用点已校验）。
func (h *LogQueryHandler) exportRows(kind string, db *gorm.DB, plain bool, maxRows int) ([][]string, error) {
	limit := maxRows
	if limit <= 0 {
		limit = logExportMaxRows
	}
	switch kind {
	case "violations":
		var logs []model.ViolationLog
		if err := db.Order("created_at asc").Limit(limit).Find(&logs).Error; err != nil {
			return nil, err
		}
		rows := make([][]string, 0, len(logs))
		for _, l := range logs {
			rows = append(rows, []string{
				fmtTime(l.CreatedAt), l.ID.String(), uuidStr(l.UserID), uuidStr(l.AssetID),
				l.ViolationType, string(l.Detail),
			})
		}
		return rows, nil
	case "user-actions":
		var logs []model.UserActionLog
		if err := db.Order("created_at asc").Limit(limit).Find(&logs).Error; err != nil {
			return nil, err
		}
		rows := make([][]string, 0, len(logs))
		for _, l := range logs {
			rows = append(rows, []string{
				fmtTime(l.CreatedAt), l.ID.String(), l.UserID.String(), l.Action,
				strPtr(l.IPAddress), l.UserAgent, string(l.Detail),
			})
		}
		return rows, nil
	case "api-access":
		var logs []model.ApiAccessLog
		if err := db.Order("created_at asc").Limit(limit).Find(&logs).Error; err != nil {
			return nil, err
		}
		rows := make([][]string, 0, len(logs))
		for _, l := range logs {
			rows = append(rows, []string{
				fmtTime(l.CreatedAt), l.ID.String(), uuidStr(l.UserID), uuidStr(l.APIKeyID),
				l.Method, l.Endpoint, fmt.Sprintf("%d", l.StatusCode), fmt.Sprintf("%d", l.LatencyMs),
				strPtr(l.IPAddress), l.UserAgent, l.Referer, l.QueryString,
			})
		}
		return rows, nil
	case "admin-access":
		var logs []model.AdminAccessLog
		if err := db.Order("created_at asc").Limit(limit).Find(&logs).Error; err != nil {
			return nil, err
		}
		rows := make([][]string, 0, len(logs))
		for _, l := range logs {
			rows = append(rows, []string{
				fmtTime(l.CreatedAt), l.ID.String(), l.AdminID.String(), l.Action,
				l.TargetType, uuidStr(l.TargetID), strPtr(l.IPAddress), string(l.Detail),
			})
		}
		return rows, nil
	case "audit-logs":
		var logs []model.AuditLog
		if err := db.Order("created_at asc").Limit(limit).Find(&logs).Error; err != nil {
			return nil, err
		}
		// 操作者邮箱按 D8 默认脱敏；只有 plain 任务（仅 super_admin 可创建）才落明文。
		emailByID := h.actorEmails(logs)
		rows := make([][]string, 0, len(logs))
		for _, l := range logs {
			actor := uuidStr(l.ActorID)
			if l.ActorID != nil {
				if email := emailByID[*l.ActorID]; email != "" {
					if plain {
						actor = email
					} else {
						actor = audit.MaskEmail(email)
					}
				}
			}
			rows = append(rows, []string{
				fmtTime(l.CreatedAt), l.ID.String(), actor, l.ActorRole, l.Action,
				l.Resource, uuidStr(l.ResourceID), l.Result, fmt.Sprintf("%d", l.StatusCode),
				l.RequestID, l.IPAddress, summarizeJSON(l.After),
			})
		}
		return rows, nil
	}
	return nil, errInvalid("unsupported log table")
}

// actorEmails 批量取操作者邮箱（列表接口同一查询口径）。
func (h *LogQueryHandler) actorEmails(logs []model.AuditLog) map[uuid.UUID]string {
	ids := make([]uuid.UUID, 0, len(logs))
	for _, l := range logs {
		if l.ActorID != nil {
			ids = append(ids, *l.ActorID)
		}
	}
	out := map[uuid.UUID]string{}
	if len(ids) == 0 {
		return out
	}
	var users []struct {
		ID    uuid.UUID `gorm:"column:id"`
		Email string    `gorm:"column:email"`
	}
	h.db.Model(&model.User{}).Where("id IN ?", ids).Select("id, email").Scan(&users)
	for _, u := range users {
		out[u.ID] = u.Email
	}
	return out
}

func fmtTime(t time.Time) string { return t.Format("2006-01-02 15:04:05") }

// ActorIsSuperAdmin 读调用者的真实角色。D8 把「看明文」限定在超级管理员，
// 而 RBAC 的 log:read 分不出普通管理员与超管，所以这里必须查角色而不是查权限点。
func (h *LogQueryHandler) ActorIsSuperAdmin(ctx context.Context, actorID uuid.UUID) bool {
	var role string
	if err := h.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", actorID).Select("role").Scan(&role).Error; err != nil {
		return false
	}
	return role == "super_admin"
}

func uuidStr(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return id.String()
}

func strPtr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// summarizeJSON 把 JSON 摘要压成单行；清洗与公式转义仍由渲染层负责。
func summarizeJSON(raw []byte) string {
	s := strings.TrimSpace(string(raw))
	if s == "{}" || s == "null" {
		return ""
	}
	return s
}

// filterSummary 生成审计里的筛选条件摘要：只收非空查询参数，避免把整串 URL 原样落库。
func filterSummary(values url.Values) string {
	parts := make([]string, 0, len(values))
	for _, key := range []string{"user_id", "asset_id", "api_key_id", "admin_id", "target_id", "actor_id", "action", "violation_type", "method", "endpoint", "status", "target_type", "resource", "result", "min_latency_ms"} {
		if v := strings.TrimSpace(values.Get(key)); v != "" {
			parts = append(parts, key+"="+clampString(v, 64))
		}
	}
	return strings.Join(parts, "&")
}
