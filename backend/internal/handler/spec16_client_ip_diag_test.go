package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rpicx-open/backend/internal/security"
)

// diagBody 是诊断接口响应里我们要锁定的字段形状。
type diagBody struct {
	ResolvedClientIP string   `json:"resolved_client_ip"`
	ResolveSource    string   `json:"resolve_source"`
	RemoteAddr       string   `json:"remote_addr"`
	PeerIP           string   `json:"peer_ip"`
	PeerTrusted      bool     `json:"peer_trusted"`
	Warnings         []string `json:"warnings"`
	ForwardedHeaders struct {
		XRealIP       string   `json:"X-Real-IP"`
		XForwardedFor []string `json:"X-Forwarded-For"`
		HeaderCount   int      `json:"xff_header_count"`
	} `json:"forwarded_headers"`
	TrustedProxies struct {
		Env             string   `json:"env"`
		ConfiguredRaw   string   `json:"configured_raw"`
		EffectiveCIDRs  []string `json:"effective_cidrs"`
		BuiltinDefaults bool     `json:"builtin_defaults"`
		ConfigError     string   `json:"config_error"`
	} `json:"trusted_proxies"`
}

func doDiag(t *testing.T, h http.Handler, req *http.Request) (*httptest.ResponseRecorder, diagBody) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var body diagBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是合法 JSON: %v（body=%s）", err, rec.Body.String())
	}
	return rec, body
}

// 诊断接口必须一次说清四件事：解析到的客户端 IP、对端 RemoteAddr、转发头原值、
// 当前生效的可信代理段。管理员据此判断「注册 IP 不真实」出在哪一层。
func TestClientIPDiagHandlerReportsResolutionAndRawHeaders(t *testing.T) {
	resolver, err := security.NewClientIPResolver("198.51.100.0/24")
	if err != nil {
		t.Fatal(err)
	}
	h := NewClientIPDiagHandler(resolver)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/client-ip-diag", nil)
	req.RemoteAddr = "127.0.0.1:52341"
	req.Header.Set("X-Real-IP", "203.0.113.10")
	req.Header.Set("X-Forwarded-For", "1.2.3.4, 198.51.100.9")

	rec, body := doDiag(t, h, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if body.ResolvedClientIP != "203.0.113.10" || body.ResolveSource != security.IPSourceXRealIP {
		t.Fatalf("解析结果/依据异常: %q / %q", body.ResolvedClientIP, body.ResolveSource)
	}
	if body.RemoteAddr != "127.0.0.1:52341" || body.PeerIP != "127.0.0.1" || !body.PeerTrusted {
		t.Fatalf("对端信息异常: %+v", body)
	}
	// 原值，不是清洗后的值
	if body.ForwardedHeaders.XRealIP != "203.0.113.10" ||
		len(body.ForwardedHeaders.XForwardedFor) != 1 ||
		body.ForwardedHeaders.XForwardedFor[0] != "1.2.3.4, 198.51.100.9" {
		t.Fatalf("转发头必须按原值回显: %+v", body.ForwardedHeaders)
	}
	if body.TrustedProxies.Env != security.EnvTrustedProxyCIDRS ||
		body.TrustedProxies.ConfiguredRaw != "198.51.100.0/24" || !body.TrustedProxies.BuiltinDefaults {
		t.Fatalf("可信代理配置回显异常: %+v", body.TrustedProxies)
	}
	joined := strings.Join(body.TrustedProxies.EffectiveCIDRs, ",")
	for _, want := range []string{"127.0.0.0/8", "::1/128", "198.51.100.0/24"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("生效段列表应含 %s，实际 %q", want, joined)
		}
	}
}

// 不可信对端 + 伪造头：结果必须是对端地址，并在 warnings 里解释转发头被忽略。
func TestClientIPDiagHandlerFlagsUntrustedPeer(t *testing.T) {
	resolver, err := security.NewClientIPResolver("")
	if err != nil {
		t.Fatal(err)
	}
	h := NewClientIPDiagHandler(resolver)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/client-ip-diag", nil)
	req.RemoteAddr = "203.0.113.9:44321"
	req.Header.Set("X-Forwarded-For", "1.2.3.4")

	rec, body := doDiag(t, h, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if body.ResolvedClientIP != "203.0.113.9" || body.ResolveSource != security.IPSourceRemoteAddr {
		t.Fatalf("不可信对端必须回退直连地址: %+v", body)
	}
	if body.PeerTrusted {
		t.Fatal("公网直连对端不该被判可信")
	}
	if len(body.Warnings) == 0 || !strings.Contains(body.Warnings[0], security.EnvTrustedProxyCIDRS) {
		t.Fatalf("应给出「转发头被忽略 + 如何配置」的告警，实际 %v", body.Warnings)
	}
}

// 诊断接口只回显来源相关的头：凭证类头的原值绝不能出现在响应里（它会经 HTTPS 管理员
// 会话访问，但把 Cookie/Authorization 复制进诊断响应等于多一个泄露面）。
func TestClientIPDiagHandlerNeverEchoesCredentialHeaders(t *testing.T) {
	h := NewClientIPDiagHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/client-ip-diag", nil)
	req.RemoteAddr = "127.0.0.1:443"
	req.Header.Set("Cookie", "__Host-rpicx_rt=super-secret-refresh-token")
	req.Header.Set("Authorization", "Bearer super-secret-access-token")
	req.Header.Set("X-CSRF-Token", "super-secret-csrf")
	req.Header.Set("X-Forwarded-For", "203.0.113.55")

	rec, _ := doDiag(t, h, req)
	body := rec.Body.String()
	for _, secret := range []string{"super-secret-refresh-token", "super-secret-access-token", "super-secret-csrf"} {
		if strings.Contains(body, secret) {
			t.Fatalf("响应泄露了凭证类头的值 %q: %s", secret, body)
		}
	}
	if !strings.Contains(body, "203.0.113.55") {
		t.Fatalf("来源相关的 XFF 原值应当可见: %s", body)
	}
}

func TestClientIPDiagHandlerRejectsNonGet(t *testing.T) {
	rec := httptest.NewRecorder()
	NewClientIPDiagHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/admin/client-ip-diag", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
}
