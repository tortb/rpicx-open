package handler

import (
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/waf"
)

// WafHandler 管理后台的 WAF 拦截日志与白名单。
type WafHandler struct {
	svc *waf.Service
}

func NewWafHandler(svc *waf.Service) *WafHandler {
	return &WafHandler{svc: svc}
}

func (h *WafHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	switch {
	case r.Method == http.MethodGet && path == "/api/v1/admin/waf/events":
		h.events(w, r)
	case r.Method == http.MethodGet && path == "/api/v1/admin/waf/allowlist":
		h.listAllowlist(w, r)
	case r.Method == http.MethodPost && path == "/api/v1/admin/waf/allowlist":
		h.addAllowlist(w, r)
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/api/v1/admin/waf/allowlist/"):
		h.deleteAllowlist(w, r)
	default:
		http.NotFound(w, r)
	}
}

// events 拦截日志查询：来源 IP、命中规则、时间，支持按规则组与动作过滤。
// 复用统一日志的时间窗与分页解析，保证和其余日志页行为一致（缺省只扫近 30 天）。
func (h *WafHandler) events(w http.ResponseWriter, r *http.Request) {
	q, err := parseLogQuery(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	values := r.URL.Query()
	items, total, err := h.svc.ListBlocks(r.Context(), waf.BlockQuery{
		Start:     q.start,
		End:       q.end,
		Limit:     q.limit,
		Offset:    q.offset,
		Order:     q.orderDir,
		SourceIP:  firstValue(values, "source_ip"),
		RuleID:    firstValue(values, "rule_id"),
		RuleGroup: firstValue(values, "rule_group"),
		Action:    firstValue(values, "action"),
		NodeName:  firstValue(values, "node_name"),
		Host:      firstValue(values, "host"),
	})
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": items, "total": total})
}

func (h *WafHandler) listAllowlist(w http.ResponseWriter, r *http.Request) {
	// 默认只看生效中的条目；include_expired=1 供排查"为什么这条不生效"时使用
	items, err := h.svc.ListAllowlist(r.Context(), r.URL.Query().Get("include_expired") == "1")
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"items": items, "total": len(items)})
}

func (h *WafHandler) addAllowlist(w http.ResponseWriter, r *http.Request) {
	var in waf.AllowlistInput
	if err := decodeJSONBody(w, r, &in); err != nil {
		return
	}
	row, err := h.svc.AddAllowlist(r.Context(), in, actorOrSystem(r))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, row)
}

func (h *WafHandler) deleteAllowlist(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(strings.TrimPrefix(r.URL.Path, "/api/v1/admin/waf/allowlist/"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效的白名单 ID")
		return
	}
	if err := h.svc.DeleteAllowlist(r.Context(), id); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// WafInternalHandler 边缘 OpenResty 与后端之间的内网接口（X-Agent-Secret 鉴权）。
type WafInternalHandler struct {
	svc *waf.Service
}

func NewWafInternalHandler(svc *waf.Service) *WafInternalHandler {
	return &WafInternalHandler{svc: svc}
}

type wafReportInput struct {
	NodeName string           `json:"node_name"`
	Events   []waf.BlockEvent `json:"events"`
}

// Report 批量上报拦截记录。
func (h *WafInternalHandler) Report(w http.ResponseWriter, r *http.Request) {
	var in wafReportInput
	if err := decodeJSONBody(w, r, &in); err != nil {
		return
	}
	nodeName := in.NodeName
	// 节点名由内网侧提供，统一小写并限长，避免脏值写进日志列
	for i := range in.Events {
		if in.Events[i].NodeName == "" {
			in.Events[i].NodeName = nodeName
		}
	}
	res, err := h.svc.Ingest(r.Context(), in.Events)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// Allowlist 下发白名单快照，边缘按 ttl 缓存后本地判定。
func (h *WafInternalHandler) Allowlist(w http.ResponseWriter, r *http.Request) {
	snapshot, err := h.svc.Snapshot(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}
