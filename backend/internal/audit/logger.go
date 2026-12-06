package audit

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

var ErrInvalidAuditAction = errors.New("audit action is required")

type Entry struct {
	ActorID    *uuid.UUID
	Action     string
	Resource   string
	ResourceID *uuid.UUID
	IPAddress  string
	UserAgent  string
	Before     interface{}
	After      interface{}
	Metadata   interface{}
	// Spec 17-12 必填字段。留空时由 Logger 从请求级上下文（RequestScope）补齐，
	// 因此业务 handler 不必改签名也能带上角色与请求 ID。
	ActorRole  string
	RequestID  string
	Result     string
	StatusCode int
}

type Logger struct {
	db    *gorm.DB
	hub   *Hub
	roles RoleResolver
}

// SetRoleResolver 注入角色解析器，使同步写入路径也能正确区分管理员/用户日志。
func (l *Logger) SetRoleResolver(r RoleResolver) {
	if l != nil {
		l.roles = r
	}
}

// NewLogger 不带 hub 时同步落库（worker、测试），带 hub 时走异步管道。
func NewLogger(db *gorm.DB, hub ...*Hub) (*Logger, error) {
	if db == nil {
		return nil, errors.New("audit database is required")
	}
	l := &Logger{db: db}
	for _, h := range hub {
		if h != nil {
			l.hub = h
		}
	}
	return l, nil
}

// Hub 暴露异步管道，供中间件与关停逻辑使用。
func (l *Logger) Hub() *Hub {
	if l == nil {
		return nil
	}
	return l.hub
}

// UserAction / AdminAccess / Violation / ApiAccess 让业务模块可以直接写指定分表；
// 有 hub 时走异步管道，没有则同步落库（worker、测试）。
func (l *Logger) UserAction(ctx context.Context, e UserActionEvent) error {
	if l == nil {
		return ErrInvalidAuditAction
	}
	if l.hub != nil {
		return l.hub.UserAction(ctx, e)
	}
	return l.writeSync(ctx, e)
}

func (l *Logger) AdminAccess(ctx context.Context, e AdminAccessEvent) error {
	if l == nil {
		return ErrInvalidAuditAction
	}
	if l.hub != nil {
		return l.hub.AdminAccess(ctx, e)
	}
	return l.writeSync(ctx, e)
}

func (l *Logger) Violation(ctx context.Context, e ViolationEvent) error {
	if l == nil {
		return ErrInvalidAuditAction
	}
	if l.hub != nil {
		return l.hub.Violation(ctx, e)
	}
	return l.writeSync(ctx, e)
}

func (l *Logger) ApiAccess(ctx context.Context, e ApiAccessEvent) error {
	if l == nil {
		return ErrInvalidAuditAction
	}
	if l.hub != nil {
		return l.hub.ApiAccess(ctx, e)
	}
	return l.writeSync(ctx, e)
}

func (l *Logger) writeSync(ctx context.Context, event interface{}) error {
	row, err := buildEventRow(event)
	if err != nil {
		return err
	}
	return l.db.WithContext(ctx).Create(row).Error
}

// Log 写入总审计表并按动作分流到四类分表。带 hub 时请求路径只做入队，不等待落库。
func (l *Logger) Log(ctx context.Context, entry Entry) error {
	rows, err := l.buildRows(ctx, entry)
	if err != nil {
		return err
	}
	if l.hub != nil {
		for _, row := range rows {
			l.hub.Submit(row)
		}
		return nil
	}
	db := l.db.WithContext(ctx)
	for _, row := range rows {
		if err := db.Create(row).Error; err != nil {
			return err
		}
	}
	return nil
}

func (l *Logger) buildRows(ctx context.Context, entry Entry) ([]interface{}, error) {
	if entry.Action == "" {
		return nil, ErrInvalidAuditAction
	}
	// 请求级上下文补齐：业务 handler 沿用旧签名写入的审计行也能带上请求 ID 与角色，
	// 这样后台一条管理端操作（含被 RBAC/2FA 拒绝的尝试）都能按 request_id 串起来。
	scope := RequestScopeFrom(ctx)
	if scope != nil {
		if entry.RequestID == "" {
			entry.RequestID = scope.RequestID
		}
		if entry.ActorRole == "" {
			entry.ActorRole = scope.ActorRole
		}
	}
	entry.Result = normalizeResult(entry)
	before, err := jsonValue(entry.Before)
	if err != nil {
		return nil, err
	}
	after, err := jsonValue(entry.After)
	if err != nil {
		return nil, err
	}
	metadata, err := jsonValue(entry.Metadata)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	row := &model.AuditLog{
		ID:         uuid.New(),
		ActorID:    entry.ActorID,
		Action:     clampLen(entry.Action, 100),
		Resource:   clampLen(entry.Resource, 100),
		ResourceID: entry.ResourceID,
		IPAddress:  entry.IPAddress,
		UserAgent:  entry.UserAgent,
		Before:     datatypes.JSON(before),
		After:      datatypes.JSON(after),
		Metadata:   datatypes.JSON(metadata),
		ActorRole:  clampLen(entry.ActorRole, 50),
		RequestID:  clampLen(entry.RequestID, 64),
		Result:     clampLen(entry.Result, 20),
		StatusCode: entry.StatusCode,
		CreatedAt:  now,
	}
	// 带 hub 时只提交总账，分表镜像由后台写库时展开（角色查询不落在请求路径）
	rows := make([]interface{}, 0, 3)
	rows = append(rows, row)
	if l.hub == nil {
		isAdmin := false
		if l.roles != nil && row.ActorID != nil {
			role, err := l.roles(context.Background(), *row.ActorID)
			if err == nil {
				isAdmin = role == "admin" || role == "super_admin"
				// 同步路径（worker、测试）同样补齐角色列，与 hub 后台口径一致。
				if row.ActorRole == "" {
					row.ActorRole = clampLen(role, 50)
				}
			}
		}
		rows = append(rows, mirrorRows(row, isAdmin)...)
	}
	// 告诉外层 AdminAudit「这次请求已经留痕」，避免同一次管理端操作落两条审计行：
	// handler 写的是带变更前后摘要的业务动作，中间件只在它缺席时补一条映射表兜底行。
	if scope != nil {
		scope.MarkLogged(row.Action)
	}
	return rows, nil
}

// normalizeResult 统一 Spec 17-12 要求的「结果」字段：审计检索要能一眼分出成功与失败，
// 所以这一列不允许留空。取值优先级：
//  1. 调用方显式给出的 Result；
//  2. metadata.result —— 既有 handler（登录、锁定、审核结论）通行的表达口径；
//  3. HTTP 状态码（401/403 记 denied，其余 >=400 记 failed，AdminAudit 走这条）；
//  4. 都没有则记 success（管理端 handler 只在变更落地后才写审计）。
func normalizeResult(entry Entry) string {
	if entry.Result != "" {
		return entry.Result
	}
	if fromMetadata := resultFromMetadata(entry.Metadata); fromMetadata != "" {
		return fromMetadata
	}
	switch {
	case entry.StatusCode == http.StatusUnauthorized || entry.StatusCode == http.StatusForbidden:
		return "denied"
	case entry.StatusCode >= 400:
		return "failed"
	default:
		return "success"
	}
}

// resultFromMetadata 读取 metadata 里的 result 字段（支持 map[string]interface{} 与 map[string]string）。
func resultFromMetadata(metadata interface{}) string {
	switch m := metadata.(type) {
	case map[string]interface{}:
		if v, ok := m["result"].(string); ok {
			return strings.TrimSpace(v)
		}
	case map[string]string:
		return strings.TrimSpace(m["result"])
	}
	return ""
}

// mirror helper，供只关心分表的调用方（如中间件）直接使用 hub。
