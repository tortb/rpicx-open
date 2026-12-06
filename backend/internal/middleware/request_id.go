package middleware

import (
	"context"
	"net/http"
	"regexp"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/audit"
)

// RequestIDHeader 是请求关联标识的入站/出站头名。
const RequestIDHeader = "X-Request-Id"

// 入站值必须收窄形态：审计里的 request_id 会出现在日志检索与前端列表，
// 放任任意字符串等于允许日志注入（换行、超长、伪造关联链）。
var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,64}$`)

// RequestID 为每个请求分配（或透传）一个关联标识，写入响应头并装进请求级审计上下文。
// 上游网关已经带 X-Request-Id 时沿用其值，全链路才能用同一个 ID 串起来。
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := requestIDOrGenerate(r)
		w.Header().Set(RequestIDHeader, id)
		ctx, scope := ensureRequestScope(r.Context())
		scope.RequestID = id
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// requestIDOrGenerate 取入站 X-Request-Id（形态不合法视为伪造并丢弃），没有就新建一个。
func requestIDOrGenerate(r *http.Request) string {
	if id := RequestIDOf(r); id != "" {
		return id
	}
	return uuid.NewString()
}

// RequestIDOf 返回当前请求的关联标识；未安装上下文且没有入站头时为空串。
func RequestIDOf(r *http.Request) string {
	if scope := audit.RequestScopeFrom(r.Context()); scope != nil && scope.RequestID != "" {
		return scope.RequestID
	}
	if raw := r.Header.Get(RequestIDHeader); requestIDPattern.MatchString(raw) {
		return raw
	}
	return ""
}

// ensureRequestScope 保证请求带着审计上下文往下走：
// AdminAudit 可能独立装配（测试、嵌入式部署），此时自己补一个并生成 ID。
func ensureRequestScope(ctx context.Context) (context.Context, *audit.RequestScope) {
	if scope := audit.RequestScopeFrom(ctx); scope != nil {
		if scope.RequestID == "" {
			scope.RequestID = uuid.NewString()
		}
		return ctx, scope
	}
	scope := &audit.RequestScope{RequestID: uuid.NewString()}
	return audit.WithRequestScope(ctx, scope), scope
}
