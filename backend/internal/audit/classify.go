package audit

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"

	"github.com/rpicx-open/backend/internal/model"
)

// 违规类型取值，与 Spec 07 对齐。
const (
	ViolationAuditRejected = "audit_rejected"
	ViolationURLBanned     = "url_banned"
	ViolationReported      = "reported"
	ViolationTakedown      = "takedown"
)

type ViolationEvent struct {
	AssetID uuid.UUID
	UserID  uuid.UUID
	Type    string
	Detail  interface{}
}

type UserActionEvent struct {
	UserID    uuid.UUID
	Action    string
	IPAddress string
	UserAgent string
	Detail    interface{}
}

type AdminAccessEvent struct {
	AdminID    uuid.UUID
	Action     string
	TargetType string
	TargetID   uuid.UUID
	IPAddress  string
	Detail     interface{}
}

type ApiAccessEvent struct {
	APIKeyID    uuid.UUID
	ProjectID   uuid.UUID
	UserID      uuid.UUID
	Endpoint    string
	Method      string
	StatusCode  int
	LatencyMs   int
	IPAddress   string
	UserAgent   string
	Referer     string
	QueryString string
}

// 下面四个方法供业务模块直接写入对应分表；detail 一律走统一脱敏。
func (h *Hub) Violation(_ context.Context, e ViolationEvent) error {
	return h.submitEvent(e)
}

func (h *Hub) UserAction(_ context.Context, e UserActionEvent) error {
	return h.submitEvent(e)
}

func (h *Hub) AdminAccess(_ context.Context, e AdminAccessEvent) error {
	return h.submitEvent(e)
}

func (h *Hub) ApiAccess(_ context.Context, e ApiAccessEvent) error {
	return h.submitEvent(e)
}

func (h *Hub) submitEvent(event interface{}) error {
	if h == nil {
		return ErrInvalidAuditAction
	}
	row, err := buildEventRow(event)
	if err != nil {
		return err
	}
	h.Submit(row)
	return nil
}

// buildEventRow 把分表事件转成待写入的行，脱敏与字段裁剪集中在这里。
func buildEventRow(event interface{}) (interface{}, error) {
	switch e := event.(type) {
	case ViolationEvent:
		detail, err := jsonValue(e.Detail)
		if err != nil {
			return nil, err
		}
		vt := e.Type
		if vt == "" {
			vt = ViolationAuditRejected
		}
		return &model.ViolationLog{
			ID:            uuid.New(),
			AssetID:       ptrUUID(e.AssetID),
			UserID:        ptrUUID(e.UserID),
			ViolationType: clampLen(vt, 50),
			Detail:        datatypes.JSON(detail),
			CreatedAt:     time.Now(),
		}, nil
	case UserActionEvent:
		if e.UserID == uuid.Nil || e.Action == "" {
			return nil, ErrInvalidAuditAction
		}
		detail, err := jsonValue(e.Detail)
		if err != nil {
			return nil, err
		}
		return &model.UserActionLog{
			ID:        uuid.New(),
			UserID:    e.UserID,
			Action:    clampLen(e.Action, maxUserActionLen),
			IPAddress: nullIP(e.IPAddress),
			UserAgent: clampLen(e.UserAgent, 255),
			Detail:    datatypes.JSON(detail),
			CreatedAt: time.Now(),
		}, nil
	case AdminAccessEvent:
		if e.AdminID == uuid.Nil || e.Action == "" {
			return nil, ErrInvalidAuditAction
		}
		detail, err := jsonValue(e.Detail)
		if err != nil {
			return nil, err
		}
		return &model.AdminAccessLog{
			ID:         uuid.New(),
			AdminID:    e.AdminID,
			Action:     clampLen(e.Action, 100),
			TargetType: clampLen(e.TargetType, 50),
			TargetID:   ptrUUID(e.TargetID),
			IPAddress:  nullIP(e.IPAddress),
			Detail:     datatypes.JSON(detail),
			CreatedAt:  time.Now(),
		}, nil
	case ApiAccessEvent:
		return &model.ApiAccessLog{
			ID:          uuid.New(),
			APIKeyID:    ptrUUID(e.APIKeyID),
			ProjectID:   ptrUUID(e.ProjectID),
			UserID:      ptrUUID(e.UserID),
			Endpoint:    clampLen(e.Endpoint, 255),
			Method:      clampLen(e.Method, 10),
			StatusCode:  e.StatusCode,
			LatencyMs:   e.LatencyMs,
			IPAddress:   nullIP(e.IPAddress),
			UserAgent:   clampLen(e.UserAgent, 512),
			Referer:     clampLen(e.Referer, 1024),
			QueryString: clampLen(SanitizeQuery(e.QueryString), 2048),
			CreatedAt:   time.Now(),
		}, nil
	}
	return nil, ErrInvalidAuditAction
}

// violationActionTypes 是明确属于「文件违规」的动作；封禁、举报、下架等模块后续直接复用这张表。
var violationActionTypes = map[string]string{
	"asset.takedown":      ViolationTakedown,
	"asset.report":        ViolationReported,
	"asset.report_accept": ViolationReported,
	"url.ban":             ViolationURLBanned,
	"domain.blocked":      ViolationURLBanned,
}

const maxUserActionLen = 50

// personalActionPrefixes 是「账号自身行为」：即使是管理员做出的登录、改密、上传、
// 删除域名，也应出现在他本人的操作历史里，而不是只进管理员日志。
var personalActionPrefixes = []string{
	"auth.", "session.", "api_token.", "asset.", "album.",
}

func isPersonalAction(action string) bool {
	for _, prefix := range personalActionPrefixes {
		if strings.HasPrefix(action, prefix) {
			return true
		}
	}
	return false
}

// mirrorRows 把一条总审计记录按语义分流到分表，业务模块无需各自维护日志表。
// isAdminActor 为 true 时落管理员日志，否则落用户可见的操作历史。
func mirrorRows(a *model.AuditLog, isAdminActor bool) []interface{} {
	if a.ActorID == nil {
		return nil
	}
	out := make([]interface{}, 0, 2)
	if !isPersonalAction(a.Action) && (isAdminActor || strings.HasPrefix(a.Action, "admin.")) {
		out = append(out, &model.AdminAccessLog{
			ID:         uuid.New(),
			AdminID:    *a.ActorID,
			Action:     clampLen(a.Action, 100),
			TargetType: clampLen(a.Resource, 50),
			TargetID:   a.ResourceID,
			IPAddress:  nullIP(a.IPAddress),
			Detail:     combinedDetail(a),
			CreatedAt:  a.CreatedAt,
		})
	} else {
		out = append(out, &model.UserActionLog{
			ID:        uuid.New(),
			UserID:    *a.ActorID,
			Action:    clampLen(a.Action, maxUserActionLen),
			IPAddress: nullIP(a.IPAddress),
			UserAgent: clampLen(a.UserAgent, 255),
			Detail:    combinedDetail(a),
			CreatedAt: a.CreatedAt,
		})
	}
	if vt, ok := violationActionTypes[a.Action]; ok {
		out = append(out, &model.ViolationLog{
			ID:            uuid.New(),
			AssetID:       a.ResourceID,
			UserID:        ownerFromDetail(a),
			ViolationType: vt,
			Detail:        combinedDetail(a),
			CreatedAt:     a.CreatedAt,
		})
	} else if a.Action == ActionModerationTransition && rejectedDecision(a.Metadata) {
		out = append(out, &model.ViolationLog{
			ID:            uuid.New(),
			AssetID:       a.ResourceID,
			UserID:        ownerFromDetail(a),
			ViolationType: ViolationAuditRejected,
			Detail:        combinedDetail(a),
			CreatedAt:     a.CreatedAt,
		})
	}
	return out
}

func combinedDetail(a *model.AuditLog) datatypes.JSON {
	raw, err := jsonValue(map[string]interface{}{
		"resource":    a.Resource,
		"resource_id": a.ResourceID,
		"before":      rawJSON(a.Before),
		"after":       rawJSON(a.After),
		"metadata":    rawJSON(a.Metadata),
	})
	if err != nil {
		return datatypes.JSON([]byte(`{}`))
	}
	return datatypes.JSON(raw)
}

func rawJSON(v datatypes.JSON) interface{} {
	if len(v) == 0 {
		return nil
	}
	var out interface{}
	if err := json.Unmarshal(v, &out); err != nil {
		return nil
	}
	return out
}

// rejectedDecision 识别审核驳回类动作的结论字段，避免各模块重复造轮子。
func rejectedDecision(metadata datatypes.JSON) bool {
	var m map[string]interface{}
	if err := json.Unmarshal(metadata, &m); err != nil {
		return false
	}
	for _, k := range []string{"result", "decision", "status", "to", "state", "action"} {
		v, ok := m[k]
		if !ok {
			continue
		}
		s, ok := v.(string)
		if !ok {
			continue
		}
		s = strings.ToLower(s)
		if strings.Contains(s, "reject") || strings.Contains(s, "banned") || strings.Contains(s, "blocked") {
			return true
		}
	}
	_, ok := m["violation_type"]
	return ok
}

// ownerFromDetail 取违规文件的归属用户，便于 violation_logs 按用户维度查询。
func ownerFromDetail(a *model.AuditLog) *uuid.UUID {
	var m map[string]interface{}
	if err := json.Unmarshal(a.Metadata, &m); err != nil {
		return nil
	}
	for _, k := range []string{"user_id", "owner_id", "asset_user_id"} {
		if v, ok := m[k].(string); ok {
			if id, err := uuid.Parse(v); err == nil {
				return ptrUUID(id)
			}
		}
	}
	return nil
}
