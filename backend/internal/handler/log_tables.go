package handler

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/audit"
	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/security"
)

// LogQueryHandler 提供 Spec 07 四类日志的查询接口。
// 权限分层：/admin/logs/* 走 RBAC 且 admin_access_logs 仅管理员可见；
// /me/* 只返回当前登录用户自己的记录。
type LogQueryHandler struct {
	db    *gorm.DB
	audit *audit.Logger
}

func NewLogQueryHandler(db *gorm.DB, hub ...*audit.Hub) (*LogQueryHandler, error) {
	logger, err := audit.NewLogger(db, hub...)
	if err != nil {
		return nil, err
	}
	return &LogQueryHandler{db: db, audit: logger}, nil
}

func (h *LogQueryHandler) SetAudit(logger *audit.Logger) {
	if h != nil && logger != nil {
		h.audit = logger
	}
}

const (
	logDefaultRange = 30 * 24 * time.Hour
	logMaxLimit     = 100
)

type logQuery struct {
	start    time.Time
	end      time.Time
	limit    int
	offset   int
	filters  []logFilter
	orderDir string
}

type logFilter struct {
	column string
	value  interface{}
}

// parseLogQuery 统一解析时间范围与分页；缺省只扫最近 30 天，避免全表扫描。
func parseLogQuery(r *http.Request) (logQuery, error) {
	return parseLogQueryValues(r.URL.Query())
}

// parseLogQueryValues 与 parseLogQuery 同一实现，只是入参换成 url.Values：
// 异步导出任务把筛选条件原样存进台账，worker 重放时手里没有 *http.Request。
// 两条路径必须共用这一份解析，否则「列表看到的行」和「异步导出的行」会慢慢漂移。
func parseLogQueryValues(values url.Values) (logQuery, error) {
	q := logQuery{start: time.Now().Add(-logDefaultRange), end: time.Now(), limit: 20, orderDir: "created_at desc"}
	if v := strings.TrimSpace(values.Get("start")); v != "" {
		t, err := parseLogTime(v, false)
		if err != nil {
			return q, err
		}
		q.start = t
	}
	if v := strings.TrimSpace(values.Get("end")); v != "" {
		t, err := parseLogTime(v, true)
		if err != nil {
			return q, err
		}
		q.end = t
	}
	if q.end.Before(q.start) {
		return q, errInvalid("end must not be before start")
	}
	if v := strings.TrimSpace(values.Get("limit")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return q, errInvalid("invalid limit")
		}
		if n > 0 {
			q.limit = n
		}
	}
	if q.limit > logMaxLimit {
		q.limit = logMaxLimit
	}
	if v := strings.TrimSpace(values.Get("offset")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return q, errInvalid("invalid offset")
		}
		if n > 0 {
			q.offset = n
		}
	}
	if v := strings.TrimSpace(values.Get("order")); v == "asc" {
		q.orderDir = "created_at asc"
	}
	return q, nil
}

// parseLogTime 接受 RFC3339 / 空格分隔时间 / YYYY-MM-DD（后者按当天首尾时刻）。
// URL 查询串里 +08:00 会被解码成空格，因此额外容忍这种写法。
func parseLogTime(v string, endOfDay bool) (time.Time, error) {
	layouts := []string{time.RFC3339, time.RFC3339Nano, "2006-01-02 15:04:05", "2006-01-02"}
	for _, candidate := range []string{v, normalizeLogTime(v)} {
		for _, layout := range layouts {
			if t, err := time.Parse(layout, candidate); err == nil {
				if layout == "2006-01-02" && endOfDay {
					return t.Add(24*time.Hour - time.Nanosecond), nil
				}
				return t, nil
			}
		}
	}
	return time.Time{}, errInvalid("invalid time: " + v)
}

// 查询串里 +08:00 会被 URL 解码成 " 08:00"（-08:00 原样保留），解析前补回时区符号。
var reDecodedOffset = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}(?:\.\d+)?) ([+-]?\d{2}:?\d{2})$`)

func normalizeLogTime(v string) string {
	match := reDecodedOffset.FindStringSubmatch(v)
	if len(match) != 3 {
		return v
	}
	offset := match[2]
	if offset[0] == '+' || offset[0] == '-' {
		return match[1] + offset
	}
	return match[1] + "+" + offset
}

type errInvalid string

func (e errInvalid) Error() string { return string(e) }

func uuidFilter(values map[string][]string, key string) (logFilter, bool, error) {
	raw := strings.TrimSpace(firstValue(values, key))
	if raw == "" {
		return logFilter{}, false, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return logFilter{}, false, errInvalid("invalid " + key)
	}
	return logFilter{column: key, value: id}, true, nil
}

func firstValue(values map[string][]string, key string) string {
	if v, ok := values[key]; ok && len(v) > 0 {
		return v[0]
	}
	return ""
}

func textFilter(values map[string][]string, key, column string) (logFilter, bool) {
	raw := strings.TrimSpace(firstValue(values, key))
	if raw == "" {
		return logFilter{}, false
	}
	return logFilter{column: column, value: raw}, true
}

// runLogQuery 执行 count + 分页查询，返回统一 {items,total} 结构。
func (h *LogQueryHandler) runLogQuery(w http.ResponseWriter, r *http.Request, dest interface{}, q logQuery, extra func(*gorm.DB) *gorm.DB) {
	db := h.db.Model(dest).Where("created_at >= ? AND created_at <= ?", q.start, q.end)
	for _, f := range q.filters {
		db = db.Where(f.column+" = ?", f.value)
	}
	if extra != nil {
		db = extra(db)
	}
	var total int64
	if err := db.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}
	if err := db.Order(q.orderDir).Limit(q.limit).Offset(q.offset).Scan(dest).Error; err != nil {
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": dest, "total": total})
}

func (h *LogQueryHandler) Violations(w http.ResponseWriter, r *http.Request) {
	q, err := parseLogQuery(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err = applyLogKindFilters("violations", r.URL.Query(), &q); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var rows []model.ViolationLog
	h.runLogQuery(w, r, &rows, q, nil)
}

func (h *LogQueryHandler) UserActions(w http.ResponseWriter, r *http.Request) {
	q, err := parseLogQuery(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err = applyLogKindFilters("user-actions", r.URL.Query(), &q); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var rows []model.UserActionLog
	h.runLogQuery(w, r, &rows, q, nil)
}

func (h *LogQueryHandler) ApiAccess(w http.ResponseWriter, r *http.Request) {
	q, err := parseLogQuery(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	extra, err := applyLogKindFilters("api-access", r.URL.Query(), &q)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var rows []model.ApiAccessLog
	h.runLogQuery(w, r, &rows, q, extra)
}

func (h *LogQueryHandler) AdminAccess(w http.ResponseWriter, r *http.Request) {
	q, err := parseLogQuery(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err = applyLogKindFilters("admin-access", r.URL.Query(), &q); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var rows []model.AdminAccessLog
	h.runLogQuery(w, r, &rows, q, nil)
}

// Retention 返回各类日志的在线/备份保留策略。
func (h *LogQueryHandler) Retention(w http.ResponseWriter, r *http.Request) {
	var rows []model.LogRetentionPolicy
	if err := h.db.Order("log_table").Find(&rows).Error; err != nil {
		writeError(w, http.StatusInternalServerError, "query failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": rows, "total": len(rows)})
}

// UpdateRetention 更新保留策略；天数下限守住网安法第 21 条的 6 个月留存要求。
func (h *LogQueryHandler) UpdateRetention(w http.ResponseWriter, r *http.Request) {
	var body struct {
		LogTable       string `json:"log_table"`
		OnlineDays     int    `json:"online_days"`
		BackupDays     int    `json:"backup_days"`
		ArchiveEnabled *bool  `json:"archive_enabled"`
		Note           string `json:"note"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	allowed := map[string]bool{
		"violation_logs": true, "user_action_logs": true, "api_access_logs": true,
		"admin_access_logs": true, "audit_logs": true, "waf_block_logs": true,
	}
	if !allowed[body.LogTable] {
		writeError(w, http.StatusBadRequest, "unknown log_table")
		return
	}
	if body.OnlineDays < 180 || body.BackupDays < 180 {
		writeError(w, http.StatusBadRequest, "retention must be at least 180 days")
		return
	}
	if body.BackupDays < body.OnlineDays {
		writeError(w, http.StatusBadRequest, "backup_days must cover online_days")
		return
	}
	var policy model.LogRetentionPolicy
	if err := h.db.Where("log_table = ?", body.LogTable).First(&policy).Error; err != nil {
		writeError(w, http.StatusNotFound, "retention policy not found")
		return
	}
	policy.OnlineDays = body.OnlineDays
	policy.BackupDays = body.BackupDays
	if body.ArchiveEnabled != nil {
		policy.ArchiveEnabled = *body.ArchiveEnabled
	}
	if body.Note != "" {
		policy.Note = clampString(body.Note, 255)
	}
	policy.UpdatedAt = time.Now()
	if err := h.db.Save(&policy).Error; err != nil {
		writeError(w, http.StatusInternalServerError, "update failed")
		return
	}
	_ = h.auditAdmin(r, "admin.log.retention.update", "log_retention", map[string]interface{}{"log_table": body.LogTable, "online_days": body.OnlineDays, "backup_days": body.BackupDays})
	writeJSON(w, http.StatusOK, policy)
}

// statusRange 解析 status 过滤：2xx/4xx 返回 [low,high) 区间，精确码返回 high=0。
func statusRange(raw string) (int, int, bool) {
	if len(raw) == 3 && (strings.HasSuffix(raw, "xx") || strings.HasSuffix(raw, "XX")) {
		digit := raw[0]
		if digit < '1' || digit > '5' {
			return 0, 0, false
		}
		low := int(digit-'0') * 100
		return low, low + 100, true
	}
	code, err := strconv.Atoi(raw)
	if err != nil || code < 100 || code > 599 {
		return 0, 0, false
	}
	return code, 0, true
}

func clampString(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// ArchiveJobs 展示备份/归档作业台账，管理员据此确认「已备份才清理」。
func (h *LogQueryHandler) ArchiveJobs(w http.ResponseWriter, r *http.Request) {
	q, err := parseLogQuery(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	values := r.URL.Query()
	if f, ok := textFilter(values, "log_table", "log_table"); ok {
		q.filters = append(q.filters, f)
	}
	if f, ok := textFilter(values, "status", "status"); ok {
		q.filters = append(q.filters, f)
	}
	var rows []model.LogArchiveJob
	h.runLogQuery(w, r, &rows, q, nil)
}

// 项目自有桶的日志投递配置（用户侧备份开关）。
func (h *LogQueryHandler) currentUser(r *http.Request) (uuid.UUID, bool) {
	return middleware.UserID(r)
}

func (h *LogQueryHandler) MySecurityLogs(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	q, err := parseLogQuery(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	q.filters = append(q.filters, logFilter{column: "user_id", value: userID})
	if f, ok := textFilter(r.URL.Query(), "action", "action"); ok {
		q.filters = append(q.filters, f)
	}
	var rows []model.UserActionLog
	h.runLogQuery(w, r, &rows, q, nil)
}

func (h *LogQueryHandler) MyViolations(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	q, err := parseLogQuery(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	q.filters = append(q.filters, logFilter{column: "user_id", value: userID})
	var rows []model.ViolationLog
	h.runLogQuery(w, r, &rows, q, nil)
}

func (h *LogQueryHandler) MyApiUsage(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	q, err := parseLogQuery(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	q.filters = append(q.filters, logFilter{column: "user_id", value: userID})
	var rows []model.ApiAccessLog
	h.runLogQuery(w, r, &rows, q, nil)
}

// Hub 供关停时刷写残留日志。
func (h *LogQueryHandler) Hub() *audit.Hub { return h.audit.Hub() }

func (h *LogQueryHandler) auditAdmin(r *http.Request, action, target string, detail map[string]interface{}) error {
	if h.audit == nil {
		return nil
	}
	actorID, ok := middleware.UserID(r)
	if !ok {
		return nil
	}
	return h.audit.Log(r.Context(), audit.Entry{
		ActorID:   &actorID,
		Action:    action,
		Resource:  target,
		IPAddress: security.ClientIP(r),
		UserAgent: r.UserAgent(),
		Metadata:  detail,
	})
}
