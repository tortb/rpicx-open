package middleware

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/rpicx-open/backend/internal/auth"
)

// CookieCSRFVerifier 校验请求头里的双重提交令牌。由装配层注入
// （*auth.Service.VerifyCSRFTokenForRequest），避免 middleware 依赖具体服务类型。
// 传入整个请求是为了能把令牌里的会话 ID 与本次请求 refresh Cookie 所属会话链比对，
// 防止「别处签发的合法令牌 + 攻击者会话 Cookie」组合通过校验。
type CookieCSRFVerifier func(r *http.Request, value string) bool

// CookieCSRFGuard 守住民用 Cookie 承载凭据的端点（Spec 12 §4）。
//
// 三层条件全部满足才放行，任一不满足即 403：
//  1. 只接受 POST —— 跨站表单发不出带自定义头的请求；
//  2. Origin（缺失时回退 Referer 的 origin）必须精确命中前端白名单；
//     两者都没有也拒绝：本 Spec 的 Cookie 端点只服务浏览器，
//     没有来源信息的请求不是浏览器发的（这是现有 CORS 中间件的缺口，此处补上）；
//  3. X-CSRF-Token 必须是该会话链 HMAC 校验通过的双重提交值。
//
// 白名单不做前缀匹配、不支持通配、不反射请求里的 Origin —— 与 CORS 侧同一套口径。
func CookieCSRFGuard(allowedOrigins []string, verify CookieCSRFVerifier, next http.Handler) http.Handler {
	allow := make(map[string]struct{}, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		if normalized := NormalizeOrigin(origin); normalized != "" {
			allow[normalized] = struct{}{}
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		origin, ok := RequestOrigin(r)
		if !ok || len(allow) == 0 {
			writeJSONError(w, http.StatusForbidden, "missing origin")
			return
		}
		if _, permitted := allow[origin]; !permitted {
			writeJSONError(w, http.StatusForbidden, "origin not allowed")
			return
		}
		if verify == nil || !verify(r, auth.CSRFHeaderFromRequest(r)) {
			writeJSONError(w, http.StatusForbidden, "csrf check failed")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// OriginGuard 是「首次换取」这类端点的守卫（Spec 12 §7）：请求方还没有会话，
// 因而没有可绑定的 CSRF 双重提交值，能依靠的只有来源白名单 + 自定义头这一条：
// 旧长期凭据本身是 bearer 秘密，跨站攻击者拿不到它，伪造请求也需要自定义头才能过预检。
func OriginGuard(allowedOrigins []string, next http.Handler) http.Handler {
	allow := make(map[string]struct{}, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		if normalized := NormalizeOrigin(origin); normalized != "" {
			allow[normalized] = struct{}{}
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		origin, ok := RequestOrigin(r)
		if !ok || len(allow) == 0 {
			writeJSONError(w, http.StatusForbidden, "missing origin")
			return
		}
		if _, permitted := allow[origin]; !permitted {
			writeJSONError(w, http.StatusForbidden, "origin not allowed")
			return
		}
		if strings.TrimSpace(r.Header.Get(auth.RequestedWithHeaderName)) == "" {
			writeJSONError(w, http.StatusForbidden, "missing requested-with header")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequestOrigin 取请求来源：优先 Origin，其次 Referer 的 origin。
func RequestOrigin(r *http.Request) (string, bool) {
	if origin := NormalizeOrigin(r.Header.Get("Origin")); origin != "" {
		return origin, true
	}
	referer := r.Header.Get("Referer")
	if referer == "" {
		return "", false
	}
	parsed, err := url.Parse(referer)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", false
	}
	return NormalizeOrigin(parsed.Scheme + "://" + parsed.Host), true
}

// NormalizeOrigin 把来源归一成 scheme://host，并丢弃路径与尾斜杠。
func NormalizeOrigin(raw string) string {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if raw == "" {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host
}
