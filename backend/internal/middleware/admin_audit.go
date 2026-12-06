package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/audit"
)

// EntryWriter 只声明审计写入能力，便于测试注入，也避免与具体 Logger 实现耦合。
type EntryWriter interface {
	Log(context.Context, audit.Entry) error
}

type adminActorKey struct{}

// AdminActor 由鉴权中间件回填给外层 AdminAudit。
// 必须在「上游放指针、下游填字段」：鉴权发生在路由内侧，它 WithContext 出来的
// 用户身份没法回传给已经拿到原始 request 的外层中间件。
type AdminActor struct {
	UserID uuid.UUID
	Marked bool
}

// NewAdminActorContext 安装一个可被内侧回填的调用者记录。
func NewAdminActorContext(ctx context.Context) (context.Context, *AdminActor) {
	actor := &AdminActor{}
	return context.WithValue(ctx, adminActorKey{}, actor), actor
}

// MarkAdminActor 记录本次请求的调用者，供 AdminAudit 落审计时取用。
func MarkAdminActor(ctx context.Context, userID uuid.UUID) {
	actor, ok := ctx.Value(adminActorKey{}).(*AdminActor)
	if !ok || actor == nil {
		return
	}
	actor.UserID = userID
	actor.Marked = true
}

// adminAuditPrefix 是管理面路径前缀：只有它下面的写操作需要统一留痕。
const adminAuditPrefix = "/api/v1/admin/"

// adminAuditBodyLimit 限制摘要体积：审计要的是「改了什么」，不是请求体的完整副本。
// 超出部分只记字节数，正文丢弃（Logger 落库前还有一道 8KB 截断兜底）。
const adminAuditBodyLimit = 4 << 10

// adminAuditBodyTypes 是会被解析成「变更后摘要」的请求体类型。
// 上传类（multipart）与二进制体只记 Content-Type 与字节数：
// 把二进制大文件原样读进内存再落审计表，既拖垮请求路径也把审计表撑爆。
var adminAuditBodyTypes = []string{"application/json", "text/json"}

// shouldAuditAdminRequest 结合映射表判定这次请求是否要留痕：
//   - 管理端写操作（POST/PUT/PATCH/DELETE）无条件留痕，映射缺失也走兜底动作，绝不「忘了登记就不记」；
//   - 只读方法里只有登记为敏感的（导出、查看明文、回显转发头）留痕，
//     普通列表读不记，否则审计会被翻页淹没，真正需要取证的配置变更反而找不到。
func shouldAuditAdminRequest(method string, rule *audit.AdminRouteRule) bool {
	if audit.IsWriteMethod(method) {
		return true
	}
	return rule != nil && rule.Sensitive && method == http.MethodGet
}

// adminResource 取 /api/v1/admin/ 之后的首段作为资源名（cdn-configs、mail-configs、waf…）。
// 映射表没登记的路由用它兜底，保持与历史 admin.config.* 记录相同的可检索性。
func adminResource(path string) string {
	rest := strings.TrimPrefix(path, adminAuditPrefix)
	if rest == path {
		return ""
	}
	if idx := strings.IndexByte(rest, '/'); idx >= 0 {
		rest = rest[:idx]
	}
	return rest
}

// AdminAudit 为管理面写接口与敏感读接口补统一审计留痕（S-28 → Spec 17-12）。
//
// 装配层原先靠「某个 handler 构造函数是否带 auditLogger」决定有没有审计，漏掉的
// 接口（SMTP/存储/审核开关/webhook/WAF 白名单/日志保留策略）
// 变更完全无痕——而这些恰恰是能削弱审核、放行攻击流量或销毁取证数据的操作。
// 本中间件按 audit.AdminRouteRules 这张「路由 → 动作」映射表覆盖全部管理端路由：
//   - 动作名、对象类型来自映射表，与 handler 侧的业务动作保持同一套命名；
//   - 对象 ID 取路径通配段（UUID 落 resource_id，非 UUID 落 metadata.object_key）；
//   - 变更前后摘要：请求体 JSON 进 after 字段（脱敏由 audit.Logger 统一做）；
//     before 只有 handler 自己能读到旧值，因此 handler 已留痕的请求不再重复落一行，
//     中间件只给「没人记」的路由兜底；
//   - 结果/状态码/请求 ID：状态码取响应结果，请求 ID 由审计上下文补齐。
//
// 新增接口自动纳入（未登记时落 admin.config.<method> 并标 mapped=false），
// 是否漏登记由 audit 包的覆盖守卫测试负责报错。
func AdminAudit(writer EntryWriter, clientIP func(*http.Request) string, next http.Handler) http.Handler {
	if writer == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, adminAuditPrefix) {
			next.ServeHTTP(w, r)
			return
		}
		rule, params, mapped := audit.MatchAdminRoute(r.Method, r.URL.Path)
		if !shouldAuditAdminRequest(r.Method, rule) {
			next.ServeHTTP(w, r)
			return
		}

		ctx, actor := NewAdminActorContext(r.Context())
		ctx, scope := ensureRequestScope(ctx)
		w.Header().Set(RequestIDHeader, scope.RequestID)

		// 先取走请求体摘要再交给业务 handler：读完必须原样接回，否则 handler 拿到空 body。
		var bodyAfter interface{}
		bodyMeta := map[string]interface{}{}
		if audit.IsWriteMethod(r.Method) {
			bodyAfter, bodyMeta = captureAdminBody(r)
		} else {
			// 敏感读（导出条件、明文开关）的取证价值全在 query 上：
			// 「谁按什么条件把成批数据捞了出去」只能靠查询串还原，脱敏后原样入档。
			if raw := r.URL.RawQuery; raw != "" {
				bodyMeta["query"] = audit.SanitizeQuery(raw)
			}
		}

		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r.WithContext(ctx))

		if !actor.Marked {
			// 没拿到调用者就不写「幽灵审计」，但请求本身照常响应。
			return
		}
		if scope.HasLogged() {
			// handler 已经按业务动作留痕（带变更前后完整摘要），不再重复落一行通用动作。
			return
		}

		ip := r.RemoteAddr
		if clientIP != nil {
			ip = clientIP(r)
		}
		action := audit.ActionAdminConfigFallback + strings.ToLower(r.Method)
		objectType := adminResource(r.URL.Path)
		if mapped {
			action, objectType = rule.Action, rule.ObjectType
		}
		metadata := map[string]interface{}{
			"path":        r.URL.Path,
			"method":      r.Method,
			"status":      recorder.status,
			"object_type": objectType,
		}
		if !mapped {
			// mapped=false 是给审计检索用的信号：这条来自未登记的写路由，需要补登记。
			metadata["mapped"] = false
		}
		if key := objectKeyRef(params); key != "" {
			// 非 UUID 的对象主键（feature-configs 的 {key}、WAF 白名单的自增 ID）。
			metadata["object_key"] = key
		}
		for k, v := range bodyMeta {
			metadata[k] = v
		}

		entry := audit.Entry{
			ActorID:    &actor.UserID,
			ActorRole:  scope.ActorRole,
			RequestID:  scope.RequestID,
			Action:     action,
			Resource:   objectType,
			IPAddress:  ip,
			UserAgent:  r.UserAgent(),
			After:      bodyAfter,
			Metadata:   metadata,
			Result:     adminResult(recorder.status),
			StatusCode: recorder.status,
		}
		if id, ok := objectID(params); ok {
			entry.ResourceID = &id
		}
		_ = writer.Log(ctx, entry)
	})
}

// adminResult 把响应码翻成审计的结果列：被拒绝的尝试（401/403）与执行失败必须可单独检索。
func adminResult(status int) string {
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return "denied"
	case status >= 400:
		return "failed"
	default:
		return "success"
	}
}

// objectID 从映射表捕获的通配段里取对象主键。
// 路径里的 {id} 未必是 UUID（feature-configs 用字符串 key、WAF 白名单用自增 ID），
// 非 UUID 的由调用方按 metadata.object_key 记录，不能因为解析失败就丢掉对象定位。
func objectID(params map[string]string) (uuid.UUID, bool) {
	for _, name := range []string{"id", "key"} {
		raw, ok := params[name]
		if !ok {
			continue
		}
		if id, err := uuid.Parse(raw); err == nil {
			return id, true
		}
	}
	return uuid.Nil, false
}

// objectKeyRef 返回非 UUID 的对象标识（用于 metadata.object_key）。
func objectKeyRef(params map[string]string) string {
	for _, name := range []string{"key", "id"} {
		if raw, ok := params[name]; ok && raw != "" {
			if _, err := uuid.Parse(raw); err != nil {
				return raw
			}
		}
	}
	return ""
}

// captureAdminBody 读取请求体前 adminAuditBodyLimit 字节做「变更后摘要」，
// 并把未消费的部分接回 r.Body，保证业务 handler 读到完整请求。
// 返回 (摘要值, 需要落进 metadata 的补充说明)。
func captureAdminBody(r *http.Request) (interface{}, map[string]interface{}) {
	meta := map[string]interface{}{}
	if r.Body == nil {
		meta["body"] = "empty"
		return nil, meta
	}
	contentType := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]))
	jsonBody := false
	for _, t := range adminAuditBodyTypes {
		if contentType == t {
			jsonBody = true
			break
		}
	}
	if !jsonBody {
		// 非 JSON 体（图片、multipart）不入档正文，只留下「传了什么类型、多大」。
		if contentType == "" {
			meta["body"] = "empty"
			return nil, meta
		}
		meta["body_type"] = contentType
		if r.ContentLength > 0 {
			meta["body_bytes"] = r.ContentLength
		}
		return nil, meta
	}

	head := make([]byte, adminAuditBodyLimit+1)
	n, _ := io.ReadAtLeast(r.Body, head, len(head))
	consumed := head[:n]
	r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(consumed), r.Body))
	if n == 0 {
		meta["body"] = "empty"
		return nil, meta
	}

	if n > adminAuditBodyLimit {
		consumed = consumed[:adminAuditBodyLimit]
		meta["body_truncated"] = true
		meta["body_bytes"] = r.ContentLength
	}

	var decoded interface{}
	dec := json.NewDecoder(bytes.NewReader(consumed))
	dec.UseNumber()
	if err := dec.Decode(&decoded); err != nil {
		// 截断导致的半截 JSON 也在这里暴露：宁可只留类型与字节数，也不把原文写进审计。
		meta["body_type"] = contentType
		meta["body_unparsed"] = true
		return nil, meta
	}
	// 脱敏交给 audit.Logger 的 jsonValue 统一处理（所有进日志表的 JSON 都过同一道闸），
	// 这里不重复实现，避免两处口径漂移。
	return decoded, meta
}
