package middleware

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/rpicx-open/backend/internal/audit"
)

// ApiSink 只暴露本中间件需要的写入能力，便于测试与解耦。
type ApiSink interface {
	ApiAccess(context.Context, audit.ApiAccessEvent) error
}

type apiCallRecordKey struct{}

// APICallRecord 由鉴权中间件回填，外层访问日志中间件在响应结束后读取。
type APICallRecord struct {
	APIKeyID  uuid.UUID
	ProjectID uuid.UUID
	UserID    uuid.UUID
	Marked    bool
}

// NewAPICallContext 安装一个可回填的记录，供鉴权中间件标记调用方身份。
func NewAPICallContext(ctx context.Context) (context.Context, *APICallRecord) {
	rec := &APICallRecord{}
	return context.WithValue(ctx, apiCallRecordKey{}, rec), rec
}

// MarkAPICall 在 API Key 校验成功后记录 key、项目与归属用户。
func MarkAPICall(ctx context.Context, apiKeyID, projectID, userID uuid.UUID) {
	rec, ok := ctx.Value(apiCallRecordKey{}).(*APICallRecord)
	if !ok || rec == nil {
		return
	}
	rec.APIKeyID = apiKeyID
	rec.ProjectID = projectID
	rec.UserID = userID
	rec.Marked = true
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// ApiAccessLog 记录以 API Key 鉴权的数据面调用：endpoint / 方法 / 状态码 / 耗时 / 来源 IP，
// 外加 UA、Referer、query（恶意调用与盗链只能靠这三项区分同一出口 IP 后面的不同客户端）。
// 未标记为 API Key 调用的请求（登录会话、公开接口）不落 api_access_logs，避免与用户操作日志重复。
func ApiAccessLog(sink ApiSink, clientIP func(*http.Request) string, next http.Handler) http.Handler {
	if sink == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, rec := NewAPICallContext(r.Context())
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r.WithContext(ctx))
		if !rec.Marked {
			return
		}
		ip := r.RemoteAddr
		if clientIP != nil {
			ip = clientIP(r)
		}
		_ = sink.ApiAccess(ctx, audit.ApiAccessEvent{
			APIKeyID:   rec.APIKeyID,
			ProjectID:  rec.ProjectID,
			UserID:     rec.UserID,
			Endpoint:   r.URL.Path,
			Method:     r.Method,
			StatusCode: recorder.status,
			LatencyMs:  int(time.Since(start).Milliseconds()),
			IPAddress:  ip,
			UserAgent:  r.UserAgent(),
			Referer:    r.Referer(),
			// 写库前脱敏：query 可能携带签名/令牌/手机号，不能原样进长期日志（审查 L11）。
			QueryString: audit.SanitizeQuery(r.URL.RawQuery),
		})
	})
}
