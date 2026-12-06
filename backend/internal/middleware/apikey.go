package middleware

import (
	"context"
	"crypto/rsa"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
	"github.com/rpicx-open/backend/internal/token"
)

type contextKey string

const (
	TokenContextKey  contextKey = "api_token"
	UserIDContextKey contextKey = "user_id"
	// apiTokenAuthKey 标记本次请求由个人 API Token 认证（而非浏览器 JWT）。
	apiTokenAuthKey contextKey = "api_token_auth"
)

func isAPITokenAuth(r *http.Request) bool {
	ok, _ := r.Context().Value(apiTokenAuthKey).(bool)
	return ok
}

// RequireWebRequestForJWT 区分“浏览器 Web 上传”和“直连 API 上传”：
// 个人 API Token 调用直接放行；浏览器 JWT 调用必须带可识别的 Web 来源
// （Origin/Referer 命中白名单）。直连客户端若只有 JWT、没有来源头，必须改用
// API Token。注意这是客户端策略分离，不是抗伪造的认证边界——JWT 仍是 bearer 凭据。
func RequireWebRequestForJWT(allowedOrigins []string, next http.Handler) http.Handler {
	allow := make(map[string]struct{}, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		if normalized := NormalizeOrigin(origin); normalized != "" {
			allow[normalized] = struct{}{}
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isAPITokenAuth(r) {
			next.ServeHTTP(w, r)
			return
		}
		origin, ok := RequestOrigin(r)
		if !ok || len(allow) == 0 {
			writeJSONError(w, http.StatusUnauthorized, "api key required for direct API uploads")
			return
		}
		if _, permitted := allow[origin]; !permitted {
			writeJSONError(w, http.StatusForbidden, "origin not allowed")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func RequireScope(service *token.Service, scope string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := bearerToken(r.Header.Get("Authorization"))
		item, err := service.Authenticate(raw, scope, time.Now())
		if err != nil {
			status := http.StatusUnauthorized
			if errors.Is(err, token.ErrScopeDenied) {
				status = http.StatusForbidden
			}
			writeJSONError(w, status, http.StatusText(status))
			return
		}
		ctx := r.Context()
		ctx = contextWith(ctx, TokenContextKey, item)
		ctx = contextWith(ctx, UserIDContextKey, item.UserID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequireJWTOrAPIToken 让个人 API Token（PKCS#8 Base64；兼容旧 rpx_...）与浏览器 JWT
// 共用同一组受保护路由。scopeFor 决定该请求需要的 scope；ok=false 表示该路由不接受
// 令牌访问，令牌不能被放大成完整账号权限（改密、会话、Token 管理仍只认 JWT）。
func RequireJWTOrAPIToken(publicKey *rsa.PublicKey, issuer string, db *gorm.DB, service *token.Service, scopeFor func(*http.Request) (string, bool), next http.Handler) http.Handler {
	jwtOnly := RequireJWTWithKeyAndUserStore(publicKey, issuer, db, next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := bearerToken(r.Header.Get("Authorization"))
		// JWT 固定是三段点分结构（header.payload.signature）；其余 Bearer 值按
		// 个人 API Token 处理。新旧令牌都不带点，因此一个判断同时兼容。
		if looksLikeJWT(raw) {
			jwtOnly.ServeHTTP(w, r)
			return
		}
		scope, ok := scopeFor(r)
		if !ok {
			writeJSONError(w, http.StatusForbidden, "forbidden")
			return
		}
		item, err := service.Authenticate(raw, scope, time.Now())
		if err != nil {
			status := http.StatusUnauthorized
			if errors.Is(err, token.ErrScopeDenied) {
				status = http.StatusForbidden
			}
			writeJSONError(w, status, http.StatusText(status))
			return
		}
		var user model.User
		if err := db.WithContext(r.Context()).Select("banned_at", "deactivate_status").First(&user, "id = ?", item.UserID).Error; err != nil {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if user.BannedAt != nil || (user.DeactivateStatus != "" && user.DeactivateStatus != "none") {
			writeJSONError(w, http.StatusForbidden, "account is banned")
			return
		}
		ctx := context.WithValue(r.Context(), UserIDContextKey, item.UserID)
		ctx = context.WithValue(ctx, apiTokenAuthKey, true)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func looksLikeJWT(raw string) bool {
	return strings.Count(raw, ".") == 2
}

func bearerToken(header string) string {
	header = strings.TrimSpace(header)
	fields := strings.Fields(header)
	if len(fields) < 2 || !strings.EqualFold(fields[0], "bearer") {
		return ""
	}
	// Bearer 之后可能是一段被 PEM 头尾/空格包起来的令牌，交给 token.NormalizePlaintext
	// 统一剥离；这里不能按空白切分后只取第二段，否则会截断。
	return strings.TrimSpace(strings.TrimPrefix(header, fields[0]))
}

func UserID(r *http.Request) (uuid.UUID, bool) {
	id, ok := r.Context().Value(UserIDContextKey).(uuid.UUID)
	return id, ok
}
func contextWith(ctx context.Context, key contextKey, value interface{}) context.Context {
	return context.WithValue(ctx, key, value)
}
func writeJSONError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(fmt.Sprintf(`{"error":%q}`, message)))
}
