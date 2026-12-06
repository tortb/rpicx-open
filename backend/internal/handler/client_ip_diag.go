package handler

import (
	"net/http"
	"strings"

	"github.com/rpicx-open/backend/internal/security"
)

// maxDiagHeaderBytes 限制回显的转发头原值长度：这些值是客户端可控文本，
// 管理员工具只需要看清前几百字节即可定位问题。
const maxDiagHeaderBytes = 512

// ClientIPDiagHandler 回答「这次请求的客户端 IP 是怎么定下来的」——
// 注册来源 IP 不真实（Spec 16 §16(b)）时，靠它一次就能分清是边缘没改写 real IP、
// 可信代理段没配 CDN 网段，还是客户端在伪造转发头。
//
// 只回显来源相关的头（X-Forwarded-For / X-Real-IP）的原值；
// **绝不**回显 Cookie、Authorization、X-CSRF-Token、Set-Cookie 等凭证类头，
// 也不回显 Cookie、Authorization 等凭证类头以外的内容。
// 这条敏感读由全局 AdminAudit 统一留痕（见 audit.AdminRouteRules 的 client-ip-diag 登记），本 handler 自身不再写库。
//
// 路由必须是管理员专用（main.go 用 RequireJWT + Admin2FA + RequirePermission 包装），
// 本 handler 自身不做鉴权，与仓库内其他 admin handler 保持一致。
type ClientIPDiagHandler struct {
	resolver *security.ClientIPResolver
}

func NewClientIPDiagHandler(resolver ...*security.ClientIPResolver) *ClientIPDiagHandler {
	h := &ClientIPDiagHandler{}
	if len(resolver) > 0 && resolver[0] != nil {
		h.resolver = resolver[0]
	}
	return h
}

func (h *ClientIPDiagHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	res := h.resolver
	if res == nil {
		res = security.DefaultClientIPResolver()
	}
	info := res.Trace(r)

	xff := make([]string, 0, len(info.XForwardedFor))
	for _, raw := range info.XForwardedFor {
		xff = append(xff, clampDiagValue(raw))
	}
	configured := res.TrustedProxyConfig()
	var configErr string
	if err := res.ConfigError(); err != nil {
		configErr = err.Error()
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		// 解析结果与依据
		"resolved_client_ip": info.ClientIP,
		"resolve_source":     info.Source,
		"remote_addr":        info.RemoteAddr,
		"peer_ip":            info.PeerIP,
		"peer_trusted":       info.PeerTrusted,
		// 转发头**原值**（未清洗、未截断以外的加工），排查伪造与中间层配置就靠它
		"forwarded_headers": map[string]interface{}{
			"X-Real-IP":        clampDiagValue(info.XRealIP),
			"X-Forwarded-For":  xff,
			"xff_header_count": len(xff),
		},
		// 当前生效的可信代理段
		"trusted_proxies": map[string]interface{}{
			"env":               security.EnvTrustedProxyCIDRS,
			"configured_raw":    configured,
			"effective_cidrs":   res.TrustedProxyCIDRs(),
			"builtin_defaults":  res.TrustsBuiltinProxies(),
			"builtin_cidrs":     security.BuiltinTrustedProxyCIDRs(),
			"config_error":      configErr,
			"peer_is_loopback":  security.IsLoopbackIP(info.PeerIP),
			"resolution_policy": "对端可信才采信 X-Real-IP；X-Forwarded-For 从右向左逐跳剥离可信代理；其余回退 RemoteAddr",
		},
		"warnings": info.Warnings,
	})
}

func clampDiagValue(v string) string {
	v = strings.TrimSpace(v)
	if len(v) <= maxDiagHeaderBytes {
		return v
	}
	return v[:maxDiagHeaderBytes] + "…(truncated)"
}
