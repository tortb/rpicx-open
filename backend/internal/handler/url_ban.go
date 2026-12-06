package handler

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/audit"
	"github.com/rpicx-open/backend/internal/middleware"
	"github.com/rpicx-open/backend/internal/urlban"
)

// UrlBanHandler 管理后台的 URL 封禁管理（Spec 02 四）。
// 所有写操作都同步进统一审计日志（Spec 08），本模块不维护独立日志表。
type UrlBanHandler struct {
	svc   *urlban.Service
	audit *audit.Logger
}

func NewUrlBanHandler(svc *urlban.Service, logger ...*audit.Logger) *UrlBanHandler {
	var l *audit.Logger
	if len(logger) > 0 {
		l = logger[0]
	}
	return &UrlBanHandler{svc: svc, audit: l}
}

const urlBanPrefix = "/api/v1/admin/url-bans"

func (h *UrlBanHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	switch {
	case r.Method == http.MethodGet && path == urlBanPrefix:
		h.list(w, r)
	case r.Method == http.MethodPost && path == urlBanPrefix:
		h.create(w, r)
	case r.Method == http.MethodPost && path == urlBanPrefix+"/project-prefix":
		h.banProject(w, r)
	case r.Method == http.MethodPost && path == urlBanPrefix+"/user":
		h.banUser(w, r)
	case r.Method == http.MethodDelete && strings.HasPrefix(path, urlBanPrefix+"/"):
		h.lift(w, r)
	default:
		http.NotFound(w, r)
	}
}

// list 封禁记录列表：按粒度/状态/时间/目标筛选，分页返回。
func (h *UrlBanHandler) list(w http.ResponseWriter, r *http.Request) {
	values := r.URL.Query()
	start, err := parseOptionalTime(values.Get("start"), false)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效的 start 时间")
		return
	}
	end, err := parseOptionalTime(values.Get("end"), true)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效的 end 时间")
		return
	}
	limit, _ := strconv.Atoi(values.Get("limit"))
	offset, _ := strconv.Atoi(values.Get("offset"))
	items, total, err := h.svc.List(r.Context(), urlban.ListQuery{
		PatternType: strings.TrimSpace(values.Get("pattern_type")),
		Source:      strings.TrimSpace(values.Get("source")),
		Status:      strings.TrimSpace(values.Get("status")),
		Pattern:     strings.TrimSpace(values.Get("pattern")),
		Start:       start,
		End:         end,
		Limit:       limit,
		Offset:      offset,
	})
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": items, "total": total})
}

func (h *UrlBanHandler) create(w http.ResponseWriter, r *http.Request) {
	var in urlban.CreateInput
	if err := decodeJSONBody(w, r, &in); err != nil {
		return
	}
	row, err := h.svc.Create(r.Context(), in, actorOrSystem(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.log(r, audit.ActionAdminUrlBan, &row.ID, map[string]interface{}{
		"pattern_type": row.PatternType, "pattern": row.Pattern, "reason": row.Reason, "expires_at": row.ExpiresAt,
	})
	writeJSON(w, http.StatusOK, row)
}

// banProject 封禁某项目整个前缀（pattern_type = project_prefix）。
func (h *UrlBanHandler) banProject(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ProjectID uuid.UUID `json:"project_id"`
		Reason    string    `json:"reason"`
	}
	if err := decodeJSONBody(w, r, &in); err != nil {
		return
	}
	if in.ProjectID == uuid.Nil {
		writeError(w, http.StatusBadRequest, "project_id 不能为空")
		return
	}
	row, err := h.svc.BanProjectPrefix(r.Context(), in.ProjectID, in.Reason, actorOrSystem(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.log(r, audit.ActionAdminUrlBan, &row.ID, map[string]interface{}{
		"pattern_type": row.PatternType, "pattern": row.Pattern, "reason": row.Reason, "scope": "project",
	})
	writeJSON(w, http.StatusOK, row)
}

// banUser 一键封禁该用户名下全部项目（"某用户整个项目都在搞违规内容"的批量入口）。
func (h *UrlBanHandler) banUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		UserID uuid.UUID `json:"user_id"`
		Reason string    `json:"reason"`
	}
	if err := decodeJSONBody(w, r, &in); err != nil {
		return
	}
	if in.UserID == uuid.Nil {
		writeError(w, http.StatusBadRequest, "user_id 不能为空")
		return
	}
	rows, err := h.svc.BanUserProjects(r.Context(), in.UserID, in.Reason, actorOrSystem(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.log(r, audit.ActionAdminUrlBan, nil, map[string]interface{}{
		"scope": "user", "user_id": in.UserID.String(), "reason": in.Reason, "count": len(rows),
	})
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": rows, "total": len(rows)})
}

// lift 解除封禁（软解除，保留历史）。
func (h *UrlBanHandler) lift(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(strings.TrimPrefix(r.URL.Path, urlBanPrefix+"/"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效的封禁 ID")
		return
	}
	row, err := h.svc.Lift(r.Context(), id, actorOrSystem(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.log(r, audit.ActionAdminUrlLift, &row.ID, map[string]interface{}{
		"pattern_type": row.PatternType, "pattern": row.Pattern,
	})
	w.WriteHeader(http.StatusNoContent)
}

func (h *UrlBanHandler) log(r *http.Request, action string, resourceID *uuid.UUID, after interface{}) {
	if h.audit == nil {
		return
	}
	actor, ok := middleware.UserID(r)
	if !ok {
		return
	}
	_ = h.audit.Log(r.Context(), audit.Entry{
		ActorID: &actor, Action: action, Resource: "url_ban", ResourceID: resourceID,
		IPAddress: clientIP(r), UserAgent: r.UserAgent(), After: after,
	})
}

// parseOptionalTime 解析可选的时间过滤参数；为空时返回零值（不过滤）。
// endOfDay=true 时纯日期按当日 23:59:59 处理，方便前端按天筛选。
func parseOptionalTime(raw string, endOfDay bool) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, nil
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t, nil
	}
	t, err := time.ParseInLocation("2006-01-02", raw, time.Local)
	if err != nil {
		return time.Time{}, err
	}
	if endOfDay {
		return t.Add(24*time.Hour - time.Second), nil
	}
	return t, nil
}

// UrlBanInternalHandler 内网接口：向边缘节点下发生效封禁快照与版本号（Spec 02 二 的主动拉取通道）。
// 主通道是节点共享读取 Redis（ban:all / ban:{hash}）；本接口供节点按版本号变化时主动拉增量。
type UrlBanInternalHandler struct {
	svc *urlban.Service
}

func NewUrlBanInternalHandler(svc *urlban.Service) *UrlBanInternalHandler {
	return &UrlBanInternalHandler{svc: svc}
}

func (h *UrlBanInternalHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	entries, version, err := h.svc.Snapshot(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"version":      version,
		"generated_at": time.Now().UTC(),
		"entries":      entries,
	})
}
